// SPDX-License-Identifier: AGPL-3.0-only
// Copyright (C) 2026 madarlevi

// Package config reads the configuration from environment variables once at start-up
// (docs/ARCHITECTURE.md §3.4). Every secret can also be read from a file named by
// <NAME>_FILE (used by Docker Compose). Weak secrets stop the process; there are no default
// secrets: without JWT_SECRET the API generates its own key in DATA_DIR on the first start, and
// without database settings it connects over the PostgreSQL Unix socket of the Compose stack
// (docs/DECISIONS.md T-65).
package config

import (
	"errors"
	"fmt"
	"log/slog"
	"net/netip"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// Config is the effective configuration.
type Config struct {
	Env                  string
	HTTPAddr             string
	PublicBaseURL        string
	DatabaseURL          string
	DBMaxConns           int32
	DBStatementTimeout   time.Duration
	JWTSecret            []byte
	JWTSecretPrevious    []byte
	AccessTokenTTL       time.Duration
	RefreshTokenTTL      time.Duration
	SessionMaxAge        time.Duration
	DormitoryCreation    string
	InstanceName         string
	SourceCodeURL        string
	PrivacyPolicyURL     string
	TermsURL             string
	TrademarksURL        string
	OperatorContact      string
	TrustedProxies       []netip.Prefix
	LogLevel             slog.Level
	Argon2MaxConcurrency int
	PhotoMaxBytes        int64
	// PhotoDecodeMemory is the memory budget of concurrent photo decodes in bytes (T-72).
	PhotoDecodeMemory int64
	// PhotoUploadConcurrency caps uploads that are being received or processed at once.
	PhotoUploadConcurrency int
	// WebDir holds the built web app served on the same port ("" = API only).
	WebDir string
	// CookieSecure sets Secure and the __Host-/__Secure- prefixes on web cookies.
	CookieSecure bool
	// PublicHTTPS is true when PUBLIC_BASE_URL uses https (any letter case); it enables HSTS.
	PublicHTTPS bool
	// DataDir holds generated instance secrets (jwt_secret) when they are not configured.
	DataDir string
	// MigrateOnStart applies the embedded migrations before the API serves requests.
	MigrateOnStart bool
	// PublicBaseURLDefault is true when PUBLIC_BASE_URL was not set.
	PublicBaseURLDefault bool
	// UnsplashAccessKey enables internet photos for dishes without a user photo (docs/DECISIONS.md
	// T-69); empty = feature off. Secret: never logged.
	UnsplashAccessKey string
	// UnsplashAppName is the application name sent to Unsplash as utm_source in attribution links.
	UnsplashAppName string
	// UnsplashRequestsPerHour is the instance-wide budget of Unsplash API requests.
	UnsplashRequestsPerHour int
	// StockPhotoSources are the internet photo sources the operator allows (STOCK_PHOTO_SOURCES,
	// docs/DECISIONS.md T-74). Unsplash, Pexels and Pixabay are offered only when their key is set.
	StockPhotoSources []string
	// PexelsAPIKey and PixabayAPIKey enable those sources. Secrets: never logged.
	PexelsAPIKey  string
	PixabayAPIKey string
	// SourceRequestsPerHour is the instance-wide API request budget of each internet photo source.
	SourceRequestsPerHour map[string]int
}

// StockSourceNames are the internet photo sources in the contract's order (StockPhotoSource).
var StockSourceNames = []string{"unsplash", "wikimedia", "openverse", "pexels", "pixabay"}

// StockPhotosAvailable reports whether internet photos can be offered (at least one source).
func (c *Config) StockPhotosAvailable() bool { return len(c.OfferedStockSources()) > 0 }

// OfferedStockSources are the allowed sources that can work (keys set where a key is needed).
func (c *Config) OfferedStockSources() []string {
	var out []string
	for _, s := range c.StockPhotoSources {
		switch {
		case s == "unsplash" && c.UnsplashAccessKey == "",
			s == "pexels" && c.PexelsAPIKey == "",
			s == "pixabay" && c.PixabayAPIKey == "":
			continue
		}
		out = append(out, s)
	}
	return out
}

// apiKeyPattern accepts API keys of Pexels and Pixabay (URL-safe characters, no whitespace).
var apiKeyPattern = regexp.MustCompile(`^[A-Za-z0-9_-]{8,128}$`)

// appNamePattern restricts UNSPLASH_APP_NAME to characters that are safe in a query string.
var appNamePattern = regexp.MustCompile(`^[A-Za-z0-9_-]{1,64}$`)

// unsplashKeyPattern accepts Unsplash access keys (URL-safe characters, no whitespace).
var unsplashKeyPattern = regexp.MustCompile(`^[A-Za-z0-9_-]{20,200}$`)

// DefaultPublicBaseURL is used when PUBLIC_BASE_URL is not set. Web logins from other addresses
// still work: the Origin check also accepts the request's own Host (docs/DECISIONS.md T-55).
const DefaultPublicBaseURL = "http://localhost:8080"

// Defaults of the Compose stack: PostgreSQL without a network listener, reached through its
// Unix socket directory shared as a volume; no password (docs/DECISIONS.md T-65).
const (
	DefaultDBHost = "/run/postgresql"
	DefaultDBUser = "kolikaja"
	DefaultDBName = "kolikaja"
)

// Getenv reads an environment variable; ReadFile reads a secret file. Both are
// injectable for tests.
type (
	Getenv   func(string) string
	ReadFile func(string) ([]byte, error)
)

// FromEnvironment loads the configuration from the process environment.
func FromEnvironment() (*Config, error) {
	return Load(os.Getenv, func(p string) ([]byte, error) { return os.ReadFile(filepath.Clean(p)) })
}

// LoadDatabaseURL loads only the database settings (used by cmd/migrate and cmd/admin).
func LoadDatabaseURL(getenv Getenv, readFile ReadFile) (string, error) {
	l := loader{getenv: getenv, readFile: readFile}
	dsn := l.databaseURL()
	return dsn, errors.Join(l.errs...)
}

// Load builds and validates the configuration.
func Load(getenv Getenv, readFile ReadFile) (*Config, error) {
	l := loader{getenv: getenv, readFile: readFile}
	c := &Config{
		Env:                  l.str("KOLIKAJA_ENV", "production"),
		HTTPAddr:             l.str("HTTP_ADDR", ":8080"),
		PublicBaseURL:        strings.TrimRight(l.str("PUBLIC_BASE_URL", DefaultPublicBaseURL), "/"),
		DBMaxConns:           l.int32Range("DB_MAX_CONNS", 10, 1, 200),
		DBStatementTimeout:   l.duration("DB_STATEMENT_TIMEOUT", 5*time.Second),
		AccessTokenTTL:       l.duration("ACCESS_TOKEN_TTL", 10*time.Minute),
		RefreshTokenTTL:      l.duration("REFRESH_TOKEN_TTL", 720*time.Hour),
		SessionMaxAge:        l.duration("SESSION_MAX_AGE", 2160*time.Hour),
		DormitoryCreation:    l.str("DORMITORY_CREATION", "global_admins"),
		InstanceName:         l.str("INSTANCE_NAME", "KoliKaja"),
		SourceCodeURL:        l.str("SOURCE_CODE_URL", "https://github.com/madarlevi/kolikaja"),
		PrivacyPolicyURL:     l.str("PRIVACY_POLICY_URL", ""),
		TermsURL:             l.str("TERMS_URL", ""),
		TrademarksURL:        l.str("TRADEMARKS_URL", ""),
		OperatorContact:      l.str("OPERATOR_CONTACT", ""),
		Argon2MaxConcurrency: l.intRange("ARGON2_MAX_CONCURRENCY", 4, 1, 64),
		PhotoMaxBytes:        int64(l.intRange("PHOTO_MAX_BYTES", 10<<20, 1<<20, 25<<20)),
	}
	c.PhotoDecodeMemory = int64(l.intRange("PHOTO_DECODE_MEMORY_MB", 256, 64, 2048)) << 20
	c.PhotoUploadConcurrency = l.intRange("PHOTO_UPLOAD_CONCURRENCY", 4, 1, 64)
	c.PublicBaseURLDefault = strings.TrimSpace(l.getenv("PUBLIC_BASE_URL")) == ""
	c.DatabaseURL = l.databaseURL()
	// Optional: without it the API loads or creates DataDir/jwt_secret (cmd/api).
	c.JWTSecret = l.secret("JWT_SECRET", false)
	c.JWTSecretPrevious = l.secret("JWT_SECRET_PREVIOUS", false)
	c.TrustedProxies = l.prefixes("TRUSTED_PROXIES")
	c.LogLevel = l.logLevel("LOG_LEVEL")
	c.WebDir = l.str("WEB_DIR", "")
	c.DataDir = l.str("DATA_DIR", "/data")
	c.MigrateOnStart = l.boolean("MIGRATE_ON_START", true)
	c.UnsplashAccessKey = l.value("UNSPLASH_ACCESS_KEY")
	if k := c.UnsplashAccessKey; k != "" && !unsplashKeyPattern.MatchString(k) {
		l.fail("UNSPLASH_ACCESS_KEY does not look like an Unsplash access key")
	}
	c.UnsplashAppName = l.str("UNSPLASH_APP_NAME", "kolikaja")
	if !appNamePattern.MatchString(c.UnsplashAppName) {
		l.fail("UNSPLASH_APP_NAME must be 1-64 characters of letters, digits, '-' and '_'")
	}
	c.UnsplashRequestsPerHour = l.intRange("UNSPLASH_REQUESTS_PER_HOUR", 40, 1, 5000)
	c.StockPhotoSources = l.stockSources("STOCK_PHOTO_SOURCES")
	c.PexelsAPIKey = l.value("PEXELS_API_KEY")
	if k := c.PexelsAPIKey; k != "" && !apiKeyPattern.MatchString(k) {
		l.fail("PEXELS_API_KEY does not look like a Pexels API key")
	}
	c.PixabayAPIKey = l.value("PIXABAY_API_KEY")
	if k := c.PixabayAPIKey; k != "" && !apiKeyPattern.MatchString(k) {
		l.fail("PIXABAY_API_KEY does not look like a Pixabay API key")
	}
	// Defaults stay below each service's published limits; Openverse allows few anonymous requests.
	c.SourceRequestsPerHour = map[string]int{
		"unsplash":  c.UnsplashRequestsPerHour,
		"wikimedia": l.intRange("WIKIMEDIA_REQUESTS_PER_HOUR", 200, 1, 5000),
		"openverse": l.intRange("OPENVERSE_REQUESTS_PER_HOUR", 4, 1, 5000),
		"pexels":    l.intRange("PEXELS_REQUESTS_PER_HOUR", 150, 1, 5000),
		"pixabay":   l.intRange("PIXABAY_REQUESTS_PER_HOUR", 100, 1, 5000),
	}
	// Browsers drop Secure cookies on plain-HTTP origins (LAN test servers); default to Secure
	// exactly when the public address is HTTPS. AUTH_COOKIE_SECURE overrides it.
	// The scheme is compared case-insensitively, like url.Parse in the validation below.
	c.PublicHTTPS = len(c.PublicBaseURL) >= 8 && strings.EqualFold(c.PublicBaseURL[:8], "https://")
	c.CookieSecure = c.PublicHTTPS
	switch strings.ToLower(l.str("AUTH_COOKIE_SECURE", "")) {
	case "":
	case "true":
		c.CookieSecure = true
	case "false":
		c.CookieSecure = false
	default:
		l.fail("AUTH_COOKIE_SECURE must be true or false")
	}
	if c.Env == "production" && c.PublicHTTPS && !c.CookieSecure {
		l.fail("AUTH_COOKIE_SECURE=false is not allowed in production with an https PUBLIC_BASE_URL (session cookies would lose Secure)")
	}

	if c.Env != "production" && c.Env != "development" {
		l.fail("KOLIKAJA_ENV must be production or development")
	}
	if c.DormitoryCreation != "global_admins" && c.DormitoryCreation != "all_users" {
		l.fail("DORMITORY_CREATION must be global_admins or all_users")
	}
	if u, err := url.Parse(c.PublicBaseURL); c.PublicBaseURL != "" && (err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "") {
		l.fail("PUBLIC_BASE_URL must be an absolute http(s) URL")
	}
	if u, err := url.Parse(c.SourceCodeURL); err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" {
		l.fail("SOURCE_CODE_URL must be an absolute http(s) URL (the AGPL source offer shown to users)")
	}
	if c.AccessTokenTTL < time.Minute || c.AccessTokenTTL > time.Hour {
		l.fail("ACCESS_TOKEN_TTL must be between 1m and 1h")
	}
	if c.RefreshTokenTTL > c.SessionMaxAge {
		l.fail("REFRESH_TOKEN_TTL must not exceed SESSION_MAX_AGE")
	}
	if err := errors.Join(l.errs...); err != nil {
		return nil, err
	}
	return c, nil
}

