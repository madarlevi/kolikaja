// SPDX-License-Identifier: AGPL-3.0-only
// Copyright (C) 2026 madarlevi

package authz

import (
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/madarlevi/kolikaja/apps/api/internal/stockphotos/stockphotostest"
	"github.com/madarlevi/kolikaja/apps/api/tests/testenv"
)

// Round 3 operations (docs/DECISIONS.md T-73, T-74): comments, member preferences, the cover
// pin and the internet photos the server keeps. Users only (API keys 403), another dormitory
// 404, roles from the server-side membership.

func comments(d, m uuid.UUID) string { return meal(d, m) + "/comments" }

func comment(d, c uuid.UUID) string { return dorm(d) + "/comments/" + c.String() }

// postComment creates a comment through the API and returns its ID.
func postComment(t *testing.T, by testenv.User, d, m uuid.UUID, body string) uuid.UUID {
	t.Helper()
	res := env.Do(t, http.MethodPost, comments(d, m), by.Token, map[string]any{"body": body})
	if res.Status != 201 {
		t.Fatalf("comment: %d %s", res.Status, res.Body)
	}
	var c struct {
		ID uuid.UUID `json:"id"`
	}
	res.Decode(t, &c)
	return c.ID
}

func TestAuthz_ListComments(t *testing.T) {
	f := setup(t)
	mealA, mealB := pastMeal(t, f.dormA), pastMeal(t, f.dormB)
	postComment(t, f.memberA, f.dormA, mealA, "Finom volt")
	postComment(t, f.outsider, f.dormB, mealB, "B titkos véleménye")
	_, writeA := keysFor(t, f.dormA, f.adminA)
	off := newTeam(t)
	offMeal := pastMeal(t, off.dorm)
	res := krun(t,
		kcheck{name: "anonymous", method: http.MethodGet, path: comments(f.dormA, mealA), want: 401},
		kcheck{name: "member of B", user: &f.outsider, method: http.MethodGet, path: comments(f.dormA, mealA), want: 404},
		kcheck{name: "admin of B", user: &f.adminB, method: http.MethodGet, path: comments(f.dormA, mealA), want: 404},
		kcheck{name: "member of A, B's meal under A", user: &f.memberA, method: http.MethodGet, path: comments(f.dormA, mealB), want: 404},
		kcheck{name: "member of A, B's meal under B", user: &f.memberA, method: http.MethodGet, path: comments(f.dormB, mealB), want: 404},
		kcheck{name: "former member", user: &f.formerA, method: http.MethodGet, path: comments(f.dormA, mealA), want: 404},
		kcheck{name: "member, draft meal", user: &f.memberA, method: http.MethodGet, path: comments(f.dormA, f.draftMealA), want: 404},
		kcheck{name: "an API key with menus:write", key: writeA, method: http.MethodGet, path: comments(f.dormA, mealA), want: 403},
		kcheck{name: "member", user: &f.member2A, method: http.MethodGet, path: comments(f.dormA, mealA), want: 200},
		kcheck{name: "moderator, draft meal", user: &f.moderatorA, method: http.MethodGet, path: comments(f.dormA, f.draftMealA), want: 200},
		kcheck{name: "suspended member reads", user: &f.suspendedA, method: http.MethodGet, path: comments(f.dormA, mealA), want: 200},
		kcheck{name: "comments off: empty list", user: &off.member, method: http.MethodGet, path: comments(off.dorm, offMeal), want: 200},
	)
	if !strings.Contains(string(res[8].Body), "Finom volt") || strings.Contains(string(res[8].Body), "B titkos") {
		t.Errorf("member of A sees: %s", res[8].Body)
	}
}

