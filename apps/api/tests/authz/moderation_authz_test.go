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

// Reports and sanctions (docs/ARCHITECTURE.md §10, docs/DECISIONS.md T-71): members report,
// moderators and administrators handle reports about members ranked below them; nobody sees
// reports about themselves; other dormitories get 404; API keys 403.

// modTeam is a fresh dormitory with an administrator, two moderators and three members.
type modTeam struct {
	dorm                  uuid.UUID
	admin, mod, mod2      testenv.User
	member, member2, mem3 testenv.User
	meal                  uuid.UUID
}

func newModTeam(t *testing.T) modTeam {
	t.Helper()
	m := modTeam{admin: env.NewUser(t), mod: env.NewUser(t), mod2: env.NewUser(t),
		member: env.NewUser(t), member2: env.NewUser(t), mem3: env.NewUser(t)}
	m.dorm = env.NewDormitory(t, m.admin, "private", "invite_only")
	env.AddMember(t, m.dorm, m.mod, "moderator")
	env.AddMember(t, m.dorm, m.mod2, "moderator")
	env.AddMember(t, m.dorm, m.member, "member")
	env.AddMember(t, m.dorm, m.member2, "member")
	env.AddMember(t, m.dorm, m.mem3, "member")
	_, m.meal = env.NewMenu(t, m.dorm, env.Today(), "lunch", "published")
	return m
}

// report files a report through the API and returns its ID.
func report(t *testing.T, by testenv.User, d uuid.UUID, targetType string, target uuid.UUID) uuid.UUID {
	t.Helper()
	res := env.Do(t, http.MethodPost, dorm(d)+"/reports", by.Token, map[string]any{"target_type": targetType, "target_id": target.String(), "reason": "not_suitable"})
	if res.Status != 201 {
		t.Fatalf("report %s: %d %s", targetType, res.Status, res.Body)
	}
	var out struct {
		ID uuid.UUID `json:"id"`
	}
	res.Decode(t, &out)
	return out.ID
}

