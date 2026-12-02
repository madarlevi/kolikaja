// SPDX-License-Identifier: AGPL-3.0-only
// Copyright (C) 2026 madarlevi

package stockphotos

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"errors"
	"io/fs"
	"log/slog"
	"net/http"
	"os"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/madarlevi/kolikaja/apps/api/internal/audit"
	"github.com/madarlevi/kolikaja/apps/api/internal/authz"
	"github.com/madarlevi/kolikaja/apps/api/internal/photos"
	"github.com/madarlevi/kolikaja/apps/api/internal/platform/apierror"
	"github.com/madarlevi/kolikaja/apps/api/internal/platform/db"
	"github.com/madarlevi/kolikaja/apps/api/internal/platform/httpx"
	"github.com/madarlevi/kolikaja/apps/api/internal/platform/validate"
	"github.com/madarlevi/kolikaja/apps/api/internal/principal"
)

// Timing of the background work.
const (
	scanInterval    = time.Minute
	recheckAfter    = 24 * time.Hour      // shown Unsplash photos: daily link check
	recheckCopy     = 30 * 24 * time.Hour // kept copies of other sources: monthly check at the source
	recheckGone     = time.Hour           // second check after a first definite failure
	recheckBroken   = 7 * 24 * time.Hour  // broken moderator choices: weekly
	retryNone       = 30 * 24 * time.Hour // nothing found: search again after 30 days
	retryFailure    = time.Hour           // transient failure: try again later
	touchEvery      = 24 * time.Hour      // last_used_at is refreshed at most daily
	cleanupAfter    = 180 * 24 * time.Hour
	cleanupEvery    = 24 * time.Hour
	orphanAge       = time.Hour // copies younger than this may still be being saved
	queueSize       = 512
	batchSize       = 20
	searchPerPage   = 10
	adminPerPage    = 30
	maxCopyTries    = 3
	downloadTries   = 5
	downloadRetry   = 10 * time.Minute
	maxDownloadJobs = 256
	// decodeBudget is the memory budget of concurrent image decodes for copies and previews.
	decodeBudget = 64 << 20
)

// StockPhoto is the contract schema StockPhoto.
type StockPhoto struct {
	Source      string  `json:"source"`
	ImageURL    string  `json:"image_url"`
	ThumbURL    string  `json:"thumb_url"`
	Width       int     `json:"width"`
	Height      int     `json:"height"`
	Color       *string `json:"color"`
	AuthorName  string  `json:"author_name"`
	AuthorURL   string  `json:"author_url"`
	PhotoURL    string  `json:"photo_url"`
	LicenseName string  `json:"license_name"`
	LicenseURL  *string `json:"license_url"`
}

// Candidate is the contract schema StockPhotoCandidate.
type Candidate struct {
	StockPhoto
	SourceID   string  `json:"source_id"`
	UnsplashID *string `json:"unsplash_id,omitempty"`
}

// SearchResult is the contract schema StockPhotoSearchResult.
type SearchResult struct {
	Data []Candidate `json:"data"`
}

// SetRequest is the contract schema SetStockPhotoRequest.
type SetRequest struct {
	DishName    string                 `json:"dish_name"`
	Mode        string                 `json:"mode"`
	Source      *string                `json:"source"`
	SourceID    *string                `json:"source_id"`
	UnsplashID  *string                `json:"unsplash_id"`
	SearchWords httpx.Optional[string] `json:"search_words"`
}

// Entry is the contract schema StockPhotoEntry.
type Entry struct {
	DishName    string      `json:"dish_name"`
	Status      string      `json:"status"`
	Photo       *StockPhoto `json:"photo"`
	SearchWords *string     `json:"search_words"`
	UpdatedAt   time.Time   `json:"updated_at"`
}

// Options configure the service. HTTPClient is replaced only in tests (one client for every
// source; the host checks stay in force).
type Options struct {
	// Unsplash access key, attribution name and budget.
	AccessKey       string
	AppName         string
	RequestsPerHour int
	// Sources are the sources the operator allows (config OfferedStockSources). nil: Unsplash
	// alone when AccessKey is set.
	Sources []string
	// Keys of the sources that need one.
	PexelsKey, PixabayKey string
	// Budgets are the API requests per hour of each source (missing: a default).
	Budgets map[string]int
	// DataDir holds the copies of sources other than Unsplash (DATA_DIR/stock).
	DataDir string
	// UserAgent identifies the software to the services ("KoliKaja/<version> (+<source URL>)").
	UserAgent  string
	HTTPClient *http.Client
	Now        func() time.Time
	Logger     *slog.Logger
}

// defaultBudgets are the requests per hour when Options.Budgets has none.
var defaultBudgets = map[string]int{SourceUnsplash: 40, SourceWikimedia: 200, SourceOpenverse: 4, SourcePexels: 150, SourcePixabay: 100}

