// SPDX-License-Identifier: AGPL-3.0-only
// Copyright (C) 2026 madarlevi

package stockphotos

import (
	"errors"
	"log/slog"
	"net/http"

	"github.com/go-chi/chi/v5"

	"github.com/madarlevi/kolikaja/apps/api/internal/platform/apierror"
	"github.com/madarlevi/kolikaja/apps/api/internal/platform/httpx"
	"github.com/madarlevi/kolikaja/apps/api/internal/principal"
)

// Handler exposes searchStockPhotos and setStockPhoto.
type Handler struct {
	svc    *Service
	logger *slog.Logger
}

// NewHandler returns the handler.
func NewHandler(svc *Service, logger *slog.Logger) *Handler {
	return &Handler{svc: svc, logger: logger}
}

func (h *Handler) fail(w http.ResponseWriter, r *http.Request, err error) {
	var budget ErrBudget
	if errors.As(err, &budget) {
		w.Header().Set("Retry-After", budget.retryAfterSeconds())
		err = apierror.New(http.StatusTooManyRequests, apierror.RateLimited, "The photo search budget of this server is used up. Try again later.")
	}
	apierror.Write(w, r, h.logger, err)
}

// Search handles GET /dormitories/{dormitoryId}/stock-photos/search.
func (h *Handler) Search(w http.ResponseWriter, r *http.Request) {
	p, _ := principal.From(r.Context())
	dormitoryID, err := httpx.PathUUID(chi.URLParam(r, "dormitoryId"))
	if err != nil {
		h.fail(w, r, err)
		return
	}
	out, err := h.svc.Search(r.Context(), p, dormitoryID, r.URL.Query().Get("q"))
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, out)
}

// Set handles PUT /dormitories/{dormitoryId}/stock-photos.
func (h *Handler) Set(w http.ResponseWriter, r *http.Request) {
	p, _ := principal.From(r.Context())
	dormitoryID, err := httpx.PathUUID(chi.URLParam(r, "dormitoryId"))
	if err != nil {
		h.fail(w, r, err)
		return
	}
	var req SetRequest
	if err := httpx.DecodeJSON(w, r, &req); err != nil {
		h.fail(w, r, err)
		return
	}
	out, err := h.svc.Set(r.Context(), p, dormitoryID, req)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, out)
}
