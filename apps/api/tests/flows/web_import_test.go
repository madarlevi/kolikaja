// SPDX-License-Identifier: AGPL-3.0-only
// Copyright (C) 2026 madarlevi

package flows

import (
	"net/http"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/madarlevi/kolikaja/apps/api/tests/testenv"
)

func TestWebCookieSession(t *testing.T) {
	setup(t)
	u := env.NewUser(t)
	admin := env.NewUser(t)
	d := env.NewDormitory(t, admin, "public", "open")

	login := env.Do(t, http.MethodPost, v1+"/auth/web/login", "", map[string]any{"email": u.Email, "password": u.Password},
		testenv.WithHeader("Origin", testenv.Origin))
	expect(t, login, 200, "")
	if strings.Contains(string(login.Body), "token\"") || strings.Contains(string(login.Body), "eyJ") {
		t.Errorf("web login body contains a token: %s", login.Body)
	}
	access, refresh, csrf := login.Cookie("kk_access"), login.Cookie("kk_refresh"), login.Cookie("kk_csrf")
	if access == nil || !access.HttpOnly || access.SameSite != http.SameSiteLaxMode || access.Path != "/" {
		t.Errorf("access cookie: %+v", access)
	}
	if refresh == nil || !refresh.HttpOnly || refresh.SameSite != http.SameSiteStrictMode || refresh.Path != "/api/v1/auth/web/refresh" {
		t.Errorf("refresh cookie: %+v", refresh)
	}
	if csrf == nil || csrf.HttpOnly {
		t.Errorf("csrf cookie: %+v", csrf)
	}
	expect(t, env.Do(t, http.MethodPost, v1+"/auth/web/login", "", map[string]any{"email": u.Email, "password": u.Password},
		testenv.WithHeader("Origin", "https://evil.example")), 403, "csrf_failed")
	expect(t, env.Do(t, http.MethodPost, v1+"/auth/web/login", "", map[string]any{"email": u.Email, "password": u.Password}), 403, "csrf_failed")

	s := testenv.WebSession{
		Cookies: []*http.Cookie{testenv.ReqCookie("kk_access", access.Value), testenv.ReqCookie("kk_csrf", csrf.Value)},
		CSRF:    csrf.Value,
	}
	cookiesOnly := testenv.WithCookies(s.Cookies...)
	expect(t, env.Do(t, http.MethodGet, v1+"/me", "", nil, cookiesOnly), 200, "")
	// Unsafe requests need the CSRF header and a same-origin Origin.
	join := v1 + "/dormitories/" + d.String() + "/join"
	expect(t, env.Do(t, http.MethodPost, join, "", nil, cookiesOnly, testenv.WithHeader("Origin", testenv.Origin)), 403, "csrf_failed")
	expect(t, env.Do(t, http.MethodPost, join, "", nil, cookiesOnly, testenv.WithHeader("X-CSRF-Token", s.CSRF)), 403, "csrf_failed")
	expect(t, env.Do(t, http.MethodPost, join, "", nil, cookiesOnly, testenv.WithHeader("X-CSRF-Token", s.CSRF+"x"),
		testenv.WithHeader("Origin", testenv.Origin)), 403, "csrf_failed")
	expect(t, env.Do(t, http.MethodPost, join, "", nil, s.Options()...), 201, "")
	// An unsafe request from a LAN address works when the Origin matches the Host the browser
	// used (httptest requests have Host example.com); the same host on another port does not.
	d2 := env.NewDormitory(t, admin, "public", "open")
	join2 := v1 + "/dormitories/" + d2.String() + "/join"
	csrfHeader := testenv.WithHeader("X-CSRF-Token", s.CSRF)
	expect(t, env.Do(t, http.MethodPost, join2, "", nil, cookiesOnly, csrfHeader, testenv.WithHeader("Origin", "http://example.com:9090")), 403, "csrf_failed")
	expect(t, env.Do(t, http.MethodPost, join2, "", nil, cookiesOnly, csrfHeader, testenv.WithHeader("Origin", "http://example.com")), 201, "")
	// A CSRF token is bound to its session: session B's access cookie with session A's token fails.
	other := env.WebLogin(t, env.NewUser(t))
	var otherAccess *http.Cookie
	for _, c := range other.Cookies {
		if c.Name == "kk_access" {
			otherAccess = c
		}
	}
	expect(t, env.Do(t, http.MethodPost, join2, "", nil, testenv.WithCookies(otherAccess, testenv.ReqCookie("kk_csrf", s.CSRF)),
		csrfHeader, testenv.WithHeader("Origin", testenv.Origin)), 403, "csrf_failed")
	// Cookie and bearer together are ambiguous.
	expect(t, env.Do(t, http.MethodGet, v1+"/me", u.Token, nil, cookiesOnly), 400, "ambiguous_credentials")

	// Refresh rotates; the old refresh cookie is then reuse and revokes the session.
	refreshOpts := []testenv.RequestOption{
		testenv.WithCookies(testenv.ReqCookie("kk_refresh", refresh.Value), testenv.ReqCookie("kk_csrf", csrf.Value)),
		testenv.WithHeader("X-CSRF-Token", csrf.Value), testenv.WithHeader("Origin", testenv.Origin),
	}
	r := env.Do(t, http.MethodPost, v1+"/auth/web/refresh", "", nil, refreshOpts...)
	expect(t, r, 200, "")
	newAccess := r.Cookie("kk_access")
	if newAccess == nil || r.Cookie("kk_refresh").Value == refresh.Value {
		t.Fatal("refresh did not rotate the cookies")
	}
	expect(t, env.Do(t, http.MethodPost, v1+"/auth/web/refresh", "", nil, refreshOpts...), 401, "session_revoked")
	expect(t, env.Do(t, http.MethodGet, v1+"/me", "", nil, testenv.WithCookies(testenv.ReqCookie("kk_access", newAccess.Value))), 401, "session_revoked")

	// Logout needs the CSRF token and a same-origin Origin; otherwise nothing is cleared, so a
	// cross-site page cannot log the user out.
	s2 := env.WebLogin(t, u)
	noCSRF := env.Do(t, http.MethodPost, v1+"/auth/logout", "", nil, testenv.WithCookies(s2.Cookies...), testenv.WithHeader("Origin", testenv.Origin))
	expect(t, noCSRF, 403, "csrf_failed")
	crossSite := env.Do(t, http.MethodPost, v1+"/auth/logout", "", nil, testenv.WithCookies(s2.Cookies...),
		testenv.WithHeader("X-CSRF-Token", s2.CSRF), testenv.WithHeader("Origin", "https://evil.example"))
	expect(t, crossSite, 403, "csrf_failed")
	noOrigin := env.Do(t, http.MethodPost, v1+"/auth/logout", "", nil, testenv.WithCookies(s2.Cookies...))
	expect(t, noOrigin, 403, "csrf_failed")
	for name, r := range map[string]testenv.Response{"without CSRF": noCSRF, "cross-site": crossSite, "without Origin": noOrigin} {
		if len(r.Cookies()) != 0 {
			t.Errorf("logout %s changed cookies: %v", name, r.Header.Values("Set-Cookie"))
		}
	}
	expect(t, env.Do(t, http.MethodGet, v1+"/me", "", nil, testenv.WithCookies(s2.Cookies...)), 200, "")
	// A valid logout clears the cookies and ends the session.
	out := env.Do(t, http.MethodPost, v1+"/auth/logout", "", nil, s2.Options()...)
	expect(t, out, 204, "")
	if c := out.Cookie("kk_access"); c == nil || c.MaxAge >= 0 {
		t.Errorf("logout did not clear the access cookie: %+v", c)
	}
	expect(t, env.Do(t, http.MethodGet, v1+"/me", "", nil, testenv.WithCookies(s2.Cookies...)), 401, "session_revoked")
}

