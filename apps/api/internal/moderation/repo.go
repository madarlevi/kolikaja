// SPDX-License-Identifier: AGPL-3.0-only
// Copyright (C) 2026 madarlevi

package moderation

import (
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/madarlevi/kolikaja/apps/api/internal/userref"
)

// Report queries. $1 is the dormitory, $2 the caller and $3 the caller's role rank: a report is
// visible when it has no subject (internet photos) or its subject is not the caller and the
// subject's current role ranks below the caller's (former members count as members). The column
// list is repeated in each constant: SQL is never assembled from parts.

const getReportQuery = `
	SELECT r.id, r.dormitory_id, r.reporter_id, ru.display_name, ru.deleted_at IS NOT NULL,
	       r.target_type, coalesce(r.target_comment_id, r.target_photo_id, r.target_user_id, r.target_meal_id),
	       r.subject_user_id, su.display_name, coalesce(su.deleted_at IS NOT NULL, false),
	       r.reason, r.details, r.content_snapshot, r.status, r.resolution, r.resolution_note,
	       r.resolved_by, bu.display_name, coalesce(bu.deleted_at IS NOT NULL, false),
	       r.resolved_at, r.escalated_at, r.created_at
	FROM reports r
	JOIN users ru ON ru.id = r.reporter_id
	LEFT JOIN users su ON su.id = r.subject_user_id
	LEFT JOIN users bu ON bu.id = r.resolved_by
	LEFT JOIN dormitory_members sm ON sm.dormitory_id = r.dormitory_id AND sm.user_id = r.subject_user_id AND sm.left_at IS NULL
	WHERE r.dormitory_id = $1 AND r.id = $4
	  AND (r.subject_user_id IS NULL OR (r.subject_user_id <> $2
	       AND (CASE sm.role WHEN 'admin' THEN 3 WHEN 'moderator' THEN 2 ELSE 1 END) < $3))`

const lockReportQuery = `
	SELECT r.target_type, coalesce(r.target_comment_id, r.target_photo_id, r.target_user_id, r.target_meal_id),
	       r.subject_user_id, r.status, r.escalated_at IS NOT NULL
	FROM reports r
	LEFT JOIN dormitory_members sm ON sm.dormitory_id = r.dormitory_id AND sm.user_id = r.subject_user_id AND sm.left_at IS NULL
	WHERE r.dormitory_id = $1 AND r.id = $4
	  AND (r.subject_user_id IS NULL OR (r.subject_user_id <> $2
	       AND (CASE sm.role WHEN 'admin' THEN 3 WHEN 'moderator' THEN 2 ELSE 1 END) < $3))
	FOR UPDATE OF r`

// listOpenReportsQuery: the queue, oldest first.
const listOpenReportsQuery = `
	SELECT r.id, r.dormitory_id, r.reporter_id, ru.display_name, ru.deleted_at IS NOT NULL,
	       r.target_type, coalesce(r.target_comment_id, r.target_photo_id, r.target_user_id, r.target_meal_id),
	       r.subject_user_id, su.display_name, coalesce(su.deleted_at IS NOT NULL, false),
	       r.reason, r.details, r.content_snapshot, r.status, r.resolution, r.resolution_note,
	       r.resolved_by, bu.display_name, coalesce(bu.deleted_at IS NOT NULL, false),
	       r.resolved_at, r.escalated_at, r.created_at
	FROM reports r
	JOIN users ru ON ru.id = r.reporter_id
	LEFT JOIN users su ON su.id = r.subject_user_id
	LEFT JOIN users bu ON bu.id = r.resolved_by
	LEFT JOIN dormitory_members sm ON sm.dormitory_id = r.dormitory_id AND sm.user_id = r.subject_user_id AND sm.left_at IS NULL
	WHERE r.dormitory_id = $1 AND r.status = 'open'
	  AND (r.subject_user_id IS NULL OR (r.subject_user_id <> $2
	       AND (CASE sm.role WHEN 'admin' THEN 3 WHEN 'moderator' THEN 2 ELSE 1 END) < $3))
	  AND ($4::timestamptz IS NULL OR (r.created_at, r.id) > ($4, $5))
	ORDER BY r.created_at, r.id
	LIMIT $6`

