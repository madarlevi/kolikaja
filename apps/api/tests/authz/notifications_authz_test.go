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

// Notifications are the caller's own (users only). Dormitory notifications are listed only while
// the user is an active member of that dormitory.

// notify inserts an unread notification and returns its ID.
func notify(t *testing.T, u testenv.User, d *uuid.UUID, kind string) uuid.UUID {
	t.Helper()
	id := uuid.Must(uuid.NewV7())
	env.Exec(t, `INSERT INTO notifications (id, user_id, dormitory_id, kind, payload) VALUES ($1, $2, $3, $4, '{"photo_id": "x"}')`, id, u.ID, d, kind)
	return id
}

func TestAuthz_ListNotifications(t *testing.T) {
	f := setup(t)
	u, other := env.NewUser(t), env.NewUser(t)
	env.AddMember(t, f.dormA, u, "member")
	inA := notify(t, u, &f.dormA, "photo.approved")
	inB := notify(t, u, &f.dormB, "photo.approved") // not a member of B (any more)
	account := notify(t, u, nil, "moderation.sanction_applied")
	others := notify(t, other, nil, "moderation.sanction_applied")
	readKey, _ := keysFor(t, f.dormA, f.adminA)
	res := krun(t,
		kcheck{name: "anonymous", method: http.MethodGet, path: v1 + "/me/notifications", want: 401},
		kcheck{name: "an API key", key: readKey, method: http.MethodGet, path: v1 + "/me/notifications", want: 403},
		kcheck{name: "bad flag", user: &u, method: http.MethodGet, path: v1 + "/me/notifications?unread_only=yes", want: 400},
		kcheck{name: "user", user: &u, method: http.MethodGet, path: v1 + "/me/notifications?user_id=" + other.ID.String(), want: 200},
		kcheck{name: "paged", user: &u, method: http.MethodGet, path: v1 + "/me/notifications?limit=1&unread_only=true", want: 200},
	)
	body := string(res[3].Body)
	if !strings.Contains(body, inA.String()) || !strings.Contains(body, account.String()) || strings.Contains(body, inB.String()) || strings.Contains(body, others.String()) {
		t.Errorf("list: %s", body)
	}
	type page struct {
		Data []struct {
			ID uuid.UUID `json:"id"`
		} `json:"data"`
		NextCursor *string `json:"next_cursor"`
	}
	var first, second page
	res[4].Decode(t, &first)
	if len(first.Data) != 1 || first.NextCursor == nil {
		t.Fatalf("page: %s", res[4].Body)
	}
	next := env.Do(t, http.MethodGet, v1+"/me/notifications?limit=1&unread_only=true&cursor="+*first.NextCursor, u.Token, nil)
	next.Decode(t, &second)
	if next.Status != 200 || len(second.Data) != 1 || second.Data[0].ID == first.Data[0].ID {
		t.Errorf("next page: %d %s", next.Status, next.Body)
	}
}

func TestAuthz_GetUnreadNotificationCount(t *testing.T) {
	f := setup(t)
	u := env.NewUser(t)
	env.AddMember(t, f.dormA, u, "member")
	notify(t, u, &f.dormA, "photo.declined")
	notify(t, u, &f.dormB, "photo.declined")
	notify(t, u, nil, "moderation.sanction_lifted")
	readKey, _ := keysFor(t, f.dormA, f.adminA)
	res := krun(t,
		kcheck{name: "anonymous", method: http.MethodGet, path: v1 + "/me/notifications/unread-count", want: 401},
		kcheck{name: "an API key", key: readKey, method: http.MethodGet, path: v1 + "/me/notifications/unread-count", want: 403},
		kcheck{name: "user", user: &u, method: http.MethodGet, path: v1 + "/me/notifications/unread-count", want: 200},
	)
	if strings.TrimSpace(string(res[2].Body)) != `{"count":2}` {
		t.Errorf("count: %s", res[2].Body)
	}
}

func TestAuthz_MarkNotificationRead(t *testing.T) {
	f := setup(t)
	u, other := env.NewUser(t), env.NewUser(t)
	env.AddMember(t, f.dormA, u, "member")
	mine := notify(t, u, &f.dormA, "photo.approved")
	hidden := notify(t, u, &f.dormB, "photo.approved")
	others := notify(t, other, nil, "photo.approved")
	_, writeKey := keysFor(t, f.dormA, f.adminA)
	read := func(id uuid.UUID) string { return v1 + "/me/notifications/" + id.String() + "/read" }
	krun(t,
		kcheck{name: "anonymous", method: http.MethodPost, path: read(mine), want: 401},
		kcheck{name: "an API key", key: writeKey, method: http.MethodPost, path: read(mine), want: 403},
		kcheck{name: "another user's notification", user: &u, method: http.MethodPost, path: read(others), want: 404},
		kcheck{name: "notification of a dormitory the user is not in", user: &u, method: http.MethodPost, path: read(hidden), want: 404},
		kcheck{name: "malformed ID", user: &u, method: http.MethodPost, path: v1 + "/me/notifications/x/read", want: 404},
		kcheck{name: "own", user: &u, method: http.MethodPost, path: read(mine), want: 204},
		kcheck{name: "own again", user: &u, method: http.MethodPost, path: read(mine), want: 204},
	)
	if n := env.Count(t, `SELECT count(*) FROM notifications WHERE id = $1 AND read_at IS NULL`, others); n != 1 {
		t.Error("another user's notification was marked read")
	}
}

func TestAuthz_MarkAllNotificationsRead(t *testing.T) {
	f := setup(t)
	u, other := env.NewUser(t), env.NewUser(t)
	notify(t, u, nil, "photo.approved")
	notify(t, u, nil, "photo.declined")
	theirs := notify(t, other, nil, "photo.approved")
	_, writeKey := keysFor(t, f.dormA, f.adminA)
	krun(t,
		kcheck{name: "anonymous", method: http.MethodPost, path: v1 + "/me/notifications/read-all", want: 401},
		kcheck{name: "an API key", key: writeKey, method: http.MethodPost, path: v1 + "/me/notifications/read-all", want: 403},
		kcheck{name: "user", user: &u, method: http.MethodPost, path: v1 + "/me/notifications/read-all", want: 204},
	)
	if n := env.Count(t, `SELECT count(*) FROM notifications WHERE user_id = $1 AND read_at IS NULL`, u.ID); n != 0 {
		t.Errorf("%d unread left", n)
	}
	if n := env.Count(t, `SELECT count(*) FROM notifications WHERE id = $1 AND read_at IS NULL`, theirs); n != 1 {
		t.Error("another user's notification was marked read")
	}
}
