// SPDX-License-Identifier: AGPL-3.0-only
// Copyright (C) 2026 madarlevi

package comments

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/madarlevi/kolikaja/apps/api/internal/audit"
	"github.com/madarlevi/kolikaja/apps/api/internal/authz"
	"github.com/madarlevi/kolikaja/apps/api/internal/notifications"
	"github.com/madarlevi/kolikaja/apps/api/internal/platform/apierror"
	"github.com/madarlevi/kolikaja/apps/api/internal/platform/validate"
	"github.com/madarlevi/kolikaja/apps/api/internal/principal"
	"github.com/madarlevi/kolikaja/apps/api/internal/userref"
)

// EditWindow is how long the author can edit a comment after posting it.
const EditWindow = 15 * time.Minute

// Service implements the comment use cases (users only: comments have no API key scope).
type Service struct {
	pool *pgxpool.Pool
	now  func() time.Time
}

// NewService returns the service.
func NewService(pool *pgxpool.Pool, now func() time.Time) *Service {
	return &Service{pool: pool, now: now}
}

var (
	errFeature = apierror.ForbiddenCode(apierror.FeatureDisabled, "Comments are turned off in this dormitory.")
	errClosed  = apierror.ConflictCode(apierror.Conflict, "Comments can be edited only within 15 minutes of posting.")
)

// member checks an active membership and reports whether the caller is a moderator or above.
func (s *Service) member(ctx context.Context, p principal.Principal, dormitoryID uuid.UUID) (string, error) {
	m, err := authz.Access(ctx, s.pool, p, dormitoryID, authz.RoleMember)
	if err != nil {
		return "", err
	}
	return m.Role, nil
}

// visibleMeal loads a meal the caller can see (published; moderators also drafts).
func (s *Service) visibleMeal(ctx context.Context, dormitoryID, mealID uuid.UUID, role string) (mealInfo, error) {
	info, err := loadMeal(ctx, s.pool, dormitoryID, mealID)
	if errors.Is(err, errNotFound) || (err == nil && info.MenuStatus != "published" && !authz.AtLeast(role, authz.RoleModerator)) {
		return info, apierror.ErrNotFound
	}
	return info, err
}

func (s *Service) toComment(x row, viewer uuid.UUID, viewerRole string) Comment {
	own := x.UserID == viewer
	c := Comment{
		ID: x.ID, MealID: x.MealID, Author: userref.New(x.UserID, x.DisplayName, x.Deleted), Body: x.Body,
		CreatedAt: x.CreatedAt.UTC(),
	}
	if x.EditedAt != nil {
		t := x.EditedAt.UTC()
		c.EditedAt = &t
	}
	c.Permissions = Permissions{
		CanEdit:   own && s.now().Before(x.CreatedAt.Add(EditWindow)),
		CanDelete: own || outranks(viewerRole, x.AuthorRole),
		CanReport: !own,
	}
	return c
}

// outranks reports whether a moderator (or administrator) ranks above the author.
func outranks(callerRole, authorRole string) bool {
	return authz.AtLeast(callerRole, authz.RoleModerator) && authz.Rank(callerRole) > authz.Rank(authorRole)
}

type cursor struct {
	At time.Time `json:"t"`
	ID uuid.UUID `json:"i"`
}

func parseCursor(raw string) (*time.Time, *uuid.UUID, error) {
	if raw == "" {
		return nil, nil, nil
	}
	b, err := base64.RawURLEncoding.DecodeString(raw)
	var c cursor
	if err != nil || len(raw) > 200 || json.Unmarshal(b, &c) != nil || c.ID == uuid.Nil {
		return nil, nil, apierror.BadRequestf("Invalid cursor.")
	}
	return &c.At, &c.ID, nil
}

