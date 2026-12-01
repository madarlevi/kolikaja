// SPDX-License-Identifier: AGPL-3.0-only
// Copyright (C) 2026 madarlevi

package flows

import (
	"bytes"
	"encoding/binary"
	"io"
	"mime/multipart"
	"net/http"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/madarlevi/kolikaja/apps/api/internal/photos"
	"github.com/madarlevi/kolikaja/apps/api/tests/testenv"
)

// User photos end to end (docs/DECISIONS.md T-71): upload, trial sample, votes, approval or
// decline, trust, the bad-photo streak and its upload block, reports.

// club is a dormitory with today's published lunch (one meal), an uploader and ten voters.
type club struct {
	dorm, meal       uuid.UUID
	admin, moderator testenv.User
	uploader         testenv.User
	voters           []testenv.User
}

func newClub(t *testing.T) club {
	t.Helper()
	setup(t)
	c := club{admin: env.NewUser(t), moderator: env.NewUser(t), uploader: env.NewUser(t)}
	c.dorm = env.NewDormitory(t, c.admin, "private", "invite_only")
	env.AddMember(t, c.dorm, c.moderator, "moderator")
	env.AddMember(t, c.dorm, c.uploader, "member")
	for i := 0; i < 10; i++ {
		v := env.NewUser(t)
		env.AddMember(t, c.dorm, v, "member")
		c.voters = append(c.voters, v)
	}
	_, c.meal = env.NewMenu(t, c.dorm, env.Today(), "lunch", "published")
	return c
}

func (c club) path(s string) string { return v1 + "/dormitories/" + c.dorm.String() + s }

type photoJSON struct {
	ID     uuid.UUID `json:"id"`
	Width  int       `json:"width"`
	Height int       `json:"height"`
	URLs   struct {
		Thumb, Medium, Large string
	} `json:"urls"`
	Review struct {
		State    string  `json:"state"`
		Likes    int     `json:"likes"`
		Dislikes int     `json:"dislikes"`
		MyVote   *string `json:"my_vote"`
	} `json:"review"`
}

func (c club) upload(t *testing.T, u testenv.User, data []byte) photoJSON {
	t.Helper()
	res := env.Upload(t, u.Token, c.dorm, c.meal, data)
	expect(t, res, 201, "")
	var p photoJSON
	res.Decode(t, &p)
	return p
}

// cover returns the cover photo ID of the club's meal as u sees it (uuid.Nil: none).
func (c club) cover(t *testing.T, u testenv.User) uuid.UUID {
	t.Helper()
	res := env.Do(t, http.MethodGet, c.path("/meals/"+c.meal.String()), u.Token, nil)
	expect(t, res, 200, "")
	var m struct {
		CoverPhoto *struct {
			ID uuid.UUID `json:"id"`
		} `json:"cover_photo"`
	}
	res.Decode(t, &m)
	if m.CoverPhoto == nil {
		return uuid.Nil
	}
	return m.CoverPhoto.ID
}

// vote casts likes then dislikes from the first voters and returns the last review.
func (c club) vote(t *testing.T, id uuid.UUID, likes, dislikes int) string {
	t.Helper()
	state := ""
	for i := 0; i < likes+dislikes; i++ {
		value := "like"
		if i >= likes {
			value = "dislike"
		}
		res := env.Do(t, http.MethodPut, c.path("/photos/"+id.String()+"/my-vote"), c.voters[i].Token, map[string]any{"value": value})
		expect(t, res, 200, "")
		var r struct {
			State string `json:"state"`
		}
		res.Decode(t, &r)
		state = r.State
	}
	return state
}

func notifications(t *testing.T, u testenv.User, kind string) int {
	t.Helper()
	return env.Count(t, `SELECT coalesce(sum(occurrences), 0)::int FROM notifications WHERE user_id = $1 AND kind = $2`, u.ID, kind)
}

