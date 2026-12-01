// SPDX-License-Identifier: AGPL-3.0-only
// Copyright (C) 2026 madarlevi

package stockphotos

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/madarlevi/kolikaja/apps/api/internal/platform/db"
)

// entry is one dictionary row.
type entry struct {
	DormitoryID uuid.UUID
	Key         string
	DisplayName string
	Status      string
	UnsplashID  *string
	ImageURL    *string
	ThumbURL    *string
	Width       *int
	Height      *int
	Color       *string
	AuthorName  *string
	AuthorUser  *string
	PageURL     *string
	DownloadLoc *string
	ChosenBy    *uuid.UUID
	Failures    int
	LastUsedAt  *time.Time
	UpdatedAt   time.Time
}

func (e entry) hasPhoto() bool {
	return e.ImageURL != nil && e.ThumbURL != nil && e.Width != nil && e.Height != nil &&
		e.AuthorName != nil && e.AuthorUser != nil && e.PageURL != nil
}

// shown reports whether the entry's photo is displayed.
func (e entry) shown() bool { return (e.Status == "auto" || e.Status == "chosen") && e.hasPhoto() }

func (e entry) photo() Photo {
	p := Photo{Color: e.Color}
	if e.UnsplashID != nil {
		p.ID = *e.UnsplashID
	}
	if e.DownloadLoc != nil {
		p.DownloadLocation = *e.DownloadLoc
	}
	if e.hasPhoto() {
		p.ImageURL, p.ThumbURL, p.Width, p.Height = *e.ImageURL, *e.ThumbURL, *e.Width, *e.Height
		p.AuthorName, p.AuthorUsername, p.PageURL = *e.AuthorName, *e.AuthorUser, *e.PageURL
	}
	return p
}

// Every entry query selects the columns in scanEntry order (written out in full: constant queries only, Semgrep rule).

func scanEntry(row pgx.Row) (entry, error) {
	var e entry
	err := row.Scan(&e.DormitoryID, &e.Key, &e.DisplayName, &e.Status, &e.UnsplashID, &e.ImageURL, &e.ThumbURL,
		&e.Width, &e.Height, &e.Color, &e.AuthorName, &e.AuthorUser, &e.PageURL, &e.DownloadLoc, &e.ChosenBy,
		&e.Failures, &e.LastUsedAt, &e.UpdatedAt)
	return e, err
}

// lookupQuery returns the dormitory's switch and the entries of the requested names in one query.
const lookupQuery = `
	SELECT d.stock_photos_enabled, s.name_key IS NOT NULL, s.dormitory_id, s.name_key, s.display_name, s.status, s.unsplash_id, s.image_url, s.thumb_url,
	s.width, s.height, s.color, s.author_name, s.author_username, s.photo_page_url, s.download_location,
	s.chosen_by, s.failures, s.last_used_at, s.updated_at
	FROM dormitories d
	LEFT JOIN stock_photos s ON s.dormitory_id = d.id AND s.name_key = ANY($2)
	WHERE d.id = $1 AND d.deleted_at IS NULL`

// lookup returns the dormitory's switch and its entries for keys.
func lookup(ctx context.Context, q db.Querier, dormitoryID uuid.UUID, keys []string) (bool, map[string]entry, error) {
	rows, err := q.Query(ctx, lookupQuery, dormitoryID, keys)
	if err != nil {
		return false, nil, fmt.Errorf("stockphotos: lookup: %w", err)
	}
	defer rows.Close()
	enabled := false
	out := map[string]entry{}
	for rows.Next() {
		var found bool
		var e entry
		var did *uuid.UUID
		var key, display, status *string
		var failures *int
		var updated *time.Time
		if err := rows.Scan(&enabled, &found, &did, &key, &display, &status, &e.UnsplashID, &e.ImageURL, &e.ThumbURL,
			&e.Width, &e.Height, &e.Color, &e.AuthorName, &e.AuthorUser, &e.PageURL, &e.DownloadLoc, &e.ChosenBy,
			&failures, &e.LastUsedAt, &updated); err != nil {
			return false, nil, fmt.Errorf("stockphotos: lookup: %w", err)
		}
		if !found {
			continue
		}
		e.DormitoryID, e.Key, e.DisplayName, e.Status, e.Failures, e.UpdatedAt = *did, *key, *display, *status, *failures, *updated
		out[e.Key] = e
	}
	return enabled, out, rows.Err()
}