// Warnings returns configuration that works but deserves the operator's attention.
func (c *Config) Warnings() []string {
	var out []string
	if c.Env == "production" && len(c.TrustedProxies) == 0 {
		out = append(out, "TRUSTED_PROXIES is empty: X-Forwarded-For is ignored. This is right when clients "+
			"connect directly; behind a reverse proxy set it to the proxy's address range.")
	}
	if c.Env == "production" && c.PublicBaseURLDefault {
		out = append(out, "PUBLIC_BASE_URL is not set: the instance serves plain HTTP. For access from the internet "+
			"put a TLS reverse proxy in front of it and set PUBLIC_BASE_URL to its https:// address "+
			"(README, \"Running a server for real users\").")
	}
	if u, err := url.Parse(c.PublicBaseURL); err == nil && c.Env == "production" && u.Scheme == "http" {
		if host := u.Hostname(); host != "localhost" && host != "127.0.0.1" && host != "::1" {
			out = append(out, "PUBLIC_BASE_URL uses plain http: passwords and tokens cross the network unencrypted. "+
				"Put a TLS reverse proxy in front of the API for anything but local testing.")
		}
	}
	return out
}

// LogValue reports the effective non-secret configuration; secrets are never logged.
func (c *Config) LogValue() slog.Value {
	return slog.GroupValue(
		slog.String("env", c.Env),
		slog.String("http_addr", c.HTTPAddr),
		slog.String("public_base_url", c.PublicBaseURL),
		slog.Int("db_max_conns", int(c.DBMaxConns)),
		slog.Duration("access_token_ttl", c.AccessTokenTTL),
		slog.Duration("refresh_token_ttl", c.RefreshTokenTTL),
		slog.Duration("session_max_age", c.SessionMaxAge),
		slog.String("dormitory_creation", c.DormitoryCreation),
		slog.Int("trusted_proxies", len(c.TrustedProxies)),
		slog.Bool("jwt_previous_key", len(c.JWTSecretPrevious) > 0),
		slog.String("data_dir", c.DataDir),
		slog.Bool("migrate_on_start", c.MigrateOnStart),
		slog.Bool("stock_photos", c.StockPhotosAvailable()),
		slog.String("stock_photo_sources", strings.Join(c.OfferedStockSources(), ",")),
	)
}

