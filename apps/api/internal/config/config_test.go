// SPDX-License-Identifier: AGPL-3.0-only
// Copyright (C) 2026 madarlevi

package config

import (
	"errors"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
)

func env(m map[string]string) Getenv { return func(k string) string { return m[k] } }

func files(m map[string]string) ReadFile {
	return func(p string) ([]byte, error) {
		if v, ok := m[p]; ok {
			return []byte(v), nil
		}
		return nil, errors.New("missing")
	}
}

func base() map[string]string {
	return map[string]string{ //nolint:gosec // #nosec G101 -- fake test DSN, not a credential.
		"PUBLIC_BASE_URL": "http://localhost:8080",
		"DATABASE_URL":    "postgres://u:p@localhost:5432/k_test?sslmode=disable",
		"JWT_SECRET":      strings.Repeat("s", 32),
	}
}

func TestLoadDefaults(t *testing.T) {
	c, err := Load(env(base()), files(nil))
	if err != nil {
		t.Fatal(err)
	}
	if c.DormitoryCreation != "global_admins" || c.AccessTokenTTL.Minutes() != 10 || c.HTTPAddr != ":8080" {
		t.Errorf("unexpected defaults: %+v", c)
	}
}

func TestLoadRejectsWeakSecrets(t *testing.T) {
	e := base()
	e["JWT_SECRET"] = "short"
	if _, err := Load(env(e), files(nil)); err == nil || !strings.Contains(err.Error(), "at least 32") {
		t.Fatalf("weak secret not reported: %v", err)
	}
}

func TestLoadReadsSecretFilesAndBuildsDSN(t *testing.T) {
	e := base()
	delete(e, "DATABASE_URL")
	delete(e, "JWT_SECRET")
	e["JWT_SECRET_FILE"] = "/run/jwt"
	e["DB_HOST"] = "postgres"
	e["DB_USER"] = "kolikaja"
	e["DB_NAME"] = "kolikaja"
	e["DB_PASSWORD_FILE"] = "/run/db"
	e["DB_SSLMODE"] = "disable"
	c, err := Load(env(e), files(map[string]string{"/run/jwt": strings.Repeat("j", 48) + "\n", "/run/db": "p@ss/word\n"}))
	if err != nil {
		t.Fatal(err)
	}
	if string(c.JWTSecret) != strings.Repeat("j", 48) {
		t.Errorf("secret file not trimmed: %q", c.JWTSecret)
	}
	if c.DatabaseURL != "postgres://kolikaja:p%40ss%2Fword@postgres:5432/kolikaja?sslmode=disable" { //nolint:gosec // #nosec G101 -- expected value of a fake test DSN.
		t.Errorf("dsn = %s", c.DatabaseURL)
	}
}

// The image's defaults: no environment at all (docs/DECISIONS.md T-65).
func TestLoadWithoutAnySetting(t *testing.T) {
	c, err := Load(env(map[string]string{}), files(nil))
	if err != nil {
		t.Fatalf("an empty environment must start: %v", err)
	}
	if c.Env != "production" || c.PublicBaseURL != DefaultPublicBaseURL || c.CookieSecure || c.PublicHTTPS {
		t.Errorf("unexpected defaults: env=%s url=%s secure=%v", c.Env, c.PublicBaseURL, c.CookieSecure)
	}
	if c.JWTSecret != nil || c.DataDir != "/data" || !c.MigrateOnStart {
		t.Errorf("JWT key must come from the data directory: secret=%v dir=%s migrate=%v", c.JWTSecret != nil, c.DataDir, c.MigrateOnStart)
	}
	if c.DatabaseURL != "postgres://kolikaja@/kolikaja?host=%2Frun%2Fpostgresql&port=5432&sslmode=disable" {
		t.Errorf("dsn = %s", c.DatabaseURL)
	}
	pc, err := pgx.ParseConfig(c.DatabaseURL)
	if err != nil || pc.Host != "/run/postgresql" || pc.User != "kolikaja" || pc.Database != "kolikaja" || pc.Password != "" || pc.TLSConfig != nil {
		t.Fatalf("pgx reads the socket DSN wrongly: %+v %v", pc, err)
	}
	// Plain http on localhost in production: a warning at most, never a failure.
	var defaultWarned bool
	for _, w := range c.Warnings() {
		if strings.Contains(w, "plain http:") {
			t.Errorf("localhost must not warn about plain http: %s", w)
		}
		defaultWarned = defaultWarned || strings.Contains(w, "PUBLIC_BASE_URL is not set")
	}
	if !c.PublicBaseURLDefault || !defaultWarned {
		t.Errorf("production with the default PUBLIC_BASE_URL must warn: %v", c.Warnings())
	}
}

