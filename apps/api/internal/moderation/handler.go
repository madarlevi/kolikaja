// SPDX-License-Identifier: AGPL-3.0-only
// Copyright (C) 2026 madarlevi

package moderation

import (
	"log/slog"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/madarlevi/kolikaja/apps/api/internal/platform/apierror"
	"github.com/madarlevi/kolikaja/apps/api/internal/platform/httpx"
	"github.com/madarlevi/kolikaja/apps/api/internal/principal"
)

// Handler exposes reports and sanctions (users only).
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
	if err != nil || name == "" {
		return p, dormitoryID, uuid.Nil, err
	}
	other, err := httpx.PathUUID(chi.URLParam(r, name))
	return p, dormitoryID, other, err
}

// CreateReport handles POST /dormitories/{dormitoryId}/reports.
func (h *Handler) CreateReport(w http.ResponseWriter, r *http.Request) {
	p, dormitoryID, _, err := ids(r, "")
	if err != nil {
		h.fail(w, r, err)
		return
	}
	var req CreateReportRequest
	if err := httpx.DecodeJSON(w, r, &req); err != nil {
		h.fail(w, r, err)
		return
	}
	out, err := h.svc.CreateReport(r.Context(), p, dormitoryID, req)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, out)
}

// ListReports handles GET /dormitories/{dormitoryId}/reports.
func (h *Handler) ListReports(w http.ResponseWriter, r *http.Request) {
	p, dormitoryID, _, err := ids(r, "")
	if err != nil {
		h.fail(w, r, err)
		return
	}
	limit, err := httpx.QueryLimit(r)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	q := r.URL.Query()
	page, err := h.svc.ListReports(r.Context(), p, dormitoryID, q.Get("status"), q.Get("cursor"), limit)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, page)
}

// GetReport handles GET /dormitories/{dormitoryId}/reports/{reportId}.
func (h *Handler) GetReport(w http.ResponseWriter, r *http.Request) {
	p, dormitoryID, reportID, err := ids(r, "reportId")
	if err != nil {
		h.fail(w, r, err)
		return
	}
	out, err := h.svc.GetReport(r.Context(), p, dormitoryID, reportID)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, out)
}

// ResolveReport handles POST /dormitories/{dormitoryId}/reports/{reportId}/resolve.
func (h *Handler) ResolveReport(w http.ResponseWriter, r *http.Request) {
	p, dormitoryID, reportID, err := ids(r, "reportId")
	if err != nil {
		h.fail(w, r, err)
		return
	}
	var req ResolveReportRequest
	if err := httpx.DecodeJSON(w, r, &req); err != nil {
		h.fail(w, r, err)
		return
	}
	out, err := h.svc.ResolveReport(r.Context(), p, dormitoryID, reportID, req)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, out)
}

// EscalateReport handles POST /dormitories/{dormitoryId}/reports/{reportId}/escalate.
func (h *Handler) EscalateReport(w http.ResponseWriter, r *http.Request) {
	p, dormitoryID, reportID, err := ids(r, "reportId")
	if err != nil {
		h.fail(w, r, err)
		return
	}
	var req EscalateReportRequest
	if err := httpx.DecodeJSON(w, r, &req); err != nil {
		h.fail(w, r, err)
		return
	}
	out, err := h.svc.EscalateReport(r.Context(), p, dormitoryID, reportID, req)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, out)
}

// ListSanctions handles GET /dormitories/{dormitoryId}/sanctions.
func (h *Handler) ListSanctions(w http.ResponseWriter, r *http.Request) {
	p, dormitoryID, _, err := ids(r, "")
	if err != nil {
		h.fail(w, r, err)
		return
	}
	q := r.URL.Query()
	activeOnly := true
	switch q.Get("active_only") {
	case "", "true":
	case "false":
		activeOnly = false
	default:
		h.fail(w, r, apierror.BadRequestf("active_only must be true or false."))
		return
	}
	var userID *uuid.UUID
	if raw := q.Get("user_id"); raw != "" {
		id, err := uuid.Parse(raw)
		if err != nil || len(raw) != 36 {
			h.fail(w, r, apierror.BadRequestf("user_id must be a UUID."))
			return
		}
		userID = &id
	}
	limit, err := httpx.QueryLimit(r)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	page, err := h.svc.ListSanctions(r.Context(), p, dormitoryID, activeOnly, userID, q.Get("cursor"), limit)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, page)
}

// CreateSanction handles POST /dormitories/{dormitoryId}/sanctions.
func (h *Handler) CreateSanction(w http.ResponseWriter, r *http.Request) {
	p, dormitoryID, _, err := ids(r, "")
	if err != nil {
		h.fail(w, r, err)
		return
	}
	var req CreateSanctionRequest
	if err := httpx.DecodeJSON(w, r, &req); err != nil {
		h.fail(w, r, err)
		return
	}
	out, err := h.svc.CreateSanction(r.Context(), p, dormitoryID, req)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, out)
}

// RevokeSanction handles POST /dormitories/{dormitoryId}/sanctions/{sanctionId}/revoke.
func (h *Handler) RevokeSanction(w http.ResponseWriter, r *http.Request) {
	p, dormitoryID, sanctionID, err := ids(r, "sanctionId")
	if err != nil {
		h.fail(w, r, err)
		return
	}
	var req RevokeSanctionRequest
	if err := httpx.DecodeJSON(w, r, &req); err != nil {
		h.fail(w, r, err)
		return
	}
	out, err := h.svc.RevokeSanction(r.Context(), p, dormitoryID, sanctionID, req)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, out)
}
