// SPDX-License-Identifier: AGPL-3.0-only
// Copyright (C) 2026 madarlevi

package menus

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/madarlevi/kolikaja/apps/api/internal/audit"
	"github.com/madarlevi/kolikaja/apps/api/internal/authz"
	"github.com/madarlevi/kolikaja/apps/api/internal/photos"
	"github.com/madarlevi/kolikaja/apps/api/internal/platform/apierror"
	"github.com/madarlevi/kolikaja/apps/api/internal/platform/validate"
	"github.com/madarlevi/kolikaja/apps/api/internal/principal"
	"github.com/madarlevi/kolikaja/apps/api/internal/stockphotos"
)

// coverSlot points at the cover fields of one meal of a response.
type coverSlot struct {
	mealID uuid.UUID
	name   string
	mode   *string // the stored mode in, the effective mode out
	pinned *uuid.UUID
	cover  **photos.Ref
	stock  **stockphotos.StockPhoto
}

const photosEnabledQuery = `SELECT photos_enabled FROM dormitories WHERE id = $1 AND deleted_at IS NULL`

// fillCovers chooses the cover of each meal for the viewer (docs/DECISIONS.md T-71, T-73):
//   - photos switched off in the dormitory: no cover and no internet photo;
//   - cover_mode none: no cover and no internet photo;
//   - cover_mode photo: the pinned user photo for every member (API keys: only when approved); a
//     pinned photo that is no longer ready or was declined since falls back to auto (and the
//     effective mode is reported as auto);
//   - auto: the community review chooses; without a user photo the internet photo, if any.
func (s *Service) fillCovers(ctx context.Context, dormitoryID, viewer uuid.UUID, slots []coverSlot) error {
	if len(slots) == 0 {
		return nil
	}
	var on bool
	if err := s.pool.QueryRow(ctx, photosEnabledQuery, dormitoryID).Scan(&on); err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return fmt.Errorf("menus: photos switch: %w", err)
	}
	var pinned []uuid.UUID
	for _, sl := range slots {
		if *sl.mode == "photo" && sl.pinned != nil {
			pinned = append(pinned, *sl.pinned)
		}
	}
	refs := map[uuid.UUID]*photos.Ref{}
	if on && len(pinned) > 0 {
		var err error
		if refs, err = photos.Pinned(ctx, s.pool, dormitoryID, viewer, pinned); err != nil {
			return err
		}
	}
	var auto []uuid.UUID
	for _, sl := range slots {
		if *sl.mode == "photo" {
			if sl.pinned != nil && refs[*sl.pinned] != nil {
				*sl.cover = refs[*sl.pinned]
				continue
			}
			if !on {
				continue
			}
			*sl.mode = "auto"
		}
		if *sl.mode == "auto" {
			auto = append(auto, sl.mealID)
		}
	}
	if !on {
		return nil
	}
	covers, err := photos.Covers(ctx, s.pool, dormitoryID, viewer, auto, s.now())
	if err != nil {
		return err
	}
	var names []string
	for _, sl := range slots {
		if *sl.mode != "auto" {
			continue
		}
		*sl.cover = covers[sl.mealID]
		if *sl.cover == nil {
			names = append(names, sl.name)
		}
	}
	stock, err := s.stockPhotos(ctx, dormitoryID, names)
	if err != nil {
		return err
	}
	for _, sl := range slots {
		if *sl.mode == "auto" && *sl.cover == nil {
			*sl.stock = stock[stockphotos.Key(sl.name)]
		}
	}
	return nil
}

const pinPhotoQuery = `
	SELECT review_state FROM meal_photos WHERE id = $1 AND dormitory_id = $2 AND meal_id = $3 AND status = 'ready'`

const setCoverQuery = `
	UPDATE meals SET cover_mode = $3, cover_photo_id = $4, updated_at = $5
	WHERE id = $1 AND dormitory_id = $2 AND deleted_at IS NULL`

// SetCover sets the moderator's cover choice of a meal (docs/DECISIONS.md T-73).
func (s *Service) SetCover(ctx context.Context, p principal.Principal, dormitoryID, mealID uuid.UUID, req SetCoverRequest) (MealDetail, error) {
	m, _, err := s.member(ctx, p, dormitoryID, authz.RoleModerator)
	if err != nil {
		return MealDetail{}, err
	}
	if err := authz.Writable(ctx, s.pool, p, dormitoryID); err != nil {
		return MealDetail{}, err
	}
	if _, err := s.visibleMeal(ctx, m, dormitoryID, mealID); err != nil {
		return MealDetail{}, err
	}
	var v validate.Collector
	v.OneOf("mode", req.Mode, "auto", "photo", "none")
	var photoID *uuid.UUID
	switch {
	case req.Mode == "photo" && req.PhotoID == nil:
		v.Add("photo_id", "required")
	case req.Mode == "photo":
		photoID = req.PhotoID
	case req.PhotoID != nil:
		v.Add("photo_id", "not_allowed")
	}
	if err := v.Err(); err != nil {
		return MealDetail{}, err
	}
	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if err := authz.RequireLocked(ctx, tx, dormitoryID, p.UserID, authz.RoleModerator); err != nil {
			return err
		}
		if photoID != nil {
			// A ready photo of this meal; a photo the community declined cannot be pinned.
			var state string
			err := tx.QueryRow(ctx, pinPhotoQuery, *photoID, dormitoryID, mealID).Scan(&state)
			if errors.Is(err, pgx.ErrNoRows) || (err == nil && state == "declined") {
				reason := "invalid_value"
				if err == nil {
					reason = "not_allowed"
				}
				var v validate.Collector
				v.Add("photo_id", reason)
				return v.Err()
			}
			if err != nil {
				return fmt.Errorf("menus: pin photo: %w", err)
			}
		}
		tag, err := tx.Exec(ctx, setCoverQuery, mealID, dormitoryID, req.Mode, photoID, s.now().UTC())
		if err != nil {
			return fmt.Errorf("menus: set cover: %w", err)
		}
		if tag.RowsAffected() == 0 {
			return apierror.ErrNotFound
		}
		e := audit.Actor(p.UserID, nil)
		did, mid := dormitoryID, mealID
		e.DormitoryID, e.Action, e.TargetType, e.TargetID = &did, "meal.cover_updated", "meal", &mid
		e.Metadata = map[string]any{"mode": req.Mode}
		if photoID != nil {
			e.Metadata["photo_id"] = photoID.String()
		}
		return audit.Write(ctx, tx, e)
	})
	if err != nil {
		return MealDetail{}, err
	}
	return s.meal(ctx, p, dormitoryID, mealID)
}
