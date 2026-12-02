// SPDX-License-Identifier: AGPL-3.0-only
// Copyright (C) 2026 madarlevi

package authz

import (
	"net/http"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/madarlevi/kolikaja/apps/api/tests/testenv"
)

// User photos (docs/DECISIONS.md T-71): members of the dormitory only (other dormitories 404),
// users only (API keys 403), writes refused for suspended members.

func photoPath(d, p uuid.UUID) string { return dorm(d) + "/photos/" + p.String() }

// uploadCheck uploads data as u (or with a key) and checks the status.
func uploadCheck(t *testing.T, name string, u *testenv.User, key string, d, m uuid.UUID, data []byte, want int, code string) testenv.Response {
	t.Helper()
	token := ""
	if u != nil {
		token = u.Token
	}
	var opts []testenv.RequestOption
	if key != "" {
		opts = append(opts, testenv.WithHeader("X-API-Key", key))
	}
	res := env.Upload(t, token, d, m, data, opts...)
	if res.Status != want {
		t.Errorf("%s: upload = %d, want %d; body: %s", name, res.Status, want, res.Body)
	} else if code != "" && res.ErrorCode() != code {
		t.Errorf("%s: error code %q, want %q", name, res.ErrorCode(), code)
	}
	return res
}

func TestAuthz_CreatePhotoUpload(t *testing.T) {
	f := setup(t)
	// Own meals: photos on the shared fixture meals would change other tests' covers.
	mealA, mealB := pastMeal(t, f.dormA), pastMeal(t, f.dormB)
	img := testenv.JPEG(t, 64, 48)
	_, writeA := keysFor(t, f.dormA, f.adminA)
	uploader := env.NewUser(t)
	env.AddMember(t, f.dormA, uploader, "member")
	suspended := env.NewUser(t)
	env.AddMember(t, f.dormA, suspended, "member")
	env.Sanction(t, suspended, &f.dormA, "suspension", f.adminA)
	blocked := env.NewUser(t)
	env.AddMember(t, f.dormA, blocked, "member")
	env.Sanction(t, blocked, &f.dormA, "photo_upload_block", f.adminA)
	off := newTeam(t)
	env.Exec(t, `UPDATE dormitories SET photos_enabled = false WHERE id = $1`, off.dorm)
	_, offMeal := env.NewMenu(t, off.dorm, env.Today(), "lunch", "published")
	noUploads := newTeam(t)
	env.Exec(t, `UPDATE dormitories SET user_photo_uploads_enabled = false WHERE id = $1`, noUploads.dorm)
	_, noUploadsMeal := env.NewMenu(t, noUploads.dorm, env.Today(), "lunch", "published")
	_, future := env.NewMenu(t, f.dormA, env.Today().AddDate(0, 0, 40), "lunch", "published")

	uploadCheck(t, "anonymous", nil, "", f.dormA, mealA, img, 401, "")
	uploadCheck(t, "member of B on A's meal", &f.outsider, "", f.dormA, mealA, img, 404, "")
	uploadCheck(t, "member of A, B's meal under A", &uploader, "", f.dormA, mealB, img, 404, "")
	uploadCheck(t, "member of A, B's meal under B", &uploader, "", f.dormB, mealB, img, 404, "")
	uploadCheck(t, "member of A, draft meal", &uploader, "", f.dormA, f.draftMealA, img, 404, "")
	uploadCheck(t, "former member", &f.formerA, "", f.dormA, mealA, img, 404, "")
	uploadCheck(t, "an API key with menus:write", nil, writeA, f.dormA, mealA, img, 403, "")
	uploadCheck(t, "suspended member", &suspended, "", f.dormA, mealA, img, 403, "suspended")
	uploadCheck(t, "blocked member", &blocked, "", f.dormA, mealA, img, 403, "photo_upload_blocked")
	uploadCheck(t, "photos turned off", &off.member, "", off.dorm, offMeal, img, 403, "feature_disabled")
	uploadCheck(t, "uploads turned off", &noUploads.member, "", noUploads.dorm, noUploadsMeal, img, 403, "feature_disabled")
	uploadCheck(t, "meal not served yet", &uploader, "", f.dormA, future, img, 409, "rating_closed")
	uploadCheck(t, "not an image", &uploader, "", f.dormA, mealA, []byte("GIF89a\x01\x00\x01\x00"), 415, "unsupported_media_type")
	uploadCheck(t, "broken JPEG", &uploader, "", f.dormA, mealA, img[:100], 422, "image_rejected")
	uploadCheck(t, "too large", &uploader, "", f.dormA, mealA, make([]byte, 10<<20+1), 413, "payload_too_large")
	res := env.Do(t, http.MethodPost, meal(f.dormA, mealA)+"/photos", uploader.Token, map[string]any{"file": "x"})
	if res.Status != 415 {
		t.Errorf("JSON body: %d", res.Status)
	}
	// A forged dormitory field in the query is ignored: the photo belongs to the path's dormitory.
	body, ct := testenv.Multipart(t, "file", img)
	res = env.Do(t, http.MethodPost, meal(f.dormA, mealA)+"/photos?dormitory_id="+f.dormB.String(), uploader.Token, body, ct)
	if res.Status != 201 {
		t.Fatalf("member upload: %d %s", res.Status, res.Body)
	}
	var photo struct {
		ID     uuid.UUID `json:"id"`
		Width  int       `json:"width"`
		Review struct {
			State string `json:"state"`
		} `json:"review"`
		URLs struct {
			Thumb string `json:"thumb"`
		} `json:"urls"`
	}
	res.Decode(t, &photo)
	if photo.Review.State != "trial" || photo.Width != 64 || !strings.HasPrefix(photo.URLs.Thumb, "/api/v1/dormitories/"+f.dormA.String()+"/photos/") {
		t.Errorf("photo: %s", res.Body)
	}
	if n := env.Count(t, `SELECT count(*) FROM meal_photos WHERE id = $1 AND dormitory_id = $2 AND user_id = $3`, photo.ID, f.dormA, uploader.ID); n != 1 {
		t.Error("photo not stored in A for the uploader")
	}
	if n := env.Count(t, `SELECT count(*) FROM meal_photos WHERE dormitory_id = $1`, f.dormB); n != 0 {
		t.Error("photo stored in B")
	}
}

