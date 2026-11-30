// SPDX-License-Identifier: AGPL-3.0-only
// Copyright (C) 2026 madarlevi

package stockphotos

import (
	"sync"
	"time"
)

// bucket is a token bucket refilled continuously over an hour.
type bucket struct {
	capacity, tokens, perSec float64
	last                     time.Time
}

func newBucket(perHour float64, now time.Time) bucket {
	return bucket{capacity: perHour, tokens: perHour, perSec: perHour / 3600, last: now}
}

func (b *bucket) refill(now time.Time) {
	if elapsed := now.Sub(b.last).Seconds(); elapsed > 0 {
		b.tokens = min(b.capacity, b.tokens+elapsed*b.perSec)
	}
	b.last = now
}

func (b *bucket) wait() time.Duration {
	return max(time.Duration((1-b.tokens)/b.perSec*float64(time.Second)), time.Second)
}

// budget is the instance-wide allowance of Unsplash API requests (UNSPLASH_REQUESTS_PER_HOUR).
// Moderators' searches and choices may use at most half of it, so the background search keeps
// a reserved share. Image link checks go to images.unsplash.com and do not count: Unsplash
// limits API requests only.
type budget struct {
	mu        sync.Mutex
	total     bucket
	moderator bucket
	now       func() time.Time
}

func newBudget(perHour int, now func() time.Time) *budget {
	t := now()
	return &budget{
		total:     newBucket(float64(perHour), t),
		moderator: newBucket(max(float64(perHour)/2, 1), t),
		now:       now,
	}
}

// take uses one request of the whole budget (background work).
func (b *budget) take() (bool, time.Duration) {
	b.mu.Lock()
	defer b.mu.Unlock()
	now := b.now()
	b.total.refill(now)
	b.moderator.refill(now)
	if b.total.tokens >= 1 {
		b.total.tokens--
		return true, 0
	}
	return false, b.total.wait()
}

// takeModerator uses one request of the moderators' share (and of the whole budget).
func (b *budget) takeModerator() (bool, time.Duration) {
	b.mu.Lock()
	defer b.mu.Unlock()
	now := b.now()
	b.total.refill(now)
	b.moderator.refill(now)
	switch {
	case b.moderator.tokens < 1:
		return false, b.moderator.wait()
	case b.total.tokens < 1:
		return false, b.total.wait()
	}
	b.moderator.tokens--
	b.total.tokens--
	return true, 0
}
