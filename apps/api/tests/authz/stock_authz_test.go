// SPDX-License-Identifier: AGPL-3.0-only
// Copyright (C) 2026 madarlevi

package authz

import (
	"net/http"
	"strings"
	"testing"

	"github.com/google/uuid"
)

// Internet photo operations (docs/DECISIONS.md T-69): moderators and administrators of the
// dormitory only; users only (API keys 403); another dormitory 404; a dormitory that switched
// the feature off answers 403 feature_disabled. Both operations spend the instance's Unsplash
// budget, so suspended moderators get 403 suspended on both.

func TestAuthz_SearchStockPhotos(t *testing.T) {
	f := setup(t)
	env.Unsplash.AddPhoto("searchgoulash", "Anna Kovács")
	_, writeA := keysFor(t, f.dormA, f.adminA)
	suspended := suspendedAdmin(t, f.dormA, f.adminA)
	off := newTeam(t)
	env.Exec(t, `UPDATE dormitories SET stock_photos_enabled = false WHERE id = $1`, off.dorm)
	path := func(d string) string { return d + "/stock-photos/search?q=guly%C3%A1sleves" }
	krun(t,
		kcheck{name: "anonymous", method: http.MethodGet, path: path(dorm(f.dormA)), want: 401},
		kcheck{name: "member of B", user: &f.outsider, method: http.MethodGet, path: path(dorm(f.dormA)), want: 404},
		kcheck{name: "admin of B", user: &f.adminB, method: http.MethodGet, path: path(dorm(f.dormA)), want: 404},
		kcheck{name: "moderator of A on B", user: &f.moderatorA, method: http.MethodGet, path: path(dorm(f.dormB)), want: 404},
		kcheck{name: "former member", user: &f.formerA, method: http.MethodGet, path: path(dorm(f.dormA)), want: 404},
		kcheck{name: "member", user: &f.memberA, method: http.MethodGet, path: path(dorm(f.dormA)), want: 403},
		kcheck{name: "suspended admin", user: &suspended, method: http.MethodGet, path: path(dorm(f.dormA)), want: 403, code: "suspended"},
		kcheck{name: "globally suspended moderator", user: &f.suspendedA, method: http.MethodGet, path: path(dorm(f.dormA)), want: 403, code: "suspended"},
		kcheck{name: "an API key with menus:write", key: writeA, method: http.MethodGet, path: path(dorm(f.dormA)), want: 403},
		kcheck{name: "moderator", user: &f.moderatorA, method: http.MethodGet, path: path(dorm(f.dormA)), want: 200},
		kcheck{name: "admin", user: &f.adminA, method: http.MethodGet, path: path(dorm(f.dormA)), want: 200},
		kcheck{name: "moderator of a dormitory with the feature off", user: &off.moderator, method: http.MethodGet, path: path(dorm(off.dorm)), want: 403, code: "feature_disabled"},
		kcheck{name: "member of a dormitory with the feature off", user: &off.member, method: http.MethodGet, path: path(dorm(off.dorm)), want: 403},
		kcheck{name: "empty query", user: &f.moderatorA, method: http.MethodGet, path: dorm(f.dormA) + "/stock-photos/search?q=", want: 400},
	)
}

