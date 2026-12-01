// SPDX-License-Identifier: AGPL-3.0-only
// Copyright (C) 2026 madarlevi

package notifications

import (
	"log/slog"
	"net/http"

	"github.com/go-chi/chi/v5"

	"github.com/madarlevi/kolikaja/apps/api/internal/platform/apierror"
	"github.com/madarlevi/kolikaja/apps/api/internal/platform/httpx"
	"github.com/madarlevi/kolikaja/apps/api/internal/principal"
)

// Handler exposes the caller's notifications (users only).
type Handler struct {
	svc    *Service
	logger *slog.Logger
}

// NewHandler returns the handler.
func NewHandler(svc *Service, logger *slog.Logger) *Handler {
	return &Handler{svc: svc, logger: logger}
}

func (h *Handler) fail(w http.ResponseWriter, r *http.Request, err error) {
	apierror.Write(w, r, h.logger, err)
}

// List handles GET /me/notifications.
func (h *Handler) List(w http.ResponseWriter, r *http.Request) {
	p, _ := principal.From(r.Context())
	q := r.URL.Query()
	unread := false
	switch q.Get("unread_only") {
	case "", "false":
	case "true":
		unread = true
	default:
		h.fail(w, r, apierror.BadRequestf("unread_only must be true or false."))
		return
	}
	limit, err := httpx.QueryLimit(r)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	page, err := h.svc.List(r.Context(), p, unread, q.Get("cursor"), limit)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, page)
}

// Unread handles GET /me/notifications/unread-count.
func (h *Handler) Unread(w http.ResponseWriter, r *http.Request) {
	p, _ := principal.From(r.Context())
	c, err := h.svc.Unread(r.Context(), p)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, c)
}

// MarkRead handles POST /me/notifications/{notificationId}/read.
func (h *Handler) MarkRead(w http.ResponseWriter, r *http.Request) {
	p, _ := principal.From(r.Context())
	id, err := httpx.PathUUID(chi.URLParam(r, "notificationId"))
	if err == nil {
		err = h.svc.MarkRead(r.Context(), p, id)
	}
	if err != nil {
		h.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// MarkAllRead handles POST /me/notifications/read-all.
func (h *Handler) MarkAllRead(w http.ResponseWriter, r *http.Request) {
	p, _ := principal.From(r.Context())
	if err := h.svc.MarkAllRead(r.Context(), p); err != nil {
		h.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