// touchQuery refreshes last_used_at, at most once a day per entry.
const touchQuery = `
	UPDATE stock_photos SET last_used_at = $3
	WHERE dormitory_id = $1 AND name_key = ANY($2) AND (last_used_at IS NULL OR last_used_at < $4)`

func touch(ctx context.Context, q db.Querier, dormitoryID uuid.UUID, keys []string, now time.Time) error {
	if _, err := q.Exec(ctx, touchQuery, dormitoryID, keys, now, now.Add(-touchEvery)); err != nil {
		return fmt.Errorf("stockphotos: touch: %w", err)
	}
	return nil
}

const insertPendingQuery = `
	INSERT INTO stock_photos (dormitory_id, name_key, display_name, status, last_used_at, created_at, updated_at)
	SELECT $1, t.k, t.n, 'pending', $4, $4, $4 FROM unnest($2::text[], $3::text[]) AS t(k, n)
	ON CONFLICT (dormitory_id, name_key) DO NOTHING`

func insertPending(ctx context.Context, q db.Querier, dormitoryID uuid.UUID, keys, names []string, now time.Time) error {
	if _, err := q.Exec(ctx, insertPendingQuery, dormitoryID, keys, names, now); err != nil {
		return fmt.Errorf("stockphotos: queue: %w", err)
	}
	return nil
}

const getEntryQuery = `SELECT s.dormitory_id, s.name_key, s.display_name, s.status, s.unsplash_id, s.image_url, s.thumb_url,
	s.width, s.height, s.color, s.author_name, s.author_username, s.photo_page_url, s.download_location,
	s.chosen_by, s.failures, s.last_used_at, s.updated_at FROM stock_photos s WHERE s.dormitory_id = $1 AND s.name_key = $2`

// getActiveEntryQuery is getEntryQuery for background work: only dormitories that exist and
// have the feature switched on.
const getActiveEntryQuery = `
	SELECT s.dormitory_id, s.name_key, s.display_name, s.status, s.unsplash_id, s.image_url, s.thumb_url,
	s.width, s.height, s.color, s.author_name, s.author_username, s.photo_page_url, s.download_location,
	s.chosen_by, s.failures, s.last_used_at, s.updated_at FROM stock_photos s JOIN dormitories d ON d.id = s.dormitory_id
	WHERE s.dormitory_id = $1 AND s.name_key = $2 AND d.deleted_at IS NULL AND d.stock_photos_enabled`

var errNoEntry = errors.New("stockphotos: no entry")

func getEntry(ctx context.Context, q db.Querier, query string, dormitoryID uuid.UUID, key string) (entry, error) {
	e, err := scanEntry(q.QueryRow(ctx, query, dormitoryID, key))
	if errors.Is(err, pgx.ErrNoRows) {
		return e, errNoEntry
	}
	if err != nil {
		return e, fmt.Errorf("stockphotos: entry: %w", err)
	}
	return e, nil
}

// saveAutoQuery stores the server's pick, unless a moderator decided in the meantime.
const saveAutoQuery = `
	UPDATE stock_photos SET status = 'auto', unsplash_id = $3, image_url = $4, thumb_url = $5, width = $6, height = $7,
	       color = $8, author_name = $9, author_username = $10, photo_page_url = $11, download_location = $12,
	       chosen_by = NULL, checked_at = $13, next_attempt_at = NULL, failures = 0, updated_at = $13
	WHERE dormitory_id = $1 AND name_key = $2 AND status = 'pending'`