func TestAuthz_CreateReport(t *testing.T) {
	f := setup(t)
	m := newModTeam(t)
	other := newModTeam(t)
	now := env.Clock.Now()
	photo := env.InsertPhoto(t, m.dorm, m.meal, m.member2, "approved", now)
	own := env.InsertPhoto(t, m.dorm, m.meal, m.member, "approved", now)
	foreign := env.InsertPhoto(t, other.dorm, other.meal, other.member, "approved", now)
	// An internet photo for a dish of the team's dormitory.
	_, stockMeal := env.NewMenu(t, m.dorm, env.Today().AddDate(0, 0, -1), "lunch", "published")
	env.Exec(t, `UPDATE meals SET name = 'Riport teszt étel' WHERE id = $1`, stockMeal)
	env.Exec(t, `INSERT INTO stock_photos (dormitory_id, name_key, display_name, status, unsplash_id, image_url, thumb_url, width, height,
		author_name, author_username, photo_page_url, last_used_at, source_id, license_name)
		VALUES ($1, 'riport teszt étel', 'Riport teszt étel', 'chosen', 'reportphoto', 'https://images.unsplash.com/photo-report',
		'https://images.unsplash.com/photo-report?w=400', 1080, 720, 'Anna Kovács', 'annak', 'https://unsplash.com/photos/reportphoto', now(),
		'reportphoto', 'Unsplash License')`, m.dorm)
	_, writeKey := keysFor(t, m.dorm, m.admin)
	suspended := env.NewUser(t)
	env.AddMember(t, m.dorm, suspended, "member")
	env.Sanction(t, suspended, &m.dorm, "suspension", m.admin)
	body := func(tt string, id uuid.UUID) map[string]any {
		return map[string]any{"target_type": tt, "target_id": id.String(), "reason": "not_suitable", "details": "Nem ezt az ételt mutatja."}
	}
	path := dorm(m.dorm) + "/reports"
	krun(t,
		kcheck{name: "anonymous", method: http.MethodPost, path: path, body: body("photo", photo), want: 401},
		kcheck{name: "member of another dormitory", user: &f.outsider, method: http.MethodPost, path: path, body: body("photo", photo), want: 404},
		kcheck{name: "photo of another dormitory", user: &m.member, method: http.MethodPost, path: path, body: body("photo", foreign), want: 404},
		kcheck{name: "user of another dormitory", user: &m.member, method: http.MethodPost, path: path, body: body("user", other.member.ID), want: 404},
		kcheck{name: "meal of another dormitory", user: &m.member, method: http.MethodPost, path: path, body: body("stock_photo", other.meal), want: 404},
		kcheck{name: "meal without an internet photo", user: &m.member, method: http.MethodPost, path: path, body: body("stock_photo", m.meal), want: 422},
		kcheck{name: "an API key", key: writeKey, method: http.MethodPost, path: path, body: body("photo", photo), want: 403},
		kcheck{name: "suspended member", user: &suspended, method: http.MethodPost, path: path, body: body("photo", photo), want: 403, code: "suspended"},
		kcheck{name: "own photo", user: &m.member, method: http.MethodPost, path: path, body: body("photo", own), want: 403},
		kcheck{name: "oneself", user: &m.member, method: http.MethodPost, path: path, body: body("user", m.member.ID), want: 403},
		kcheck{name: "unknown target type", user: &m.member, method: http.MethodPost, path: path, body: body("menu", m.meal), want: 422},
		kcheck{name: "forged reporter", user: &m.member, method: http.MethodPost, path: path,
			body: map[string]any{"target_type": "photo", "target_id": photo.String(), "reason": "spam", "reporter_id": m.member2.ID.String()}, want: 400},
		kcheck{name: "member reports a photo", user: &m.member, method: http.MethodPost, path: path, body: body("photo", photo), want: 201},
		kcheck{name: "again", user: &m.member, method: http.MethodPost, path: path, body: body("photo", photo), want: 409, code: "already_reported"},
		kcheck{name: "another member reports it", user: &m.mem3, method: http.MethodPost, path: path, body: body("photo", photo), want: 201},
		kcheck{name: "member reports an internet photo", user: &m.member, method: http.MethodPost, path: path, body: body("stock_photo", stockMeal), want: 201},
		kcheck{name: "member reports a user", user: &m.member, method: http.MethodPost, path: path, body: body("user", m.member2.ID), want: 201},
	)
	// Moderators and administrators are notified once per target (grouped), the reporter and the
	// subject are not, and nothing reaches the other dormitory.
	for _, u := range []testenv.User{m.admin, m.mod, m.mod2} {
		if n := env.Count(t, `SELECT coalesce(max(occurrences), 0) FROM notifications WHERE user_id = $1 AND kind = 'moderation.report_created' AND group_key = $2`,
			u.ID, "report:photo:"+photo.String()); n != 2 {
			t.Errorf("moderator notified %d times about the photo, want 2 grouped", n)
		}
	}
	for _, u := range []testenv.User{m.member, m.member2, other.admin, other.mod} {
		if n := env.Count(t, `SELECT count(*) FROM notifications WHERE user_id = $1 AND kind = 'moderation.report_created'`, u.ID); n != 0 {
			t.Errorf("%s got %d report notifications", u.Email, n)
		}
	}
	if n := env.Count(t, `SELECT count(*) FROM reports WHERE target_type = 'stock_photo' AND target_meal_id = $1 AND subject_user_id IS NULL AND content_snapshot LIKE '%unsplash.com%'`, stockMeal); n != 1 {
		t.Error("internet photo report not stored")
	}
	// A report about a moderator reaches the administrator only.
	report(t, m.member, m.dorm, "user", m.mod.ID)
	if n := env.Count(t, `SELECT count(*) FROM notifications WHERE user_id = $1 AND group_key = $2`, m.mod2.ID, "report:user:"+m.mod.ID.String()); n != 0 {
		t.Error("another moderator was told about a report on a moderator")
	}
	if n := env.Count(t, `SELECT count(*) FROM notifications WHERE user_id = $1 AND group_key = $2`, m.admin.ID, "report:user:"+m.mod.ID.String()); n != 1 {
		t.Error("the administrator was not told about a report on a moderator")
	}
	// A report about the administrator is escalated to the global administrators at once.
	report(t, m.member, m.dorm, "user", m.admin.ID)
	if n := env.Count(t, `SELECT count(*) FROM reports WHERE target_user_id = $1 AND escalated_at IS NOT NULL`, m.admin.ID); n != 1 {
		t.Error("report about the administrator not escalated")
	}
}

