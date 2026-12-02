// SPDX-License-Identifier: AGPL-3.0-only
// Copyright (C) 2026 madarlevi

// Package stockphotos_test checks internet photos for dishes end to end (docs/DECISIONS.md
// T-69): the per-dormitory dictionary, the background search against a fake Unsplash, link
// checks, the dormitory switch and the moderator operations.
package stockphotos_test

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/madarlevi/kolikaja/apps/api/internal/config"
	"github.com/madarlevi/kolikaja/apps/api/internal/principal"
	"github.com/madarlevi/kolikaja/apps/api/internal/stockphotos"
	"github.com/madarlevi/kolikaja/apps/api/internal/stockphotos/stockphotostest"
	"github.com/madarlevi/kolikaja/apps/api/tests/testenv"
)

var env *testenv.Env

func TestMain(m *testing.M) {
	testenv.Main(m, &env, func(c *config.Config) { c.UnsplashAccessKey = "enabled" })
}

const v1 = testenv.V1

func dorm(id uuid.UUID) string { return v1 + "/dormitories/" + id.String() }

// kitchen is a dormitory with today's published lunch made of the given dishes.
type kitchen struct {
	dorm      uuid.UUID
	admin     testenv.User
	moderator testenv.User
	member    testenv.User
}

func newKitchen(t *testing.T, dishes ...string) kitchen {
	t.Helper()
	testenv.Require(t, env)
	k := kitchen{admin: env.NewUser(t), moderator: env.NewUser(t), member: env.NewUser(t)}
	k.dorm = env.NewDormitory(t, k.admin, "private", "invite_only")
	env.AddMember(t, k.dorm, k.moderator, "moderator")
	env.AddMember(t, k.dorm, k.member, "member")
	menuID, mealID := env.NewMenu(t, k.dorm, env.Today(), "lunch", "published")
	env.Exec(t, `DELETE FROM meals WHERE id = $1`, mealID)
	for i, d := range dishes {
		env.Exec(t, `INSERT INTO meals (id, dormitory_id, menu_id, name, position) VALUES ($1, $2, $3, $4, $5)`,
			uuid.Must(uuid.NewV7()), k.dorm, menuID, d, i)
	}
	return k
}

type photo struct {
	Source     string  `json:"source"`
	ImageURL   string  `json:"image_url"`
	ThumbURL   string  `json:"thumb_url"`
	Width      int     `json:"width"`
	Height     int     `json:"height"`
	Color      *string `json:"color"`
	AuthorName string  `json:"author_name"`
	AuthorURL  string  `json:"author_url"`
	PhotoURL   string  `json:"photo_url"`
}

// photos returns today's dishes of the member's view with their stock_photo.
func (k kitchen) photos(t *testing.T) map[string]*photo {
	t.Helper()
	res := env.Do(t, http.MethodGet, dorm(k.dorm)+"/menus/today", k.member.Token, nil)
	if res.Status != 200 {
		t.Fatalf("today: %d %s", res.Status, res.Body)
	}
	var day struct {
		Menus []struct {
			Meals []struct {
				Name       string `json:"name"`
				StockPhoto *photo `json:"stock_photo"`
			} `json:"meals"`
		} `json:"menus"`
	}
	res.Decode(t, &day)
	out := map[string]*photo{}
	for _, m := range day.Menus {
		for _, meal := range m.Meals {
			out[meal.Name] = meal.StockPhoto
		}
	}
	return out
}

func status(t *testing.T, d uuid.UUID, key string) string {
	t.Helper()
	var s string
	if err := env.Pool.QueryRow(context.Background(), `SELECT status FROM stock_photos WHERE dormitory_id = $1 AND name_key = $2`, d, key).Scan(&s); err != nil {
		return "missing"
	}
	return s
}

// results makes the fake Unsplash answer ids for a dish name and for its glossary translation
// (the automatic search uses the translation when there is one, docs/DECISIONS.md T-74).
func results(name string, ids ...string) {
	env.Unsplash.SetResults(name, ids...)
	if tr, ok := stockphotos.Translate(name); ok {
		env.Unsplash.SetResults(tr, ids...)
	}
}