type importResult struct {
	Data []struct {
		MenuID       uuid.UUID `json:"menu_id"`
		Outcome      string    `json:"outcome"`
		MealsCreated int       `json:"meals_created"`
		MealsUpdated int       `json:"meals_updated"`
		MealsRemoved int       `json:"meals_removed"`
	} `json:"data"`
}

func TestMenuImportThroughAPIKey(t *testing.T) {
	setup(t)
	admin, member := env.NewUser(t), env.NewUser(t)
	d := env.NewDormitory(t, admin, "private", "invite_only")
	env.AddMember(t, d, member, "member")
	base := v1 + "/dormitories/" + d.String()
	writeKey := env.NewAPIKey(t, d, admin, "menus:write")
	readKey := env.NewAPIKey(t, d, admin, "menus:read")
	key := func(k string) testenv.RequestOption { return testenv.WithHeader("X-API-Key", k) }
	today := env.Today()
	days := []string{today.Format("2006-01-02"), today.AddDate(0, 0, 1).Format("2006-01-02")}
	week := map[string]any{"menus": []map[string]any{
		{"menu_date": days[0], "meals": []map[string]any{
			{"name": "Gulyásleves", "category": "Leves", "allergens": []string{"celery"}},
			{"name": "Rántott csirke", "category": "Főétel", "description": "rizzsel"},
			{"name": "Túrós palacsinta", "category": "Desszert"},
		}},
		{"menu_date": days[1], "meal_period": "lunch", "title": "Kedd", "meals": []map[string]any{{"name": "Lecsó", "category": "Főétel"}}},
	}}

	r := env.Do(t, http.MethodPost, base+"/menus/import", "", week, key(writeKey))
	expect(t, r, 200, "")
	var first importResult
	r.Decode(t, &first)
	if len(first.Data) != 2 || first.Data[0].Outcome != "created" || first.Data[0].MealsCreated != 3 {
		t.Fatalf("first import: %+v", first)
	}
	if n := env.Count(t, `SELECT count(*) FROM meal_categories WHERE dormitory_id = $1 AND deleted_at IS NULL`, d); n != 3 {
		t.Errorf("%d categories, want 3", n)
	}
	if n := env.Count(t, `SELECT count(*) FROM audit_logs WHERE dormitory_id = $1 AND action = 'menu.imported' AND actor_type = 'api_key'`, d); n != 1 {
		t.Errorf("%d import audit rows by the key, want 1", n)
	}

	// Members see the imported (published) menu and rate a meal.
	r = env.Do(t, http.MethodGet, base+"/menus/today", member.Token, nil)
	expect(t, r, 200, "")
	var day struct {
		Menus []struct {
			Meals []struct {
				ID   uuid.UUID `json:"id"`
				Name string    `json:"name"`
			} `json:"meals"`
		} `json:"menus"`
	}
	r.Decode(t, &day)
	if len(day.Menus) != 1 || len(day.Menus[0].Meals) != 3 {
		t.Fatalf("today after import: %s", r.Body)
	}
	var soup uuid.UUID
	for _, m := range day.Menus[0].Meals {
		if m.Name == "Gulyásleves" {
			soup = m.ID
		}
	}
	expect(t, env.Do(t, http.MethodPut, base+"/meals/"+soup.String()+"/my-rating", member.Token, map[string]any{"value": 4}), 201, "")

	// Re-import: same soup (different case), changed main, dessert dropped, new dessert.
	week["menus"].([]map[string]any)[0]["meals"] = []map[string]any{
		{"name": "GULYÁSLEVES", "category": "leves", "allergens": []string{"celery", "gluten"}},
		{"name": "Rántott sajt", "category": "Főétel"},
	}
	r = env.Do(t, http.MethodPost, base+"/menus/import", "", week, key(writeKey))
	expect(t, r, 200, "")
	var second importResult
	r.Decode(t, &second)
	if second.Data[0].Outcome != "updated" || second.Data[0].MenuID != first.Data[0].MenuID ||
		second.Data[0].MealsUpdated != 1 || second.Data[0].MealsCreated != 1 || second.Data[0].MealsRemoved != 2 {
		t.Fatalf("second import: %+v", second)
	}
	if n := env.Count(t, `SELECT count(*) FROM ratings WHERE meal_id = $1 AND deleted_at IS NULL`, soup); n != 1 {
		t.Error("the rating of the unchanged dish was lost")
	}
	if n := env.Count(t, `SELECT count(*) FROM meal_categories WHERE dormitory_id = $1 AND deleted_at IS NULL`, d); n != 3 {
		t.Errorf("%d categories after re-import, want 3 (names are case-insensitive)", n)
	}

	// Validation rejects the whole request; nothing changes.
	bad := map[string]any{"menus": []map[string]any{
		{"menu_date": days[0], "meals": []map[string]any{{"name": "Lecsó"}, {"name": "lecsó"}}},
	}}
	r = env.Do(t, http.MethodPost, base+"/menus/import", "", bad, key(writeKey))
	expect(t, r, 422, "validation_failed")
	if !strings.Contains(string(r.Body), "menus[0].meals[1].name") {
		t.Errorf("field path missing: %s", r.Body)
	}
	expect(t, env.Do(t, http.MethodPost, base+"/menus/import", "", map[string]any{"menus": []map[string]any{
		{"menu_date": days[0], "meals": []any{}}, {"menu_date": days[0], "meals": []any{}},
	}}, key(writeKey)), 422, "validation_failed")

	// Scope and reach of keys.
	expect(t, env.Do(t, http.MethodPost, base+"/menus/import", "", week, key(readKey)), 403, "forbidden")
	expect(t, env.Do(t, http.MethodGet, base+"/menus/week", "", nil, key(readKey)), 200, "")
	expect(t, env.Do(t, http.MethodGet, v1+"/me", "", nil, key(writeKey)), 403, "forbidden")
	expect(t, env.Do(t, http.MethodPut, base+"/meals/"+soup.String()+"/my-rating", "", map[string]any{"value": 1}, key(writeKey)), 403, "forbidden")
	expect(t, env.Do(t, http.MethodGet, base+"/members", "", nil, key(writeKey)), 403, "forbidden")
	expect(t, env.Do(t, http.MethodGet, base+"/menus/today", "", nil, key("kk_aaaaaaaaaaaa_wrong")), 401, "unauthenticated")
	expect(t, env.Do(t, http.MethodGet, base+"/menus/today", "", nil, key(writeKey), testenv.WithHeader("Authorization", "Bearer x")), 400, "ambiguous_credentials")

	// A draft import is hidden from members.
	draftDay := today.AddDate(0, 0, 2).Format("2006-01-02")
	expect(t, env.Do(t, http.MethodPost, base+"/menus/import", "", map[string]any{"menus": []map[string]any{
		{"menu_date": draftDay, "status": "draft", "meals": []map[string]any{{"name": "Titkos"}}},
	}}, key(writeKey)), 200, "")
	r = env.Do(t, http.MethodGet, base+"/menus/week?date="+draftDay, member.Token, nil)
	if strings.Contains(string(r.Body), "Titkos") {
		t.Error("a draft import is visible to members")
	}
}