// listResolvedReportsQuery: resolved reports, newest first.
const listResolvedReportsQuery = `
	SELECT r.id, r.dormitory_id, r.reporter_id, ru.display_name, ru.deleted_at IS NOT NULL,
	       r.target_type, coalesce(r.target_comment_id, r.target_photo_id, r.target_user_id, r.target_meal_id),
	       r.subject_user_id, su.display_name, coalesce(su.deleted_at IS NOT NULL, false),
	       r.reason, r.details, r.content_snapshot, r.status, r.resolution, r.resolution_note,
	       r.resolved_by, bu.display_name, coalesce(bu.deleted_at IS NOT NULL, false),
	       r.resolved_at, r.escalated_at, r.created_at
	FROM reports r
	JOIN users ru ON ru.id = r.reporter_id
	LEFT JOIN users su ON su.id = r.subject_user_id
	LEFT JOIN users bu ON bu.id = r.resolved_by
	LEFT JOIN dormitory_members sm ON sm.dormitory_id = r.dormitory_id AND sm.user_id = r.subject_user_id AND sm.left_at IS NULL
	WHERE r.dormitory_id = $1 AND r.status = 'resolved'
	  AND (r.subject_user_id IS NULL OR (r.subject_user_id <> $2
	       AND (CASE sm.role WHEN 'admin' THEN 3 WHEN 'moderator' THEN 2 ELSE 1 END) < $3))
	  AND ($4::timestamptz IS NULL OR (r.created_at, r.id) < ($4, $5))
	ORDER BY r.created_at DESC, r.id DESC
	LIMIT $6`

func scanReport(row pgx.Row) (Report, error) {
	var r Report
	var reporterName, subjectName, resolverName *string
	var reporterDeleted, subjectDeleted, resolverDeleted bool
	var subjectID, resolverID *uuid.UUID
	err := row.Scan(&r.ID, &r.DormitoryID, &r.Reporter.ID, &reporterName, &reporterDeleted,
		&r.TargetType, &r.TargetID, &subjectID, &subjectName, &subjectDeleted,
		&r.Reason, &r.Details, &r.ContentSnapshot, &r.Status, &r.Resolution, &r.ResolutionNote,
		&resolverID, &resolverName, &resolverDeleted, &r.ResolvedAt, &r.EscalatedAt, &r.CreatedAt)
	if err != nil {
		return r, err
	}
	r.Reporter = userref.New(r.Reporter.ID, reporterName, reporterDeleted)
	if subjectID != nil {
		u := userref.New(*subjectID, subjectName, subjectDeleted)
		r.SubjectUser = &u
	}
	if resolverID != nil {
		u := userref.New(*resolverID, resolverName, resolverDeleted)
		r.ResolvedBy = &u
	}
	r.CreatedAt = r.CreatedAt.UTC()
	r.ResolvedAt = utc(r.ResolvedAt)
	r.EscalatedAt = utc(r.EscalatedAt)
	return r, nil
}

func utc(t *time.Time) *time.Time {
	if t == nil {
		return nil
	}
	u := t.UTC()
	return &u
}

// Report targets, resolved in the dormitory; $3 is true for callers who may see drafts.
const commentTargetQuery = `
	SELECT c.user_id, c.body
	FROM comments c
	JOIN meals m ON m.id = c.meal_id AND m.dormitory_id = c.dormitory_id AND m.deleted_at IS NULL
	JOIN menus n ON n.id = m.menu_id AND n.dormitory_id = m.dormitory_id AND n.deleted_at IS NULL
	WHERE c.id = $1 AND c.dormitory_id = $2 AND c.deleted_at IS NULL AND (n.status = 'published' OR $3)`

const mealTargetQuery = `
	SELECT m.name
	FROM meals m
	JOIN menus n ON n.id = m.menu_id AND n.dormitory_id = m.dormitory_id AND n.deleted_at IS NULL
	WHERE m.id = $1 AND m.dormitory_id = $2 AND m.deleted_at IS NULL AND (n.status = 'published' OR $3)`