func TestAuthz_ListReports(t *testing.T) {
	f := setup(t)
	m := newModTeam(t)
	aboutMember := report(t, m.member, m.dorm, "user", m.member2.ID)
	aboutMod := report(t, m.member, m.dorm, "user", m.mod.ID)
	_, writeKey := keysFor(t, m.dorm, m.admin)
	path := dorm(m.dorm) + "/reports"
	res := krun(t,
		kcheck{name: "anonymous", method: http.MethodGet, path: path, want: 401},
		kcheck{name: "member of another dormitory", user: &f.outsider, method: http.MethodGet, path: path, want: 404},
		kcheck{name: "admin of another dormitory", user: &f.adminA, method: http.MethodGet, path: path, want: 404},
		kcheck{name: "member", user: &m.member, method: http.MethodGet, path: path, want: 403},
		kcheck{name: "an API key", key: writeKey, method: http.MethodGet, path: path, want: 403},
		kcheck{name: "unknown status", user: &m.mod, method: http.MethodGet, path: path + "?status=all", want: 400},
		kcheck{name: "moderator", user: &m.mod, method: http.MethodGet, path: path, want: 200},
		kcheck{name: "admin", user: &m.admin, method: http.MethodGet, path: path, want: 200},
		kcheck{name: "resolved", user: &m.admin, method: http.MethodGet, path: path + "?status=resolved", want: 200},
	)
	mod, admin := string(res[6].Body), string(res[7].Body)
	if !strings.Contains(mod, aboutMember.String()) || strings.Contains(mod, aboutMod.String()) {
		t.Errorf("moderator queue: %s", mod)
	}
	if !strings.Contains(admin, aboutMember.String()) || !strings.Contains(admin, aboutMod.String()) {
		t.Errorf("administrator queue: %s", admin)
	}
	if !strings.Contains(string(res[8].Body), `"data":[]`) {
		t.Errorf("resolved: %s", res[8].Body)
	}
}

func TestAuthz_GetReport(t *testing.T) {
	f := setup(t)
	m := newModTeam(t)
	aboutMember := report(t, m.member, m.dorm, "user", m.member2.ID)
	aboutMod := report(t, m.member, m.dorm, "user", m.mod.ID)
	other := newModTeam(t)
	foreign := report(t, other.member, other.dorm, "user", other.member2.ID)
	get := func(d, id uuid.UUID) string { return dorm(d) + "/reports/" + id.String() }
	run(t,
		check{name: "anonymous", method: http.MethodGet, path: get(m.dorm, aboutMember), want: 401},
		check{name: "member of another dormitory", user: &f.outsider, method: http.MethodGet, path: get(m.dorm, aboutMember), want: 404},
		check{name: "moderator, report of another dormitory", user: &m.mod, method: http.MethodGet, path: get(m.dorm, foreign), want: 404},
		check{name: "moderator, report of another dormitory under it", user: &m.mod, method: http.MethodGet, path: get(other.dorm, foreign), want: 404},
		check{name: "member", user: &m.member, method: http.MethodGet, path: get(m.dorm, aboutMember), want: 403},
		check{name: "report about the caller", user: &m.mod, method: http.MethodGet, path: get(m.dorm, aboutMod), want: 404},
		check{name: "report about an equal role", user: &m.mod2, method: http.MethodGet, path: get(m.dorm, aboutMod), want: 404},
		check{name: "moderator", user: &m.mod, method: http.MethodGet, path: get(m.dorm, aboutMember), want: 200},
		check{name: "admin, report about a moderator", user: &m.admin, method: http.MethodGet, path: get(m.dorm, aboutMod), want: 200},
	)
}

