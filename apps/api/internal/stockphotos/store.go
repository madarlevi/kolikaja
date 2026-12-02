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
	Source      string
	SourceID    *string
	ImageURL    *string
	ThumbURL    *string
	Width       *int
	Height      *int
	Color       *string
	AuthorName  *string
	AuthorUser  *string
	AuthorURL   *string
	PageURL     *string
	DownloadLoc *string
	LicenseName *string
	LicenseURL  *string
	ImageID     *uuid.UUID
	SearchWords *string
	ChosenBy    *uuid.UUID
	Failures    int
	LastUsedAt  *time.Time
	UpdatedAt   time.Time
}

func (e entry) hasPhoto() bool {
	if e.SourceID == nil || e.Width == nil || e.Height == nil || e.AuthorName == nil || e.PageURL == nil || e.LicenseName == nil {
		return false
	}
	if e.Source == SourceUnsplash {
		return e.ImageURL != nil && e.ThumbURL != nil && e.AuthorUser != nil
	}
	return e.ImageID != nil
}

// shown reports whether the entry's photo is displayed.
func (e entry) shown() bool { return (e.Status == "auto" || e.Status == "chosen") && e.hasPhoto() }

func deref(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}

func (e entry) photo() Photo {
	p := Photo{Source: e.Source, ID: deref(e.SourceID), Color: e.Color, DownloadLocation: deref(e.DownloadLoc),
		ImageURL: deref(e.ImageURL), ThumbURL: deref(e.ThumbURL), AuthorName: deref(e.AuthorName),
		AuthorUsername: deref(e.AuthorUser), AuthorURL: deref(e.AuthorURL), PageURL: deref(e.PageURL),
		LicenseName: deref(e.LicenseName), LicenseURL: e.LicenseURL}
	if e.Width != nil && e.Height != nil {
		p.Width, p.Height = *e.Width, *e.Height
	}
	return p
}

// photoArgs are the photo columns in the order of the write queries ($3 to $18): source,
// source_id, unsplash_id, image_url, thumb_url, width, height, color, author_name,
// author_username, author_url, photo_page_url, download_location, license_name, license_url,
// image_id. Remote image links are stored for Unsplash only; the other sources keep a copy.
func photoArgs(p Photo, imageID *uuid.UUID) []any {
	var unsplashID, imageURL, thumbURL, authorUser, authorURL, download *string
	if p.Source == SourceUnsplash {
		unsplashID, imageURL, thumbURL, authorUser = &p.ID, &p.ImageURL, &p.ThumbURL, &p.AuthorUsername
		if p.DownloadLocation != "" {
			download = &p.DownloadLocation
		}
		imageID = nil
	} else {
		authorURL = &p.AuthorURL
	}
	return []any{p.Source, p.ID, unsplashID, imageURL, thumbURL, p.Width, p.Height, p.Color, p.AuthorName, authorUser,
		authorURL, p.PageURL, download, p.LicenseName, p.LicenseURL, imageID}
}

// Every entry query selects the columns in scanEntry order (written out in full: constant
// queries only, Semgrep rule).

func scanEntry(row pgx.Row) (entry, error) {
	var e entry
	err := row.Scan(&e.DormitoryID, &e.Key, &e.DisplayName, &e.Status, &e.Source, &e.SourceID, &e.ImageURL, &e.ThumbURL,
		&e.Width, &e.Height, &e.Color, &e.AuthorName, &e.AuthorUser, &e.AuthorURL, &e.PageURL, &e.DownloadLoc,
		&e.LicenseName, &e.LicenseURL, &e.ImageID, &e.SearchWords, &e.ChosenBy, &e.Failures, &e.LastUsedAt, &e.UpdatedAt)
	return e, err
}

// dormitorySettings are the dormitory's internet photo switches.
type dormitorySettings struct {
	Enabled bool
	Sources []string
}