func TestAuthz_CreateComment(t *testing.T) {
	f := setup(t)
	mealA, mealB := pastMeal(t, f.dormA), pastMeal(t, f.dormB)
	_, writeA := keysFor(t, f.dormA, f.adminA)
	suspended := env.NewUser(t)
	env.AddMember(t, f.dormA, suspended, "member")
	env.Sanction(t, suspended, &f.dormA, "suspension", f.adminA)
	off := newTeam(t)
	offMeal := pastMeal(t, off.dorm)
	if res := env.Do(t, http.MethodPatch, dorm(off.dorm), off.admin.Token, map[string]any{"settings": map[string]any{"comments_enabled": false}}); res.Status != 200 {
		t.Fatalf("comments off: %d %s", res.Status, res.Body)
	}
	body := map[string]any{"body": "Jó volt a leves"}
	krun(t,
		kcheck{name: "anonymous", method: http.MethodPost, path: comments(f.dormA, mealA), body: body, want: 401},
		kcheck{name: "member of B", user: &f.outsider, method: http.MethodPost, path: comments(f.dormA, mealA), body: body, want: 404},
		kcheck{name: "member of A, B's meal under A", user: &f.memberA, method: http.MethodPost, path: comments(f.dormA, mealB), body: body, want: 404},
		kcheck{name: "member of A, B's meal under B", user: &f.memberA, method: http.MethodPost, path: comments(f.dormB, mealB), body: body, want: 404},
		kcheck{name: "former member", user: &f.formerA, method: http.MethodPost, path: comments(f.dormA, mealA), body: body, want: 404},
		kcheck{name: "member, draft meal", user: &f.memberA, method: http.MethodPost, path: comments(f.dormA, f.draftMealA), body: body, want: 404},
		kcheck{name: "an API key with menus:write", key: writeA, method: http.MethodPost, path: comments(f.dormA, mealA), body: body, want: 403},
		kcheck{name: "suspended member", user: &suspended, method: http.MethodPost, path: comments(f.dormA, mealA), body: body, want: 403, code: "suspended"},
		kcheck{name: "globally suspended moderator", user: &f.suspendedA, method: http.MethodPost, path: comments(f.dormA, mealA), body: body, want: 403, code: "suspended"},
		kcheck{name: "comments off", user: &off.member, method: http.MethodPost, path: comments(off.dorm, offMeal), body: body, want: 403, code: "feature_disabled"},
		kcheck{name: "forged dormitory field", user: &f.memberA, method: http.MethodPost, path: comments(f.dormA, mealA),
			body: map[string]any{"body": "x", "dormitory_id": f.dormB.String()}, want: 400},
		kcheck{name: "empty body", user: &f.memberA, method: http.MethodPost, path: comments(f.dormA, mealA), body: map[string]any{"body": "  "}, want: 422},
		kcheck{name: "member", user: &f.memberA, method: http.MethodPost, path: comments(f.dormA, mealA), body: body, want: 201},
	)
	if n := env.Count(t, `SELECT count(*) FROM comments WHERE dormitory_id = $1 AND body = 'Jó volt a leves'`, f.dormB); n != 0 {
		t.Errorf("dormitory B has %d comments", n)
	}
}

