// SPDX-License-Identifier: AGPL-3.0-only
// Copyright (C) 2026 madarlevi

package stockphotos

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"image/jpeg"
	"io/fs"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"time"

	"github.com/google/uuid"

	"github.com/madarlevi/kolikaja/apps/api/internal/photos"
)

// Variants of a kept internet photo (a subset of the user photo variants).
var imageVariants = []string{"medium", "thumb"}

func validImageVariant(v string) bool { return v == "medium" || v == "thumb" }

// imageStore keeps copies of photos from sources other than Unsplash in
// DATA_DIR/stock/<imageId>/<variant>.jpg (docs/DECISIONS.md T-74). Paths are built from server
// IDs and fixed variant names only, and all access goes through an os.Root.
type imageStore struct {
	root *os.Root
}

func openImageStore(dataDir string) (*imageStore, error) {
	if dataDir == "" {
		return nil, errors.New("stockphotos: DATA_DIR is not set")
	}
	dir := filepath.Join(dataDir, "stock")
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return nil, fmt.Errorf("stockphotos: create %s: %w", dir, err)
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, fmt.Errorf("stockphotos: open %s: %w", dir, err)
	}
	return &imageStore{root: root}, nil
}

// save writes the variants (temporary name, sync, rename: readers never see partial files).
func (s *imageStore) save(id uuid.UUID, files map[string][]byte) error {
	dir := id.String()
	if err := s.root.MkdirAll(dir, 0o750); err != nil {
		return fmt.Errorf("stockphotos: mkdir: %w", err)
	}
	for _, name := range imageVariants {
		data, ok := files[name]
		if !ok {
			return fmt.Errorf("stockphotos: variant %s missing", name)
		}
		final := path.Join(dir, name+".jpg")
		tmp := final + ".tmp"
		f, err := s.root.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o640)
		if err != nil {
			return fmt.Errorf("stockphotos: create: %w", err)
		}
		_, werr := f.Write(data)
		serr := f.Sync()
		cerr := f.Close()
		if err := errors.Join(werr, serr, cerr); err != nil {
			_ = s.root.Remove(tmp)
			return fmt.Errorf("stockphotos: write: %w", err)
		}
		if err := s.root.Rename(tmp, final); err != nil {
			_ = s.root.Remove(tmp)
			return fmt.Errorf("stockphotos: rename: %w", err)
		}
	}
	return nil
}

func (s *imageStore) close() error { return s.root.Close() }

func (s *imageStore) open(id uuid.UUID, variant string) (*os.File, error) {
	if !validImageVariant(variant) {
		return nil, fs.ErrNotExist
	}
	return s.root.Open(path.Join(id.String(), variant+".jpg"))
}

func (s *imageStore) exists(id uuid.UUID) bool {
	_, err := s.root.Stat(path.Join(id.String(), "thumb.jpg"))
	return err == nil
}

// remove deletes an image's directory.
func (s *imageStore) remove(id uuid.UUID) error {
	var errs []error
	for _, v := range imageVariants {
		for _, name := range []string{v + ".jpg", v + ".jpg.tmp"} {
			if err := s.root.Remove(path.Join(id.String(), name)); err != nil && !errors.Is(err, fs.ErrNotExist) {
				errs = append(errs, err)
			}
		}
	}
	if err := s.root.Remove(id.String()); err != nil && !errors.Is(err, fs.ErrNotExist) {
		errs = append(errs, err)
	}
	return errors.Join(errs...)
}

// older lists the image directories last changed before t.
func (s *imageStore) older(t time.Time) ([]uuid.UUID, error) {
	entries, err := fs.ReadDir(s.root.FS(), ".")
	if err != nil {
		return nil, err
	}
	var out []uuid.UUID
	for _, e := range entries {
		id, err := uuid.Parse(e.Name())
		if err != nil || !e.IsDir() || id.String() != e.Name() {
			continue
		}
		info, err := e.Info()
		if err == nil && info.ModTime().Before(t) {
			out = append(out, id)
		}
	}
	return out, nil
}

// process re-encodes downloaded bytes through the user photo pipeline (type sniffing, decode
// budget, no metadata) and keeps the medium and thumb variants.
func process(ctx context.Context, proc *photos.Processor, data []byte) (photos.Processed, error) {
	ct := photos.Sniff(data)
	if ct == "" {
		return photos.Processed{}, ErrUnusable
	}
	out, err := proc.Process(ctx, data, ct)
	if errors.Is(err, photos.ErrUnsupported) || errors.Is(err, photos.ErrRejected) {
		return photos.Processed{}, ErrUnusable
	}
	if err != nil {
		return photos.Processed{}, err
	}
	delete(out.Files, "large")
	// Width and Height of the kept medium variant (the processor reports the large one).
	cfg, err := jpeg.DecodeConfig(bytes.NewReader(out.Files["medium"]))
	if err != nil {
		return photos.Processed{}, fmt.Errorf("stockphotos: medium variant: %w", err)
	}
	out.Width, out.Height = cfg.Width, cfg.Height
	return out, nil
}

// Preview links: a moderator's browser loads search previews of sources other than Unsplash
// through the server. The link carries the source's thumbnail URL and is signed with a key that
// lives only in memory, so the server fetches only URLs it handed out itself (and only for an
// hour, and only from the source's image hosts).
const previewTTL = time.Hour

func (s *Service) previewSig(dormitoryID uuid.UUID, src, rawURL string, expires int64) string {
	m := hmac.New(sha256.New, s.signKey)
	m.Write([]byte(dormitoryID.String() + "\n" + src + "\n" + rawURL + "\n" + strconv.FormatInt(expires, 10)))
	return base64.RawURLEncoding.EncodeToString(m.Sum(nil))
}

// previewURL returns the same-origin preview path of a candidate, or "" when it would be too long.
func (s *Service) previewURL(dormitoryID uuid.UUID, p Photo) string {
	expires := s.now().Add(previewTTL).Unix()
	q := url.Values{}
	q.Set("u", p.ThumbURL)
	q.Set("e", strconv.FormatInt(expires, 10))
	q.Set("sig", s.previewSig(dormitoryID, p.Source, p.ThumbURL, expires))
	out := "/api/v1/dormitories/" + dormitoryID.String() + "/stock-photos/preview?" + q.Encode()
	if len(out) > maxURLLength {
		return ""
	}
	return out
}

func imagePath(dormitoryID, imageID uuid.UUID, variant string) string {
	return "/api/v1/dormitories/" + dormitoryID.String() + "/stock-images/" + imageID.String() + "/" + variant
}

// imageSourceHosts maps the hosts previews are fetched from to their source.
var imageSourceHosts = map[string]string{
	wikimediaImageHost: SourceWikimedia,
	openverseHost:      SourceOpenverse,
	pexelsImageHost:    SourcePexels,
	pixabayHost:        SourcePixabay,
	pixabayCDNHost:     SourcePixabay,
}

// sourceOfImage returns the source whose image host serves rawURL.
func sourceOfImage(rawURL string) (string, bool) {
	u, ok := allowedHostAny(rawURL)
	if !ok {
		return "", false
	}
	src, ok := imageSourceHosts[u.Host]
	return src, ok
}

func allowedHostAny(rawURL string) (*url.URL, bool) {
	hosts := make([]string, 0, len(imageSourceHosts))
	for h := range imageSourceHosts {
		hosts = append(hosts, h)
	}
	return allowedHost(rawURL, hosts...)
}