func TestAuthz_GetPhotoImage(t *testing.T) {
	f := setup(t)
	// Own meals: photos on the shared fixture meals would change other tests' covers.
	mealA := pastMeal(t, f.dormA)
	uploader := env.NewUser(t)
	env.AddMember(t, f.dormA, uploader, "member")
	res := env.Upload(t, uploader.Token, f.dormA, mealA, testenv.JPEG(t, 40, 30))
	if res.Status != 201 {
		t.Fatalf("upload: %d %s", res.Status, res.Body)
	}
	var photo struct {
		ID uuid.UUID `json:"id"`
	}
	res.Decode(t, &photo)
	readA, _ := keysFor(t, f.dormA, f.adminA)
	img := func(d uuid.UUID, v string) string { return photoPath(d, photo.ID) + "/images/" + v }
	krun(t,
		kcheck{name: "anonymous", method: http.MethodGet, path: img(f.dormA, "thumb"), want: 401},
		kcheck{name: "member of B", user: &f.outsider, method: http.MethodGet, path: img(f.dormA, "thumb"), want: 404},
		kcheck{name: "admin of B under B", user: &f.adminB, method: http.MethodGet, path: img(f.dormB, "thumb"), want: 404},
		kcheck{name: "member of A under B", user: &f.member2A, method: http.MethodGet, path: img(f.dormB, "thumb"), want: 404},
		kcheck{name: "former member", user: &f.formerA, method: http.MethodGet, path: img(f.dormA, "thumb"), want: 404},
		kcheck{name: "an API key with menus:read", key: readA, method: http.MethodGet, path: img(f.dormA, "thumb"), want: 403},
		kcheck{name: "unknown variant", user: &f.member2A, method: http.MethodGet, path: img(f.dormA, "original"), want: 404},
		kcheck{name: "path traversal", user: &f.member2A, method: http.MethodGet, path: img(f.dormA, "..%2F..%2Fjwt_secret"), want: 404},
	)
	for _, v := range []string{"thumb", "medium", "large"} {
		res := env.Do(t, http.MethodGet, img(f.dormA, v), f.member2A.Token, nil)
		if res.Status != 200 || res.Header.Get("Content-Type") != "image/jpeg" || !strings.HasPrefix(res.Header.Get("Cache-Control"), "private") ||
			res.Header.Get("ETag") == "" || res.Header.Get("X-Content-Type-Options") != "nosniff" || len(res.Body) < 100 {
			t.Errorf("%s: %d %v", v, res.Status, res.Header)
		}
	}
	etag := env.Do(t, http.MethodGet, img(f.dormA, "thumb"), f.member2A.Token, nil).Header.Get("ETag")
	if res := env.Do(t, http.MethodGet, img(f.dormA, "thumb"), f.member2A.Token, nil, testenv.WithHeader("If-None-Match", etag)); res.Status != 304 {
		t.Errorf("If-None-Match: %d", res.Status)
	}

	// Hidden photos (T-72): uploaded for real, so a 404 comes from the rule, not a missing file.
	upload := func(m uuid.UUID) uuid.UUID {
		res := env.Upload(t, uploader.Token, f.dormA, m, testenv.JPEG(t, 40, 30))
		if res.Status != 201 {
			t.Fatalf("upload: %d %s", res.Status, res.Body)
		}
		var p struct {
			ID uuid.UUID `json:"id"`
		}
		res.Decode(t, &p)
		return p.ID
	}
	declined, removed := upload(mealA), upload(mealA)
	draftMeal := pastMeal(t, f.dormA)
	draft := upload(draftMeal)
	env.Exec(t, `UPDATE meal_photos SET review_state = 'declined', decided_at = now() WHERE id = $1`, declined)
	env.Exec(t, `UPDATE meal_photos SET status = 'removed', deleted_at = now(), deleted_by = $2, deletion_reason = 'author' WHERE id = $1`, removed, uploader.ID)
	env.Exec(t, `UPDATE menus SET status = 'draft', published_at = NULL WHERE id = (SELECT menu_id FROM meals WHERE id = $1)`, draftMeal)
	of := func(id uuid.UUID) string { return photoPath(f.dormA, id) + "/images/thumb" }
	krun(t,
		kcheck{name: "other member, declined photo", user: &f.member2A, method: http.MethodGet, path: of(declined), want: 404},
		kcheck{name: "uploader, declined photo", user: &uploader, method: http.MethodGet, path: of(declined), want: 200},
		kcheck{name: "moderator, declined photo", user: &f.moderatorA, method: http.MethodGet, path: of(declined), want: 200},
		kcheck{name: "other member, removed photo", user: &f.member2A, method: http.MethodGet, path: of(removed), want: 404},
		kcheck{name: "uploader, removed photo", user: &uploader, method: http.MethodGet, path: of(removed), want: 404},
		kcheck{name: "member, photo of a draft menu", user: &f.member2A, method: http.MethodGet, path: of(draft), want: 404},
		kcheck{name: "moderator, photo of a draft menu", user: &f.moderatorA, method: http.MethodGet, path: of(draft), want: 200},
	)
}