// searched reports whether a dish name (or its translation) was searched on Unsplash.
func searched(q []string, name string) bool {
	if tr, ok := stockphotos.Translate(name); ok && contains(q, tr) {
		return true
	}
	return contains(q, name) || contains(q, name+" food")
}

func work(t *testing.T) {
	t.Helper()
	if err := env.Stock.RunOnce(context.Background()); err != nil {
		t.Fatal(err)
	}
}

func contains(list []string, v string) bool {
	for _, x := range list {
		if x == v {
			return true
		}
	}
	return false
}

func TestMetaOffersStockPhotos(t *testing.T) {
	testenv.Require(t, env)
	var m struct {
		StockPhotosAvailable bool `json:"stock_photos_available"`
	}
	env.Do(t, http.MethodGet, v1+"/meta", "", nil).Decode(t, &m)
	if !m.StockPhotosAvailable {
		t.Fatal("meta.stock_photos_available is false with a key")
	}
}

func TestWorkerFillsAMissAndMealsShowThePhoto(t *testing.T) {
	k := newKitchen(t, "Gulyásleves", "GULYÁSLEVES") // two spellings, one dictionary entry
	env.Unsplash.AddPhoto("flowgoulash", "Anna Kovács")
	results("Gulyásleves", "flowgoulash")
	results("GULYÁSLEVES", "flowgoulash")

	if p := k.photos(t); p["Gulyásleves"] != nil {
		t.Fatalf("photo before the search: %+v", p["Gulyásleves"])
	}
	if s := status(t, k.dorm, "gulyásleves"); s != "pending" {
		t.Fatalf("status after the first view: %s", s)
	}
	if n := env.Count(t, `SELECT count(*) FROM stock_photos WHERE dormitory_id = $1`, k.dorm); n != 1 {
		t.Fatalf("%d dictionary entries for two spellings of one dish", n)
	}
	work(t)
	got := k.photos(t)
	for _, name := range []string{"Gulyásleves", "GULYÁSLEVES"} {
		p := got[name]
		if p == nil {
			t.Fatalf("%s: no photo after the search", name)
		}
		if p.Source != "unsplash" || p.ImageURL != stockphotostest.ImageURL("flowgoulash", 1080) ||
			p.ThumbURL != stockphotostest.ImageURL("flowgoulash", 400) || p.AuthorName != "Anna Kovács" ||
			p.AuthorURL != "https://unsplash.com/@user_flowgoulash?utm_source=kolikaja&utm_medium=referral" ||
			p.PhotoURL != "https://unsplash.com/photos/flowgoulash?utm_source=kolikaja&utm_medium=referral" ||
			p.Width != 3000 || p.Height != 4000 || p.Color == nil {
			t.Errorf("%s: %+v", name, p)
		}
	}
	// An automatic pick uses the photo as the dish's picture, so it is reported to Unsplash's
	// download endpoint like a moderator's choice (T-76).
	if !contains(env.Unsplash.Downloads(), "flowgoulash") {
		t.Error("download_location was not called for an automatic pick")
	}
	if env.Unsplash.KeyLeaked() {
		t.Error("the access key reached the image host")
	}
	// The meal detail carries the same photo.
	var mealID uuid.UUID
	if err := env.Pool.QueryRow(context.Background(), `SELECT id FROM meals WHERE dormitory_id = $1 AND name = 'Gulyásleves'`, k.dorm).Scan(&mealID); err != nil {
		t.Fatal(err)
	}
	var detail struct {
		StockPhoto *photo `json:"stock_photo"`
	}
	env.Do(t, http.MethodGet, dorm(k.dorm)+"/meals/"+mealID.String(), k.member.Token, nil).Decode(t, &detail)
	if detail.StockPhoto == nil || detail.StockPhoto.ImageURL != got["Gulyásleves"].ImageURL {
		t.Errorf("meal detail: %+v", detail.StockPhoto)
	}
	// API keys (menu integration) see it as well; it is not per-user data.
	key := env.NewAPIKey(t, k.dorm, k.admin, "menus:read")
	res := env.Do(t, http.MethodGet, dorm(k.dorm)+"/menus/today", "", nil, testenv.WithHeader("X-API-Key", key))
	if res.Status != 200 || !strings.Contains(string(res.Body), "flowgoulash") {
		t.Errorf("API key view: %d %s", res.Status, res.Body)
	}
}

