// SPDX-License-Identifier: AGPL-3.0-only
// Copyright (C) 2026 madarlevi

package photos

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"net/http"
	"os"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/madarlevi/kolikaja/apps/api/internal/audit"
	"github.com/madarlevi/kolikaja/apps/api/internal/authz"
	"github.com/madarlevi/kolikaja/apps/api/internal/mealwindow"
	"github.com/madarlevi/kolikaja/apps/api/internal/notifications"
	"github.com/madarlevi/kolikaja/apps/api/internal/platform/apierror"
	"github.com/madarlevi/kolikaja/apps/api/internal/platform/db"
	"github.com/madarlevi/kolikaja/apps/api/internal/platform/validate"
	"github.com/madarlevi/kolikaja/apps/api/internal/principal"
)

// Service implements the photo use cases.
type Service struct {
	pool   *pgxpool.Pool
	store  *Store
	proc   *Processor
	now    func() time.Time
	logger *slog.Logger
}

// NewService returns the service. store may be nil when the data directory is unusable; uploads
// and images then answer 503. decodeMemory is the decode budget in bytes (0: the default).
func NewService(pool *pgxpool.Pool, store *Store, now func() time.Time, logger *slog.Logger, decodeMemory int64) *Service {
	return &Service{pool: pool, store: store, proc: NewProcessor(decodeMemory), now: now, logger: logger}
}

var (
	errFeature     = apierror.ForbiddenCode(apierror.FeatureDisabled, "Photos are turned off in this dormitory.")
	errBlocked     = apierror.ForbiddenCode(apierror.PhotoUploadBlocked, "You cannot upload photos in this dormitory for now.")
	errStorage     = apierror.New(http.StatusServiceUnavailable, apierror.ServiceUnavailable, "Photo storage is unavailable. Try again later.")
	errUnsupported = apierror.New(http.StatusUnsupportedMediaType, apierror.UnsupportedMedia, "Only JPEG, PNG and WebP images are accepted.")
	errRejected    = apierror.New(http.StatusUnprocessableEntity, apierror.ImageRejected, "The image cannot be used (unreadable, or larger than 40 megapixels).")
)

// member checks an active membership (users only: photo operations have no API key scope).
func (s *Service) member(ctx context.Context, p principal.Principal, dormitoryID uuid.UUID) (bool, error) {
	m, err := authz.Access(ctx, s.pool, p, dormitoryID, authz.RoleMember)
	if err != nil {
		return false, err
	}
	return authz.AtLeast(m.Role, authz.RoleModerator), nil
}

// CheckUpload runs every check of an upload that does not need the file, so that the handler
// can refuse before reading the body.
func (s *Service) CheckUpload(ctx context.Context, p principal.Principal, dormitoryID, mealID uuid.UUID) error {
	moderator, err := s.member(ctx, p, dormitoryID)
	if err != nil {
		return err
	}
	if err := authz.RequireWritable(ctx, s.pool, dormitoryID, p.UserID); err != nil {
		return err
	}
	info, err := loadMealInfo(ctx, s.pool, dormitoryID, mealID)
	if errors.Is(err, errNotFound) || (err == nil && info.MenuStatus != "published" && !moderator) {
		return apierror.ErrNotFound
	}
	if err != nil {
		return err
	}
	if !info.PhotosEnabled || !info.UploadsEnabled {
		return errFeature
	}
	now := s.now().UTC()
	blocked, err := uploadBlocked(ctx, s.pool, dormitoryID, p.UserID, now)
	if err != nil {
		return err
	}
	if blocked {
		return errBlocked
	}
	loc, err := time.LoadLocation(info.Timezone)
	if err != nil {
		loc = time.UTC
	}
	if open, _ := mealwindow.Open(info.MenuStatus, info.MenuDate, loc, info.RatingWindowDays, now); !open {
		return apierror.ConflictCode(apierror.RatingClosed, "Photos cannot be added to this meal now.")
	}
	if s.store == nil {
		return errStorage
	}
	return nil
}