func TestAuthz_ResolveReport(t *testing.T) {
	f := setup(t)
	m := newModTeam(t)
	photo := env.InsertPhoto(t, m.dorm, m.meal, m.member2, "approved", env.Clock.Now())
	r1 := report(t, m.member, m.dorm, "photo", photo)
	r2 := report(t, m.mem3, m.dorm, "photo", photo)
	aboutMod := report(t, m.member, m.dorm, "user", m.mod.ID)
	other := newModTeam(t)
	foreign := report(t, other.member, other.dorm, "user", other.member2.ID)
	resolve := func(d, id uuid.UUID) string { return dorm(d) + "/reports/" + id.String() + "/resolve" }
	removed := map[string]any{"resolution": "content_removed", "note": "Nem az ételt mutatja."}
	suspendedMod := env.NewUser(t)
	env.AddMember(t, m.dorm, suspendedMod, "moderator")
	env.Sanction(t, suspendedMod, &m.dorm, "suspension", m.admin)
	run(t,
		check{name: "anonymous", method: http.MethodPost, path: resolve(m.dorm, r1), body: removed, want: 401},
		check{name: "admin of another dormitory", user: &f.adminA, method: http.MethodPost, path: resolve(m.dorm, r1), body: removed, want: 404},
		check{name: "moderator, report of another dormitory", user: &m.mod, method: http.MethodPost, path: resolve(m.dorm, foreign), body: removed, want: 404},
		check{name: "member", user: &m.member, method: http.MethodPost, path: resolve(m.dorm, r1), body: removed, want: 403},
		check{name: "suspended moderator", user: &suspendedMod, method: http.MethodPost, path: resolve(m.dorm, r1), body: removed, want: 403, code: "suspended"},
		check{name: "report about the caller", user: &m.mod, method: http.MethodPost, path: resolve(m.dorm, aboutMod), body: map[string]any{"resolution": "dismissed"}, want: 404},
		check{name: "sanction missing", user: &m.mod, method: http.MethodPost, path: resolve(m.dorm, r1), body: map[string]any{"resolution": "user_sanctioned"}, want: 422},
		check{name: "sanction not allowed", user: &m.mod, method: http.MethodPost, path: resolve(m.dorm, r1),
			body: map[string]any{"resolution": "dismissed", "sanction": map[string]any{"kind": "suspension", "reason": "x"}}, want: 422},
		check{name: "unknown resolution", user: &m.mod, method: http.MethodPost, path: resolve(m.dorm, r1), body: map[string]any{"resolution": "deleted"}, want: 422},
		check{name: "moderator removes the photo", user: &m.mod, method: http.MethodPost, path: resolve(m.dorm, r1), body: removed, want: 200},
		check{name: "resolved again", user: &m.mod, method: http.MethodPost, path: resolve(m.dorm, r1), body: removed, want: 409},
		check{name: "the other report on the photo was resolved with it", user: &m.mod, method: http.MethodPost, path: resolve(m.dorm, r2), body: removed, want: 409},
		check{name: "admin dismisses the report about a moderator", user: &m.admin, method: http.MethodPost, path: resolve(m.dorm, aboutMod), body: map[string]any{"resolution": "dismissed"}, want: 200},
	)
	if n := env.Count(t, `SELECT count(*) FROM meal_photos WHERE id = $1 AND status = 'removed' AND deletion_reason = 'moderator'`, photo); n != 1 {
		t.Error("photo not removed")
	}
	for u, r := range map[uuid.UUID]uuid.UUID{m.member.ID: r1, m.mem3.ID: r2} {
		if n := env.Count(t, `SELECT count(*) FROM notifications WHERE user_id = $1 AND kind = 'moderation.report_resolved' AND payload->>'report_id' = $2`,
			u, r.String()); n != 1 {
			t.Errorf("reporter got %d resolution notices", n)
		}
	}
	if n := env.Count(t, `SELECT count(*) FROM audit_logs WHERE action = 'report.resolved' AND target_id = $1`, r1); n != 1 {
		t.Error("resolution not audited")
	}
	if n := env.Count(t, `SELECT count(*) FROM reports WHERE id = $1 AND status = 'open'`, foreign); n != 1 {
		t.Error("report of another dormitory changed")
	}

	// Rank on the resolve path (T-72). A report about the administrator's photo is escalated and
	// hidden from moderators; a former moderator's photo is visible (they are no longer an active
	// member) but removing it needs a role above their latest one.
	n := newModTeam(t)
	formerMod := env.NewUser(t)
	env.AddMember(t, n.dorm, formerMod, "moderator")
	ofAdmin := env.InsertPhoto(t, n.dorm, n.meal, n.admin, "approved", env.Clock.Now())
	ofFormer := env.InsertPhoto(t, n.dorm, n.meal, formerMod, "approved", env.Clock.Now())
	env.Exec(t, `UPDATE dormitory_members SET left_at = now(), leave_reason = 'left' WHERE dormitory_id = $1 AND user_id = $2`, n.dorm, formerMod.ID)
	aboutAdmin := report(t, n.member, n.dorm, "photo", ofAdmin)
	aboutFormer := report(t, n.member, n.dorm, "photo", ofFormer)
	run(t,
		check{name: "moderator removes the administrator's photo", user: &n.mod, method: http.MethodPost, path: resolve(n.dorm, aboutAdmin), body: removed, want: 404},
		check{name: "moderator removes a former moderator's photo", user: &n.mod, method: http.MethodPost, path: resolve(n.dorm, aboutFormer), body: removed, want: 403},
		check{name: "administrator removes a former moderator's photo", user: &n.admin, method: http.MethodPost, path: resolve(n.dorm, aboutFormer), body: removed, want: 200},
	)
	if c := env.Count(t, `SELECT count(*) FROM meal_photos WHERE id = $1 AND status = 'ready'`, ofAdmin); c != 1 {
		t.Error("administrator's photo removed by a moderator")
	}
	if c := env.Count(t, `SELECT count(*) FROM meal_photos WHERE id = $1 AND deleted_by = $2`, ofFormer, n.admin.ID); c != 1 {
		t.Error("former moderator's photo not removed by the administrator")
	}
}

