// SPDX-License-Identifier: AGPL-3.0-only
// Copyright (C) 2026 madarlevi

package photos

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"mime"
	"mime/multipart"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/madarlevi/kolikaja/apps/api/internal/platform/apierror"
	"github.com/madarlevi/kolikaja/apps/api/internal/platform/httpx"
	"github.com/madarlevi/kolikaja/apps/api/internal/principal"
)

// Handler exposes the photo operations (users only).
type Handler struct {
	svc      *Service
	logger   *slog.Logger
	maxBytes int64
	// slots caps the uploads being received or processed, in all and per user (T-72).
	slots *uploadSlots
}

// NewHandler returns the handler; maxBytes is PHOTO_MAX_BYTES and concurrency
// PHOTO_UPLOAD_CONCURRENCY (at least 1).
func NewHandler(svc *Service, logger *slog.Logger, maxBytes int64, concurrency int) *Handler {
	return &Handler{svc: svc, logger: logger, maxBytes: maxBytes, slots: newUploadSlots(concurrency, perUserUploads)}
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

// uploadTimeout bounds reading and processing one upload (slow mobile networks); it replaces
// the general per-request timeout for this operation. Reading the body has a shorter deadline,
// so a slow sender cannot hold an upload slot for the whole time (T-72).
const (
	uploadTimeout   = 2 * time.Minute
	bodyReadTimeout = time.Minute
)

// errBusy: every upload slot is taken; the client retries after a short pause.
var errBusy = apierror.New(http.StatusTooManyRequests, apierror.RateLimited, "Too many photos are being uploaded right now. Try again in a few seconds.")

// multipartOverhead allows for the part headers and boundaries around the file.
const multipartOverhead = 64 << 10

var errTooLarge = apierror.New(http.StatusRequestEntityTooLarge, apierror.PayloadTooLarge, "The file is too large.")

// Upload handles POST /dormitories/{dormitoryId}/meals/{mealId}/photos (multipart/form-data,
// one part named "file").
func (h *Handler) Upload(w http.ResponseWriter, r *http.Request) {
	p, dormitoryID, mealID, err := ids(r, "mealId")
	if err != nil {
		h.fail(w, r, err)
		return
	}
	mediaType, params, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || mediaType != "multipart/form-data" || params["boundary"] == "" {
		h.fail(w, r, apierror.New(http.StatusUnsupportedMediaType, apierror.UnsupportedMedia, "Content-Type must be multipart/form-data."))
		return
	}
	// Refuse before reading the body when the upload is not allowed anyway.
	if err := h.svc.CheckUpload(r.Context(), p, dormitoryID, mealID); err != nil {
		h.fail(w, r, err)
		return
	}
	// Caps on uploads in progress (per user, then in all), taken before the body is read and
	// given back however the request ends.
	release, ok := h.slots.acquire(p.UserID)
	if !ok {
		w.Header().Set("Retry-After", "10")
		h.fail(w, r, errBusy)
		return
	}
	defer release()
	start := time.Now()
	deadline := start.Add(uploadTimeout)
	rc := http.NewResponseController(w)
	_ = rc.SetReadDeadline(start.Add(bodyReadTimeout)) // not supported by every ResponseWriter (tests)
	_ = rc.SetWriteDeadline(deadline.Add(10 * time.Second))
	ctx, cancel := context.WithDeadline(context.WithoutCancel(r.Context()), deadline)
	defer cancel()

	r.Body = http.MaxBytesReader(w, r.Body, h.maxBytes+multipartOverhead)
	data, err := h.readFile(multipart.NewReader(r.Body, params["boundary"]))
	if err != nil {
		h.fail(w, r, err)
		return
	}
	photo, err := h.svc.Upload(ctx, p, dormitoryID, mealID, data)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, photo)
}

