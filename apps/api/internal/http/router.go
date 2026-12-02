// SPDX-License-Identifier: AGPL-3.0-only
// Copyright (C) 2026 madarlevi

// Package httpapi wires the HTTP router: middleware chain, rate limits, health probes and
// the implemented operations of docs/api/openapi.yaml under /api/v1.
package httpapi

import (
	"context"
	"log/slog"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/madarlevi/kolikaja/apps/api/internal/apikeys"
	"github.com/madarlevi/kolikaja/apps/api/internal/auth"
	"github.com/madarlevi/kolikaja/apps/api/internal/comments"
	"github.com/madarlevi/kolikaja/apps/api/internal/config"
	"github.com/madarlevi/kolikaja/apps/api/internal/dormitories"
	"github.com/madarlevi/kolikaja/apps/api/internal/http/middleware"
	"github.com/madarlevi/kolikaja/apps/api/internal/menus"
	"github.com/madarlevi/kolikaja/apps/api/internal/moderation"
	"github.com/madarlevi/kolikaja/apps/api/internal/notifications"
	"github.com/madarlevi/kolikaja/apps/api/internal/photos"
	"github.com/madarlevi/kolikaja/apps/api/internal/platform/apierror"
	"github.com/madarlevi/kolikaja/apps/api/internal/platform/httpx"
	"github.com/madarlevi/kolikaja/apps/api/internal/stockphotos"
	"github.com/madarlevi/kolikaja/apps/api/migrations"
)

// Deps are the dependencies of the router.
type Deps struct {
	Config        config.Config
	Pool          *pgxpool.Pool
	Logger        *slog.Logger
	Now           func() time.Time
	ServerVersion string
	// StockPhotos offers internet photos (nil or without a key: off). cmd/api runs its worker.
	StockPhotos *stockphotos.Service
}

// requestTimeout bounds every request; shorter than the server's WriteTimeout (30 s).
const requestTimeout = 15 * time.Second

// Rate-limit buckets (docs/ARCHITECTURE.md §11).
func readRule() middleware.Rule {
	return middleware.Rule{Bucket: "read", Limit: 300, Window: time.Minute, KeyFunc: middleware.ByUserOrIP}
}

func writeRule() middleware.Rule {
	return middleware.Rule{Bucket: "write", Limit: 60, Window: time.Minute, KeyFunc: middleware.ByUserOrIP}
}