func TestSearchFallbacksAndBrokenLinks(t *testing.T) {
	k := newKitchen(t, "Túrós csusza", "Somlói galuska", "Ismeretlen étel")
	env.Unsplash.AddPhoto("flowturos", "Cecília Tóth")
	env.Unsplash.AddPhoto("flowsomloibroken", "Dénes Kiss")
	env.Unsplash.AddPhoto("flowsomloi", "Erika Varga")
	env.Unsplash.Break("flowsomloibroken", true)
	// Nothing in Hungarian, a hit for the English fallback.
	results("Túrós csusza")
	results("Túrós csusza food", "flowturos")
	// The first result does not load: the next one is used.
	results("Somlói galuska", "flowsomloibroken", "flowsomloi")
	// Nothing at all.
	results("Ismeretlen étel")
	results("Ismeretlen étel food")

	k.photos(t)
	work(t)
	got := k.photos(t)
	if p := got["Túrós csusza"]; p == nil || p.ImageURL != stockphotostest.ImageURL("flowturos", 1080) {
		t.Errorf("fallback query: %+v", p)
	}
	if p := got["Somlói galuska"]; p == nil || p.ImageURL != stockphotostest.ImageURL("flowsomloi", 1080) {
		t.Errorf("broken first result: %+v", p)
	}
	if got["Ismeretlen étel"] != nil || status(t, k.dorm, "ismeretlen étel") != "none" {
		t.Errorf("nothing found: %+v %s", got["Ismeretlen étel"], status(t, k.dorm, "ismeretlen étel"))
	}
	var retry time.Time
	if err := env.Pool.QueryRow(context.Background(), `SELECT next_attempt_at FROM stock_photos WHERE dormitory_id = $1 AND name_key = 'ismeretlen étel'`, k.dorm).Scan(&retry); err != nil || retry.Before(time.Now().Add(29*24*time.Hour)) {
		t.Errorf("retry after nothing found: %v %v", retry, err)
	}
	q := env.Unsplash.Queries()
	if !contains(q, "Túrós csusza") || !contains(q, "Túrós csusza food") {
		t.Errorf("queries: %v", q)
	}
}

func TestDormitorySwitch(t *testing.T) {
	k := newKitchen(t, "Lecsó")
	env.Unsplash.AddPhoto("flowlecso", "Ferenc Szabó")
	results("Lecsó", "flowlecso")
	k.photos(t)
	work(t)
	if k.photos(t)["Lecsó"] == nil {
		t.Fatal("no photo while switched on")
	}
	res := env.Do(t, http.MethodPatch, dorm(k.dorm), k.admin.Token, map[string]any{"settings": map[string]any{"stock_photos_enabled": false}})
	if res.Status != 200 || !strings.Contains(string(res.Body), `"stock_photos_enabled":false`) {
		t.Fatalf("switch off: %d %s", res.Status, res.Body)
	}
	if p := k.photos(t)["Lecsó"]; p != nil {
		t.Errorf("photo shown while switched off: %+v", p)
	}
	env.Exec(t, `INSERT INTO meals (id, dormitory_id, menu_id, name) SELECT $1, $2, menu_id, 'Rántott hal' FROM meals WHERE dormitory_id = $2 LIMIT 1`,
		uuid.Must(uuid.NewV7()), k.dorm)
	k.photos(t)
	if s := status(t, k.dorm, "rántott hal"); s != "missing" {
		t.Errorf("new dish queued while switched off: %s", s)
	}
	res = env.Do(t, http.MethodPatch, dorm(k.dorm), k.admin.Token, map[string]any{"settings": map[string]any{"stock_photos_enabled": true}})
	if res.Status != 200 || k.photos(t)["Lecsó"] == nil {
		t.Errorf("switch on again: %d", res.Status)
	}
}

