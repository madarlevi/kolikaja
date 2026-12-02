// SPDX-License-Identifier: AGPL-3.0-only
// Copyright (C) 2026 madarlevi

// Package comments implements comments on meals (docs/DECISIONS.md T-73). Every query is scoped by
// dormitory_id after the membership check; the meal must belong to the same dormitory.
package comments

import (
	"time"

	"github.com/google/uuid"

	"github.com/madarlevi/kolikaja/apps/api/internal/userref"
)

// Permissions is the contract schema ContentPermissions.
type Permissions struct {
	CanEdit   bool `json:"can_edit"`
	CanDelete bool `json:"can_delete"`
	CanReport bool `json:"can_report"`
}

// Comment is the contract schema Comment.
type Comment struct {
	ID          uuid.UUID       `json:"id"`
	MealID      uuid.UUID       `json:"meal_id"`
	Author      userref.UserRef `json:"author"`
	Body        string          `json:"body"`
	CreatedAt   time.Time       `json:"created_at"`
	EditedAt    *time.Time      `json:"edited_at"`
	Permissions Permissions     `json:"permissions"`
}

// Page is the contract schema CommentPage.
type Page struct {
	Data       []Comment `json:"data"`
	NextCursor *string   `json:"next_cursor"`
}

// BodyRequest is the contract schema CreateCommentRequest and UpdateCommentRequest.
type BodyRequest struct {
	Body string `json:"body"`
}
