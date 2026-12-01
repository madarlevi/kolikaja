// SPDX-License-Identifier: AGPL-3.0-only
// Copyright (C) 2026 madarlevi

package photos

import (
	"time"

	"github.com/google/uuid"

	"github.com/madarlevi/kolikaja/apps/api/internal/userref"
)

// URLs is the contract schema PhotoUrls: API paths that serve the variants after the
// membership check (cookie or bearer authentication, like every other API call).
type URLs struct {
	Thumb  string `json:"thumb"`
	Medium string `json:"medium"`
	Large  string `json:"large"`
}

func urlsFor(dormitoryID, photoID uuid.UUID) URLs {
	base := "/api/v1/dormitories/" + dormitoryID.String() + "/photos/" + photoID.String() + "/images/"
	return URLs{Thumb: base + "thumb", Medium: base + "medium", Large: base + "large"}
}

// Review is the contract schema PhotoReview.
type Review struct {
	State    string  `json:"state"`
	Likes    int     `json:"likes"`
	Dislikes int     `json:"dislikes"`
	MyVote   *string `json:"my_vote"`
}

// Permissions is the contract schema ContentPermissions.
type Permissions struct {
	CanEdit   bool `json:"can_edit"`
	CanDelete bool `json:"can_delete"`
	CanReport bool `json:"can_report"`
}

// Photo is the contract schema Photo.
type Photo struct {
	ID          uuid.UUID       `json:"id"`
	MealID      uuid.UUID       `json:"meal_id"`
	Author      userref.UserRef `json:"author"`
	Status      string          `json:"status"`
	Width       *int            `json:"width"`
	Height      *int            `json:"height"`
	URLs        *URLs           `json:"urls"`
	CreatedAt   time.Time       `json:"created_at"`
	Permissions Permissions     `json:"permissions"`
	Review      Review          `json:"review"`
}

// Page is the contract schema PhotoPage.
type Page struct {
	Data       []Photo `json:"data"`
	NextCursor *string `json:"next_cursor"`
}

// Ref is the contract schema PhotoRef (a meal's cover).
type Ref struct {
	ID     uuid.UUID `json:"id"`
	Width  int       `json:"width"`
	Height int       `json:"height"`
	URLs   URLs      `json:"urls"`
	Review Review    `json:"review"`
}

// VoteRequest is the contract schema PhotoVoteRequest.
type VoteRequest struct {
	Value string `json:"value"`
}
