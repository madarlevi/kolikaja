// SPDX-License-Identifier: AGPL-3.0-only
// Copyright (C) 2026 madarlevi

package photos

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"

	"github.com/google/uuid"
)

// Store keeps the variants in DATA_DIR/photos/<dormitoryId>/<photoId>/<variant>.jpg. Every path
// is built from server IDs and the fixed variant names, and all access goes through an os.Root,
// so nothing can leave the photo directory.
type Store struct {
	root *os.Root
}

// OpenStore creates (if needed) and opens DATA_DIR/photos.
func OpenStore(dataDir string) (*Store, error) {
	if dataDir == "" {
		return nil, errors.New("photos: DATA_DIR is not set")
	}
	dir := filepath.Join(dataDir, "photos")
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return nil, fmt.Errorf("photos: create %s: %w", dir, err)
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, fmt.Errorf("photos: open %s: %w", dir, err)
	}
	return &Store{root: root}, nil
}

// Close releases the directory.
func (s *Store) Close() error { return s.root.Close() }

func photoDir(dormitoryID, photoID uuid.UUID) string {
	return path.Join(dormitoryID.String(), photoID.String())
}

// Save writes the variants. Each file is written under a temporary name, synced and renamed,
// so a reader never sees a partial image.
func (s *Store) Save(dormitoryID, photoID uuid.UUID, files map[string][]byte) error {
	dir := photoDir(dormitoryID, photoID)
	if err := s.root.MkdirAll(dir, 0o750); err != nil {
		return fmt.Errorf("photos: mkdir: %w", err)
	}
	for name, data := range files {
		if !ValidVariant(name) {
			return fmt.Errorf("photos: unknown variant %q", name)
		}
		final := path.Join(dir, name+".jpg")
		tmp := final + ".tmp"
		f, err := s.root.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o640)
		if err != nil {
			return fmt.Errorf("photos: create: %w", err)
		}
		_, werr := f.Write(data)
		serr := f.Sync()
		cerr := f.Close()
		if err := errors.Join(werr, serr, cerr); err != nil {
			_ = s.root.Remove(tmp)
			return fmt.Errorf("photos: write: %w", err)
		}
		if err := s.root.Rename(tmp, final); err != nil {
			_ = s.root.Remove(tmp)
			return fmt.Errorf("photos: rename: %w", err)
		}
	}
	return nil
}

// Open opens a stored variant.
func (s *Store) Open(dormitoryID, photoID uuid.UUID, variant string) (*os.File, error) {
	if !ValidVariant(variant) {
		return nil, fs.ErrNotExist
	}
	return s.root.Open(path.Join(photoDir(dormitoryID, photoID), variant+".jpg"))
}

// Remove deletes the photo's variants except those in keep; the directory goes when it is empty.
func (s *Store) Remove(dormitoryID, photoID uuid.UUID, keep ...string) error {
	dir := photoDir(dormitoryID, photoID)
	kept := map[string]bool{}
	for _, k := range keep {
		kept[k] = true
	}
	var errs []error
	for _, v := range Variants {
		if kept[v.Name] {
			continue
		}
		if err := s.root.Remove(path.Join(dir, v.Name+".jpg")); err != nil && !errors.Is(err, fs.ErrNotExist) {
			errs = append(errs, err)
		}
	}
	if len(keep) == 0 {
		if err := s.root.Remove(dir); err != nil && !errors.Is(err, fs.ErrNotExist) {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}