func TestModeratorChoices(t *testing.T) {
	k := newKitchen(t, "Bableves")
	env.Unsplash.AddPhoto("flowbab1", "Gábor Fekete")
	env.Unsplash.AddPhoto("flowbab2", "Hanna Fehér")
	results("Bableves", "flowbab1", "flowbab2")
	k.photos(t)
	work(t)

	var found struct {
		Data []struct {
			UnsplashID string `json:"unsplash_id"`
			ThumbURL   string `json:"thumb_url"`
			AuthorURL  string `json:"author_url"`
		} `json:"data"`
	}
	res := env.Do(t, http.MethodGet, dorm(k.dorm)+"/stock-photos/search?q=Bableves", k.moderator.Token, nil)
	res.Decode(t, &found)
	if res.Status != 200 || len(found.Data) != 2 || found.Data[1].UnsplashID != "flowbab2" ||
		!strings.Contains(found.Data[0].AuthorURL, "utm_source=kolikaja") {
		t.Fatalf("search: %d %s", res.Status, res.Body)
	}

	type entry struct {
		DishName string `json:"dish_name"`
		Status   string `json:"status"`
		Photo    *photo `json:"photo"`
	}
	var e entry
	before := len(env.Unsplash.Downloads())
	res = env.Do(t, http.MethodPut, dorm(k.dorm)+"/stock-photos", k.moderator.Token,
		map[string]any{"dish_name": "  bableves ", "mode": "unsplash", "unsplash_id": "flowbab2"})
	res.Decode(t, &e)
	if res.Status != 200 || e.Status != "chosen" || e.Photo == nil || e.Photo.ImageURL != stockphotostest.ImageURL("flowbab2", 1080) {
		t.Fatalf("choose: %d %s", res.Status, res.Body)
	}
	if len(env.Unsplash.Downloads()) != before+1 || k.photos(t)["Bableves"].ImageURL != stockphotostest.ImageURL("flowbab2", 1080) {
		t.Error("the chosen photo is not shown or not reported to Unsplash")
	}
	if n := env.Count(t, `SELECT count(*) FROM audit_logs WHERE action = 'stock_photo.updated' AND dormitory_id = $1`, k.dorm); n != 1 {
		t.Errorf("audit rows: %d", n)
	}

	res = env.Do(t, http.MethodPut, dorm(k.dorm)+"/stock-photos", k.admin.Token, map[string]any{"dish_name": "Bableves", "mode": "none"})
	res.Decode(t, &e)
	if res.Status != 200 || e.Status != "none" || e.Photo != nil || k.photos(t)["Bableves"] != nil {
		t.Fatalf("none: %d %s", res.Status, res.Body)
	}
	env.Clock.Advance(31 * 24 * time.Hour) // a moderator's "none" never expires
	work(t)
	env.Clock.Advance(-31 * 24 * time.Hour)
	if status(t, k.dorm, "bableves") != "none" {
		t.Error("the moderator's none was retried")
	}

	res = env.Do(t, http.MethodPut, dorm(k.dorm)+"/stock-photos", k.admin.Token, map[string]any{"dish_name": "Bableves", "mode": "auto"})
	res.Decode(t, &e)
	if res.Status != 200 || e.Status != "pending" {
		t.Fatalf("auto: %d %s", res.Status, res.Body)
	}
	work(t)
	if p := k.photos(t)["Bableves"]; p == nil || p.ImageURL != stockphotostest.ImageURL("flowbab1", 1080) {
		t.Errorf("auto after reset: %+v", p)
	}

	// A photo that does not load cannot be chosen.
	env.Unsplash.AddPhoto("flowbabbroken", "Ilona Kis")
	env.Unsplash.Break("flowbabbroken", true)
	res = env.Do(t, http.MethodPut, dorm(k.dorm)+"/stock-photos", k.admin.Token,
		map[string]any{"dish_name": "Bableves", "mode": "unsplash", "unsplash_id": "flowbabbroken"})
	if res.Status != 422 {
		t.Errorf("broken photo chosen: %d %s", res.Status, res.Body)
	}
	res = env.Do(t, http.MethodPut, dorm(k.dorm)+"/stock-photos", k.admin.Token, map[string]any{"dish_name": "Bableves", "mode": "unsplash"})
	if res.Status != 422 || !strings.Contains(string(res.Body), "unsplash_id") {
		t.Errorf("missing unsplash_id: %d %s", res.Status, res.Body)
	}

	env.Unsplash.FailAPI(true)
	// A query not searched before (answers are cached for an hour).
	res = env.Do(t, http.MethodGet, dorm(k.dorm)+"/stock-photos/search?q=Babgulyás", k.moderator.Token, nil)
	env.Unsplash.FailAPI(false)
	if res.Status != 503 || res.ErrorCode() != "service_unavailable" {
		t.Errorf("Unsplash down: %d %s", res.Status, res.Body)
	}
}