func saveAuto(ctx context.Context, q db.Querier, dormitoryID uuid.UUID, key string, p Photo, now time.Time) error {
	_, err := q.Exec(ctx, saveAutoQuery, dormitoryID, key, p.ID, p.ImageURL, p.ThumbURL, p.Width, p.Height, p.Color,
		p.AuthorName, p.AuthorUsername, p.PageURL, p.DownloadLocation, now)
	if err != nil {
		return fmt.Errorf("stockphotos: save: %w", err)
	}
	return nil
}

// noneUntilQuery records that nothing suitable was found; the server tries again later.
const noneUntilQuery = `
	UPDATE stock_photos SET status = 'none', unsplash_id = NULL, image_url = NULL, thumb_url = NULL, width = NULL,
	       height = NULL, color = NULL, author_name = NULL, author_username = NULL, photo_page_url = NULL,
	       download_location = NULL, chosen_by = NULL, checked_at = NULL, next_attempt_at = $3, failures = 0,
	       updated_at = $4
	WHERE dormitory_id = $1 AND name_key = $2 AND status = 'pending'`

func noneUntil(ctx context.Context, q db.Querier, dormitoryID uuid.UUID, key string, retry, now time.Time) error {
	if _, err := q.Exec(ctx, noneUntilQuery, dormitoryID, key, retry, now); err != nil {
		return fmt.Errorf("stockphotos: none: %w", err)
	}
	return nil
}

// retryAtQuery postpones the next search or link check (transient failure, backoff).
const retryAtQuery = `UPDATE stock_photos SET next_attempt_at = $3 WHERE dormitory_id = $1 AND name_key = $2`

func retryAt(ctx context.Context, q db.Querier, dormitoryID uuid.UUID, key string, at time.Time) error {
	if _, err := q.Exec(ctx, retryAtQuery, dormitoryID, key, at); err != nil {
		return fmt.Errorf("stockphotos: retry: %w", err)
	}
	return nil
}

// reopenQuery turns an automatic "none" whose retry time has come back into a pending search.
const reopenQuery = `
	UPDATE stock_photos SET status = 'pending', next_attempt_at = NULL, updated_at = $3
	WHERE dormitory_id = $1 AND name_key = $2 AND status = 'none' AND chosen_by IS NULL`

func reopen(ctx context.Context, q db.Querier, dormitoryID uuid.UUID, key string, now time.Time) error {
	if _, err := q.Exec(ctx, reopenQuery, dormitoryID, key, now); err != nil {
		return fmt.Errorf("stockphotos: reopen: %w", err)
	}
	return nil
}

const upsertChosenQuery = `
	INSERT INTO stock_photos (dormitory_id, name_key, display_name, status, unsplash_id, image_url, thumb_url, width,
	                          height, color, author_name, author_username, photo_page_url, download_location,
	                          chosen_by, checked_at, next_attempt_at, failures, last_used_at, created_at, updated_at)
	VALUES ($1, $2, $3, 'chosen', $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, NULL, 0, $15, $15, $15)
	ON CONFLICT (dormitory_id, name_key) DO UPDATE SET
	       display_name = EXCLUDED.display_name, status = 'chosen', unsplash_id = EXCLUDED.unsplash_id,
	       image_url = EXCLUDED.image_url, thumb_url = EXCLUDED.thumb_url, width = EXCLUDED.width,
	       height = EXCLUDED.height, color = EXCLUDED.color, author_name = EXCLUDED.author_name,
	       author_username = EXCLUDED.author_username, photo_page_url = EXCLUDED.photo_page_url,
	       download_location = EXCLUDED.download_location, chosen_by = EXCLUDED.chosen_by,
	       checked_at = EXCLUDED.checked_at, next_attempt_at = NULL, failures = 0, updated_at = EXCLUDED.updated_at`

