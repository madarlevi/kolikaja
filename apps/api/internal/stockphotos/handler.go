// SPDX-License-Identifier: AGPL-3.0-only
// Copyright (C) 2026 madarlevi

package stockphotos

import (
	"errors"
	"log/slog"
	"net/http"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/madarlevi/kolikaja/apps/api/internal/platform/apierror"
	"github.com/madarlevi/kolikaja/apps/api/internal/platform/httpx"
	"github.com/madarlevi/kolikaja/apps/api/internal/principal"
)

// Handler exposes searchStockPhotos, setStockPhoto, getStockPhotoPreview and getStockImage.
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
	out, err := h.svc.Search(r.Context(), p, dormitoryID, r.URL.Query().Get("q"), r.URL.Query().Get("source"))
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

// Image handles GET /dormitories/{dormitoryId}/stock-images/{imageId}/{variant}. A copy never
// changes (a new photo gets a new ID): private, immutable, constant ETag.
func (h *Handler) Image(w http.ResponseWriter, r *http.Request) {
	p, _ := principal.From(r.Context())
	dormitoryID, err := httpx.PathUUID(chi.URLParam(r, "dormitoryId"))
	if err != nil {
		h.fail(w, r, err)
		return
	}
	imageID, err := httpx.PathUUID(chi.URLParam(r, "imageId"))
	if err != nil {
		h.fail(w, r, err)
		return
	}
	variant := chi.URLParam(r, "variant")
	f, err := h.svc.Image(r.Context(), p, dormitoryID, imageID, variant)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	defer func() { _ = f.Close() }()
	hdr := w.Header()
	hdr.Set("Content-Type", "image/jpeg")
	hdr.Set("Cache-Control", "private, max-age=31536000, immutable")
	hdr.Set("ETag", `"`+imageID.String()+"-"+variant+`"`)
	hdr.Set("X-Content-Type-Options", "nosniff")
	http.ServeContent(w, r, "", time.Time{}, f)
}

// Preview handles GET /dormitories/{dormitoryId}/stock-photos/preview.
func (h *Handler) Preview(w http.ResponseWriter, r *http.Request) {
	p, _ := principal.From(r.Context())
	dormitoryID, err := httpx.PathUUID(chi.URLParam(r, "dormitoryId"))
	if err != nil {
		h.fail(w, r, err)
		return
	}
	q := r.URL.Query()
	img, err := h.svc.Preview(r.Context(), p, dormitoryID, q.Get("u"), q.Get("e"), q.Get("sig"))
	if err != nil {
		h.fail(w, r, err)
		return
	}
	hdr := w.Header()
	hdr.Set("Content-Type", "image/jpeg")
	hdr.Set("Content-Length", strconv.Itoa(len(img)))
	hdr.Set("Cache-Control", "private, max-age=3600")
	hdr.Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(http.StatusOK)
	// #nosec G705 -- a JPEG re-encoded by the server, served as image/jpeg with nosniff.
	_, _ = w.Write(img) //nolint:gosec // see above
}