func TestPhotoTrialApprovalAndCover(t *testing.T) {
	c := newClub(t)
	p := c.upload(t, c.uploader, testenv.JPEG(t, 1200, 900))
	if p.Review.State != "trial" || p.Width != 1200 || p.Height != 900 {
		t.Fatalf("uploaded: %+v", p)
	}
	// In trial the photo is the cover for its uploader and a stable 20 % sample of the others.
	if c.cover(t, c.uploader) != p.ID {
		t.Error("the uploader does not see their photo")
	}
	viewers := append([]testenv.User{c.admin, c.moderator}, c.voters...)
	for _, v := range viewers {
		want := uuid.Nil
		if photos.InSample(v.ID, p.ID, 20) {
			want = p.ID
		}
		if got := c.cover(t, v); got != want {
			t.Errorf("viewer %s: cover %s, want %s", v.ID, got, want)
		}
	}
	// Four votes do not decide; the fifth does (3 of 5 = 60 % likes).
	if s := c.vote(t, p.ID, 3, 1); s != "trial" {
		t.Fatalf("after 4 votes: %s", s)
	}
	res := env.Do(t, http.MethodPut, c.path("/photos/"+p.ID.String()+"/my-vote"), c.voters[4].Token, map[string]any{"value": "dislike"})
	expect(t, res, 200, "")
	var review struct {
		State    string `json:"state"`
		Likes    int    `json:"likes"`
		Dislikes int    `json:"dislikes"`
	}
	res.Decode(t, &review)
	if review.State != "approved" || review.Likes != 3 || review.Dislikes != 2 {
		t.Fatalf("after 5 votes: %s", res.Body)
	}
	for _, v := range viewers {
		if c.cover(t, v) != p.ID {
			t.Errorf("approved photo is not the cover for %s", v.ID)
		}
	}
	if notifications(t, c.uploader, "photo.approved") != 1 {
		t.Error("uploader not told about the approval")
	}
	// The cover's image is served to members.
	img := env.Do(t, http.MethodGet, p.URLs.Medium, c.voters[7].Token, nil)
	if img.Status != 200 || len(img.Body) < 100 {
		t.Errorf("medium image: %d", img.Status)
	}
	// A vote can be withdrawn; the decision stays.
	expect(t, env.Do(t, http.MethodDelete, c.path("/photos/"+p.ID.String()+"/my-vote"), c.voters[0].Token, nil), 204, "")
	res = env.Do(t, http.MethodGet, c.path("/photos/"+p.ID.String()), c.voters[0].Token, nil)
	var after photoJSON
	res.Decode(t, &after)
	if after.Review.State != "approved" || after.Review.Likes != 2 || after.Review.MyVote != nil {
		t.Errorf("after withdrawing: %s", res.Body)
	}
}

func TestPhotoDeclined(t *testing.T) {
	c := newClub(t)
	p := c.upload(t, c.uploader, testenv.JPEG(t, 800, 600))
	if s := c.vote(t, p.ID, 2, 3); s != "declined" {
		t.Fatalf("state %s", s)
	}
	if notifications(t, c.uploader, "photo.declined") != 1 {
		t.Error("uploader not told about the decline")
	}
	for _, v := range append([]testenv.User{c.uploader, c.moderator}, c.voters...) {
		if c.cover(t, v) != uuid.Nil {
			t.Errorf("declined photo is a cover for %s", v.ID)
		}
	}
	list := func(u testenv.User) string {
		res := env.Do(t, http.MethodGet, c.path("/meals/"+c.meal.String()+"/photos"), u.Token, nil)
		expect(t, res, 200, "")
		return string(res.Body)
	}
	if bytes.Contains([]byte(list(c.voters[9])), []byte(p.ID.String())) {
		t.Error("declined photo listed for other members")
	}
	if !bytes.Contains([]byte(list(c.uploader)), []byte(p.ID.String())) || !bytes.Contains([]byte(list(c.moderator)), []byte(p.ID.String())) {
		t.Error("declined photo hidden from its uploader or the moderators")
	}
}