// readFile returns the content of the only part, "file", within the size limit.
func (h *Handler) readFile(mr *multipart.Reader) ([]byte, error) {
	var data []byte
	found := false
	for {
		part, err := mr.NextPart()
		if errors.Is(err, io.EOF) {
			break
		}
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			return nil, errTooLarge
		}
		if err != nil {
			return nil, apierror.BadRequestf("The multipart body is malformed.")
		}
		if part.FormName() != "file" || found {
			_ = part.Close()
			return nil, apierror.BadRequestf("The body must contain exactly one part named file.")
		}
		found = true
		data, err = io.ReadAll(io.LimitReader(part, h.maxBytes+1))
		_ = part.Close()
		if errors.As(err, &tooLarge) {
			return nil, errTooLarge
		}
		if err != nil {
			return nil, apierror.BadRequestf("The multipart body is malformed.")
		}
		if int64(len(data)) > h.maxBytes {
			return nil, errTooLarge
		}
	}
	if !found {
		return nil, apierror.BadRequestf("The body must contain exactly one part named file.")
	}
	return data, nil
}

func (h *Handler) list(w http.ResponseWriter, r *http.Request, byMeal bool) {
	p, _ := principal.From(r.Context())
	dormitoryID, err := httpx.PathUUID(chi.URLParam(r, "dormitoryId"))
	if err != nil {
		h.fail(w, r, err)
		return
	}
	var mealID *uuid.UUID
	if byMeal {
		id, err := httpx.PathUUID(chi.URLParam(r, "mealId"))
		if err != nil {
			h.fail(w, r, err)
			return
		}
		mealID = &id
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

// ListMeal handles GET /dormitories/{dormitoryId}/meals/{mealId}/photos.
func (h *Handler) ListMeal(w http.ResponseWriter, r *http.Request) { h.list(w, r, true) }

// ListDormitory handles GET /dormitories/{dormitoryId}/photos.
func (h *Handler) ListDormitory(w http.ResponseWriter, r *http.Request) { h.list(w, r, false) }

// Get handles GET /dormitories/{dormitoryId}/photos/{photoId}.
func (h *Handler) Get(w http.ResponseWriter, r *http.Request) {
	p, dormitoryID, photoID, err := ids(r, "photoId")
	if err != nil {
		h.fail(w, r, err)
		return
	}
	photo, err := h.svc.Get(r.Context(), p, dormitoryID, photoID)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, photo)
}

// Delete handles DELETE /dormitories/{dormitoryId}/photos/{photoId}.
func (h *Handler) Delete(w http.ResponseWriter, r *http.Request) {
	p, dormitoryID, photoID, err := ids(r, "photoId")
	if err == nil {
		err = h.svc.Delete(r.Context(), p, dormitoryID, photoID)
	}
	if err != nil {
		h.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// Vote handles PUT /dormitories/{dormitoryId}/photos/{photoId}/my-vote.
func (h *Handler) Vote(w http.ResponseWriter, r *http.Request) {
	p, dormitoryID, photoID, err := ids(r, "photoId")
	if err != nil {
		h.fail(w, r, err)
		return
	}
	var req VoteRequest
	if err := httpx.DecodeJSON(w, r, &req); err != nil {
		h.fail(w, r, err)
		return
	}
	review, err := h.svc.Vote(r.Context(), p, dormitoryID, photoID, req)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, review)
}

// DeleteVote handles DELETE /dormitories/{dormitoryId}/photos/{photoId}/my-vote.
func (h *Handler) DeleteVote(w http.ResponseWriter, r *http.Request) {
	p, dormitoryID, photoID, err := ids(r, "photoId")
	if err == nil {
		err = h.svc.DeleteVote(r.Context(), p, dormitoryID, photoID)
	}
	if err != nil {
		h.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// Image handles GET /dormitories/{dormitoryId}/photos/{photoId}/images/{variant}. Variants never
// change (a new photo gets a new ID), so they are cacheable by the browser only (private) and
// carry a constant ETag.
func (h *Handler) Image(w http.ResponseWriter, r *http.Request) {
	p, dormitoryID, photoID, err := ids(r, "photoId")
	if err != nil {
		h.fail(w, r, err)
		return
	}
	variant := chi.URLParam(r, "variant")
	f, err := h.svc.Image(r.Context(), p, dormitoryID, photoID, variant)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	defer func() { _ = f.Close() }()
	hdr := w.Header()
	hdr.Set("Content-Type", "image/jpeg")
	hdr.Set("Cache-Control", "private, max-age=31536000, immutable")
	hdr.Set("ETag", `"`+photoID.String()+"-"+variant+`"`)
	hdr.Set("X-Content-Type-Options", "nosniff")
	http.ServeContent(w, r, "", time.Time{}, f)
}
