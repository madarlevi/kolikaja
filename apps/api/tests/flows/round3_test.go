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

type commentView struct {
	ID          uuid.UUID `json:"id"`
	Body        *string   `json:"body"`
	EditedAt    *string   `json:"edited_at"`
	Permissions struct {
		CanEdit   bool `json:"can_edit"`
		CanDelete bool `json:"can_delete"`
		CanReport bool `json:"can_report"`
	} `json:"permissions"`
}

type notificationView struct {
	Kind        string `json:"kind"`
	Occurrences int    `json:"occurrences"`
	Payload     struct {
		MealID    string `json:"meal_id"`
		MealName  string `json:"meal_name"`
		CommentID string `json:"comment_id"`
	} `json:"payload"`
}

func commentNotifications(t *testing.T, u testenv.User) []notificationView {
	t.Helper()
	var page struct {
		Data []notificationView `json:"data"`
	}
	env.Do(t, http.MethodGet, v1+"/me/notifications", u.Token, nil).Decode(t, &page)
	var out []notificationView
	for _, n := range page.Data {
		if n.Kind == "comment.created" {
			out = append(out, n)
		}
	}
	return out
}

// Comments (docs/DECISIONS.md T-73): earlier commenters are notified, grouped per meal; authors
// edit within 15 minutes and delete their own; moderators remove members' comments.
func TestCommentsFlow(t *testing.T) {
	setup(t)
	admin, a, b, c := env.NewUser(t), env.NewUser(t), env.NewUser(t), env.NewUser(t)
	d := env.NewDormitory(t, admin, "private", "invite_only")
	for _, u := range []testenv.User{a, b, c} {
		env.AddMember(t, d, u, "member")
	}
	_, mealID := env.NewMenu(t, d, env.Today().AddDate(0, 0, -1), "lunch", "published")
	base := v1 + "/dormitories/" + d.String()
	list := base + "/meals/" + mealID.String() + "/comments"
	post := func(u testenv.User, body string) uuid.UUID {
		t.Helper()
		res := env.Do(t, http.MethodPost, list, u.Token, map[string]any{"body": body})
		expect(t, res, 201, "")
		var cv commentView
		res.Decode(t, &cv)
		return cv.ID
	}
	first := post(a, "Nagyon finom volt!\nKérek még.")
	if n := commentNotifications(t, a); len(n) != 0 {
		t.Fatalf("the first commenter was notified of their own comment: %+v", n)
	}
	post(b, "Szerintem is.")
	third := post(c, "Nekem sós volt.")
	na := commentNotifications(t, a)
	if len(na) != 1 || na[0].Occurrences != 2 || na[0].Payload.MealID != mealID.String() || na[0].Payload.CommentID != third.String() {
		t.Errorf("a's notifications: %+v", na)
	}
	if nb := commentNotifications(t, b); len(nb) != 1 || nb[0].Occurrences != 1 {
		t.Errorf("b's notifications: %+v", nb)
	}
	if nc := commentNotifications(t, c); len(nc) != 0 {
		t.Errorf("the author was notified: %+v", nc)
	}
	if n := commentNotifications(t, admin); len(n) != 0 {
		t.Errorf("a member who did not comment was notified: %+v", n)
	}

	var page struct {
		Data []commentView `json:"data"`
	}
	env.Do(t, http.MethodGet, list, b.Token, nil).Decode(t, &page)
	if len(page.Data) != 3 {
		t.Fatalf("list: %+v", page.Data)
	}
	var fromA *commentView
	for i := range page.Data {
		if page.Data[i].ID == first {
			fromA = &page.Data[i]
		}
	}
	if fromA == nil || fromA.Body == nil || *fromA.Body != "Nagyon finom volt!\nKérek még." ||
		fromA.Permissions.CanEdit || fromA.Permissions.CanDelete || !fromA.Permissions.CanReport {
		t.Errorf("b sees a's comment as %+v", fromA)
	}

	res := env.Do(t, http.MethodPatch, base+"/comments/"+first.String(), a.Token, map[string]any{"body": "Javítva: finom volt."})
	expect(t, res, 200, "")
	var edited commentView
	res.Decode(t, &edited)
	if edited.EditedAt == nil || edited.Body == nil || *edited.Body != "Javítva: finom volt." || !edited.Permissions.CanEdit {
		t.Errorf("edited: %s", res.Body)
	}
	expect(t, env.Do(t, http.MethodPatch, base+"/comments/"+first.String(), a.Token, map[string]any{"body": strings.Repeat("x", 2001)}), 422, "validation_failed")

	expect(t, env.Do(t, http.MethodDelete, base+"/comments/"+third.String(), admin.Token, nil), 204, "")
	expect(t, env.Do(t, http.MethodDelete, base+"/comments/"+first.String(), a.Token, nil), 204, "")
	expect(t, env.Do(t, http.MethodDelete, base+"/comments/"+first.String(), a.Token, nil), 404, "")
	var detail struct {
		CommentCount int `json:"comment_count"`
	}
	env.Do(t, http.MethodGet, base+"/meals/"+mealID.String(), b.Token, nil).Decode(t, &detail)
	if detail.CommentCount != 1 {
		t.Errorf("comment_count after two deletions: %d", detail.CommentCount)
	}
	var removed []notificationView
	var all struct {
		Data []notificationView `json:"data"`
	}
	env.Do(t, http.MethodGet, v1+"/me/notifications", c.Token, nil).Decode(t, &all)
	for _, n := range all.Data {
		if n.Kind == "moderation.content_removed" {
			removed = append(removed, n)
		}
	}
	if len(removed) != 1 {
		t.Errorf("c was not told about the removal: %+v", all.Data)
	}

	// Comments off: the list is empty and new comments are refused.
	expect(t, env.Do(t, http.MethodPatch, base, admin.Token, map[string]any{"settings": map[string]any{"comments_enabled": false}}), 200, "")
	env.Do(t, http.MethodGet, list, b.Token, nil).Decode(t, &page)
	if len(page.Data) != 0 {
		t.Errorf("comments listed while off: %+v", page.Data)
	}
	expect(t, env.Do(t, http.MethodPost, list, b.Token, map[string]any{"body": "x"}), 403, "feature_disabled")
}

