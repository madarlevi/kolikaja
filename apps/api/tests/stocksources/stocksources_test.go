// SPDX-License-Identifier: AGPL-3.0-only
// Copyright (C) 2026 madarlevi

// Package stocksources_test checks internet photos from several sources end to end
// (docs/DECISIONS.md T-74): Wikimedia Commons before Unsplash, the license filter, the copies the
// server keeps and serves, the dormitory's source list, the moderators' search words, previews
// and choices.
package stocksources_test

import (
	"context"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/madarlevi/kolikaja/apps/api/internal/config"
	"github.com/madarlevi/kolikaja/apps/api/internal/stockphotos/stockphotostest"
	"github.com/madarlevi/kolikaja/apps/api/tests/testenv"
)

var env *testenv.Env

func TestMain(m *testing.M) {
	testenv.Main(m, &env, func(c *config.Config) {
		c.StockPhotoSources = []string{"wikimedia", "unsplash"}
	})
}

const v1 = testenv.V1

func dorm(id uuid.UUID) string { return v1 + "/dormitories/" + id.String() }

type kitchen struct {
	dorm      uuid.UUID
	admin     testenv.User
	moderator testenv.User
	member    testenv.User
	mealIDs   map[string]uuid.UUID
}

func newKitchen(t *testing.T, dishes ...string) kitchen {
	t.Helper()
	testenv.Require(t, env)
	k := kitchen{admin: env.NewUser(t), moderator: env.NewUser(t), member: env.NewUser(t), mealIDs: map[string]uuid.UUID{}}
	k.dorm = env.NewDormitory(t, k.admin, "private", "invite_only")
	env.AddMember(t, k.dorm, k.moderator, "moderator")
	env.AddMember(t, k.dorm, k.member, "member")
	menuID, mealID := env.NewMenu(t, k.dorm, env.Today(), "lunch", "published")
	env.Exec(t, `DELETE FROM meals WHERE id = $1`, mealID)
	for i, d := range dishes {
		id := uuid.Must(uuid.NewV7())
		k.mealIDs[d] = id
		env.Exec(t, `INSERT INTO meals (id, dormitory_id, menu_id, name, position) VALUES ($1, $2, $3, $4, $5)`,
			id, k.dorm, menuID, d, i)
	}
	return k
}

type photo struct {
	Source      string  `json:"source"`
	ImageURL    string  `json:"image_url"`
	ThumbURL    string  `json:"thumb_url"`
	Width       int     `json:"width"`
	Height      int     `json:"height"`
	AuthorName  string  `json:"author_name"`
	AuthorURL   string  `json:"author_url"`
	PhotoURL    string  `json:"photo_url"`
	LicenseName string  `json:"license_name"`
	LicenseURL  *string `json:"license_url"`
}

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

func work(t *testing.T) {
	t.Helper()
	if err := env.Stock.RunOnce(context.Background()); err != nil {
		t.Fatal(err)
	}
}

func imageID(t *testing.T, d uuid.UUID, key string) *uuid.UUID {
	t.Helper()
	var id *uuid.UUID
	if err := env.Pool.QueryRow(context.Background(), `SELECT image_id FROM stock_photos WHERE dormitory_id = $1 AND name_key = $2`, d, key).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}

func copyExists(id uuid.UUID) bool {
	_, err := os.Stat(filepath.Join(env.Config.DataDir, "stock", id.String(), "medium.jpg"))
	return err == nil
}

func TestMetaListsSources(t *testing.T) {
	testenv.Require(t, env)
	var m struct {
		Available bool     `json:"stock_photos_available"`
		Sources   []string `json:"stock_photo_sources_available"`
	}
	env.Do(t, http.MethodGet, v1+"/meta", "", nil).Decode(t, &m)
	if !m.Available || strings.Join(m.Sources, ",") != "unsplash,wikimedia" {
		t.Fatalf("meta: %+v", m)
	}
}

