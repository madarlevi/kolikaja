// SPDX-License-Identifier: AGPL-3.0-only
// Copyright (C) 2026 madarlevi

package photos

import (
	"sync"

	"github.com/google/uuid"
)

// perUserUploads is how many uploads one user may have in progress at the same time (T-72).
const perUserUploads = 2

// uploadSlots caps the uploads that are being received or processed: in all (the
// PHOTO_UPLOAD_CONCURRENCY setting) and per user, so that one account cannot take every slot.
type uploadSlots struct {
	mu      sync.Mutex
	total   int
	limit   int
	perUser map[uuid.UUID]int
	userMax int
}

func newUploadSlots(limit, perUser int) *uploadSlots {
	return &uploadSlots{limit: max(limit, 1), userMax: max(perUser, 1), perUser: map[uuid.UUID]int{}}
}

// acquire takes a slot for the user. It reports false when the user's or the global slots are
// all taken; otherwise the returned function gives the slot back (exactly once).
func (s *uploadSlots) acquire(user uuid.UUID) (func(), bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.total >= s.limit || s.perUser[user] >= s.userMax {
		return nil, false
	}
	s.total++
	s.perUser[user]++
	var once sync.Once
	return func() {
		once.Do(func() {
			s.mu.Lock()
			defer s.mu.Unlock()
			s.total--
			if s.perUser[user]--; s.perUser[user] <= 0 {
				delete(s.perUser, user)
			}
		})
	}, true
}

// inUse returns the number of slots taken (tests).
func (s *uploadSlots) inUse() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.total
}