// Upload checks, processes and stores a photo; it starts in trial.
func (s *Service) Upload(ctx context.Context, p principal.Principal, dormitoryID, mealID uuid.UUID, data []byte) (Photo, error) {
	if err := s.CheckUpload(ctx, p, dormitoryID, mealID); err != nil {
		return Photo{}, err
	}
	contentType := Sniff(data)
	if contentType == "" {
		return Photo{}, errUnsupported
	}
	out, err := s.proc.Process(ctx, data, contentType)
	switch {
	case errors.Is(err, ErrUnsupported):
		return Photo{}, errUnsupported
	case errors.Is(err, ErrRejected):
		return Photo{}, errRejected
	case err != nil:
		return Photo{}, err
	}
	id, err := uuid.NewV7()
	if err != nil {
		return Photo{}, err
	}
	if err := s.store.Save(dormitoryID, id, out.Files); err != nil {
		s.discard(dormitoryID, id, false)
		return Photo{}, err
	}
	now := s.now().UTC()
	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		// Checked again in the transaction: a block may have started while the image was processed.
		blocked, err := uploadBlocked(ctx, tx, dormitoryID, p.UserID, now)
		if err != nil {
			return err
		}
		if blocked {
			return errBlocked
		}
		_, err = tx.Exec(ctx, insertPhotoQuery, id, dormitoryID, mealID, p.UserID, out.ContentType, int64(len(data)), now,
			out.Width, out.Height, out.Size())
		return err
	})
	if err != nil {
		s.discard(dormitoryID, id, false)
		return Photo{}, err
	}
	return s.Get(ctx, p, dormitoryID, id)
}