// lookupQuery returns the dormitory's switches and the entries of the requested names in one query.
const lookupQuery = `
	SELECT d.stock_photos_enabled AND d.photos_enabled, d.stock_photo_sources, s.name_key IS NOT NULL,
	       s.dormitory_id, s.name_key, s.display_name, s.status, s.source, s.source_id, s.image_url, s.thumb_url,
	       s.width, s.height, s.color, s.author_name, s.author_username, s.author_url, s.photo_page_url,
	       s.download_location, s.license_name, s.license_url, s.image_id, s.search_words, s.chosen_by, s.failures,
	       s.last_used_at, s.updated_at
	FROM dormitories d
	LEFT JOIN stock_photos s ON s.dormitory_id = d.id AND s.name_key = ANY($2)
	WHERE d.id = $1 AND d.deleted_at IS NULL`

// lookup returns the dormitory's switches and its entries for keys.
func lookup(ctx context.Context, q db.Querier, dormitoryID uuid.UUID, keys []string) (dormitorySettings, map[string]entry, error) {
	rows, err := q.Query(ctx, lookupQuery, dormitoryID, keys)
	if err != nil {
		return dormitorySettings{}, nil, fmt.Errorf("stockphotos: lookup: %w", err)
	}
	defer rows.Close()
	var ds dormitorySettings
	out := map[string]entry{}
	for rows.Next() {
		var found bool
		var e entry
		var did *uuid.UUID
		var key, display, status, source *string
		var failures *int
		var updated *time.Time
		if err := rows.Scan(&ds.Enabled, &ds.Sources, &found, &did, &key, &display, &status, &source, &e.SourceID,
			&e.ImageURL, &e.ThumbURL, &e.Width, &e.Height, &e.Color, &e.AuthorName, &e.AuthorUser, &e.AuthorURL,
			&e.PageURL, &e.DownloadLoc, &e.LicenseName, &e.LicenseURL, &e.ImageID, &e.SearchWords, &e.ChosenBy,
			&failures, &e.LastUsedAt, &updated); err != nil {
			return dormitorySettings{}, nil, fmt.Errorf("stockphotos: lookup: %w", err)
		}
		if !found {
			continue
		}
		e.DormitoryID, e.Key, e.DisplayName, e.Status, e.Source = *did, *key, *display, *status, *source
		e.Failures, e.UpdatedAt = *failures, *updated
		out[e.Key] = e
	}
	return ds, out, rows.Err()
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

const getEntryQuery = `
	SELECT s.dormitory_id, s.name_key, s.display_name, s.status, s.source, s.source_id, s.image_url, s.thumb_url,
	       s.width, s.height, s.color, s.author_name, s.author_username, s.author_url, s.photo_page_url,
	       s.download_location, s.license_name, s.license_url, s.image_id, s.search_words, s.chosen_by, s.failures,
	       s.last_used_at, s.updated_at
	FROM stock_photos s WHERE s.dormitory_id = $1 AND s.name_key = $2`

// getActiveEntryQuery is getEntryQuery for background work: only dormitories that exist and
// have the feature switched on.
const getActiveEntryQuery = `
	SELECT s.dormitory_id, s.name_key, s.display_name, s.status, s.source, s.source_id, s.image_url, s.thumb_url,
	       s.width, s.height, s.color, s.author_name, s.author_username, s.author_url, s.photo_page_url,
	       s.download_location, s.license_name, s.license_url, s.image_id, s.search_words, s.chosen_by, s.failures,
	       s.last_used_at, s.updated_at
	FROM stock_photos s JOIN dormitories d ON d.id = s.dormitory_id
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
	UPDATE stock_photos SET status = 'auto', source = $3, source_id = $4, unsplash_id = $5, image_url = $6,
	       thumb_url = $7, width = $8, height = $9, color = $10, author_name = $11, author_username = $12,
	       author_url = $13, photo_page_url = $14, download_location = $15, license_name = $16, license_url = $17,
	       image_id = $18, chosen_by = NULL, checked_at = $19, next_attempt_at = NULL, failures = 0, updated_at = $19
	WHERE dormitory_id = $1 AND name_key = $2 AND status = 'pending'`

// saveAuto reports whether the pick was saved.
func saveAuto(ctx context.Context, q db.Querier, dormitoryID uuid.UUID, key string, p Photo, imageID *uuid.UUID, now time.Time) (bool, error) {
	args := append([]any{dormitoryID, key}, photoArgs(p, imageID)...)
	tag, err := q.Exec(ctx, saveAutoQuery, append(args, now)...)
	if err != nil {
		return false, fmt.Errorf("stockphotos: save: %w", err)
	}
	return tag.RowsAffected() == 1, nil
}

// noneUntilQuery records that nothing suitable was found; the server tries again later.
const noneUntilQuery = `
	UPDATE stock_photos SET status = 'none', source = 'unsplash', source_id = NULL, unsplash_id = NULL, image_url = NULL,
	       thumb_url = NULL, width = NULL, height = NULL, color = NULL, author_name = NULL, author_username = NULL,
	       author_url = NULL, photo_page_url = NULL, download_location = NULL, license_name = NULL, license_url = NULL,
	       image_id = NULL, chosen_by = NULL, checked_at = NULL, next_attempt_at = $3, failures = 0, updated_at = $4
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
	INSERT INTO stock_photos (dormitory_id, name_key, source, source_id, unsplash_id, image_url, thumb_url, width,
	                          height, color, author_name, author_username, author_url, photo_page_url,
	                          download_location, license_name, license_url, image_id, display_name, status,
	                          chosen_by, checked_at, next_attempt_at, failures, last_used_at, created_at, updated_at)
	VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17, $18, $19, 'chosen',
	        $20, $21, NULL, 0, $21, $21, $21)
	ON CONFLICT (dormitory_id, name_key) DO UPDATE SET
	       display_name = EXCLUDED.display_name, status = 'chosen', source = EXCLUDED.source,
	       source_id = EXCLUDED.source_id, unsplash_id = EXCLUDED.unsplash_id, image_url = EXCLUDED.image_url,
	       thumb_url = EXCLUDED.thumb_url, width = EXCLUDED.width, height = EXCLUDED.height, color = EXCLUDED.color,
	       author_name = EXCLUDED.author_name, author_username = EXCLUDED.author_username,
	       author_url = EXCLUDED.author_url, photo_page_url = EXCLUDED.photo_page_url,
	       download_location = EXCLUDED.download_location, license_name = EXCLUDED.license_name,
	       license_url = EXCLUDED.license_url, image_id = EXCLUDED.image_id, chosen_by = EXCLUDED.chosen_by,
	       checked_at = EXCLUDED.checked_at, next_attempt_at = NULL, failures = 0, updated_at = EXCLUDED.updated_at`

func upsertChosen(ctx context.Context, q db.Querier, dormitoryID uuid.UUID, key, display string, p Photo, imageID *uuid.UUID, by uuid.UUID, now time.Time) error {
	args := append([]any{dormitoryID, key}, photoArgs(p, imageID)...)
	if _, err := q.Exec(ctx, upsertChosenQuery, append(args, display, by, now)...); err != nil {
		return fmt.Errorf("stockphotos: choose: %w", err)
	}
	return nil
}

// upsertNoneQuery is a moderator's "no internet photo for this dish": sticky (no retries).
const upsertNoneQuery = `
	INSERT INTO stock_photos (dormitory_id, name_key, display_name, status, chosen_by, last_used_at, created_at, updated_at)
	VALUES ($1, $2, $3, 'none', $4, $5, $5, $5)
	ON CONFLICT (dormitory_id, name_key) DO UPDATE SET
	       display_name = EXCLUDED.display_name, status = 'none', source = 'unsplash', source_id = NULL,
	       unsplash_id = NULL, image_url = NULL, thumb_url = NULL, width = NULL, height = NULL, color = NULL,
	       author_name = NULL, author_username = NULL, author_url = NULL, photo_page_url = NULL,
	       download_location = NULL, license_name = NULL, license_url = NULL, image_id = NULL,
	       chosen_by = EXCLUDED.chosen_by, checked_at = NULL, next_attempt_at = NULL, failures = 0,
	       updated_at = EXCLUDED.updated_at`

// SetNone turns the internet photo of a dish name off in the dormitory, as a moderator's decision
// (kept until a moderator changes it), for example when a report about the photo is upheld. A
// kept copy is removed by the daily sweep.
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

// resetPendingQuery is "auto" from a moderator: forget the choice and search again. $5 tells
// whether the search words change ($6, NULL clears them).
const resetPendingQuery = `
	INSERT INTO stock_photos (dormitory_id, name_key, display_name, status, search_words, last_used_at, created_at, updated_at)
	VALUES ($1, $2, $3, 'pending', CASE WHEN $5 THEN $6::text END, $4, $4, $4)
	ON CONFLICT (dormitory_id, name_key) DO UPDATE SET
	       display_name = EXCLUDED.display_name, status = 'pending', source = 'unsplash', source_id = NULL,
	       unsplash_id = NULL, image_url = NULL, thumb_url = NULL, width = NULL, height = NULL, color = NULL,
	       author_name = NULL, author_username = NULL, author_url = NULL, photo_page_url = NULL,
	       download_location = NULL, license_name = NULL, license_url = NULL, image_id = NULL,
	       search_words = CASE WHEN $5 THEN $6::text ELSE stock_photos.search_words END,
	       chosen_by = NULL, checked_at = NULL, next_attempt_at = NULL, failures = 0, updated_at = EXCLUDED.updated_at`

func resetPending(ctx context.Context, q db.Querier, dormitoryID uuid.UUID, key, display string, now time.Time, setWords bool, words *string) error {
	if _, err := q.Exec(ctx, resetPendingQuery, dormitoryID, key, display, now, setWords, words); err != nil {
		return fmt.Errorf("stockphotos: reset: %w", err)
	}
	return nil
}

// checkedOKQuery records a working photo (and restores a broken choice whose photo is back).
const checkedOKQuery = `
	UPDATE stock_photos SET status = CASE WHEN status = 'broken' THEN 'chosen' ELSE status END,
	       source = $3, source_id = $4, unsplash_id = $5, image_url = $6, thumb_url = $7, width = $8, height = $9,
	       color = $10, author_name = $11, author_username = $12, author_url = $13, photo_page_url = $14,
	       download_location = $15, license_name = $16, license_url = $17, image_id = $18,
	       checked_at = $19, next_attempt_at = NULL, failures = 0, updated_at = $19
	WHERE dormitory_id = $1 AND name_key = $2 AND status IN ('auto', 'chosen', 'broken')`

func checkedOK(ctx context.Context, q db.Querier, dormitoryID uuid.UUID, key string, p Photo, imageID *uuid.UUID, now time.Time) error {
	args := append([]any{dormitoryID, key}, photoArgs(p, imageID)...)
	if _, err := q.Exec(ctx, checkedOKQuery, append(args, now)...); err != nil {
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

// researchQuery sends an automatic pick back to the search (gone, or its source switched off).
const researchQuery = `
	UPDATE stock_photos SET status = 'pending', source = 'unsplash', source_id = NULL, unsplash_id = NULL,
	       image_url = NULL, thumb_url = NULL, width = NULL, height = NULL, color = NULL, author_name = NULL,
	       author_username = NULL, author_url = NULL, photo_page_url = NULL, download_location = NULL,
	       license_name = NULL, license_url = NULL, image_id = NULL, checked_at = NULL, next_attempt_at = NULL,
	       failures = 0, updated_at = $3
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

// dueCheckQuery lists saved photos whose check is due: daily for shown Unsplash photos, monthly
// for kept copies of other sources ($5), soon after a first definite failure or a transient
// error (next_attempt_at), weekly for broken choices.
const dueCheckQuery = `
	SELECT s.dormitory_id, s.name_key, s.status
	FROM stock_photos s JOIN dormitories d ON d.id = s.dormitory_id
	WHERE d.deleted_at IS NULL AND d.stock_photos_enabled
	  AND (s.next_attempt_at IS NULL OR s.next_attempt_at <= $1)
	  AND ((s.status IN ('auto', 'chosen') AND (s.checked_at IS NULL OR s.next_attempt_at <= $1
	         OR s.checked_at <= CASE WHEN s.source = 'unsplash' THEN $2::timestamptz ELSE $5::timestamptz END))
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
	rows, err := q.Query(ctx, dueCheckQuery, now, now.Add(-recheckAfter), now.Add(-recheckBroken), limit, now.Add(-recheckCopy))
	if err != nil {
		return nil, fmt.Errorf("stockphotos: due: %w", err)
	}
	return scanWork(rows)
}

// cleanupQuery deletes automatic entries no menu used for a long time; moderators' decisions
// (chosen, and none with chosen_by) stay. Kept copies go with the daily sweep.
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

// dormitorySettingsQuery are the dormitory's switches (photos off also turns internet photos off).
const dormitorySettingsQuery = `
	SELECT stock_photos_enabled AND photos_enabled, stock_photo_sources FROM dormitories WHERE id = $1 AND deleted_at IS NULL`

func loadSettings(ctx context.Context, q db.Querier, dormitoryID uuid.UUID) (dormitorySettings, error) {
	var ds dormitorySettings
	err := q.QueryRow(ctx, dormitorySettingsQuery, dormitoryID).Scan(&ds.Enabled, &ds.Sources)
	if errors.Is(err, pgx.ErrNoRows) {
		return dormitorySettings{}, nil
	}
	if err != nil {
		return ds, fmt.Errorf("stockphotos: dormitory: %w", err)
	}
	return ds, nil
}

// referencedQuery returns the given image IDs that an entry still uses.
const referencedQuery = `SELECT DISTINCT image_id FROM stock_photos WHERE image_id = ANY($1)`

func referenced(ctx context.Context, q db.Querier, ids []uuid.UUID) (map[uuid.UUID]bool, error) {
	rows, err := q.Query(ctx, referencedQuery, ids)
	if err != nil {
		return nil, fmt.Errorf("stockphotos: images: %w", err)
	}
	defer rows.Close()
	out := map[uuid.UUID]bool{}
	for rows.Next() {
		var id uuid.UUID
		if err := rows.Scan(&id); err != nil {
			return nil, fmt.Errorf("stockphotos: images: %w", err)
		}
		out[id] = true
	}
	return out, rows.Err()
}

// shownImageQuery returns the sources of the dormitory's shown entries that use the image, while
// the dormitory exists and has photos and internet photos switched on and the source enabled.
const shownImageQuery = `
	SELECT s.source FROM stock_photos s JOIN dormitories d ON d.id = s.dormitory_id
	WHERE s.dormitory_id = $1 AND s.image_id = $2 AND s.status IN ('auto', 'chosen')
	  AND d.deleted_at IS NULL AND d.photos_enabled AND d.stock_photos_enabled
	  AND s.source = ANY(d.stock_photo_sources)`

func shownImageSources(ctx context.Context, q db.Querier, dormitoryID, imageID uuid.UUID) ([]string, error) {
	rows, err := q.Query(ctx, shownImageQuery, dormitoryID, imageID)
	if err != nil {
		return nil, fmt.Errorf("stockphotos: image: %w", err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var src string
		if err := rows.Scan(&src); err != nil {
			return nil, fmt.Errorf("stockphotos: image: %w", err)
		}
		out = append(out, src)
	}
	return out, rows.Err()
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
