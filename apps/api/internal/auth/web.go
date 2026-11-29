// SPDX-License-Identifier: AGPL-3.0-only
// Copyright (C) 2026 madarlevi

package auth

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/madarlevi/kolikaja/apps/api/internal/http/middleware"
	"github.com/madarlevi/kolikaja/apps/api/internal/platform/apierror"
	"github.com/madarlevi/kolikaja/apps/api/internal/platform/httpx"
	"github.com/madarlevi/kolikaja/apps/api/internal/principal"
)

// RefreshCookiePath limits the refresh cookie to the refresh endpoint.
const RefreshCookiePath = "/api/v1/auth/web/refresh"

// CookieNames are the web cookie names. On HTTPS they carry the __Host-/__Secure- prefixes;
// on plain HTTP test servers browsers reject Secure cookies, so the prefixes are dropped
// (docs/ARCHITECTURE.md §4.4).
type CookieNames struct {
	Access, Refresh, CSRF string
	Secure                bool
}

// NewCookieNames returns the cookie names for a secure (HTTPS) or plain deployment.
func NewCookieNames(secure bool) CookieNames {
	if secure {
		return CookieNames{Access: "__Host-kk_access", Refresh: "__Secure-kk_refresh", CSRF: "__Host-kk_csrf", Secure: true}
	}
	return CookieNames{Access: "kk_access", Refresh: "kk_refresh", CSRF: "kk_csrf"}
}

// WebConfig configures the web (cookie) authentication.
type WebConfig struct {
	Cookies       CookieNames
	PublicBaseURL string
	CSRFKey       []byte // derived from the JWT key, see DeriveCSRFKey
	// PreviousCSRFKey is derived from JWT_SECRET_PREVIOUS: tokens signed before a key rotation
	// stay valid until the next refresh replaces them (nil when no previous key is set).
	PreviousCSRFKey []byte
}

// DeriveCSRFKey derives the CSRF signing key from the JWT key, so no extra secret is needed.
func DeriveCSRFKey(jwtKey []byte) []byte {
	mac := hmac.New(sha256.New, jwtKey)
	mac.Write([]byte("kolikaja-csrf-v1"))
	return mac.Sum(nil)
}

// newCSRFToken returns random.HMAC(sessionID || random), both base64url.
func (c WebConfig) newCSRFToken(sessionID uuid.UUID) (string, error) {
	random := make([]byte, 18)
	if _, err := rand.Read(random); err != nil {
		return "", err
	}
	r := base64.RawURLEncoding.EncodeToString(random)
	return r + "." + csrfMAC(c.CSRFKey, sessionID, r), nil
}

func csrfMAC(key []byte, sessionID uuid.UUID, random string) string {
	mac := hmac.New(sha256.New, key)
	mac.Write(sessionID[:])
	mac.Write([]byte(random))
	return base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}

// csrfValid checks the X-CSRF-Token header: equal to the CSRF cookie and signed for the
// session (constant-time comparisons).
func (c WebConfig) csrfValid(r *http.Request, sessionID uuid.UUID) bool {
	header := r.Header.Get("X-CSRF-Token")
	cookie, err := r.Cookie(c.Cookies.CSRF)
	if header == "" || len(header) > 200 || err != nil || !hmac.Equal([]byte(header), []byte(cookie.Value)) {
		return false
	}
	random, mac, ok := strings.Cut(header, ".")
	if !ok {
		return false
	}
	if hmac.Equal([]byte(mac), []byte(csrfMAC(c.CSRFKey, sessionID, random))) {
		return true
	}
	return len(c.PreviousCSRFKey) > 0 && hmac.Equal([]byte(mac), []byte(csrfMAC(c.PreviousCSRFKey, sessionID, random)))
}

// sameOrigin requires an Origin header that matches the public address or the host the
// browser addressed (a cross-site page cannot forge either). Missing or "null" fails. With
// Secure cookies the host branch also requires https, so a plain-HTTP page of the same host
// is not treated as same-origin.
func (c WebConfig) sameOrigin(r *http.Request) bool {
	origin := r.Header.Get("Origin")
	if origin == "" || origin == "null" {
		return false
	}
	o, err := url.Parse(origin)
	if err != nil || o.Host == "" {
		return false
	}
	if pub, err := url.Parse(c.PublicBaseURL); err == nil && strings.EqualFold(o.Scheme, pub.Scheme) && strings.EqualFold(o.Host, pub.Host) {
		return true
	}
	if c.Cookies.Secure && !strings.EqualFold(o.Scheme, "https") {
		return false
	}
	return strings.EqualFold(o.Host, r.Host)
}

