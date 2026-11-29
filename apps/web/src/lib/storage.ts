// SPDX-License-Identifier: AGPL-3.0-only
// Copyright (C) 2026 madarlevi
//
// localStorage for non-sensitive preferences only (theme, language, last dormitory).
// Never store tokens, personal data or server state here (apps/web/CLAUDE.md).
type Key = "kolikaja.theme" | "kolikaja.locale" | "kolikaja.dormitory";

export function readPref(key: Key): string | null {
  try {
    return window.localStorage.getItem(key);
  } catch {
    return null;
  }
}

export function writePref(key: Key, value: string | null): void {
  try {
    if (value === null) window.localStorage.removeItem(key);
    else window.localStorage.setItem(key, value);
  } catch {
    // Private mode or blocked storage: preferences are simply not remembered.
  }
}