// Service implements the dictionary, the background worker and the moderator operations.
// A nil *Service, or one without sources, offers no photos.
type Service struct {
	pool     *pgxpool.Pool
	app      string
	now      func() time.Time
	logger   *slog.Logger
	queue    *fairQueue
	sources  map[string]source
	offered  []string
	budgets  map[string]*budget
	unsplash *Client
	store    *imageStore
	proc     *photos.Processor
	signKey  []byte
	previews *previewCache
	// searches keeps moderators' search answers for an hour.
	searches *searchCache
	// previewBudget bounds the preview downloads of the whole instance per hour.
	previewBudget *budget
	slots         chan struct{}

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

// New returns the service; without sources it is a no-op.
func New(pool *pgxpool.Pool, o Options) *Service {
	if o.Now == nil {
		o.Now = time.Now
	}
	if o.Logger == nil {
		o.Logger = slog.Default()
	}
	if o.UserAgent == "" {
		o.UserAgent = "KoliKaja"
	}
	s := &Service{
		pool: pool, app: o.AppName, now: o.Now, logger: o.Logger, queue: newFairQueue(queueSize),
		sources: map[string]source{}, budgets: map[string]*budget{}, proc: photos.NewProcessor(decodeBudget),
		signKey: make([]byte, 32), previews: newPreviewCache(previewCacheBytes), slots: make(chan struct{}, previewSlots),
		previewBudget: newBudget(previewDownloadsPerHour, o.Now), searches: newSearchCache(),
	}
	_, _ = rand.Read(s.signKey)
	names := o.Sources
	if names == nil && o.AccessKey != "" {
		names = []string{SourceUnsplash}
	}
	if slices.ContainsFunc(names, func(n string) bool { return n != SourceUnsplash }) {
		store, err := openImageStore(o.DataDir)
		if err != nil {
			o.Logger.Warn("stock photos: no storage for copies; only Unsplash can be used", "error", err)
		}
		s.store = store
	}
	for _, name := range SourceNames {
		if !slices.Contains(names, name) {
			continue
		}
		var src source
		switch {
		case name == SourceUnsplash && o.AccessKey != "":
			c := newClient(o.AccessKey, o.HTTPClient)
			c.ua = o.UserAgent
			s.unsplash, src = c, c
		case s.store == nil:
		case name == SourceWikimedia:
			src = newWikimedia(o.UserAgent, o.HTTPClient)
		case name == SourceOpenverse:
			src = newOpenverse(o.UserAgent, o.HTTPClient)
		case name == SourcePexels && o.PexelsKey != "":
			src = newPexels(o.PexelsKey, o.UserAgent, o.HTTPClient)
		case name == SourcePixabay && o.PixabayKey != "":
			src = newPixabay(o.PixabayKey, o.UserAgent, o.HTTPClient)
		}
		if src == nil {
			continue
		}
		perHour := o.Budgets[name]
		if name == SourceUnsplash && perHour == 0 {
			perHour = o.RequestsPerHour
		}
		if perHour <= 0 {
			perHour = defaultBudgets[name]
		}
		s.sources[name], s.budgets[name] = src, newBudget(perHour, o.Now)
		s.offered = append(s.offered, name)
	}
	return s
}

// Close releases the storage of kept copies (after Run has returned).
func (s *Service) Close() error {
	if s == nil || s.store == nil {
		return nil
	}
	return s.store.close()
}

// Available reports whether the instance offers internet photos.
func (s *Service) Available() bool { return s != nil && len(s.sources) > 0 }

// Sources returns the sources the instance offers, in the contract's order.
func (s *Service) Sources() []string {
	if s == nil {
		return []string{}
	}
	return append([]string{}, s.offered...)
}

// effective is the dormitory's source list limited to the sources the instance offers.
func (s *Service) effective(ds dormitorySettings) []string {
	var out []string
	for _, src := range ds.Sources {
		if s.sources[src] != nil && !slices.Contains(out, src) {
			out = append(out, src)
		}
	}
	return out
}

func (s *Service) toContract(dormitoryID uuid.UUID, p Photo, imageID *uuid.UUID) *StockPhoto {
	out := &StockPhoto{
		Source: p.Source, Width: p.Width, Height: p.Height, Color: p.Color, AuthorName: p.AuthorName,
		LicenseName: p.LicenseName, LicenseURL: p.LicenseURL,
	}
	if p.Source == SourceUnsplash {
		out.ImageURL, out.ThumbURL = p.ImageURL, p.ThumbURL
		out.AuthorURL, out.PhotoURL = attribution(s.app, p.AuthorUsername, p.PageURL)
		if out.LicenseName == "" {
			out.LicenseName, out.LicenseURL = unsplashLicense, ptr(unsplashLicenseURL)
		}
		return out
	}
	if imageID == nil {
		return nil
	}
	out.ImageURL, out.ThumbURL = imagePath(dormitoryID, *imageID, "medium"), imagePath(dormitoryID, *imageID, "thumb")
	out.AuthorURL, out.PhotoURL = p.AuthorURL, p.PageURL
	return out
}

// Lookup returns the photos of the given dish names (keyed by Key) for a dormitory: only when
// the instance offers them and the dormitory has them switched on, and only from the sources the
// dormitory enabled. Unknown names (and automatic picks of a source switched off since) are
// queued for the background search; the call itself never contacts a source. It refreshes the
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
	ds, entries, err := lookup(ctx, q, dormitoryID, keys)
	if err != nil || !ds.Enabled {
		return nil, err
	}
	eff := s.effective(ds)
	if len(eff) == 0 {
		return nil, nil
	}
	now := s.now().UTC()
	out := map[string]*StockPhoto{}
	var missKeys, missNames, stale, again []string
	for _, k := range keys {
		e, ok := entries[k]
		if !ok {
			missKeys, missNames = append(missKeys, k), append(missNames, display[k])
			continue
		}
		if e.LastUsedAt == nil || e.LastUsedAt.Before(now.Add(-touchEvery)) {
			stale = append(stale, k)
		}
		switch {
		case !e.shown():
		case slices.Contains(eff, e.Source):
			if p := s.toContract(dormitoryID, e.photo(), e.ImageID); p != nil {
				out[k] = p
			}
		case e.Status == "auto":
			again = append(again, k)
		}
	}
	if len(stale) > 0 {
		if err := touch(ctx, q, dormitoryID, stale, now); err != nil {
			return out, err
		}
	}
	for _, k := range again {
		if err := research(ctx, q, dormitoryID, k, now); err != nil {
			return out, err
		}
		s.enqueue(job{DormitoryID: dormitoryID, Key: k})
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

// Run processes searches, checks, download tracking retries and the cleanup until ctx ends. It
// never blocks requests.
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
	if _, err := cleanup(ctx, s.pool, s.now().UTC().Add(-cleanupAfter)); err != nil {
		return err
	}
	return s.sweep(ctx)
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
	if err := s.sweep(ctx); err != nil && ctx.Err() == nil {
		s.logger.WarnContext(ctx, "stock photos: removing unused copies failed", "error", err)
	}
}

// sweep removes kept copies no entry uses any more (replaced, switched off, cleaned up).
func (s *Service) sweep(ctx context.Context) error {
	if s.store == nil {
		return nil
	}
	ids, err := s.store.older(s.now().Add(-orphanAge))
	if err != nil || len(ids) == 0 {
		return err
	}
	used, err := referenced(ctx, s.pool, ids)
	if err != nil {
		return err
	}
	var errs []error
	for _, id := range ids {
		if !used[id] {
			errs = append(errs, s.store.remove(id))
		}
	}
	return errors.Join(errs...)
}

// release removes copies that no entry uses any more (after a replacement).
func (s *Service) release(ctx context.Context, ids ...*uuid.UUID) {
	if s.store == nil {
		return
	}
	var list []uuid.UUID
	for _, id := range ids {
		if id != nil {
			list = append(list, *id)
		}
	}
	if len(list) == 0 {
		return
	}
	used, err := referenced(ctx, s.pool, list)
	if err != nil {
		return // the daily sweep removes them
	}
	for _, id := range list {
		if !used[id] {
			if err := s.store.remove(id); err != nil {
				s.logger.WarnContext(ctx, "stock photos: removing a copy failed", "error", err)
			}
		}
	}
}

// scanErr processes one batch of due searches and checks and reports how many it found.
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

func (s *Service) warn(ctx context.Context, msg string, j job, err error) {
	if ctx.Err() == nil {
		s.logger.WarnContext(ctx, msg, "dormitory_id", j.DormitoryID, "error", err)
	}
}

// attempt is one search of the automatic pick. match, when set, must match the photo's title
// (see titleMatches): relevance alone is not enough for Wikimedia Commons (an encyclopedia's
// media archive, not a stock photo site) and for searches with the Hungarian name.
type attempt struct{ src, query, lang, match string }

// plan returns the searches for a dish name in order (docs/DECISIONS.md T-74): the moderator's
// search words on every enabled source; otherwise the glossary translation on every enabled
// source in the dormitory's order. Wikimedia Commons results must match the words in their
// title. Without a translation Wikimedia Commons is not searched; Unsplash gets the Hungarian
// name and "<name> food", Openverse the name (title match).
func plan(name string, words *string, eff []string) []attempt {
	query := ""
	switch tr, ok := Translate(name); {
	case words != nil:
		query = *words
	case ok:
		query = tr
	}
	var out []attempt
	if query != "" {
		for _, src := range eff {
			a := attempt{src: src, query: query}
			if src == SourceWikimedia {
				a.match = query
			}
			out = append(out, a)
		}
		return out
	}
	if slices.Contains(eff, SourceUnsplash) {
		out = append(out, attempt{src: SourceUnsplash, query: name, lang: "hu"},
			attempt{src: SourceUnsplash, query: name + " food"})
	}
	if slices.Contains(eff, SourceOpenverse) {
		out = append(out, attempt{src: SourceOpenverse, query: name, match: name})
	}
	return out
}

// candidates keeps photos of at least minWidth pixels (whose title matches match, when set) and
// puts landscape photos first, keeping the source's order otherwise.
func candidates(list []Photo, match string) []Photo {
	out := make([]Photo, 0, len(list))
	for _, p := range list {
		if p.Width < minWidth {
			continue
		}
		if match != "" && !titleMatches(p.Title, match) {
			continue
		}
		out = append(out, p)
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Width >= out[i].Height && out[j].Width < out[j].Height })
	return out
}

