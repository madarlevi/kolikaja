-- SPDX-License-Identifier: AGPL-3.0-only
-- Copyright (C) 2026 madarlevi
--
-- 0018 round3 (up): dormitory switches for uploads and internet photo sources, per-member display
-- preferences, the moderator's cover choice of a meal and internet photos from several sources
-- (docs/DECISIONS.md T-73, T-74).
--
-- stock_photos: source and source_id name the photo at its source (unsplash_id stays filled for
-- Unsplash photos). Unsplash photos are still loaded from images.unsplash.com (image_url,
-- thumb_url); photos of every other source are downloaded once and kept in the data volume under
-- image_id (DATA_DIR/stock/<image_id>/), so image_url and thumb_url stay NULL for them.

BEGIN;

ALTER TABLE dormitories
    ADD COLUMN user_photo_uploads_enabled boolean NOT NULL DEFAULT true,
    ADD COLUMN stock_photo_sources text[] NOT NULL
        DEFAULT ARRAY['wikimedia', 'openverse', 'unsplash', 'pexels', 'pixabay']::text[],
    ADD CONSTRAINT dormitories_stock_photo_sources_check
        CHECK (stock_photo_sources <@ ARRAY['unsplash', 'wikimedia', 'openverse', 'pexels', 'pixabay']::text[]
               AND cardinality(stock_photo_sources) <= 5
               AND array_position(stock_photo_sources, NULL) IS NULL);

-- Display preferences of a member in a dormitory; they follow the user between devices.
CREATE TABLE member_preferences (
    dormitory_id        uuid        NOT NULL REFERENCES dormitories (id) ON DELETE CASCADE,
    user_id             uuid        NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    hidden_meal_periods text[]      NOT NULL DEFAULT '{}',
    updated_at          timestamptz NOT NULL DEFAULT now(),

    CONSTRAINT member_preferences_pkey PRIMARY KEY (dormitory_id, user_id),
    CONSTRAINT member_preferences_periods_check
        CHECK (hidden_meal_periods <@ ARRAY['breakfast', 'lunch', 'dinner', 'all_day']::text[]
               AND cardinality(hidden_meal_periods) <= 4
               AND array_position(hidden_meal_periods, NULL) IS NULL)
);

-- The moderator's cover choice: auto (community review), photo (pinned user photo) or none.
ALTER TABLE meals
    ADD COLUMN cover_mode text NOT NULL DEFAULT 'auto',
    ADD COLUMN cover_photo_id uuid,
    ADD CONSTRAINT meals_cover_mode_check
        CHECK (cover_mode IN ('auto', 'photo', 'none')),
    ADD CONSTRAINT meals_cover_photo_check
        CHECK ((cover_mode = 'photo') = (cover_photo_id IS NOT NULL)),
    -- The pinned photo belongs to the same dormitory (tenant backstop); photos are only soft-deleted.
    ADD CONSTRAINT meals_cover_photo_fkey FOREIGN KEY (cover_photo_id, dormitory_id)
        REFERENCES meal_photos (id, dormitory_id) ON DELETE RESTRICT;

ALTER TABLE stock_photos
    ADD COLUMN source       text NOT NULL DEFAULT 'unsplash',
    ADD COLUMN source_id    text,
    ADD COLUMN author_url   text,
    ADD COLUMN license_name text,
    ADD COLUMN license_url  text,
    ADD COLUMN image_id     uuid,
    ADD COLUMN search_words text;

UPDATE stock_photos
SET source_id = unsplash_id, license_name = 'Unsplash License', license_url = 'https://unsplash.com/license'
WHERE unsplash_id IS NOT NULL;

ALTER TABLE stock_photos
    DROP CONSTRAINT stock_photos_photo_check,
    DROP CONSTRAINT stock_photos_page_url_check,
    ADD CONSTRAINT stock_photos_source_check
        CHECK (source IN ('unsplash', 'wikimedia', 'openverse', 'pexels', 'pixabay')),
    ADD CONSTRAINT stock_photos_source_id_check
        CHECK (source_id IS NULL OR source_id ~ '^[A-Za-z0-9_.:-]{1,128}$'),
    ADD CONSTRAINT stock_photos_unsplash_source_check
        CHECK (unsplash_id IS NULL OR (source = 'unsplash' AND source_id = unsplash_id)),
    -- Remote image links only for Unsplash; a local copy only for the other sources.
    ADD CONSTRAINT stock_photos_storage_check
        CHECK ((source = 'unsplash' AND image_id IS NULL)
            OR (source <> 'unsplash' AND image_url IS NULL AND thumb_url IS NULL)),
    ADD CONSTRAINT stock_photos_photo_check
        CHECK (status NOT IN ('auto', 'chosen') OR (
            source_id IS NOT NULL AND width > 0 AND height > 0 AND author_name IS NOT NULL
            AND photo_page_url IS NOT NULL AND license_name IS NOT NULL
            AND (image_id IS NOT NULL OR (image_url IS NOT NULL AND thumb_url IS NOT NULL AND unsplash_id IS NOT NULL)))),
    ADD CONSTRAINT stock_photos_page_url_check
        CHECK (photo_page_url IS NULL OR (photo_page_url LIKE 'https://%' AND char_length(photo_page_url) <= 1900)),
    ADD CONSTRAINT stock_photos_author_url_check
        CHECK (author_url IS NULL OR (author_url LIKE 'https://%' AND char_length(author_url) <= 2048)),
    ADD CONSTRAINT stock_photos_license_name_check
        CHECK (license_name IS NULL OR char_length(license_name) BETWEEN 1 AND 100),
    ADD CONSTRAINT stock_photos_license_url_check
        CHECK (license_url IS NULL OR (license_url LIKE 'https://%' AND char_length(license_url) <= 2048)),
    ADD CONSTRAINT stock_photos_search_words_check
        CHECK (search_words IS NULL OR char_length(search_words) BETWEEN 1 AND 100);

-- The image check (membership + entry of the dormitory) and the orphan sweep look images up by id.
CREATE INDEX stock_photos_image_idx ON stock_photos (image_id) WHERE image_id IS NOT NULL;

COMMIT;