// NewRouter builds the HTTP handler: the API under /api/v1, health probes, and (when
// WEB_DIR is set) the web app on the same port (docs/DECISIONS.md T-54).
func NewRouter(d Deps) (http.Handler, error) {
	cfg := d.Config
	tokens := auth.NewTokenIssuer(cfg.JWTSecret, cfg.JWTSecretPrevious, cfg.PublicBaseURL, cfg.AccessTokenTTL)
	limiter := middleware.NewLimiter(d.Now)
	hasher, err := auth.NewHasher(cfg.Argon2MaxConcurrency)
	if err != nil {
		return nil, err
	}
	authSvc := auth.NewService(d.Pool, hasher, tokens, cfg.RefreshTokenTTL, cfg.SessionMaxAge, d.Now)
	webCfg := auth.WebConfig{
		Cookies:       auth.NewCookieNames(cfg.CookieSecure),
		PublicBaseURL: cfg.PublicBaseURL,
		CSRFKey:       auth.DeriveCSRFKey(cfg.JWTSecret),
	}
	if len(cfg.JWTSecretPrevious) > 0 {
		webCfg.PreviousCSRFKey = auth.DeriveCSRFKey(cfg.JWTSecretPrevious)
	}
	authH := auth.NewHandler(authSvc, limiter, d.Logger, webCfg)
	stock := d.StockPhotos
	if stock == nil {
		stock = stockphotos.New(d.Pool, stockphotos.Options{Sources: []string{}, Now: d.Now, Logger: d.Logger})
	}
	dormH := dormitories.NewHandler(dormitories.NewService(d.Pool, cfg.DormitoryCreation, d.Now).WithStockSources(stock.Sources()), d.Logger)
	commentH := comments.NewHandler(comments.NewService(d.Pool, d.Now), d.Logger)
	menuH := menus.NewHandler(menus.NewService(d.Pool, d.Now).WithStockPhotos(stock), d.Logger)
	stockH := stockphotos.NewHandler(stock, d.Logger)
	// User photos live in DATA_DIR/photos (docs/DECISIONS.md T-71). Without a usable directory the
	// API still starts; uploads and images then answer 503.
	photoStore, err := photos.OpenStore(cfg.DataDir)
	if err != nil {
		d.Logger.Warn("photo storage unavailable; uploads are disabled", "error", err)
		photoStore = nil
	}
	photoSvc := photos.NewService(d.Pool, photoStore, d.Now, d.Logger, cfg.PhotoDecodeMemory)
	photoH := photos.NewHandler(photoSvc, d.Logger, cfg.PhotoMaxBytes, cfg.PhotoUploadConcurrency)
	modH := moderation.NewHandler(moderation.NewService(d.Pool, photoSvc, stock, d.Now), d.Logger)
	notifH := notifications.NewHandler(notifications.NewService(d.Pool, d.Now), d.Logger)
	keySvc := apikeys.NewService(d.Pool, d.Now, d.Logger)
	keyH := apikeys.NewHandler(keySvc, d.Logger)
	latest, err := migrations.Latest()
	if err != nil {
		return nil, err
	}

	r := chi.NewRouter()
	r.Use(middleware.RequestID)
	r.Use(middleware.ClientIP(cfg.TrustedProxies))
	r.Use(middleware.Recover(d.Logger))
	r.Use(middleware.Logger(d.Logger))
	r.Use(middleware.Timeout(requestTimeout))
	r.Use(middleware.SecurityHeaders(cfg.PublicHTTPS))

	// Only Unsplash photos are hotlinked; every other source is served from this origin.
	web := newWebApp(cfg.WebDir, slices.Contains(stock.Sources(), stockphotos.SourceUnsplash))
	r.NotFound(func(w http.ResponseWriter, r *http.Request) {
		if web != nil && !strings.HasPrefix(r.URL.Path, "/api/") && (r.Method == http.MethodGet || r.Method == http.MethodHead) {
			web.ServeHTTP(w, r)
			return
		}
		apierror.Write(w, r, d.Logger, apierror.ErrNotFound)
	})
	// Contract operations that are not implemented yet answer 404 as well (docs/DECISIONS.md T-45).
	r.MethodNotAllowed(func(w http.ResponseWriter, r *http.Request) {
		apierror.Write(w, r, d.Logger, apierror.ErrNotFound)
	})

	r.Get("/healthz", func(w http.ResponseWriter, _ *http.Request) {
		httpx.WriteJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})
	r.Get("/readyz", readiness(d.Pool, latest, d.Now))

	rl := func(rules ...middleware.Rule) func(http.Handler) http.Handler {
		return middleware.RateLimit(limiter, d.Logger, rules...)
	}
	byIP := func(bucket string, limit int, window time.Duration) func(http.Handler) http.Handler {
		return rl(middleware.Rule{Bucket: bucket, Limit: limit, Window: window, KeyFunc: middleware.ByIP})
	}

	r.Route("/api/v1", func(r chi.Router) {
		r.With(rl(readRule())).Get("/meta", meta(cfg, d.ServerVersion, stock.Sources(), authSvc.SetupRequired, d.Logger))

		// Setup and registration share one per-IP bucket (contract x-rate-limit: register).
		register := byIP("register", 5, time.Hour)
		r.With(register).Post("/auth/setup", authH.CompleteSetup)
		r.With(register).Post("/auth/register", authH.Register)
		r.With(byIP("login", 20, time.Minute)).Post("/auth/native/login", authH.LoginNative)
		r.With(byIP("login", 20, time.Minute)).Post("/auth/web/login", authH.LoginWeb)
		r.With(byIP("refresh", 30, time.Minute)).Post("/auth/native/refresh", authH.RefreshNative)
		r.With(byIP("refresh", 30, time.Minute)).Post("/auth/web/refresh", authH.RefreshWeb)
		r.With(byIP("logout", 60, time.Minute)).Post("/auth/logout", authH.Logout)

		r.Group(func(r chi.Router) {
			r.Use(authH.RequireAuth(keySvc))

			// Users only: API keys get 403 here (docs/ARCHITECTURE.md §4.7).
			r.Group(func(r chi.Router) {
				r.Use(authH.UsersOnly)
				r.Group(func(r chi.Router) {
					r.Use(rl(readRule()))
					r.Get("/me", authH.Me)
					r.Get("/me/dormitories", dormH.Mine)
					r.Get("/dormitories", dormH.Search)
					r.Get("/dormitories/{dormitoryId}", dormH.Get)
					r.Get("/dormitories/{dormitoryId}/members", dormH.ListMembers)
					r.Get("/dormitories/{dormitoryId}/members/{userId}", dormH.GetMember)
					r.Get("/dormitories/{dormitoryId}/invitations", dormH.ListInvitations)
					r.Get("/dormitories/{dormitoryId}/api-keys", keyH.List)
					r.Get("/me/notifications", notifH.List)
					r.Get("/me/notifications/unread-count", notifH.Unread)
					r.Get("/dormitories/{dormitoryId}/meals/{mealId}/photos", photoH.ListMeal)
					r.Get("/dormitories/{dormitoryId}/photos", photoH.ListDormitory)
					r.Get("/dormitories/{dormitoryId}/photos/{photoId}", photoH.Get)
					r.Get("/dormitories/{dormitoryId}/reports", modH.ListReports)
					r.Get("/dormitories/{dormitoryId}/reports/{reportId}", modH.GetReport)
					r.Get("/dormitories/{dormitoryId}/sanctions", modH.ListSanctions)
					r.Get("/me/dormitories/{dormitoryId}/preferences", dormH.GetPreferences)
					r.Get("/dormitories/{dormitoryId}/meals/{mealId}/comments", commentH.List)
				})
				r.Group(func(r chi.Router) {
					r.Use(rl(writeRule()))
					r.Post("/dormitories", dormH.Create)
					r.Patch("/dormitories/{dormitoryId}", dormH.Update)
					r.Post("/dormitories/{dormitoryId}/join", dormH.Join)
					r.Post("/dormitories/{dormitoryId}/leave", dormH.Leave)
					r.Patch("/dormitories/{dormitoryId}/members/{userId}", dormH.UpdateMember)
					r.Delete("/dormitories/{dormitoryId}/members/{userId}", dormH.RemoveMember)
					r.Post("/dormitories/{dormitoryId}/invitations", dormH.CreateInvitation)
					r.Delete("/dormitories/{dormitoryId}/invitations/{invitationId}", dormH.RevokeInvitation)
					// Revocation stays on the write limit: a leaked key must be revocable at once.
					r.Delete("/dormitories/{dormitoryId}/api-keys/{apiKeyId}", keyH.Revoke)
					r.Put("/dormitories/{dormitoryId}/meals/{mealId}/my-rating", menuH.PutRating)
					r.Delete("/dormitories/{dormitoryId}/meals/{mealId}/my-rating", menuH.DeleteRating)
					r.Put("/dormitories/{dormitoryId}/meals/{mealId}/my-recommendation", menuH.PutRecommendation)
					r.Delete("/dormitories/{dormitoryId}/meals/{mealId}/my-recommendation", menuH.DeleteRecommendation)
					r.Post("/me/notifications/read-all", notifH.MarkAllRead)
					r.Post("/me/notifications/{notificationId}/read", notifH.MarkRead)
					r.Delete("/dormitories/{dormitoryId}/photos/{photoId}", photoH.Delete)
					r.Put("/dormitories/{dormitoryId}/photos/{photoId}/my-vote", photoH.Vote)
					r.Delete("/dormitories/{dormitoryId}/photos/{photoId}/my-vote", photoH.DeleteVote)
					r.Post("/dormitories/{dormitoryId}/reports", modH.CreateReport)
					r.Post("/dormitories/{dormitoryId}/reports/{reportId}/resolve", modH.ResolveReport)
					r.Post("/dormitories/{dormitoryId}/reports/{reportId}/escalate", modH.EscalateReport)
					r.Post("/dormitories/{dormitoryId}/sanctions", modH.CreateSanction)
					r.Post("/dormitories/{dormitoryId}/sanctions/{sanctionId}/revoke", modH.RevokeSanction)
					r.Put("/me/dormitories/{dormitoryId}/preferences", dormH.UpdatePreferences)
					r.Put("/dormitories/{dormitoryId}/meals/{mealId}/cover", menuH.SetCover)
					r.Post("/dormitories/{dormitoryId}/meals/{mealId}/comments", commentH.Create)
					r.Patch("/dormitories/{dormitoryId}/comments/{commentId}", commentH.Update)
					r.Delete("/dormitories/{dormitoryId}/comments/{commentId}", commentH.Delete)
				})
				// Photo uploads: 30 per hour per user; images: 600 per minute (docs/ARCHITECTURE.md §11).
				r.With(rl(middleware.Rule{Bucket: "upload", Limit: 30, Window: time.Hour, KeyFunc: middleware.ByUserOrIP})).
					Post("/dormitories/{dormitoryId}/meals/{mealId}/photos", photoH.Upload)
				r.Group(func(r chi.Router) {
					r.Use(rl(middleware.Rule{Bucket: "image", Limit: 600, Window: time.Minute, KeyFunc: middleware.ByUserOrIP}))
					r.Get("/dormitories/{dormitoryId}/photos/{photoId}/images/{variant}", photoH.Image)
					r.Get("/dormitories/{dormitoryId}/stock-images/{imageId}/{variant}", stockH.Image)
				})
				// Search previews (moderators): one per search result (up to 30 a search), so 3000 per
				// hour per user; real downloads also count against the instance's preview budget and
				// cached previews are free (docs/DECISIONS.md T-74, T-76).
				r.With(rl(middleware.Rule{Bucket: "stock-preview", Limit: 3000, Window: time.Hour, KeyFunc: middleware.ByUserOrIP})).
					Get("/dormitories/{dormitoryId}/stock-photos/preview", stockH.Preview)
				// Internet photos (moderators): 300 per hour per user. The sources are protected by
				// their own budgets (half reserved for moderators) and by the search cache (T-76).
				r.Group(func(r chi.Router) {
					r.Use(rl(middleware.Rule{Bucket: "stock-photos", Limit: 300, Window: time.Hour, KeyFunc: middleware.ByUserOrIP}))
					r.Get("/dormitories/{dormitoryId}/stock-photos/search", stockH.Search)
					r.Put("/dormitories/{dormitoryId}/stock-photos", stockH.Set)
				})
				// Sensitive operations: 10 per hour per user (docs/ARCHITECTURE.md §11).
				r.Group(func(r chi.Router) {
					r.Use(rl(writeRule(), middleware.Rule{Bucket: "sensitive", Limit: 10, Window: time.Hour, KeyFunc: middleware.ByUserOrIP}))
					r.Delete("/dormitories/{dormitoryId}", dormH.Delete)
					r.Post("/dormitories/{dormitoryId}/api-keys", keyH.Create)
				})
				// Invitation codes: 10 per hour per user against guessing (§11).
				r.Group(func(r chi.Router) {
					r.Use(rl(middleware.Rule{Bucket: "invitation", Limit: 10, Window: time.Hour, KeyFunc: middleware.ByUserOrIP}))
					r.Post("/invitations/preview", dormH.PreviewInvitation)
					r.Post("/invitations/redeem", dormH.RedeemInvitation)
				})
			})

			// Users and API keys with the right scope (menu integration).
			r.Group(func(r chi.Router) {
				r.Use(rl(readRule()))
				r.Get("/dormitories/{dormitoryId}/menus", menuH.List)
				r.Get("/dormitories/{dormitoryId}/menus/today", menuH.Today)
				r.Get("/dormitories/{dormitoryId}/menus/week", menuH.Week)
				r.Get("/dormitories/{dormitoryId}/menus/{menuId}", menuH.GetMenu)
				r.Get("/dormitories/{dormitoryId}/meals/{mealId}", menuH.Meal)
				r.Get("/dormitories/{dormitoryId}/meals/{mealId}/stats", menuH.MealStats)
				r.Get("/dormitories/{dormitoryId}/meal-categories", menuH.ListCategories)
			})
			r.Group(func(r chi.Router) {
				r.Use(rl(writeRule()))
				r.Post("/dormitories/{dormitoryId}/menus", menuH.Create)
				r.Post("/dormitories/{dormitoryId}/menus/import", menuH.ImportMenus)
				r.Patch("/dormitories/{dormitoryId}/menus/{menuId}", menuH.UpdateMenu)
				r.Delete("/dormitories/{dormitoryId}/menus/{menuId}", menuH.DeleteMenu)
				r.Post("/dormitories/{dormitoryId}/menus/{menuId}/meals", menuH.CreateMeal)
				r.Patch("/dormitories/{dormitoryId}/meals/{mealId}", menuH.UpdateMeal)
				r.Delete("/dormitories/{dormitoryId}/meals/{mealId}", menuH.DeleteMeal)
				r.Post("/dormitories/{dormitoryId}/meal-categories", menuH.CreateCategory)
				r.Patch("/dormitories/{dormitoryId}/meal-categories/{categoryId}", menuH.UpdateCategory)
				r.Delete("/dormitories/{dormitoryId}/meal-categories/{categoryId}", menuH.DeleteCategory)
			})
		})
	})
	return r, nil
}

