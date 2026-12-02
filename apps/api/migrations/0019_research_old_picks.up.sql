-- SPDX-License-Identifier: AGPL-3.0-only
-- Copyright (C) 2026 madarlevi
--
-- 0019 research old picks (up): the automatic internet photos chosen before 0.6.0 came from
-- Unsplash searched with the Hungarian dish name, which often found unrelated photos (for example
-- a "This way" sign for "Tej"). They are sent back to the search, which now uses the glossary
-- translation and the dormitory's source order (docs/DECISIONS.md T-74). Photos a moderator chose
-- or turned off, and dishes with search words, are kept. Automatic "nothing found" results are
-- searched again as well. The background search fills the photos in within the sources' budgets.

BEGIN;

UPDATE stock_photos
SET status = 'pending', source = 'unsplash', source_id = NULL, unsplash_id = NULL,
    image_url = NULL, thumb_url = NULL, width = NULL, height = NULL, color = NULL, author_name = NULL,
    author_username = NULL, author_url = NULL, photo_page_url = NULL, download_location = NULL,
    license_name = NULL, license_url = NULL, image_id = NULL, checked_at = NULL, next_attempt_at = NULL,
    failures = 0, updated_at = now()
WHERE status = 'auto' AND source = 'unsplash' AND search_words IS NULL;

UPDATE stock_photos
SET status = 'pending', next_attempt_at = NULL, updated_at = now()
WHERE status = 'none' AND chosen_by IS NULL AND search_words IS NULL;

COMMIT;