// List returns the comments of a meal, newest first; an empty page when comments are off.
func (s *Service) List(ctx context.Context, p principal.Principal, dormitoryID, mealID uuid.UUID, rawCursor string, limit int) (Page, error) {
	role, err := s.member(ctx, p, dormitoryID)
	if err != nil {
		return Page{}, err
	}
	at, after, err := parseCursor(rawCursor)
	if err != nil {
		return Page{}, err
	}
	info, err := s.visibleMeal(ctx, dormitoryID, mealID, role)
	if err != nil {
		return Page{}, err
	}
	page := Page{Data: []Comment{}}
	if !info.CommentsEnabled {
		return page, nil
	}
	rows, err := s.pool.Query(ctx, listQuery, dormitoryID, mealID, at, after, limit+1)
	if err != nil {
		return Page{}, fmt.Errorf("comments: list: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		x, err := scanRow(rows)
		if err != nil {
			return Page{}, fmt.Errorf("comments: list scan: %w", err)
		}
		page.Data = append(page.Data, s.toComment(x, p.UserID, role))
	}
	if err := rows.Err(); err != nil {
		return Page{}, err
	}
	if len(page.Data) > limit {
		page.Data = page.Data[:limit]
		last := page.Data[limit-1]
		b, _ := json.Marshal(cursor{At: last.CreatedAt, ID: last.ID})
		next := base64.RawURLEncoding.EncodeToString(b)
		page.NextCursor = &next
	}
	return page, nil
}

func validBody(raw string) (string, error) {
	var v validate.Collector
	body := validate.Text(raw)
	v.Length("body", body, 1, 2000, true)
	return body, v.Err()
}

// Create posts a comment on a published meal and notifies the meal's earlier commenters.
func (s *Service) Create(ctx context.Context, p principal.Principal, dormitoryID, mealID uuid.UUID, req BodyRequest) (Comment, error) {
	role, err := s.member(ctx, p, dormitoryID)
	if err != nil {
		return Comment{}, err
	}
	if err := authz.Writable(ctx, s.pool, p, dormitoryID); err != nil {
		return Comment{}, err
	}
	info, err := s.visibleMeal(ctx, dormitoryID, mealID, role)
	if err != nil {
		return Comment{}, err
	}
	if !info.CommentsEnabled {
		return Comment{}, errFeature
	}
	if info.MenuStatus != "published" {
		return Comment{}, apierror.Forbiddenf("Comments can be added only to published meals.")
	}
	body, err := validBody(req.Body)
	if err != nil {
		return Comment{}, err
	}
	id, err := uuid.NewV7()
	if err != nil {
		return Comment{}, err
	}
	now := s.now().UTC()
	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		// The membership stays locked until commit: a concurrent removal waits for the comment.
		if err := authz.RequireLocked(ctx, tx, dormitoryID, p.UserID, authz.RoleMember); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, insertQuery, id, dormitoryID, mealID, p.UserID, body, now); err != nil {
			return fmt.Errorf("comments: insert: %w", err)
		}
		rows, err := tx.Query(ctx, earlierCommentersQuery, dormitoryID, mealID, p.UserID)
		if err != nil {
			return fmt.Errorf("comments: commenters: %w", err)
		}
		users, err := pgx.CollectRows(rows, pgx.RowTo[uuid.UUID])
		if err != nil {
			return fmt.Errorf("comments: commenters: %w", err)
		}
		did := dormitoryID
		return notifications.Send(ctx, tx, users, notifications.Event{
			Kind: notifications.KindCommentCreated, DormitoryID: &did,
			Payload:  map[string]any{"meal_id": mealID.String(), "meal_name": info.Name, "comment_id": id.String()},
			GroupKey: "comment:" + mealID.String(),
		}, now)
	})
	if err != nil {
		return Comment{}, err
	}
	return s.get(ctx, dormitoryID, id, p.UserID, role)
}

func (s *Service) get(ctx context.Context, dormitoryID, commentID, viewer uuid.UUID, role string) (Comment, error) {
	x, err := getComment(ctx, s.pool, dormitoryID, commentID, authz.AtLeast(role, authz.RoleModerator))
	if errors.Is(err, errNotFound) {
		return Comment{}, apierror.ErrNotFound
	}
	if err != nil {
		return Comment{}, err
	}
	return s.toComment(x, viewer, role), nil
}