// InstanceMeta is the contract schema InstanceMeta.
type InstanceMeta struct {
	Name              string `json:"name"`
	APIVersion        string `json:"api_version"`
	ServerVersion     string `json:"server_version"`
	License           string `json:"license"`
	SourceCodeURL     string `json:"source_code_url"`
	DormitoryCreation string `json:"dormitory_creation"`
	SetupRequired     bool   `json:"setup_required"`
	// StockPhotosAvailable: the instance offers at least one internet photo source
	// (docs/DECISIONS.md T-69, T-74); StockPhotoSourcesAvailable lists them.
	StockPhotosAvailable       bool     `json:"stock_photos_available"`
	StockPhotoSourcesAvailable []string `json:"stock_photo_sources_available"`
	Limits                     struct {
		PhotoMaxBytes     int64    `json:"photo_max_bytes"`
		PhotoContentTypes []string `json:"photo_content_types"`
		PasswordMinLength int      `json:"password_min_length"`
		PasswordMaxLength int      `json:"password_max_length"`
	} `json:"limits"`
	Legal struct {
		PrivacyPolicyURL *string `json:"privacy_policy_url"`
		TermsURL         *string `json:"terms_url"`
		TrademarksURL    *string `json:"trademarks_url"`
		OperatorContact  *string `json:"operator_contact"`
	} `json:"legal"`
}

