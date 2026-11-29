// SPDX-License-Identifier: AGPL-3.0-only
// Copyright (C) 2026 madarlevi

package authz

import (
	"net/http"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/madarlevi/kolikaja/apps/api/internal/apikeys"
	"github.com/madarlevi/kolikaja/apps/api/tests/testenv"
)

// kcheck is a check that may authenticate with an API key instead of a user.
type kcheck struct {
	name   string
	user   *testenv.User
	key    string
	method string
	path   string
	body   any
	want   int
	code   string
}

func krun(t *testing.T, checks ...kcheck) []testenv.Response {
	t.Helper()
	out := make([]testenv.Response, len(checks))
	for i, c := range checks {
		token := ""
		var opts []testenv.RequestOption
		if c.user != nil {
			token = c.user.Token
		}
		if c.key != "" {
			opts = append(opts, testenv.WithHeader("X-API-Key", c.key))
		}
		res := env.Do(t, c.method, c.path, token, c.body, opts...)
		if res.Status != c.want {
			t.Errorf("%s: %s %s = %d, want %d; body: %s", c.name, c.method, c.path, res.Status, c.want, res.Body)
		} else if c.code != "" && res.ErrorCode() != c.code {
			t.Errorf("%s: error code %q, want %q", c.name, res.ErrorCode(), c.code)
		}
		out[i] = res
	}
	return out
}

// team is a fresh private dormitory with one user per role (for tests that change members).
type team struct {
	dorm                     uuid.UUID
	admin, moderator, member testenv.User
}

func newTeam(t *testing.T) team {
	t.Helper()
	tm := team{admin: env.NewUser(t), moderator: env.NewUser(t), member: env.NewUser(t)}
	tm.dorm = env.NewDormitory(t, tm.admin, "private", "invite_only")
	env.AddMember(t, tm.dorm, tm.moderator, "moderator")
	env.AddMember(t, tm.dorm, tm.member, "member")
	return tm
}

// keysFor returns a read key and a write key of the dormitory.
func keysFor(t *testing.T, dorm uuid.UUID, admin testenv.User) (read, write string) {
	t.Helper()
	return env.NewAPIKey(t, dorm, admin, "menus:read"), env.NewAPIKey(t, dorm, admin, "menus:write")
}

// keySet holds API keys of dormitories A and B with different scopes, and an instance
// service key (no dormitory, dormitories:read only).
type keySet struct {
	read, write, stats, readB, writeB, statsB, instance string
}

func apiKeys(t *testing.T, f *fixture) keySet {
	t.Helper()
	var k keySet
	k.read, k.write = keysFor(t, f.dormA, f.adminA)
	k.readB, k.writeB = keysFor(t, f.dormB, f.adminB)
	k.stats, k.statsB = env.NewAPIKey(t, f.dormA, f.adminA, "stats:read"), env.NewAPIKey(t, f.dormB, f.adminB, "stats:read")
	key, prefix, hash, err := apikeys.Generate()
	if err != nil {
		t.Fatal(err)
	}
	now := env.Clock.Now().UTC()
	env.Exec(t, `INSERT INTO api_keys (id, dormitory_id, name, key_prefix, key_hash, scopes, created_by, created_at, expires_at)
		VALUES ($1, NULL, 'instance', $2, $3, ARRAY['dormitories:read'], $4, $5, $6)`,
		uuid.Must(uuid.NewV7()), prefix, hash, f.adminA.ID, now, now.AddDate(0, 0, 30))
	k.instance = key
	return k
}

// suspendedAdmin adds a new administrator to the dormitory and suspends them there.
func suspendedAdmin(t *testing.T, dormID uuid.UUID, by testenv.User) testenv.User {
	t.Helper()
	u := env.NewUser(t)
	env.AddMember(t, dormID, u, "admin")
	env.Sanction(t, u, &dormID, "suspension", by)
	return u
}

func keyID(t *testing.T, key string) uuid.UUID {
	t.Helper()
	var id uuid.UUID
	if err := env.Pool.QueryRow(t.Context(), `SELECT id FROM api_keys WHERE key_prefix = $1`, strings.Split(key, "_")[1]).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}

func TestAuthz_UpdateDormitory(t *testing.T) {
	f := setup(t)
	_, writeKeyA := keysFor(t, f.dormA, f.adminA)
	body := map[string]any{"description": "Frissített leírás"}
	suspended := suspendedAdmin(t, f.dormA, f.adminA)
	krun(t,
		kcheck{name: "suspended admin", user: &suspended, method: http.MethodPatch, path: dorm(f.dormA), body: body, want: 403, code: "suspended"},
		kcheck{name: "anonymous", method: http.MethodPatch, path: dorm(f.dormA), body: body, want: 401},
		kcheck{name: "member of B", user: &f.outsider, method: http.MethodPatch, path: dorm(f.dormA), body: body, want: 404},
		kcheck{name: "admin of B", user: &f.adminB, method: http.MethodPatch, path: dorm(f.dormA), body: body, want: 404},
		kcheck{name: "member", user: &f.memberA, method: http.MethodPatch, path: dorm(f.dormA), body: body, want: 403},
		kcheck{name: "moderator", user: &f.moderatorA, method: http.MethodPatch, path: dorm(f.dormA), body: body, want: 403},
		kcheck{name: "API key", key: writeKeyA, method: http.MethodPatch, path: dorm(f.dormA), body: body, want: 403},
		kcheck{name: "forged role field", user: &f.adminA, method: http.MethodPatch, path: dorm(f.dormA), body: map[string]any{"role": "admin"}, want: 400},
		kcheck{name: "empty update", user: &f.adminA, method: http.MethodPatch, path: dorm(f.dormA), body: map[string]any{}, want: 422},
		kcheck{name: "admin", user: &f.adminA, method: http.MethodPatch, path: dorm(f.dormA), body: body, want: 200},
	)
}

