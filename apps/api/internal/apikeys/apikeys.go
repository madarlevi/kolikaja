// SPDX-License-Identifier: AGPL-3.0-only
// Copyright (C) 2026 madarlevi

// Package apikeys implements dormitory API keys for integrations such as a menu application
// (docs/ARCHITECTURE.md §4.7, docs/integration/menu-api.md): creation, listing and revocation
// by dormitory administrators, and authentication of the X-API-Key header.
package apikeys

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base32"
	"encoding/base64"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/madarlevi/kolikaja/apps/api/internal/audit"
	"github.com/madarlevi/kolikaja/apps/api/internal/authz"
	"github.com/madarlevi/kolikaja/apps/api/internal/platform/apierror"
	"github.com/madarlevi/kolikaja/apps/api/internal/platform/httpx"
	"github.com/madarlevi/kolikaja/apps/api/internal/platform/validate"
	"github.com/madarlevi/kolikaja/apps/api/internal/principal"
	"github.com/madarlevi/kolikaja/apps/api/internal/userref"
)

// Scopes a dormitory key may have.
var dormitoryScopes = []string{"menus:read", "menus:write", "stats:read", "announcements:write", "dormitories:read"}

// APIKey is the contract schema ApiKey.
type APIKey struct {
	ID                 uuid.UUID       `json:"id"`
	Name               string          `json:"name"`
	Prefix             string          `json:"prefix"`
	DormitoryID        *uuid.UUID      `json:"dormitory_id"`
	Scopes             []string        `json:"scopes"`
	RateLimitPerMinute int             `json:"rate_limit_per_minute"`
	CreatedBy          userref.UserRef `json:"created_by"`
	CreatedAt          time.Time       `json:"created_at"`
	ExpiresAt          time.Time       `json:"expires_at"`
	LastUsedAt         *time.Time      `json:"last_used_at"`
	UseCount           int64           `json:"use_count"`
	RevokedAt          *time.Time      `json:"revoked_at"`
	Status             string          `json:"status"`
}

// CreateRequest is the contract schema CreateApiKeyRequest.
type CreateRequest struct {
	Name               string   `json:"name"`
	Scopes             []string `json:"scopes"`
	ExpiresInDays      int      `json:"expires_in_days"`
	RateLimitPerMinute *int     `json:"rate_limit_per_minute"`
}

// Service implements the API key use cases.
type Service struct {
	pool   *pgxpool.Pool
	now    func() time.Time
	logger *slog.Logger
}

// NewService returns the service.
func NewService(pool *pgxpool.Pool, now func() time.Time, logger *slog.Logger) *Service {
	return &Service{pool: pool, now: now, logger: logger}
}

var base32Lower = base32.NewEncoding("abcdefghijklmnopqrstuvwxyz234567").WithPadding(base32.NoPadding)

// newKey returns kk_<12 base32 characters>_<32 random bytes base64url> and its prefix.
func newKey() (key, prefix string, err error) {
	p := make([]byte, 8)
	secret := make([]byte, 32)
	if _, err := rand.Read(p); err != nil {
		return "", "", err
	}
	if _, err := rand.Read(secret); err != nil {
		return "", "", err
	}
	prefix = base32Lower.EncodeToString(p)[:12]
	return "kk_" + prefix + "_" + base64.RawURLEncoding.EncodeToString(secret), prefix, nil
}

// Generate returns a new key, its public prefix and the stored hash (also used by test
// fixtures that insert keys directly).
func Generate() (key, prefix string, hash []byte, err error) {
	key, prefix, err = newKey()
	if err != nil {
		return "", "", nil, err
	}
	return key, prefix, hashKey(key), nil
}

func hashKey(key string) []byte {
	sum := sha256.Sum256([]byte(key))
	return sum[:]
}

var errUnauthenticated = apierror.Unauthorized(apierror.Unauthenticated, "The API key is invalid, expired or revoked.")

