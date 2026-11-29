// SPDX-License-Identifier: AGPL-3.0-only
// Copyright (C) 2026 madarlevi

// Package secretfile keeps an instance secret in a file of the data directory: the first
// start creates it with fresh random bytes, later starts read it back, so every installation
// has its own value without any configuration (docs/DECISIONS.md T-65). Values are never logged.
package secretfile

import (
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// minLength is the shortest secret accepted from an existing file (as for JWT_SECRET).
const minLength = 32

// LoadOrCreate returns the secret stored as name in dir, creating it with n random bytes
// (base64url, file mode 0600) when it does not exist. created reports a new secret. All file
// operations go through os.Root, so they cannot leave dir.
func LoadOrCreate(dir, name string, n int) (secret []byte, created bool, err error) {
	if name == "" || strings.ContainsAny(name, `/\`) {
		return nil, false, errors.New("secretfile: invalid file name")
	}
	root, err := os.OpenRoot(filepath.Clean(dir)) // #nosec G703 -- the operator chooses the data directory.
	if err != nil {
		return nil, false, fmt.Errorf("data directory %s is not usable: %w", dir, err)
	}
	defer func() { _ = root.Close() }()

	if value, err := read(root, name); err == nil {
		return value, false, nil
	} else if !errors.Is(err, fs.ErrNotExist) {
		return nil, false, err
	}

	raw := make([]byte, n)
	if _, err := rand.Read(raw); err != nil {
		return nil, false, err
	}
	value := base64.RawURLEncoding.EncodeToString(raw)
	suffix := make([]byte, 8)
	if _, err := rand.Read(suffix); err != nil {
		return nil, false, err
	}
	// A fresh name per call: concurrent starts never share or remove each other's temp file.
	tmp := name + ".tmp-" + hex.EncodeToString(suffix)
	f, err := root.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return nil, false, fmt.Errorf("data directory %s is not writable: %w", dir, err)
	}
	if _, err := f.WriteString(value); err != nil {
		_ = f.Close()
		return nil, false, err
	}
	if err := f.Sync(); err != nil {
		_ = f.Close()
		return nil, false, err
	}
	if err := f.Close(); err != nil {
		return nil, false, err
	}
	// Link instead of rename: if another process created the file meanwhile, keep its value.
	if err := root.Link(tmp, name); err != nil {
		_ = root.Remove(tmp)
		if errors.Is(err, fs.ErrExist) {
			v, err := read(root, name)
			return v, false, err
		}
		return nil, false, err
	}
	_ = root.Remove(tmp)
	return []byte(value), true, nil
}

func read(root *os.Root, name string) ([]byte, error) {
	f, err := root.Open(name)
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	data, err := io.ReadAll(io.LimitReader(f, 4096))
	if err != nil {
		return nil, err
	}
	value := strings.TrimSpace(string(data))
	if len(value) < minLength {
		return nil, fmt.Errorf("%s is shorter than %d characters; delete it to generate a new one (all sessions end)", name, minLength)
	}
	return []byte(value), nil
}