func TestAuthz_SetStockPhoto(t *testing.T) {
	f := setup(t)
	env.Unsplash.AddPhoto("setgoulash", "Béla Nagy")
	_, writeA := keysFor(t, f.dormA, f.adminA)
	suspended := suspendedAdmin(t, f.dormA, f.adminA)
	off := newTeam(t)
	env.Exec(t, `UPDATE dormitories SET stock_photos_enabled = false WHERE id = $1`, off.dorm)
	// Rakott krumpli is on today's menu of both A and B (the fixture's dish).
	none := map[string]any{"dish_name": "Rakott krumpli", "mode": "none"}
	pick := map[string]any{"dish_name": "Rakott krumpli", "mode": "unsplash", "unsplash_id": "setgoulash"}
	// A dish that only B serves.
	menuB, _ := env.NewMenu(t, f.dormB, env.Today().AddDate(0, 0, 3), "lunch", "published")
	env.Exec(t, `INSERT INTO meals (id, dormitory_id, menu_id, name) VALUES ($1, $2, $3, 'Csak B-ben')`, uuid.Must(uuid.NewV7()), f.dormB, menuB)
	path := func(d string) string { return d + "/stock-photos" }
	krun(t,
		kcheck{name: "anonymous", method: http.MethodPut, path: path(dorm(f.dormA)), body: none, want: 401},
		kcheck{name: "member of B", user: &f.outsider, method: http.MethodPut, path: path(dorm(f.dormA)), body: none, want: 404},
		kcheck{name: "admin of B", user: &f.adminB, method: http.MethodPut, path: path(dorm(f.dormA)), body: none, want: 404},
		kcheck{name: "moderator of A on B", user: &f.moderatorA, method: http.MethodPut, path: path(dorm(f.dormB)), body: none, want: 404},
		kcheck{name: "member", user: &f.memberA, method: http.MethodPut, path: path(dorm(f.dormA)), body: none, want: 403},
		kcheck{name: "an API key with menus:write", key: writeA, method: http.MethodPut, path: path(dorm(f.dormA)), body: none, want: 403},
		kcheck{name: "suspended admin", user: &suspended, method: http.MethodPut, path: path(dorm(f.dormA)), body: none, want: 403, code: "suspended"},
		kcheck{name: "forged dormitory field", user: &f.adminA, method: http.MethodPut, path: path(dorm(f.dormA)),
			body: map[string]any{"dish_name": "Rakott krumpli", "mode": "none", "dormitory_id": f.dormB.String()}, want: 400},
		kcheck{name: "dish of B only", user: &f.adminA, method: http.MethodPut, path: path(dorm(f.dormA)),
			body: map[string]any{"dish_name": "Csak B-ben", "mode": "none"}, want: 422},
		kcheck{name: "unknown dish", user: &f.adminA, method: http.MethodPut, path: path(dorm(f.dormA)),
			body: map[string]any{"dish_name": "Nincs ilyen étel", "mode": "none"}, want: 422},
		kcheck{name: "admin", user: &f.adminA, method: http.MethodPut, path: path(dorm(f.dormA)), body: none, want: 200},
		kcheck{name: "moderator", user: &f.moderatorA, method: http.MethodPut, path: path(dorm(f.dormA)), body: pick, want: 200},
		kcheck{name: "feature off", user: &off.admin, method: http.MethodPut, path: path(dorm(off.dorm)), body: none, want: 403, code: "feature_disabled"},
		kcheck{name: "unknown photo", user: &f.adminA, method: http.MethodPut, path: path(dorm(f.dormA)),
			body: map[string]any{"dish_name": "Rakott krumpli", "mode": "unsplash", "unsplash_id": "doesnotexist"}, want: 422},
		kcheck{name: "unknown mode", user: &f.adminA, method: http.MethodPut, path: path(dorm(f.dormA)),
			body: map[string]any{"dish_name": "Rakott krumpli", "mode": "random"}, want: 422},
	)
	res := env.Do(t, http.MethodPut, path(dorm(f.dormA)), f.adminA.Token, map[string]any{"dish_name": "Csak B-ben", "mode": "none"})
	if res.Status != 422 || !strings.Contains(string(res.Body), "dish_name") || !strings.Contains(string(res.Body), "invalid_value") {
		t.Errorf("dish of B only: %d %s", res.Status, res.Body)
	}
	// Each dormitory has its own dictionary: B is untouched by A's choices.
	if n := env.Count(t, `SELECT count(*) FROM stock_photos WHERE dormitory_id = $1`, f.dormB); n != 0 {
		t.Errorf("dormitory B has %d entries", n)
	}
	// The photo A's moderator chose for Rakott krumpli is shown in A only, not for B's dish of
	// the same name.
	a := env.Do(t, http.MethodGet, dorm(f.dormA)+"/menus/today", f.memberA.Token, nil)
	b := env.Do(t, http.MethodGet, dorm(f.dormB)+"/menus/today", f.adminB.Token, nil)
	if a.Status != 200 || !strings.Contains(string(a.Body), "photo-setgoulash") {
		t.Errorf("A does not show its choice: %d %s", a.Status, a.Body)
	}
	if b.Status != 200 || strings.Contains(string(b.Body), "setgoulash") {
		t.Errorf("B shows A's choice: %d %s", b.Status, b.Body)
	}
}