func TestAuthz_DeleteDormitory(t *testing.T) {
	f := setup(t)
	tm := newTeam(t)
	var slug string
	if err := env.Pool.QueryRow(t.Context(), `SELECT slug FROM dormitories WHERE id = $1`, tm.dorm).Scan(&slug); err != nil {
		t.Fatal(err)
	}
	path := dorm(tm.dorm) + "?confirm_slug=" + slug
	readKey, writeKey := keysFor(t, tm.dorm, tm.admin)
	_, code := env.NewInvitation(t, tm.dorm, tm.admin)
	suspended := suspendedAdmin(t, tm.dorm, tm.admin)
	joiner := env.NewUser(t)
	krun(t,
		kcheck{name: "anonymous", method: http.MethodDelete, path: path, want: 401},
		kcheck{name: "member of another dormitory", user: &f.memberA, method: http.MethodDelete, path: path, want: 404},
		kcheck{name: "member", user: &tm.member, method: http.MethodDelete, path: path, want: 403},
		kcheck{name: "moderator", user: &tm.moderator, method: http.MethodDelete, path: path, want: 403},
		kcheck{name: "the dormitory's write key", key: writeKey, method: http.MethodDelete, path: path, want: 403},
		kcheck{name: "suspended admin", user: &suspended, method: http.MethodDelete, path: path, want: 403, code: "suspended"},
		kcheck{name: "wrong slug", user: &tm.admin, method: http.MethodDelete, path: dorm(tm.dorm) + "?confirm_slug=x", want: 422},
		kcheck{name: "admin", user: &tm.admin, method: http.MethodDelete, path: path, want: 204},
		kcheck{name: "former member reads it", user: &tm.member, method: http.MethodGet, path: dorm(tm.dorm) + "/menus/today", want: 404},
		kcheck{name: "the dormitory's key after deletion", key: readKey, method: http.MethodGet, path: dorm(tm.dorm) + "/menus/today", want: 401},
		kcheck{name: "the dormitory's code after deletion", user: &joiner, method: http.MethodPost, path: v1 + "/invitations/redeem", body: map[string]any{"code": code}, want: 404, code: "invitation_invalid"},
	)
	if n := env.Count(t, `SELECT count(*) FROM api_keys WHERE dormitory_id = $1 AND revoked_at IS NULL`, tm.dorm); n != 0 {
		t.Errorf("%d keys of the deleted dormitory are not revoked", n)
	}
}

func TestAuthz_LeaveDormitory(t *testing.T) {
	f := setup(t)
	tm := newTeam(t)
	krun(t,
		kcheck{name: "anonymous", method: http.MethodPost, path: dorm(tm.dorm) + "/leave", want: 401},
		kcheck{name: "non-member", user: &f.memberA, method: http.MethodPost, path: dorm(tm.dorm) + "/leave", want: 404},
		kcheck{name: "last admin with members", user: &tm.admin, method: http.MethodPost, path: dorm(tm.dorm) + "/leave", want: 409, code: "last_admin"},
		kcheck{name: "member", user: &tm.member, method: http.MethodPost, path: dorm(tm.dorm) + "/leave", want: 204},
		kcheck{name: "left member reads", user: &tm.member, method: http.MethodGet, path: dorm(tm.dorm) + "/menus/today", want: 404},
		kcheck{name: "leave twice", user: &tm.member, method: http.MethodPost, path: dorm(tm.dorm) + "/leave", want: 404},
	)

	// An administrator who leaves loses their keys and invitation codes; the other
	// administrator's credentials keep working.
	second := env.NewUser(t)
	env.AddMember(t, tm.dorm, second, "admin")
	keyOfSecond, keyOfFirst := env.NewAPIKey(t, tm.dorm, second, "menus:read"), env.NewAPIKey(t, tm.dorm, tm.admin, "menus:read")
	_, codeOfSecond := env.NewInvitation(t, tm.dorm, second)
	joiner := env.NewUser(t)
	krun(t,
		kcheck{name: "second admin leaves", user: &second, method: http.MethodPost, path: dorm(tm.dorm) + "/leave", want: 204},
		kcheck{name: "the leaver's key", key: keyOfSecond, method: http.MethodGet, path: dorm(tm.dorm) + "/menus/today", want: 401},
		kcheck{name: "the leaver's code", user: &joiner, method: http.MethodPost, path: v1 + "/invitations/redeem", body: map[string]any{"code": codeOfSecond}, want: 404, code: "invitation_invalid"},
		kcheck{name: "the remaining admin's key", key: keyOfFirst, method: http.MethodGet, path: dorm(tm.dorm) + "/menus/today", want: 200},
		kcheck{name: "now the last admin again", user: &tm.admin, method: http.MethodPost, path: dorm(tm.dorm) + "/leave", want: 409, code: "last_admin"},
	)

	// Defense in depth: a key stops working when its creator is no longer an administrator,
	// even if the revocation was missed (here the membership ends directly in the database).
	third := env.NewUser(t)
	env.AddMember(t, tm.dorm, third, "admin")
	keyOfThird := env.NewAPIKey(t, tm.dorm, third, "menus:read")
	krun(t, kcheck{name: "key of an active admin", key: keyOfThird, method: http.MethodGet, path: dorm(tm.dorm) + "/menus/today", want: 200})
	env.Exec(t, `UPDATE dormitory_members SET role = 'member' WHERE dormitory_id = $1 AND user_id = $2`, tm.dorm, third.ID)
	krun(t, kcheck{name: "key of a former admin, not revoked", key: keyOfThird, method: http.MethodGet, path: dorm(tm.dorm) + "/menus/today", want: 401})

	// A suspended or deleted creator does not keep writing through a key.
	fourth, fifth := env.NewUser(t), env.NewUser(t)
	env.AddMember(t, tm.dorm, fourth, "admin")
	env.AddMember(t, tm.dorm, fifth, "admin")
	keyOfFourth, keyOfFifth := env.NewAPIKey(t, tm.dorm, fourth, "menus:read"), env.NewAPIKey(t, tm.dorm, fifth, "menus:read")
	env.Sanction(t, fourth, &tm.dorm, "suspension", tm.admin)
	env.Exec(t, `UPDATE users SET deleted_at = now(), email = NULL, password_hash = NULL, display_name = NULL WHERE id = $1`, fifth.ID)
	krun(t,
		kcheck{name: "key of a suspended admin", key: keyOfFourth, method: http.MethodGet, path: dorm(tm.dorm) + "/menus/today", want: 401},
		kcheck{name: "key of a deleted account", key: keyOfFifth, method: http.MethodGet, path: dorm(tm.dorm) + "/menus/today", want: 401},
	)
}