const activeRoleQuery = `
	SELECT role FROM dormitory_members WHERE dormitory_id = $1 AND user_id = $2 AND left_at IS NULL`

// lastMembershipQuery returns the latest membership (current or former) of a user.
const lastMembershipQuery = `
	SELECT role, left_at IS NULL FROM dormitory_members
	WHERE dormitory_id = $1 AND user_id = $2
	ORDER BY joined_at DESC
	LIMIT 1`

const insertReportQuery = `
	INSERT INTO reports (id, dormitory_id, reporter_id, target_type, target_comment_id, target_photo_id, target_user_id,
	                     target_meal_id, subject_user_id, reason, details, content_snapshot, escalated_at, created_at, updated_at)
	VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $14)`

// reportRecipientsQuery: active moderators and administrators ranked above the subject ($2;
// 0 for reports without a subject), except the reporter ($3) and the subject ($4).
const reportRecipientsQuery = `
	SELECT m.user_id FROM dormitory_members m
	WHERE m.dormitory_id = $1 AND m.left_at IS NULL AND m.role IN ('moderator', 'admin')
	  AND (CASE m.role WHEN 'admin' THEN 3 ELSE 2 END) > $2
	  AND m.user_id <> $3 AND ($4::uuid IS NULL OR m.user_id <> $4)`

// resolveReportsQuery resolves the report and every other open report on the same target.
const resolveReportsQuery = `
	UPDATE reports SET status = 'resolved', resolution = $5, resolution_note = $6, resolved_by = $7,
	       resolved_at = $8, updated_at = $8
	WHERE dormitory_id = $1 AND status = 'open'
	  AND (id = $2 OR (target_type = $3
	       AND coalesce(target_comment_id, target_photo_id, target_user_id, target_meal_id) = $4))
	RETURNING id, reporter_id`

const escalateQuery = `
	UPDATE reports SET escalated_at = $3, escalated_by = $4, updated_at = $3
	WHERE id = $1 AND dormitory_id = $2 AND status = 'open' AND escalated_at IS NULL`

const removeCommentQuery = `
	UPDATE comments SET deleted_at = $3, deleted_by = $4, deletion_reason = 'moderator', updated_at = $3
	WHERE id = $1 AND dormitory_id = $2 AND deleted_at IS NULL
	RETURNING user_id, meal_id`

const photoStatusQuery = `SELECT status FROM meal_photos WHERE id = $1 AND dormitory_id = $2`

// Sanctions of the dormitory; $6 is the current time for "active".
const listSanctionsQuery = `
	SELECT s.id, s.user_id, u.display_name, u.deleted_at IS NOT NULL, s.dormitory_id, s.kind, s.reason, s.report_id,
	       s.starts_at, s.ends_at, s.created_by, cu.display_name, coalesce(cu.deleted_at IS NOT NULL, false), s.created_at,
	       s.revoked_at, s.revoked_by, ru.display_name, coalesce(ru.deleted_at IS NOT NULL, false), s.revoke_reason,
	       (s.revoked_at IS NULL AND s.starts_at <= $6 AND (s.ends_at IS NULL OR s.ends_at > $6))
	FROM user_sanctions s
	JOIN users u ON u.id = s.user_id
	LEFT JOIN users cu ON cu.id = s.created_by
	LEFT JOIN users ru ON ru.id = s.revoked_by
	LEFT JOIN LATERAL (
		SELECT dm.role FROM dormitory_members dm
		WHERE dm.dormitory_id = s.dormitory_id AND dm.user_id = s.user_id
		ORDER BY dm.joined_at DESC LIMIT 1) lm ON true
	WHERE s.dormitory_id = $1 AND ($2::uuid IS NULL OR s.user_id = $2)
	  -- Like the report queue (T-72): only sanctions of users ranked below the caller ($9), never
	  -- the caller's own ($8). The latest membership counts, so a banned moderator stays a moderator.
	  AND s.user_id <> $8
	  AND (CASE lm.role WHEN 'admin' THEN 3 WHEN 'moderator' THEN 2 ELSE 1 END) < $9
	  AND (NOT $3 OR (s.revoked_at IS NULL AND s.starts_at <= $6 AND (s.ends_at IS NULL OR s.ends_at > $6)))
	  AND ($4::timestamptz IS NULL OR (s.created_at, s.id) < ($4, $5))
	ORDER BY s.created_at DESC, s.id DESC
	LIMIT $7`