// AuthenticateKey checks an X-API-Key value and returns its principal and per-minute limit.
// The key is split at the first two underscores (the secret may contain more). A dormitory
// key works only while its creator is still an active administrator of that dormitory, has not
// deleted the account and has no active ban or suspension there or instance-wide (defense in
// depth: demotion, removal and leaving also revoke the keys; a suspended administrator must not
// keep writing through a key).
func (s *Service) AuthenticateKey(ctx context.Context, key string) (principal.Principal, int, error) {
	parts := strings.SplitN(key, "_", 3)
	if len(key) > 200 || len(parts) != 3 || parts[0] != "kk" || len(parts[1]) != 12 || parts[2] == "" {
		return principal.Principal{}, 0, errUnauthenticated
	}
	var (
		id          uuid.UUID
		dormitoryID *uuid.UUID
		stored      []byte
		scopes      []string
		perMinute   int
	)
	err := s.pool.QueryRow(ctx, `
		SELECT k.id, k.dormitory_id, k.key_hash, k.scopes, k.rate_limit_per_minute
		FROM api_keys k LEFT JOIN dormitories d ON d.id = k.dormitory_id
		WHERE k.key_prefix = $1 AND k.revoked_at IS NULL AND k.expires_at > $2
		  AND (k.dormitory_id IS NULL OR (d.deleted_at IS NULL AND EXISTS (
		      SELECT 1 FROM dormitory_members m JOIN users u ON u.id = m.user_id
		      WHERE m.dormitory_id = k.dormitory_id AND m.user_id = k.created_by AND m.role = 'admin' AND m.left_at IS NULL
		        AND u.deleted_at IS NULL)
		    AND NOT EXISTS (
		      SELECT 1 FROM user_sanctions sa
		      WHERE sa.user_id = k.created_by AND sa.kind IN ('ban', 'suspension') AND sa.revoked_at IS NULL
		        AND (sa.dormitory_id = k.dormitory_id OR sa.dormitory_id IS NULL)
		        AND sa.starts_at <= now() AND (sa.ends_at IS NULL OR sa.ends_at > now()))))`, parts[1], s.now()).Scan(&id, &dormitoryID, &stored, &scopes, &perMinute)
	if errors.Is(err, pgx.ErrNoRows) {
		return principal.Principal{}, 0, errUnauthenticated
	}
	if err != nil {
		return principal.Principal{}, 0, fmt.Errorf("apikeys: lookup: %w", err)
	}
	if subtle.ConstantTimeCompare(stored, hashKey(key)) != 1 {
		s.logger.WarnContext(ctx, "api key authentication failed", "api_key_id", id.String())
		return principal.Principal{}, 0, errUnauthenticated
	}
	k := &principal.APIKey{ID: id, Scopes: scopes}
	if dormitoryID != nil {
		k.DormitoryID = *dormitoryID
	}
	return principal.Principal{APIKey: k}, perMinute, nil
}

// RecordUse updates the usage counters of an authenticated key.
func (s *Service) RecordUse(ctx context.Context, id uuid.UUID) error {
	if _, err := s.pool.Exec(ctx, `UPDATE api_keys SET last_used_at = $2, use_count = use_count + 1 WHERE id = $1`, id, s.now()); err != nil {
		return fmt.Errorf("apikeys: usage: %w", err)
	}
	return nil
}

// adminWriter requires an administrator without an active suspension (read-only mode).
func (s *Service) adminWriter(ctx context.Context, p principal.Principal, dormitoryID uuid.UUID) error {
	if _, err := authz.Access(ctx, s.pool, p, dormitoryID, authz.RoleAdmin); err != nil {
		return err
	}
	return authz.Writable(ctx, s.pool, p, dormitoryID)
}

