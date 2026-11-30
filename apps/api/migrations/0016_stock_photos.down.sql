-- SPDX-License-Identifier: AGPL-3.0-only
-- Copyright (C) 2026 madarlevi
--
-- 0016 stock_photos (down).
-- Drops the dish-name photo dictionaries; the server searches again after re-applying.

BEGIN;

DROP TABLE stock_photos;

ALTER TABLE dormitories DROP COLUMN stock_photos_enabled;

COMMIT;