func TestAuthz_ListMealPhotos(t *testing.T) {
	f := setup(t)
	// Own meals: photos on the shared fixture meals would change other tests' covers.
	mealA, mealB := pastMeal(t, f.dormA), pastMeal(t, f.dormB)
	now := env.Clock.Now()
	mine := env.InsertPhoto(t, f.dormA, mealA, f.memberA, "trial", now)
	declined := env.InsertPhoto(t, f.dormA, mealA, f.member2A, "declined", now)
	other := env.InsertPhoto(t, f.dormB, mealB, f.outsider, "approved", now)
	draft := env.InsertPhoto(t, f.dormA, f.draftMealA, f.moderatorA, "trial", now)
	readA, _ := keysFor(t, f.dormA, f.adminA)
	list := func(d, m uuid.UUID) string { return meal(d, m) + "/photos" }
	res := krun(t,
		kcheck{name: "anonymous", method: http.MethodGet, path: list(f.dormA, mealA), want: 401},
		kcheck{name: "member of B", user: &f.outsider, method: http.MethodGet, path: list(f.dormA, mealA), want: 404},
		kcheck{name: "member of A, B's meal under A", user: &f.memberA, method: http.MethodGet, path: list(f.dormA, mealB), want: 404},
		kcheck{name: "member of A, draft meal", user: &f.memberA, method: http.MethodGet, path: list(f.dormA, f.draftMealA), want: 404},
		kcheck{name: "an API key", key: readA, method: http.MethodGet, path: list(f.dormA, mealA), want: 403},
		kcheck{name: "member", user: &f.memberA, method: http.MethodGet, path: list(f.dormA, mealA), want: 200},
		kcheck{name: "moderator", user: &f.moderatorA, method: http.MethodGet, path: list(f.dormA, mealA), want: 200},
		kcheck{name: "moderator, draft meal", user: &f.moderatorA, method: http.MethodGet, path: list(f.dormA, f.draftMealA), want: 200},
		kcheck{name: "bad cursor", user: &f.memberA, method: http.MethodGet, path: list(f.dormA, mealA) + "?cursor=x", want: 400},
	)
	member, moderator := string(res[5].Body), string(res[6].Body)
	if !strings.Contains(member, mine.String()) || strings.Contains(member, declined.String()) || strings.Contains(member, other.String()) {
		t.Errorf("member sees: %s", member)
	}
	if !strings.Contains(moderator, declined.String()) || strings.Contains(moderator, draft.String()) {
		t.Errorf("moderator sees: %s", moderator)
	}
}

