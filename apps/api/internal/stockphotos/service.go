// SPDX-License-Identifier: AGPL-3.0-only
// Copyright (C) 2026 madarlevi

package stockphotos

import (
	"context"
	"log/slog"
	"net/http"
	"strconv"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/madarlevi/kolikaja/apps/api/internal/audit"
	"github.com/madarlevi/kolikaja/apps/api/internal/authz"
	"github.com/madarlevi/kolikaja/apps/api/internal/platform/apierror"
	"github.com/madarlevi/kolikaja/apps/api/internal/platform/db"
	"github.com/madarlevi/kolikaja/apps/api/internal/platform/validate"
	"github.com/madarlevi/kolikaja/apps/api/internal/principal"
)

// Timing of the background work.
const (
	scanInterval    = time.Minute
	recheckAfter    = 24 * time.Hour      // shown photos: daily link check
	recheckGone     = time.Hour           // second check after a first definite failure
	recheckBroken   = 7 * 24 * time.Hour  // broken moderator choices: weekly
	retryNone       = 30 * 24 * time.Hour // nothing found: search again after 30 days
	retryFailure    = time.Hour           // transient failure: try again later
	touchEvery      = 24 * time.Hour      // last_used_at is refreshed at most daily
	cleanupAfter    = 180 * 24 * time.Hour
	cleanupEvery    = 24 * time.Hour
	queueSize       = 512
	batchSize       = 20
	searchPerPage   = 10
	adminPerPage    = 30
	downloadTries   = 5
	downloadRetry   = 10 * time.Minute
	maxDownloadJobs = 256
)