func TestAuthz_EscalateReport(t *testing.T) {
	f := setup(t)
	m := newModTeam(t)
	r := report(t, m.member, m.dorm, "user", m.member2.ID)
	aboutMod := report(t, m.member, m.dorm, "user", m.mod.ID)
	aboutMod2 := report(t, m.member, m.dorm, "user", m.mod2.ID)
	esc := func(id uuid.UUID) string { return dorm(m.dorm) + "/reports/" + id.String() + "/escalate" }
	run(t,
		check{name: "anonymous", method: http.MethodPost, path: esc(r), body: map[string]any{}, want: 401},
		check{name: "member of another dormitory", user: &f.outsider, method: http.MethodPost, path: esc(r), body: map[string]any{}, want: 404},
		check{name: "member", user: &m.member, method: http.MethodPost, path: esc(r), body: map[string]any{}, want: 403},
		check{name: "report about the caller", user: &m.mod, method: http.MethodPost, path: esc(aboutMod), body: map[string]any{}, want: 404},
		check{name: "report about an equal role", user: &m.mod, method: http.MethodPost, path: esc(aboutMod2), body: map[string]any{}, want: 404},
		check{name: "moderator", user: &m.mod, method: http.MethodPost, path: esc(r), body: map[string]any{"note": "Kérem a globális adminokat."}, want: 200},
		check{name: "again", user: &m.mod, method: http.MethodPost, path: esc(r), body: map[string]any{}, want: 409},
	)
}

func sanctionPath(d uuid.UUID) string { return dorm(d) + "/sanctions" }