// publicHost is the host of PUBLIC_BASE_URL ("" when it cannot be parsed).
func (c WebConfig) publicHost() string {
	u, err := url.Parse(c.PublicBaseURL)
	if err != nil {
		return ""
	}
	return u.Host
}

func (c WebConfig) setCookie(w http.ResponseWriter, name, value, path string, expires time.Time, httpOnly bool, sameSite http.SameSite) {
	// Secure is on whenever PUBLIC_BASE_URL is HTTPS (or AUTH_COOKIE_SECURE=true); plain-HTTP
	// LAN installs cannot use it because browsers drop Secure cookies there (docs/DECISIONS.md T-55).
	// The CSRF cookie must be readable by JavaScript (double submit), so HttpOnly is per cookie.
	// nosemgrep: go.lang.security.audit.net.cookie-missing-httponly.cookie-missing-httponly, go.lang.security.audit.net.cookie-missing-secure.cookie-missing-secure
	http.SetCookie(w, &http.Cookie{ // #nosec G124 -- Secure is configuration-driven, see above
		Name: name, Value: value, Path: path, Expires: expires,
		HttpOnly: httpOnly, Secure: c.Cookies.Secure, SameSite: sameSite,
	})
}

func (c WebConfig) clearCookies(w http.ResponseWriter) {
	for _, ck := range []struct {
		name, path string
		httpOnly   bool
	}{{c.Cookies.Access, "/", true}, {c.Cookies.Refresh, RefreshCookiePath, true}, {c.Cookies.CSRF, "/", false}} {
		// nosemgrep: go.lang.security.audit.net.cookie-missing-httponly.cookie-missing-httponly, go.lang.security.audit.net.cookie-missing-secure.cookie-missing-secure
		http.SetCookie(w, &http.Cookie{ // #nosec G124 -- deletion cookie; Secure follows configuration (T-55)
			Name: ck.name, Value: "", Path: ck.path, MaxAge: -1, HttpOnly: ck.httpOnly, Secure: c.Cookies.Secure, SameSite: http.SameSiteLaxMode})
	}
}

// writeSession sets the three cookies and returns the AuthSession body.
func (h *Handler) writeSession(w http.ResponseWriter, r *http.Request, t NativeTokens) {
	csrf, err := h.web.newCSRFToken(t.Session.ID)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	h.web.setCookie(w, h.web.Cookies.Access, t.AccessToken, "/", t.RefreshTokenExpiresAt, true, http.SameSiteLaxMode)
	h.web.setCookie(w, h.web.Cookies.Refresh, t.RefreshToken, RefreshCookiePath, t.RefreshTokenExpiresAt, true, http.SameSiteStrictMode)
	h.web.setCookie(w, h.web.Cookies.CSRF, csrf, "/", t.RefreshTokenExpiresAt, false, http.SameSiteStrictMode)
	httpx.WriteJSON(w, http.StatusOK, AuthSession{User: t.User, Session: t.Session, AccessTokenExpiresAt: t.AccessTokenExpiresAt})
}

var (
	errCSRFFailed     = apierror.ForbiddenCode(apierror.CSRFFailed, "Cross-site request refused.")
	errKeyRateLimited = apierror.New(http.StatusTooManyRequests, apierror.RateLimited, "Too many requests for this API key.")
)

// LoginWeb handles POST /auth/web/login (Origin check; tokens only in cookies).
func (h *Handler) LoginWeb(w http.ResponseWriter, r *http.Request) {
	if !h.web.sameOrigin(r) {
		h.fail(w, r, errCSRFFailed)
		return
	}
	var req LoginRequest
	if err := httpx.DecodeJSON(w, r, &req); err != nil {
		h.fail(w, r, err)
		return
	}
	failed := false
	release, ok := h.loginLimits(w, r, req.Email, &failed)
	if !ok {
		return
	}
	defer release()
	tokens, err := h.svc.LoginWeb(r.Context(), req, clientInfo(r))
	if err != nil {
		failed = errors.Is(err, errInvalidCredentials)
		h.fail(w, r, err)
		return
	}
	h.writeSession(w, r, tokens)
}

