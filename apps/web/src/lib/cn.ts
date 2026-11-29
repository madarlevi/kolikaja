// SPDX-License-Identifier: AGPL-3.0-only
// Copyright (C) 2026 madarlevi

/** Joins class names, skipping false, null and undefined. */
export function cn(...parts: Array<string | false | null | undefined>): string {
  return parts.filter(Boolean).join(" ");
}
