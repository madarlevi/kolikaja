// SPDX-License-Identifier: AGPL-3.0-only
// Copyright (C) 2026 madarlevi

// Package firstrun tests the first-run setup of a new instance (completeSetup, DECISIONS
// T-65). It has its own schema without any account; the steps run in order in one test
// because each changes the instance state.
package firstrun

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"sync"
	"testing"

	httpapi "github.com/madarlevi/kolikaja/apps/api/internal/http"
	"github.com/madarlevi/kolikaja/apps/api/tests/testenv"
)

var env *testenv.Env

func TestMain(m *testing.M) { testenv.MainFresh(m, &env, nil) }

const v1 = testenv.V1

func expect(t *testing.T, r testenv.Response, status int, code string) {
	t.Helper()
	if r.Status != status {
		t.Fatalf("status %d, want %d; body: %s", r.Status, status, r.Body)
	}
	if code != "" && r.ErrorCode() != code {
		t.Fatalf("error code %q, want %q; body: %s", r.ErrorCode(), code, r.Body)
	}
}

func setupRequired(t *testing.T) bool {
	t.Helper()
	r := env.Do(t, http.MethodGet, v1+"/meta", "", nil)
	expect(t, r, 200, "")
	var m struct {
		SetupRequired *bool `json:"setup_required"`
	}
	r.Decode(t, &m)
	if m.SetupRequired == nil {
		t.Fatalf("meta has no setup_required: %s", r.Body)
	}
	return *m.SetupRequired
}

// setupReq calls completeSetup through an address the setup accepts (a LAN IP).
func setupReq(t *testing.T, body any, opts ...testenv.RequestOption) testenv.Response {
	t.Helper()
	return env.Do(t, http.MethodPost, v1+"/auth/setup", "", body, append([]testenv.RequestOption{testenv.WithHost("192.168.0.5:8080")}, opts...)...)
}

func account(email string) map[string]any {
	return map[string]any{"email": email, "password": "first admin password", "display_name": "Első Admin"}
}

func TestFirstRunSetup(t *testing.T) {
	testenv.Require(t, env)

	if !setupRequired(t) {
		t.Fatal("a new instance must require setup")
	}
	// DNS rebinding: a public name that resolves to the instance cannot complete the setup.
	for _, host := range []string{"example.com", "evil.example.com:8080", "rebind.attacker.test"} {
		expect(t, setupReq(t, account("rebind@example.test"), testenv.WithHost(host)), 403, "setup_host_not_allowed")
	}
	for _, host := range []string{"localhost:8080", "nas", "kolikaja.lan", "[::1]:8080"} {
		// Allowed hosts reach validation (an invalid body, so nothing is created).
		expect(t, setupReq(t, map[string]any{"email": "x@example.test", "password": "short", "display_name": "Ab"}, testenv.WithHost(host)), 422, "validation_failed")
	}
	// The host of PUBLIC_BASE_URL (kolikaja.test in testenv) is accepted too.
	expect(t, setupReq(t, map[string]any{"email": "x@example.test", "password": "short", "display_name": "Ab"}, testenv.WithHost("kolikaja.test")), 422, "validation_failed")

	// Registration waits for the setup, so the first account is always the administrator.
	expect(t, env.Do(t, http.MethodPost, v1+"/auth/register", "", account("early@example.test")), 403, "setup_required")
	// Same validation as registration; nothing is created.
	expect(t, setupReq(t, map[string]any{"email": "x@example.test", "password": "short", "display_name": "Ab"}), 422, "validation_failed")
	expect(t, setupReq(t, map[string]any{"email": "x@example.test", "password": "first admin password", "display_name": "Ab", "is_global_admin": true}), 400, "")
	if !setupRequired(t) {
		t.Fatal("a failed setup must not complete it")
	}

	// Concurrent attempts: exactly one wins.
	const n = 6
	statuses := make([]int, n)
	codes := make([]string, n)
	var wg sync.WaitGroup
	for i := range n {
		wg.Add(1)
		go func() {
			defer wg.Done()
			r := setupReq(t, account(fmt.Sprintf("admin%d@example.test", i)))
			statuses[i], codes[i] = r.Status, r.ErrorCode()
		}()
	}
	wg.Wait()
	winner := -1
	for i := range n {
		switch {
		case statuses[i] == http.StatusCreated && winner == -1:
			winner = i
		case statuses[i] == http.StatusConflict && codes[i] == "setup_completed":
		default:
			t.Fatalf("attempt %d: %d %q (statuses %v)", i, statuses[i], codes[i], statuses)
		}
	}
	if winner == -1 {
		t.Fatalf("no setup succeeded: %v", statuses)
	}
	var admins int
	if err := env.Pool.QueryRow(context.Background(), `SELECT count(*) FROM users WHERE is_global_admin`).Scan(&admins); err != nil || admins != 1 {
		t.Fatalf("global administrators: %d (%v)", admins, err)
	}

	if setupRequired(t) {
		t.Fatal("setup must be reported as done")
	}
	expect(t, setupReq(t, account("late@example.test")), 409, "setup_completed")

	// The new administrator logs in and is a global administrator; the grant is audited.
	email := fmt.Sprintf("admin%d@example.test", winner)
	tok := env.Login(t, email, "first admin password")
	me := env.Do(t, http.MethodGet, v1+"/me", tok.AccessToken, nil)
	expect(t, me, 200, "")
	var u struct {
		IsGlobalAdmin bool `json:"is_global_admin"`
	}
	me.Decode(t, &u)
	if !u.IsGlobalAdmin {
		t.Fatalf("the setup account is not a global administrator: %s", me.Body)
	}
	if n := env.Count(t, `SELECT count(*)::int FROM audit_logs WHERE action = 'admin.global_admin_granted' AND target_id = $1 AND metadata->>'via' = 'setup'`, tok.User.ID); n != 1 {
		t.Fatalf("audit rows: %d", n)
	}

	// Registration is open now, without the global administrator flag.
	r := env.Do(t, http.MethodPost, v1+"/auth/register", "", account("member@example.test"))
	expect(t, r, 201, "")
	var member struct {
		IsGlobalAdmin bool `json:"is_global_admin"`
	}
	r.Decode(t, &member)
	if member.IsGlobalAdmin {
		t.Fatal("a registered account must not be a global administrator")
	}
}