func TestAuthz_ListMembers(t *testing.T) {
	f := setup(t)
	res := krun(t,
		kcheck{name: "anonymous", method: http.MethodGet, path: dorm(f.dormA) + "/members", want: 401},
		kcheck{name: "member of B", user: &f.outsider, method: http.MethodGet, path: dorm(f.dormA) + "/members", want: 404},
		kcheck{name: "member", user: &f.memberA, method: http.MethodGet, path: dorm(f.dormA) + "/members", want: 403},
		kcheck{name: "moderator", user: &f.moderatorA, method: http.MethodGet, path: dorm(f.dormA) + "/members?limit=100&role=admin", want: 200},
	)
	body := string(res[3].Body)
	if strings.Contains(body, f.outsider.ID.String()) || strings.Contains(body, f.adminB.ID.String()) || !strings.Contains(body, f.adminA.ID.String()) {
		t.Errorf("member list crosses dormitories or misses the admin: %s", body)
	}
}

func TestAuthz_GetMember(t *testing.T) {
	f := setup(t)
	krun(t,
		kcheck{name: "anonymous", method: http.MethodGet, path: dorm(f.dormA) + "/members/" + f.member2A.ID.String(), want: 401},
		kcheck{name: "member of B on A", user: &f.outsider, method: http.MethodGet, path: dorm(f.dormA) + "/members/" + f.member2A.ID.String(), want: 404},
		kcheck{name: "B's member under A", user: &f.memberA, method: http.MethodGet, path: dorm(f.dormA) + "/members/" + f.outsider.ID.String(), want: 404},
		kcheck{name: "B's member under B", user: &f.memberA, method: http.MethodGet, path: dorm(f.dormB) + "/members/" + f.outsider.ID.String(), want: 404},
		kcheck{name: "former member", user: &f.memberA, method: http.MethodGet, path: dorm(f.dormA) + "/members/" + f.formerA.ID.String(), want: 404},
		kcheck{name: "member", user: &f.memberA, method: http.MethodGet, path: dorm(f.dormA) + "/members/" + f.member2A.ID.String(), want: 200},
	)
}

func TestAuthz_UpdateMember(t *testing.T) {
	f := setup(t)
	tm := newTeam(t)
	path := func(u testenv.User) string { return dorm(tm.dorm) + "/members/" + u.ID.String() }
	second, otherMod := env.NewUser(t), env.NewUser(t)
	env.AddMember(t, tm.dorm, second, "member")
	env.AddMember(t, tm.dorm, otherMod, "moderator")
	keyOfAdmin := env.NewAPIKey(t, tm.dorm, tm.admin, "menus:write")
	suspended := suspendedAdmin(t, tm.dorm, tm.admin)
	krun(t,
		kcheck{name: "suspended admin", user: &suspended, method: http.MethodPatch, path: path(tm.member), body: map[string]any{"role": "moderator"}, want: 403, code: "suspended"},
		kcheck{name: "moderator on another moderator's trusted flag", user: &tm.moderator, method: http.MethodPatch, path: path(otherMod), body: map[string]any{"is_trusted_reviewer": true}, want: 403},
		kcheck{name: "API key", key: keyOfAdmin, method: http.MethodPatch, path: path(tm.member), body: map[string]any{"is_trusted_reviewer": true}, want: 403},
		kcheck{name: "anonymous", method: http.MethodPatch, path: path(tm.member), body: map[string]any{"is_trusted_reviewer": true}, want: 401},
		kcheck{name: "admin of another dormitory", user: &f.adminA, method: http.MethodPatch, path: path(tm.member), body: map[string]any{"role": "admin"}, want: 404},
		kcheck{name: "member", user: &tm.member, method: http.MethodPatch, path: path(second), body: map[string]any{"is_trusted_reviewer": true}, want: 403},
		kcheck{name: "moderator changes a role", user: &tm.moderator, method: http.MethodPatch, path: path(tm.member), body: map[string]any{"role": "moderator"}, want: 403},
		kcheck{name: "moderator on the admin", user: &tm.moderator, method: http.MethodPatch, path: path(tm.admin), body: map[string]any{"is_trusted_reviewer": true}, want: 403},
		kcheck{name: "moderator sets trusted", user: &tm.moderator, method: http.MethodPatch, path: path(tm.member), body: map[string]any{"is_trusted_reviewer": true}, want: 200},
		kcheck{name: "self", user: &tm.admin, method: http.MethodPatch, path: path(tm.admin), body: map[string]any{"role": "member"}, want: 403},
		kcheck{name: "non-member target", user: &tm.admin, method: http.MethodPatch, path: path(f.memberA), body: map[string]any{"role": "moderator"}, want: 404},
		kcheck{name: "admin promotes", user: &tm.admin, method: http.MethodPatch, path: path(second), body: map[string]any{"role": "admin"}, want: 200},
		kcheck{name: "second admin demotes the first (equal role)", user: &second, method: http.MethodPatch, path: path(tm.admin), body: map[string]any{"role": "member"}, want: 403},
		kcheck{name: "admin changes another admin's trusted flag (equal role)", user: &second, method: http.MethodPatch, path: path(tm.admin), body: map[string]any{"is_trusted_reviewer": true}, want: 403},
		kcheck{name: "the first admin's key still works", key: keyOfAdmin, method: http.MethodGet, path: dorm(tm.dorm) + "/menus/today", want: 200},
		kcheck{name: "member changes an admin's role", user: &tm.member, method: http.MethodPatch, path: path(second), body: map[string]any{"role": "member"}, want: 403},
		kcheck{name: "admin demotes a moderator", user: &tm.admin, method: http.MethodPatch, path: path(otherMod), body: map[string]any{"role": "member"}, want: 200},
	)
	if n := env.Count(t, `SELECT count(*) FROM dormitory_members WHERE dormitory_id = $1 AND role = 'admin' AND left_at IS NULL`, tm.dorm); n != 3 {
		t.Errorf("admins = %d, want 3 (first, second, suspended)", n)
	}
}