func optional(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

func meta(cfg config.Config, version string, stockSources []string, setupRequired func(context.Context) (bool, error), logger *slog.Logger) http.HandlerFunc {
	var m InstanceMeta
	m.Name = cfg.InstanceName
	m.APIVersion = "v1"
	m.ServerVersion = version
	m.License = "AGPL-3.0-only"
	m.SourceCodeURL = cfg.SourceCodeURL
	m.DormitoryCreation = cfg.DormitoryCreation
	m.StockPhotosAvailable = len(stockSources) > 0
	m.StockPhotoSourcesAvailable = stockSources
	m.Limits.PhotoMaxBytes = cfg.PhotoMaxBytes
	m.Limits.PhotoContentTypes = []string{"image/jpeg", "image/png", "image/webp"}
	m.Limits.PasswordMinLength = auth.PasswordMinLength
	m.Limits.PasswordMaxLength = auth.PasswordMaxLength
	m.Legal.PrivacyPolicyURL = optional(cfg.PrivacyPolicyURL)
	m.Legal.TermsURL = optional(cfg.TermsURL)
	m.Legal.TrademarksURL = optional(cfg.TrademarksURL)
	m.Legal.OperatorContact = optional(cfg.OperatorContact)
	return func(w http.ResponseWriter, r *http.Request) {
		out := m
		required, err := setupRequired(r.Context())
		if err != nil {
			apierror.Write(w, r, logger, err)
			return
		}
		out.SetupRequired = required
		httpx.WriteJSON(w, http.StatusOK, out)
	}
}

type health struct {
	Status string            `json:"status"`
	Checks map[string]string `json:"checks,omitempty"`
}

// readiness reports ready when the database answers and its schema is at the version this
// build expects (the migrations have run). The result is cached for a second so that a
// flood of probes cannot exhaust the connection pool.
func readiness(pool *pgxpool.Pool, latest uint, now func() time.Time) http.HandlerFunc {
	var (
		mu      sync.Mutex
		checked time.Time
		ready   bool
	)
	check := func(ctx context.Context) bool {
		mu.Lock()
		defer mu.Unlock()
		if t := now(); t.Sub(checked) < time.Second {
			return ready
		}
		ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
		defer cancel()
		var version int64
		var dirty bool
		err := pool.QueryRow(ctx, `SELECT version, dirty FROM schema_migrations LIMIT 1`).Scan(&version, &dirty)
		ready = err == nil && !dirty && version == int64(latest) // #nosec G115 -- migration versions are small (4 digits).
		checked = now()
		return ready
	}
	return func(w http.ResponseWriter, r *http.Request) {
		dbStatus, status := "ok", http.StatusOK
		if !check(r.Context()) {
			dbStatus, status = "unavailable", http.StatusServiceUnavailable
		}
		httpx.WriteJSON(w, status, health{Status: dbStatus, Checks: map[string]string{"database": dbStatus}})
	}
}