func TestAuthz_UpdateComment(t *testing.T) {
	f := setup(t)
	mealA := pastMeal(t, f.dormA)
	own := postComment(t, f.memberA, f.dormA, mealA, "Eredeti")
	_, writeA := keysFor(t, f.dormA, f.adminA)
	body := map[string]any{"body": "Javított"}
	// A suspended author and a dormitory that switched comments off.
	tm := newTeam(t)
	tmMeal := pastMeal(t, tm.dorm)
	suspendedOwn := postComment(t, tm.member, tm.dorm, tmMeal, "Felfüggesztés előtt")
	offOwn := postComment(t, tm.moderator, tm.dorm, tmMeal, "Kikapcsolás előtt")
	env.Sanction(t, tm.member, &tm.dorm, "suspension", tm.admin)
	if res := env.Do(t, http.MethodPatch, dorm(tm.dorm), tm.admin.Token, map[string]any{"settings": map[string]any{"comments_enabled": false}}); res.Status != 200 {
		t.Fatalf("comments off: %d", res.Status)
	}
	krun(t,
		kcheck{name: "suspended author", user: &tm.member, method: http.MethodPatch, path: comment(tm.dorm, suspendedOwn), body: body, want: 403, code: "suspended"},
		kcheck{name: "comments off", user: &tm.moderator, method: http.MethodPatch, path: comment(tm.dorm, offOwn), body: body, want: 403, code: "feature_disabled"},
	)
	krun(t,
		kcheck{name: "anonymous", method: http.MethodPatch, path: comment(f.dormA, own), body: body, want: 401},
		kcheck{name: "member of B", user: &f.outsider, method: http.MethodPatch, path: comment(f.dormA, own), body: body, want: 404},
		kcheck{name: "author under B", user: &f.memberA, method: http.MethodPatch, path: comment(f.dormB, own), body: body, want: 404},
		kcheck{name: "an API key with menus:write", key: writeA, method: http.MethodPatch, path: comment(f.dormA, own), body: body, want: 403},
		kcheck{name: "another member", user: &f.member2A, method: http.MethodPatch, path: comment(f.dormA, own), body: body, want: 403},
		kcheck{name: "moderator (not the author)", user: &f.moderatorA, method: http.MethodPatch, path: comment(f.dormA, own), body: body, want: 403},
		kcheck{name: "admin (not the author)", user: &f.adminA, method: http.MethodPatch, path: comment(f.dormA, own), body: body, want: 403},
		kcheck{name: "author", user: &f.memberA, method: http.MethodPatch, path: comment(f.dormA, own), body: body, want: 200},
	)
	// The edit window is 15 minutes.
	env.Exec(t, `UPDATE comments SET created_at = created_at - interval '16 minutes' WHERE id = $1`, own)
	krun(t, kcheck{name: "author after the window", user: &f.memberA, method: http.MethodPatch, path: comment(f.dormA, own), body: body, want: 409, code: "conflict"})
}

func TestAuthz_DeleteComment(t *testing.T) {
	f := setup(t)
	mealA := pastMeal(t, f.dormA)
	own := postComment(t, f.memberA, f.dormA, mealA, "Saját")
	byMember := postComment(t, f.member2A, f.dormA, mealA, "Tagé")
	byAdmin := postComment(t, f.adminA, f.dormA, mealA, "Adminé")
	_, writeA := keysFor(t, f.dormA, f.adminA)
	tm := newTeam(t)
	tmMeal := pastMeal(t, tm.dorm)
	mod2 := env.NewUser(t)
	env.AddMember(t, tm.dorm, mod2, "moderator")
	byMod := postComment(t, tm.moderator, tm.dorm, tmMeal, "Moderátoré")
	suspendedOwn := postComment(t, tm.member, tm.dorm, tmMeal, "Felfüggesztés előtt")
	env.Sanction(t, tm.member, &tm.dorm, "suspension", tm.admin)
	krun(t,
		kcheck{name: "moderator on another moderator's comment", user: &mod2, method: http.MethodDelete, path: comment(tm.dorm, byMod), want: 403},
		kcheck{name: "suspended author", user: &tm.member, method: http.MethodDelete, path: comment(tm.dorm, suspendedOwn), want: 403, code: "suspended"},
		kcheck{name: "admin on a moderator's comment", user: &tm.admin, method: http.MethodDelete, path: comment(tm.dorm, byMod), want: 204},
	)
	krun(t,
		kcheck{name: "anonymous", method: http.MethodDelete, path: comment(f.dormA, own), want: 401},
		kcheck{name: "member of B", user: &f.outsider, method: http.MethodDelete, path: comment(f.dormA, own), want: 404},
		kcheck{name: "admin of B", user: &f.adminB, method: http.MethodDelete, path: comment(f.dormA, own), want: 404},
		kcheck{name: "moderator of A under B", user: &f.moderatorA, method: http.MethodDelete, path: comment(f.dormB, byMember), want: 404},
		kcheck{name: "an API key with menus:write", key: writeA, method: http.MethodDelete, path: comment(f.dormA, own), want: 403},
		kcheck{name: "another member", user: &f.member2A, method: http.MethodDelete, path: comment(f.dormA, own), want: 403},
		kcheck{name: "moderator on an admin's comment", user: &f.moderatorA, method: http.MethodDelete, path: comment(f.dormA, byAdmin), want: 403},
		kcheck{name: "author", user: &f.memberA, method: http.MethodDelete, path: comment(f.dormA, own), want: 204},
		kcheck{name: "moderator on a member's comment", user: &f.moderatorA, method: http.MethodDelete, path: comment(f.dormA, byMember), want: 204},
		kcheck{name: "admin on own comment", user: &f.adminA, method: http.MethodDelete, path: comment(f.dormA, byAdmin), want: 204},
	)
	if n := env.Count(t, `SELECT count(*) FROM audit_logs WHERE action = 'comment.removed' AND dormitory_id = $1`, f.dormA); n < 1 {
		t.Error("a moderator's removal was not audited")
	}
}