// titleMatches reports whether every word of query (of at least three letters) starts a word of
// the title, ignoring case: "goulash soup" matches "Goulash soups in
// Szeged", not "Soup kitchen".
func titleMatches(title, query string) bool {
	tw := strings.FieldsFunc(Key(title), notLetterOrDigit)
	found := false
	for _, q := range strings.FieldsFunc(Key(query), notLetterOrDigit) {
		if len([]rune(q)) < 3 {
			continue
		}
		if !slices.ContainsFunc(tw, func(w string) bool { return strings.HasPrefix(w, q) }) {
			return false
		}
		found = true
	}
	return found
}

func notLetterOrDigit(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) }

// searchFor picks a photo for a pending dish name (see plan). Nothing suitable: status none,
// retried after 30 days; a transient failure or a used-up budget: retried after an hour.
// Deleted dormitories and dormitories with the feature switched off are skipped. An automatic
// Unsplash pick is reported to Unsplash's download endpoint like a moderator's choice: the photo
// is used as the dish's picture (Unsplash API guidelines, docs/DECISIONS.md T-76).
func (s *Service) searchFor(ctx context.Context, j job) {
	e, err := getEntry(ctx, s.pool, getActiveEntryQuery, j.DormitoryID, j.Key)
	if err != nil || e.Status != "pending" {
		return
	}
	ds, err := loadSettings(ctx, s.pool, j.DormitoryID)
	eff := s.effective(ds)
	if err != nil || !ds.Enabled || len(eff) == 0 {
		return
	}
	transient := false
	for _, a := range plan(e.DisplayName, e.SearchWords, eff) {
		if ctx.Err() != nil {
			return
		}
		if ok, _ := s.budgets[a.src].take(); !ok {
			transient = true
			continue
		}
		list, err := s.sources[a.src].Search(ctx, a.query, a.lang, searchPerPage)
		if err != nil {
			s.warn(ctx, "stock photos: search failed", j, err)
			transient = true
			continue
		}
		picked, imageID, found, t := s.pickWorking(ctx, candidates(list, a.match))
		transient = transient || t
		if !found {
			continue
		}
		saved, err := saveAuto(ctx, s.pool, j.DormitoryID, j.Key, picked, imageID, s.now().UTC())
		if err != nil {
			s.warn(ctx, "stock photos: saving the search result failed", j, err)
		}
		if !saved {
			s.release(ctx, imageID)
		} else if picked.Source == SourceUnsplash {
			s.trackChoice(ctx, picked)
		}
		return
	}
	now := s.now().UTC()
	if transient {
		err = retryAt(ctx, s.pool, j.DormitoryID, j.Key, now.Add(retryFailure))
	} else {
		err = noneUntil(ctx, s.pool, j.DormitoryID, j.Key, now.Add(retryNone), now)
	}
	if err != nil {
		s.warn(ctx, "stock photos: saving the search result failed", j, err)
	}
}

