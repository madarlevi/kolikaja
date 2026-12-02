// SPDX-License-Identifier: AGPL-3.0-only
// Copyright (C) 2026 madarlevi

package photos

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/madarlevi/kolikaja/apps/api/internal/platform/db"
	"github.com/madarlevi/kolikaja/apps/api/internal/userref"
)

var errNotFound = errors.New("photos: not found")

// Every photo read joins the meal and its menu (not deleted; published unless the caller is a
// moderator, $4) and hides other members' declined photos from members. $3 is the caller (their
// own vote). The column lists are repeated in each constant: SQL is never assembled from parts.

const getPhotoQuery = `
	SELECT p.id, p.meal_id, p.user_id, u.display_name, u.deleted_at IS NOT NULL, p.width, p.height, p.created_at,
	       p.review_state, p.likes, p.dislikes, v.value
	FROM meal_photos p
	JOIN users u ON u.id = p.user_id
	JOIN meals m ON m.id = p.meal_id AND m.dormitory_id = p.dormitory_id AND m.deleted_at IS NULL
	JOIN menus n ON n.id = m.menu_id AND n.dormitory_id = m.dormitory_id AND n.deleted_at IS NULL
	LEFT JOIN photo_votes v ON v.photo_id = p.id AND v.user_id = $3
	WHERE p.id = $1 AND p.dormitory_id = $2 AND p.status = 'ready'
	  AND (n.status = 'published' OR $4)
	  AND (p.review_state <> 'declined' OR p.user_id = $3 OR $4)`

const mealPhotosQuery = `
	SELECT p.id, p.meal_id, p.user_id, u.display_name, u.deleted_at IS NOT NULL, p.width, p.height, p.created_at,
	       p.review_state, p.likes, p.dislikes, v.value
	FROM meal_photos p
	JOIN users u ON u.id = p.user_id
	JOIN meals m ON m.id = p.meal_id AND m.dormitory_id = p.dormitory_id AND m.deleted_at IS NULL
	JOIN menus n ON n.id = m.menu_id AND n.dormitory_id = m.dormitory_id AND n.deleted_at IS NULL
	LEFT JOIN photo_votes v ON v.photo_id = p.id AND v.user_id = $3
	WHERE p.meal_id = $1 AND p.dormitory_id = $2 AND p.status = 'ready'
	  AND (n.status = 'published' OR $4)
	  AND (p.review_state <> 'declined' OR p.user_id = $3 OR $4)
	  AND ($5::timestamptz IS NULL OR (p.created_at, p.id) < ($5, $6))
	ORDER BY p.created_at DESC, p.id DESC
	LIMIT $7`

const dormitoryPhotosQuery = `
	SELECT p.id, p.meal_id, p.user_id, u.display_name, u.deleted_at IS NOT NULL, p.width, p.height, p.created_at,
	       p.review_state, p.likes, p.dislikes, v.value
	FROM meal_photos p
	JOIN users u ON u.id = p.user_id
	JOIN meals m ON m.id = p.meal_id AND m.dormitory_id = p.dormitory_id AND m.deleted_at IS NULL
	JOIN menus n ON n.id = m.menu_id AND n.dormitory_id = m.dormitory_id AND n.deleted_at IS NULL
	LEFT JOIN photo_votes v ON v.photo_id = p.id AND v.user_id = $2
	WHERE p.dormitory_id = $1 AND p.status = 'ready'
	  AND (n.status = 'published' OR $3)
	  AND (p.review_state <> 'declined' OR p.user_id = $2 OR $3)
	  AND ($4::timestamptz IS NULL OR (p.created_at, p.id) < ($4, $5))
	ORDER BY p.created_at DESC, p.id DESC
	LIMIT $6`

// row is a photo as read from the database.
type row struct {
	ID, MealID, UserID uuid.UUID
	AuthorName         *string
	AuthorDeleted      bool
	Width, Height      *int
	CreatedAt          time.Time
	State              string
	Likes, Dislikes    int
	MyVote             *string
}

func scanRow(r pgx.Row) (row, error) {
	var x row
	err := r.Scan(&x.ID, &x.MealID, &x.UserID, &x.AuthorName, &x.AuthorDeleted, &x.Width, &x.Height, &x.CreatedAt,
		&x.State, &x.Likes, &x.Dislikes, &x.MyVote)
	return x, err
}

func (x row) toPhoto(dormitoryID, viewer uuid.UUID, moderator bool) Photo {
	urls := urlsFor(dormitoryID, x.ID)
	own := x.UserID == viewer
	return Photo{
		ID: x.ID, MealID: x.MealID, Author: userref.New(x.UserID, x.AuthorName, x.AuthorDeleted),
		Status: "ready", Width: x.Width, Height: x.Height, URLs: &urls, CreatedAt: x.CreatedAt.UTC(),
		Permissions: Permissions{CanDelete: own || moderator, CanReport: !own},
		Review:      Review{State: x.State, Likes: x.Likes, Dislikes: x.Dislikes, MyVote: x.MyVote},
	}
}