func upsertChosen(ctx context.Context, q db.Querier, dormitoryID uuid.UUID, key, display string, p Photo, by uuid.UUID, now time.Time) error {
	_, err := q.Exec(ctx, upsertChosenQuery, dormitoryID, key, display, p.ID, p.ImageURL, p.ThumbURL, p.Width, p.Height,
		p.Color, p.AuthorName, p.AuthorUsername, p.PageURL, p.DownloadLocation, by, now)
	if err != nil {
		return fmt.Errorf("stockphotos: choose: %w", err)
	}
	return nil
}

// upsertNoneQuery is a moderator's "no internet photo for this dish": sticky (no retries).
const upsertNoneQuery = `
	INSERT INTO stock_photos (dormitory_id, name_key, display_name, status, chosen_by, last_used_at, created_at, updated_at)
	VALUES ($1, $2, $3, 'none', $4, $5, $5, $5)
	ON CONFLICT (dormitory_id, name_key) DO UPDATE SET
	       display_name = EXCLUDED.display_name, status = 'none', unsplash_id = NULL, image_url = NULL,
	       thumb_url = NULL, width = NULL, height = NULL, color = NULL, author_name = NULL, author_username = NULL,
	       photo_page_url = NULL, download_location = NULL, chosen_by = EXCLUDED.chosen_by, checked_at = NULL,
	       next_attempt_at = NULL, failures = 0, updated_at = EXCLUDED.updated_at`

// SetNone turns the internet photo of a dish name off in the dormitory, as a moderator's decision
// (kept until a moderator changes it), for example when a report about the photo is upheld.
func SetNone(ctx context.Context, q db.Querier, dormitoryID uuid.UUID, dishName string, by uuid.UUID, now time.Time) error {
	key := Key(dishName)
	if key == "" {
		return nil
	}
	return upsertNone(ctx, q, dormitoryID, key, dishName, by, now)
}

func upsertNone(ctx context.Context, q db.Querier, dormitoryID uuid.UUID, key, display string, by uuid.UUID, now time.Time) error {
	if _, err := q.Exec(ctx, upsertNoneQuery, dormitoryID, key, display, by, now); err != nil {
		return fmt.Errorf("stockphotos: none: %w", err)
	}
	return nil
}

// resetPendingQuery is "auto" from a moderator: forget the choice and search again.
const resetPendingQuery = `
	INSERT INTO stock_photos (dormitory_id, name_key, display_name, status, last_used_at, created_at, updated_at)
	VALUES ($1, $2, $3, 'pending', $4, $4, $4)
	ON CONFLICT (dormitory_id, name_key) DO UPDATE SET
	       display_name = EXCLUDED.display_name, status = 'pending', unsplash_id = NULL, image_url = NULL,
	       thumb_url = NULL, width = NULL, height = NULL, color = NULL, author_name = NULL, author_username = NULL,
	       photo_page_url = NULL, download_location = NULL, chosen_by = NULL, checked_at = NULL,
	       next_attempt_at = NULL, failures = 0, updated_at = EXCLUDED.updated_at`

func resetPending(ctx context.Context, q db.Querier, dormitoryID uuid.UUID, key, display string, now time.Time) error {
	if _, err := q.Exec(ctx, resetPendingQuery, dormitoryID, key, display, now); err != nil {
		return fmt.Errorf("stockphotos: reset: %w", err)
	}
	return nil
}

// checkedOKQuery records a working link (and restores a broken choice whose photo is back).
const checkedOKQuery = `
	UPDATE stock_photos SET status = CASE WHEN status = 'broken' THEN 'chosen' ELSE status END,
	       image_url = $3, thumb_url = $4, width = $5, height = $6, color = $7, author_name = $8,
	       author_username = $9, photo_page_url = $10, download_location = $11,
	       checked_at = $12, next_attempt_at = NULL, failures = 0, updated_at = $12
	WHERE dormitory_id = $1 AND name_key = $2 AND status IN ('auto', 'chosen', 'broken')`

