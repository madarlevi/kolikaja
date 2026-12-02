// SPDX-License-Identifier: AGPL-3.0-only
// Copyright (C) 2026 madarlevi

package comments

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/madarlevi/kolikaja/apps/api/internal/platform/db"
)

var errNotFound = errors.New("comments: not found")

// mealInfo is what the comment operations need to know about a meal.
type mealInfo struct {
	Name            string
	MenuStatus      string
	CommentsEnabled bool
}

const mealInfoQuery = `
	SELECT m.name, n.status, d.comments_enabled
	FROM meals m
	JOIN menus n ON n.id = m.menu_id AND n.dormitory_id = m.dormitory_id AND n.deleted_at IS NULL
	JOIN dormitories d ON d.id = m.dormitory_id AND d.deleted_at IS NULL
	WHERE m.id = $1 AND m.dormitory_id = $2 AND m.deleted_at IS NULL`

func loadMeal(ctx context.Context, q db.Querier, dormitoryID, mealID uuid.UUID) (mealInfo, error) {
	var m mealInfo
	err := q.QueryRow(ctx, mealInfoQuery, mealID, dormitoryID).Scan(&m.Name, &m.MenuStatus, &m.CommentsEnabled)
	if errors.Is(err, pgx.ErrNoRows) {
		return m, errNotFound
	}
	if err != nil {
		return m, fmt.Errorf("comments: meal: %w", err)
	}
	return m, nil
}

// row is a comment with what the permissions need: the author's latest role in the dormitory
// (current or former membership; ” when there was none).
type row struct {
	ID          uuid.UUID
	MealID      uuid.UUID
	UserID      uuid.UUID
	DisplayName *string
	Deleted     bool
	Body        string
	CreatedAt   time.Time
	EditedAt    *time.Time
	AuthorRole  string
}

// Every comment query selects the columns in scanRow order. $1 is the dormitory.
const listQuery = `
	SELECT c.id, c.meal_id, c.user_id, u.display_name, u.deleted_at IS NOT NULL, c.body, c.created_at, c.edited_at,
	       coalesce((SELECT dm.role FROM dormitory_members dm WHERE dm.dormitory_id = c.dormitory_id AND dm.user_id = c.user_id
	                 ORDER BY dm.joined_at DESC LIMIT 1), '')
	FROM comments c
	JOIN users u ON u.id = c.user_id
	WHERE c.dormitory_id = $1 AND c.meal_id = $2 AND c.deleted_at IS NULL
	  AND ($3::timestamptz IS NULL OR (c.created_at, c.id) < ($3, $4))
	ORDER BY c.created_at DESC, c.id DESC
	LIMIT $5`

// getQuery returns a live comment of a visible meal ($3: the caller may see drafts).
const getQuery = `
	SELECT c.id, c.meal_id, c.user_id, u.display_name, u.deleted_at IS NOT NULL, c.body, c.created_at, c.edited_at,
	       coalesce((SELECT dm.role FROM dormitory_members dm WHERE dm.dormitory_id = c.dormitory_id AND dm.user_id = c.user_id
	                 ORDER BY dm.joined_at DESC LIMIT 1), '')
	FROM comments c
	JOIN users u ON u.id = c.user_id
	JOIN meals m ON m.id = c.meal_id AND m.dormitory_id = c.dormitory_id AND m.deleted_at IS NULL
	JOIN menus n ON n.id = m.menu_id AND n.dormitory_id = m.dormitory_id AND n.deleted_at IS NULL
	WHERE c.dormitory_id = $1 AND c.id = $2 AND c.deleted_at IS NULL AND (n.status = 'published' OR $3)`

func scanRow(r pgx.Row) (row, error) {
	var x row
	err := r.Scan(&x.ID, &x.MealID, &x.UserID, &x.DisplayName, &x.Deleted, &x.Body, &x.CreatedAt, &x.EditedAt, &x.AuthorRole)
	return x, err
}

func getComment(ctx context.Context, q db.Querier, dormitoryID, commentID uuid.UUID, drafts bool) (row, error) {
	x, err := scanRow(q.QueryRow(ctx, getQuery, dormitoryID, commentID, drafts))
	if errors.Is(err, pgx.ErrNoRows) {
		return x, errNotFound
	}
	if err != nil {
		return x, fmt.Errorf("comments: get: %w", err)
	}
	return x, nil
}

const insertQuery = `
	INSERT INTO comments (id, dormitory_id, meal_id, user_id, body, created_at, updated_at)
	VALUES ($1, $2, $3, $4, $5, $6, $6)`

// earlierCommentersQuery: active members (other than the author) with a live comment on the meal.
const earlierCommentersQuery = `
	SELECT DISTINCT c.user_id FROM comments c
	JOIN dormitory_members dm ON dm.dormitory_id = c.dormitory_id AND dm.user_id = c.user_id AND dm.left_at IS NULL
	WHERE c.dormitory_id = $1 AND c.meal_id = $2 AND c.deleted_at IS NULL AND c.user_id <> $3`

// updateQuery edits the author's own comment while the edit window is open ($5: oldest created_at).
const updateQuery = `
	UPDATE comments SET body = $4, edited_at = $6, updated_at = $6
	WHERE dormitory_id = $1 AND id = $2 AND user_id = $3 AND deleted_at IS NULL AND created_at >= $5`

const authorDeleteQuery = `
	UPDATE comments SET body = NULL, deleted_at = $4, deleted_by = $3, deletion_reason = 'author', updated_at = $4
	WHERE dormitory_id = $1 AND id = $2 AND user_id = $3 AND deleted_at IS NULL`

// moderatorDeleteQuery keeps the body for open reports and the audit trail.
const moderatorDeleteQuery = `
	UPDATE comments SET deleted_at = $4, deleted_by = $3, deletion_reason = 'moderator', updated_at = $4
	WHERE dormitory_id = $1 AND id = $2 AND deleted_at IS NULL
	RETURNING user_id, meal_id`