func TestAuthz_ListSanctions(t *testing.T) {
	f := setup(t)
	m := newModTeam(t)
	env.Sanction(t, m.member, &m.dorm, "photo_upload_block", m.mod)
	other := newModTeam(t)
	env.Sanction(t, other.member, &other.dorm, "suspension", other.mod)
	_, writeKey := keysFor(t, m.dorm, m.admin)
	res := krun(t,
		kcheck{name: "anonymous", method: http.MethodGet, path: sanctionPath(m.dorm), want: 401},
		kcheck{name: "member of another dormitory", user: &f.outsider, method: http.MethodGet, path: sanctionPath(m.dorm), want: 404},
		kcheck{name: "moderator of another dormitory", user: &other.mod, method: http.MethodGet, path: sanctionPath(m.dorm), want: 404},
		kcheck{name: "member", user: &m.member, method: http.MethodGet, path: sanctionPath(m.dorm), want: 403},
		kcheck{name: "an API key", key: writeKey, method: http.MethodGet, path: sanctionPath(m.dorm), want: 403},
		kcheck{name: "bad user filter", user: &m.mod, method: http.MethodGet, path: sanctionPath(m.dorm) + "?user_id=x", want: 400},
		kcheck{name: "moderator", user: &m.mod, method: http.MethodGet, path: sanctionPath(m.dorm), want: 200},
		kcheck{name: "filtered by another user", user: &m.mod, method: http.MethodGet, path: sanctionPath(m.dorm) + "?user_id=" + m.member2.ID.String(), want: 200},
	)
	if !strings.Contains(string(res[6].Body), m.member.ID.String()) || strings.Contains(string(res[6].Body), other.member.ID.String()) {
		t.Errorf("sanctions: %s", res[6].Body)
	}
	if !strings.Contains(string(res[7].Body), `"data":[]`) {
		t.Errorf("filtered: %s", res[7].Body)
	}

	// Rank (T-72): a moderator does not see sanctions of equal or higher roles, nor their own;
	// the administrator sees the moderators' sanctions.
	env.Sanction(t, m.mod2, &m.dorm, "photo_upload_block", m.admin)
	env.Sanction(t, m.mod, &m.dorm, "photo_upload_block", m.admin)
	mod := env.Do(t, http.MethodGet, sanctionPath(m.dorm), m.mod.Token, nil)
	admin := env.Do(t, http.MethodGet, sanctionPath(m.dorm), m.admin.Token, nil)
	if mod.Status != 200 || admin.Status != 200 {
		t.Fatalf("list: %d / %d", mod.Status, admin.Status)
	}
	subjects := func(r testenv.Response) map[uuid.UUID]bool {
		var page struct {
			Data []struct {
				User struct {
					ID uuid.UUID `json:"id"`
				} `json:"user"`
			} `json:"data"`
		}
		r.Decode(t, &page)
		out := map[uuid.UUID]bool{}
		for _, s := range page.Data {
			out[s.User.ID] = true
		}
		return out
	}
	if seen := subjects(mod); seen[m.mod2.ID] || seen[m.mod.ID] || !seen[m.member.ID] {
		t.Errorf("moderator sees: %s", mod.Body)
	}
	if seen := subjects(admin); !seen[m.mod2.ID] || !seen[m.mod.ID] || !seen[m.member.ID] {
		t.Errorf("administrator sees: %s", admin.Body)
	}
}

