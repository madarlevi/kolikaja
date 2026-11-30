/* SPDX-License-Identifier: AGPL-3.0-only */
/* Copyright (C) 2026 madarlevi */
/* Theme toggle and copy button. Without JS both stay hidden and the page works as plain content. */
(function () {
  var root = document.documentElement;

  var toggle = document.getElementById("theme-toggle");
  if (toggle) {
    var sync = function () {
      toggle.setAttribute("aria-pressed", root.getAttribute("data-theme") === "light" ? "true" : "false");
    };
    toggle.hidden = false;
    sync();
    toggle.addEventListener("click", function () {
      var next = root.getAttribute("data-theme") === "light" ? "dark" : "light";
      root.setAttribute("data-theme", next);
      try {
        localStorage.setItem("kk-theme", next);
      } catch (e) {
        /* ignore */
      }
      sync();
    });
  }

  var btn = document.getElementById("copy-btn");
  var code = document.getElementById("compose");
  var status = document.getElementById("copy-status");
  var label = document.getElementById("copy-label");
  if (btn && code && status && label) {
    var original = label.textContent;
    var timer = 0;
    var done = function () {
      label.textContent = btn.getAttribute("data-copied");
      status.textContent = btn.getAttribute("data-copied");
      window.clearTimeout(timer);
      timer = window.setTimeout(function () {
        label.textContent = original;
        status.textContent = "";
      }, 2000);
    };
    var fallback = function () {
      var range = document.createRange();
      range.selectNodeContents(code);
      var sel = window.getSelection();
      sel.removeAllRanges();
      sel.addRange(range);
      try {
        if (document.execCommand("copy")) done();
      } catch (e) {
        /* the text stays selected for a manual copy */
      }
    };
    btn.hidden = false;
    btn.addEventListener("click", function () {
      if (navigator.clipboard && navigator.clipboard.writeText) {
        navigator.clipboard.writeText(code.textContent).then(done, fallback);
      } else {
        fallback();
      }
    });
  }
})();