func TestPhotoTrustedUploaderExposure(t *testing.T) {
	c := newClub(t)
	// Ten approved photos on an earlier meal make the uploader trusted.
	_, old := env.NewMenu(t, c.dorm, env.Today().AddDate(0, 0, -3), "lunch", "published")
	for i := 0; i < 10; i++ {
		env.InsertPhoto(t, c.dorm, old, c.uploader, "approved", env.Clock.Now().Add(-time.Duration(i)*time.Hour))
	}
	p := c.upload(t, c.uploader, testenv.JPEG(t, 640, 480))
	seen := 0
	for _, v := range c.voters {
		want := uuid.Nil
		if photos.InSample(v.ID, p.ID, 40) {
			want = p.ID
			seen++
		}
		if got := c.cover(t, v); got != want {
			t.Errorf("viewer %s: cover %s, want %s (40 %% sample)", v.ID, got, want)
		}
	}
	t.Logf("%d of %d voters see the trusted uploader's new photo", seen, len(c.voters))
}

// TestPhotoConcurrentDecidingVotes: several members cast the deciding vote at the same time;
// the photo is decided exactly once and the uploader gets exactly one notification (T-72).
func TestPhotoConcurrentDecidingVotes(t *testing.T) {
	c := newClub(t)
	p := c.upload(t, c.uploader, testenv.JPEG(t, 320, 240))
	if s := c.vote(t, p.ID, 3, 1); s != "trial" {
		t.Fatalf("after 4 votes: %s", s)
	}
	var wg sync.WaitGroup
	statuses := make([]int, 6)
	for i := range statuses {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			res := env.Do(t, http.MethodPut, c.path("/photos/"+p.ID.String()+"/my-vote"), c.voters[4+i].Token, map[string]any{"value": "like"})
			statuses[i] = res.Status
		}(i)
	}
	wg.Wait()
	for i, s := range statuses {
		if s != 200 {
			t.Errorf("vote %d: %d", i, s)
		}
	}
	if n := env.Count(t, `SELECT count(*) FROM meal_photos WHERE id = $1 AND review_state = 'approved' AND decided_at IS NOT NULL`, p.ID); n != 1 {
		t.Error("photo not approved")
	}
	if n := notifications(t, c.uploader, "photo.approved") + notifications(t, c.uploader, "photo.declined"); n != 1 {
		t.Errorf("%d decision notifications, want 1", n)
	}
	if n := env.Count(t, `SELECT likes + dislikes FROM meal_photos WHERE id = $1`, p.ID); n != 10 {
		t.Errorf("%d votes counted, want 10", n)
	}
}

// TestPhotoBadStreakSparesAdministrators: nobody in the dormitory could lift an automatic block of
// an administrator, so administrators are not blocked automatically (T-72).
func TestPhotoBadStreakSparesAdministrators(t *testing.T) {
	c := newClub(t)
	now := env.Clock.Now()
	for i := 0; i < 3; i++ {
		id := env.InsertPhoto(t, c.dorm, c.meal, c.admin, "trial", now.Add(time.Duration(i)*time.Minute))
		if s := c.vote(t, id, 0, 5); s != "declined" {
			t.Fatalf("state %s", s)
		}
	}
	if n := env.Count(t, `SELECT count(*) FROM user_sanctions WHERE user_id = $1`, c.admin.ID); n != 0 {
		t.Error("administrator blocked automatically")
	}
	c.upload(t, c.admin, testenv.JPEG(t, 64, 64))
}

// slowUpload starts an upload whose body stops after the part header, so that it holds an upload
// slot. It returns once the handler has read the header; finish breaks the body off and returns
// the response.
func (c club) slowUpload(t *testing.T, u testenv.User) (finish func() testenv.Response) {
	t.Helper()
	pr, pw := io.Pipe()
	mw := multipart.NewWriter(pw)
	done := make(chan testenv.Response, 1)
	go func() {
		done <- env.Do(t, http.MethodPost, c.path("/meals/"+c.meal.String()+"/photos"), u.Token, pr,
			testenv.WithHeader("Content-Type", mw.FormDataContentType()))
	}()
	// The pipe returns from this write only when the handler has read the part header.
	if _, err := mw.CreateFormFile("file", "photo.jpg"); err != nil {
		t.Fatal(err)
	}
	return func() testenv.Response {
		_ = pw.CloseWithError(io.ErrUnexpectedEOF)
		return <-done
	}
}

