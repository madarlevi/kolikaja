// SPDX-License-Identifier: AGPL-3.0-only
// Copyright (C) 2026 madarlevi

package dormitories

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/madarlevi/kolikaja/apps/api/internal/audit"
	"github.com/madarlevi/kolikaja/apps/api/internal/authz"
	"github.com/madarlevi/kolikaja/apps/api/internal/platform/apierror"
	"github.com/madarlevi/kolikaja/apps/api/internal/platform/db"
	"github.com/madarlevi/kolikaja/apps/api/internal/platform/httpx"
	"github.com/madarlevi/kolikaja/apps/api/internal/platform/validate"
	"github.com/madarlevi/kolikaja/apps/api/internal/principal"
)

// UpdateRequest is the contract schema UpdateDormitoryRequest.
type UpdateRequest struct {
	Slug        httpx.Optional[string] `json:"slug"`
	Name        httpx.Optional[string] `json:"name"`
	Description httpx.Optional[string] `json:"description"`
	City        httpx.Optional[string] `json:"city"`
	Address     httpx.Optional[string] `json:"address"`
	Visibility  httpx.Optional[string] `json:"visibility"`
	JoinPolicy  httpx.Optional[string] `json:"join_policy"`
	Timezone    httpx.Optional[string] `json:"timezone"`
	Settings    *SettingsUpdate        `json:"settings"`
}

// SettingsUpdate is DormitorySettingsInput in a PATCH (rating_window_days may be null).
type SettingsUpdate struct {
	CommentsEnabled  httpx.Optional[bool]     `json:"comments_enabled"`
	PhotosEnabled    httpx.Optional[bool]     `json:"photos_enabled"`
	Uploads          httpx.Optional[bool]     `json:"user_photo_uploads_enabled"`
	StockPhotos      httpx.Optional[bool]     `json:"stock_photos_enabled"`
	Sources          httpx.Optional[[]string] `json:"stock_photo_sources"`
	RatingWindowDays httpx.Optional[int]      `json:"rating_window_days"`
}

func errEmptyUpdate() error {
	var v validate.Collector
	v.Add("body", "required")
	return v.Err()
}