// Update edits the caller's own comment within the edit window.
func (s *Service) Update(ctx context.Context, p principal.Principal, dormitoryID, commentID uuid.UUID, req BodyRequest) (Comment, error) {
	role, err := s.member(ctx, p, dormitoryID)
	if err != nil {
		return Comment{}, err
	}
	if err := authz.Writable(ctx, s.pool, p, dormitoryID); err != nil {
		return Comment{}, err
	}
	x, err := getComment(ctx, s.pool, dormitoryID, commentID, authz.AtLeast(role, authz.RoleModerator))
	if errors.Is(err, errNotFound) {
		return Comment{}, apierror.ErrNotFound
	}
	if err != nil {
		return Comment{}, err
	}
	if x.UserID != p.UserID {
		return Comment{}, apierror.Forbiddenf("Only the author can edit this comment.")
	}
	info, err := loadMeal(ctx, s.pool, dormitoryID, x.MealID)
	if err != nil {
		return Comment{}, err
	}
	if !info.CommentsEnabled {
		return Comment{}, errFeature
	}
	body, err := validBody(req.Body)
	if err != nil {
		return Comment{}, err
	}
	now := s.now().UTC()
	tag, err := s.pool.Exec(ctx, updateQuery, dormitoryID, commentID, p.UserID, body, now.Add(-EditWindow), now)
	if err != nil {
		return Comment{}, fmt.Errorf("comments: update: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return Comment{}, errClosed
	}
	return s.get(ctx, dormitoryID, commentID, p.UserID, role)
}

// Delete deletes the caller's own comment, or removes a comment of a lower-ranked member
// (moderators and above; audit-logged and the author is notified).
func (s *Service) Delete(ctx context.Context, p principal.Principal, dormitoryID, commentID uuid.UUID) error {
	role, err := s.member(ctx, p, dormitoryID)
	if err != nil {
		return err
	}
	if err := authz.Writable(ctx, s.pool, p, dormitoryID); err != nil {
		return err
	}
	moderator := authz.AtLeast(role, authz.RoleModerator)
	x, err := getComment(ctx, s.pool, dormitoryID, commentID, moderator)
	if errors.Is(err, errNotFound) {
		return apierror.ErrNotFound
	}
	if err != nil {
		return err
	}
	now := s.now().UTC()
	if x.UserID == p.UserID {
		if _, err := s.pool.Exec(ctx, authorDeleteQuery, dormitoryID, commentID, p.UserID, now); err != nil {
			return fmt.Errorf("comments: delete: %w", err)
		}
		return nil
	}
	if !moderator {
		return apierror.Forbiddenf("Only the author or a moderator can delete this comment.")
	}
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		callerRole, err := authz.LockedRole(ctx, tx, dormitoryID, p.UserID)
		if err != nil {
			return err
		}
		authorRole, err := authz.LastRole(ctx, tx, dormitoryID, x.UserID)
		if err != nil {
			return err
		}
		if !outranks(callerRole, authorRole) {
			return apierror.Forbiddenf("You can only remove comments of members with a lower role than yours.")
		}
		var author, mealID uuid.UUID
		err = tx.QueryRow(ctx, moderatorDeleteQuery, dormitoryID, commentID, p.UserID, now).Scan(&author, &mealID)
		if errors.Is(err, pgx.ErrNoRows) {
			return apierror.ErrNotFound
		}
		if err != nil {
			return fmt.Errorf("comments: remove: %w", err)
		}
		did, cid := dormitoryID, commentID
		if err := notifications.Send(ctx, tx, []uuid.UUID{author}, notifications.Event{
			Kind: notifications.KindContentRemoved, DormitoryID: &did,
			Payload: map[string]any{"content_type": "comment", "comment_id": cid.String(), "meal_id": mealID.String()},
		}, now); err != nil {
			return err
		}
		e := audit.Actor(p.UserID, nil)
		e.DormitoryID, e.Action, e.TargetType, e.TargetID = &did, "comment.removed", "comment", &cid
		e.Metadata = map[string]any{"author_id": author.String(), "meal_id": mealID.String()}
		return audit.Write(ctx, tx, e)
	})
}
