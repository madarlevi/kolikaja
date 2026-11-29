// SPDX-License-Identifier: AGPL-3.0-only
// Copyright (C) 2026 madarlevi

package dormitories

import (
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/madarlevi/kolikaja/apps/api/internal/platform/httpx"
	"github.com/madarlevi/kolikaja/apps/api/internal/principal"
)

// ids parses {dormitoryId} and, when name is not empty, a second path UUID.
func (h *Handler) ids(w http.ResponseWriter, r *http.Request, name string) (principal.Principal, uuid.UUID, uuid.UUID, bool) {
	p, _ := principal.From(r.Context())
	d, err := httpx.PathUUID(chi.URLParam(r, "dormitoryId"))
	if err != nil {
		h.fail(w, r, err)
		return p, d, uuid.Nil, false
	}
	if name == "" {
		return p, d, uuid.Nil, true
	}
	other, err := httpx.PathUUID(chi.URLParam(r, name))
	if err != nil {
		h.fail(w, r, err)
		return p, d, other, false
	}
	return p, d, other, true
}

func (h *Handler) respond(w http.ResponseWriter, r *http.Request, status int, body any, err error) {
	if err != nil {
		h.fail(w, r, err)
		return
	}
	if body == nil {
		w.WriteHeader(status)
		return
	}
	httpx.WriteJSON(w, status, body)
}

// Update handles PATCH /dormitories/{dormitoryId}.
func (h *Handler) Update(w http.ResponseWriter, r *http.Request) {
	p, d, _, ok := h.ids(w, r, "")
	if !ok {
		return
	}
	var req UpdateRequest
	if err := httpx.DecodeJSON(w, r, &req); err != nil {
		h.fail(w, r, err)
		return
	}
	out, err := h.svc.Update(r.Context(), p, d, req)
	h.respond(w, r, http.StatusOK, out, err)
}

// Delete handles DELETE /dormitories/{dormitoryId}?confirm_slug=.
func (h *Handler) Delete(w http.ResponseWriter, r *http.Request) {
	p, d, _, ok := h.ids(w, r, "")
	if !ok {
		return
	}
	h.respond(w, r, http.StatusNoContent, nil, h.svc.Delete(r.Context(), p, d, r.URL.Query().Get("confirm_slug")))
}

// Leave handles POST /dormitories/{dormitoryId}/leave.
func (h *Handler) Leave(w http.ResponseWriter, r *http.Request) {
	p, d, _, ok := h.ids(w, r, "")
	if !ok {
		return
	}
	h.respond(w, r, http.StatusNoContent, nil, h.svc.Leave(r.Context(), p, d))
}

// ListMembers handles GET /dormitories/{dormitoryId}/members.
func (h *Handler) ListMembers(w http.ResponseWriter, r *http.Request) {
	p, d, _, ok := h.ids(w, r, "")
	if !ok {
		return
	}
	limit, err := httpx.QueryLimit(r)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	q := r.URL.Query()
	out, err := h.svc.ListMembers(r.Context(), p, d, q.Get("role"), q.Get("q"), q.Get("cursor"), limit)
	h.respond(w, r, http.StatusOK, out, err)
}

// GetMember handles GET /dormitories/{dormitoryId}/members/{userId}.
func (h *Handler) GetMember(w http.ResponseWriter, r *http.Request) {
	p, d, u, ok := h.ids(w, r, "userId")
	if !ok {
		return
	}
	out, err := h.svc.GetMember(r.Context(), p, d, u)
	h.respond(w, r, http.StatusOK, out, err)
}

// UpdateMember handles PATCH /dormitories/{dormitoryId}/members/{userId}.
func (h *Handler) UpdateMember(w http.ResponseWriter, r *http.Request) {
	p, d, u, ok := h.ids(w, r, "userId")
	if !ok {
		return
	}
	var req UpdateMemberRequest
	if err := httpx.DecodeJSON(w, r, &req); err != nil {
		h.fail(w, r, err)
		return
	}
	out, err := h.svc.UpdateMember(r.Context(), p, d, u, req)
	h.respond(w, r, http.StatusOK, out, err)
}

// RemoveMember handles DELETE /dormitories/{dormitoryId}/members/{userId}.
func (h *Handler) RemoveMember(w http.ResponseWriter, r *http.Request) {
	p, d, u, ok := h.ids(w, r, "userId")
	if !ok {
		return
	}
	h.respond(w, r, http.StatusNoContent, nil, h.svc.RemoveMember(r.Context(), p, d, u))
}

// ListInvitations handles GET /dormitories/{dormitoryId}/invitations.
func (h *Handler) ListInvitations(w http.ResponseWriter, r *http.Request) {
	p, d, _, ok := h.ids(w, r, "")
	if !ok {
		return
	}
	limit, err := httpx.QueryLimit(r)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	out, err := h.svc.ListInvitations(r.Context(), p, d, r.URL.Query().Get("cursor"), limit)
	h.respond(w, r, http.StatusOK, out, err)
}

// CreateInvitation handles POST /dormitories/{dormitoryId}/invitations.
func (h *Handler) CreateInvitation(w http.ResponseWriter, r *http.Request) {
	p, d, _, ok := h.ids(w, r, "")
	if !ok {
		return
	}
	var req CreateInvitationRequest
	if err := httpx.DecodeJSON(w, r, &req); err != nil {
		h.fail(w, r, err)
		return
	}
	inv, code, err := h.svc.CreateInvitation(r.Context(), p, d, req)
	h.respond(w, r, http.StatusCreated, map[string]any{"invitation": inv, "code": code}, err)
}

// RevokeInvitation handles DELETE /dormitories/{dormitoryId}/invitations/{invitationId}.
func (h *Handler) RevokeInvitation(w http.ResponseWriter, r *http.Request) {
	p, d, i, ok := h.ids(w, r, "invitationId")
	if !ok {
		return
	}
	h.respond(w, r, http.StatusNoContent, nil, h.svc.RevokeInvitation(r.Context(), p, d, i))
}

// PreviewInvitation handles POST /invitations/preview.
func (h *Handler) PreviewInvitation(w http.ResponseWriter, r *http.Request) {
	p, _ := principal.From(r.Context())
	var req InvitationCodeRequest
	if err := httpx.DecodeJSON(w, r, &req); err != nil {
		h.fail(w, r, err)
		return
	}
	out, err := h.svc.PreviewInvitation(r.Context(), p, req)
	h.respond(w, r, http.StatusOK, out, err)
}

// RedeemInvitation handles POST /invitations/redeem.
func (h *Handler) RedeemInvitation(w http.ResponseWriter, r *http.Request) {
	p, _ := principal.From(r.Context())
	var req InvitationCodeRequest
	if err := httpx.DecodeJSON(w, r, &req); err != nil {
		h.fail(w, r, err)
		return
	}
	out, err := h.svc.RedeemInvitation(r.Context(), p, req)
	h.respond(w, r, http.StatusCreated, out, err)
}