func TestAuthz_RemoveMember(t *testing.T) {
	f := setup(t)
	tm := newTeam(t)
	extraMod, extraAdmin, victim := env.NewUser(t), env.NewUser(t), env.NewUser(t)
	env.AddMember(t, tm.dorm, extraMod, "moderator")
	env.AddMember(t, tm.dorm, extraAdmin, "admin")
	env.AddMember(t, tm.dorm, victim, "member")
	path := func(u testenv.User) string { return dorm(tm.dorm) + "/members/" + u.ID.String() }
	suspended := suspendedAdmin(t, tm.dorm, tm.admin)
	krun(t,
		kcheck{name: "suspended admin", user: &suspended, method: http.MethodDelete, path: path(victim), want: 403, code: "suspended"},
		kcheck{name: "anonymous", method: http.MethodDelete, path: path(victim), want: 401},
		kcheck{name: "admin of another dormitory", user: &f.adminA, method: http.MethodDelete, path: path(victim), want: 404},
		kcheck{name: "member", user: &tm.member, method: http.MethodDelete, path: path(victim), want: 403},
		kcheck{name: "moderator removes a moderator", user: &tm.moderator, method: http.MethodDelete, path: path(extraMod), want: 403},
		kcheck{name: "admin removes an admin", user: &tm.admin, method: http.MethodDelete, path: path(extraAdmin), want: 403},
		kcheck{name: "self", user: &tm.moderator, method: http.MethodDelete, path: path(tm.moderator), want: 403},
		kcheck{name: "moderator removes a member", user: &tm.moderator, method: http.MethodDelete, path: path(victim), want: 204},
		kcheck{name: "removed member reads", user: &victim, method: http.MethodGet, path: dorm(tm.dorm) + "/menus/today", want: 404},
		kcheck{name: "admin removes a moderator", user: &tm.admin, method: http.MethodDelete, path: path(extraMod), want: 204},
	)
}

func TestAuthz_ListInvitations(t *testing.T) {
	f := setup(t)
	env.NewInvitation(t, f.dormB, f.adminB)
	res := krun(t,
		kcheck{name: "anonymous", method: http.MethodGet, path: dorm(f.dormA) + "/invitations", want: 401},
		kcheck{name: "admin of B", user: &f.adminB, method: http.MethodGet, path: dorm(f.dormA) + "/invitations", want: 404},
		kcheck{name: "member", user: &f.memberA, method: http.MethodGet, path: dorm(f.dormA) + "/invitations", want: 403},
		kcheck{name: "moderator", user: &f.moderatorA, method: http.MethodGet, path: dorm(f.dormA) + "/invitations", want: 403},
		kcheck{name: "admin", user: &f.adminA, method: http.MethodGet, path: dorm(f.dormA) + "/invitations", want: 200},
	)
	if strings.Contains(string(res[4].Body), `"code"`) {
		t.Error("the invitation list exposes codes")
	}
}

func TestAuthz_CreateInvitation(t *testing.T) {
	f := setup(t)
	body := map[string]any{"label": "Szoba 101", "max_uses": 2}
	_, writeKeyA := keysFor(t, f.dormA, f.adminA)
	suspended := suspendedAdmin(t, f.dormA, f.adminA)
	krun(t,
		kcheck{name: "suspended admin", user: &suspended, method: http.MethodPost, path: dorm(f.dormA) + "/invitations", body: body, want: 403, code: "suspended"},
		kcheck{name: "API key", key: writeKeyA, method: http.MethodPost, path: dorm(f.dormA) + "/invitations", body: body, want: 403},
		kcheck{name: "anonymous", method: http.MethodPost, path: dorm(f.dormA) + "/invitations", body: body, want: 401},
		kcheck{name: "admin of B", user: &f.adminB, method: http.MethodPost, path: dorm(f.dormA) + "/invitations", body: body, want: 404},
		kcheck{name: "moderator", user: &f.moderatorA, method: http.MethodPost, path: dorm(f.dormA) + "/invitations", body: body, want: 403},
		kcheck{name: "forged role", user: &f.adminA, method: http.MethodPost, path: dorm(f.dormA) + "/invitations", body: map[string]any{"role": "admin"}, want: 400},
		kcheck{name: "admin", user: &f.adminA, method: http.MethodPost, path: dorm(f.dormA) + "/invitations", body: body, want: 201},
	)
}

func TestAuthz_RevokeInvitation(t *testing.T) {
	f := setup(t)
	invA, _ := env.NewInvitation(t, f.dormA, f.adminA)
	invB, _ := env.NewInvitation(t, f.dormB, f.adminB)
	suspended := suspendedAdmin(t, f.dormA, f.adminA)
	krun(t,
		kcheck{name: "suspended admin", user: &suspended, method: http.MethodDelete, path: dorm(f.dormA) + "/invitations/" + invA.String(), want: 403, code: "suspended"},
		kcheck{name: "anonymous", method: http.MethodDelete, path: dorm(f.dormA) + "/invitations/" + invA.String(), want: 401},
		kcheck{name: "admin of B on A", user: &f.adminB, method: http.MethodDelete, path: dorm(f.dormA) + "/invitations/" + invA.String(), want: 404},
		kcheck{name: "B's invitation under A", user: &f.adminA, method: http.MethodDelete, path: dorm(f.dormA) + "/invitations/" + invB.String(), want: 404},
		kcheck{name: "moderator", user: &f.moderatorA, method: http.MethodDelete, path: dorm(f.dormA) + "/invitations/" + invA.String(), want: 403},
		kcheck{name: "admin", user: &f.adminA, method: http.MethodDelete, path: dorm(f.dormA) + "/invitations/" + invA.String(), want: 204},
	)
}

