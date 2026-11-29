// SPDX-License-Identifier: AGPL-3.0-only
// Copyright (C) 2026 madarlevi

package auth

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/madarlevi/kolikaja/apps/api/internal/http/middleware"
	"github.com/madarlevi/kolikaja/apps/api/internal/platform/apierror"
	"github.com/madarlevi/kolikaja/apps/api/internal/platform/httpx"
	"github.com/madarlevi/kolikaja/apps/api/internal/platform/requestid"
	"github.com/madarlevi/kolikaja/apps/api/internal/principal"
)

// Handler exposes the authentication operations of the contract.
type Handler struct {
	svc     *Service
	limiter *middleware.Limiter
	logger  *slog.Logger
	web     WebConfig
}

// NewHandler returns the handler.
func NewHandler(svc *Service, limiter *middleware.Limiter, logger *slog.Logger, web WebConfig) *Handler {
	return &Handler{svc: svc, limiter: limiter, logger: logger, web: web}
}

func (h *Handler) fail(w http.ResponseWriter, r *http.Request, err error) {
	apierror.Write(w, r, h.logger, err)
}

func clientInfo(r *http.Request) ClientInfo {
	return ClientInfo{
		UserAgent: r.UserAgent(),
		Network:   middleware.TruncatedNetwork(r.Context()),
		RequestID: requestid.From(r.Context()),
	}
}

// Register handles POST /auth/register.
func (h *Handler) Register(w http.ResponseWriter, r *http.Request) {
	var req RegisterRequest
	if err := httpx.DecodeJSON(w, r, &req); err != nil {
		h.fail(w, r, err)
		return
	}
	user, err := h.svc.Register(r.Context(), req)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, user)
}

// CompleteSetup handles POST /auth/setup (first-run setup, docs/DECISIONS.md T-65).
func (h *Handler) CompleteSetup(w http.ResponseWriter, r *http.Request) {
	// Before decoding, validation and hashing: refuse names a DNS-rebinding page could use.
	if !SetupHostAllowed(r.Host, h.web.publicHost()) {
		h.fail(w, r, errSetupHost)
		return
	}
	var req RegisterRequest
	if err := httpx.DecodeJSON(w, r, &req); err != nil {
		h.fail(w, r, err)
		return
	}
	client := clientInfo(r)
	user, err := h.svc.CompleteSetup(r.Context(), req, client)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	network := ""
	if client.Network != nil {
		network = *client.Network
	}
	h.logger.InfoContext(r.Context(), "first-run setup completed", "user_id", user.ID, "network", network)
	httpx.WriteJSON(w, http.StatusCreated, user)
}

// maxFailuresPerAccount caps wrong-password attempts per account per hour across all
// client addresses (docs/ARCHITECTURE.md §11).
const maxFailuresPerAccount = 100

// loginLimits applies the per-client and per-account login limits (docs/ARCHITECTURE.md §11).
// It returns false after writing a 429; otherwise the returned function must be deferred: it
// counts the attempt as a failure when *failed is true at that point.
func (h *Handler) loginLimits(w http.ResponseWriter, r *http.Request, rawEmail string, failed *bool) (func(), bool) {
	email := strings.ToLower(strings.TrimSpace(rawEmail))
	if email == "" || len(email) > 254 {
		return func() {}, true // validation rejects it; no key from unbounded input
	}
	// Keys hold a hash, never the raw input, so their size is bounded.
	sum := sha256.Sum256([]byte(email))
	account := hex.EncodeToString(sum[:16])
	failures := "login-failures|" + account
	perClient := "login-account|" + middleware.ClientKey(r.Context()) + "|" + account
	if !h.limiter.Peek(failures, maxFailuresPerAccount) || !h.limiter.Allow(perClient, 5, time.Minute).Allowed {
		w.Header().Set("Retry-After", "60")
		h.fail(w, r, apierror.New(http.StatusTooManyRequests, apierror.RateLimited, "Too many login attempts. Try again later."))
		return nil, false
	}
	return func() {
		if *failed {
			h.limiter.Allow(failures, maxFailuresPerAccount, time.Hour)
		}
	}, true
}

// LoginNative handles POST /auth/native/login. Besides the per-IP route limit, attempts
// are limited per client and account, and failures per account across all clients.
func (h *Handler) LoginNative(w http.ResponseWriter, r *http.Request) {
	var req NativeLoginRequest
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
	tokens, err := h.svc.LoginNative(r.Context(), req, clientInfo(r))
	if err != nil {
		failed = errors.Is(err, errInvalidCredentials)
		h.fail(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, tokens)
}

// RefreshNative handles POST /auth/native/refresh.
func (h *Handler) RefreshNative(w http.ResponseWriter, r *http.Request) {
	var req NativeRefreshRequest
	if err := httpx.DecodeJSON(w, r, &req); err != nil {
		h.fail(w, r, err)
		return
	}
	tokens, err := h.svc.RefreshNative(r.Context(), req, clientInfo(r))
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, tokens)
}

// Logout handles POST /auth/logout: bearer token (native) or access cookie (web, with CSRF
// token and same-origin check). An expired but validly signed token is accepted. Web cookies
// are cleared only for same-origin requests.
func (h *Handler) Logout(w http.ResponseWriter, r *http.Request) {
	var token string
	if r.Header.Get("Authorization") != "" {
		t, err := middleware.BearerToken(r)
		if err != nil {
			h.fail(w, r, err)
			return
		}
		token = t
	} else if c, err := r.Cookie(h.web.Cookies.Access); err == nil && c.Value != "" {
		// Cookies are cleared only for a same-origin request, so a cross-site page cannot log
		// the user out (a form POST would otherwise apply the deletion cookies).
		if !h.web.sameOrigin(r) {
			h.fail(w, r, errCSRFFailed)
			return
		}
		sessionID, ok := h.svc.SessionOf(c.Value)
		if !ok {
			h.web.clearCookies(w) // unusable token: nothing to revoke
			w.WriteHeader(http.StatusNoContent)
			return
		}
		if !h.web.csrfValid(r, sessionID) {
			h.fail(w, r, errCSRFFailed)
			return
		}
		h.web.clearCookies(w)
		token = c.Value
	} else {
		if h.web.sameOrigin(r) {
			h.web.clearCookies(w)
		}
		h.fail(w, r, apierror.ErrUnauthenticated)
		return
	}
	if err := h.svc.Logout(r.Context(), token); err != nil {
		h.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// Me handles GET /me.
func (h *Handler) Me(w http.ResponseWriter, r *http.Request) {
	p, _ := principal.From(r.Context())
	user, err := h.svc.Me(r.Context(), p.UserID)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, user)
}