// TestPhotoUploadSlots: at most two uploads per user and PHOTO_UPLOAD_CONCURRENCY (4 in tests) in
// all are received at once; more get 429 with Retry-After, and every way an upload ends gives its
// slot back (T-72).
func TestPhotoUploadSlots(t *testing.T) {
	c := newClub(t)
	img := testenv.JPEG(t, 64, 64)
	busy := func(u testenv.User, what string) {
		t.Helper()
		res := env.Upload(t, u.Token, c.dorm, c.meal, img)
		if res.Status != 429 || res.ErrorCode() != "rate_limited" || res.Header.Get("Retry-After") != "10" {
			t.Errorf("%s: %d %s %q", what, res.Status, res.ErrorCode(), res.Header.Get("Retry-After"))
		}
	}
	f1, f2 := c.slowUpload(t, c.voters[0]), c.slowUpload(t, c.voters[0])
	busy(c.voters[0], "third upload of one user")
	f3, f4 := c.slowUpload(t, c.voters[1]), c.slowUpload(t, c.voters[2])
	busy(c.voters[3], "fifth upload in all")
	for i, f := range []func() testenv.Response{f1, f2, f3, f4} {
		if res := f(); res.Status != 400 {
			t.Errorf("broken-off upload %d: %d %s", i, res.Status, res.Body)
		}
	}
	// A too large file, a malformed body and an unreadable image each give the slot back: with two
	// slots per user, a leak would refuse the third round.
	u := c.voters[4]
	body, ct := testenv.Multipart(t, "file", img)
	for i := 0; i < 3; i++ {
		expect(t, env.Upload(t, u.Token, c.dorm, c.meal, make([]byte, 10<<20+1)), 413, "payload_too_large")
		expect(t, env.Do(t, http.MethodPost, c.path("/meals/"+c.meal.String()+"/photos"), u.Token, body[:len(body)/2], ct), 400, "")
		expect(t, env.Upload(t, u.Token, c.dorm, c.meal, img[:100]), 422, "image_rejected")
	}
	c.upload(t, u, img)
	c.upload(t, c.voters[0], img)
}