func TestAuthz_PreviewInvitation(t *testing.T) {
	f := setup(t)
	invID, code := env.NewInvitation(t, f.dormB, f.adminB)
	_, revoked := env.NewInvitation(t, f.dormB, f.adminB)
	env.Exec(t, `UPDATE invitations SET revoked_at = now() WHERE dormitory_id = $1 AND id <> $2`, f.dormB, invID)
	expiredID, expired := env.NewInvitation(t, f.dormA, f.adminA)
	env.Exec(t, `UPDATE invitations SET created_at = now() - interval '2 days', expires_at = now() - interval '1 day' WHERE id = $1`, expiredID)
	exhaustedID, exhausted := env.NewInvitation(t, f.dormA, f.adminA)
	env.Exec(t, `UPDATE invitations SET max_uses = 1, use_count = 1 WHERE id = $1`, exhaustedID)
	gone := newTeam(t)
	_, deletedDormCode := env.NewInvitation(t, gone.dorm, gone.admin)
	env.Exec(t, `UPDATE dormitories SET deleted_at = now(), deleted_by = $2 WHERE id = $1`, gone.dorm, gone.admin.ID)
	readA, _ := keysFor(t, f.dormA, f.adminA)
	preview := v1 + "/invitations/preview"
	res := krun(t,
		kcheck{name: "anonymous", method: http.MethodPost, path: preview, body: map[string]any{"code": code}, want: 401},
		kcheck{name: "API key", key: readA, method: http.MethodPost, path: preview, body: map[string]any{"code": code}, want: 403},
		kcheck{name: "expired code", user: &f.memberA, method: http.MethodPost, path: preview, body: map[string]any{"code": expired}, want: 404, code: "invitation_invalid"},
		kcheck{name: "exhausted code", user: &f.memberA, method: http.MethodPost, path: preview, body: map[string]any{"code": exhausted}, want: 404, code: "invitation_invalid"},
		kcheck{name: "code of a deleted dormitory", user: &f.memberA, method: http.MethodPost, path: preview, body: map[string]any{"code": deletedDormCode}, want: 404, code: "invitation_invalid"},
		kcheck{name: "unknown code", user: &f.memberA, method: http.MethodPost, path: v1 + "/invitations/preview", body: map[string]any{"code": "0000-0000-0000-0000"}, want: 404, code: "invitation_invalid"},
		kcheck{name: "revoked code", user: &f.memberA, method: http.MethodPost, path: v1 + "/invitations/preview", body: map[string]any{"code": revoked}, want: 404, code: "invitation_invalid"},
		kcheck{name: "valid code", user: &f.memberA, method: http.MethodPost, path: v1 + "/invitations/preview", body: map[string]any{"code": strings.ToLower(code)}, want: 200},
	)
	if last := res[len(res)-1]; !strings.Contains(string(last.Body), f.dormB.String()) {
		t.Errorf("preview: %s", last.Body)
	}

	// Code guessing is limited: 10 attempts per user and hour (DECISIONS T-58).
	guesser := env.NewUser(t)
	for i := range 10 {
		if r := env.Do(t, http.MethodPost, preview, guesser.Token, map[string]any{"code": "0000-0000-0000-0000"}); r.Status != 404 {
			t.Fatalf("attempt %d: %d %s", i+1, r.Status, r.Body)
		}
	}
	krun(t, kcheck{name: "11th attempt in an hour", user: &guesser, method: http.MethodPost, path: v1 + "/invitations/redeem", body: map[string]any{"code": code}, want: 429})
}

func TestAuthz_RedeemInvitation(t *testing.T) {
	setup(t)
	tm := newTeam(t)
	_, code := env.NewInvitation(t, tm.dorm, tm.admin)
	banned, joiner := env.NewUser(t), env.NewUser(t)
	env.Sanction(t, banned, &tm.dorm, "ban", tm.admin)
	expiredID, expired := env.NewInvitation(t, tm.dorm, tm.admin)
	env.Exec(t, `UPDATE invitations SET created_at = now() - interval '2 days', expires_at = now() - interval '1 day' WHERE id = $1`, expiredID)
	onceID, once := env.NewInvitation(t, tm.dorm, tm.admin)
	env.Exec(t, `UPDATE invitations SET max_uses = 1 WHERE id = $1`, onceID)
	first, late := env.NewUser(t), env.NewUser(t)
	readKey := env.NewAPIKey(t, tm.dorm, tm.admin, "menus:read")
	krun(t,
		kcheck{name: "API key", key: readKey, method: http.MethodPost, path: v1 + "/invitations/redeem", body: map[string]any{"code": code}, want: 403},
		kcheck{name: "expired code", user: &joiner, method: http.MethodPost, path: v1 + "/invitations/redeem", body: map[string]any{"code": expired}, want: 404, code: "invitation_invalid"},
		kcheck{name: "single-use code", user: &first, method: http.MethodPost, path: v1 + "/invitations/redeem", body: map[string]any{"code": once}, want: 201},
		kcheck{name: "exhausted code", user: &late, method: http.MethodPost, path: v1 + "/invitations/redeem", body: map[string]any{"code": once}, want: 404, code: "invitation_invalid"},
	)
	res := krun(t,
		kcheck{name: "anonymous", method: http.MethodPost, path: v1 + "/invitations/redeem", body: map[string]any{"code": code}, want: 401},
		kcheck{name: "banned user", user: &banned, method: http.MethodPost, path: v1 + "/invitations/redeem", body: map[string]any{"code": code}, want: 403, code: "banned"},
		kcheck{name: "invalid code", user: &joiner, method: http.MethodPost, path: v1 + "/invitations/redeem", body: map[string]any{"code": "ZZZZ-ZZZZ-ZZZZ-ZZZZ"}, want: 404, code: "invitation_invalid"},
		kcheck{name: "forged role", user: &joiner, method: http.MethodPost, path: v1 + "/invitations/redeem", body: map[string]any{"code": code, "role": "admin"}, want: 400},
		kcheck{name: "redeem", user: &joiner, method: http.MethodPost, path: v1 + "/invitations/redeem", body: map[string]any{"code": code}, want: 201},
		kcheck{name: "redeem twice", user: &joiner, method: http.MethodPost, path: v1 + "/invitations/redeem", body: map[string]any{"code": code}, want: 409, code: "already_member"},
	)
	if !strings.Contains(string(res[4].Body), `"role":"member"`) {
		t.Errorf("redeem must grant member: %s", res[4].Body)
	}
}