// The Hungarian name on Wikimedia Commons comes first; the copy is served by the API to members.
func TestWikimediaFirstAndServedCopy(t *testing.T) {
	k := newKitchen(t, "Halászlé")
	// Wikimedia Commons is searched with the translation only, and the title must match it.
	env.Unsplash.AddWikiFile(1000, stockphotostest.WikiFile{Title: "File:Soup kitchen volunteers.jpg", Author: "Off Topic", License: "cc0", Short: "CC0"})
	env.Unsplash.AddWikiFile(1001, stockphotostest.WikiFile{Title: "File:Fish soup (halászlé) in a bowl.jpg",
		Author: `<a href="https://commons.wikimedia.org/wiki/User:Pal">Pál &amp; Péter</a>`, License: "cc-by-sa-4.0", Short: "CC BY-SA 4.0"})
	env.Unsplash.SetWikiResults("Halászlé", 1001)
	env.Unsplash.SetWikiResults("fish soup", 1000, 1001)
	env.Unsplash.AddPhoto("srchalaszle", "Unsplash Author")
	env.Unsplash.SetResults("fish soup", "srchalaszle")

	k.photos(t)
	work(t)
	p := k.photos(t)["Halászlé"]
	id := imageID(t, k.dorm, "halászlé")
	if p == nil || id == nil {
		t.Fatalf("no photo: %+v", p)
	}
	base := dorm(k.dorm) + "/stock-images/" + id.String()
	if p.Source != "wikimedia" || p.ImageURL != base+"/medium" || p.ThumbURL != base+"/thumb" ||
		p.AuthorName != "Pál & Péter" || p.LicenseName != "CC BY-SA 4.0" || p.LicenseURL == nil ||
		p.PhotoURL != "https://commons.wikimedia.org/wiki/File:1001" || p.Width != 1080 || p.Height != 810 {
		t.Errorf("photo: %+v", p)
	}
	for _, ua := range env.Unsplash.UserAgents() {
		if ua != "KoliKaja/test (+https://github.com/madarlevi/kolikaja)" {
			t.Errorf("User-Agent %q", ua)
		}
	}

	res := env.Do(t, http.MethodGet, p.ThumbURL, k.member.Token, nil)
	if res.Status != 200 || res.Header.Get("Content-Type") != "image/jpeg" || len(res.Body) < 100 ||
		!strings.Contains(res.Header.Get("Cache-Control"), "private") {
		t.Fatalf("thumb: %d %v", res.Status, res.Header)
	}
	res = env.Do(t, http.MethodGet, p.ThumbURL, k.member.Token, nil, testenv.WithHeader("If-None-Match", res.Header.Get("ETag")))
	if res.Status != 304 {
		t.Errorf("If-None-Match: %d", res.Status)
	}
	if res := env.Do(t, http.MethodGet, base+"/large", k.member.Token, nil); res.Status != 404 {
		t.Errorf("unknown variant: %d", res.Status)
	}
	outsider := env.NewUser(t)
	if res := env.Do(t, http.MethodGet, p.ThumbURL, outsider.Token, nil); res.Status != 404 && res.Status != 403 {
		t.Errorf("outsider: %d", res.Status)
	}
	other := newKitchen(t)
	if res := env.Do(t, http.MethodGet, dorm(other.dorm)+"/stock-images/"+id.String()+"/thumb", other.member.Token, nil); res.Status != 404 {
		t.Errorf("another dormitory's copy: %d", res.Status)
	}
	if res := env.Do(t, http.MethodGet, p.ThumbURL, "", nil); res.Status != 401 {
		t.Errorf("anonymous: %d", res.Status)
	}
}