func TestAuthz_ListDormitoryPhotos(t *testing.T) {
	f := setup(t)
	// Own meals: photos on the shared fixture meals would change other tests' covers.
	mealA, mealB := pastMeal(t, f.dormA), pastMeal(t, f.dormB)
	now := env.Clock.Now()
	a := env.InsertPhoto(t, f.dormA, mealA, f.memberA, "approved", now)
	b := env.InsertPhoto(t, f.dormB, mealB, f.outsider, "approved", now)
	draft := env.InsertPhoto(t, f.dormA, f.draftMealA, f.moderatorA, "approved", now)
	res := run(t,
		check{name: "anonymous", method: http.MethodGet, path: dorm(f.dormA) + "/photos", want: 401},
		check{name: "member of B", user: &f.outsider, method: http.MethodGet, path: dorm(f.dormA) + "/photos", want: 404},
		check{name: "former member", user: &f.formerA, method: http.MethodGet, path: dorm(f.dormA) + "/photos", want: 404},
		check{name: "member", user: &f.member2A, method: http.MethodGet, path: dorm(f.dormA) + "/photos?limit=100", want: 200},
		check{name: "limit too large", user: &f.member2A, method: http.MethodGet, path: dorm(f.dormA) + "/photos?limit=101", want: 400},
	)
	body := string(res[3].Body)
	if !strings.Contains(body, a.String()) || strings.Contains(body, b.String()) || strings.Contains(body, draft.String()) {
		t.Errorf("member sees: %s", body)
	}
}

