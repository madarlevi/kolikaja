// SPDX-License-Identifier: AGPL-3.0-only
// Copyright (C) 2026 madarlevi

package httpapi

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestWebApp(t *testing.T) {
	if newWebApp("", false) != nil {
		t.Fatal("empty WEB_DIR must disable the web app")
	}
	dir := t.TempDir()
	if newWebApp(dir, false) != nil {
		t.Fatal("a directory without index.html must disable the web app")
	}
	if err := os.MkdirAll(filepath.Join(dir, "assets"), 0o750); err != nil {
		t.Fatal(err)
	}
	for name, body := range map[string]string{"index.html": "<!doctype html><title>KoliKaja</title>", "assets/app-1234.js": "console.log(1)", "favicon.svg": "<svg/>"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	app := newWebApp(dir, false)
	if app == nil {
		t.Fatal("web app not enabled")
	}
	t.Cleanup(func() { _ = app.Close() })
	get := func(path string) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		app.ServeHTTP(rec, httptest.NewRequestWithContext(t.Context(), http.MethodGet, path, nil))
		return rec
	}
	for _, path := range []string{"/", "/menu", "/admin/dormitories/x/menus"} {
		r := get(path)
		if r.Code != 200 || !strings.Contains(r.Body.String(), "<title>KoliKaja") || r.Header().Get("Cache-Control") != "no-cache" {
			t.Errorf("%s: %d %q %q", path, r.Code, r.Body.String(), r.Header().Get("Cache-Control"))
		}
		if csp := r.Header().Get("Content-Security-Policy"); !strings.Contains(csp, "script-src 'self'") || !strings.Contains(csp, "frame-ancestors 'none'") {
			t.Errorf("%s: CSP %q", path, csp)
		}
	}
	if r := get("/assets/app-1234.js"); r.Code != 200 || !strings.Contains(r.Header().Get("Cache-Control"), "immutable") {
		t.Errorf("asset: %d %q", r.Code, r.Header().Get("Cache-Control"))
	}
	if r := get("/missing.js"); r.Code != 404 {
		t.Errorf("missing file: %d", r.Code)
	}
	// Traversal attempts are rejected by net/http before any file is opened.
	if r := get("/../../etc/passwd"); r.Code != http.StatusBadRequest {
		t.Errorf("traversal: %d", r.Code)
	}
	if r := get("/favicon.svg"); r.Code != 200 {
		t.Errorf("favicon: %d", r.Code)
	}
}

// The CSP allows Unsplash images only when the operator configured an Unsplash key (T-69).
func TestWebAppCSPUnsplash(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "index.html"), []byte("<!doctype html>"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, allow := range []bool{false, true} {
		app := newWebApp(dir, allow)
		rec := httptest.NewRecorder()
		app.ServeHTTP(rec, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/", nil))
		_ = app.Close()
		csp := rec.Header().Get("Content-Security-Policy")
		if got := strings.Contains(csp, "img-src 'self' data: blob: https://images.unsplash.com;"); got != allow {
			t.Errorf("allow=%v: CSP %q", allow, csp)
		}
		if !strings.Contains(csp, "connect-src 'self';") || !strings.Contains(csp, "default-src 'self';") {
			t.Errorf("allow=%v: other directives changed: %q", allow, csp)
		}
	}
}