// Update changes dormitory information and settings (administrators).
func (s *Service) Update(ctx context.Context, p principal.Principal, id uuid.UUID, req UpdateRequest) (Dormitory, error) {
	if err := s.adminWriter(ctx, p, id); err != nil {
		return Dormitory{}, err
	}
	cur, err := getDormitory(ctx, s.pool, id)
	if err != nil {
		return Dormitory{}, apierror.ErrNotFound
	}
	d := newDormitory{
		ID: id, Slug: cur.Slug, Name: cur.Name, Description: cur.Description, City: cur.City, Address: cur.Address,
		Visibility: cur.Visibility, JoinPolicy: cur.JoinPolicy, Timezone: cur.Timezone,
		CommentsEnabled: cur.Settings.CommentsEnabled, PhotosEnabled: cur.Settings.PhotosEnabled, RatingWindowDays: cur.Settings.RatingWindowDays,
		StockPhotos: cur.Settings.StockPhotosEnabled, Uploads: cur.Settings.UserPhotoUploadsEnabled, Sources: cur.storedSources,
	}
	var v validate.Collector
	changed := false
	if req.Slug.Set {
		changed = true
		if req.Slug.Null || len(req.Slug.Value) < 3 || len(req.Slug.Value) > 64 || !slugPattern.MatchString(req.Slug.Value) {
			v.Add("slug", "invalid_format")
		}
		d.Slug = req.Slug.Value
	}
	if req.Name.Set {
		changed = true
		d.Name = validate.Text(req.Name.Value)
		if req.Name.Null {
			v.Add("name", "invalid_value")
		}
		v.Length("name", d.Name, 2, 100, false)
	}
	for _, f := range []struct {
		name     string
		in       httpx.Optional[string]
		out      **string
		min, max int
		multi    bool
	}{
		{"description", req.Description, &d.Description, 0, 2000, true},
		{"city", req.City, &d.City, 1, 100, false},
		{"address", req.Address, &d.Address, 1, 200, false},
	} {
		if !f.in.Set {
			continue
		}
		changed = true
		*f.out = optionalText(&v, f.name, f.in.Ptr(), f.min, f.max, f.multi)
	}
	if req.Visibility.Set {
		changed = true
		d.Visibility = req.Visibility.Value
		v.OneOf("visibility", d.Visibility, "public", "private")
	}
	if req.JoinPolicy.Set {
		changed = true
		d.JoinPolicy = req.JoinPolicy.Value
		v.OneOf("join_policy", d.JoinPolicy, "open", "invite_only")
	}
	if d.Visibility == "private" && d.JoinPolicy == "open" {
		v.Add("join_policy", "not_allowed")
	}
	if req.Timezone.Set {
		changed = true
		d.Timezone = req.Timezone.Value
		if _, err := time.LoadLocation(d.Timezone); err != nil || d.Timezone == "" || d.Timezone == "Local" || len(d.Timezone) > 64 {
			v.Add("timezone", "invalid_value")
		}
	}
	if st := req.Settings; st != nil {
		changed = true
		if st.CommentsEnabled.Set && !st.CommentsEnabled.Null {
			d.CommentsEnabled = st.CommentsEnabled.Value
		}
		if st.PhotosEnabled.Set && !st.PhotosEnabled.Null {
			d.PhotosEnabled = st.PhotosEnabled.Value
		}
		if st.StockPhotos.Set && !st.StockPhotos.Null {
			d.StockPhotos = st.StockPhotos.Value
		}
		if st.Uploads.Set && !st.Uploads.Null {
			d.Uploads = st.Uploads.Value
		}
		if st.Sources.Set {
			if st.Sources.Null {
				v.Add("settings.stock_photo_sources", "invalid_value")
			} else if d.Sources = s.validSources(&v, st.Sources.Value); d.Sources == nil {
				d.Sources = cur.storedSources
			}
		}
		if st.RatingWindowDays.Set {
			d.RatingWindowDays = st.RatingWindowDays.Ptr()
			if d.RatingWindowDays != nil && (*d.RatingWindowDays < 1 || *d.RatingWindowDays > 365) {
				v.Add("settings.rating_window_days", "out_of_range")
			}
		}
	}
	if !changed {
		return Dormitory{}, errEmptyUpdate()
	}
	if err := v.Err(); err != nil {
		return Dormitory{}, err
	}
	now := s.now().UTC()
	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `
			UPDATE dormitories SET slug = $2, name = $3, description = $4, city = $5, address = $6, visibility = $7,
			       join_policy = $8, timezone = $9, comments_enabled = $10, photos_enabled = $11, rating_window_days = $12,
			       updated_at = $13, stock_photos_enabled = $14, user_photo_uploads_enabled = $15, stock_photo_sources = $16
			WHERE id = $1 AND deleted_at IS NULL`,
			id, d.Slug, d.Name, d.Description, d.City, d.Address, d.Visibility, d.JoinPolicy, d.Timezone,
			d.CommentsEnabled, d.PhotosEnabled, d.RatingWindowDays, now, d.StockPhotos, d.Uploads, d.Sources)
		if db.Is(err, db.UniqueViolation, "dormitories_slug_key") {
			return errSlugTaken
		}
		if err != nil {
			return fmt.Errorf("dormitories: update: %w", err)
		}
		e := audit.Actor(p.UserID, nil)
		did := id
		e.DormitoryID, e.Action, e.TargetType, e.TargetID = &did, "dormitory.updated", "dormitory", &did
		return audit.Write(ctx, tx, e)
	})
	if errors.Is(err, errSlugTaken) {
		return Dormitory{}, apierror.ConflictCode(apierror.AlreadyExists, "This slug is already used.")
	}
	if err != nil {
		return Dormitory{}, err
	}
	return s.Get(ctx, p, id)
}

// Delete soft-deletes the dormitory after the caller repeated its slug: memberships end and
// API keys and invitations are revoked.
func (s *Service) Delete(ctx context.Context, p principal.Principal, id uuid.UUID, confirmSlug string) error {
	if err := s.adminWriter(ctx, p, id); err != nil {
		return err
	}
	cur, err := getDormitory(ctx, s.pool, id)
	if err != nil {
		return apierror.ErrNotFound
	}
	if confirmSlug != cur.Slug {
		var v validate.Collector
		v.Add("confirm_slug", "incorrect")
		return v.Err()
	}
	now := s.now().UTC()
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `UPDATE dormitories SET deleted_at = $2, deleted_by = $3, updated_at = $2 WHERE id = $1 AND deleted_at IS NULL`,
			id, now, p.UserID); err != nil {
			return fmt.Errorf("dormitories: delete: %w", err)
		}
		if _, err := tx.Exec(ctx, `UPDATE dormitory_members SET left_at = $2, leave_reason = 'dormitory_deleted', updated_at = $2
			WHERE dormitory_id = $1 AND left_at IS NULL`, id, now); err != nil {
			return fmt.Errorf("dormitories: end memberships: %w", err)
		}
		if _, err := tx.Exec(ctx, `UPDATE api_keys SET revoked_at = $2, revoked_by = $3 WHERE dormitory_id = $1 AND revoked_at IS NULL`, id, now, p.UserID); err != nil {
			return fmt.Errorf("dormitories: revoke keys: %w", err)
		}
		if _, err := tx.Exec(ctx, `UPDATE invitations SET revoked_at = $2, revoked_by = $3 WHERE dormitory_id = $1 AND revoked_at IS NULL`, id, now, p.UserID); err != nil {
			return fmt.Errorf("dormitories: revoke invitations: %w", err)
		}
		e := audit.Actor(p.UserID, nil)
		did := id
		e.DormitoryID, e.Action, e.TargetType, e.TargetID = &did, "dormitory.deleted", "dormitory", &did
		return audit.Write(ctx, tx, e)
	})
}