func prefs(d uuid.UUID) string { return v1 + "/me/dormitories/" + d.String() + "/preferences" }

func TestAuthz_GetMyDormitoryPreferences(t *testing.T) {
	f := setup(t)
	readA, _ := keysFor(t, f.dormA, f.adminA)
	res := krun(t,
		kcheck{name: "anonymous", method: http.MethodGet, path: prefs(f.dormA), want: 401},
		kcheck{name: "member of B", user: &f.outsider, method: http.MethodGet, path: prefs(f.dormA), want: 404},
		kcheck{name: "former member", user: &f.formerA, method: http.MethodGet, path: prefs(f.dormA), want: 404},
		kcheck{name: "deleted dormitory", user: &f.memberA, method: http.MethodGet, path: prefs(f.deletedDorm), want: 404},
		kcheck{name: "an API key with menus:read", key: readA, method: http.MethodGet, path: prefs(f.dormA), want: 403},
		kcheck{name: "member", user: &f.member2A, method: http.MethodGet, path: prefs(f.dormA), want: 200},
	)
	if !strings.Contains(string(res[5].Body), `"hidden_meal_periods":[]`) {
		t.Errorf("defaults: %s", res[5].Body)
	}
}

func TestAuthz_UpdateMyDormitoryPreferences(t *testing.T) {
	f := setup(t)
	_, writeA := keysFor(t, f.dormA, f.adminA)
	tm := newTeam(t)
	body := map[string]any{"hidden_meal_periods": []string{"dinner", "breakfast"}}
	krun(t,
		kcheck{name: "anonymous", method: http.MethodPut, path: prefs(tm.dorm), body: body, want: 401},
		kcheck{name: "member of B", user: &f.outsider, method: http.MethodPut, path: prefs(tm.dorm), body: body, want: 404},
		kcheck{name: "former member", user: &f.formerA, method: http.MethodPut, path: prefs(f.dormA), body: body, want: 404},
		kcheck{name: "an API key with menus:write", key: writeA, method: http.MethodPut, path: prefs(f.dormA), body: body, want: 403},
		kcheck{name: "unknown period", user: &tm.member, method: http.MethodPut, path: prefs(tm.dorm), body: map[string]any{"hidden_meal_periods": []string{"brunch"}}, want: 422},
		kcheck{name: "forged user field", user: &tm.member, method: http.MethodPut, path: prefs(tm.dorm),
			body: map[string]any{"hidden_meal_periods": []string{}, "user_id": tm.admin.ID.String()}, want: 400},
		kcheck{name: "member", user: &tm.member, method: http.MethodPut, path: prefs(tm.dorm), body: body, want: 200},
		// Preferences are personal and do not change content: suspended members keep them.
		kcheck{name: "globally suspended member", user: &f.suspendedA, method: http.MethodPut, path: prefs(f.dormA), body: body, want: 200},
	)
	mine := env.Do(t, http.MethodGet, prefs(tm.dorm), tm.member.Token, nil)
	other := env.Do(t, http.MethodGet, prefs(tm.dorm), tm.admin.Token, nil)
	if !strings.Contains(string(mine.Body), `"hidden_meal_periods":["breakfast","dinner"]`) ||
		!strings.Contains(string(other.Body), `"hidden_meal_periods":[]`) {
		t.Errorf("mine %s, another member %s", mine.Body, other.Body)
	}
}

