// SPDX-License-Identifier: AGPL-3.0-only
// Copyright (C) 2026 madarlevi

package notifications

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/madarlevi/kolikaja/apps/api/internal/platform/apierror"
	"github.com/madarlevi/kolikaja/apps/api/internal/principal"
)

// Notification is the contract schema Notification.
type Notification struct {
	ID          uuid.UUID       `json:"id"`
	Kind        string          `json:"kind"`
	DormitoryID *uuid.UUID      `json:"dormitory_id"`
	Payload     json.RawMessage `json:"payload"`
	Occurrences int             `json:"occurrences"`
	OccurredAt  time.Time       `json:"occurred_at"`
	ReadAt      *time.Time      `json:"read_at"`
}

// Page is the contract schema NotificationPage.
type Page struct {
	Data       []Notification `json:"data"`
	NextCursor *string        `json:"next_cursor"`
}

// UnreadCount is the contract schema UnreadCount.
type UnreadCount struct {
	Count int `json:"count"`
}

// Service lists and marks the caller's notifications.
type Service struct {
	pool *pgxpool.Pool
	now  func() time.Time
}

// NewService returns the service.
func NewService(pool *pgxpool.Pool, now func() time.Time) *Service {
	return &Service{pool: pool, now: now}
}

// Dormitory notifications are listed only while the user is an active member of a dormitory that
// is not deleted (every query below repeats this condition; SQL is never assembled from parts).

const listQuery = `
	SELECT n.id, n.kind, n.dormitory_id, n.payload, n.occurrences, n.occurred_at, n.read_at
	FROM notifications n
	WHERE n.user_id = $1 AND (NOT $2 OR n.read_at IS NULL)
	  AND ($3::timestamptz IS NULL OR (n.occurred_at, n.id) < ($3, $4))
	  AND (n.dormitory_id IS NULL OR EXISTS (
		  SELECT 1 FROM dormitory_members m JOIN dormitories d ON d.id = m.dormitory_id
		  WHERE m.dormitory_id = n.dormitory_id AND m.user_id = n.user_id AND m.left_at IS NULL AND d.deleted_at IS NULL))
	ORDER BY n.occurred_at DESC, n.id DESC
	LIMIT $5`

const unreadQuery = `
	SELECT count(*)::int FROM notifications n
	WHERE n.user_id = $1 AND n.read_at IS NULL
	  AND (n.dormitory_id IS NULL OR EXISTS (
		  SELECT 1 FROM dormitory_members m JOIN dormitories d ON d.id = m.dormitory_id
		  WHERE m.dormitory_id = n.dormitory_id AND m.user_id = n.user_id AND m.left_at IS NULL AND d.deleted_at IS NULL))`

const markReadQuery = `
	WITH target AS (
		SELECT n.id FROM notifications n
		WHERE n.id = $1 AND n.user_id = $2
		  AND (n.dormitory_id IS NULL OR EXISTS (
			  SELECT 1 FROM dormitory_members m JOIN dormitories d ON d.id = m.dormitory_id
			  WHERE m.dormitory_id = n.dormitory_id AND m.user_id = n.user_id AND m.left_at IS NULL AND d.deleted_at IS NULL))
	), marked AS (
		UPDATE notifications SET read_at = $3
		WHERE id IN (SELECT id FROM target) AND read_at IS NULL
	)
	SELECT EXISTS (SELECT 1 FROM target)`

type cursor struct {
	At time.Time `json:"t"`
	ID uuid.UUID `json:"i"`
}

// List returns the caller's notifications, newest first.
func (s *Service) List(ctx context.Context, p principal.Principal, unreadOnly bool, rawCursor string, limit int) (Page, error) {
	var at *time.Time
	var after *uuid.UUID
	if rawCursor != "" {
		b, err := base64.RawURLEncoding.DecodeString(rawCursor)
		var c cursor
		if err != nil || len(rawCursor) > 200 || json.Unmarshal(b, &c) != nil || c.ID == uuid.Nil {
			return Page{}, apierror.BadRequestf("Invalid cursor.")
		}
		at, after = &c.At, &c.ID
	}
	rows, err := s.pool.Query(ctx, listQuery, p.UserID, unreadOnly, at, after, limit+1)
	if err != nil {
		return Page{}, fmt.Errorf("notifications: list: %w", err)
	}
	defer rows.Close()
	page := Page{Data: []Notification{}}
	for rows.Next() {
		var n Notification
		var payload []byte
		if err := rows.Scan(&n.ID, &n.Kind, &n.DormitoryID, &payload, &n.Occurrences, &n.OccurredAt, &n.ReadAt); err != nil {
			return Page{}, fmt.Errorf("notifications: list scan: %w", err)
		}
		n.Payload = payload
		n.OccurredAt = n.OccurredAt.UTC()
		page.Data = append(page.Data, n)
	}
	if err := rows.Err(); err != nil {
		return Page{}, err
	}
	if len(page.Data) > limit {
		page.Data = page.Data[:limit]
		last := page.Data[limit-1]
		b, _ := json.Marshal(cursor{At: last.OccurredAt, ID: last.ID})
		next := base64.RawURLEncoding.EncodeToString(b)
		page.NextCursor = &next
	}
	return page, nil
}

// Unread counts the caller's unread notifications.
func (s *Service) Unread(ctx context.Context, p principal.Principal) (UnreadCount, error) {
	var c UnreadCount
	err := s.pool.QueryRow(ctx, unreadQuery, p.UserID).Scan(&c.Count)
	if err != nil {
		return c, fmt.Errorf("notifications: unread: %w", err)
	}
	return c, nil
}

// MarkRead marks one of the caller's notifications as read (404 for others' notifications).
func (s *Service) MarkRead(ctx context.Context, p principal.Principal, id uuid.UUID) error {
	var found bool
	err := s.pool.QueryRow(ctx, markReadQuery, id, p.UserID, s.now().UTC()).Scan(&found)
	if err != nil {
		return fmt.Errorf("notifications: mark read: %w", err)
	}
	if !found {
		return apierror.ErrNotFound
	}
	return nil
}

// MarkAllRead marks all of the caller's notifications as read.
func (s *Service) MarkAllRead(ctx context.Context, p principal.Principal) error {
	if _, err := s.pool.Exec(ctx, `UPDATE notifications SET read_at = $2 WHERE user_id = $1 AND read_at IS NULL`,
		p.UserID, s.now().UTC()); err != nil {
		return fmt.Errorf("notifications: mark all read: %w", err)
	}
	return nil
}