// pickWorking returns the first candidate whose image works: an Unsplash link that loads, or a
// copy of another source's image that the server downloaded and re-encoded (at most
// maxCopyTries downloads). transient reports a failure that was not definite.
func (s *Service) pickWorking(ctx context.Context, list []Photo) (Photo, *uuid.UUID, bool, bool) {
	transient, tries := false, 0
	for _, p := range list {
		if p.Source == SourceUnsplash {
			err := s.unsplash.CheckImage(ctx, p.ThumbURL)
			if err == nil {
				return p, nil, true, transient
			}
			transient = transient || !Gone(err)
			continue
		}
		if tries >= maxCopyTries {
			break
		}
		tries++
		id, w, h, err := s.copyImage(ctx, p)
		if err == nil {
			p.Width, p.Height = w, h
			return p, &id, true, transient
		}
		transient = transient || !Gone(err)
	}
	return Photo{}, nil, false, transient
}

// copyImage downloads a photo of a source other than Unsplash, re-encodes it and keeps the
// variants in the data volume.
func (s *Service) copyImage(ctx context.Context, p Photo) (uuid.UUID, int, int, error) {
	src := s.sources[p.Source]
	if src == nil || s.store == nil || p.Source == SourceUnsplash {
		return uuid.Nil, 0, 0, ErrUnusable
	}
	data, err := src.Image(ctx, p.ImageURL)
	if err != nil {
		return uuid.Nil, 0, 0, err
	}
	out, err := process(ctx, s.proc, data)
	if err != nil {
		return uuid.Nil, 0, 0, err
	}
	id, err := uuid.NewV7()
	if err != nil {
		return uuid.Nil, 0, 0, err
	}
	if err := s.store.save(id, out.Files); err != nil {
		_ = s.store.remove(id)
		return uuid.Nil, 0, 0, err
	}
	return id, out.Width, out.Height, nil
}

