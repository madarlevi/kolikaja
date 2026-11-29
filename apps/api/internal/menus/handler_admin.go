// SPDX-License-Identifier: AGPL-3.0-only
// Copyright (C) 2026 madarlevi

package menus

import (
	"net/http"

	"github.com/madarlevi/kolikaja/apps/api/internal/platform/httpx"
)

func (h *Handler) reply(w http.ResponseWriter, r *http.Request, status int, body any, err error) {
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

// GetMenu handles GET /dormitories/{dormitoryId}/menus/{menuId}.
func (h *Handler) GetMenu(w http.ResponseWriter, r *http.Request) {
	p, d, id, err := ids(r, "menuId")
	if err != nil {
		h.fail(w, r, err)
		return
	}
	out, err := h.svc.GetMenu(r.Context(), p, d, id)
	h.reply(w, r, http.StatusOK, out, err)
}

// UpdateMenu handles PATCH /dormitories/{dormitoryId}/menus/{menuId}.
func (h *Handler) UpdateMenu(w http.ResponseWriter, r *http.Request) {
	p, d, id, err := ids(r, "menuId")
	if err != nil {
		h.fail(w, r, err)
		return
	}
	var req UpdateMenuRequest
	if err := httpx.DecodeJSON(w, r, &req); err != nil {
		h.fail(w, r, err)
		return
	}
	out, err := h.svc.UpdateMenu(r.Context(), p, d, id, req)
	h.reply(w, r, http.StatusOK, out, err)
}

// DeleteMenu handles DELETE /dormitories/{dormitoryId}/menus/{menuId}.
func (h *Handler) DeleteMenu(w http.ResponseWriter, r *http.Request) {
	p, d, id, err := ids(r, "menuId")
	if err != nil {
		h.fail(w, r, err)
		return
	}
	h.reply(w, r, http.StatusNoContent, nil, h.svc.DeleteMenu(r.Context(), p, d, id))
}

// CreateMeal handles POST /dormitories/{dormitoryId}/menus/{menuId}/meals.
func (h *Handler) CreateMeal(w http.ResponseWriter, r *http.Request) {
	p, d, id, err := ids(r, "menuId")
	if err != nil {
		h.fail(w, r, err)
		return
	}
	var req CreateMealRequest
	if err := httpx.DecodeJSON(w, r, &req); err != nil {
		h.fail(w, r, err)
		return
	}
	out, err := h.svc.CreateMeal(r.Context(), p, d, id, req)
	h.reply(w, r, http.StatusCreated, out, err)
}

// UpdateMeal handles PATCH /dormitories/{dormitoryId}/meals/{mealId}.
func (h *Handler) UpdateMeal(w http.ResponseWriter, r *http.Request) {
	p, d, id, err := ids(r, "mealId")
	if err != nil {
		h.fail(w, r, err)
		return
	}
	var req UpdateMealRequest
	if err := httpx.DecodeJSON(w, r, &req); err != nil {
		h.fail(w, r, err)
		return
	}
	out, err := h.svc.UpdateMeal(r.Context(), p, d, id, req)
	h.reply(w, r, http.StatusOK, out, err)
}

// DeleteMeal handles DELETE /dormitories/{dormitoryId}/meals/{mealId}.
func (h *Handler) DeleteMeal(w http.ResponseWriter, r *http.Request) {
	p, d, id, err := ids(r, "mealId")
	if err != nil {
		h.fail(w, r, err)
		return
	}
	h.reply(w, r, http.StatusNoContent, nil, h.svc.DeleteMeal(r.Context(), p, d, id))
}

// ListCategories handles GET /dormitories/{dormitoryId}/meal-categories.
func (h *Handler) ListCategories(w http.ResponseWriter, r *http.Request) {
	p, d, _, err := ids(r, "")
	if err != nil {
		h.fail(w, r, err)
		return
	}
	out, err := h.svc.ListCategories(r.Context(), p, d)
	h.reply(w, r, http.StatusOK, map[string]any{"data": out}, err)
}

// CreateCategory handles POST /dormitories/{dormitoryId}/meal-categories.
func (h *Handler) CreateCategory(w http.ResponseWriter, r *http.Request) {
	p, d, _, err := ids(r, "")
	if err != nil {
		h.fail(w, r, err)
		return
	}
	var req CategoryRequest
	if err := httpx.DecodeJSON(w, r, &req); err != nil {
		h.fail(w, r, err)
		return
	}
	out, err := h.svc.CreateCategory(r.Context(), p, d, req)
	h.reply(w, r, http.StatusCreated, out, err)
}

// UpdateCategory handles PATCH /dormitories/{dormitoryId}/meal-categories/{categoryId}.
func (h *Handler) UpdateCategory(w http.ResponseWriter, r *http.Request) {
	p, d, id, err := ids(r, "categoryId")
	if err != nil {
		h.fail(w, r, err)
		return
	}
	var req CategoryRequest
	if err := httpx.DecodeJSON(w, r, &req); err != nil {
		h.fail(w, r, err)
		return
	}
	out, err := h.svc.UpdateCategory(r.Context(), p, d, id, req)
	h.reply(w, r, http.StatusOK, out, err)
}

// DeleteCategory handles DELETE /dormitories/{dormitoryId}/meal-categories/{categoryId}.
func (h *Handler) DeleteCategory(w http.ResponseWriter, r *http.Request) {
	p, d, id, err := ids(r, "categoryId")
	if err != nil {
		h.fail(w, r, err)
		return
	}
	h.reply(w, r, http.StatusNoContent, nil, h.svc.DeleteCategory(r.Context(), p, d, id))
}

// ImportMenus handles POST /dormitories/{dormitoryId}/menus/import (menu integration).
func (h *Handler) ImportMenus(w http.ResponseWriter, r *http.Request) {
	p, d, _, err := ids(r, "")
	if err != nil {
		h.fail(w, r, err)
		return
	}
	var req ImportRequest
	if err := httpx.DecodeJSON(w, r, &req); err != nil {
		h.fail(w, r, err)
		return
	}
	out, err := h.svc.ImportMenus(r.Context(), p, d, req)
	h.reply(w, r, http.StatusOK, out, err)
}