type coverView struct {
	CoverMode  string `json:"cover_mode"`
	CoverPhoto *struct {
		ID uuid.UUID `json:"id"`
	} `json:"cover_photo"`
}

// A moderator pins a cover photo (docs/DECISIONS.md T-73); a pinned photo that is removed falls
// back to the automatic cover.
func TestCoverPin(t *testing.T) {
	setup(t)
	admin, mod, a, b := env.NewUser(t), env.NewUser(t), env.NewUser(t), env.NewUser(t)
	d := env.NewDormitory(t, admin, "private", "invite_only")
	env.AddMember(t, d, mod, "moderator")
	env.AddMember(t, d, a, "member")
	env.AddMember(t, d, b, "member")
	_, mealID := env.NewMenu(t, d, env.Today().AddDate(0, 0, -1), "lunch", "published")
	now := env.Clock.Now()
	first := env.InsertPhoto(t, d, mealID, a, "approved", now)
	second := env.InsertPhoto(t, d, mealID, b, "approved", now.Add(-1))
	path := v1 + "/dormitories/" + d.String() + "/meals/" + mealID.String()
	view := func() coverView {
		t.Helper()
		var v coverView
		env.Do(t, http.MethodGet, path, a.Token, nil).Decode(t, &v)
		return v
	}
	auto := view()
	if auto.CoverMode != "auto" || auto.CoverPhoto == nil {
		t.Fatalf("automatic cover: %+v", auto)
	}
	pinned := first
	if auto.CoverPhoto.ID == first {
		pinned = second
	}
	expect(t, env.Do(t, http.MethodPut, path+"/cover", mod.Token, map[string]any{"mode": "photo", "photo_id": pinned.String()}), 200, "")
	if v := view(); v.CoverMode != "photo" || v.CoverPhoto == nil || v.CoverPhoto.ID != pinned {
		t.Errorf("pinned: %+v", v)
	}
	if n := env.Count(t, `SELECT count(*) FROM audit_logs WHERE action = 'meal.cover_updated' AND dormitory_id = $1`, d); n != 1 {
		t.Errorf("audit rows: %d", n)
	}
	// The week view shows the same cover.
	res := env.Do(t, http.MethodGet, v1+"/dormitories/"+d.String()+"/menus/week?date="+env.Today().AddDate(0, 0, -1).Format("2006-01-02"), a.Token, nil)
	if res.Status != 200 || !strings.Contains(string(res.Body), `"cover_mode":"photo"`) || !strings.Contains(string(res.Body), pinned.String()) {
		t.Errorf("week: %d %s", res.Status, res.Body)
	}
	// The pinned photo's author removes it: the automatic cover is shown again.
	uploader := a
	if pinned == second {
		uploader = b
	}
	expect(t, env.Do(t, http.MethodDelete, v1+"/dormitories/"+d.String()+"/photos/"+pinned.String(), uploader.Token, nil), 204, "")
	if v := view(); v.CoverMode != "auto" || v.CoverPhoto == nil || v.CoverPhoto.ID == pinned {
		t.Errorf("after removing the pinned photo: %+v", v)
	}
	expect(t, env.Do(t, http.MethodPut, path+"/cover", mod.Token, map[string]any{"mode": "none"}), 200, "")
	if v := view(); v.CoverMode != "none" || v.CoverPhoto != nil {
		t.Errorf("none: %+v", v)
	}
	expect(t, env.Do(t, http.MethodPut, path+"/cover", mod.Token, map[string]any{"mode": "auto", "photo_id": first.String()}), 422, "validation_failed")
	expect(t, env.Do(t, http.MethodPut, path+"/cover", mod.Token, map[string]any{"mode": "auto"}), 200, "")
	if v := view(); v.CoverMode != "auto" || v.CoverPhoto == nil {
		t.Errorf("auto: %+v", v)
	}
	// Photos off hide every cover.
	expect(t, env.Do(t, http.MethodPatch, v1+"/dormitories/"+d.String(), admin.Token, map[string]any{"settings": map[string]any{"photos_enabled": false}}), 200, "")
	if v := view(); v.CoverPhoto != nil {
		t.Errorf("cover with photos off: %+v", v)
	}
}