func TestAuthz_GetPhoto(t *testing.T) {
	f := setup(t)
	// Own meals: photos on the shared fixture meals would change other tests' covers.
	mealA, mealB := pastMeal(t, f.dormA), pastMeal(t, f.dormB)
	now := env.Clock.Now()
	a := env.InsertPhoto(t, f.dormA, mealA, f.memberA, "approved", now)
	b := env.InsertPhoto(t, f.dormB, mealB, f.outsider, "approved", now)
	declined := env.InsertPhoto(t, f.dormA, mealA, f.memberA, "declined", now)
	res := run(t,
		check{name: "anonymous", method: http.MethodGet, path: photoPath(f.dormA, a), want: 401},
		check{name: "member of B", user: &f.outsider, method: http.MethodGet, path: photoPath(f.dormA, a), want: 404},
		check{name: "member of A, B's photo under A", user: &f.member2A, method: http.MethodGet, path: photoPath(f.dormA, b), want: 404},
		check{name: "member of A, B's photo under B", user: &f.member2A, method: http.MethodGet, path: photoPath(f.dormB, b), want: 404},
		check{name: "other member, declined photo", user: &f.member2A, method: http.MethodGet, path: photoPath(f.dormA, declined), want: 404},
		check{name: "uploader, declined photo", user: &f.memberA, method: http.MethodGet, path: photoPath(f.dormA, declined), want: 200},
		check{name: "member", user: &f.member2A, method: http.MethodGet, path: photoPath(f.dormA, a), want: 200},
		check{name: "uploader", user: &f.memberA, method: http.MethodGet, path: photoPath(f.dormA, a), want: 200},
	)
	if !strings.Contains(string(res[6].Body), `"can_delete":false,"can_report":true`) ||
		!strings.Contains(string(res[7].Body), `"can_delete":true,"can_report":false`) {
		t.Errorf("permissions: %s / %s", res[6].Body, res[7].Body)
	}
}

