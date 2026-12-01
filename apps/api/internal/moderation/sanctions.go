// SPDX-License-Identifier: AGPL-3.0-only
// Copyright (C) 2026 madarlevi

package moderation

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/madarlevi/kolikaja/apps/api/internal/audit"
	"github.com/madarlevi/kolikaja/apps/api/internal/authz"
	"github.com/madarlevi/kolikaja/apps/api/internal/notifications"
	"github.com/madarlevi/kolikaja/apps/api/internal/platform/apierror"
	"github.com/madarlevi/kolikaja/apps/api/internal/platform/validate"
	"github.com/madarlevi/kolikaja/apps/api/internal/principal"
)

// ListSanctions lists the dormitory's sanctions, newest first (moderators and above).
func (s *Service) ListSanctions(ctx context.Context, p principal.Principal, dormitoryID uuid.UUID, activeOnly bool, userID *uuid.UUID, rawCursor string, limit int) (SanctionPage, error) {
	rank, err := s.moderator(ctx, p, dormitoryID, false)
	if err != nil {
		return SanctionPage{}, err
	}
	at, after, err := parseCursor(rawCursor)
	if err != nil {
		return SanctionPage{}, err
	}
	rows, err := s.pool.Query(ctx, listSanctionsQuery, dormitoryID, userID, activeOnly, at, after, s.now().UTC(), limit+1, p.UserID, rank)
	if err != nil {
		return SanctionPage{}, fmt.Errorf("moderation: sanctions: %w", err)
	}
	defer rows.Close()
	page := SanctionPage{Data: []Sanction{}}
	for rows.Next() {
		x, err := scanSanction(rows)
		if err != nil {
			return SanctionPage{}, fmt.Errorf("moderation: sanctions scan: %w", err)
		}
		page.Data = append(page.Data, x)
	}
	if err := rows.Err(); err != nil {
		return SanctionPage{}, err
	}
	if len(page.Data) > limit {
		page.Data = page.Data[:limit]
		last := page.Data[limit-1]
		page.NextCursor = nextCursor(last.CreatedAt, last.ID)
	}
	return page, nil
}

func (s *Service) getSanction(ctx context.Context, dormitoryID, id uuid.UUID) (Sanction, error) {
	x, err := scanSanction(s.pool.QueryRow(ctx, getSanctionQuery, id, dormitoryID, s.now().UTC()))
	if errors.Is(err, pgx.ErrNoRows) {
		return x, apierror.ErrNotFound
	}
	if err != nil {
		return x, fmt.Errorf("moderation: sanction: %w", err)
	}
	return x, nil
}

// CreateSanction sanctions a current or former member ranked below the caller.
func (s *Service) CreateSanction(ctx context.Context, p principal.Principal, dormitoryID uuid.UUID, req CreateSanctionRequest) (Sanction, error) {
	rank, err := s.moderator(ctx, p, dormitoryID, true)
	if err != nil {
		return Sanction{}, err
	}
	now := s.now().UTC()
	var v validate.Collector
	userID, uerr := uuid.Parse(req.UserID)
	if uerr != nil || len(req.UserID) != 36 {
		v.Add("user_id", "invalid_format")
	}
	reason, ends := validateSanction(&v, "", SanctionInput{Kind: req.Kind, Reason: req.Reason, EndsAt: req.EndsAt}, now)
	var reportID *uuid.UUID
	if req.ReportID != nil {
		id, err := uuid.Parse(*req.ReportID)
		if err != nil || len(*req.ReportID) != 36 {
			v.Add("report_id", "invalid_format")
		}
		reportID = &id
	}
	if err := v.Err(); err != nil {
		return Sanction{}, err
	}
	var id uuid.UUID
	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if err := authz.RequireLocked(ctx, tx, dormitoryID, p.UserID, authz.RoleModerator); err != nil {
			return err
		}
		var err error
		id, err = s.insertSanction(ctx, tx, p, dormitoryID, rank, sanctionInput{
			userID: userID, kind: req.Kind, reason: reason, endsAt: ends, reportID: reportID,
		}, now)
		return err
	})
	if err != nil {
		return Sanction{}, err
	}
	return s.getSanction(ctx, dormitoryID, id)
}

type sanctionInput struct {
	userID   uuid.UUID
	kind     string
	reason   string
	endsAt   *time.Time
	reportID *uuid.UUID
}