func checkedOK(ctx context.Context, q db.Querier, dormitoryID uuid.UUID, key string, p Photo, now time.Time) error {
	_, err := q.Exec(ctx, checkedOKQuery, dormitoryID, key, p.ImageURL, p.ThumbURL, p.Width, p.Height, p.Color,
		p.AuthorName, p.AuthorUsername, p.PageURL, p.DownloadLocation, now)
	if err != nil {
		return fmt.Errorf("stockphotos: checked: %w", err)
	}
	return nil
}

// goneOnceQuery counts a definite failure; the entry stays until the second one.
const goneOnceQuery = `
	UPDATE stock_photos SET failures = failures + 1, next_attempt_at = $3
	WHERE dormitory_id = $1 AND name_key = $2 AND status IN ('auto', 'chosen')`

func goneOnce(ctx context.Context, q db.Querier, dormitoryID uuid.UUID, key string, recheck time.Time) error {
	if _, err := q.Exec(ctx, goneOnceQuery, dormitoryID, key, recheck); err != nil {
		return fmt.Errorf("stockphotos: gone: %w", err)
	}
	return nil
}

// researchQuery sends a gone automatic pick back to the search.
const researchQuery = `
	UPDATE stock_photos SET status = 'pending', unsplash_id = NULL, image_url = NULL, thumb_url = NULL, width = NULL,
	       height = NULL, color = NULL, author_name = NULL, author_username = NULL, photo_page_url = NULL,
	       download_location = NULL, checked_at = NULL, next_attempt_at = NULL, failures = 0, updated_at = $3
	WHERE dormitory_id = $1 AND name_key = $2 AND status = 'auto'`

func research(ctx context.Context, q db.Querier, dormitoryID uuid.UUID, key string, now time.Time) error {
	if _, err := q.Exec(ctx, researchQuery, dormitoryID, key, now); err != nil {
		return fmt.Errorf("stockphotos: research: %w", err)
	}
	return nil
}

// markBrokenQuery: a moderator's photo is gone; re-checked weekly and restored if it returns.
const markBrokenQuery = `
	UPDATE stock_photos SET status = 'broken', checked_at = $3, next_attempt_at = NULL, failures = 0, updated_at = $3
	WHERE dormitory_id = $1 AND name_key = $2 AND status IN ('chosen', 'broken')`

func markBroken(ctx context.Context, q db.Querier, dormitoryID uuid.UUID, key string, now time.Time) error {
	if _, err := q.Exec(ctx, markBrokenQuery, dormitoryID, key, now); err != nil {
		return fmt.Errorf("stockphotos: broken: %w", err)
	}
	return nil
}

// dueSearchQuery lists names waiting for a search (or an automatic retry) in enabled
// dormitories, taking the dormitories in turn.
const dueSearchQuery = `
	SELECT dormitory_id, name_key, status FROM (
	    SELECT s.dormitory_id, s.name_key, s.status, s.updated_at,
	           row_number() OVER (PARTITION BY s.dormitory_id ORDER BY s.updated_at, s.name_key) AS turn
	    FROM stock_photos s JOIN dormitories d ON d.id = s.dormitory_id
	    WHERE d.deleted_at IS NULL AND d.stock_photos_enabled
	      AND ((s.status = 'pending' AND (s.next_attempt_at IS NULL OR s.next_attempt_at <= $1))
	        OR (s.status = 'none' AND s.chosen_by IS NULL AND s.next_attempt_at <= $1))
	) t
	ORDER BY turn, updated_at, dormitory_id
	LIMIT $2`