func TestAuthz_CreateSanction(t *testing.T) {
	f := setup(t)
	m := newModTeam(t)
	other := newModTeam(t)
	ofOther := report(t, other.member, other.dorm, "user", other.member2.ID)
	aboutMember2 := report(t, m.member, m.dorm, "user", m.member2.ID)
	block := func(u uuid.UUID) map[string]any {
		return map[string]any{"user_id": u.String(), "kind": "photo_upload_block", "reason": "Ismételten nem odaillő fotók."}
	}
	path := sanctionPath(m.dorm)
	res := run(t,
		check{name: "anonymous", method: http.MethodPost, path: path, body: block(m.member.ID), want: 401},
		check{name: "member of another dormitory", user: &f.outsider, method: http.MethodPost, path: path, body: block(m.member.ID), want: 404},
		check{name: "moderator on another dormitory's member", user: &m.mod, method: http.MethodPost, path: path, body: block(other.member.ID), want: 404},
		check{name: "member", user: &m.member2, method: http.MethodPost, path: path, body: block(m.member.ID), want: 403},
		check{name: "moderator on a moderator", user: &m.mod, method: http.MethodPost, path: path, body: block(m.mod2.ID), want: 403},
		check{name: "moderator on the administrator", user: &m.mod, method: http.MethodPost, path: path, body: block(m.admin.ID), want: 403},
		check{name: "oneself", user: &m.admin, method: http.MethodPost, path: path, body: block(m.admin.ID), want: 403},
		check{name: "report of another dormitory", user: &m.mod, method: http.MethodPost, path: path,
			body: map[string]any{"user_id": m.member2.ID.String(), "kind": "suspension", "reason": "x", "report_id": ofOther.String()}, want: 422},
		check{name: "report about someone else", user: &m.mod, method: http.MethodPost, path: path,
			body: map[string]any{"user_id": m.mem3.ID.String(), "kind": "suspension", "reason": "x", "report_id": aboutMember2.String()}, want: 422},
		check{name: "end in the past", user: &m.mod, method: http.MethodPost, path: path,
			body: map[string]any{"user_id": m.member.ID.String(), "kind": "suspension", "reason": "x", "ends_at": "2020-01-01T00:00:00Z"}, want: 422},
		check{name: "moderator blocks photo uploads", user: &m.mod, method: http.MethodPost, path: path, body: block(m.member.ID), want: 201},
		check{name: "moderator suspends with the report", user: &m.mod, method: http.MethodPost, path: path,
			body: map[string]any{"user_id": m.member2.ID.String(), "kind": "suspension", "reason": "Zaklatás.", "report_id": aboutMember2.String(), "ends_at": "2099-01-01T00:00:00Z"}, want: 201},
		check{name: "admin bans a moderator", user: &m.admin, method: http.MethodPost, path: path,
			body: map[string]any{"user_id": m.mod2.ID.String(), "kind": "ban", "reason": "Visszaélés."}, want: 201},
	)
	if !strings.Contains(string(res[10].Body), `"kind":"photo_upload_block"`) || !strings.Contains(string(res[10].Body), `"active":true`) {
		t.Errorf("sanction: %s", res[10].Body)
	}
	if code := env.Upload(t, m.member.Token, m.dorm, m.meal, testenv.JPEG(t, 32, 32)).ErrorCode(); code != "photo_upload_blocked" {
		t.Errorf("blocked member uploads: %s", code)
	}
	if n := env.Count(t, `SELECT count(*) FROM dormitory_members WHERE dormitory_id = $1 AND user_id = $2 AND left_at IS NULL`, m.dorm, m.mod2.ID); n != 0 {
		t.Error("ban did not end the membership")
	}
	if n := env.Count(t, `SELECT count(*) FROM notifications WHERE user_id = $1 AND kind = 'moderation.sanction_applied'`, m.member.ID); n != 1 {
		t.Error("sanctioned member not notified")
	}
	if n := env.Count(t, `SELECT count(*) FROM audit_logs WHERE action = 'sanction.created' AND dormitory_id = $1`, m.dorm); n != 3 {
		t.Errorf("%d sanctions audited, want 3", n)
	}
}