func TestAuthz_SetMealCover(t *testing.T) {
	f := setup(t)
	mealA, mealB := pastMeal(t, f.dormA), pastMeal(t, f.dormB)
	now := env.Clock.Now()
	photoA := env.InsertPhoto(t, f.dormA, mealA, f.member2A, "approved", now)
	otherMealA := pastMeal(t, f.dormA)
	photoOtherMeal := env.InsertPhoto(t, f.dormA, otherMealA, f.member2A, "approved", now)
	photoB := env.InsertPhoto(t, f.dormB, mealB, f.outsider, "approved", now)
	removed := env.InsertPhoto(t, f.dormA, mealA, f.member2A, "approved", now)
	env.Exec(t, `UPDATE meal_photos SET status = 'removed', deleted_at = now(), deleted_by = user_id, deletion_reason = 'author' WHERE id = $1`, removed)
	declined := env.InsertPhoto(t, f.dormA, mealA, f.member2A, "declined", now)
	_, writeA := keysFor(t, f.dormA, f.adminA)
	suspended := suspendedAdmin(t, f.dormA, f.adminA)
	pin := func(id uuid.UUID) map[string]any { return map[string]any{"mode": "photo", "photo_id": id.String()} }
	path := func(d, m uuid.UUID) string { return meal(d, m) + "/cover" }
	res := krun(t,
		kcheck{name: "anonymous", method: http.MethodPut, path: path(f.dormA, mealA), body: pin(photoA), want: 401},
		kcheck{name: "member of B", user: &f.outsider, method: http.MethodPut, path: path(f.dormA, mealA), body: pin(photoA), want: 404},
		kcheck{name: "admin of B", user: &f.adminB, method: http.MethodPut, path: path(f.dormA, mealA), body: pin(photoA), want: 404},
		kcheck{name: "moderator of A on B's meal", user: &f.moderatorA, method: http.MethodPut, path: path(f.dormB, mealB), body: pin(photoB), want: 404},
		kcheck{name: "moderator of A, B's meal under A", user: &f.moderatorA, method: http.MethodPut, path: path(f.dormA, mealB), body: pin(photoB), want: 404},
		kcheck{name: "member", user: &f.memberA, method: http.MethodPut, path: path(f.dormA, mealA), body: pin(photoA), want: 403},
		kcheck{name: "an API key with menus:write", key: writeA, method: http.MethodPut, path: path(f.dormA, mealA), body: pin(photoA), want: 403},
		kcheck{name: "suspended admin", user: &suspended, method: http.MethodPut, path: path(f.dormA, mealA), body: pin(photoA), want: 403, code: "suspended"},
		kcheck{name: "B's photo on A's meal", user: &f.moderatorA, method: http.MethodPut, path: path(f.dormA, mealA), body: pin(photoB), want: 422},
		kcheck{name: "photo of another meal", user: &f.moderatorA, method: http.MethodPut, path: path(f.dormA, mealA), body: pin(photoOtherMeal), want: 422},
		kcheck{name: "photo mode without photo", user: &f.moderatorA, method: http.MethodPut, path: path(f.dormA, mealA), body: map[string]any{"mode": "photo"}, want: 422},
		kcheck{name: "removed photo", user: &f.moderatorA, method: http.MethodPut, path: path(f.dormA, mealA), body: pin(removed), want: 422},
		kcheck{name: "declined photo", user: &f.moderatorA, method: http.MethodPut, path: path(f.dormA, mealA), body: pin(declined), want: 422},
		kcheck{name: "moderator", user: &f.moderatorA, method: http.MethodPut, path: path(f.dormA, mealA), body: pin(photoA), want: 200},
		kcheck{name: "admin: none", user: &f.adminA, method: http.MethodPut, path: path(f.dormA, mealA), body: map[string]any{"mode": "none"}, want: 200},
	)
	var detail struct {
		CoverMode string `json:"cover_mode"`
		Cover     *struct {
			ID uuid.UUID `json:"id"`
		} `json:"cover_photo"`
	}
	if !strings.Contains(string(res[11].Body), "invalid_value") || !strings.Contains(string(res[12].Body), "not_allowed") {
		t.Errorf("removed: %s; declined: %s", res[11].Body, res[12].Body)
	}
	res[13].Decode(t, &detail)
	if detail.CoverMode != "photo" || detail.Cover == nil || detail.Cover.ID != photoA {
		t.Errorf("pinned: %s", res[13].Body)
	}
	res[14].Decode(t, &detail)
	if detail.CoverMode != "none" || detail.Cover != nil {
		t.Errorf("none: %s", res[14].Body)
	}
	// A pinned photo still in trial: every member sees it (and can load it); API keys only see
	// approved photos and fall back to the automatic cover.
	trialMeal := pastMeal(t, f.dormA)
	up := env.Upload(t, f.member2A.Token, f.dormA, trialMeal, testenv.JPEG(t, 64, 48))
	var uploaded struct {
		ID     uuid.UUID `json:"id"`
		Review struct {
			State string `json:"state"`
		} `json:"review"`
	}
	up.Decode(t, &uploaded)
	trial := uploaded.ID
	if up.Status != 201 || uploaded.Review.State != "trial" {
		t.Fatalf("upload: %d %s", up.Status, up.Body)
	}
	readA, _ := keysFor(t, f.dormA, f.adminA)
	krun(t, kcheck{name: "pin a trial photo", user: &f.moderatorA, method: http.MethodPut, path: path(f.dormA, trialMeal), body: pin(trial), want: 200})
	view := func(key string, u *testenv.User) coverDetail {
		t.Helper()
		var d coverDetail
		token := ""
		var opts []testenv.RequestOption
		if u != nil {
			token = u.Token
		} else {
			opts = append(opts, testenv.WithHeader("X-API-Key", key))
		}
		env.Do(t, http.MethodGet, meal(f.dormA, trialMeal), token, nil, opts...).Decode(t, &d)
		return d
	}
	if d := view("", &f.memberA); d.Cover == nil || d.Cover.ID != trial || d.CoverMode != "photo" {
		t.Errorf("member, pinned trial photo: %+v", d)
	}
	if d := view(readA, nil); d.Cover != nil && d.Cover.ID == trial {
		t.Errorf("API key sees a pinned trial photo: %+v", d)
	}
	krun(t, kcheck{name: "member loads the pinned trial photo", user: &f.memberA, method: http.MethodGet,
		path: dorm(f.dormA) + "/photos/" + trial.String() + "/images/thumb", want: 200})
	if n := env.Count(t, `SELECT count(*) FROM meals WHERE dormitory_id = $1 AND cover_mode <> 'auto'`, f.dormB); n != 0 {
		t.Errorf("B has %d pinned meals", n)
	}
}

