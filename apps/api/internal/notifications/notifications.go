// SPDX-License-Identifier: AGPL-3.0-only
// Copyright (C) 2026 madarlevi

// Package notifications writes and lists in-app notifications (docs/ARCHITECTURE.md §9).
// Services call Send inside the transaction of the event; the in-app list is the only channel
// (a push channel can be added behind Send later). Payloads hold identifiers and short display
// texts only, never secrets or other users' private data.
package notifications

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/google/uuid"

	"github.com/madarlevi/kolikaja/apps/api/internal/platform/db"
)

// Notification kinds (contract Notification.kind).
const (
	KindCommentCreated  = "comment.created"
	KindContentRemoved  = "moderation.content_removed"
	KindSanctionApplied = "moderation.sanction_applied"
	KindSanctionLifted  = "moderation.sanction_lifted"
	KindReportResolved  = "moderation.report_resolved"
	KindReportCreated   = "moderation.report_created"
	KindPhotoApproved   = "photo.approved"
	KindPhotoDeclined   = "photo.declined"
	KindUploadBlocked   = "photo.upload_blocked"
)

// Event is one notification for one or more users.
type Event struct {
	Kind string
	// DormitoryID is set for dormitory content; such notifications are listed only while the
	// user is an active member. nil for notifications about the user's own account.
	DormitoryID *uuid.UUID
	Payload     map[string]any
	// GroupKey merges repeated events into one unread notification (occurrences counts them).
	GroupKey string
}

const sendQuery = `
	INSERT INTO notifications (id, user_id, dormitory_id, kind, payload, group_key, created_at, occurred_at)
	SELECT n.id, n.user_id, $3, $4, $5::jsonb, $6, $7, $7
	FROM unnest($1::uuid[], $2::uuid[]) AS n(id, user_id)
	ON CONFLICT (user_id, group_key) WHERE read_at IS NULL AND group_key IS NOT NULL
	DO UPDATE SET occurrences = notifications.occurrences + 1, occurred_at = EXCLUDED.occurred_at,
	              payload = EXCLUDED.payload`

// Send writes the event for each user (duplicates are ignored).
func Send(ctx context.Context, q db.Querier, users []uuid.UUID, e Event, now time.Time) error {
	seen := map[uuid.UUID]bool{}
	ids := make([]uuid.UUID, 0, len(users))
	to := make([]uuid.UUID, 0, len(users))
	for _, u := range users {
		if u == uuid.Nil || seen[u] {
			continue
		}
		seen[u] = true
		id, err := uuid.NewV7()
		if err != nil {
			return err
		}
		ids, to = append(ids, id), append(to, u)
	}
	if len(to) == 0 {
		return nil
	}
	payload := e.Payload
	if payload == nil {
		payload = map[string]any{}
	}
	raw, err := json.Marshal(payload)
	if err != nil {
		return fmt.Errorf("notifications: payload: %w", err)
	}
	var group *string
	if e.GroupKey != "" {
		group = &e.GroupKey
	}
	if _, err := q.Exec(ctx, sendQuery, ids, to, e.DormitoryID, e.Kind, string(raw), group, now.UTC()); err != nil {
		return fmt.Errorf("notifications: send %s: %w", e.Kind, err)
	}
	return nil
}
