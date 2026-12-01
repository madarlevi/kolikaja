// SPDX-License-Identifier: AGPL-3.0-only
// Copyright (C) 2026 madarlevi

package photos

import (
	"crypto/sha256"
	"encoding/binary"
	"math"
	"time"

	"github.com/google/uuid"
)

// Review rules of docs/DECISIONS.md T-71 (fixed defaults; per-dormitory settings may follow).
const (
	// A photo in trial is decided after this many votes.
	trialVotes = 5
	// Approved when at least this share of the votes are likes.
	approveRatio = 0.6
	// Share of members (percent) who see a photo in trial as the cover.
	trialExposure = 20
	// The same for uploaders with at least trustedApproved approved photos in the dormitory.
	trustedExposure = 40
	trustedApproved = 10
	// Bad photos in a row (declined, or removed by a moderator) that block photo uploads.
	badStreak = 3
	// Length of the automatic photo upload block.
	blockDuration = 30 * 24 * time.Hour
)

// Review states.
const (
	StateTrial    = "trial"
	StateApproved = "approved"
	StateDeclined = "declined"
)

// decide returns the state after a vote: unchanged until trialVotes votes, then approved or
// declined by the share of likes.
func decide(likes, dislikes int) string {
	n := likes + dislikes
	if n < trialVotes {
		return StateTrial
	}
	if float64(likes) >= approveRatio*float64(n) {
		return StateApproved
	}
	return StateDeclined
}

// exposure is the percentage of members who see the uploader's photos in trial.
func exposure(approvedByUploader int) int {
	if approvedByUploader >= trustedApproved {
		return trustedExposure
	}
	return trialExposure
}

// InSample reports whether viewer belongs to the stable sample of percent % of members for
// photo: the first 8 bytes of SHA-256(viewer ID ‖ photo ID), modulo 100. The same viewer always
// gets the same answer for a photo, and each photo samples different members.
func InSample(viewer, photo uuid.UUID, percent int) bool {
	if viewer == uuid.Nil {
		return false
	}
	h := sha256.New()
	h.Write(viewer[:])
	h.Write(photo[:])
	sum := h.Sum(nil)
	return int(binary.BigEndian.Uint64(sum[:8])%100) < percent
}

// wilsonLower is the lower bound of the 95 % Wilson score interval of the like ratio
// (0 without votes): a few likes rank below many likes with the same ratio.
func wilsonLower(likes, dislikes int) float64 {
	n := float64(likes + dislikes)
	if n == 0 {
		return 0
	}
	const z = 1.959964
	p := float64(likes) / n
	z2 := z * z
	return (p + z2/(2*n) - z*math.Sqrt((p*(1-p)+z2/(4*n))/n)) / (1 + z2/n)
}

// rank orders approved photos for the cover (higher first), lexicographically:
//  1. votes: the Wilson lower bound, rounded to two decimals so that nearly equal photos fall
//     through to the next criteria;
//  2. resolution: min(short side, 1080) / 1080 (photos of at least 1080 px are equal);
//  3. freshness: exp(-age in days / 90);
//  4. the newer photo (then the larger ID) on a full tie.
type rank struct {
	votes, resolution, freshness float64
	created                      time.Time
	id                           uuid.UUID
}

func rankOf(likes, dislikes, width, height int, created, now time.Time, id uuid.UUID) rank {
	short := float64(min(width, height))
	age := now.Sub(created).Hours() / 24
	if age < 0 {
		age = 0
	}
	return rank{
		votes:      math.Round(wilsonLower(likes, dislikes)*100) / 100,
		resolution: math.Min(short, 1080) / 1080,
		freshness:  math.Exp(-age / 90),
		created:    created,
		id:         id,
	}
}

// better reports whether a ranks above b.
func (a rank) better(b rank) bool {
	switch {
	case a.votes != b.votes:
		return a.votes > b.votes
	case a.resolution != b.resolution:
		return a.resolution > b.resolution
	case a.freshness != b.freshness:
		return a.freshness > b.freshness
	case !a.created.Equal(b.created):
		return a.created.After(b.created)
	}
	return a.id.String() > b.id.String()
}