type coverDetail struct {
	CoverMode string `json:"cover_mode"`
	Cover     *struct {
		ID uuid.UUID `json:"id"`
	} `json:"cover_photo"`
}

// keptCopy makes the team's moderator choose a Wikimedia photo for a dish and returns the
// image path of the kept copy.
func keptCopy(t *testing.T, tm team, pageID int64, dish string) string {
	t.Helper()
	menu, _ := env.NewMenu(t, tm.dorm, env.Today().AddDate(0, 0, 5), "dinner", "published")
	env.Exec(t, `INSERT INTO meals (id, dormitory_id, menu_id, name) VALUES ($1, $2, $3, $4)`, uuid.Must(uuid.NewV7()), tm.dorm, menu, dish)
	env.Unsplash.AddWikiFile(pageID, stockphotostest.WikiFile{Title: "File:" + dish + ".jpg", Author: "Commons Author", License: "cc-by-4.0", Short: "CC BY 4.0"})
	res := env.Do(t, http.MethodPut, dorm(tm.dorm)+"/stock-photos", tm.moderator.Token,
		map[string]any{"dish_name": dish, "mode": "photo", "source": "wikimedia", "source_id": strconv.FormatInt(pageID, 10)})
	var e struct {
		Photo *struct {
			ThumbURL string `json:"thumb_url"`
		} `json:"photo"`
	}
	res.Decode(t, &e)
	if res.Status != 200 || e.Photo == nil || !strings.HasPrefix(e.Photo.ThumbURL, dorm(tm.dorm)+"/stock-images/") {
		t.Fatalf("choose: %d %s", res.Status, res.Body)
	}
	return e.Photo.ThumbURL
}

