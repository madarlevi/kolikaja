// SPDX-License-Identifier: AGPL-3.0-only
// Copyright (C) 2026 madarlevi

package photos

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"

	"github.com/madarlevi/kolikaja/apps/api/internal/platform/db"
)

// Covers chooses the cover photo of each meal for one viewer (docs/DECISIONS.md T-71), with one
// query for all meals of a response:
//   - a photo in trial is the cover for the viewer when the viewer is in its stable sample
//     (20 %, or 40 % when the uploader has at least 10 approved photos in the dormitory) or is
//     its uploader; the newest such photo wins;
//   - otherwise the best approved photo by rank (see rank) is the cover for everyone;
//   - meals without either get no entry (clients then show the internet photo, if any).
//
// viewer is uuid.Nil for API keys: they only get approved photos.
func Covers(ctx context.Context, q db.Querier, dormitoryID, viewer uuid.UUID, mealIDs []uuid.UUID, now time.Time) (map[uuid.UUID]*Ref, error) {
	out := map[uuid.UUID]*Ref{}
	if len(mealIDs) == 0 {
		return out, nil
	}
	rows, err := q.Query(ctx, coversQuery, dormitoryID, mealIDs, viewer)
	if err != nil {
		return nil, fmt.Errorf("photos: covers: %w", err)
	}
	defer rows.Close()
	type candidate struct {
		ref     Ref
		created time.Time
		rank    rank
	}
	trial := map[uuid.UUID]candidate{}
	approved := map[uuid.UUID]candidate{}
	for rows.Next() {
		var id, mealID, uploader uuid.UUID
		var width, height *int
		var state string
		var likes, dislikes, trusted int
		var created time.Time
		var myVote *string
		if err := rows.Scan(&id, &mealID, &uploader, &width, &height, &state, &likes, &dislikes, &created, &trusted, &myVote); err != nil {
			return nil, fmt.Errorf("photos: covers scan: %w", err)
		}
		if width == nil || height == nil {
			continue
		}
		c := candidate{
			ref: Ref{ID: id, Width: *width, Height: *height, URLs: urlsFor(dormitoryID, id),
				Review: Review{State: state, Likes: likes, Dislikes: dislikes, MyVote: myVote}},
			created: created,
		}
		switch state {
		case StateTrial:
			if viewer == uuid.Nil || (uploader != viewer && !InSample(viewer, id, exposure(trusted))) {
				continue
			}
			if old, ok := trial[mealID]; !ok || created.After(old.created) || (created.Equal(old.created) && id.String() > old.ref.ID.String()) {
				trial[mealID] = c
			}
		case StateApproved:
			c.rank = rankOf(likes, dislikes, *width, *height, created, now, id)
			if old, ok := approved[mealID]; !ok || c.rank.better(old.rank) {
				approved[mealID] = c
			}
		}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	for mealID, c := range approved {
		ref := c.ref
		out[mealID] = &ref
	}
	for mealID, c := range trial {
		ref := c.ref
		out[mealID] = &ref
	}
	return out, nil
}

const pinnedQuery = `
	SELECT p.id, p.width, p.height, p.review_state, p.likes, p.dislikes, v.value
	FROM meal_photos p
	LEFT JOIN photo_votes v ON v.photo_id = p.id AND v.user_id = $3
	WHERE p.dormitory_id = $1 AND p.id = ANY($2) AND p.status = 'ready' AND p.review_state <> 'declined'
	  AND (p.review_state = 'approved' OR $3 <> '00000000-0000-0000-0000-000000000000'::uuid)`

// Pinned returns the photos a moderator pinned as covers (cover_mode photo) that are still ready
// and not declined; members see trial photos too, API keys (viewer uuid.Nil) only approved ones
// (docs/DECISIONS.md T-73).
func Pinned(ctx context.Context, q db.Querier, dormitoryID, viewer uuid.UUID, photoIDs []uuid.UUID) (map[uuid.UUID]*Ref, error) {
	out := map[uuid.UUID]*Ref{}
	if len(photoIDs) == 0 {
		return out, nil
	}
	rows, err := q.Query(ctx, pinnedQuery, dormitoryID, photoIDs, viewer)
	if err != nil {
		return nil, fmt.Errorf("photos: pinned: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var id uuid.UUID
		var width, height *int
		var r Review
		if err := rows.Scan(&id, &width, &height, &r.State, &r.Likes, &r.Dislikes, &r.MyVote); err != nil {
			return nil, fmt.Errorf("photos: pinned scan: %w", err)
		}
		if width == nil || height == nil {
			continue
		}
		out[id] = &Ref{ID: id, Width: *width, Height: *height, URLs: urlsFor(dormitoryID, id), Review: r}
	}
	return out, rows.Err()
}
