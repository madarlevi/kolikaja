// SPDX-License-Identifier: AGPL-3.0-only
// Copyright (C) 2026 madarlevi
import { readPref, writePref } from "./storage";

export type Theme = "dark" | "light";

export function currentTheme(): Theme {
  return document.documentElement.classList.contains("light") ? "light" : "dark";
}

export function applyTheme(theme: Theme): void {
  const root = document.documentElement;
  root.classList.toggle("dark", theme === "dark");
  root.classList.toggle("light", theme === "light");
  document.querySelector('meta[name="theme-color"]')?.setAttribute("content", theme === "dark" ? "#0E1116" : "#FAFAF7");
  writePref("kolikaja.theme", theme);
}

export function storedTheme(): Theme | null {
  const t = readPref("kolikaja.theme");
  return t === "dark" || t === "light" ? t : null;
}