// Create creates a dormitory key; the full key is returned only here.
func (s *Service) Create(ctx context.Context, p principal.Principal, dormitoryID uuid.UUID, req CreateRequest) (APIKey, string, error) {
	if err := s.adminWriter(ctx, p, dormitoryID); err != nil {
		return APIKey{}, "", err
	}
	var v validate.Collector
	name := validate.Text(req.Name)
	v.Length("name", name, 1, 100, false)
	if len(req.Scopes) < 1 || len(req.Scopes) > 5 {
		v.Add("scopes", "invalid_value")
	}
	seen := map[string]bool{}
	for _, sc := range req.Scopes {
		if seen[sc] || !contains(dormitoryScopes, sc) {
			v.Add("scopes", "invalid_value")
			break
		}
		seen[sc] = true
	}
	if req.ExpiresInDays < 1 || req.ExpiresInDays > 730 {
		v.Add("expires_in_days", "out_of_range")
	}
	perMinute := 60
	if req.RateLimitPerMinute != nil {
		perMinute = *req.RateLimitPerMinute
		if perMinute < 1 || perMinute > 1000 {
			v.Add("rate_limit_per_minute", "out_of_range")
		}
	}
	if err := v.Err(); err != nil {
		return APIKey{}, "", err
	}
	key, prefix, err := newKey()
	if err != nil {
		return APIKey{}, "", err
	}
	id, err := uuid.NewV7()
	if err != nil {
		return APIKey{}, "", err
	}
	now := s.now().UTC()
	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		// Re-check the role with the caller's membership row locked, so that a concurrent
		// demotion or leave (which revokes the caller's keys) cannot miss this key.
		if err := authz.RequireLocked(ctx, tx, dormitoryID, p.UserID, authz.RoleAdmin); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO api_keys (id, dormitory_id, name, key_prefix, key_hash, scopes, rate_limit_per_minute, created_by, created_at, expires_at)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)`,
			id, dormitoryID, name, prefix, hashKey(key), req.Scopes, perMinute, p.UserID, now, now.AddDate(0, 0, req.ExpiresInDays)); err != nil {
			return fmt.Errorf("apikeys: insert: %w", err)
		}
		e := audit.Actor(p.UserID, nil)
		did, kid := dormitoryID, id
		e.DormitoryID, e.Action, e.TargetType, e.TargetID = &did, "api_key.created", "api_key", &kid
		e.Metadata = map[string]any{"scopes": req.Scopes, "name": name}
		return audit.Write(ctx, tx, e)
	})
	if err != nil {
		return APIKey{}, "", err
	}
	created, err := s.get(ctx, dormitoryID, id)
	return created, key, err
}

// Complete queries are constants (compile-time concatenation only, never input).
const (
	selectKeyByID         = selectKeys + ` WHERE k.id = $1 AND k.dormitory_id = $2`
	selectKeysOfDormitory = selectKeys + ` WHERE k.dormitory_id = $1 ORDER BY k.created_at DESC, k.id DESC`
)

const selectKeys = `
	SELECT k.id, k.name, k.key_prefix, k.dormitory_id, k.scopes, k.rate_limit_per_minute, u.id, u.display_name,
	       u.deleted_at IS NOT NULL, k.created_at, k.expires_at, k.last_used_at, k.use_count, k.revoked_at
	FROM api_keys k JOIN users u ON u.id = k.created_by`

func (s *Service) scan(row pgx.Row) (APIKey, error) {
	var k APIKey
	var creator uuid.UUID
	var creatorName *string
	var creatorDeleted bool
	err := row.Scan(&k.ID, &k.Name, &k.Prefix, &k.DormitoryID, &k.Scopes, &k.RateLimitPerMinute, &creator, &creatorName,
		&creatorDeleted, &k.CreatedAt, &k.ExpiresAt, &k.LastUsedAt, &k.UseCount, &k.RevokedAt)
	if err != nil {
		return k, err
	}
	k.CreatedBy = userref.New(creator, creatorName, creatorDeleted)
	switch {
	case k.RevokedAt != nil:
		k.Status = "revoked"
	case !k.ExpiresAt.After(s.now()):
		k.Status = "expired"
	default:
		k.Status = "active"
	}
	return k, nil
}

func (s *Service) get(ctx context.Context, dormitoryID, id uuid.UUID) (APIKey, error) {
	k, err := s.scan(s.pool.QueryRow(ctx, selectKeyByID, id, dormitoryID))
	if errors.Is(err, pgx.ErrNoRows) {
		return k, apierror.ErrNotFound
	}
	return k, err
}

// List returns the dormitory's keys (newest first), including expired and revoked ones.
func (s *Service) List(ctx context.Context, p principal.Principal, dormitoryID uuid.UUID) ([]APIKey, error) {
	if _, err := authz.Access(ctx, s.pool, p, dormitoryID, authz.RoleAdmin); err != nil {
		return nil, err
	}
	rows, err := s.pool.Query(ctx, selectKeysOfDormitory, dormitoryID)
	if err != nil {
		return nil, fmt.Errorf("apikeys: list: %w", err)
	}
	defer rows.Close()
	out := []APIKey{}
	for rows.Next() {
		k, err := s.scan(rows)
		if err != nil {
			return nil, fmt.Errorf("apikeys: list scan: %w", err)
		}
		out = append(out, k)
	}
	return out, rows.Err()
}

// Revoke revokes a key of the dormitory.
func (s *Service) Revoke(ctx context.Context, p principal.Principal, dormitoryID, id uuid.UUID) error {
	if err := s.adminWriter(ctx, p, dormitoryID); err != nil {
		return err
	}
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `
			UPDATE api_keys SET revoked_at = $3, revoked_by = $4
			WHERE id = $1 AND dormitory_id = $2 AND revoked_at IS NULL`, id, dormitoryID, s.now().UTC(), p.UserID)
		if err != nil {
			return fmt.Errorf("apikeys: revoke: %w", err)
		}
		if tag.RowsAffected() == 0 {
			var exists bool
			if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM api_keys WHERE id = $1 AND dormitory_id = $2)`, id, dormitoryID).Scan(&exists); err != nil {
				return err
			}
			if !exists {
				return apierror.ErrNotFound
			}
			return nil // already revoked
		}
		e := audit.Actor(p.UserID, nil)
		did, kid := dormitoryID, id
		e.DormitoryID, e.Action, e.TargetType, e.TargetID = &did, "api_key.revoked", "api_key", &kid
		return audit.Write(ctx, tx, e)
	})
}

func contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

// Handler exposes the API key operations.
type Handler struct {
	svc    *Service
	logger *slog.Logger
}

// NewHandler returns the handler.
func NewHandler(svc *Service, logger *slog.Logger) *Handler {
	return &Handler{svc: svc, logger: logger}
}

func (h *Handler) ids(w http.ResponseWriter, r *http.Request, second string) (principal.Principal, uuid.UUID, uuid.UUID, bool) {
	p, _ := principal.From(r.Context())
	d, err := httpx.PathUUID(chi.URLParam(r, "dormitoryId"))
	if err != nil {
		apierror.Write(w, r, h.logger, err)
		return p, d, uuid.Nil, false
	}
	if second == "" {
		return p, d, uuid.Nil, true
	}
	id, err := httpx.PathUUID(chi.URLParam(r, second))
	if err != nil {
		apierror.Write(w, r, h.logger, err)
		return p, d, id, false
	}
	return p, d, id, true
}

// List handles GET /dormitories/{dormitoryId}/api-keys.
func (h *Handler) List(w http.ResponseWriter, r *http.Request) {
	p, d, _, ok := h.ids(w, r, "")
	if !ok {
		return
	}
	keys, err := h.svc.List(r.Context(), p, d)
	if err != nil {
		apierror.Write(w, r, h.logger, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"data": keys})
}

// Create handles POST /dormitories/{dormitoryId}/api-keys.
func (h *Handler) Create(w http.ResponseWriter, r *http.Request) {
	p, d, _, ok := h.ids(w, r, "")
	if !ok {
		return
	}
	var req CreateRequest
	if err := httpx.DecodeJSON(w, r, &req); err != nil {
		apierror.Write(w, r, h.logger, err)
		return
	}
	k, key, err := h.svc.Create(r.Context(), p, d, req)
	if err != nil {
		apierror.Write(w, r, h.logger, err)
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, map[string]any{"api_key": k, "key": key})
}

// Revoke handles DELETE /dormitories/{dormitoryId}/api-keys/{apiKeyId}.
func (h *Handler) Revoke(w http.ResponseWriter, r *http.Request) {
	p, d, id, ok := h.ids(w, r, "apiKeyId")
	if !ok {
		return
	}
	if err := h.svc.Revoke(r.Context(), p, d, id); err != nil {
		apierror.Write(w, r, h.logger, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
