// SPDX-License-Identifier: AGPL-3.0-only
// Copyright (C) 2026 madarlevi

package secretfile

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestLoadOrCreate(t *testing.T) {
	dir := t.TempDir()
	first, created, err := LoadOrCreate(dir, "jwt_secret", 48)
	if err != nil || !created || len(first) != 64 {
		t.Fatalf("first start: created=%v len=%d err=%v", created, len(first), err)
	}
	again, created, err := LoadOrCreate(dir, "jwt_secret", 48)
	if err != nil || created || string(again) != string(first) {
		t.Fatalf("restart must keep the secret: created=%v err=%v", created, err)
	}
	if runtime.GOOS != "windows" {
		info, err := os.Stat(filepath.Join(dir, "jwt_secret"))
		if err != nil || info.Mode().Perm() != 0o600 {
			t.Fatalf("mode %v, err %v", info.Mode().Perm(), err)
		}
	}
	if left, _ := filepath.Glob(filepath.Join(dir, "jwt_secret.tmp*")); len(left) != 0 {
		t.Fatalf("temporary file left behind: %v", left)
	}
	other, _, err := LoadOrCreate(t.TempDir(), "jwt_secret", 48)
	if err != nil || string(other) == string(first) {
		t.Fatal("every installation must get its own secret")
	}
}

func TestLoadOrCreateRejectsShortAndBadInput(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "jwt_secret"), []byte("short"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, _, err := LoadOrCreate(dir, "jwt_secret", 48); err == nil || !strings.Contains(err.Error(), "shorter") {
		t.Fatalf("short secret accepted: %v", err)
	}
	if _, _, err := LoadOrCreate(dir, "../x", 48); err == nil {
		t.Fatal("path in the name accepted")
	}
	if _, _, err := LoadOrCreate(filepath.Join(dir, "missing"), "jwt_secret", 48); err == nil || !strings.Contains(err.Error(), "not usable") {
		t.Fatalf("missing directory: %v", err)
	}
}
