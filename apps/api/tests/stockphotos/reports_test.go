// SPDX-License-Identifier: AGPL-3.0-only
// Copyright (C) 2026 madarlevi

package stockphotos_test

import (
	"net/http"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/madarlevi/kolikaja/apps/api/tests/testenv"
)

// Internet photos and user photos together (docs/DECISIONS.md T-71): a user photo wins over the
// internet photo, and a report on the internet photo lets a moderator turn it off for the dish.

func mealID(t *testing.T, d uuid.UUID, name string) uuid.UUID {
	t.Helper()
	var id uuid.UUID
	if err := env.Pool.QueryRow(t.Context(), `SELECT id FROM meals WHERE dormitory_id = $1 AND name = $2`, d, name).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}

func TestUserPhotoWinsOverInternetPhoto(t *testing.T) {
	k := newKitchen(t, "Lecsó")
	env.Unsplash.AddPhoto("lecso1", "Béla Nagy")
	env.Unsplash.SetResults("Lecsó", "lecso1")
	k.photos(t)
	work(t)
	if k.photos(t)["Lecsó"] == nil {
		t.Fatal("no internet photo")
	}
	env.InsertPhoto(t, k.dorm, mealID(t, k.dorm, "Lecsó"), k.moderator, "approved", env.Clock.Now())
	res := env.Do(t, http.MethodGet, dorm(k.dorm)+"/menus/today", k.member.Token, nil)
	if res.Status != 200 || !strings.Contains(string(res.Body), `"stock_photo":null`) || strings.Contains(string(res.Body), `"cover_photo":null`) {
		t.Errorf("user photo does not win: %s", res.Body)
	}
}

func TestReportedInternetPhotoTurnedOff(t *testing.T) {
	k := newKitchen(t, "Tökfőzelék")
	env.Unsplash.AddPhoto("tok1", "Cecília Tóth")
	env.Unsplash.SetResults("Tökfőzelék", "tok1")
	k.photos(t)
	work(t)
	if k.photos(t)["Tökfőzelék"] == nil {
		t.Fatal("no internet photo")
	}
	meal := mealID(t, k.dorm, "Tökfőzelék")
	res := env.Do(t, http.MethodPost, dorm(k.dorm)+"/reports", k.member.Token,
		map[string]any{"target_type": "stock_photo", "target_id": meal.String(), "reason": "not_suitable", "details": "Ez nem tökfőzelék."})
	if res.Status != 201 {
		t.Fatalf("report: %d %s", res.Status, res.Body)
	}
	var receipt struct {
		ID         uuid.UUID `json:"id"`
		TargetType string    `json:"target_type"`
		TargetID   uuid.UUID `json:"target_id"`
	}
	res.Decode(t, &receipt)
	if receipt.TargetType != "stock_photo" || receipt.TargetID != meal {
		t.Errorf("receipt: %s", res.Body)
	}
	for _, u := range []testenv.User{k.moderator, k.admin} {
		if n := env.Count(t, `SELECT count(*) FROM notifications WHERE user_id = $1 AND kind = 'moderation.report_created'`, u.ID); n != 1 {
			t.Errorf("moderator notified %d times", n)
		}
	}
	res = env.Do(t, http.MethodGet, dorm(k.dorm)+"/reports/"+receipt.ID.String(), k.moderator.Token, nil)
	if res.Status != 200 || !strings.Contains(string(res.Body), `"subject_user":null`) || !strings.Contains(string(res.Body), "unsplash.com") {
		t.Errorf("report: %d %s", res.Status, res.Body)
	}
	// A sanction needs a subject: internet photos have none.
	res = env.Do(t, http.MethodPost, dorm(k.dorm)+"/reports/"+receipt.ID.String()+"/resolve", k.moderator.Token,
		map[string]any{"resolution": "user_sanctioned", "sanction": map[string]any{"kind": "suspension", "reason": "x"}})
	if res.Status != 422 {
		t.Errorf("sanction on an internet photo report: %d %s", res.Status, res.Body)
	}
	res = env.Do(t, http.MethodPost, dorm(k.dorm)+"/reports/"+receipt.ID.String()+"/resolve", k.moderator.Token, map[string]any{"resolution": "content_removed"})
	if res.Status != 200 {
		t.Fatalf("resolve: %d %s", res.Status, res.Body)
	}
	if s := status(t, k.dorm, "tökfőzelék"); s != "none" {
		t.Errorf("dictionary entry %s, want none", s)
	}
	if n := env.Count(t, `SELECT count(*) FROM stock_photos WHERE dormitory_id = $1 AND chosen_by = $2`, k.dorm, k.moderator.ID); n != 1 {
		t.Error("the decision is not the moderator's (sticky)")
	}
	if k.photos(t)["Tökfőzelék"] != nil {
		t.Error("the reported internet photo is still shown")
	}
	work(t)
	if k.photos(t)["Tökfőzelék"] != nil {
		t.Error("the worker brought the photo back")
	}
}