type loader struct {
	getenv   Getenv
	readFile ReadFile
	errs     []error
}

func (l *loader) fail(format string, args ...any) {
	l.errs = append(l.errs, fmt.Errorf("config: "+format, args...))
}

func (l *loader) str(name, def string) string {
	if v := strings.TrimSpace(l.getenv(name)); v != "" {
		return v
	}
	return def
}

func (l *loader) boolean(name string, def bool) bool {
	switch strings.ToLower(strings.TrimSpace(l.getenv(name))) {
	case "":
		return def
	case "true", "1", "yes":
		return true
	case "false", "0", "no":
		return false
	default:
		l.fail("%s must be true or false", name)
		return def
	}
}

// value returns NAME, or the content of the file named by NAME_FILE.
func (l *loader) value(name string) string {
	if path := strings.TrimSpace(l.getenv(name + "_FILE")); path != "" {
		data, err := l.readFile(path)
		if err != nil {
			l.fail("%s_FILE cannot be read", name)
			return ""
		}
		return strings.TrimSpace(string(data))
	}
	return strings.TrimSpace(l.getenv(name))
}

func (l *loader) secret(name string, required bool) []byte {
	v := l.value(name)
	switch {
	case v == "" && required:
		l.fail("%s (or %s_FILE) is required; generate at least 32 random bytes", name, name)
	case v != "" && len(v) < 32:
		l.fail("%s must be at least 32 characters", name)
	}
	if v == "" {
		return nil
	}
	return []byte(v)
}

