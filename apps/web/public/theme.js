// SPDX-License-Identifier: AGPL-3.0-only
// Copyright (C) 2026 madarlevi
// Dark is the default; on the first visit a light system preference is respected (apps/web/CLAUDE.md).
(function () {
  var theme = null;
  try {
    theme = window.localStorage.getItem("kolikaja.theme");
  } catch (e) {
    theme = null;
  }
  if (theme !== "light" && theme !== "dark") {
    theme = window.matchMedia && window.matchMedia("(prefers-color-scheme: light)").matches ? "light" : "dark";
  }
  document.documentElement.classList.toggle("dark", theme === "dark");
  document.documentElement.classList.toggle("light", theme === "light");
})();