func getPhoto(ctx context.Context, q db.Querier, dormitoryID, photoID, viewer uuid.UUID, moderator bool) (row, error) {
	x, err := scanRow(q.QueryRow(ctx, getPhotoQuery, photoID, dormitoryID, viewer, moderator))
	if errors.Is(err, pgx.ErrNoRows) {
		return x, errNotFound
	}
	if err != nil {
		return x, fmt.Errorf("photos: get: %w", err)
	}
	return x, nil
}

// Uploader returns the uploader and meal of a photo the viewer can see (for reports).
func Uploader(ctx context.Context, q db.Querier, dormitoryID, photoID, viewer uuid.UUID, moderator bool) (uploader, mealID uuid.UUID, found bool, err error) {
	x, err := getPhoto(ctx, q, dormitoryID, photoID, viewer, moderator)
	if errors.Is(err, errNotFound) {
		return uuid.Nil, uuid.Nil, false, nil
	}
	if err != nil {
		return uuid.Nil, uuid.Nil, false, err
	}
	return x.UserID, x.MealID, true, nil
}

// mealInfo is what the upload needs to know about a meal.
type mealInfo struct {
	Name             string
	MenuStatus       string
	MenuDate         time.Time
	Timezone         string
	RatingWindowDays *int
	PhotosEnabled    bool
	UploadsEnabled   bool
}

const mealInfoQuery = `
	SELECT m.name, n.status, n.menu_date, d.timezone, d.rating_window_days, d.photos_enabled, d.user_photo_uploads_enabled
	FROM meals m
	JOIN menus n ON n.id = m.menu_id AND n.dormitory_id = m.dormitory_id AND n.deleted_at IS NULL
	JOIN dormitories d ON d.id = m.dormitory_id AND d.deleted_at IS NULL
	WHERE m.id = $1 AND m.dormitory_id = $2 AND m.deleted_at IS NULL`

func loadMealInfo(ctx context.Context, q db.Querier, dormitoryID, mealID uuid.UUID) (mealInfo, error) {
	var m mealInfo
	err := q.QueryRow(ctx, mealInfoQuery, mealID, dormitoryID).Scan(&m.Name, &m.MenuStatus, &m.MenuDate, &m.Timezone,
		&m.RatingWindowDays, &m.PhotosEnabled, &m.UploadsEnabled)
	if errors.Is(err, pgx.ErrNoRows) {
		return m, errNotFound
	}
	if err != nil {
		return m, fmt.Errorf("photos: meal: %w", err)
	}
	return m, nil
}

const uploadBlockedQuery = `
	SELECT EXISTS (
		SELECT 1 FROM user_sanctions
		WHERE user_id = $1 AND dormitory_id = $2 AND kind = 'photo_upload_block' AND revoked_at IS NULL
		  AND starts_at <= $3 AND (ends_at IS NULL OR ends_at > $3))`

func uploadBlocked(ctx context.Context, q db.Querier, dormitoryID, userID uuid.UUID, now time.Time) (bool, error) {
	var blocked bool
	if err := q.QueryRow(ctx, uploadBlockedQuery, userID, dormitoryID, now).Scan(&blocked); err != nil {
		return false, fmt.Errorf("photos: upload block: %w", err)
	}
	return blocked, nil
}

const insertPhotoQuery = `
	INSERT INTO meal_photos (id, dormitory_id, meal_id, user_id, status, declared_content_type, declared_size_bytes,
	                         upload_expires_at, width, height, stored_size_bytes, created_at, processed_at)
	VALUES ($1, $2, $3, $4, 'ready', $5, $6, $7, $8, $9, $10, $7, $7)`

// lockPhotoQuery loads a photo for a vote and locks it until the transaction ends.
const lockPhotoQuery = `
	SELECT p.user_id, p.meal_id, p.review_state, m.name
	FROM meal_photos p
	JOIN meals m ON m.id = p.meal_id AND m.dormitory_id = p.dormitory_id AND m.deleted_at IS NULL
	JOIN menus n ON n.id = m.menu_id AND n.dormitory_id = m.dormitory_id AND n.deleted_at IS NULL
	WHERE p.id = $1 AND p.dormitory_id = $2 AND p.status = 'ready'
	  AND (n.status = 'published' OR $4)
	  AND (p.review_state <> 'declined' OR p.user_id = $3 OR $4)
	FOR UPDATE OF p`

const upsertVoteQuery = `
	INSERT INTO photo_votes (photo_id, dormitory_id, user_id, value, created_at, updated_at)
	VALUES ($1, $2, $3, $4, $5, $5)
	ON CONFLICT (photo_id, user_id) DO UPDATE SET value = EXCLUDED.value, updated_at = EXCLUDED.updated_at`