// Get returns a photo.
func (s *Service) Get(ctx context.Context, p principal.Principal, dormitoryID, photoID uuid.UUID) (Photo, error) {
	moderator, err := s.member(ctx, p, dormitoryID)
	if err != nil {
		return Photo{}, err
	}
	x, err := getPhoto(ctx, s.pool, dormitoryID, photoID, p.UserID, moderator)
	if errors.Is(err, errNotFound) {
		return Photo{}, apierror.ErrNotFound
	}
	if err != nil {
		return Photo{}, err
	}
	return x.toPhoto(dormitoryID, p.UserID, moderator), nil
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

// List returns the photos of a meal (mealID set) or of the dormitory, newest first.
func (s *Service) List(ctx context.Context, p principal.Principal, dormitoryID uuid.UUID, mealID *uuid.UUID, rawCursor string, limit int) (Page, error) {
	moderator, err := s.member(ctx, p, dormitoryID)
	if err != nil {
		return Page{}, err
	}
	at, after, err := parseCursor(rawCursor)
	if err != nil {
		return Page{}, err
	}
	var rows pgx.Rows
	if mealID != nil {
		info, err := loadMealInfo(ctx, s.pool, dormitoryID, *mealID)
		if errors.Is(err, errNotFound) || (err == nil && info.MenuStatus != "published" && !moderator) {
			return Page{}, apierror.ErrNotFound
		}
		if err != nil {
			return Page{}, err
		}
		rows, err = s.pool.Query(ctx, mealPhotosQuery, *mealID, dormitoryID, p.UserID, moderator, at, after, limit+1)
		if err != nil {
			return Page{}, fmt.Errorf("photos: list: %w", err)
		}
	} else {
		rows, err = s.pool.Query(ctx, dormitoryPhotosQuery, dormitoryID, p.UserID, moderator, at, after, limit+1)
		if err != nil {
			return Page{}, fmt.Errorf("photos: list: %w", err)
		}
	}
	defer rows.Close()
	page := Page{Data: []Photo{}}
	for rows.Next() {
		x, err := scanRow(rows)
		if err != nil {
			return Page{}, fmt.Errorf("photos: list scan: %w", err)
		}
		page.Data = append(page.Data, x.toPhoto(dormitoryID, p.UserID, moderator))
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

// Image opens a stored variant of a visible photo. The caller closes the file.
func (s *Service) Image(ctx context.Context, p principal.Principal, dormitoryID, photoID uuid.UUID, variant string) (*os.File, error) {
	if !ValidVariant(variant) {
		return nil, apierror.ErrNotFound
	}
	moderator, err := s.member(ctx, p, dormitoryID)
	if err != nil {
		return nil, err
	}
	if _, err := getPhoto(ctx, s.pool, dormitoryID, photoID, p.UserID, moderator); errors.Is(err, errNotFound) {
		return nil, apierror.ErrNotFound
	} else if err != nil {
		return nil, err
	}
	if s.store == nil {
		return nil, errStorage
	}
	f, err := s.store.Open(dormitoryID, photoID, variant)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, apierror.ErrNotFound
	}
	return f, err
}

// Delete deletes the caller's own photo, or removes another member's photo (moderators and
// above; audit-logged, the uploader is notified and it counts as a bad photo).
func (s *Service) Delete(ctx context.Context, p principal.Principal, dormitoryID, photoID uuid.UUID) error {
	moderator, err := s.member(ctx, p, dormitoryID)
	if err != nil {
		return err
	}
	if err := authz.RequireWritable(ctx, s.pool, dormitoryID, p.UserID); err != nil {
		return err
	}
	x, err := getPhoto(ctx, s.pool, dormitoryID, photoID, p.UserID, moderator)
	if errors.Is(err, errNotFound) {
		return apierror.ErrNotFound
	}
	if err != nil {
		return err
	}
	own := x.UserID == p.UserID
	if !own && !moderator {
		return apierror.Forbiddenf("Only the uploader or a moderator can delete this photo.")
	}
	now := s.now().UTC()
	var evidence bool
	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if own {
			if _, err := tx.Exec(ctx, authorDeleteQuery, photoID, dormitoryID, now, p.UserID); err != nil {
				return fmt.Errorf("photos: delete: %w", err)
			}
		} else {
			removed, err := s.RemoveAsModerator(ctx, tx, dormitoryID, photoID, p.UserID, now)
			if err != nil {
				return err
			}
			if !removed {
				return apierror.ErrNotFound
			}
			e := audit.Actor(p.UserID, nil)
			did, pid := dormitoryID, photoID
			e.DormitoryID, e.Action, e.TargetType, e.TargetID = &did, "photo.removed", "photo", &pid
			e.Metadata = map[string]any{"uploader_id": x.UserID.String(), "meal_id": x.MealID.String()}
			if err := audit.Write(ctx, tx, e); err != nil {
				return err
			}
		}
		return tx.QueryRow(ctx, openReportsQuery, photoID, dormitoryID).Scan(&evidence)
	})
	if err != nil {
		return err
	}
	s.discard(dormitoryID, photoID, evidence)
	return nil
}

