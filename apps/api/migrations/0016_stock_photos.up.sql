-- SPDX-License-Identifier: AGPL-3.0-only
-- Copyright (C) 2026 madarlevi
--
-- 0016 stock_photos (up): internet photos (Unsplash) for dishes without a user photo
-- (docs/DECISIONS.md T-69).
--
-- Per dormitory, a dictionary maps a normalized dish name (name_key) to one Unsplash photo.
-- Only links and attribution are stored: Unsplash's API terms require hotlinking, so images
-- are never copied. status: auto = picked by the server, chosen = picked by a moderator,
-- none = no internet photo for this name (sticky when chosen_by is set, otherwise retried
-- after next_attempt_at), pending = automatic search queued, broken = the photo stopped
-- loading. The API checks each link before saving it and re-checks saved links daily; a link
-- counts as gone only after two consecutive definite failures (failures), transient errors
-- are retried with backoff (next_attempt_at), broken entries are re-checked weekly.
-- last_used_at (refreshed at most daily) lets the API delete automatic entries that no menu
-- used for 180 days; moderators' decisions stay.
-- dormitories.stock_photos_enabled lets a dormitory turn the feature off.

BEGIN;

ALTER TABLE dormitories
    ADD COLUMN stock_photos_enabled boolean NOT NULL DEFAULT true;

CREATE TABLE stock_photos (
    dormitory_id      uuid        NOT NULL REFERENCES dormitories (id) ON DELETE CASCADE,
    name_key          text        NOT NULL,
    display_name      text        NOT NULL,
    status            text        NOT NULL,
    unsplash_id       text,
    image_url         text,
    thumb_url         text,
    width             integer,
    height            integer,
    color             text,
    author_name       text,
    author_username   text,
    photo_page_url    text,
    download_location text,
    chosen_by         uuid        REFERENCES users (id) ON DELETE SET NULL,
    checked_at        timestamptz,
    next_attempt_at   timestamptz,
    failures          integer     NOT NULL DEFAULT 0,
    last_used_at      timestamptz,
    created_at        timestamptz NOT NULL DEFAULT now(),
    updated_at        timestamptz NOT NULL DEFAULT now(),

    CONSTRAINT stock_photos_pkey PRIMARY KEY (dormitory_id, name_key),
    CONSTRAINT stock_photos_status_check
        CHECK (status IN ('auto', 'chosen', 'none', 'pending', 'broken')),
    -- name_key is normalized by the API (Unicode NFC, lower case, single spaces); a lower() check
    -- here would depend on the database locale, so only the length is checked.
    CONSTRAINT stock_photos_name_key_check
        CHECK (char_length(name_key) BETWEEN 1 AND 200),
    CONSTRAINT stock_photos_display_name_check
        CHECK (char_length(display_name) BETWEEN 1 AND 200),
    CONSTRAINT stock_photos_photo_check
        CHECK (status NOT IN ('auto', 'chosen') OR (
            unsplash_id IS NOT NULL AND image_url IS NOT NULL AND thumb_url IS NOT NULL
            AND width > 0 AND height > 0 AND author_name IS NOT NULL AND photo_page_url IS NOT NULL)),
    CONSTRAINT stock_photos_unsplash_id_check
        CHECK (unsplash_id IS NULL OR unsplash_id ~ '^[A-Za-z0-9_-]{1,64}$'),
    -- Only Unsplash hosts, and short enough that the links with referral parameters stay within
    -- the contract's 2048 characters.
    CONSTRAINT stock_photos_image_host_check
        CHECK ((image_url IS NULL OR (image_url LIKE 'https://images.unsplash.com/%' AND char_length(image_url) <= 2048))
           AND (thumb_url IS NULL OR (thumb_url LIKE 'https://images.unsplash.com/%' AND char_length(thumb_url) <= 2048))),
    CONSTRAINT stock_photos_download_location_check
        CHECK (download_location IS NULL
            OR (download_location LIKE 'https://api.unsplash.com/%' AND char_length(download_location) <= 2048)),
    CONSTRAINT stock_photos_page_url_check
        CHECK (photo_page_url IS NULL OR (photo_page_url LIKE 'https://unsplash.com/%' AND char_length(photo_page_url) <= 1900)),
    CONSTRAINT stock_photos_author_username_check
        CHECK (author_username IS NULL OR author_username ~ '^[A-Za-z0-9_-]{1,64}$'),
    CONSTRAINT stock_photos_failures_check
        CHECK (failures BETWEEN 0 AND 1000),
    CONSTRAINT stock_photos_color_check
        CHECK (color IS NULL OR color ~ '^#[0-9A-Fa-f]{6}$')
);

-- The worker's daily re-check and retry queue.
CREATE INDEX stock_photos_checked_at_idx ON stock_photos (checked_at) WHERE status IN ('auto', 'chosen', 'broken');
CREATE INDEX stock_photos_last_used_idx ON stock_photos (last_used_at);
CREATE INDEX stock_photos_next_attempt_idx ON stock_photos (next_attempt_at) WHERE next_attempt_at IS NOT NULL;

COMMIT;