// Setup and registration share the per-IP "register" bucket (5 per hour).
func TestSetupAndRegisterShareTheRateLimit(t *testing.T) {
	testenv.Require(t, env)
	if setupRequired(t) { // when run on its own
		expect(t, setupReq(t, account("solo@example.test")), 201, "")
	}
	from := testenv.FromAddr("198.51.100.77:4000")
	for i := range 3 {
		expect(t, setupReq(t, account(fmt.Sprintf("rl-s%d@example.test", i)), from), 409, "setup_completed")
	}
	for i := range 2 {
		expect(t, env.Do(t, http.MethodPost, v1+"/auth/register", "", account(fmt.Sprintf("rl-r%d@example.test", i)), from), 201, "")
	}
	expect(t, env.Do(t, http.MethodPost, v1+"/auth/register", "", account("rl-r9@example.test"), from), 429, "rate_limited")
	expect(t, setupReq(t, account("rl-s9@example.test"), from), 429, "rate_limited")
}

// Setup never reopens: with only tombstone accounts left, a cold start (new Service, empty
// cache) still reports the instance as set up.
func TestSetupStaysClosedWithOnlyTombstones(t *testing.T) {
	testenv.Require(t, env)
	if setupRequired(t) {
		expect(t, setupReq(t, account("tomb@example.test")), 201, "")
	}
	// No account-deletion endpoint yet: scrub every account to the tombstone form the schema
	// allows for deleted accounts (ARCHITECTURE §4.8).
	env.Exec(t, `UPDATE users SET deleted_at = now(), email = NULL, password_hash = NULL, display_name = NULL, is_global_admin = false`)
	if n := env.Count(t, `SELECT count(*)::int FROM users WHERE deleted_at IS NULL`); n != 0 {
		t.Fatalf("live accounts left: %d", n)
	}
	h, err := httpapi.NewRouter(httpapi.Deps{Config: env.Config, Pool: env.Pool, Logger: slog.New(slog.DiscardHandler), Now: env.Clock.Now, ServerVersion: "test"})
	if err != nil {
		t.Fatal(err)
	}
	cold := *env
	cold.Handler = h
	r := cold.Do(t, http.MethodGet, v1+"/meta", "", nil)
	expect(t, r, 200, "")
	var m struct {
		SetupRequired bool `json:"setup_required"`
	}
	r.Decode(t, &m)
	if m.SetupRequired {
		t.Fatal("setup reopened on an instance with only deleted accounts")
	}
	expect(t, cold.Do(t, http.MethodPost, v1+"/auth/setup", "", account("again@example.test"), testenv.WithHost("192.168.0.5")), 409, "setup_completed")
	if r := cold.Do(t, http.MethodPost, v1+"/auth/register", "", account("after@example.test")); r.Status == http.StatusForbidden {
		t.Fatalf("registration must stay open: %d %s", r.Status, r.Body)
	}
}
