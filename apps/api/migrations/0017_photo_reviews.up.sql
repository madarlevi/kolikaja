-- SPDX-License-Identifier: AGPL-3.0-only
-- Copyright (C) 2026 madarlevi
--
-- 0017 photo_reviews (up): community review of user photos, reports on internet photos and
-- automatic photo upload blocks (docs/DECISIONS.md T-71).
--
-- Photos are uploaded directly to the API now (multipart), processed at once and stored in the
-- data volume; a new row is 'ready' straight away, so the presigned-upload columns of 0010
-- simply record the upload (declared = received type and size, upload_expires_at = upload time).
-- Review: a new photo is in 'trial' (shown as the cover to a sample of members) until it has five
-- votes; then 'approved' (at least 60 % likes) or 'declined'. likes and dislikes are cached counts of
-- photo_votes, kept in the same transaction as each vote. decided_at is set with the decision.
-- Reports: target_type 'stock_photo' reports the internet photo of a meal (target_meal_id); it has no
-- subject user. Reason 'not_suitable' is new.
-- Sanctions: 'photo_upload_block' stops photo uploads in one dormitory. The API creates it itself
-- after three bad photos in a row (created_by NULL = the system); moderators can create or lift it.

BEGIN;

ALTER TABLE meal_photos
    ADD COLUMN review_state text        NOT NULL DEFAULT 'trial',
    ADD COLUMN likes        integer     NOT NULL DEFAULT 0,
    ADD COLUMN dislikes     integer     NOT NULL DEFAULT 0,
    ADD COLUMN decided_at   timestamptz,
    ADD CONSTRAINT meal_photos_review_state_check
        CHECK (review_state IN ('trial', 'approved', 'declined')),
    ADD CONSTRAINT meal_photos_votes_check
        CHECK (likes >= 0 AND dislikes >= 0),
    ADD CONSTRAINT meal_photos_decision_check
        CHECK ((review_state = 'trial') = (decided_at IS NULL));

-- Trust (approved photos of an uploader in a dormitory) and the bad-photo streak.
CREATE INDEX meal_photos_uploader_idx ON meal_photos (dormitory_id, user_id)
    WHERE status IN ('ready', 'removed');

CREATE TABLE photo_votes (
    photo_id     uuid        NOT NULL,
    dormitory_id uuid        NOT NULL,
    -- Votes are derived data: they go with the account.
    user_id      uuid        NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    value        text        NOT NULL,
    created_at   timestamptz NOT NULL DEFAULT now(),
    updated_at   timestamptz NOT NULL DEFAULT now(),

    CONSTRAINT photo_votes_pkey PRIMARY KEY (photo_id, user_id),
    -- The photo must belong to the vote's dormitory (tenant backstop).
    CONSTRAINT photo_votes_photo_fkey FOREIGN KEY (photo_id, dormitory_id)
        REFERENCES meal_photos (id, dormitory_id) ON DELETE CASCADE,
    CONSTRAINT photo_votes_value_check
        CHECK (value IN ('like', 'dislike'))
);

-- The caller's own votes on the photos of a page.
CREATE INDEX photo_votes_user_idx ON photo_votes (user_id, photo_id);

-- Reports on internet photos: the target is the meal that shows the photo.
ALTER TABLE reports
    ADD COLUMN target_meal_id uuid,
    ALTER COLUMN subject_user_id DROP NOT NULL,
    ADD CONSTRAINT reports_target_meal_fkey FOREIGN KEY (target_meal_id, dormitory_id)
        REFERENCES meals (id, dormitory_id) ON DELETE SET NULL (target_meal_id),
    DROP CONSTRAINT reports_target_type_check,
    ADD CONSTRAINT reports_target_type_check
        CHECK (target_type IN ('comment', 'photo', 'stock_photo', 'user')),
    DROP CONSTRAINT reports_target_columns_check,
    ADD CONSTRAINT reports_target_columns_check
        CHECK ((target_type = 'comment' AND target_photo_id IS NULL AND target_user_id IS NULL AND target_meal_id IS NULL)
            OR (target_type = 'photo' AND target_comment_id IS NULL AND target_user_id IS NULL AND target_meal_id IS NULL)
            OR (target_type = 'user' AND target_comment_id IS NULL AND target_photo_id IS NULL AND target_meal_id IS NULL
                AND target_user_id IS NOT NULL)
            OR (target_type = 'stock_photo' AND target_comment_id IS NULL AND target_photo_id IS NULL
                AND target_user_id IS NULL)),
    DROP CONSTRAINT reports_open_target_check,
    ADD CONSTRAINT reports_open_target_check
        CHECK (status <> 'open' OR num_nonnulls(target_comment_id, target_photo_id, target_user_id, target_meal_id) = 1),
    -- Every report has a subject user except reports on internet photos, which have none.
    ADD CONSTRAINT reports_subject_present_check
        CHECK ((target_type = 'stock_photo') = (subject_user_id IS NULL)),
    DROP CONSTRAINT reports_reason_check,
    ADD CONSTRAINT reports_reason_check
        CHECK (reason IN ('spam', 'harassment', 'hate_speech', 'inappropriate', 'misinformation', 'not_suitable', 'other'));

CREATE INDEX reports_target_meal_idx ON reports (target_meal_id) WHERE target_meal_id IS NOT NULL;
CREATE UNIQUE INDEX reports_open_meal_key ON reports (reporter_id, target_meal_id)
    WHERE status = 'open' AND target_meal_id IS NOT NULL;

ALTER TABLE notifications
    DROP CONSTRAINT notifications_kind_check,
    ADD CONSTRAINT notifications_kind_check
        CHECK (kind IN (
            'comment.created', 'announcement.published',
            'moderation.content_removed', 'moderation.sanction_applied', 'moderation.sanction_lifted',
            'moderation.report_resolved', 'membership.role_changed', 'membership.admin_assigned',
            'account.password_reset_issued', 'admin.oversight',
            'moderation.report_created', 'photo.approved', 'photo.declined', 'photo.upload_blocked'));

ALTER TABLE user_sanctions
    ALTER COLUMN created_by DROP NOT NULL,
    DROP CONSTRAINT user_sanctions_kind_check,
    ADD CONSTRAINT user_sanctions_kind_check
        CHECK (kind IN ('suspension', 'ban', 'photo_upload_block')),
    -- Only automatic photo upload blocks are created by the system (no creator).
    ADD CONSTRAINT user_sanctions_creator_check
        CHECK (created_by IS NOT NULL OR kind = 'photo_upload_block'),
    -- A photo upload block applies to one dormitory.
    ADD CONSTRAINT user_sanctions_photo_block_scope_check
        CHECK (kind <> 'photo_upload_block' OR dormitory_id IS NOT NULL);

COMMIT;