func TestPhotoBadStreakBlocksUploads(t *testing.T) {
	c := newClub(t)
	now := env.Clock.Now()
	// Declined, approved, declined, declined: the approval breaks the streak.
	for i, s := range []int{0, 5, 0, 0} {
		id := env.InsertPhoto(t, c.dorm, c.meal, c.uploader, "trial", now.Add(time.Duration(i)*time.Minute))
		c.vote(t, id, s, 5-s)
	}
	if n := env.Count(t, `SELECT count(*) FROM user_sanctions WHERE user_id = $1`, c.uploader.ID); n != 0 {
		t.Fatal("blocked although an approved photo broke the streak")
	}
	// The third bad photo in a row (removed by a moderator) blocks uploads for 30 days.
	bad := env.InsertPhoto(t, c.dorm, c.meal, c.uploader, "trial", now.Add(10*time.Minute))
	expect(t, env.Do(t, http.MethodDelete, c.path("/photos/"+bad.String()), c.moderator.Token, nil), 204, "")
	var sanctionID uuid.UUID
	var ends time.Time
	if err := env.Pool.QueryRow(t.Context(), `SELECT id, ends_at FROM user_sanctions WHERE user_id = $1 AND dormitory_id = $2
		AND kind = 'photo_upload_block' AND created_by IS NULL AND revoked_at IS NULL`, c.uploader.ID, c.dorm).Scan(&sanctionID, &ends); err != nil {
		t.Fatalf("no automatic block: %v", err)
	}
	if d := ends.Sub(env.Clock.Now()); d < 29*24*time.Hour || d > 31*24*time.Hour {
		t.Errorf("block lasts %s", d)
	}
	if notifications(t, c.uploader, "photo.upload_blocked") != 1 {
		t.Error("uploader not told about the block")
	}
	if n := env.Count(t, `SELECT count(*) FROM audit_logs WHERE action = 'sanction.created' AND actor_type = 'system' AND target_id = $1`, c.uploader.ID); n != 1 {
		t.Error("automatic block not audited")
	}
	expect(t, env.Upload(t, c.uploader.Token, c.dorm, c.meal, testenv.JPEG(t, 64, 64)), 403, "photo_upload_blocked")
	// Everything else still works for the blocked member.
	expect(t, env.Do(t, http.MethodPut, c.path("/meals/"+c.meal.String()+"/my-rating"), c.uploader.Token, map[string]any{"value": 4}), 201, "")
	// Moderators see the block (without a creator) and can lift it; lifting resets the streak.
	res := env.Do(t, http.MethodGet, c.path("/sanctions"), c.moderator.Token, nil)
	expect(t, res, 200, "")
	if !bytes.Contains(res.Body, []byte(`"kind":"photo_upload_block"`)) || !bytes.Contains(res.Body, []byte(`"created_by":null`)) {
		t.Errorf("sanctions: %s", res.Body)
	}
	expect(t, env.Do(t, http.MethodPost, c.path("/sanctions/"+sanctionID.String()+"/revoke"), c.moderator.Token, map[string]any{"reason": "Megbeszéltük."}), 200, "")
	if notifications(t, c.uploader, "moderation.sanction_lifted") != 1 {
		t.Error("uploader not told about the lifted block")
	}
	p := c.upload(t, c.uploader, testenv.JPEG(t, 64, 64))
	if s := c.vote(t, p.ID, 0, 5); s != "declined" {
		t.Fatalf("state %s", s)
	}
	if n := env.Count(t, `SELECT count(*) FROM user_sanctions WHERE user_id = $1 AND revoked_at IS NULL`, c.uploader.ID); n != 0 {
		t.Error("one bad photo after the lifted block blocked again")
	}
}

func TestPhotoReportResolution(t *testing.T) {
	c := newClub(t)
	p := c.upload(t, c.uploader, testenv.JPEG(t, 300, 200))
	reporter := c.voters[0]
	res := env.Do(t, http.MethodPost, c.path("/reports"), reporter.Token, map[string]any{"target_type": "photo", "target_id": p.ID.String(), "reason": "not_suitable"})
	expect(t, res, 201, "")
	var receipt struct {
		ID uuid.UUID `json:"id"`
	}
	res.Decode(t, &receipt)
	for _, m := range []testenv.User{c.moderator, c.admin} {
		res := env.Do(t, http.MethodGet, v1+"/me/notifications/unread-count", m.Token, nil)
		if res.Status != 200 || !bytes.Contains(res.Body, []byte(`"count":1`)) {
			t.Errorf("moderator unread count: %s", res.Body)
		}
		res = env.Do(t, http.MethodGet, v1+"/me/notifications", m.Token, nil)
		if !bytes.Contains(res.Body, []byte(`"kind":"moderation.report_created"`)) || bytes.Contains(res.Body, []byte(reporter.ID.String())) {
			t.Errorf("moderator notifications (must not name the reporter): %s", res.Body)
		}
	}
	// The moderator sees the report in the queue and removes the photo.
	res = env.Do(t, http.MethodGet, c.path("/reports"), c.moderator.Token, nil)
	if !bytes.Contains(res.Body, []byte(receipt.ID.String())) {
		t.Fatalf("queue: %s", res.Body)
	}
	expect(t, env.Do(t, http.MethodPost, c.path("/reports/"+receipt.ID.String()+"/resolve"), c.moderator.Token, map[string]any{"resolution": "content_removed"}), 200, "")
	expect(t, env.Do(t, http.MethodGet, p.URLs.Thumb, reporter.Token, nil), 404, "")
	if _, err := os.Stat(filepath.Join(env.Config.DataDir, "photos", c.dorm.String(), p.ID.String())); !os.IsNotExist(err) {
		t.Errorf("files of the removed photo remain: %v", err)
	}
	if notifications(t, c.uploader, "moderation.content_removed") != 1 || notifications(t, reporter, "moderation.report_resolved") != 1 {
		t.Error("uploader or reporter not notified")
	}
	// The uploader deletes a reported photo: its large variant stays as evidence until the report
	// is resolved.
	q := c.upload(t, c.uploader, testenv.JPEG(t, 300, 200))
	res = env.Do(t, http.MethodPost, c.path("/reports"), reporter.Token, map[string]any{"target_type": "photo", "target_id": q.ID.String(), "reason": "spam"})
	expect(t, res, 201, "")
	res.Decode(t, &receipt)
	expect(t, env.Do(t, http.MethodDelete, c.path("/photos/"+q.ID.String()), c.uploader.Token, nil), 204, "")
	dir := filepath.Join(env.Config.DataDir, "photos", c.dorm.String(), q.ID.String())
	if _, err := os.Stat(filepath.Join(dir, "large.jpg")); err != nil {
		t.Errorf("evidence removed: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "thumb.jpg")); !os.IsNotExist(err) {
		t.Errorf("thumb kept: %v", err)
	}
	expect(t, env.Do(t, http.MethodPost, c.path("/reports/"+receipt.ID.String()+"/resolve"), c.moderator.Token, map[string]any{"resolution": "dismissed"}), 200, "")
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Errorf("evidence kept after the report was resolved: %v", err)
	}
}

