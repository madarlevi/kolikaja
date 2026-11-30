/* SPDX-License-Identifier: AGPL-3.0-only */
/* Copyright (C) 2026 madarlevi */
/* Runs in <head> before first paint: apply the stored theme. Default (no choice, no JS) is dark. */
(function () {
  try {
    var t = localStorage.getItem("kk-theme");
    if (t === "light" || t === "dark") {
      document.documentElement.setAttribute("data-theme", t);
    }
  } catch (e) {
    /* storage unavailable: stay on dark */
  }
})();