func (l *loader) databaseURL() string {
	if v := l.value("DATABASE_URL"); v != "" {
		return v
	}
	host := l.str("DB_HOST", DefaultDBHost)
	user := l.str("DB_USER", DefaultDBUser)
	name := l.str("DB_NAME", DefaultDBName)
	password := l.value("DB_PASSWORD")
	port := l.str("DB_PORT", "5432")
	if _, err := strconv.ParseUint(port, 10, 16); err != nil {
		l.fail("DB_PORT must be a port number")
	}
	if strings.HasPrefix(host, "/") {
		// Unix socket directory: local connection, no TLS; a password is optional (the server
		// may authenticate socket connections without one, docs/DECISIONS.md T-65).
		q := url.Values{"host": {host}, "port": {port}, "sslmode": {l.str("DB_SSLMODE", "disable")}}
		u := url.URL{Scheme: "postgres", User: url.User(user), Path: "/" + name, RawQuery: q.Encode()}
		if password != "" {
			u.User = url.UserPassword(user, password)
		}
		return u.String()
	}
	if password == "" {
		l.fail("DB_PASSWORD or DB_PASSWORD_FILE is required for a TCP database host")
	}
	u := url.URL{
		Scheme:   "postgres",
		User:     url.UserPassword(user, password),
		Host:     host + ":" + port,
		Path:     "/" + name,
		RawQuery: url.Values{"sslmode": {l.str("DB_SSLMODE", "prefer")}}.Encode(),
	}
	return u.String()
}