// StockPhoto is the contract schema StockPhoto.
type StockPhoto struct {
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

// Candidate is the contract schema StockPhotoCandidate.
type Candidate struct {
	StockPhoto
	UnsplashID string `json:"unsplash_id"`
}

// SearchResult is the contract schema StockPhotoSearchResult.
type SearchResult struct {
	Data []Candidate `json:"data"`
}

// SetRequest is the contract schema SetStockPhotoRequest.
type SetRequest struct {
	DishName   string  `json:"dish_name"`
	Mode       string  `json:"mode"`
	UnsplashID *string `json:"unsplash_id"`
}

// Entry is the contract schema StockPhotoEntry.
type Entry struct {
	DishName  string      `json:"dish_name"`
	Status    string      `json:"status"`
	Photo     *StockPhoto `json:"photo"`
	UpdatedAt time.Time   `json:"updated_at"`
}

// Options configure the service. HTTPClient is replaced only in tests.
type Options struct {
	AccessKey       string
	AppName         string
	RequestsPerHour int
	HTTPClient      *http.Client
	Now             func() time.Time
	Logger          *slog.Logger
}

// Service implements the dictionary, the background worker and the moderator operations.
// A nil *Service, or one without an access key, offers no photos.
type Service struct {
	pool   *pgxpool.Pool
	client *Client
	app    string
	budget *budget
	now    func() time.Time
	logger *slog.Logger
	queue  *fairQueue

	mu          sync.Mutex
	downloads   []download
	lastCleanup time.Time
}

// download is a moderator's choice whose download tracking still has to reach Unsplash.
type download struct {
	location string
	tries    int
	next     time.Time
}

// New returns the service; without an access key it is a no-op.
func New(pool *pgxpool.Pool, o Options) *Service {
	if o.Now == nil {
		o.Now = time.Now
	}
	if o.Logger == nil {
		o.Logger = slog.Default()
	}
	s := &Service{pool: pool, app: o.AppName, now: o.Now, logger: o.Logger, queue: newFairQueue(queueSize)}
	if o.AccessKey != "" {
		s.client = newClient(o.AccessKey, o.HTTPClient)
		s.budget = newBudget(max(o.RequestsPerHour, 1), o.Now)
	}
	return s
}

// Available reports whether the instance offers internet photos.
func (s *Service) Available() bool { return s != nil && s.client != nil }

func (s *Service) toContract(p Photo) *StockPhoto {
	author, page := attribution(s.app, p.AuthorUsername, p.PageURL)
	return &StockPhoto{
		Source: "unsplash", ImageURL: p.ImageURL, ThumbURL: p.ThumbURL, Width: p.Width, Height: p.Height, Color: p.Color,
		AuthorName: p.AuthorName, AuthorURL: author, PhotoURL: page,
	}
}

// Lookup returns the photos of the given dish names (keyed by Key) for a dormitory: only when
// the instance offers them and the dormitory has them switched on. Unknown names are queued
// for the background search; the call itself never contacts Unsplash. It refreshes the
// entries' last use at most once a day.
func (s *Service) Lookup(ctx context.Context, q db.Querier, dormitoryID uuid.UUID, names []string) (map[string]*StockPhoto, error) {
	if !s.Available() || len(names) == 0 {
		return nil, nil
	}
	keys := make([]string, 0, len(names))
	display := map[string]string{}
	for _, n := range names {
		k := Key(n)
		if k == "" {
			continue
		}
		if _, ok := display[k]; !ok {
			display[k] = n
			keys = append(keys, k)
		}
	}
	enabled, entries, err := lookup(ctx, q, dormitoryID, keys)
	if err != nil || !enabled {
		return nil, err
	}
	now := s.now().UTC()
	out := map[string]*StockPhoto{}
	var missKeys, missNames, stale []string
	for _, k := range keys {
		e, ok := entries[k]
		if !ok {
			missKeys, missNames = append(missKeys, k), append(missNames, display[k])
			continue
		}
		if e.LastUsedAt == nil || e.LastUsedAt.Before(now.Add(-touchEvery)) {
			stale = append(stale, k)
		}
		if e.shown() {
			out[k] = s.toContract(e.photo())
		}
	}
	if len(stale) > 0 {
		if err := touch(ctx, q, dormitoryID, stale, now); err != nil {
			return out, err
		}
	}
	if len(missKeys) > 0 {
		if err := insertPending(ctx, q, dormitoryID, missKeys, missNames, now); err != nil {
			return out, err
		}
		for _, k := range missKeys {
			s.enqueue(job{DormitoryID: dormitoryID, Key: k})
		}
	}
	return out, nil
}

// enqueue adds a search without blocking; when the queue is full the periodic scan picks the
// pending row up later.
func (s *Service) enqueue(j job) { s.queue.push(j) }

// Run processes searches, link checks, download tracking retries and the cleanup until ctx
// ends. It never blocks requests.
func (s *Service) Run(ctx context.Context) {
	if !s.Available() {
		return
	}
	ticker := time.NewTicker(scanInterval)
	defer ticker.Stop()
	s.background(ctx)
	for {
		select {
		case <-ctx.Done():
			return
		case <-s.queue.waiting:
			for ctx.Err() == nil {
				j, ok := s.queue.pop()
				if !ok {
					break
				}
				s.searchFor(ctx, j)
			}
		case <-ticker.C:
			s.background(ctx)
		}
	}
}

// RunOnce processes all due work synchronously until none is left (tests and maintenance).
// Queued names are left to the scan of pending rows, which covers them.
func (s *Service) RunOnce(ctx context.Context) error {
	if !s.Available() {
		return nil
	}
	for {
		if _, ok := s.queue.pop(); !ok {
			break
		}
	}
	s.retryDownloads(ctx)
	for range 50 {
		n, err := s.scanErr(ctx)
		if err != nil {
			return err
		}
		if n == 0 {
			break
		}
	}
	_, err := cleanup(ctx, s.pool, s.now().UTC().Add(-cleanupAfter))
	return err
}

func (s *Service) background(ctx context.Context) {
	s.retryDownloads(ctx)
	if _, err := s.scanErr(ctx); err != nil && ctx.Err() == nil {
		s.logger.WarnContext(ctx, "stock photos: background work failed", "error", err)
	}
	now := s.now().UTC()
	s.mu.Lock()
	due := now.Sub(s.lastCleanup) >= cleanupEvery
	if due {
		s.lastCleanup = now
	}
	s.mu.Unlock()
	if !due {
		return
	}
	n, err := cleanup(ctx, s.pool, now.Add(-cleanupAfter))
	switch {
	case err != nil && ctx.Err() == nil:
		s.logger.WarnContext(ctx, "stock photos: cleanup failed", "error", err)
	case n > 0:
		s.logger.InfoContext(ctx, "stock photos: removed unused dictionary entries", "count", n)
	}
}

// scanErr processes one batch of due searches and link checks and reports how many it found.
func (s *Service) scanErr(ctx context.Context) (int, error) {
	now := s.now().UTC()
	searches, err := dueSearches(ctx, s.pool, now, batchSize)
	if err != nil {
		return 0, err
	}
	for _, w := range searches {
		if ctx.Err() != nil {
			return 0, nil
		}
		if w.Status == "none" {
			if err := reopen(ctx, s.pool, w.DormitoryID, w.Key, now); err != nil {
				return 0, err
			}
		}
		s.searchFor(ctx, job{DormitoryID: w.DormitoryID, Key: w.Key})
	}
	checks, err := dueChecks(ctx, s.pool, now, batchSize)
	if err != nil {
		return 0, err
	}
	for _, w := range checks {
		if ctx.Err() != nil {
			return 0, nil
		}
		s.recheck(ctx, w)
	}
	return len(searches) + len(checks), nil
}

// wait blocks until the request budget allows one Unsplash API call.
func (s *Service) wait(ctx context.Context) bool {
	for {
		ok, d := s.budget.take()
		if ok {
			return true
		}
		t := time.NewTimer(d)
		select {
		case <-ctx.Done():
			t.Stop()
			return false
		case <-t.C:
		}
	}
}

// firstWorking returns the first photo whose image link loads; transient reports whether a
// candidate failed only transiently (then "nothing found" would be premature).
func (s *Service) firstWorking(ctx context.Context, photos []Photo) (picked Photo, found, transient bool) {
	for _, p := range photos {
		err := s.client.CheckImage(ctx, p.ThumbURL)
		if err == nil {
			return p, true, transient
		}
		if !Gone(err) {
			transient = true
		}
	}
	return Photo{}, false, transient
}

func (s *Service) warn(ctx context.Context, msg string, j job, err error) {
	if ctx.Err() == nil {
		s.logger.WarnContext(ctx, msg, "dormitory_id", j.DormitoryID, "error", err)
	}
}

// searchFor picks a photo for a pending dish name: Hungarian query first, then the name with
// " food" without a language. Nothing suitable: status none, retried after 30 days; a
// transient failure: retried after an hour. Deleted dormitories and dormitories with the
// feature switched off are skipped. Automatic picks are not reported as downloads (Unsplash
// asks for that only when a user chooses a photo).
func (s *Service) searchFor(ctx context.Context, j job) {
	e, err := getEntry(ctx, s.pool, getActiveEntryQuery, j.DormitoryID, j.Key)
	if err != nil || e.Status != "pending" {
		return
	}
	var picked Photo
	found, transient := false, false
	for _, attempt := range []struct{ query, lang string }{{e.DisplayName, "hu"}, {e.DisplayName + " food", ""}} {
		if !s.wait(ctx) {
			return
		}
		photos, err := s.client.Search(ctx, attempt.query, attempt.lang, searchPerPage)
		if err != nil {
			s.warn(ctx, "stock photos: search failed", j, err)
			_ = retryAt(ctx, s.pool, j.DormitoryID, j.Key, s.now().UTC().Add(retryFailure))
			return
		}
		var t bool
		picked, found, t = s.firstWorking(ctx, photos)
		transient = transient || t
		if found {
			break
		}
	}
	now := s.now().UTC()
	switch {
	case found:
		err = saveAuto(ctx, s.pool, j.DormitoryID, j.Key, picked, now)
	case transient:
		err = retryAt(ctx, s.pool, j.DormitoryID, j.Key, now.Add(retryFailure))
	default:
		err = noneUntil(ctx, s.pool, j.DormitoryID, j.Key, now.Add(retryNone), now)
	}
	if err != nil {
		s.warn(ctx, "stock photos: saving the search result failed", j, err)
	}
}

// recheck verifies a saved link. A transient failure is retried later; a photo counts as gone
// only after two consecutive definite failures. Then an automatic pick is searched again and a
// moderator's choice is fetched again by ID (the links may have changed), otherwise marked
// broken; broken choices are re-checked weekly and restored when the photo is back.
func (s *Service) recheck(ctx context.Context, w work) {
	j := job{DormitoryID: w.DormitoryID, Key: w.Key}
	e, err := getEntry(ctx, s.pool, getActiveEntryQuery, w.DormitoryID, w.Key)
	if err != nil || !e.hasPhoto() || (e.Status != "auto" && e.Status != "chosen" && e.Status != "broken") {
		return
	}
	now := s.now().UTC()
	err = s.client.CheckImage(ctx, *e.ThumbURL)
	switch {
	case err == nil:
		err = checkedOK(ctx, s.pool, w.DormitoryID, w.Key, e.photo(), now)
	case !Gone(err):
		err = retryAt(ctx, s.pool, w.DormitoryID, w.Key, now.Add(retryFailure))
	case e.Status != "broken" && e.Failures == 0:
		err = goneOnce(ctx, s.pool, w.DormitoryID, w.Key, now.Add(recheckGone))
	case e.Status == "auto":
		if err = research(ctx, s.pool, w.DormitoryID, w.Key, now); err == nil {
			s.enqueue(j)
		}
	default:
		err = s.refetch(ctx, e, now)
	}
	if err != nil {
		s.warn(ctx, "stock photos: link check failed", j, err)
	}
}

// refetch looks a moderator's photo up again by ID: restored when it works, broken when it is
// gone, retried later when Unsplash cannot be reached.
func (s *Service) refetch(ctx context.Context, e entry, now time.Time) error {
	if e.UnsplashID == nil {
		return markBroken(ctx, s.pool, e.DormitoryID, e.Key, now)
	}
	if !s.wait(ctx) {
		return nil
	}
	p, err := s.client.Photo(ctx, *e.UnsplashID)
	if err == nil {
		err = s.client.CheckImage(ctx, p.ThumbURL)
	}
	switch {
	case err == nil:
		return checkedOK(ctx, s.pool, e.DormitoryID, e.Key, p, now)
	case Gone(err):
		return markBroken(ctx, s.pool, e.DormitoryID, e.Key, now)
	default:
		return retryAt(ctx, s.pool, e.DormitoryID, e.Key, now.Add(retryFailure))
	}
}

// trackChoice reports a moderator's choice to Unsplash's download_location. A failed report is
// retried in the background a few times (bounded queue and attempts).
func (s *Service) trackChoice(ctx context.Context, p Photo) {
	if p.DownloadLocation == "" || s.tryDownload(ctx, p.DownloadLocation) {
		return
	}
	s.queueDownload(download{location: p.DownloadLocation, tries: 1, next: s.now().Add(downloadRetry)})
}

// tryDownload makes one download tracking call; it reports true when nothing is left to do.
func (s *Service) tryDownload(ctx context.Context, location string) bool {
	if ok, _ := s.budget.take(); !ok {
		return false
	}
	err := s.client.TrackDownload(ctx, location)
	if err == nil || Gone(err) {
		return true
	}
	if ctx.Err() == nil {
		s.logger.WarnContext(ctx, "stock photos: download tracking failed, will retry", "error", err)
	}
	return false
}

func (s *Service) queueDownload(d download) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.downloads) < maxDownloadJobs {
		s.downloads = append(s.downloads, d)
	}
}