func TestAuthz_ListMealCategories(t *testing.T) {
	f := setup(t)
	readA, _ := keysFor(t, f.dormA, f.adminA)
	readB, _ := keysFor(t, f.dormB, f.adminB)
	krun(t,
		kcheck{name: "anonymous", method: http.MethodGet, path: dorm(f.dormA) + "/meal-categories", want: 401},
		kcheck{name: "member of B", user: &f.outsider, method: http.MethodGet, path: dorm(f.dormA) + "/meal-categories", want: 404},
		kcheck{name: "key of B", key: readB, method: http.MethodGet, path: dorm(f.dormA) + "/meal-categories", want: 404},
		kcheck{name: "member", user: &f.memberA, method: http.MethodGet, path: dorm(f.dormA) + "/meal-categories", want: 200},
		kcheck{name: "read key", key: readA, method: http.MethodGet, path: dorm(f.dormA) + "/meal-categories", want: 200},
	)
}

func categoryChecks(t *testing.T, f *fixture, method, suffix string, body any, okStatus int, pathFor func(dormID uuid.UUID) string) []kcheck {
	t.Helper()
	readA, writeA := keysFor(t, f.dormA, f.adminA)
	_, writeB := keysFor(t, f.dormB, f.adminB)
	return []kcheck{
		{name: "anonymous", method: method, path: pathFor(f.dormA) + suffix, body: body, want: 401},
		{name: "member of B", user: &f.outsider, method: method, path: pathFor(f.dormA) + suffix, body: body, want: 404},
		{name: "write key of B", key: writeB, method: method, path: pathFor(f.dormA) + suffix, body: body, want: 404},
		{name: "member", user: &f.memberA, method: method, path: pathFor(f.dormA) + suffix, body: body, want: 403},
		{name: "read key", key: readA, method: method, path: pathFor(f.dormA) + suffix, body: body, want: 403},
		{name: "write key", key: writeA, method: method, path: pathFor(f.dormA) + suffix, body: body, want: okStatus},
	}
}

func newCategory(t *testing.T, dormID uuid.UUID, admin testenv.User, name string) uuid.UUID {
	t.Helper()
	res := env.Do(t, http.MethodPost, dorm(dormID)+"/meal-categories", admin.Token, map[string]any{"name": name})
	if res.Status != 201 {
		t.Fatalf("category: %d %s", res.Status, res.Body)
	}
	var c struct {
		ID uuid.UUID `json:"id"`
	}
	res.Decode(t, &c)
	return c.ID
}

func TestAuthz_CreateMealCategory(t *testing.T) {
	f := setup(t)
	name := "Kategória " + uuid.NewString()[:6]
	checks := categoryChecks(t, f, http.MethodPost, "/meal-categories", map[string]any{"name": name}, 201, dorm)
	checks = append(checks, kcheck{name: "duplicate name", user: &f.moderatorA, method: http.MethodPost, path: dorm(f.dormA) + "/meal-categories", body: map[string]any{"name": strings.ToUpper(name)}, want: 409})
	krun(t, checks...)
}

func TestAuthz_UpdateMealCategory(t *testing.T) {
	f := setup(t)
	catA := newCategory(t, f.dormA, f.adminA, "Upd "+uuid.NewString()[:6])
	catB := newCategory(t, f.dormB, f.adminB, "Upd "+uuid.NewString()[:6])
	checks := categoryChecks(t, f, http.MethodPatch, "/meal-categories/"+catA.String(), map[string]any{"position": 5}, 200, dorm)
	checks = append(checks, kcheck{name: "B's category under A", user: &f.moderatorA, method: http.MethodPatch, path: dorm(f.dormA) + "/meal-categories/" + catB.String(), body: map[string]any{"position": 1}, want: 404})
	krun(t, checks...)
}

func TestAuthz_DeleteMealCategory(t *testing.T) {
	f := setup(t)
	catA := newCategory(t, f.dormA, f.adminA, "Del "+uuid.NewString()[:6])
	catB := newCategory(t, f.dormB, f.adminB, "Del "+uuid.NewString()[:6])
	checks := categoryChecks(t, f, http.MethodDelete, "/meal-categories/"+catA.String(), nil, 204, dorm)
	checks = append(checks, kcheck{name: "B's category under A", user: &f.moderatorA, method: http.MethodDelete, path: dorm(f.dormA) + "/meal-categories/" + catB.String(), want: 404})
	krun(t, checks...)
}

func menuOf(t *testing.T, mealID uuid.UUID) uuid.UUID {
	t.Helper()
	var id uuid.UUID
	if err := env.Pool.QueryRow(t.Context(), `SELECT menu_id FROM meals WHERE id = $1`, mealID).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}

func TestAuthz_GetMenu(t *testing.T) {
	f := setup(t)
	readA, _ := keysFor(t, f.dormA, f.adminA)
	menuA, draftA, menuB := menuOf(t, f.todayMealA), menuOf(t, f.draftMealA), menuOf(t, f.todayMealB)
	krun(t,
		kcheck{name: "anonymous", method: http.MethodGet, path: dorm(f.dormA) + "/menus/" + menuA.String(), want: 401},
		kcheck{name: "member of B", user: &f.outsider, method: http.MethodGet, path: dorm(f.dormA) + "/menus/" + menuA.String(), want: 404},
		kcheck{name: "B's menu under A", user: &f.memberA, method: http.MethodGet, path: dorm(f.dormA) + "/menus/" + menuB.String(), want: 404},
		kcheck{name: "draft for a member", user: &f.memberA, method: http.MethodGet, path: dorm(f.dormA) + "/menus/" + draftA.String(), want: 404},
		kcheck{name: "draft for a read key", key: readA, method: http.MethodGet, path: dorm(f.dormA) + "/menus/" + draftA.String(), want: 404},
		kcheck{name: "draft for a moderator", user: &f.moderatorA, method: http.MethodGet, path: dorm(f.dormA) + "/menus/" + draftA.String(), want: 200},
		kcheck{name: "member", user: &f.memberA, method: http.MethodGet, path: dorm(f.dormA) + "/menus/" + menuA.String(), want: 200},
		kcheck{name: "read key", key: readA, method: http.MethodGet, path: dorm(f.dormA) + "/menus/" + menuA.String(), want: 200},
	)
}