// insertSanction creates a sanction in the caller's transaction: the target must be a current
// or former member ranked below the caller; a ban ends the membership. The user is notified and
// the audit entry is written.
func (s *Service) insertSanction(ctx context.Context, tx pgx.Tx, p principal.Principal, dormitoryID uuid.UUID, callerRank int, in sanctionInput, now time.Time) (uuid.UUID, error) {
	var role string
	var active bool
	err := tx.QueryRow(ctx, lastMembershipQuery, dormitoryID, in.userID).Scan(&role, &active)
	if errors.Is(err, pgx.ErrNoRows) {
		return uuid.Nil, apierror.ErrNotFound
	}
	if err != nil {
		return uuid.Nil, fmt.Errorf("moderation: target membership: %w", err)
	}
	if in.userID == p.UserID {
		return uuid.Nil, apierror.Forbiddenf("You cannot sanction yourself.")
	}
	if authz.Rank(role) >= callerRank {
		return uuid.Nil, apierror.Forbiddenf("You can only sanction members with a lower role than yours.")
	}
	if in.reportID != nil {
		var ok bool
		if err := tx.QueryRow(ctx, reportOfSubjectQuery, *in.reportID, dormitoryID, in.userID).Scan(&ok); err != nil {
			return uuid.Nil, fmt.Errorf("moderation: sanction report: %w", err)
		}
		if !ok {
			var v validate.Collector
			v.Add("report_id", "invalid_value")
			return uuid.Nil, v.Err()
		}
	}
	id, err := uuid.NewV7()
	if err != nil {
		return uuid.Nil, err
	}
	if _, err := tx.Exec(ctx, insertSanctionQuery, id, in.userID, dormitoryID, in.kind, in.reason, in.reportID, now, in.endsAt, p.UserID); err != nil {
		return uuid.Nil, fmt.Errorf("moderation: insert sanction: %w", err)
	}
	did := dormitoryID
	notifyDormitory := &did
	if in.kind == "ban" {
		if active {
			if _, err := tx.Exec(ctx, banMemberQuery, dormitoryID, in.userID, now, p.UserID); err != nil {
				return uuid.Nil, fmt.Errorf("moderation: ban: %w", err)
			}
			if _, err := tx.Exec(ctx, dropDormitoryNotificationsQuery, in.userID, dormitoryID); err != nil {
				return uuid.Nil, fmt.Errorf("moderation: ban notifications: %w", err)
			}
		}
		// The user is no longer a member: the notice is about their account.
		notifyDormitory = nil
	}
	var name string
	if err := tx.QueryRow(ctx, dormitoryNameQuery, dormitoryID).Scan(&name); err != nil {
		return uuid.Nil, fmt.Errorf("moderation: dormitory name: %w", err)
	}
	payload := map[string]any{"sanction_id": id.String(), "kind": in.kind, "dormitory_id": dormitoryID.String(),
		"dormitory_name": name, "reason": in.reason}
	if in.endsAt != nil {
		payload["ends_at"] = in.endsAt.Format(time.RFC3339)
	}
	if err := notifications.Send(ctx, tx, []uuid.UUID{in.userID}, notifications.Event{
		Kind: notifications.KindSanctionApplied, DormitoryID: notifyDormitory, Payload: payload,
	}, now); err != nil {
		return uuid.Nil, err
	}
	e := audit.Actor(p.UserID, nil)
	uid := in.userID
	e.DormitoryID, e.Action, e.TargetType, e.TargetID = &did, "sanction.created", "user", &uid
	e.Metadata = map[string]any{"kind": in.kind, "sanction_id": id.String()}
	if in.reportID != nil {
		e.Metadata["report_id"] = in.reportID.String()
	}
	return id, audit.Write(ctx, tx, e)
}

// RevokeSanction lifts a sanction of the dormitory (also an automatic photo upload block). The
// target's latest role (as for creating a sanction) must rank below the caller, and a manual
// sanction can only be lifted by someone ranked at least as high as its creator is now (T-72).
func (s *Service) RevokeSanction(ctx context.Context, p principal.Principal, dormitoryID, sanctionID uuid.UUID, req RevokeSanctionRequest) (Sanction, error) {
	rank, err := s.moderator(ctx, p, dormitoryID, true)
	if err != nil {
		return Sanction{}, err
	}
	var v validate.Collector
	reason := validate.Text(req.Reason)
	v.Length("reason", reason, 1, 500, true)
	if err := v.Err(); err != nil {
		return Sanction{}, err
	}
	now := s.now().UTC()
	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if err := authz.RequireLocked(ctx, tx, dormitoryID, p.UserID, authz.RoleModerator); err != nil {
			return err
		}
		var userID uuid.UUID
		var kind string
		var revoked bool
		var creator *uuid.UUID
		err := tx.QueryRow(ctx, lockSanctionQuery, sanctionID, dormitoryID).Scan(&userID, &kind, &revoked, &creator)
		if errors.Is(err, pgx.ErrNoRows) {
			return apierror.ErrNotFound
		}
		if err != nil {
			return fmt.Errorf("moderation: lock sanction: %w", err)
		}
		if userID == p.UserID {
			return apierror.Forbiddenf("You cannot lift your own sanction.")
		}
		targetRole, err := authz.LastRole(ctx, tx, dormitoryID, userID)
		if err != nil {
			return err
		}
		if max(authz.Rank(targetRole), 1) >= rank {
			return apierror.Forbiddenf("You can only lift sanctions of members with a lower role than yours.")
		}
		if creator != nil && *creator != p.UserID {
			creatorRank, err := roleRank(ctx, tx, dormitoryID, *creator)
			if err != nil {
				return err
			}
			if creatorRank > rank {
				return apierror.Forbiddenf("Only someone with at least the role of the moderator who set it can lift this sanction.")
			}
		}
		if revoked {
			return apierror.ConflictCode(apierror.Conflict, "This sanction is already lifted.")
		}
		if _, err := tx.Exec(ctx, revokeSanctionQuery, sanctionID, dormitoryID, now, p.UserID, reason); err != nil {
			return fmt.Errorf("moderation: revoke: %w", err)
		}
		did := dormitoryID
		notifyDormitory := &did
		if kind == "ban" {
			notifyDormitory = nil
		}
		if err := notifications.Send(ctx, tx, []uuid.UUID{userID}, notifications.Event{
			Kind: notifications.KindSanctionLifted, DormitoryID: notifyDormitory,
			Payload: map[string]any{"sanction_id": sanctionID.String(), "kind": kind, "dormitory_id": dormitoryID.String()},
		}, now); err != nil {
			return err
		}
		e := audit.Actor(p.UserID, nil)
		uid := userID
		e.DormitoryID, e.Action, e.TargetType, e.TargetID = &did, "sanction.revoked", "user", &uid
		e.Metadata = map[string]any{"kind": kind, "sanction_id": sanctionID.String()}
		return audit.Write(ctx, tx, e)
	})
	if err != nil {
		return Sanction{}, err
	}
	return s.getSanction(ctx, dormitoryID, sanctionID)
}