// errNoBudget: the source's budget is used up; the check is retried later.
var errNoBudget = errors.New("stockphotos: budget used up")

// verify checks a saved photo at its source: Unsplash links must load (refetch: the photo is
// looked up again by ID first, its links may have changed); other sources must still list the
// photo with an accepted license, and a missing copy is downloaded again.
func (s *Service) verify(ctx context.Context, e entry, refetch bool) (Photo, *uuid.UUID, error) {
	p := e.photo()
	if e.Source == SourceUnsplash {
		if refetch {
			if ok, _ := s.budgets[SourceUnsplash].take(); !ok {
				return Photo{}, nil, errNoBudget
			}
			var err error
			if p, err = s.unsplash.Photo(ctx, p.ID); err != nil {
				return Photo{}, nil, err
			}
		}
		return p, nil, s.unsplash.CheckImage(ctx, p.ThumbURL)
	}
	if ok, _ := s.budgets[e.Source].take(); !ok {
		return Photo{}, nil, errNoBudget
	}
	fresh, err := s.sources[e.Source].Photo(ctx, p.ID)
	if err != nil {
		return Photo{}, nil, err
	}
	fresh.Width, fresh.Height = p.Width, p.Height
	if e.ImageID != nil && s.store.exists(*e.ImageID) {
		return fresh, e.ImageID, nil
	}
	id, w, h, err := s.copyImage(ctx, fresh)
	if err != nil {
		return Photo{}, nil, err
	}
	fresh.Width, fresh.Height = w, h
	return fresh, &id, nil
}

// recheck verifies a saved photo. A transient failure is retried later; a photo counts as gone
// only after two consecutive definite failures. Then an automatic pick is searched again and a
// moderator's Unsplash choice is fetched again by ID, otherwise marked broken; broken choices
// are re-checked weekly and restored when the photo is back. Photos of a source the instance no
// longer offers are searched again (automatic) or left alone (moderator's choice, not shown).
func (s *Service) recheck(ctx context.Context, w work) {
	j := job{DormitoryID: w.DormitoryID, Key: w.Key}
	e, err := getEntry(ctx, s.pool, getActiveEntryQuery, w.DormitoryID, w.Key)
	if err != nil || !e.hasPhoto() || (e.Status != "auto" && e.Status != "chosen" && e.Status != "broken") {
		return
	}
	now := s.now().UTC()
	if s.sources[e.Source] == nil {
		if e.Status == "auto" {
			if err = research(ctx, s.pool, w.DormitoryID, w.Key, now); err == nil {
				s.enqueue(j)
			}
		} else {
			err = retryAt(ctx, s.pool, w.DormitoryID, w.Key, now.Add(recheckBroken))
		}
		if err != nil {
			s.warn(ctx, "stock photos: check failed", j, err)
		}
		return
	}
	p, imageID, err := s.verify(ctx, e, e.Status == "broken")
	switch {
	case err == nil:
		if err = checkedOK(ctx, s.pool, w.DormitoryID, w.Key, p, imageID, now); err == nil && imageID != e.ImageID {
			s.release(ctx, e.ImageID)
		}
	case !Gone(err):
		err = retryAt(ctx, s.pool, w.DormitoryID, w.Key, now.Add(retryFailure))
	case e.Status != "broken" && e.Failures == 0:
		err = goneOnce(ctx, s.pool, w.DormitoryID, w.Key, now.Add(recheckGone))
	case e.Status == "auto":
		if err = research(ctx, s.pool, w.DormitoryID, w.Key, now); err == nil {
			s.release(ctx, e.ImageID)
			s.enqueue(j)
		}
	case e.Source == SourceUnsplash && e.Status == "chosen":
		err = s.refetch(ctx, e, now)
	default:
		err = markBroken(ctx, s.pool, w.DormitoryID, w.Key, now)
	}
	if err != nil {
		s.warn(ctx, "stock photos: check failed", j, err)
	}
}