func freshMenu(t *testing.T, dormID uuid.UUID) (uuid.UUID, uuid.UUID) {
	t.Helper()
	day := env.Today().AddDate(0, 0, -int(dayBack.Add(1)))
	return env.NewMenu(t, dormID, day, "lunch", "published")
}

func TestAuthz_UpdateMenu(t *testing.T) {
	f := setup(t)
	menuA, _ := freshMenu(t, f.dormA)
	menuB, _ := freshMenu(t, f.dormB)
	body := map[string]any{"title": "Ünnepi menü"}
	checks := categoryChecks(t, f, http.MethodPatch, "/menus/"+menuA.String(), body, 200, dorm)
	checks = append(checks,
		kcheck{name: "B's menu under A", user: &f.moderatorA, method: http.MethodPatch, path: dorm(f.dormA) + "/menus/" + menuB.String(), body: body, want: 404},
		kcheck{name: "forged dormitory_id", user: &f.moderatorA, method: http.MethodPatch, path: dorm(f.dormA) + "/menus/" + menuA.String(), body: map[string]any{"dormitory_id": f.dormB.String()}, want: 400},
		kcheck{name: "suspended moderator", user: &f.suspendedA, method: http.MethodPatch, path: dorm(f.dormA) + "/menus/" + menuA.String(), body: body, want: 403, code: "suspended"},
	)
	krun(t, checks...)
}

func TestAuthz_DeleteMenu(t *testing.T) {
	f := setup(t)
	menuA, _ := freshMenu(t, f.dormA)
	menuB, _ := freshMenu(t, f.dormB)
	checks := categoryChecks(t, f, http.MethodDelete, "/menus/"+menuA.String(), nil, 204, dorm)
	checks = append(checks, kcheck{name: "B's menu under A", user: &f.moderatorA, method: http.MethodDelete, path: dorm(f.dormA) + "/menus/" + menuB.String(), want: 404})
	krun(t, checks...)
	if n := env.Count(t, `SELECT count(*) FROM menus WHERE id = $1 AND deleted_at IS NULL`, menuB); n != 1 {
		t.Error("B's menu was deleted")
	}
}

func TestAuthz_CreateMeal(t *testing.T) {
	f := setup(t)
	menuA, _ := freshMenu(t, f.dormA)
	menuB, _ := freshMenu(t, f.dormB)
	body := map[string]any{"name": "Palacsinta", "allergens": []string{"gluten", "milk", "eggs"}}
	checks := categoryChecks(t, f, http.MethodPost, "/menus/"+menuA.String()+"/meals", body, 201, dorm)
	checks = append(checks, kcheck{name: "B's menu under A", user: &f.moderatorA, method: http.MethodPost, path: dorm(f.dormA) + "/menus/" + menuB.String() + "/meals", body: body, want: 404})
	krun(t, checks...)
	if n := env.Count(t, `SELECT count(*) FROM meals WHERE menu_id = $1 AND deleted_at IS NULL`, menuB); n != 1 {
		t.Error("a meal was added to B's menu")
	}
}

func TestAuthz_UpdateMeal(t *testing.T) {
	f := setup(t)
	_, mealA := freshMenu(t, f.dormA)
	_, mealB := freshMenu(t, f.dormB)
	catB := newCategory(t, f.dormB, f.adminB, "B "+uuid.NewString()[:6])
	body := map[string]any{"description": "Friss"}
	checks := categoryChecks(t, f, http.MethodPatch, "/meals/"+mealA.String(), body, 200, dorm)
	checks = append(checks,
		kcheck{name: "B's meal under A", user: &f.moderatorA, method: http.MethodPatch, path: dorm(f.dormA) + "/meals/" + mealB.String(), body: body, want: 404},
		kcheck{name: "B's category", user: &f.moderatorA, method: http.MethodPatch, path: dorm(f.dormA) + "/meals/" + mealA.String(), body: map[string]any{"category_id": catB.String()}, want: 422},
	)
	krun(t, checks...)
}

func TestAuthz_DeleteMeal(t *testing.T) {
	f := setup(t)
	_, mealA := freshMenu(t, f.dormA)
	_, mealB := freshMenu(t, f.dormB)
	checks := categoryChecks(t, f, http.MethodDelete, "/meals/"+mealA.String(), nil, 204, dorm)
	checks = append(checks, kcheck{name: "B's meal under A", user: &f.moderatorA, method: http.MethodDelete, path: dorm(f.dormA) + "/meals/" + mealB.String(), want: 404})
	krun(t, checks...)
}

func TestAuthz_ImportMenus(t *testing.T) {
	f := setup(t)
	day := env.Today().AddDate(0, 3, 0).Format("2006-01-02")
	body := map[string]any{"menus": []map[string]any{{"menu_date": day, "meals": []map[string]any{{"name": "Lencsefőzelék", "category": "Főétel"}}}}}
	checks := categoryChecks(t, f, http.MethodPost, "/menus/import", body, 200, dorm)
	checks = append(checks,
		kcheck{name: "moderator", user: &f.moderatorA, method: http.MethodPost, path: dorm(f.dormA) + "/menus/import", body: body, want: 200},
		kcheck{name: "forged dormitory_id", user: &f.moderatorA, method: http.MethodPost, path: dorm(f.dormA) + "/menus/import", body: map[string]any{"menus": []any{}, "dormitory_id": f.dormB.String()}, want: 400},
	)
	krun(t, checks...)
	if n := env.Count(t, `SELECT count(*) FROM menus WHERE dormitory_id = $1 AND menu_date = $2`, f.dormB, day); n != 0 {
		t.Error("an import reached dormitory B")
	}
}