// stockSources parses a comma-separated list of internet photo sources: unset or empty means
// every source, "none" no source.
func (l *loader) stockSources(name string) []string {
	raw := strings.ToLower(strings.TrimSpace(l.getenv(name)))
	if raw == "" {
		return append([]string(nil), StockSourceNames...)
	}
	var out []string
	if raw == "none" {
		return out
	}
	for _, part := range strings.Split(raw, ",") {
		part = strings.TrimSpace(part)
		known := false
		for _, s := range StockSourceNames {
			known = known || s == part
		}
		if !known {
			l.fail("%s: unknown source %q (allowed: %s, or none)", name, part, strings.Join(StockSourceNames, ", "))
			continue
		}
		dup := false
		for _, s := range out {
			dup = dup || s == part
		}
		if !dup {
			out = append(out, part)
		}
	}
	return out
}

func (l *loader) intRange(name string, def, minV, maxV int) int {
	raw := strings.TrimSpace(l.getenv(name))
	if raw == "" {
		return def
	}
	n, err := strconv.Atoi(raw)
	if err != nil || n < minV || n > maxV {
		l.fail("%s must be an integer between %d and %d", name, minV, maxV)
		return def
	}
	return n
}

// int32Range parses with a 32-bit size, so the conversion below cannot overflow.
func (l *loader) int32Range(name string, def, minV, maxV int32) int32 {
	raw := strings.TrimSpace(l.getenv(name))
	if raw == "" {
		return def
	}
	n, err := strconv.ParseInt(raw, 10, 32)
	if err != nil || n < int64(minV) || n > int64(maxV) {
		l.fail("%s must be an integer between %d and %d", name, minV, maxV)
		return def
	}
	return int32(n)
}

func (l *loader) duration(name string, def time.Duration) time.Duration {
	raw := strings.TrimSpace(l.getenv(name))
	if raw == "" {
		return def
	}
	d, err := time.ParseDuration(raw)
	if err != nil || d <= 0 {
		l.fail("%s must be a positive duration such as 10m", name)
		return def
	}
	return d
}

func (l *loader) prefixes(name string) []netip.Prefix {
	var out []netip.Prefix
	for _, part := range strings.Split(l.getenv(name), ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		p, err := netip.ParsePrefix(part)
		if err != nil {
			l.fail("%s contains an invalid CIDR %q", name, part)
			continue
		}
		out = append(out, p.Masked())
	}
	return out
}

func (l *loader) logLevel(name string) slog.Level {
	switch strings.ToLower(l.str(name, "info")) {
	case "debug":
		return slog.LevelDebug
	case "info":
		return slog.LevelInfo
	case "warn":
		return slog.LevelWarn
	case "error":
		return slog.LevelError
	default:
		l.fail("%s must be debug, info, warn or error", name)
		return slog.LevelInfo
	}
}