func TestDefaultPublicBaseURLWarning(t *testing.T) {
	for _, tc := range []struct {
		env  map[string]string
		want bool
	}{
		{map[string]string{}, true},
		{map[string]string{"KOLIKAJA_ENV": "development"}, false},
		{map[string]string{"PUBLIC_BASE_URL": "https://menza.example.org"}, false},
	} {
		c, err := Load(env(tc.env), files(nil))
		if err != nil {
			t.Fatal(err)
		}
		var got bool
		for _, w := range c.Warnings() {
			got = got || strings.Contains(w, "PUBLIC_BASE_URL is not set")
		}
		if got != tc.want {
			t.Errorf("%v: warning=%v, want %v (%v)", tc.env, got, tc.want, c.Warnings())
		}
	}
}

func TestDatabaseSettings(t *testing.T) {
	for _, tc := range []struct {
		name    string
		env     map[string]string
		want    string
		failure string
	}{
		{name: "socket with a password", env: map[string]string{"DB_HOST": "/var/run/postgresql", "DB_PASSWORD": "pw"},
			want: "postgres://kolikaja:pw@/kolikaja?host=%2Fvar%2Frun%2Fpostgresql&port=5432&sslmode=disable"},
		{name: "TCP host needs a password", env: map[string]string{"DB_HOST": "postgres"}, failure: "DB_PASSWORD"},
		{name: "TCP host", env: map[string]string{"DB_HOST": "db", "DB_USER": "u", "DB_NAME": "n", "DB_PASSWORD": "pw"}, //nolint:gosec // #nosec G101 -- fake test DSN.
			want: "postgres://u:pw@db:5432/n?sslmode=prefer"},
		{name: "DATABASE_URL wins", env: map[string]string{"DATABASE_URL": "postgres://x:y@h/d", "DB_HOST": "ignored"}, want: "postgres://x:y@h/d"}, //nolint:gosec // #nosec G101 -- fake test DSN.
		{name: "bad port", env: map[string]string{"DB_PORT": "x"}, failure: "DB_PORT"},
		{name: "bad MIGRATE_ON_START", env: map[string]string{"MIGRATE_ON_START": "maybe"}, failure: "MIGRATE_ON_START"},
	} {
		c, err := Load(env(tc.env), files(nil))
		if tc.failure != "" {
			if err == nil || !strings.Contains(err.Error(), tc.failure) {
				t.Errorf("%s: want %s error, got %v", tc.name, tc.failure, err)
			}
			continue
		}
		if err != nil || c.DatabaseURL != tc.want {
			t.Errorf("%s: dsn=%s err=%v", tc.name, c.DatabaseURL, err)
		}
	}
	c, err := Load(env(map[string]string{"MIGRATE_ON_START": "false", "DATA_DIR": "/srv/kolikaja"}), files(nil))
	if err != nil || c.MigrateOnStart || c.DataDir != "/srv/kolikaja" {
		t.Errorf("overrides ignored: %+v %v", c, err)
	}
}

func TestLoadRejectsInvalidValues(t *testing.T) {
	e := base()
	e["DORMITORY_CREATION"] = "everyone"
	e["TRUSTED_PROXIES"] = "not-a-cidr"
	e["PUBLIC_BASE_URL"] = "ftp://x"
	_, err := Load(env(e), files(nil))
	for _, want := range []string{"DORMITORY_CREATION", "TRUSTED_PROXIES", "PUBLIC_BASE_URL"} {
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s not reported: %v", want, err)
		}
	}
}

func TestCookieSecure(t *testing.T) {
	for _, tc := range []struct {
		env, url, override string
		want, fail         bool
	}{
		{"development", "http://localhost:8080", "", false, false},
		{"development", "https://kolikaja.example", "", true, false},
		{"development", "https://kolikaja.example", "false", false, false},
		{"production", "http://192.168.1.10:8080", "", false, false},
		{"production", "https://kolikaja.example", "", true, false},
		{"production", "https://kolikaja.example", "false", false, true},
		{"development", "HTTPS://kolikaja.example", "", true, false},
		{"production", "HTTPS://kolikaja.example", "false", false, true},
	} {
		e := base()
		e["KOLIKAJA_ENV"], e["PUBLIC_BASE_URL"] = tc.env, tc.url
		if tc.override != "" {
			e["AUTH_COOKIE_SECURE"] = tc.override
		}
		c, err := Load(env(e), files(nil))
		if tc.fail {
			if err == nil || !strings.Contains(err.Error(), "AUTH_COOKIE_SECURE") {
				t.Errorf("%+v: want AUTH_COOKIE_SECURE error, got %v", tc, err)
			}
			continue
		}
		if err != nil || c.CookieSecure != tc.want {
			t.Errorf("%+v: secure=%v err=%v", tc, c.CookieSecure, err)
		}
	}
}