func TestAuthz_ListDormitoryApiKeys(t *testing.T) {
	f := setup(t)
	readA, _ := keysFor(t, f.dormA, f.adminA)
	krun(t,
		kcheck{name: "anonymous", method: http.MethodGet, path: dorm(f.dormA) + "/api-keys", want: 401},
		kcheck{name: "admin of B", user: &f.adminB, method: http.MethodGet, path: dorm(f.dormA) + "/api-keys", want: 404},
		kcheck{name: "moderator", user: &f.moderatorA, method: http.MethodGet, path: dorm(f.dormA) + "/api-keys", want: 403},
		kcheck{name: "an API key", key: readA, method: http.MethodGet, path: dorm(f.dormA) + "/api-keys", want: 403},
		kcheck{name: "admin", user: &f.adminA, method: http.MethodGet, path: dorm(f.dormA) + "/api-keys", want: 200},
	)
}

func TestAuthz_CreateDormitoryApiKey(t *testing.T) {
	f := setup(t)
	body := map[string]any{"name": "Menü app", "scopes": []string{"menus:write"}, "expires_in_days": 365}
	suspended := suspendedAdmin(t, f.dormA, f.adminA)
	krun(t,
		kcheck{name: "suspended admin", user: &suspended, method: http.MethodPost, path: dorm(f.dormA) + "/api-keys", body: body, want: 403, code: "suspended"},
		kcheck{name: "anonymous", method: http.MethodPost, path: dorm(f.dormA) + "/api-keys", body: body, want: 401},
		kcheck{name: "admin of B", user: &f.adminB, method: http.MethodPost, path: dorm(f.dormA) + "/api-keys", body: body, want: 404},
		kcheck{name: "moderator", user: &f.moderatorA, method: http.MethodPost, path: dorm(f.dormA) + "/api-keys", body: body, want: 403},
		kcheck{name: "unknown scope", user: &f.adminA, method: http.MethodPost, path: dorm(f.dormA) + "/api-keys",
			body: map[string]any{"name": "x", "scopes": []string{"admin"}, "expires_in_days": 10}, want: 422},
		kcheck{name: "admin", user: &f.adminA, method: http.MethodPost, path: dorm(f.dormA) + "/api-keys", body: body, want: 201},
	)
}

func TestAuthz_RevokeDormitoryApiKey(t *testing.T) {
	f := setup(t)
	keyB := env.NewAPIKey(t, f.dormB, f.adminB, "menus:read")
	idB := keyID(t, keyB)
	suspended := suspendedAdmin(t, f.dormB, f.adminB)
	krun(t,
		kcheck{name: "suspended admin of B", user: &suspended, method: http.MethodDelete, path: dorm(f.dormB) + "/api-keys/" + idB.String(), want: 403, code: "suspended"},
		kcheck{name: "anonymous", method: http.MethodDelete, path: dorm(f.dormB) + "/api-keys/" + idB.String(), want: 401},
		kcheck{name: "admin of A on B", user: &f.adminA, method: http.MethodDelete, path: dorm(f.dormB) + "/api-keys/" + idB.String(), want: 404},
		kcheck{name: "B's key under A", user: &f.adminA, method: http.MethodDelete, path: dorm(f.dormA) + "/api-keys/" + idB.String(), want: 404},
		kcheck{name: "the key itself", key: keyB, method: http.MethodDelete, path: dorm(f.dormB) + "/api-keys/" + idB.String(), want: 403},
		kcheck{name: "admin of B", user: &f.adminB, method: http.MethodDelete, path: dorm(f.dormB) + "/api-keys/" + idB.String(), want: 204},
		kcheck{name: "revoked key", key: keyB, method: http.MethodGet, path: dorm(f.dormB) + "/menus/today", want: 401},
	)
}

func TestAuthz_RefreshWeb(t *testing.T) {
	setup(t)
	u := env.NewUser(t)
	login := env.Do(t, http.MethodPost, v1+"/auth/web/login", "", map[string]any{"email": u.Email, "password": u.Password},
		testenv.WithHeader("Origin", testenv.Origin))
	if login.Status != 200 {
		t.Fatalf("web login: %d %s", login.Status, login.Body)
	}
	refresh, csrf := login.Cookie("kk_refresh"), login.Cookie("kk_csrf")
	if refresh == nil || csrf == nil || !refresh.HttpOnly || csrf.HttpOnly {
		t.Fatalf("cookies: %+v", login.Cookies())
	}
	cookies := testenv.WithCookies(testenv.ReqCookie("kk_refresh", refresh.Value), testenv.ReqCookie("kk_csrf", csrf.Value))
	origin := testenv.WithHeader("Origin", testenv.Origin)
	header := testenv.WithHeader("X-CSRF-Token", csrf.Value)
	expect := func(name string, r testenv.Response, status int, code string) {
		t.Helper()
		if r.Status != status || (code != "" && r.ErrorCode() != code) {
			t.Errorf("%s: %d %s", name, r.Status, r.Body)
		}
	}
	expect("no cookie", env.Do(t, http.MethodPost, v1+"/auth/web/refresh", "", nil, origin, header), 401, "invalid_token")
	expect("no CSRF header", env.Do(t, http.MethodPost, v1+"/auth/web/refresh", "", nil, cookies, origin), 403, "csrf_failed")
	expect("cross-site origin", env.Do(t, http.MethodPost, v1+"/auth/web/refresh", "", nil, cookies, header,
		testenv.WithHeader("Origin", "https://evil.example")), 403, "csrf_failed")
	expect("native token in the web cookie", env.Do(t, http.MethodPost, v1+"/auth/web/refresh", "", nil,
		testenv.WithCookies(testenv.ReqCookie("kk_refresh", u.Refresh), testenv.ReqCookie("kk_csrf", csrf.Value)), origin, header), 401, "")
	expect("valid", env.Do(t, http.MethodPost, v1+"/auth/web/refresh", "", nil, cookies, origin, header), 200, "")
}