func TestDailyLinkCheck(t *testing.T) {
	k := newKitchen(t, "Pörkölt", "Babfőzelék")
	for _, id := range []string{"flowporkolt1", "flowporkolt2", "flowfozelek"} {
		env.Unsplash.AddPhoto(id, "Judit Molnár")
	}
	results("Pörkölt", "flowporkolt1", "flowporkolt2")
	results("Babfőzelék", "flowfozelek")
	k.photos(t)
	work(t)
	res := env.Do(t, http.MethodPut, dorm(k.dorm)+"/stock-photos", k.admin.Token,
		map[string]any{"dish_name": "Babfőzelék", "mode": "unsplash", "unsplash_id": "flowfozelek"})
	if res.Status != 200 {
		t.Fatalf("choose: %d", res.Status)
	}

	// later runs the worker at an offset from now and steps back to the menu's day.
	later := func(d time.Duration) {
		t.Helper()
		env.Clock.Advance(d)
		defer env.Clock.Advance(-d)
		work(t)
	}

	// Both images stop loading. The first daily check alone changes nothing visible.
	env.Unsplash.Break("flowporkolt1", true)
	env.Unsplash.Break("flowfozelek", true)
	later(25 * time.Hour)
	got := k.photos(t)
	if p := got["Pörkölt"]; p == nil || p.ImageURL != stockphotostest.ImageURL("flowporkolt1", 1080) {
		t.Errorf("one failed check replaced the automatic pick: %+v", p)
	}
	if got["Babfőzelék"] == nil || status(t, k.dorm, "babfőzelék") != "chosen" {
		t.Errorf("one failed check broke the chosen photo: %s", status(t, k.dorm, "babfőzelék"))
	}
	// The second consecutive failure counts: the automatic pick is searched again, the chosen
	// one is looked up again by ID and, still gone, marked broken.
	later(27 * time.Hour)
	got = k.photos(t)
	if p := got["Pörkölt"]; p == nil || p.ImageURL != stockphotostest.ImageURL("flowporkolt2", 1080) {
		t.Errorf("broken automatic pick: %+v (%s)", p, status(t, k.dorm, "pörkölt"))
	}
	if got["Babfőzelék"] != nil || status(t, k.dorm, "babfőzelék") != "broken" {
		t.Errorf("broken chosen photo: %+v %s", got["Babfőzelék"], status(t, k.dorm, "babfőzelék"))
	}
	// Broken choices are re-checked weekly and restored when the photo is back.
	env.Unsplash.Break("flowfozelek", false)
	later(3 * 24 * time.Hour)
	if status(t, k.dorm, "babfőzelék") != "broken" {
		t.Error("a broken choice was re-checked before a week passed")
	}
	later(10 * 24 * time.Hour) // a week after the check that marked it broken
	if p := k.photos(t)["Babfőzelék"]; p == nil || status(t, k.dorm, "babfőzelék") != "chosen" || p.ImageURL != stockphotostest.ImageURL("flowfozelek", 1080) {
		t.Errorf("restored choice: %+v %s", p, status(t, k.dorm, "babfőzelék"))
	}
}