// exifJPEG adds an EXIF block with an orientation tag and a stand-in for GPS data.
func exifJPEG(jpg []byte, orientation uint16) []byte {
	secret := []byte("GPS 47.4979N 19.0402E\x00")
	ifd := make([]byte, 2+2*12+4)
	binary.BigEndian.PutUint16(ifd[0:], 2)
	binary.BigEndian.PutUint16(ifd[2:], 0x010E)
	binary.BigEndian.PutUint16(ifd[4:], 2)
	binary.BigEndian.PutUint32(ifd[6:], uint32(len(secret))) // #nosec G115 -- small test fixture
	binary.BigEndian.PutUint32(ifd[10:], uint32(8+len(ifd))) // #nosec G115 -- small test fixture
	binary.BigEndian.PutUint16(ifd[14:], 0x0112)
	binary.BigEndian.PutUint16(ifd[16:], 3)
	binary.BigEndian.PutUint32(ifd[18:], 1)
	binary.BigEndian.PutUint16(ifd[22:], orientation)
	payload := append([]byte("Exif\x00\x00MM\x00\x2a\x00\x00\x00\x08"), append(ifd, secret...)...)
	seg := []byte{0xFF, 0xE1, 0, 0}
	binary.BigEndian.PutUint16(seg[2:], uint16(len(payload)+2)) // #nosec G115 -- small test fixture
	out := append(append([]byte{0xFF, 0xD8}, append(seg, payload...)...), jpg[2:]...)
	return out
}

func TestPhotoUploadOrientsAndStripsMetadata(t *testing.T) {
	c := newClub(t)
	p := c.upload(t, c.uploader, exifJPEG(testenv.JPEG(t, 640, 320), 6))
	if p.Width != 320 || p.Height != 640 {
		t.Fatalf("size %dx%d, want 320x640 (turned upright)", p.Width, p.Height)
	}
	for _, u := range []string{p.URLs.Thumb, p.URLs.Medium, p.URLs.Large} {
		res := env.Do(t, http.MethodGet, u, c.voters[0].Token, nil)
		expect(t, res, 200, "")
		if bytes.Contains(res.Body, []byte("Exif")) || bytes.Contains(res.Body, []byte("GPS")) {
			t.Errorf("%s keeps metadata", u)
		}
	}
	// A big photo is scaled to 2048 / 1080 / 400 px on its long side.
	big := c.upload(t, c.uploader, testenv.JPEG(t, 3000, 2000))
	if big.Width != 2048 || big.Height != 1365 {
		t.Errorf("large variant %dx%d", big.Width, big.Height)
	}
}