// Leave ends the caller's membership; the last administrator of a dormitory with other
// members must promote someone first (409 last_admin).
func (s *Service) Leave(ctx context.Context, p principal.Principal, id uuid.UUID) error {
	if _, err := authz.Access(ctx, s.pool, p, id, authz.RoleMember); err != nil {
		return err
	}
	now := s.now().UTC()
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if err := lockAdmins(ctx, tx, id); err != nil {
			return err
		}
		// Re-read the role under the lock: it may have changed since the access check.
		m, err := loadMember(ctx, tx, id, p.UserID, true)
		if err != nil {
			return err
		}
		if m.Role == authz.RoleAdmin {
			if err := ensureOtherAdmin(ctx, tx, id, p.UserID, true); err != nil {
				return err
			}
			if err := revokeCredentialsOf(ctx, tx, id, p.UserID, p.UserID, now); err != nil {
				return err
			}
		}
		if _, err := tx.Exec(ctx, `UPDATE dormitory_members SET left_at = $3, leave_reason = 'left', updated_at = $3
			WHERE dormitory_id = $1 AND user_id = $2 AND left_at IS NULL`, id, p.UserID, now); err != nil {
			return fmt.Errorf("dormitories: leave: %w", err)
		}
		if _, err := tx.Exec(ctx, `DELETE FROM notifications WHERE user_id = $1 AND dormitory_id = $2`, p.UserID, id); err != nil {
			return fmt.Errorf("dormitories: notifications: %w", err)
		}
		e := audit.Actor(p.UserID, nil)
		did := id
		e.DormitoryID, e.Action, e.TargetType, e.TargetID = &did, "member.left", "dormitory", &did
		return audit.Write(ctx, tx, e)
	})
}

var errLastAdmin = apierror.ConflictCode(apierror.LastAdmin, "The dormitory needs another administrator first.")

// adminWriter requires an administrator without an active suspension (read-only mode).
func (s *Service) adminWriter(ctx context.Context, p principal.Principal, id uuid.UUID) error {
	if _, err := authz.Access(ctx, s.pool, p, id, authz.RoleAdmin); err != nil {
		return err
	}
	return authz.Writable(ctx, s.pool, p, id)
}

// lockAdmins serializes changes that can remove an administrator (demotion, leaving) per
// dormitory by locking its row, so that two concurrent transactions cannot each count the
// other administrator and leave the dormitory without one. FOR NO KEY UPDATE does not block
// inserts that only reference the dormitory (ratings, menus). Callers take it before any
// member row lock.
func lockAdmins(ctx context.Context, tx pgx.Tx, dormitoryID uuid.UUID) error {
	var one int
	err := tx.QueryRow(ctx, `SELECT 1 FROM dormitories WHERE id = $1 AND deleted_at IS NULL FOR NO KEY UPDATE`, dormitoryID).Scan(&one)
	if errors.Is(err, pgx.ErrNoRows) {
		return apierror.ErrNotFound
	}
	if err != nil {
		return fmt.Errorf("dormitories: lock: %w", err)
	}
	return nil
}

// ensureOtherAdmin fails with last_admin when userID is the only administrator. When
// onlyIfOthers is true, an administrator who is the only member at all may leave. The
// caller holds lockAdmins.
func ensureOtherAdmin(ctx context.Context, q db.Querier, dormitoryID, userID uuid.UUID, onlyIfOthers bool) error {
	var otherAdmins, otherMembers int
	if err := q.QueryRow(ctx, `
		SELECT count(*) FILTER (WHERE role = 'admin')::int, count(*)::int FROM dormitory_members
		WHERE dormitory_id = $1 AND user_id <> $2 AND left_at IS NULL`, dormitoryID, userID).Scan(&otherAdmins, &otherMembers); err != nil {
		return fmt.Errorf("dormitories: admins: %w", err)
	}
	if otherAdmins == 0 && (!onlyIfOthers || otherMembers > 0) {
		return errLastAdmin
	}
	return nil
}

// revokeCredentialsOf revokes the API keys and invitation codes that userID created for the
// dormitory: credentials do not outlive their creator's authority (docs/ARCHITECTURE.md §4.7).
func revokeCredentialsOf(ctx context.Context, q db.Querier, dormitoryID, userID, by uuid.UUID, now time.Time) error {
	if _, err := q.Exec(ctx, `UPDATE api_keys SET revoked_at = $3, revoked_by = $4
		WHERE dormitory_id = $1 AND created_by = $2 AND revoked_at IS NULL`, dormitoryID, userID, now, by); err != nil {
		return fmt.Errorf("dormitories: revoke keys: %w", err)
	}
	if _, err := q.Exec(ctx, `UPDATE invitations SET revoked_at = $3, revoked_by = $4
		WHERE dormitory_id = $1 AND created_by = $2 AND revoked_at IS NULL`, dormitoryID, userID, now, by); err != nil {
		return fmt.Errorf("dormitories: revoke invitations: %w", err)
	}
	return nil
}