// Transient failures (network, 5xx, 429) never replace or break a photo; they are retried.
func TestTransientFailures(t *testing.T) {
	k := newKitchen(t, "Halászlé", "Lángos")
	env.Unsplash.AddPhoto("flowhalaszle", "Kata Lukács")
	env.Unsplash.AddPhoto("flowlangos", "Lili Bodnár")
	results("Halászlé", "flowhalaszle")
	results("Lángos", "flowlangos")
	results("Lángos food")
	env.Unsplash.ImageStatus("flowlangos", http.StatusServiceUnavailable)
	k.photos(t)
	work(t)
	// The only candidate answered 503: no "nothing found" for 30 days, a retry in an hour.
	if s := status(t, k.dorm, "lángos"); s != "pending" {
		t.Errorf("transient failure during the search: %s", s)
	}
	env.Unsplash.ImageStatus("flowlangos", 0)
	env.Clock.Advance(2 * time.Hour)
	work(t)
	env.Clock.Advance(-2 * time.Hour)
	if k.photos(t)["Lángos"] == nil {
		t.Errorf("the search was not retried: %s", status(t, k.dorm, "lángos"))
	}

	// The image host has a bad day at the daily check.
	for i, code := range []int{http.StatusServiceUnavailable, http.StatusTooManyRequests, http.StatusInternalServerError} {
		env.Unsplash.ImageStatus("flowhalaszle", code)
		d := time.Duration(i+1) * 26 * time.Hour
		env.Clock.Advance(d)
		work(t)
		env.Clock.Advance(-d)
		if p := k.photos(t)["Halászlé"]; p == nil || status(t, k.dorm, "halászlé") != "auto" {
			t.Fatalf("%d replaced the photo: %+v %s", code, p, status(t, k.dorm, "halászlé"))
		}
		if n := env.Count(t, `SELECT failures FROM stock_photos WHERE dormitory_id = $1 AND name_key = 'halászlé'`, k.dorm); n != 0 {
			t.Fatalf("%d counted as gone: %d", code, n)
		}
	}
	env.Unsplash.ImageStatus("flowhalaszle", 0)

	// The search API failing leaves the entry pending with a retry time, not "none".
	env.Exec(t, `INSERT INTO meals (id, dormitory_id, menu_id, name) SELECT $1, $2, menu_id, 'Kürtőskalács' FROM meals WHERE dormitory_id = $2 LIMIT 1`,
		uuid.Must(uuid.NewV7()), k.dorm)
	env.Unsplash.FailAPI(true)
	k.photos(t)
	work(t)
	env.Unsplash.FailAPI(false)
	var next *time.Time
	if err := env.Pool.QueryRow(context.Background(), `SELECT next_attempt_at FROM stock_photos WHERE dormitory_id = $1 AND name_key = 'kürtőskalács'`, k.dorm).Scan(&next); err != nil ||
		next == nil || status(t, k.dorm, "kürtőskalács") != "pending" {
		t.Errorf("API failure: %s %v %v", status(t, k.dorm, "kürtőskalács"), next, err)
	}
}

// download_location is called when a moderator chooses a photo; a failed call is retried.
func TestDownloadTrackingRetry(t *testing.T) {
	k := newKitchen(t, "Palacsinta")
	env.Unsplash.AddPhoto("flowpalacsinta", "Márk Balogh")
	env.Unsplash.AddPhoto("flowpalacsinta2", "Márk Balogh")
	results("Palacsinta", "flowpalacsinta")
	k.photos(t)
	work(t)
	if contains(env.Unsplash.Downloads(), "flowpalacsinta2") {
		t.Fatal("download tracked for a photo nobody used")
	}
	env.Unsplash.FailDownloads(true)
	res := env.Do(t, http.MethodPut, dorm(k.dorm)+"/stock-photos", k.moderator.Token,
		map[string]any{"dish_name": "Palacsinta", "mode": "unsplash", "unsplash_id": "flowpalacsinta2"})
	if res.Status != 200 {
		t.Fatalf("choose while tracking fails: %d %s", res.Status, res.Body)
	}
	env.Unsplash.FailDownloads(false)
	work(t) // not due yet
	if contains(env.Unsplash.Downloads(), "flowpalacsinta2") {
		t.Fatal("retried before the retry time")
	}
	env.Clock.Advance(11 * time.Minute)
	work(t)
	env.Clock.Advance(-11 * time.Minute)
	if !contains(env.Unsplash.Downloads(), "flowpalacsinta2") {
		t.Error("the failed download tracking was not retried")
	}
}