const getSanctionQuery = `
	SELECT s.id, s.user_id, u.display_name, u.deleted_at IS NOT NULL, s.dormitory_id, s.kind, s.reason, s.report_id,
	       s.starts_at, s.ends_at, s.created_by, cu.display_name, coalesce(cu.deleted_at IS NOT NULL, false), s.created_at,
	       s.revoked_at, s.revoked_by, ru.display_name, coalesce(ru.deleted_at IS NOT NULL, false), s.revoke_reason,
	       (s.revoked_at IS NULL AND s.starts_at <= $3 AND (s.ends_at IS NULL OR s.ends_at > $3))
	FROM user_sanctions s
	JOIN users u ON u.id = s.user_id
	LEFT JOIN users cu ON cu.id = s.created_by
	LEFT JOIN users ru ON ru.id = s.revoked_by
	WHERE s.id = $1 AND s.dormitory_id = $2`

func scanSanction(row pgx.Row) (Sanction, error) {
	var s Sanction
	var userName, creatorName, revokerName *string
	var userDeleted, creatorDeleted, revokerDeleted bool
	var creatorID, revokerID *uuid.UUID
	err := row.Scan(&s.ID, &s.User.ID, &userName, &userDeleted, &s.DormitoryID, &s.Kind, &s.Reason, &s.ReportID,
		&s.StartsAt, &s.EndsAt, &creatorID, &creatorName, &creatorDeleted, &s.CreatedAt,
		&s.RevokedAt, &revokerID, &revokerName, &revokerDeleted, &s.RevokeReason, &s.Active)
	if err != nil {
		return s, err
	}
	s.User = userref.New(s.User.ID, userName, userDeleted)
	if creatorID != nil {
		u := userref.New(*creatorID, creatorName, creatorDeleted)
		s.CreatedBy = &u
	}
	if revokerID != nil {
		u := userref.New(*revokerID, revokerName, revokerDeleted)
		s.RevokedBy = &u
	}
	s.StartsAt, s.CreatedAt = s.StartsAt.UTC(), s.CreatedAt.UTC()
	s.EndsAt, s.RevokedAt = utc(s.EndsAt), utc(s.RevokedAt)
	return s, nil
}

const reportOfSubjectQuery = `
	SELECT EXISTS (SELECT 1 FROM reports WHERE id = $1 AND dormitory_id = $2 AND subject_user_id = $3)`

const insertSanctionQuery = `
	INSERT INTO user_sanctions (id, user_id, dormitory_id, kind, reason, report_id, starts_at, ends_at, created_by, created_at)
	VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $7)`

const banMemberQuery = `
	UPDATE dormitory_members SET left_at = $3, leave_reason = 'banned', removed_by = $4, updated_at = $3
	WHERE dormitory_id = $1 AND user_id = $2 AND left_at IS NULL`

const dropDormitoryNotificationsQuery = `DELETE FROM notifications WHERE user_id = $1 AND dormitory_id = $2`

const dormitoryNameQuery = `SELECT name FROM dormitories WHERE id = $1`

const lockSanctionQuery = `
	SELECT user_id, kind, revoked_at IS NOT NULL, created_by FROM user_sanctions WHERE id = $1 AND dormitory_id = $2 FOR UPDATE`

const revokeSanctionQuery = `
	UPDATE user_sanctions SET revoked_at = $3, revoked_by = $4, revoke_reason = $5
	WHERE id = $1 AND dormitory_id = $2 AND revoked_at IS NULL`