// RemoveAsModerator removes a ready photo inside the caller's transaction: the uploader is
// notified and the removal counts as a bad photo for the streak. It reports whether a photo was
// removed. The caller (by) must be a moderator ranked above the uploader's latest role (T-72);
// both memberships are locked. The caller writes the audit entry and calls Discard after the
// commit.
func (s *Service) RemoveAsModerator(ctx context.Context, tx pgx.Tx, dormitoryID, photoID, by uuid.UUID, now time.Time) (bool, error) {
	callerRole, err := authz.LockedRole(ctx, tx, dormitoryID, by)
	if err != nil {
		return false, err
	}
	if !authz.AtLeast(callerRole, authz.RoleModerator) {
		return false, apierror.Forbiddenf("Only moderators can remove photos of other members.")
	}
	var uploader uuid.UUID
	err = tx.QueryRow(ctx, lockReadyPhotoQuery, photoID, dormitoryID).Scan(&uploader)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("photos: lock photo: %w", err)
	}
	uploaderRole, err := authz.LastRole(ctx, tx, dormitoryID, uploader)
	if err != nil {
		return false, err
	}
	if uploader == by || authz.Rank(uploaderRole) >= authz.Rank(callerRole) {
		return false, apierror.Forbiddenf("You can only remove photos of members with a lower role than yours.")
	}
	var mealID uuid.UUID
	var mealName string
	err = tx.QueryRow(ctx, moderatorRemoveQuery, photoID, dormitoryID, now, by).Scan(&uploader, &mealID, &mealName)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("photos: remove: %w", err)
	}
	did := dormitoryID
	if err := notifications.Send(ctx, tx, []uuid.UUID{uploader}, notifications.Event{
		Kind: notifications.KindContentRemoved, DormitoryID: &did,
		Payload: map[string]any{"content_type": "photo", "photo_id": photoID.String(), "meal_id": mealID.String(), "meal_name": mealName},
	}, now); err != nil {
		return false, err
	}
	return true, s.applyStreak(ctx, tx, dormitoryID, uploader, now)
}

// Discard deletes the stored files of a removed photo. With evidence, the large variant is
// kept for the moderators until the photo's reports are resolved.
func (s *Service) Discard(dormitoryID, photoID uuid.UUID, evidence bool) {
	s.discard(dormitoryID, photoID, evidence)
}

func (s *Service) discard(dormitoryID, photoID uuid.UUID, evidence bool) {
	if s.store == nil {
		return
	}
	var keep []string
	if evidence {
		keep = []string{"large"}
	}
	if err := s.store.Remove(dormitoryID, photoID, keep...); err != nil {
		s.logger.Warn("photos: removing files failed", "photo_id", photoID.String(), "error", err)
	}
}

// Vote records the caller's like or dislike and decides a photo in trial after enough votes.
func (s *Service) Vote(ctx context.Context, p principal.Principal, dormitoryID, photoID uuid.UUID, req VoteRequest) (Review, error) {
	var v validate.Collector
	v.OneOf("value", req.Value, "like", "dislike")
	if err := v.Err(); err != nil {
		return Review{}, err
	}
	value := req.Value
	return s.vote(ctx, p, dormitoryID, photoID, &value)
}

// DeleteVote removes the caller's vote (no error when there was none). A decision stays.
func (s *Service) DeleteVote(ctx context.Context, p principal.Principal, dormitoryID, photoID uuid.UUID) error {
	_, err := s.vote(ctx, p, dormitoryID, photoID, nil)
	return err
}

func (s *Service) vote(ctx context.Context, p principal.Principal, dormitoryID, photoID uuid.UUID, value *string) (Review, error) {
	moderator, err := s.member(ctx, p, dormitoryID)
	if err != nil {
		return Review{}, err
	}
	if err := authz.RequireWritable(ctx, s.pool, dormitoryID, p.UserID); err != nil {
		return Review{}, err
	}
	now := s.now().UTC()
	var r Review
	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		var uploader, mealID uuid.UUID
		var state, mealName string
		err := tx.QueryRow(ctx, lockPhotoQuery, photoID, dormitoryID, p.UserID, moderator).Scan(&uploader, &mealID, &state, &mealName)
		if errors.Is(err, pgx.ErrNoRows) {
			return apierror.ErrNotFound
		}
		if err != nil {
			return fmt.Errorf("photos: vote: %w", err)
		}
		if uploader == p.UserID {
			return apierror.Forbiddenf("You cannot vote on your own photo.")
		}
		if value != nil {
			_, err = tx.Exec(ctx, upsertVoteQuery, photoID, dormitoryID, p.UserID, *value, now)
		} else {
			_, err = tx.Exec(ctx, deleteVoteQuery, photoID, dormitoryID, p.UserID)
		}
		if err != nil {
			return fmt.Errorf("photos: vote write: %w", err)
		}
		if err := tx.QueryRow(ctx, recountQuery, photoID, dormitoryID).Scan(&r.Likes, &r.Dislikes, &r.State); err != nil {
			return fmt.Errorf("photos: recount: %w", err)
		}
		r.MyVote = value
		if r.State != StateTrial {
			return nil
		}
		next := decide(r.Likes, r.Dislikes)
		if next == StateTrial {
			return nil
		}
		if _, err := tx.Exec(ctx, decideQuery, photoID, dormitoryID, next, now); err != nil {
			return fmt.Errorf("photos: decide: %w", err)
		}
		r.State = next
		kind := notifications.KindPhotoApproved
		if next == StateDeclined {
			kind = notifications.KindPhotoDeclined
		}
		did := dormitoryID
		if err := notifications.Send(ctx, tx, []uuid.UUID{uploader}, notifications.Event{
			Kind: kind, DormitoryID: &did,
			Payload: map[string]any{"photo_id": photoID.String(), "meal_id": mealID.String(), "meal_name": mealName},
		}, now); err != nil {
			return err
		}
		if next == StateDeclined {
			return s.applyStreak(ctx, tx, dormitoryID, uploader, now)
		}
		return nil
	})
	return r, err
}