// Files under licenses that are not accepted are skipped; the translation then finds a photo.
func TestLicenseFilterFallsBackToTranslation(t *testing.T) {
	k := newKitchen(t, "Rántott hal")
	env.Unsplash.AddWikiFile(1101, stockphotostest.WikiFile{Title: "File:Breaded fish NC.jpg", Author: "NC Author", License: "cc-by-nc-4.0", Short: "CC BY-NC 4.0"})
	env.Unsplash.AddWikiFile(1102, stockphotostest.WikiFile{Title: "File:Breaded fish GFDL.jpg", Author: "GFDL Author", License: "gfdl", Short: "GFDL"})
	env.Unsplash.AddWikiFile(1103, stockphotostest.WikiFile{Title: "File:Breaded fish plate.jpg", Author: "Free Author", License: "cc0", Short: "CC0"})
	env.Unsplash.SetWikiResults("Rántott hal", 1103)
	env.Unsplash.SetWikiResults("breaded fish", 1101, 1102, 1103)
	k.photos(t)
	work(t)
	p := k.photos(t)["Rántott hal"]
	if p == nil || p.Source != "wikimedia" || p.AuthorName != "Free Author" || p.LicenseName != "CC0" {
		t.Fatalf("photo: %+v", p)
	}
	q := env.Unsplash.WikiQueries()
	if contains(q, "Rántott hal") || !contains(q, "breaded fish") {
		t.Errorf("queries: %v", q)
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

// The dormitory's source list: order, validation, and automatic picks of a source switched off.
func TestDormitorySources(t *testing.T) {
	k := newKitchen(t, "Gombaleves")
	env.Unsplash.AddWikiFile(1201, stockphotostest.WikiFile{Title: "File:Mushroom soup (gombaleves).jpg", Author: "Wiki Author", License: "cc-by-4.0", Short: "CC BY 4.0"})
	env.Unsplash.SetWikiResults("mushroom soup", 1201)
	env.Unsplash.AddPhoto("srcgomba", "Unsplash Author")
	env.Unsplash.SetResults("mushroom soup", "srcgomba")
	env.Unsplash.SetResults("Gombaleves food", "srcgomba")

	var d struct {
		Settings struct {
			Sources []string `json:"stock_photo_sources"`
		} `json:"settings"`
	}
	env.Do(t, http.MethodGet, dorm(k.dorm), k.member.Token, nil).Decode(t, &d)
	if strings.Join(d.Settings.Sources, ",") != "wikimedia,unsplash" {
		t.Fatalf("default sources (limited to the instance's): %v", d.Settings.Sources)
	}
	k.photos(t)
	work(t)
	first := imageID(t, k.dorm, "gombaleves")
	if p := k.photos(t)["Gombaleves"]; p == nil || p.Source != "wikimedia" || first == nil || !copyExists(*first) {
		t.Fatalf("wikimedia first: %+v", p)
	}

	for _, bad := range [][]string{{"pexels"}, {"unsplash", "unsplash"}, {"flickr"}} {
		res := env.Do(t, http.MethodPatch, dorm(k.dorm), k.admin.Token, map[string]any{"settings": map[string]any{"stock_photo_sources": bad}})
		if res.Status != 422 || !strings.Contains(string(res.Body), "stock_photo_sources") {
			t.Errorf("%v: %d %s", bad, res.Status, res.Body)
		}
	}
	res := env.Do(t, http.MethodPatch, dorm(k.dorm), k.moderator.Token, map[string]any{"settings": map[string]any{"stock_photo_sources": []string{"unsplash"}}})
	if res.Status != 403 {
		t.Errorf("moderator changes the sources: %d", res.Status)
	}
	res = env.Do(t, http.MethodPatch, dorm(k.dorm), k.admin.Token, map[string]any{"settings": map[string]any{"stock_photo_sources": []string{"unsplash"}}})
	res.Decode(t, &d)
	if res.Status != 200 || strings.Join(d.Settings.Sources, ",") != "unsplash" {
		t.Fatalf("only Unsplash: %d %s", res.Status, res.Body)
	}
	// The automatic Wikimedia pick is no longer shown and is searched again on Unsplash.
	if p := k.photos(t)["Gombaleves"]; p != nil {
		t.Errorf("a photo of a switched-off source is shown: %+v", p)
	}
	work(t)
	if p := k.photos(t)["Gombaleves"]; p == nil || p.Source != "unsplash" {
		t.Errorf("after the switch: %+v", p)
	}
	if imageID(t, k.dorm, "gombaleves") != nil {
		t.Error("the Unsplash pick kept an image id")
	}
	// An empty list turns internet photos off in practice.
	res = env.Do(t, http.MethodPatch, dorm(k.dorm), k.admin.Token, map[string]any{"settings": map[string]any{"stock_photo_sources": []string{}}})
	if res.Status != 200 || k.photos(t)["Gombaleves"] != nil {
		t.Errorf("no sources: %d", res.Status)
	}
	if res := env.Do(t, http.MethodGet, dorm(k.dorm)+"/stock-photos/search?q=leves", k.moderator.Token, nil); res.Status != 403 || res.ErrorCode() != "feature_disabled" {
		t.Errorf("search without sources: %d %s", res.Status, res.Body)
	}
}

// Moderators set search words for the automatic search; previews and choices of Wikimedia
// photos go through the server.
func TestSearchWordsPreviewAndChoice(t *testing.T) {
	k := newKitchen(t, "Túrórudi")
	env.Unsplash.AddWikiFile(1301, stockphotostest.WikiFile{Title: "File:Curd snack.jpg", Author: "First", License: "cc-by-4.0", Short: "CC BY 4.0"})
	env.Unsplash.AddWikiFile(1302, stockphotostest.WikiFile{Title: "File:Cottage cheese bars.jpg", Author: "Second", License: "cc-by-sa-3.0", Short: "CC BY-SA 3.0"})
	env.Unsplash.SetWikiResults("Túrórudi")
	env.Unsplash.SetWikiResults("curd snack bar", 1301)
	env.Unsplash.SetWikiResults("cottage cheese bar", 1302)

	type entry struct {
		Status      string  `json:"status"`
		SearchWords *string `json:"search_words"`
		Photo       *photo  `json:"photo"`
	}
	var e entry
	res := env.Do(t, http.MethodPut, dorm(k.dorm)+"/stock-photos", k.moderator.Token,
		map[string]any{"dish_name": "Túrórudi", "mode": "auto", "search_words": "cottage cheese bar"})
	res.Decode(t, &e)
	if res.Status != 200 || e.Status != "pending" || e.SearchWords == nil || *e.SearchWords != "cottage cheese bar" {
		t.Fatalf("search words: %d %s", res.Status, res.Body)
	}
	work(t)
	p := k.photos(t)["Túrórudi"]
	if p == nil || p.AuthorName != "Second" {
		t.Fatalf("search words not used: %+v", p)
	}
	auto := imageID(t, k.dorm, "túrórudi")
	if res := env.Do(t, http.MethodPut, dorm(k.dorm)+"/stock-photos", k.moderator.Token,
		map[string]any{"dish_name": "Túrórudi", "mode": "none", "search_words": "x"}); res.Status != 422 {
		t.Errorf("search words without auto: %d", res.Status)
	}

	var found struct {
		Data []struct {
			Source     string  `json:"source"`
			SourceID   string  `json:"source_id"`
			UnsplashID *string `json:"unsplash_id"`
			ThumbURL   string  `json:"thumb_url"`
			ImageURL   string  `json:"image_url"`
			License    string  `json:"license_name"`
		} `json:"data"`
	}
	res = env.Do(t, http.MethodGet, dorm(k.dorm)+"/stock-photos/search?source=wikimedia&q="+url.QueryEscape("curd snack bar"), k.moderator.Token, nil)
	res.Decode(t, &found)
	if res.Status != 200 || len(found.Data) != 1 || found.Data[0].SourceID != "1301" || found.Data[0].UnsplashID != nil ||
		found.Data[0].Source != "wikimedia" || !strings.HasPrefix(found.Data[0].ThumbURL, dorm(k.dorm)+"/stock-photos/preview?") {
		t.Fatalf("search: %d %s", res.Status, res.Body)
	}
	preview := found.Data[0].ThumbURL
	res = env.Do(t, http.MethodGet, preview, k.moderator.Token, nil)
	if res.Status != 200 || res.Header.Get("Content-Type") != "image/jpeg" {
		t.Fatalf("preview: %d %s", res.Status, res.Body)
	}
	if res := env.Do(t, http.MethodGet, preview, k.member.Token, nil); res.Status != 403 {
		t.Errorf("member preview: %d", res.Status)
	}
	other := newKitchen(t)
	if res := env.Do(t, http.MethodGet, strings.Replace(preview, k.dorm.String(), other.dorm.String(), 1), other.moderator.Token, nil); res.Status != 404 {
		t.Errorf("preview signed for another dormitory: %d", res.Status)
	}
	u, _ := url.Parse(preview)
	q := u.Query()
	q.Set("u", "https://upload.wikimedia.org/wikipedia/commons/thumb/1302.jpg")
	if res := env.Do(t, http.MethodGet, u.Path+"?"+q.Encode(), k.moderator.Token, nil); res.Status != 404 {
		t.Errorf("tampered preview: %d", res.Status)
	}
	if res := env.Do(t, http.MethodGet, dorm(k.dorm)+"/stock-photos/search?source=pexels&q=x", k.moderator.Token, nil); res.Status != 403 {
		t.Errorf("search on a source that is not offered: %d", res.Status)
	}
	if res := env.Do(t, http.MethodGet, dorm(k.dorm)+"/stock-photos/search?source=flickr&q=x", k.moderator.Token, nil); res.Status != 400 {
		t.Errorf("unknown source: %d", res.Status)
	}

	res = env.Do(t, http.MethodPut, dorm(k.dorm)+"/stock-photos", k.moderator.Token,
		map[string]any{"dish_name": "Túrórudi", "mode": "photo", "source": "wikimedia", "source_id": "1301"})
	res.Decode(t, &e)
	if res.Status != 200 || e.Status != "chosen" || e.Photo == nil || e.Photo.AuthorName != "First" || e.SearchWords == nil {
		t.Fatalf("choose: %d %s", res.Status, res.Body)
	}
	chosen := imageID(t, k.dorm, "túrórudi")
	if chosen == nil || *chosen == *auto || !copyExists(*chosen) || copyExists(*auto) {
		t.Errorf("copies after the choice: chosen %v auto %v (auto still there: %v)", chosen, auto, auto != nil && copyExists(*auto))
	}
	if res := env.Do(t, http.MethodGet, e.Photo.ImageURL, k.member.Token, nil); res.Status != 200 {
		t.Errorf("chosen image: %d", res.Status)
	}
	for _, body := range []map[string]any{
		{"dish_name": "Túrórudi", "mode": "photo", "source": "wikimedia", "source_id": "99999"},
		{"dish_name": "Túrórudi", "mode": "photo", "source": "wikimedia"},
		{"dish_name": "Túrórudi", "mode": "photo", "source_id": "1301"},
		{"dish_name": "Túrórudi", "mode": "photo", "source": "wikimedia", "source_id": "../x"},
	} {
		if res := env.Do(t, http.MethodPut, dorm(k.dorm)+"/stock-photos", k.moderator.Token, body); res.Status != 422 {
			t.Errorf("%v: %d %s", body, res.Status, res.Body)
		}
	}
	if res := env.Do(t, http.MethodPut, dorm(k.dorm)+"/stock-photos", k.moderator.Token,
		map[string]any{"dish_name": "Túrórudi", "mode": "photo", "source": "pexels", "source_id": "1"}); res.Status != 403 {
		t.Errorf("source not offered: %d", res.Status)
	}
	// "none" drops the copy (the daily sweep removes it after an hour).
	res = env.Do(t, http.MethodPut, dorm(k.dorm)+"/stock-photos", k.moderator.Token, map[string]any{"dish_name": "Túrórudi", "mode": "none"})
	if res.Status != 200 || copyExists(*chosen) {
		t.Errorf("none: %d, copy kept %v", res.Status, copyExists(*chosen))
	}
}

// photos_enabled off hides internet photos as well.
func TestPhotosSwitchHidesInternetPhotos(t *testing.T) {
	k := newKitchen(t, "Somlói galuska")
	env.Unsplash.AddWikiFile(1401, stockphotostest.WikiFile{Title: "File:Somloi sponge cake.jpg", Author: "A", License: "cc0", Short: "CC0"})
	env.Unsplash.SetWikiResults("somloi sponge cake", 1401)
	k.photos(t)
	work(t)
	if k.photos(t)["Somlói galuska"] == nil {
		t.Fatal("no photo")
	}
	if res := env.Do(t, http.MethodPatch, dorm(k.dorm), k.admin.Token, map[string]any{"settings": map[string]any{"photos_enabled": false}}); res.Status != 200 {
		t.Fatalf("switch: %d %s", res.Status, res.Body)
	}
	if p := k.photos(t)["Somlói galuska"]; p != nil {
		t.Errorf("internet photo shown with photos off: %+v", p)
	}
}
