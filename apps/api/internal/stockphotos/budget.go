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

// budget is the instance-wide allowance of one source's API requests per hour
// (<SOURCE>_REQUESTS_PER_HOUR). Half of it is reserved for moderators: background work (the
// automatic search, checks, download tracking) uses only the other half, so it can never lock
// moderators out; moderators use their reserve first and then whatever the background half has
// left. Together they never exceed the hourly allowance (with an allowance of 1, each half gets
// one request). Image downloads from the sources' image hosts do not count: the sources limit
// API requests only.
type budget struct {
	mu        sync.Mutex
	shared    bucket
	moderator bucket
	now       func() time.Time
}

func newBudget(perHour int, now func() time.Time) *budget {
	t := now()
	reserve := max(perHour/2, 1)
	return &budget{
		shared:    newBucket(float64(max(perHour-reserve, 1)), t),
		moderator: newBucket(float64(reserve), t),
		now:       now,
	}
}

// take uses one request of the background half.
func (b *budget) take() (bool, time.Duration) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.shared.refill(b.now())
	if b.shared.tokens >= 1 {
		b.shared.tokens--
		return true, 0
	}
	return false, b.shared.wait()
}

// takeModerator uses one request of the moderators' reserve, or of the background half when the
// reserve is used up.
func (b *budget) takeModerator() (bool, time.Duration) {
	b.mu.Lock()
	defer b.mu.Unlock()
	now := b.now()
	b.shared.refill(now)
	b.moderator.refill(now)
	switch {
	case b.moderator.tokens >= 1:
		b.moderator.tokens--
	case b.shared.tokens >= 1:
		b.shared.tokens--
	default:
		return false, min(b.moderator.wait(), b.shared.wait())
	}
	return true, 0
}
