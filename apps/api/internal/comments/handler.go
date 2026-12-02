// SPDX-License-Identifier: AGPL-3.0-only
// Copyright (C) 2026 madarlevi

package comments

import (
	"log/slog"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/madarlevi/kolikaja/apps/api/internal/platform/apierror"
	"github.com/madarlevi/kolikaja/apps/api/internal/platform/httpx"
	"github.com/madarlevi/kolikaja/apps/api/internal/principal"
)

// Handler exposes the comment operations (users only).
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

func ids(r *http.Request, name string) (principal.Principal, uuid.UUID, uuid.UUID, error) {
	p, _ := principal.From(r.Context())
	dormitoryID, err := httpx.PathUUID(chi.URLParam(r, "dormitoryId"))
	if err != nil {
		return p, dormitoryID, uuid.Nil, err
	}
	other, err := httpx.PathUUID(chi.URLParam(r, name))
	return p, dormitoryID, other, err
}

// List handles GET /dormitories/{dormitoryId}/meals/{mealId}/comments.
func (h *Handler) List(w http.ResponseWriter, r *http.Request) {
	p, dormitoryID, mealID, err := ids(r, "mealId")
	if err != nil {
		h.fail(w, r, err)
		return
	}
	limit, err := httpx.QueryLimit(r)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	page, err := h.svc.List(r.Context(), p, dormitoryID, mealID, r.URL.Query().Get("cursor"), limit)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, page)
}

// Create handles POST /dormitories/{dormitoryId}/meals/{mealId}/comments.
func (h *Handler) Create(w http.ResponseWriter, r *http.Request) {
	p, dormitoryID, mealID, err := ids(r, "mealId")
	if err != nil {
		h.fail(w, r, err)
		return
	}
	var req BodyRequest
	if err := httpx.DecodeJSON(w, r, &req); err != nil {
		h.fail(w, r, err)
		return
	}
	c, err := h.svc.Create(r.Context(), p, dormitoryID, mealID, req)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, c)
}

// Update handles PATCH /dormitories/{dormitoryId}/comments/{commentId}.
func (h *Handler) Update(w http.ResponseWriter, r *http.Request) {
	p, dormitoryID, commentID, err := ids(r, "commentId")
	if err != nil {
		h.fail(w, r, err)
		return
	}
	var req BodyRequest
	if err := httpx.DecodeJSON(w, r, &req); err != nil {
		h.fail(w, r, err)
		return
	}
	c, err := h.svc.Update(r.Context(), p, dormitoryID, commentID, req)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, c)
}

// Delete handles DELETE /dormitories/{dormitoryId}/comments/{commentId}.
func (h *Handler) Delete(w http.ResponseWriter, r *http.Request) {
	p, dormitoryID, commentID, err := ids(r, "commentId")
	if err == nil {
		err = h.svc.Delete(r.Context(), p, dormitoryID, commentID)
	}
	if err != nil {
		h.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