func TestAuthz_GetStockImage(t *testing.T) {
	f := setup(t)
	a, b := newTeam(t), newTeam(t)
	img := keptCopy(t, a, 7001, "Képteszt leves")
	imgB := keptCopy(t, b, 7002, "Képteszt főzelék")
	_, writeA := keysFor(t, a.dorm, a.admin)
	former := env.NewUser(t)
	env.AddMember(t, a.dorm, former, "member")
	env.Exec(t, `UPDATE dormitory_members SET left_at = now(), leave_reason = 'left' WHERE user_id = $1 AND dormitory_id = $2`, former.ID, a.dorm)
	idA := strings.TrimSuffix(strings.TrimPrefix(img, dorm(a.dorm)+"/stock-images/"), "/thumb")
	krun(t,
		kcheck{name: "anonymous", method: http.MethodGet, path: img, want: 401},
		kcheck{name: "member of another dormitory", user: &f.outsider, method: http.MethodGet, path: img, want: 404},
		kcheck{name: "member of B, A's image under B", user: &b.member, method: http.MethodGet, path: dorm(b.dorm) + "/stock-images/" + idA + "/thumb", want: 404},
		kcheck{name: "member of A, B's image", user: &a.member, method: http.MethodGet, path: imgB, want: 404},
		kcheck{name: "former member", user: &former, method: http.MethodGet, path: img, want: 404},
		kcheck{name: "an API key with menus:write", key: writeA, method: http.MethodGet, path: img, want: 403},
		kcheck{name: "unknown variant", user: &a.member, method: http.MethodGet, path: strings.TrimSuffix(img, "thumb") + "large", want: 404},
		kcheck{name: "path traversal", user: &a.member, method: http.MethodGet, path: dorm(a.dorm) + "/stock-images/..%2F..%2Fjwt_secret/thumb", want: 404},
		kcheck{name: "member", user: &a.member, method: http.MethodGet, path: img, want: 200},
		kcheck{name: "member, medium", user: &a.member, method: http.MethodGet, path: strings.TrimSuffix(img, "thumb") + "medium", want: 200},
		kcheck{name: "member of B, own image", user: &b.member, method: http.MethodGet, path: imgB, want: 200},
	)
	// Photos switched off, or the source removed from the dormitory's list: not served.
	c, d := newTeam(t), newTeam(t)
	imgC := keptCopy(t, c, 7003, "Képteszt rakott")
	imgD := keptCopy(t, d, 7004, "Képteszt pörkölt")
	krun(t,
		kcheck{name: "before the switch", user: &c.member, method: http.MethodGet, path: imgC, want: 200},
		kcheck{name: "before the source change", user: &d.member, method: http.MethodGet, path: imgD, want: 200},
	)
	if res := env.Do(t, http.MethodPatch, dorm(c.dorm), c.admin.Token, map[string]any{"settings": map[string]any{"photos_enabled": false}}); res.Status != 200 {
		t.Fatalf("photos off: %d", res.Status)
	}
	if res := env.Do(t, http.MethodPatch, dorm(d.dorm), d.admin.Token, map[string]any{"settings": map[string]any{"stock_photo_sources": []string{"unsplash"}}}); res.Status != 200 {
		t.Fatalf("sources: %d %s", res.Status, res.Body)
	}
	krun(t,
		kcheck{name: "photos off", user: &c.member, method: http.MethodGet, path: imgC, want: 404},
		kcheck{name: "source removed", user: &d.member, method: http.MethodGet, path: imgD, want: 404},
	)
	// An image the dormitory no longer shows is not served.
	env.Do(t, http.MethodPut, dorm(a.dorm)+"/stock-photos", a.moderator.Token, map[string]any{"dish_name": "Képteszt leves", "mode": "none"})
	krun(t, kcheck{name: "after none", user: &a.member, method: http.MethodGet, path: img, want: 404})
}