func TestAdminMenuEditing(t *testing.T) {
	setup(t)
	admin := env.NewUser(t)
	d := env.NewDormitory(t, admin, "private", "invite_only")
	base := v1 + "/dormitories/" + d.String()
	date := env.Today().AddDate(0, 0, 5).Format("2006-01-02")
	r := env.Do(t, http.MethodPost, base+"/menus", admin.Token, map[string]any{"menu_date": date})
	expect(t, r, 201, "")
	var menu struct {
		ID     uuid.UUID `json:"id"`
		Status string    `json:"status"`
	}
	r.Decode(t, &menu)
	mpath := base + "/menus/" + menu.ID.String()
	r = env.Do(t, http.MethodPost, mpath+"/meals", admin.Token, map[string]any{"name": "Zöldborsóleves", "allergens": []string{"celery"}})
	expect(t, r, 201, "")
	var meal struct {
		ID uuid.UUID `json:"id"`
	}
	r.Decode(t, &meal)
	expect(t, env.Do(t, http.MethodPatch, base+"/meals/"+meal.ID.String(), admin.Token, map[string]any{"description": nil, "allergens": nil}), 200, "")
	expect(t, env.Do(t, http.MethodPatch, base+"/meals/"+meal.ID.String(), admin.Token, map[string]any{"allergens": []string{"bacon"}}), 422, "")
	r = env.Do(t, http.MethodPatch, mpath, admin.Token, map[string]any{"status": "published", "title": "Péntek"})
	expect(t, r, 200, "")
	if !strings.Contains(string(r.Body), `"status":"published"`) || !strings.Contains(string(r.Body), `"published_at":"`) {
		t.Errorf("publish: %s", r.Body)
	}
	r = env.Do(t, http.MethodPatch, mpath, admin.Token, map[string]any{"status": "draft", "title": nil})
	if !strings.Contains(string(r.Body), `"published_at":null`) || !strings.Contains(string(r.Body), `"title":null`) {
		t.Errorf("unpublish: %s", r.Body)
	}
	expect(t, env.Do(t, http.MethodDelete, base+"/meals/"+meal.ID.String(), admin.Token, nil), 204, "")
	expect(t, env.Do(t, http.MethodDelete, mpath, admin.Token, nil), 204, "")
	expect(t, env.Do(t, http.MethodGet, mpath, admin.Token, nil), 404, "")
}