func TestAuthz_RevokeSanction(t *testing.T) {
	f := setup(t)
	m := newModTeam(t)
	other := newModTeam(t)
	ids := map[string]uuid.UUID{}
	for name, u := range map[string]testenv.User{"member": m.member, "mod2": m.mod2, "self": m.mod} {
		id := uuid.Must(uuid.NewV7())
		env.Exec(t, `INSERT INTO user_sanctions (id, user_id, dormitory_id, kind, reason, created_by) VALUES ($1, $2, $3, 'photo_upload_block', 'x', NULL)`,
			id, u.ID, m.dorm)
		ids[name] = id
	}
	foreign := uuid.Must(uuid.NewV7())
	env.Exec(t, `INSERT INTO user_sanctions (id, user_id, dormitory_id, kind, reason, created_by) VALUES ($1, $2, $3, 'suspension', 'x', $4)`,
		foreign, other.member.ID, other.dorm, other.mod.ID)
	revoke := func(d, id uuid.UUID) string { return sanctionPath(d) + "/" + id.String() + "/revoke" }
	reason := map[string]any{"reason": "Feloldva."}
	res := run(t,
		check{name: "anonymous", method: http.MethodPost, path: revoke(m.dorm, ids["member"]), body: reason, want: 401},
		check{name: "member of another dormitory", user: &f.outsider, method: http.MethodPost, path: revoke(m.dorm, ids["member"]), body: reason, want: 404},
		check{name: "moderator, sanction of another dormitory", user: &m.mod, method: http.MethodPost, path: revoke(m.dorm, foreign), body: reason, want: 404},
		check{name: "moderator of another dormitory under it", user: &other.mod, method: http.MethodPost, path: revoke(other.dorm, ids["member"]), body: reason, want: 404},
		check{name: "member", user: &m.member2, method: http.MethodPost, path: revoke(m.dorm, ids["member"]), body: reason, want: 403},
		check{name: "own sanction", user: &m.mod, method: http.MethodPost, path: revoke(m.dorm, ids["self"]), body: reason, want: 403},
		check{name: "moderator's sanction by a moderator", user: &m.mod, method: http.MethodPost, path: revoke(m.dorm, ids["mod2"]), body: reason, want: 403},
		check{name: "missing reason", user: &m.mod, method: http.MethodPost, path: revoke(m.dorm, ids["member"]), body: map[string]any{"reason": ""}, want: 422},
		check{name: "moderator lifts an automatic block", user: &m.mod, method: http.MethodPost, path: revoke(m.dorm, ids["member"]), body: reason, want: 200},
		check{name: "again", user: &m.mod, method: http.MethodPost, path: revoke(m.dorm, ids["member"]), body: reason, want: 409},
		check{name: "admin lifts a moderator's block", user: &m.admin, method: http.MethodPost, path: revoke(m.dorm, ids["mod2"]), body: reason, want: 200},
	)
	if !strings.Contains(string(res[8].Body), `"created_by":null`) || !strings.Contains(string(res[8].Body), `"active":false`) {
		t.Errorf("revoked: %s", res[8].Body)
	}
	if n := env.Count(t, `SELECT count(*) FROM user_sanctions WHERE id = $1 AND revoked_at IS NULL`, foreign); n != 1 {
		t.Error("sanction of another dormitory revoked")
	}

	// Rank (T-72): the target's latest role counts (a banned moderator is still a moderator), and
	// a manual sanction needs at least its creator's rank.
	n := newModTeam(t)
	bannedMod := env.NewUser(t)
	env.AddMember(t, n.dorm, bannedMod, "moderator")
	ban := uuid.Must(uuid.NewV7())
	env.Exec(t, `INSERT INTO user_sanctions (id, user_id, dormitory_id, kind, reason, created_by) VALUES ($1, $2, $3, 'ban', 'x', $4)`,
		ban, bannedMod.ID, n.dorm, n.admin.ID)
	env.Exec(t, `UPDATE dormitory_members SET left_at = now(), leave_reason = 'banned', removed_by = $3 WHERE dormitory_id = $1 AND user_id = $2`,
		n.dorm, bannedMod.ID, n.admin.ID)
	byAdmin, byMod2 := uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7())
	env.Exec(t, `INSERT INTO user_sanctions (id, user_id, dormitory_id, kind, reason, created_by) VALUES ($1, $2, $3, 'suspension', 'x', $4)`,
		byAdmin, n.member.ID, n.dorm, n.admin.ID)
	env.Exec(t, `INSERT INTO user_sanctions (id, user_id, dormitory_id, kind, reason, created_by) VALUES ($1, $2, $3, 'suspension', 'x', $4)`,
		byMod2, n.member2.ID, n.dorm, n.mod2.ID)
	run(t,
		check{name: "moderator lifts the ban of a banned moderator", user: &n.mod, method: http.MethodPost, path: revoke(n.dorm, ban), body: reason, want: 403},
		check{name: "moderator lifts the administrator's sanction", user: &n.mod, method: http.MethodPost, path: revoke(n.dorm, byAdmin), body: reason, want: 403},
		check{name: "moderator lifts another moderator's sanction", user: &n.mod, method: http.MethodPost, path: revoke(n.dorm, byMod2), body: reason, want: 200},
		check{name: "administrator lifts the ban of a moderator", user: &n.admin, method: http.MethodPost, path: revoke(n.dorm, ban), body: reason, want: 200},
	)
}