func TestAuthz_GetStockPhotoPreview(t *testing.T) {
	f := setup(t)
	a, b := newTeam(t), newTeam(t)
	env.Unsplash.AddWikiFile(7101, stockphotostest.WikiFile{Title: "File:Előnézet.jpg", Author: "Preview Author", License: "cc0", Short: "CC0"})
	env.Unsplash.SetWikiResults("előnézet", 7101)
	res := env.Do(t, http.MethodGet, dorm(a.dorm)+"/stock-photos/search?source=wikimedia&q="+url.QueryEscape("előnézet"), a.moderator.Token, nil)
	var found struct {
		Data []struct {
			ThumbURL string `json:"thumb_url"`
		} `json:"data"`
	}
	res.Decode(t, &found)
	if res.Status != 200 || len(found.Data) != 1 {
		t.Fatalf("search: %d %s", res.Status, res.Body)
	}
	preview := found.Data[0].ThumbURL
	_, writeA := keysFor(t, a.dorm, a.admin)
	suspended := suspendedAdmin(t, a.dorm, a.admin)
	u, _ := url.Parse(preview)
	q := u.Query()
	q.Set("u", "https://evil.example/x.jpg")
	foreign := u.Path + "?" + q.Encode()
	q = u.Query()
	q.Set("e", "1")
	expired := u.Path + "?" + q.Encode()
	krun(t,
		kcheck{name: "anonymous", method: http.MethodGet, path: preview, want: 401},
		kcheck{name: "member of another dormitory", user: &f.outsider, method: http.MethodGet, path: preview, want: 404},
		kcheck{name: "moderator of B, A's link under B", user: &b.moderator, method: http.MethodGet, path: strings.Replace(preview, a.dorm.String(), b.dorm.String(), 1), want: 404},
		kcheck{name: "member", user: &a.member, method: http.MethodGet, path: preview, want: 403},
		kcheck{name: "an API key with menus:write", key: writeA, method: http.MethodGet, path: preview, want: 403},
		kcheck{name: "foreign host", user: &a.moderator, method: http.MethodGet, path: foreign, want: 404},
		kcheck{name: "changed expiry", user: &a.moderator, method: http.MethodGet, path: expired, want: 404},
		kcheck{name: "suspended admin (read only)", user: &suspended, method: http.MethodGet, path: preview, want: 200},
		kcheck{name: "moderator", user: &a.moderator, method: http.MethodGet, path: preview, want: 200},
		kcheck{name: "admin", user: &a.admin, method: http.MethodGet, path: preview, want: 200},
	)
	// Links expire after an hour (a fresh login: access tokens live shorter).
	env.Clock.Advance(2 * time.Hour)
	defer env.Clock.Advance(-2 * time.Hour)
	mod := a.moderator
	mod.Token = env.Login(t, mod.Email, mod.Password).AccessToken
	krun(t, kcheck{name: "after an hour", user: &mod, method: http.MethodGet, path: preview, want: 404})
}