// RefreshWeb handles POST /auth/web/refresh (refresh cookie + CSRF header + Origin).
func (h *Handler) RefreshWeb(w http.ResponseWriter, r *http.Request) {
	cookie, err := r.Cookie(h.web.Cookies.Refresh)
	if !h.web.sameOrigin(r) {
		h.fail(w, r, errCSRFFailed)
		return
	}
	if err != nil || cookie.Value == "" {
		h.fail(w, r, errInvalidToken)
		return
	}
	tokens, err := h.svc.RefreshWeb(r.Context(), cookie.Value, clientInfo(r), func(sessionID uuid.UUID) bool {
		return h.web.csrfValid(r, sessionID)
	})
	if err != nil {
		if !errors.Is(err, errCSRF) {
			h.web.clearCookies(w)
		}
		h.fail(w, r, err)
		return
	}
	h.writeSession(w, r, tokens)
}

// KeyAuthenticator authenticates X-API-Key credentials. RecordUse runs only for requests
// within the key's rate limit, so a flood of rejected requests causes no database writes.
type KeyAuthenticator interface {
	AuthenticateKey(ctx context.Context, key string) (principal.Principal, int, error)
	RecordUse(ctx context.Context, keyID uuid.UUID) error
}

// RequireAuth authenticates exactly one credential: a bearer token (native apps), the access
// cookie (web; unsafe methods also need the CSRF token and a same-origin Origin header) or an
// API key (integrations, rate limited per key). Sending more than one kind is a 400.
func (h *Handler) RequireAuth(keys KeyAuthenticator) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			p, err := h.authenticate(r, keys)
			if err != nil {
				if errors.Is(err, errKeyRateLimited) {
					w.Header().Set("Retry-After", "60")
				}
				h.fail(w, r, err)
				return
			}
			next.ServeHTTP(w, r.WithContext(principal.With(r.Context(), p)))
		})
	}
}

func (h *Handler) authenticate(r *http.Request, keys KeyAuthenticator) (principal.Principal, error) {
	authz := r.Header.Get("Authorization")
	key := r.Header.Get("X-API-Key")
	var access string
	if c, err := r.Cookie(h.web.Cookies.Access); err == nil {
		access = c.Value
	}
	kinds := 0
	for _, present := range []bool{authz != "", key != "", access != ""} {
		if present {
			kinds++
		}
	}
	switch {
	case kinds > 1:
		return principal.Principal{}, apierror.New(http.StatusBadRequest, apierror.AmbiguousCredentials, "Send only one kind of credential.")
	case authz != "":
		token, err := middleware.BearerToken(r)
		if err != nil {
			return principal.Principal{}, err
		}
		return h.svc.Authenticate(r.Context(), token)
	case access != "":
		if unsafeMethod(r.Method) {
			sessionID, ok := h.svc.SessionOf(access)
			if !ok {
				return principal.Principal{}, apierror.ErrUnauthenticated
			}
			if !h.web.sameOrigin(r) || !h.web.csrfValid(r, sessionID) {
				return principal.Principal{}, errCSRFFailed
			}
		}
		return h.svc.Authenticate(r.Context(), access)
	case key != "" && keys != nil:
		p, perMinute, err := keys.AuthenticateKey(r.Context(), key)
		if err != nil {
			return principal.Principal{}, err
		}
		if !h.limiter.Allow("apikey|"+p.APIKey.ID.String(), perMinute, time.Minute).Allowed {
			return principal.Principal{}, errKeyRateLimited
		}
		if err := keys.RecordUse(r.Context(), p.APIKey.ID); err != nil {
			return principal.Principal{}, err
		}
		return p, nil
	case key != "":
		return principal.Principal{}, apierror.Unauthorized(apierror.Unauthenticated, "API keys are not enabled on this server.")
	default:
		return principal.Principal{}, apierror.ErrUnauthenticated
	}
}

// UsersOnly rejects API keys on operations that are not open to integrations
// (docs/ARCHITECTURE.md §4.7).
func (h *Handler) UsersOnly(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if p, ok := principal.From(r.Context()); ok && p.APIKey != nil {
			h.fail(w, r, apierror.Forbiddenf("API keys cannot use this operation."))
			return
		}
		next.ServeHTTP(w, r)
	})
}

func unsafeMethod(m string) bool {
	return m != http.MethodGet && m != http.MethodHead && m != http.MethodOptions
}