// applyStreak blocks photo uploads of the user in the dormitory for 30 days after badStreak bad
// photos in a row (counted since their last photo upload block, so lifting a block also resets
// the streak). It runs in the transaction of the bad outcome.
func (s *Service) applyStreak(ctx context.Context, tx pgx.Tx, dormitoryID, userID uuid.UUID, now time.Time) error {
	if _, err := tx.Exec(ctx, streakLockQuery, "photo-streak:"+dormitoryID.String()+":"+userID.String()); err != nil {
		return fmt.Errorf("photos: streak lock: %w", err)
	}
	rows, err := tx.Query(ctx, outcomesQuery, dormitoryID, userID)
	if err != nil {
		return fmt.Errorf("photos: outcomes: %w", err)
	}
	bad := 0
	for rows.Next() {
		var good bool
		if err := rows.Scan(&good); err != nil {
			rows.Close()
			return fmt.Errorf("photos: outcomes scan: %w", err)
		}
		if good {
			break
		}
		bad++
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	if bad < badStreak {
		return nil
	}
	// Dormitory administrators (by their latest role, as in the other rank rules) are not
	// blocked automatically: nobody in the dormitory ranks above them to lift the block (T-72).
	if role, err := authz.LastRole(ctx, tx, dormitoryID, userID); err != nil || role == authz.RoleAdmin {
		return err
	}
	if blocked, err := uploadBlocked(ctx, tx, dormitoryID, userID, now); err != nil || blocked {
		return err
	}
	return createBlock(ctx, tx, dormitoryID, userID, now)
}

func createBlock(ctx context.Context, q db.Querier, dormitoryID, userID uuid.UUID, now time.Time) error {
	id, err := uuid.NewV7()
	if err != nil {
		return err
	}
	ends := now.Add(blockDuration)
	if _, err := q.Exec(ctx, insertBlockQuery, id, userID, dormitoryID,
		"Three photos in a row were declined or removed.", now, ends); err != nil {
		return fmt.Errorf("photos: block: %w", err)
	}
	did := dormitoryID
	if err := notifications.Send(ctx, q, []uuid.UUID{userID}, notifications.Event{
		Kind: notifications.KindUploadBlocked, DormitoryID: &did,
		Payload: map[string]any{"sanction_id": id.String(), "ends_at": ends.Format(time.RFC3339)},
	}, now); err != nil {
		return err
	}
	uid, sid := userID, id
	return audit.Write(ctx, q, audit.Entry{
		ActorType: audit.ActorSystem, DormitoryID: &did, Action: "sanction.created", TargetType: "user", TargetID: &uid,
		Metadata: map[string]any{"kind": "photo_upload_block", "automatic": true, "sanction_id": sid.String()},
	})
}