func TestLogValueHasNoSecrets(t *testing.T) {
	c, err := Load(env(base()), files(nil))
	if err != nil {
		t.Fatal(err)
	}
	if s := c.LogValue().String(); strings.Contains(s, "sss") || strings.Contains(s, "postgres://") {
		t.Errorf("secret material in log value: %s", s)
	}
}

func TestStockPhotoSources(t *testing.T) {
	key := "AbCdEfGhIjKlMnOp0123456789" //nolint:gosec // #nosec G101 -- fake key for the test.
	e := base()
	e["STOCK_PHOTO_SOURCES"] = "pixabay, unsplash,pexels,pixabay"
	e["PEXELS_API_KEY"], e["PIXABAY_API_KEY_FILE"], e["PIXABAY_REQUESTS_PER_HOUR"] = key, "/run/secrets/pixabay", "7"
	c, err := Load(env(e), files(map[string]string{"/run/secrets/pixabay": key + "\n"}))
	if err != nil {
		t.Fatal(err)
	}
	// Unsplash is allowed but has no key; the order is the operator's, duplicates are dropped.
	if got := strings.Join(c.OfferedStockSources(), ","); got != "pixabay,pexels" || c.PixabayAPIKey != key || c.SourceRequestsPerHour["pixabay"] != 7 {
		t.Errorf("configured: %q %q %v", got, c.PixabayAPIKey, c.SourceRequestsPerHour)
	}
	if s := c.LogValue().String(); strings.Contains(s, key) {
		t.Errorf("key in log value: %s", s)
	}
	e = base()
	e["STOCK_PHOTO_SOURCES"] = "none"
	if c, err = Load(env(e), files(nil)); err != nil || c.StockPhotosAvailable() {
		t.Errorf("none: %v %v", err, c.OfferedStockSources())
	}
	for name, value := range map[string]string{
		"STOCK_PHOTO_SOURCES":         "wikimedia,flickr",
		"PEXELS_API_KEY":              "has space in it",
		"PIXABAY_API_KEY":             "short",
		"OPENVERSE_REQUESTS_PER_HOUR": "0",
	} {
		e = base()
		e[name] = value
		if _, err := Load(env(e), files(nil)); err == nil || !strings.Contains(err.Error(), name) {
			t.Errorf("%s=%q: want error, got %v", name, value, err)
		}
	}
}

func TestUnsplashSettings(t *testing.T) {
	c, err := Load(env(base()), files(nil))
	if err != nil {
		t.Fatal(err)
	}
	// Without keys only the keyless sources are offered.
	if got := strings.Join(c.OfferedStockSources(), ","); got != "wikimedia,openverse" || c.UnsplashAppName != "kolikaja" || c.UnsplashRequestsPerHour != 40 {
		t.Errorf("defaults: sources=%q app=%q budget=%d", got, c.UnsplashAppName, c.UnsplashRequestsPerHour)
	}

	key := "AbCdEfGhIjKlMnOpQrStUvWxYz0123456789_-abcd" //nolint:gosec // #nosec G101 -- fake key for the test.
	e := base()
	e["UNSPLASH_ACCESS_KEY"], e["UNSPLASH_APP_NAME"], e["UNSPLASH_REQUESTS_PER_HOUR"] = key, "koli_test", "50"
	c, err = Load(env(e), files(nil))
	if err != nil {
		t.Fatal(err)
	}
	if !c.StockPhotosAvailable() || c.UnsplashAppName != "koli_test" || c.UnsplashRequestsPerHour != 50 {
		t.Errorf("configured: %+v", c)
	}
	if s := c.LogValue().String(); strings.Contains(s, key) || !strings.Contains(s, "stock_photos=true") {
		t.Errorf("log value: %s", s)
	}

	e = base()
	e["UNSPLASH_ACCESS_KEY_FILE"] = "/run/secrets/unsplash"
	if c, err = Load(env(e), files(map[string]string{"/run/secrets/unsplash": key + "\n"})); err != nil || c.UnsplashAccessKey != key {
		t.Errorf("key file: %v %q", err, c.UnsplashAccessKey)
	}

	for name, value := range map[string]string{
		"UNSPLASH_ACCESS_KEY":        "short",
		"UNSPLASH_APP_NAME":          "has space",
		"UNSPLASH_REQUESTS_PER_HOUR": "9999",
	} {
		e = base()
		e[name] = value
		if _, err := Load(env(e), files(nil)); err == nil || !strings.Contains(err.Error(), name) {
			t.Errorf("%s=%q: want error, got %v", name, value, err)
		}
	}
}
