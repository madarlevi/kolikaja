-- SPDX-License-Identifier: AGPL-3.0-only
-- Copyright (C) 2026 madarlevi
--
-- 0018 round3 (down).
-- Internet photos of sources other than Unsplash are forgotten (their files in DATA_DIR/stock can
-- be deleted), pinned covers and member preferences are dropped, and the two dormitory switches go.

BEGIN;

DROP INDEX stock_photos_image_idx;

DELETE FROM stock_photos WHERE source <> 'unsplash';

ALTER TABLE stock_photos
    DROP CONSTRAINT stock_photos_search_words_check,
    DROP CONSTRAINT stock_photos_license_url_check,
    DROP CONSTRAINT stock_photos_license_name_check,
    DROP CONSTRAINT stock_photos_author_url_check,
    DROP CONSTRAINT stock_photos_page_url_check,
    DROP CONSTRAINT stock_photos_photo_check,
    DROP CONSTRAINT stock_photos_storage_check,
    DROP CONSTRAINT stock_photos_unsplash_source_check,
    DROP CONSTRAINT stock_photos_source_id_check,
    DROP CONSTRAINT stock_photos_source_check,
    DROP COLUMN search_words,
    DROP COLUMN image_id,
    DROP COLUMN license_url,
    DROP COLUMN license_name,
    DROP COLUMN author_url,
    DROP COLUMN source_id,
    DROP COLUMN source,
    ADD CONSTRAINT stock_photos_page_url_check
        CHECK (photo_page_url IS NULL OR (photo_page_url LIKE 'https://unsplash.com/%' AND char_length(photo_page_url) <= 1900)),
    ADD CONSTRAINT stock_photos_photo_check
        CHECK (status NOT IN ('auto', 'chosen') OR (
            unsplash_id IS NOT NULL AND image_url IS NOT NULL AND thumb_url IS NOT NULL
            AND width > 0 AND height > 0 AND author_name IS NOT NULL AND photo_page_url IS NOT NULL));

ALTER TABLE meals
    DROP CONSTRAINT meals_cover_photo_fkey,
    DROP CONSTRAINT meals_cover_photo_check,
    DROP CONSTRAINT meals_cover_mode_check,
    DROP COLUMN cover_photo_id,
    DROP COLUMN cover_mode;

DROP TABLE member_preferences;

ALTER TABLE dormitories
    DROP CONSTRAINT dormitories_stock_photo_sources_check,
    DROP COLUMN stock_photo_sources,
    DROP COLUMN user_photo_uploads_enabled;

COMMIT;