const deleteVoteQuery = `DELETE FROM photo_votes WHERE photo_id = $1 AND dormitory_id = $2 AND user_id = $3`

// recountQuery refreshes the cached counts from the votes (inside the vote's transaction).
const recountQuery = `
	UPDATE meal_photos SET
	       likes = (SELECT count(*) FROM photo_votes WHERE photo_id = $1 AND value = 'like'),
	       dislikes = (SELECT count(*) FROM photo_votes WHERE photo_id = $1 AND value = 'dislike')
	WHERE id = $1 AND dormitory_id = $2
	RETURNING likes, dislikes, review_state`

const decideQuery = `
	UPDATE meal_photos SET review_state = $3, decided_at = $4
	WHERE id = $1 AND dormitory_id = $2 AND review_state = 'trial'`

const authorDeleteQuery = `
	UPDATE meal_photos SET status = 'removed', deleted_at = $3, deleted_by = $4, deletion_reason = 'author'
	WHERE id = $1 AND dormitory_id = $2 AND status = 'ready'`

// lockReadyPhotoQuery locks a ready photo and returns its uploader.
const lockReadyPhotoQuery = `
	SELECT user_id FROM meal_photos WHERE id = $1 AND dormitory_id = $2 AND status = 'ready' FOR UPDATE`

const moderatorRemoveQuery = `
	UPDATE meal_photos p SET status = 'removed', deleted_at = $3, deleted_by = $4, deletion_reason = 'moderator'
	FROM meals m
	WHERE p.id = $1 AND p.dormitory_id = $2 AND p.status = 'ready'
	  AND m.id = p.meal_id AND m.dormitory_id = p.dormitory_id
	RETURNING p.user_id, p.meal_id, m.name`

const openReportsQuery = `
	SELECT EXISTS (SELECT 1 FROM reports WHERE target_photo_id = $1 AND dormitory_id = $2 AND status = 'open')`

// streakLockQuery serializes streak checks of one uploader in one dormitory.
const streakLockQuery = `SELECT pg_advisory_xact_lock(hashtextextended($1, 0))`

// outcomesQuery returns the uploader's latest photo outcomes in the dormitory since their last
// photo upload block (newest first): approved photos are good, declined photos and photos
// removed by a moderator are bad. Photos the uploader deleted keep the outcome they had.
const outcomesQuery = `
	SELECT o.good FROM (
		SELECT CASE WHEN p.deletion_reason = 'moderator' THEN false ELSE p.review_state = 'approved' END AS good,
		       CASE WHEN p.deletion_reason = 'moderator' THEN p.deleted_at ELSE p.decided_at END AS at
		FROM meal_photos p
		WHERE p.dormitory_id = $1 AND p.user_id = $2 AND p.status IN ('ready', 'removed')
		  AND (p.deletion_reason = 'moderator' OR p.review_state IN ('approved', 'declined'))
	) o
	WHERE o.at > coalesce((SELECT max(s.created_at) FROM user_sanctions s
	                       WHERE s.user_id = $2 AND s.dormitory_id = $1 AND s.kind = 'photo_upload_block'),
	                      '-infinity'::timestamptz)
	ORDER BY o.at DESC
	LIMIT 3`

const insertBlockQuery = `
	INSERT INTO user_sanctions (id, user_id, dormitory_id, kind, reason, starts_at, ends_at, created_by, created_at)
	VALUES ($1, $2, $3, 'photo_upload_block', $4, $5, $6, NULL, $5)`

// coversQuery returns the cover candidates of meals: ready photos in trial or approved, with the
// number of approved photos of their uploader in the dormitory (trust) and the viewer's vote.
const coversQuery = `
	WITH cand AS (
		SELECT p.id, p.meal_id, p.user_id, p.width, p.height, p.review_state, p.likes, p.dislikes, p.created_at
		FROM meal_photos p
		WHERE p.dormitory_id = $1 AND p.meal_id = ANY($2) AND p.status = 'ready'
		  AND p.review_state IN ('trial', 'approved')
	), trust AS (
		SELECT a.user_id, count(*)::int AS approved
		FROM meal_photos a
		WHERE a.dormitory_id = $1 AND a.status = 'ready' AND a.review_state = 'approved'
		  AND a.user_id IN (SELECT user_id FROM cand)
		GROUP BY a.user_id
	)
	SELECT c.id, c.meal_id, c.user_id, c.width, c.height, c.review_state, c.likes, c.dislikes, c.created_at,
	       coalesce(t.approved, 0), v.value
	FROM cand c
	LEFT JOIN trust t ON t.user_id = c.user_id
	LEFT JOIN photo_votes v ON v.photo_id = c.id AND v.user_id = $3`
