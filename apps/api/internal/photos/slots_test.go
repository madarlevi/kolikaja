// SPDX-License-Identifier: AGPL-3.0-only
// Copyright (C) 2026 madarlevi

package photos

import (
	"testing"

	"github.com/google/uuid"
)

func TestUploadSlots(t *testing.T) {
	s := newUploadSlots(3, 2)
	a, b, c := uuid.New(), uuid.New(), uuid.New()
	ra1, ok1 := s.acquire(a)
	ra2, ok2 := s.acquire(a)
	if !ok1 || !ok2 {
		t.Fatal("first two slots of a user refused")
	}
	if _, ok := s.acquire(a); ok {
		t.Error("third slot of the same user granted")
	}
	rb, ok := s.acquire(b)
	if !ok {
		t.Fatal("another user refused while global slots were free")
	}
	if _, ok := s.acquire(c); ok {
		t.Error("slot granted beyond the global limit")
	}
	ra1()
	ra1() // releasing twice must not free a second slot
	if s.inUse() != 2 {
		t.Errorf("in use %d, want 2", s.inUse())
	}
	rc, ok := s.acquire(c)
	if !ok {
		t.Fatal("released slot not reusable")
	}
	ra2()
	rb()
	rc()
	if s.inUse() != 0 || len(s.perUser) != 0 {
		t.Errorf("after releasing: %d in use, %d users", s.inUse(), len(s.perUser))
	}
}