func TestAPIKeyRateLimit(t *testing.T) {
	setup(t)
	admin := env.NewUser(t)
	d := env.NewDormitory(t, admin, "private", "invite_only")
	res := env.Do(t, http.MethodPost, v1+"/dormitories/"+d.String()+"/api-keys", admin.Token,
		map[string]any{"name": "slow", "scopes": []string{"menus:read"}, "expires_in_days": 1, "rate_limit_per_minute": 2})
	expect(t, res, 201, "")
	var created struct {
		Key string `json:"key"`
	}
	res.Decode(t, &created)
	today := v1 + "/dormitories/" + d.String() + "/menus/today"
	for i := 0; i < 2; i++ {
		expect(t, env.Do(t, http.MethodGet, today, "", nil, testenv.WithHeader("X-API-Key", created.Key)), 200, "")
	}
	r := env.Do(t, http.MethodGet, today, "", nil, testenv.WithHeader("X-API-Key", created.Key))
	expect(t, r, 429, "rate_limited")
	if r.Header.Get("Retry-After") == "" {
		t.Error("429 for an API key without Retry-After")
	}
	// Rejected requests are not counted (no database write for a flood of 429s).
	if n := env.Count(t, `SELECT use_count::int FROM api_keys WHERE dormitory_id = $1`, d); n != 2 {
		t.Errorf("use_count = %d, want 2", n)
	}
}
