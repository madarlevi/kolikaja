// SPDX-License-Identifier: AGPL-3.0-only
// Copyright (C) 2026 madarlevi

package httpapi

import (
	"io/fs"
	"net/http"
	"os"
	"path"
	"strings"
)

// webCSP is the policy for the web app: everything from the same origin only, no inline
// scripts, no framing (docs/ARCHITECTURE.md §11).
const webCSP = "default-src 'self'; script-src 'self'; style-src 'self'; img-src 'self' data: blob:; font-src 'self'; " +
	"connect-src 'self'; manifest-src 'self'; worker-src 'self'; object-src 'none'; base-uri 'none'; " +
	"form-action 'self'; frame-ancestors 'none'"

// webCSPWithUnsplash also lets the browser load internet photos, which Unsplash's API terms
// require to be hotlinked from images.unsplash.com (docs/DECISIONS.md T-69). Used only when
// the instance offers Unsplash; the other sources are served from this origin (T-74).
const webCSPWithUnsplash = "default-src 'self'; script-src 'self'; style-src 'self'; " +
	"img-src 'self' data: blob: https://images.unsplash.com; font-src 'self'; " +
	"connect-src 'self'; manifest-src 'self'; worker-src 'self'; object-src 'none'; base-uri 'none'; " +
	"form-action 'self'; frame-ancestors 'none'"

// webApp serves the built single-page app (apps/web/dist) on the API's port. Existing files
// are served as they are; any other path without a file extension gets index.html so the
// client-side router can handle it.
type webApp struct {
	root  *os.Root
	files fs.FS
	csp   string
}

// newWebApp returns nil when dir is empty or has no index.html (API-only deployment).
// The directory stays open for the life of the process.
func newWebApp(dir string, allowUnsplash bool) *webApp {
	if dir == "" {
		return nil
	}
	// os.Root refuses any path (including symlinks) that leaves the directory.
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil
	}
	files := root.FS()
	if info, err := fs.Stat(files, "index.html"); err != nil || info.IsDir() {
		_ = root.Close()
		return nil
	}
	csp := webCSP
	if allowUnsplash {
		csp = webCSPWithUnsplash
	}
	return &webApp{root: root, files: files, csp: csp}
}

// Close releases the directory handle (tests).
func (a *webApp) Close() error { return a.root.Close() }

func (a *webApp) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	h := w.Header()
	h.Set("Content-Security-Policy", a.csp)
	name := strings.TrimPrefix(path.Clean("/"+r.URL.Path), "/")
	if name != "" && name != "index.html" {
		if info, err := fs.Stat(a.files, name); err == nil && !info.IsDir() {
			if strings.HasPrefix(name, "assets/") {
				// Vite puts a content hash into every asset name.
				h.Set("Cache-Control", "public, max-age=31536000, immutable")
			} else {
				h.Set("Cache-Control", "no-cache")
			}
			// #nosec G703 -- name is cleaned and a.files is an os.Root that cannot leave WEB_DIR
			http.ServeFileFS(w, r, a.files, name)
			return
		}
		if path.Ext(name) != "" {
			h.Set("Cache-Control", "no-store")
			http.NotFound(w, r)
			return
		}
	}
	h.Set("Cache-Control", "no-cache")
	http.ServeFileFS(w, r, a.files, "index.html")
}