// Uploads off keeps existing photos visible but refuses new ones; the settings round-trip.
func TestUploadsSwitch(t *testing.T) {
	setup(t)
	admin, a := env.NewUser(t), env.NewUser(t)
	d := env.NewDormitory(t, admin, "private", "invite_only")
	env.AddMember(t, d, a, "member")
	base := v1 + "/dormitories/" + d.String()
	res := env.Do(t, http.MethodPatch, base, admin.Token, map[string]any{"settings": map[string]any{"user_photo_uploads_enabled": false}})
	expect(t, res, 200, "")
	if !strings.Contains(string(res.Body), `"user_photo_uploads_enabled":false`) || !strings.Contains(string(res.Body), `"stock_photo_sources":[]`) {
		t.Errorf("settings: %s", res.Body)
	}
	_, mealID := env.NewMenu(t, d, env.Today().AddDate(0, 0, -1), "lunch", "published")
	photo := env.InsertPhoto(t, d, mealID, a, "approved", env.Clock.Now())
	body, ct := testenv.Multipart(t, "file", testenv.JPEG(t, 64, 48))
	expect(t, env.Do(t, http.MethodPost, base+"/meals/"+mealID.String()+"/photos", a.Token, body, ct), 403, "feature_disabled")
	res = env.Do(t, http.MethodGet, base+"/meals/"+mealID.String()+"/photos", a.Token, nil)
	if res.Status != 200 || !strings.Contains(string(res.Body), photo.String()) {
		t.Errorf("existing photos hidden: %d %s", res.Status, res.Body)
	}
}