// A moderator can only set photos for dishes on the dormitory's menus.
func TestDishNameMustExist(t *testing.T) {
	k := newKitchen(t, "Töltött paprika", "Törölt étel")
	env.Exec(t, `UPDATE meals SET deleted_at = now() WHERE dormitory_id = $1 AND name = 'Törölt étel'`, k.dorm)
	for name, want := range map[string]int{
		"TÖLTÖTT   paprika": 200, // same key
		"Törölt étel":       422, // deleted meal
		"Nem létező étel":   422,
	} {
		res := env.Do(t, http.MethodPut, dorm(k.dorm)+"/stock-photos", k.admin.Token, map[string]any{"dish_name": name, "mode": "none"})
		if res.Status != want || (want == 422 && !strings.Contains(string(res.Body), "dish_name")) {
			t.Errorf("%q: %d %s", name, res.Status, res.Body)
		}
	}
	if s := status(t, k.dorm, "nem létező étel"); s != "missing" {
		t.Errorf("an entry was created for an unknown dish: %s", s)
	}
}

// The worker skips dormitories that switched the feature off or were deleted.
func TestInactiveDormitoriesAreNotSearched(t *testing.T) {
	off := newKitchen(t, "Kikapcsolt leves")
	gone := newKitchen(t, "Törölt kollégium leves")
	off.photos(t)
	gone.photos(t)
	env.Exec(t, `UPDATE dormitories SET stock_photos_enabled = false WHERE id = $1`, off.dorm)
	env.Exec(t, `UPDATE dormitories SET deleted_at = now(), deleted_by = $2 WHERE id = $1`, gone.dorm, gone.admin.ID)
	work(t)
	q := env.Unsplash.Queries()
	for _, name := range []string{"Kikapcsolt leves", "Törölt kollégium leves"} {
		if searched(q, name) {
			t.Errorf("%s was searched", name)
		}
	}
	if status(t, off.dorm, "kikapcsolt leves") != "pending" || status(t, gone.dorm, "törölt kollégium leves") != "pending" {
		t.Error("inactive entries changed")
	}
}

// Dormitories take turns in the background search.
func TestSearchRoundRobin(t *testing.T) {
	a := newKitchen(t, "Alma leves", "Barack leves", "Citrom leves")
	b := newKitchen(t, "Dinnye leves")
	names := []string{"Alma leves", "Barack leves", "Citrom leves", "Dinnye leves"}
	for _, n := range names {
		id := "flowrr" + strings.Fields(n)[0]
		env.Unsplash.AddPhoto(id, "Nóra Pap")
		results(n, id)
	}
	a.photos(t)
	b.photos(t)
	work(t)
	var order []string
	for _, q := range env.Unsplash.Queries() {
		for _, n := range names {
			if tr, _ := stockphotos.Translate(n); q == tr {
				order = append(order, n)
			}
		}
	}
	if got := strings.Join(order, ", "); got != "Alma leves, Dinnye leves, Barack leves, Citrom leves" {
		t.Errorf("search order: %s", got)
	}
}

