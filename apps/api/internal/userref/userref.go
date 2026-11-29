// SPDX-License-Identifier: AGPL-3.0-only
// Copyright (C) 2026 madarlevi

// Package userref is the public view of a user inside a shared dormitory (contract UserRef).
package userref

import "github.com/google/uuid"

// UserRef is the contract schema UserRef. Avatars are not implemented yet (always null).
type UserRef struct {
	ID          uuid.UUID `json:"id"`
	DisplayName *string   `json:"display_name"`
	Avatar      *struct{} `json:"avatar"`
	Deleted     bool      `json:"deleted"`
}

// New builds a UserRef; deleted accounts have no display name.
func New(id uuid.UUID, displayName *string, deleted bool) UserRef {
	if deleted {
		displayName = nil
	}
	return UserRef{ID: id, DisplayName: displayName, Deleted: deleted}
}
