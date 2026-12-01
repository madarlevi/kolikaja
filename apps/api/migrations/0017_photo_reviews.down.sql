-- SPDX-License-Identifier: AGPL-3.0-only
-- Copyright (C) 2026 madarlevi
--
-- 0017 photo_reviews (down).
-- Removes photo votes and review states, reports on internet photos, the new notification kinds and
-- photo upload blocks; 'not_suitable' reports become 'other'. Uploaded photos stay.

BEGIN;

DELETE FROM user_sanctions WHERE kind = 'photo_upload_block';

ALTER TABLE user_sanctions
    DROP CONSTRAINT user_sanctions_photo_block_scope_check,
    DROP CONSTRAINT user_sanctions_creator_check,
    DROP CONSTRAINT user_sanctions_kind_check,
    ADD CONSTRAINT user_sanctions_kind_check
        CHECK (kind IN ('suspension', 'ban')),
    ALTER COLUMN created_by SET NOT NULL;

DELETE FROM notifications
WHERE kind IN ('moderation.report_created', 'photo.approved', 'photo.declined', 'photo.upload_blocked');

ALTER TABLE notifications
    DROP CONSTRAINT notifications_kind_check,
    ADD CONSTRAINT notifications_kind_check
        CHECK (kind IN (
            'comment.created', 'announcement.published',
            'moderation.content_removed', 'moderation.sanction_applied', 'moderation.sanction_lifted',
            'moderation.report_resolved', 'membership.role_changed', 'membership.admin_assigned',
            'account.password_reset_issued', 'admin.oversight'));

DELETE FROM reports WHERE target_type = 'stock_photo';
UPDATE reports SET reason = 'other' WHERE reason = 'not_suitable';

DROP INDEX reports_open_meal_key;
DROP INDEX reports_target_meal_idx;

ALTER TABLE reports
    DROP CONSTRAINT reports_reason_check,
    ADD CONSTRAINT reports_reason_check
        CHECK (reason IN ('spam', 'harassment', 'hate_speech', 'inappropriate', 'misinformation', 'other')),
    DROP CONSTRAINT reports_subject_present_check,
    DROP CONSTRAINT reports_open_target_check,
    ADD CONSTRAINT reports_open_target_check
        CHECK (status <> 'open' OR num_nonnulls(target_comment_id, target_photo_id, target_user_id) = 1),
    DROP CONSTRAINT reports_target_columns_check,
    ADD CONSTRAINT reports_target_columns_check
        CHECK ((target_type = 'comment' AND target_photo_id IS NULL AND target_user_id IS NULL)
            OR (target_type = 'photo' AND target_comment_id IS NULL AND target_user_id IS NULL)
            OR (target_type = 'user' AND target_comment_id IS NULL AND target_photo_id IS NULL
                AND target_user_id IS NOT NULL)),
    DROP CONSTRAINT reports_target_type_check,
    ADD CONSTRAINT reports_target_type_check
        CHECK (target_type IN ('comment', 'photo', 'user')),
    DROP CONSTRAINT reports_target_meal_fkey,
    ALTER COLUMN subject_user_id SET NOT NULL,
    DROP COLUMN target_meal_id;

DROP TABLE photo_votes;

DROP INDEX meal_photos_uploader_idx;

ALTER TABLE meal_photos
    DROP CONSTRAINT meal_photos_decision_check,
    DROP CONSTRAINT meal_photos_votes_check,
    DROP CONSTRAINT meal_photos_review_state_check,
    DROP COLUMN decided_at,
    DROP COLUMN dislikes,
    DROP COLUMN likes,
    DROP COLUMN review_state;

COMMIT;