// Entries no menu used for 180 days are removed, except moderators' decisions; viewing a menu
// refreshes the last use (at most daily).
func TestCleanupAndLastUse(t *testing.T) {
	k := newKitchen(t, "Rizses hús", "Gombapaprikás", "Tökfőzelék", "Mákos tészta")
	env.Unsplash.AddPhoto("flowrizses", "Olga Szűcs")
	env.Unsplash.AddPhoto("flowgomba", "Péter Hajdu")
	results("Rizses hús", "flowrizses")
	results("Gombapaprikás", "flowgomba")
	results("Tökfőzelék")
	results("Tökfőzelék food")
	k.photos(t)
	work(t)
	if res := env.Do(t, http.MethodPut, dorm(k.dorm)+"/stock-photos", k.moderator.Token,
		map[string]any{"dish_name": "Gombapaprikás", "mode": "unsplash", "unsplash_id": "flowgomba"}); res.Status != 200 {
		t.Fatalf("choose: %d", res.Status)
	}
	if res := env.Do(t, http.MethodPut, dorm(k.dorm)+"/stock-photos", k.moderator.Token,
		map[string]any{"dish_name": "Mákos tészta", "mode": "none"}); res.Status != 200 {
		t.Fatalf("none: %d", res.Status)
	}
	old := env.Clock.Now().Add(-200 * 24 * time.Hour)
	env.Exec(t, `UPDATE stock_photos SET last_used_at = $2, created_at = $2 WHERE dormitory_id = $1`, k.dorm, old)
	// Viewing the menu refreshes the last use.
	k.photos(t)
	if n := env.Count(t, `SELECT count(*) FROM stock_photos WHERE dormitory_id = $1 AND last_used_at > $2`, k.dorm, old.Add(time.Hour)); n != 4 {
		t.Fatalf("last use refreshed for %d of 4 entries", n)
	}
	env.Exec(t, `UPDATE stock_photos SET last_used_at = $2, created_at = $2 WHERE dormitory_id = $1`, k.dorm, old)
	env.Exec(t, `UPDATE stock_photos SET status = 'pending', next_attempt_at = $2 WHERE dormitory_id = $1 AND name_key = 'tökfőzelék'`,
		k.dorm, env.Clock.Now().Add(time.Hour)) // an old pending search
	work(t)
	want := map[string]string{"rizses hús": "missing", "tökfőzelék": "missing", "gombapaprikás": "chosen", "mákos tészta": "none"}
	for key, st := range want {
		if got := status(t, k.dorm, key); got != st {
			t.Errorf("%s after the cleanup: %s, want %s", key, got, st)
		}
	}
}

// The request budget keeps half for moderators: after the background search used its half,
// moderators can still search; repeated searches come from the cache; once everything is used,
// searches answer 429 + Retry-After (T-76).
func TestRequestBudget(t *testing.T) {
	k := newKitchen(t, "Krumplifőzelék")
	env.Unsplash.AddPhoto("flowkrumpli", "Rita Takács")
	results("krumpli", "flowkrumpli")
	results("Krumplifőzelék", "flowkrumpli")
	small := stockphotos.New(env.Pool, stockphotos.Options{
		AccessKey: stockphotostest.Key, AppName: "kolikaja", RequestsPerHour: 4, HTTPClient: env.Unsplash.Client(), Now: env.Clock.Now,
	})
	// The background search uses its half (2 of 4).
	k.photos(t)
	if err := small.RunOnce(context.Background()); err != nil {
		t.Fatal(err)
	}
	if status(t, k.dorm, "krumplifőzelék") != "auto" {
		t.Errorf("the background search had no budget: %s", status(t, k.dorm, "krumplifőzelék"))
	}
	p := principal.Principal{UserID: k.moderator.ID}
	for i := 0; i < 3; i++ { // one request, then twice from the cache
		if res, err := small.Search(context.Background(), p, k.dorm, "krumpli", ""); err != nil || len(res.Data) != 1 {
			t.Fatalf("moderator search %d after the background work: %v %+v", i, err, res)
		}
	}
	var budget stockphotos.ErrBudget
	for i := 0; i < 5; i++ {
		_, err := small.Search(context.Background(), p, k.dorm, fmt.Sprintf("leves %d", i), "")
		if errors.As(err, &budget) {
			if budget.RetryAfter < time.Minute {
				t.Errorf("Retry-After %v", budget.RetryAfter)
			}
			return
		}
		if err != nil {
			t.Fatal(err)
		}
	}
	t.Fatal("searches never ran out of the budget of 4 an hour")
}