func TestAuthz_DeletePhoto(t *testing.T) {
	f := setup(t)
	// Own meals: photos on the shared fixture meals would change other tests' covers.
	mealA, mealB := pastMeal(t, f.dormA), pastMeal(t, f.dormB)
	now := env.Clock.Now()
	own := env.InsertPhoto(t, f.dormA, mealA, f.memberA, "approved", now)
	other := env.InsertPhoto(t, f.dormA, mealA, f.member2A, "approved", now)
	b := env.InsertPhoto(t, f.dormB, mealB, f.outsider, "approved", now)
	suspended := suspendedAdmin(t, f.dormA, f.adminA)
	run(t,
		check{name: "anonymous", method: http.MethodDelete, path: photoPath(f.dormA, own), want: 401},
		check{name: "member of B", user: &f.outsider, method: http.MethodDelete, path: photoPath(f.dormA, own), want: 404},
		check{name: "admin of B on A's photo under B", user: &f.adminB, method: http.MethodDelete, path: photoPath(f.dormB, own), want: 404},
		check{name: "moderator of A, B's photo under A", user: &f.moderatorA, method: http.MethodDelete, path: photoPath(f.dormA, b), want: 404},
		check{name: "other member", user: &f.memberA, method: http.MethodDelete, path: photoPath(f.dormA, other), want: 403},
		check{name: "suspended admin", user: &suspended, method: http.MethodDelete, path: photoPath(f.dormA, other), want: 403, code: "suspended"},
		check{name: "uploader", user: &f.memberA, method: http.MethodDelete, path: photoPath(f.dormA, own), want: 204},
		check{name: "deleted again", user: &f.memberA, method: http.MethodDelete, path: photoPath(f.dormA, own), want: 404},
		check{name: "moderator removes", user: &f.moderatorA, method: http.MethodDelete, path: photoPath(f.dormA, other), want: 204},
	)
	if n := env.Count(t, `SELECT count(*) FROM meal_photos WHERE id = $1 AND deletion_reason = 'author'`, own); n != 1 {
		t.Error("author deletion not recorded")
	}
	if n := env.Count(t, `SELECT count(*) FROM meal_photos WHERE id = $1 AND deletion_reason = 'moderator' AND deleted_by = $2`, other, f.moderatorA.ID); n != 1 {
		t.Error("moderator removal not recorded")
	}
	if n := env.Count(t, `SELECT count(*) FROM audit_logs WHERE action = 'photo.removed' AND target_id = $1 AND dormitory_id = $2`, other, f.dormA); n != 1 {
		t.Error("removal not audited")
	}
	if n := env.Count(t, `SELECT count(*) FROM notifications WHERE user_id = $1 AND kind = 'moderation.content_removed' AND payload->>'photo_id' = $2`, f.member2A.ID, other.String()); n != 1 {
		t.Error("uploader not notified")
	}
	if n := env.Count(t, `SELECT count(*) FROM meal_photos WHERE id = $1 AND status = 'ready'`, b); n != 1 {
		t.Error("B's photo changed")
	}

	// Rank (T-72): moderators remove photos only of members ranked below them; the uploader's
	// latest role counts, so a moderator who left is still a moderator.
	m := newTeam(t)
	mod2, formerMod := env.NewUser(t), env.NewUser(t)
	env.AddMember(t, m.dorm, mod2, "moderator")
	env.AddMember(t, m.dorm, formerMod, "moderator")
	mealM := pastMeal(t, m.dorm)
	ofMod := env.InsertPhoto(t, m.dorm, mealM, mod2, "approved", now)
	ofAdmin := env.InsertPhoto(t, m.dorm, mealM, m.admin, "approved", now)
	ofFormer := env.InsertPhoto(t, m.dorm, mealM, formerMod, "approved", now)
	ofMod2 := env.InsertPhoto(t, m.dorm, mealM, mod2, "approved", now)
	env.Exec(t, `UPDATE dormitory_members SET left_at = now(), leave_reason = 'left' WHERE dormitory_id = $1 AND user_id = $2`, m.dorm, formerMod.ID)
	run(t,
		check{name: "moderator on a moderator's photo", user: &m.moderator, method: http.MethodDelete, path: photoPath(m.dorm, ofMod), want: 403},
		check{name: "moderator on the administrator's photo", user: &m.moderator, method: http.MethodDelete, path: photoPath(m.dorm, ofAdmin), want: 403},
		check{name: "moderator on a former moderator's photo", user: &m.moderator, method: http.MethodDelete, path: photoPath(m.dorm, ofFormer), want: 403},
		check{name: "administrator on a moderator's photo", user: &m.admin, method: http.MethodDelete, path: photoPath(m.dorm, ofMod2), want: 204},
	)
	if n := env.Count(t, `SELECT count(*) FROM meal_photos WHERE id = ANY($1) AND status = 'ready'`, []uuid.UUID{ofMod, ofAdmin, ofFormer}); n != 3 {
		t.Errorf("%d of the protected photos are still there, want 3", n)
	}
}