// dueCheckQuery lists saved photos whose link check is due: daily for shown photos, soon after
// a first definite failure or a transient error (next_attempt_at), weekly for broken choices.
const dueCheckQuery = `
	SELECT s.dormitory_id, s.name_key, s.status
	FROM stock_photos s JOIN dormitories d ON d.id = s.dormitory_id
	WHERE d.deleted_at IS NULL AND d.stock_photos_enabled
	  AND (s.next_attempt_at IS NULL OR s.next_attempt_at <= $1)
	  AND ((s.status IN ('auto', 'chosen') AND (s.checked_at IS NULL OR s.checked_at <= $2 OR s.next_attempt_at <= $1))
	    OR (s.status = 'broken' AND s.checked_at <= $3))
	ORDER BY s.checked_at NULLS FIRST
	LIMIT $4`

type work struct {
	DormitoryID uuid.UUID
	Key         string
	Status      string
}

func scanWork(rows pgx.Rows) ([]work, error) {
	defer rows.Close()
	var out []work
	for rows.Next() {
		var w work
		if err := rows.Scan(&w.DormitoryID, &w.Key, &w.Status); err != nil {
			return nil, fmt.Errorf("stockphotos: due: %w", err)
		}
		out = append(out, w)
	}
	return out, rows.Err()
}

func dueSearches(ctx context.Context, q db.Querier, now time.Time, limit int) ([]work, error) {
	rows, err := q.Query(ctx, dueSearchQuery, now, limit)
	if err != nil {
		return nil, fmt.Errorf("stockphotos: due: %w", err)
	}
	return scanWork(rows)
}

func dueChecks(ctx context.Context, q db.Querier, now time.Time, limit int) ([]work, error) {
	rows, err := q.Query(ctx, dueCheckQuery, now, now.Add(-recheckAfter), now.Add(-recheckBroken), limit)
	if err != nil {
		return nil, fmt.Errorf("stockphotos: due: %w", err)
	}
	return scanWork(rows)
}

// cleanupQuery deletes automatic entries no menu used for a long time; moderators' decisions
// (chosen, and none with chosen_by) stay.
const cleanupQuery = `
	DELETE FROM stock_photos
	WHERE (status IN ('auto', 'pending') OR (status = 'none' AND chosen_by IS NULL))
	  AND coalesce(last_used_at, created_at) < $1`

func cleanup(ctx context.Context, q db.Querier, before time.Time) (int64, error) {
	tag, err := q.Exec(ctx, cleanupQuery, before)
	if err != nil {
		return 0, fmt.Errorf("stockphotos: cleanup: %w", err)
	}
	return tag.RowsAffected(), nil
}

// dormitoryEnabledQuery is the dormitory's switch (false for deleted dormitories).
const dormitoryEnabledQuery = `SELECT stock_photos_enabled FROM dormitories WHERE id = $1 AND deleted_at IS NULL`

func dormitoryEnabled(ctx context.Context, q db.Querier, dormitoryID uuid.UUID) (bool, error) {
	var on bool
	err := q.QueryRow(ctx, dormitoryEnabledQuery, dormitoryID).Scan(&on)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("stockphotos: dormitory: %w", err)
	}
	return on, nil
}

// mealNamesQuery lists the distinct names of the dormitory's current dishes (non-deleted meals
// of non-deleted menus); the API compares their keys in Go because lower() depends on the
// database locale.
const mealNamesQuery = `
	SELECT DISTINCT m.name FROM meals m
	JOIN menus mn ON mn.id = m.menu_id AND mn.dormitory_id = m.dormitory_id
	WHERE m.dormitory_id = $1 AND m.deleted_at IS NULL AND mn.deleted_at IS NULL`

// dishExists reports whether a dish with this key is on a menu of the dormitory.
func dishExists(ctx context.Context, q db.Querier, dormitoryID uuid.UUID, key string) (bool, error) {
	rows, err := q.Query(ctx, mealNamesQuery, dormitoryID)
	if err != nil {
		return false, fmt.Errorf("stockphotos: dishes: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return false, fmt.Errorf("stockphotos: dishes: %w", err)
		}
		if Key(name) == key {
			return true, nil
		}
	}
	return false, rows.Err()
}