// retryDownloads retries the due download tracking calls.
func (s *Service) retryDownloads(ctx context.Context) {
	now := s.now()
	s.mu.Lock()
	var due, keep []download
	for _, d := range s.downloads {
		if d.next.After(now) {
			keep = append(keep, d)
		} else {
			due = append(due, d)
		}
	}
	s.downloads = keep
	s.mu.Unlock()
	for _, d := range due {
		if ctx.Err() != nil {
			s.queueDownload(d)
			continue
		}
		if s.tryDownload(ctx, d.location) {
			continue
		}
		if d.tries++; d.tries < downloadTries {
			d.next = s.now().Add(time.Duration(d.tries) * downloadRetry)
			s.queueDownload(d)
		} else {
			s.logger.WarnContext(ctx, "stock photos: download tracking given up")
		}
	}
}

// ErrBudget is returned when the instance's Unsplash budget is used up.
type ErrBudget struct{ RetryAfter time.Duration }

func (e ErrBudget) Error() string { return "stockphotos: request budget used up" }

// retryAfterSeconds renders the Retry-After header value.
func (e ErrBudget) retryAfterSeconds() string {
	return strconv.Itoa(int(e.RetryAfter.Round(time.Second).Seconds()))
}

var errDisabled = apierror.ForbiddenCode(apierror.FeatureDisabled, "Internet photos are not enabled for this dormitory.")