func TestAuthz_VotePhoto(t *testing.T) {
	f := setup(t)
	// Own meals: photos on the shared fixture meals would change other tests' covers.
	mealA, mealB := pastMeal(t, f.dormA), pastMeal(t, f.dormB)
	now := env.Clock.Now()
	p := env.InsertPhoto(t, f.dormA, mealA, f.memberA, "trial", now)
	b := env.InsertPhoto(t, f.dormB, mealB, f.outsider, "trial", now)
	declined := env.InsertPhoto(t, f.dormA, mealA, f.memberA, "declined", now)
	_, writeA := keysFor(t, f.dormA, f.adminA)
	suspended := env.NewUser(t)
	env.AddMember(t, f.dormA, suspended, "member")
	env.Sanction(t, suspended, &f.dormA, "suspension", f.adminA)
	like := map[string]any{"value": "like"}
	vote := func(d, id uuid.UUID) string { return photoPath(d, id) + "/my-vote" }
	res := krun(t,
		kcheck{name: "anonymous", method: http.MethodPut, path: vote(f.dormA, p), body: like, want: 401},
		kcheck{name: "member of B", user: &f.outsider, method: http.MethodPut, path: vote(f.dormA, p), body: like, want: 404},
		kcheck{name: "member of A, B's photo under A", user: &f.member2A, method: http.MethodPut, path: vote(f.dormA, b), body: like, want: 404},
		kcheck{name: "member of A, A's photo under B", user: &f.member2A, method: http.MethodPut, path: vote(f.dormB, p), body: like, want: 404},
		kcheck{name: "another member's declined photo", user: &f.member2A, method: http.MethodPut, path: vote(f.dormA, declined), body: like, want: 404},
		kcheck{name: "an API key", key: writeA, method: http.MethodPut, path: vote(f.dormA, p), body: like, want: 403},
		kcheck{name: "suspended member", user: &suspended, method: http.MethodPut, path: vote(f.dormA, p), body: like, want: 403, code: "suspended"},
		kcheck{name: "own photo", user: &f.memberA, method: http.MethodPut, path: vote(f.dormA, p), body: like, want: 403},
		kcheck{name: "invalid value", user: &f.member2A, method: http.MethodPut, path: vote(f.dormA, p), body: map[string]any{"value": "love"}, want: 422},
		kcheck{name: "forged user_id", user: &f.member2A, method: http.MethodPut, path: vote(f.dormA, p), body: map[string]any{"value": "like", "user_id": f.memberA.ID.String()}, want: 400},
		kcheck{name: "member likes", user: &f.member2A, method: http.MethodPut, path: vote(f.dormA, p), body: like, want: 200},
		kcheck{name: "member changes", user: &f.member2A, method: http.MethodPut, path: vote(f.dormA, p), body: map[string]any{"value": "dislike"}, want: 200},
		kcheck{name: "moderator likes", user: &f.moderatorA, method: http.MethodPut, path: vote(f.dormA, p), body: like, want: 200},
	)
	if !strings.Contains(string(res[12].Body), `"likes":1,"dislikes":1,"my_vote":"like"`) {
		t.Errorf("review: %s", res[12].Body)
	}
	if n := env.Count(t, `SELECT count(*) FROM photo_votes WHERE photo_id = $1`, b); n != 0 {
		t.Error("vote on B's photo")
	}
}

func TestAuthz_DeletePhotoVote(t *testing.T) {
	f := setup(t)
	// Own meals: photos on the shared fixture meals would change other tests' covers.
	mealA, mealB := pastMeal(t, f.dormA), pastMeal(t, f.dormB)
	p := env.InsertPhoto(t, f.dormA, mealA, f.memberA, "trial", env.Clock.Now())
	b := env.InsertPhoto(t, f.dormB, mealB, f.outsider, "trial", env.Clock.Now())
	env.Exec(t, `INSERT INTO photo_votes (photo_id, dormitory_id, user_id, value) VALUES ($1, $2, $3, 'like')`, p, f.dormA, f.member2A.ID)
	env.Exec(t, `INSERT INTO photo_votes (photo_id, dormitory_id, user_id, value) VALUES ($1, $2, $3, 'like')`, b, f.dormB, f.adminB.ID)
	vote := func(d, id uuid.UUID) string { return photoPath(d, id) + "/my-vote" }
	run(t,
		check{name: "anonymous", method: http.MethodDelete, path: vote(f.dormA, p), want: 401},
		check{name: "member of B", user: &f.outsider, method: http.MethodDelete, path: vote(f.dormA, p), want: 404},
		check{name: "member of A, B's photo under B", user: &f.member2A, method: http.MethodDelete, path: vote(f.dormB, b), want: 404},
		check{name: "other member has no vote", user: &f.moderatorA, method: http.MethodDelete, path: vote(f.dormA, p), want: 204},
		check{name: "voter", user: &f.member2A, method: http.MethodDelete, path: vote(f.dormA, p), want: 204},
	)
	if n := env.Count(t, `SELECT count(*) FROM photo_votes WHERE photo_id = $1`, b); n != 1 {
		t.Error("B's vote deleted")
	}
	if n := env.Count(t, `SELECT likes FROM meal_photos WHERE id = $1`, p); n != 0 {
		t.Errorf("cached likes = %d", n)
	}
}
