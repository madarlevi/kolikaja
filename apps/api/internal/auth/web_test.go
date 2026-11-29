// SPDX-License-Identifier: AGPL-3.0-only
// Copyright (C) 2026 madarlevi

package auth

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
)

func csrfRequest(t *testing.T, cfg WebConfig, token string) *http.Request {
	r := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/api/v1/me", nil)
	r.Header.Set("X-CSRF-Token", token)
	// Request-side cookie: only name and value travel in a request.
	// nosemgrep: go.lang.security.audit.net.cookie-missing-httponly.cookie-missing-httponly, go.lang.security.audit.net.cookie-missing-secure.cookie-missing-secure
	r.AddCookie(&http.Cookie{Name: cfg.Cookies.CSRF, Value: token}) // #nosec G124 -- request-side cookie in a test
	return r
}

func TestCSRFTokenBindingAndKeyRotation(t *testing.T) {
	oldKey, newKey := DeriveCSRFKey([]byte("old-jwt-key-old-jwt-key-old-jwt-key")), DeriveCSRFKey([]byte("new-jwt-key-new-jwt-key-new-jwt-key"))
	before := WebConfig{Cookies: NewCookieNames(false), CSRFKey: oldKey}
	session, other := uuid.New(), uuid.New()
	token, err := before.newCSRFToken(session)
	if err != nil {
		t.Fatal(err)
	}
	if !before.csrfValid(csrfRequest(t, before, token), session) {
		t.Error("own token rejected")
	}
	if before.csrfValid(csrfRequest(t, before, token), other) {
		t.Error("token accepted for another session")
	}
	rotated := WebConfig{Cookies: NewCookieNames(false), CSRFKey: newKey}
	if rotated.csrfValid(csrfRequest(t, rotated, token), session) {
		t.Error("token of the old key accepted without a previous key")
	}
	rotated.PreviousCSRFKey = oldKey
	if !rotated.csrfValid(csrfRequest(t, rotated, token), session) {
		t.Error("token of the previous key rejected after rotation")
	}
	if rotated.csrfValid(csrfRequest(t, rotated, token), other) {
		t.Error("previous-key token accepted for another session")
	}
}

func TestSecureCookieNames(t *testing.T) {
	cfg := WebConfig{Cookies: NewCookieNames(true)}
	if cfg.Cookies.Access != "__Host-kk_access" || cfg.Cookies.Refresh != "__Secure-kk_refresh" || cfg.Cookies.CSRF != "__Host-kk_csrf" {
		t.Errorf("secure names: %+v", cfg.Cookies)
	}
	rec := httptest.NewRecorder()
	cfg.setCookie(rec, cfg.Cookies.Access, "v", "/", time.Now().Add(time.Hour), true, http.SameSiteLaxMode)
	cfg.clearCookies(rec)
	for _, c := range rec.Result().Cookies() {
		if !c.Secure {
			t.Errorf("cookie %s without Secure", c.Name)
		}
		// __Host- cookies must have Path=/ and no Domain, or browsers reject them.
		if strings.HasPrefix(c.Name, "__Host-") && (c.Path != "/" || c.Domain != "") {
			t.Errorf("cookie %s: path %q domain %q", c.Name, c.Path, c.Domain)
		}
	}
	plain := NewCookieNames(false)
	if plain.Secure || strings.HasPrefix(plain.Access, "__") {
		t.Errorf("plain names: %+v", plain)
	}
}

func TestSameOrigin(t *testing.T) {
	for _, tc := range []struct {
		name, base, host, origin string
		secure, want             bool
	}{
		{"public origin", "https://kolikaja.example", "kolikaja.example", "https://kolikaja.example", true, true},
		{"public origin over plain http", "https://kolikaja.example", "10.0.0.5:8080", "http://kolikaja.example", true, false},
		{"LAN host", "http://localhost:8080", "192.168.1.10:8080", "http://192.168.1.10:8080", false, true},
		{"same host, other port", "http://localhost:8080", "192.168.1.10:8080", "http://192.168.1.10:9090", false, false},
		{"host branch needs https when secure", "https://kolikaja.example", "kolikaja.test", "http://kolikaja.test", true, false},
		{"host branch with https when secure", "https://kolikaja.example", "kolikaja.test", "https://kolikaja.test", true, true},
		{"cross-site", "http://localhost:8080", "localhost:8080", "https://evil.example", false, false},
		{"null", "http://localhost:8080", "localhost:8080", "null", false, false},
		{"missing", "http://localhost:8080", "localhost:8080", "", false, false},
	} {
		cfg := WebConfig{Cookies: NewCookieNames(tc.secure), PublicBaseURL: tc.base}
		r := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/api/v1/me", nil)
		r.Host = tc.host
		if tc.origin != "" {
			r.Header.Set("Origin", tc.origin)
		}
		if got := cfg.sameOrigin(r); got != tc.want {
			t.Errorf("%s: sameOrigin = %v, want %v", tc.name, got, tc.want)
		}
	}
}