var errUnavailable = apierror.New(http.StatusServiceUnavailable, apierror.ServiceUnavailable, "The photo service is unavailable. Try again later.")

// moderator checks the caller (moderator or above, users only, not suspended) and the feature
// switches. Searching also spends the instance's Unsplash budget, so it needs write access.
func (s *Service) moderator(ctx context.Context, p principal.Principal, dormitoryID uuid.UUID) error {
	if _, err := authz.Access(ctx, s.pool, p, dormitoryID, authz.RoleModerator); err != nil {
		return err
	}
	if err := authz.Writable(ctx, s.pool, p, dormitoryID); err != nil {
		return err
	}
	if !s.Available() {
		return errDisabled
	}
	on, err := dormitoryEnabled(ctx, s.pool, dormitoryID)
	if err != nil {
		return err
	}
	if !on {
		return errDisabled
	}
	return nil
}

// spend uses one request of the moderators' share of the budget.
func (s *Service) spend() error {
	if ok, wait := s.budget.takeModerator(); !ok {
		return ErrBudget{RetryAfter: wait}
	}
	return nil
}

func upstream(err error) error {
	if err == nil {
		return nil
	}
	return errUnavailable
}

// Search lets a moderator browse Unsplash through the server (the key stays on the server).
func (s *Service) Search(ctx context.Context, p principal.Principal, dormitoryID uuid.UUID, query string) (SearchResult, error) {
	if err := s.moderator(ctx, p, dormitoryID); err != nil {
		return SearchResult{}, err
	}
	query = validate.Text(query)
	if n := len([]rune(query)); n < 1 || n > 200 {
		return SearchResult{}, apierror.BadRequestf("q must be 1 to 200 characters.")
	}
	if err := s.spend(); err != nil {
		return SearchResult{}, err
	}
	photos, err := s.client.Search(ctx, query, "hu", adminPerPage)
	if err == nil && len(photos) == 0 {
		if err = s.spend(); err != nil {
			return SearchResult{}, err
		}
		photos, err = s.client.Search(ctx, query, "", adminPerPage)
	}
	if err != nil {
		s.logger.WarnContext(ctx, "stock photos: moderator search failed", "error", err)
		return SearchResult{}, upstream(err)
	}
	out := SearchResult{Data: make([]Candidate, 0, len(photos))}
	for _, ph := range photos {
		out.Data = append(out.Data, Candidate{StockPhoto: *s.toContract(ph), UnsplashID: ph.ID})
	}
	return out, nil
}