// refetch looks a moderator's Unsplash photo up again by ID: restored when it works, broken
// when it is gone, retried later when Unsplash cannot be reached.
func (s *Service) refetch(ctx context.Context, e entry, now time.Time) error {
	p, _, err := s.verify(ctx, e, true)
	switch {
	case err == nil:
		return checkedOK(ctx, s.pool, e.DormitoryID, e.Key, p, nil, now)
	case Gone(err):
		return markBroken(ctx, s.pool, e.DormitoryID, e.Key, now)
	default:
		return retryAt(ctx, s.pool, e.DormitoryID, e.Key, now.Add(retryFailure))
	}
}

// trackChoice reports the use of an Unsplash photo (a moderator's choice or an automatic pick) to
// Unsplash's download_location. A failed report is
// retried in the background a few times (bounded queue and attempts).
func (s *Service) trackChoice(ctx context.Context, p Photo) {
	if p.DownloadLocation == "" || s.tryDownload(ctx, p.DownloadLocation) {
		return
	}
	s.queueDownload(download{location: p.DownloadLocation, tries: 1, next: s.now().Add(downloadRetry)})
}

// tryDownload makes one download tracking call; it reports true when nothing is left to do.
func (s *Service) tryDownload(ctx context.Context, location string) bool {
	if s.unsplash == nil {
		return true
	}
	if ok, _ := s.budgets[SourceUnsplash].take(); !ok {
		return false
	}
	err := s.unsplash.TrackDownload(ctx, location)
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

// ErrBudget is returned when the instance's budget of a source is used up.
type ErrBudget struct{ RetryAfter time.Duration }

func (e ErrBudget) Error() string { return "stockphotos: request budget used up" }

// retryAfterSeconds renders the Retry-After header value.
func (e ErrBudget) retryAfterSeconds() string {
	return strconv.Itoa(int(e.RetryAfter.Round(time.Second).Seconds()))
}

var errDisabled = apierror.ForbiddenCode(apierror.FeatureDisabled, "Internet photos are not enabled for this dormitory.")

var errSourceOff = apierror.ForbiddenCode(apierror.FeatureDisabled, "This photo source is not enabled for this dormitory.")

var errUnavailable = apierror.New(http.StatusServiceUnavailable, apierror.ServiceUnavailable, "The photo service is unavailable. Try again later.")

// moderator checks the caller (moderator or above, users only, not suspended) and the feature
// switches, and returns the dormitory's usable sources. Searching spends the instance's
// budgets, so it needs write access.
func (s *Service) moderator(ctx context.Context, p principal.Principal, dormitoryID uuid.UUID) ([]string, error) {
	if _, err := authz.Access(ctx, s.pool, p, dormitoryID, authz.RoleModerator); err != nil {
		return nil, err
	}
	if err := authz.Writable(ctx, s.pool, p, dormitoryID); err != nil {
		return nil, err
	}
	if !s.Available() {
		return nil, errDisabled
	}
	ds, err := loadSettings(ctx, s.pool, dormitoryID)
	if err != nil {
		return nil, err
	}
	eff := s.effective(ds)
	if !ds.Enabled || len(eff) == 0 {
		return nil, errDisabled
	}
	return eff, nil
}

// spend uses one request of the moderators' share of a source's budget.
func (s *Service) spend(src string) error {
	if ok, wait := s.budgets[src].takeModerator(); !ok {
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

// pickSource resolves the requested source: unknown names are a bad request, sources that are
// not usable in the dormitory are refused; empty means the dormitory's first source.
func pickSource(requested string, eff []string) (string, error) {
	if requested == "" {
		return eff[0], nil
	}
	if !slices.Contains(SourceNames, requested) {
		return "", apierror.BadRequestf("Unknown photo source.")
	}
	if !slices.Contains(eff, requested) {
		return "", errSourceOff
	}
	return requested, nil
}

// Search lets a moderator browse one source through the server (keys stay on the server).
// Unsplash is searched in Hungarian first; the other sources with the query and then its
// glossary translation.
func (s *Service) Search(ctx context.Context, p principal.Principal, dormitoryID uuid.UUID, query, source string) (SearchResult, error) {
	eff, err := s.moderator(ctx, p, dormitoryID)
	if err != nil {
		return SearchResult{}, err
	}
	query = validate.Text(query)
	if n := len([]rune(query)); n < 1 || n > 200 {
		return SearchResult{}, apierror.BadRequestf("q must be 1 to 200 characters.")
	}
	src, err := pickSource(source, eff)
	if err != nil {
		return SearchResult{}, err
	}
	tries := []attempt{{src: src, query: query, lang: "hu"}, {src: src, query: query}}
	if src != SourceUnsplash {
		tries = tries[:1]
		tries[0].lang = ""
		if tr, ok := Translate(query); ok && tr != query {
			tries = append(tries, attempt{src: src, query: tr})
		}
	}
	var list []Photo
	for _, a := range tries {
		if cached, ok := s.searches.get(src, a.lang, a.query, s.now()); ok {
			if list = cached; len(list) > 0 {
				break
			}
			continue
		}
		if err = s.spend(src); err != nil {
			return SearchResult{}, err
		}
		if list, err = s.sources[src].Search(ctx, a.query, a.lang, adminPerPage); err != nil {
			break
		}
		s.searches.put(src, a.lang, a.query, list, s.now())
		if len(list) > 0 {
			break
		}
	}
	if err != nil {
		s.logger.WarnContext(ctx, "stock photos: moderator search failed", "source", sourceLabel(src), "error", err)
		return SearchResult{}, upstream(err)
	}
	out := SearchResult{Data: make([]Candidate, 0, len(list))}
	for _, ph := range list {
		c := Candidate{SourceID: ph.ID}
		if ph.Source == SourceUnsplash {
			c.StockPhoto = *s.toContract(dormitoryID, ph, nil)
			c.UnsplashID = ptr(ph.ID)
		} else {
			preview := s.previewURL(dormitoryID, ph)
			if preview == "" {
				continue
			}
			c.StockPhoto = StockPhoto{
				Source: ph.Source, ImageURL: preview, ThumbURL: preview, Width: ph.Width, Height: ph.Height, Color: ph.Color,
				AuthorName: ph.AuthorName, AuthorURL: ph.AuthorURL, PhotoURL: ph.PageURL, LicenseName: ph.LicenseName,
				LicenseURL: ph.LicenseURL,
			}
		}
		out.Data = append(out.Data, c)
	}
	return out, nil
}

var sourceIDPattern = regexp.MustCompile(`^[A-Za-z0-9_.:-]{1,128}$`)

// Set applies a moderator's decision for a dish name. The name must belong to a dish on one of
// the dormitory's menus (compared by Key, in Go: lower() depends on the database locale).
func (s *Service) Set(ctx context.Context, p principal.Principal, dormitoryID uuid.UUID, req SetRequest) (Entry, error) {
	eff, err := s.moderator(ctx, p, dormitoryID)
	if err != nil {
		return Entry{}, err
	}
	var v validate.Collector
	name := validate.Text(req.DishName)
	v.Length("dish_name", name, 1, 200, false)
	v.OneOf("mode", req.Mode, "photo", "unsplash", "none", "auto")
	src, id, idField := "", "", "source_id"
	switch req.Mode {
	case "unsplash":
		src, idField = SourceUnsplash, "unsplash_id"
		switch {
		case req.UnsplashID == nil:
			v.Add("unsplash_id", "required")
		case !idPattern.MatchString(*req.UnsplashID):
			v.Add("unsplash_id", "invalid_format")
		default:
			id = *req.UnsplashID
		}
	case "photo":
		switch {
		case req.Source == nil:
			v.Add("source", "required")
		case !slices.Contains(SourceNames, *req.Source):
			v.Add("source", "invalid_value")
		default:
			src = *req.Source
		}
		switch {
		case req.SourceID == nil:
			v.Add("source_id", "required")
		case !sourceIDPattern.MatchString(*req.SourceID):
			v.Add("source_id", "invalid_format")
		default:
			id = *req.SourceID
		}
	}
	var words *string
	if req.SearchWords.Set {
		if req.Mode != "auto" {
			v.Add("search_words", "not_allowed")
		} else if !req.SearchWords.Null {
			w := validate.Text(req.SearchWords.Value)
			v.Length("search_words", w, 1, 100, false)
			words = &w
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
	var imageID *uuid.UUID
	if src != "" {
		if !slices.Contains(eff, src) {
			return Entry{}, errSourceOff
		}
		// A photo from a recent search answer is used as it is; otherwise it is looked up at the source.
		var cached bool
		if chosen, cached = s.searches.photo(src, id, s.now()); !cached {
			if err := s.spend(src); err != nil {
				return Entry{}, err
			}
			chosen, err = s.sources[src].Photo(ctx, id)
		}
		if err == nil && src == SourceUnsplash {
			err = s.unsplash.CheckImage(ctx, chosen.ThumbURL)
		} else if err == nil {
			var img uuid.UUID
			var w, h int
			if img, w, h, err = s.copyImage(ctx, chosen); err == nil {
				imageID, chosen.Width, chosen.Height = &img, w, h
			}
		}
		if Gone(err) {
			v.Add(idField, "invalid_value")
			return Entry{}, v.Err()
		}
		if err != nil {
			s.logger.WarnContext(ctx, "stock photos: photo lookup failed", "source", sourceLabel(src), "error", err)
			return Entry{}, upstream(err)
		}
	}
	var old *uuid.UUID
	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if prev, err := getEntry(ctx, tx, getEntryQuery, dormitoryID, key); err == nil {
			old = prev.ImageID
		}
		var err error
		switch req.Mode {
		case "unsplash", "photo":
			err = upsertChosen(ctx, tx, dormitoryID, key, name, chosen, imageID, p.UserID, now)
		case "none":
			err = upsertNone(ctx, tx, dormitoryID, key, name, p.UserID, now)
		default:
			err = resetPending(ctx, tx, dormitoryID, key, name, now, req.SearchWords.Set, words)
		}
		if err != nil {
			return err
		}
		meta := map[string]any{"dish_name": name, "mode": req.Mode}
		if src != "" {
			meta["source"], meta["source_id"] = src, chosen.ID
		}
		if req.SearchWords.Set {
			meta["search_words_changed"] = true
		}
		e := audit.Actor(p.UserID, nil)
		did := dormitoryID
		e.DormitoryID, e.Action, e.TargetType, e.TargetID, e.Metadata = &did, "stock_photo.updated", "dormitory", &did, meta
		return audit.Write(ctx, tx, e)
	})
	if err != nil {
		s.release(ctx, imageID)
		return Entry{}, err
	}
	s.release(ctx, old)
	switch {
	case src == SourceUnsplash:
		s.trackChoice(ctx, chosen)
	case req.Mode == "auto":
		s.enqueue(job{DormitoryID: dormitoryID, Key: key})
	}
	e, err := getEntry(ctx, s.pool, getEntryQuery, dormitoryID, key)
	if err != nil {
		return Entry{}, err
	}
	out := Entry{DishName: e.DisplayName, Status: e.Status, SearchWords: e.SearchWords, UpdatedAt: e.UpdatedAt.UTC()}
	if e.shown() && slices.Contains(eff, e.Source) {
		out.Photo = s.toContract(dormitoryID, e.photo(), e.ImageID)
	}
	return out, nil
}

// Image opens a variant of a kept copy for a member of the dormitory whose shown entry uses it:
// the dormitory has photos and internet photos on and the source enabled, and the instance still
// offers the source.
// The caller closes the file.
func (s *Service) Image(ctx context.Context, p principal.Principal, dormitoryID, imageID uuid.UUID, variant string) (*os.File, error) {
	if _, err := authz.Access(ctx, s.pool, p, dormitoryID, authz.RoleMember); err != nil {
		return nil, err
	}
	if !validImageVariant(variant) || s.store == nil {
		return nil, apierror.ErrNotFound
	}
	srcs, err := shownImageSources(ctx, s.pool, dormitoryID, imageID)
	if err != nil {
		return nil, err
	}
	if !slices.ContainsFunc(srcs, func(src string) bool { return s.sources[src] != nil }) {
		return nil, apierror.ErrNotFound
	}
	f, err := s.store.open(imageID, variant)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, apierror.ErrNotFound
	}
	return f, err
}

// Preview fetches and re-encodes the thumbnail of a search candidate for a moderator. Only links
// this server signed for this dormitory within the last hour are fetched (404 otherwise).
func (s *Service) Preview(ctx context.Context, p principal.Principal, dormitoryID uuid.UUID, rawURL, expires, sig string) ([]byte, error) {
	if _, err := authz.Access(ctx, s.pool, p, dormitoryID, authz.RoleModerator); err != nil {
		return nil, err
	}
	src, ok := sourceOfImage(rawURL)
	if !ok || !s.Available() || s.sources[src] == nil {
		return nil, apierror.ErrNotFound
	}
	exp, err := strconv.ParseInt(expires, 10, 64)
	if err != nil || exp < s.now().Unix() || exp > s.now().Add(previewTTL+time.Minute).Unix() {
		return nil, apierror.ErrNotFound
	}
	if !hmac.Equal([]byte(sig), []byte(s.previewSig(dormitoryID, src, rawURL, exp))) {
		return nil, apierror.ErrNotFound
	}
	return s.previewImage(ctx, src, rawURL)
}

// previewImage returns the re-encoded thumbnail of a signed preview link: from the cache, or
// downloaded (one of a few at a time, counted against the instance's preview budget) and cached
// for an hour.
func (s *Service) previewImage(ctx context.Context, src, rawURL string) ([]byte, error) {
	key := previewKey(src, rawURL)
	if img, ok := s.previews.get(key, s.now()); ok {
		return img, nil
	}
	select {
	case s.slots <- struct{}{}:
		defer func() { <-s.slots }()
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	// Another request may have fetched it while this one waited.
	if img, ok := s.previews.get(key, s.now()); ok {
		return img, nil
	}
	if ok, wait := s.previewBudget.takeModerator(); !ok {
		return nil, ErrBudget{RetryAfter: wait}
	}
	data, err := s.sources[src].Image(ctx, rawURL)
	if Gone(err) {
		return nil, apierror.ErrNotFound
	}
	if err != nil {
		return nil, upstream(err)
	}
	out, err := process(ctx, s.proc, data)
	if Gone(err) {
		return nil, apierror.ErrNotFound
	}
	if err != nil {
		return nil, upstream(err)
	}
	img := out.Files["thumb"]
	s.previews.put(key, img, s.now())
	return img, nil
}
