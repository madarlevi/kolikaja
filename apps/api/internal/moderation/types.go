// SPDX-License-Identifier: AGPL-3.0-only
// Copyright (C) 2026 madarlevi

// Package moderation implements reports and dormitory sanctions (docs/ARCHITECTURE.md §5.4, §10;
// docs/DECISIONS.md T-71). A report is visible only to members whose role is higher than the
// current role of its subject; nobody sees reports about themselves. Reports on internet photos
// (stock_photo) have no subject and go to the moderators and administrators.
package moderation

import (
	"time"

	"github.com/google/uuid"

	"github.com/madarlevi/kolikaja/apps/api/internal/userref"
)

// Report is the contract schema Report.
type Report struct {
	ID          uuid.UUID       `json:"id"`
	DormitoryID uuid.UUID       `json:"dormitory_id"`
	Reporter    userref.UserRef `json:"reporter"`
	TargetType  string          `json:"target_type"`
	TargetID    *uuid.UUID      `json:"target_id"`
	// SubjectUser is null for reports on internet photos (they have no author in the dormitory).
	SubjectUser     *userref.UserRef `json:"subject_user"`
	Reason          string           `json:"reason"`
	Details         *string          `json:"details"`
	ContentSnapshot *string          `json:"content_snapshot"`
	Status          string           `json:"status"`
	Resolution      *string          `json:"resolution"`
	ResolutionNote  *string          `json:"resolution_note"`
	ResolvedBy      *userref.UserRef `json:"resolved_by"`
	ResolvedAt      *time.Time       `json:"resolved_at"`
	EscalatedAt     *time.Time       `json:"escalated_at"`
	CreatedAt       time.Time        `json:"created_at"`
}

// ReportPage is the contract schema ReportPage.
type ReportPage struct {
	Data       []Report `json:"data"`
	NextCursor *string  `json:"next_cursor"`
}

// Receipt is the contract schema ReportReceipt.
type Receipt struct {
	ID         uuid.UUID `json:"id"`
	TargetType string    `json:"target_type"`
	TargetID   uuid.UUID `json:"target_id"`
	Reason     string    `json:"reason"`
	Status     string    `json:"status"`
	CreatedAt  time.Time `json:"created_at"`
}

// CreateReportRequest is the contract schema CreateReportRequest.
type CreateReportRequest struct {
	TargetType string  `json:"target_type"`
	TargetID   string  `json:"target_id"`
	Reason     string  `json:"reason"`
	Details    *string `json:"details"`
}

// SanctionInput is the contract schema SanctionInput.
type SanctionInput struct {
	Kind   string     `json:"kind"`
	Reason string     `json:"reason"`
	EndsAt *time.Time `json:"ends_at"`
}

// ResolveReportRequest is the contract schema ResolveReportRequest.
type ResolveReportRequest struct {
	Resolution string         `json:"resolution"`
	Note       *string        `json:"note"`
	Sanction   *SanctionInput `json:"sanction"`
}

// EscalateReportRequest is the contract schema EscalateReportRequest.
type EscalateReportRequest struct {
	Note *string `json:"note"`
}

// Sanction is the contract schema Sanction.
type Sanction struct {
	ID          uuid.UUID       `json:"id"`
	User        userref.UserRef `json:"user"`
	DormitoryID *uuid.UUID      `json:"dormitory_id"`
	Kind        string          `json:"kind"`
	Reason      string          `json:"reason"`
	ReportID    *uuid.UUID      `json:"report_id"`
	StartsAt    time.Time       `json:"starts_at"`
	EndsAt      *time.Time      `json:"ends_at"`
	// CreatedBy is null for automatic photo upload blocks (created by the server).
	CreatedBy    *userref.UserRef `json:"created_by"`
	CreatedAt    time.Time        `json:"created_at"`
	RevokedAt    *time.Time       `json:"revoked_at"`
	RevokedBy    *userref.UserRef `json:"revoked_by"`
	RevokeReason *string          `json:"revoke_reason"`
	Active       bool             `json:"active"`
}

// SanctionPage is the contract schema SanctionPage.
type SanctionPage struct {
	Data       []Sanction `json:"data"`
	NextCursor *string    `json:"next_cursor"`
}

// CreateSanctionRequest is the contract schema CreateSanctionRequest.
type CreateSanctionRequest struct {
	UserID   string     `json:"user_id"`
	Kind     string     `json:"kind"`
	Reason   string     `json:"reason"`
	EndsAt   *time.Time `json:"ends_at"`
	ReportID *string    `json:"report_id"`
}

// RevokeSanctionRequest is the contract schema RevokeSanctionRequest.
type RevokeSanctionRequest struct {
	Reason string `json:"reason"`
}

// Contract enumerations.
var (
	targetTypes = []string{"comment", "photo", "stock_photo", "user"}
	reasons     = []string{"spam", "harassment", "hate_speech", "inappropriate", "misinformation", "not_suitable", "other"}
	resolutions = []string{"content_removed", "user_sanctioned", "no_action", "dismissed"}
	kinds       = []string{"suspension", "ban", "photo_upload_block"}
)