// Set applies a moderator's decision for a dish name. The name must belong to a dish on one of
// the dormitory's menus (compared by Key, in Go: lower() depends on the database locale).
func (s *Service) Set(ctx context.Context, p principal.Principal, dormitoryID uuid.UUID, req SetRequest) (Entry, error) {
	if err := s.moderator(ctx, p, dormitoryID); err != nil {
		return Entry{}, err
	}
	var v validate.Collector
	name := validate.Text(req.DishName)
	v.Length("dish_name", name, 1, 200, false)
	v.OneOf("mode", req.Mode, "unsplash", "none", "auto")
	if req.Mode == "unsplash" {
		switch {
		case req.UnsplashID == nil:
			v.Add("unsplash_id", "required")
		case !idPattern.MatchString(*req.UnsplashID):
			v.Add("unsplash_id", "invalid_format")
		}
	}
	if err := v.Err(); err != nil {
		return Entry{}, err
	}
	key := Key(name)
	exists, err := dishExists(ctx, s.pool, dormitoryID, key)
	if err != nil {
		return Entry{}, err
	}
	if !exists {
		v.Add("dish_name", "invalid_value")
		return Entry{}, v.Err()
	}
	now := s.now().UTC()
	var chosen Photo
	if req.Mode == "unsplash" {
		if err := s.spend(); err != nil {
			return Entry{}, err
		}
		ph, err := s.client.Photo(ctx, *req.UnsplashID)
		if err == nil {
			err = s.client.CheckImage(ctx, ph.ThumbURL)
		}
		if Gone(err) {
			v.Add("unsplash_id", "invalid_value")
			return Entry{}, v.Err()
		}
		if err != nil {
			s.logger.WarnContext(ctx, "stock photos: photo lookup failed", "error", err)
			return Entry{}, upstream(err)
		}
		chosen = ph
	}
	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		var err error
		switch req.Mode {
		case "unsplash":
			err = upsertChosen(ctx, tx, dormitoryID, key, name, chosen, p.UserID, now)
		case "none":
			err = upsertNone(ctx, tx, dormitoryID, key, name, p.UserID, now)
		default:
			err = resetPending(ctx, tx, dormitoryID, key, name, now)
		}
		if err != nil {
			return err
		}
		meta := map[string]any{"dish_name": name, "mode": req.Mode}
		if req.Mode == "unsplash" {
			meta["unsplash_id"] = chosen.ID
		}
		e := audit.Actor(p.UserID, nil)
		did := dormitoryID
		e.DormitoryID, e.Action, e.TargetType, e.TargetID, e.Metadata = &did, "stock_photo.updated", "dormitory", &did, meta
		return audit.Write(ctx, tx, e)
	})
	if err != nil {
		return Entry{}, err
	}
	switch req.Mode {
	case "unsplash":
		s.trackChoice(ctx, chosen)
	case "auto":
		s.enqueue(job{DormitoryID: dormitoryID, Key: key})
	}
	e, err := getEntry(ctx, s.pool, getEntryQuery, dormitoryID, key)
	if err != nil {
		return Entry{}, err
	}
	out := Entry{DishName: e.DisplayName, Status: e.Status, UpdatedAt: e.UpdatedAt.UTC()}
	if e.shown() {
		out.Photo = s.toContract(e.photo())
	}
	return out, nil
}
