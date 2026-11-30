// SPDX-License-Identifier: AGPL-3.0-only
// Copyright (C) 2026 madarlevi

// Package stockphotos shows internet photos (Unsplash) for dishes without a user photo
// (docs/DECISIONS.md T-69). Per dormitory, a dictionary maps a normalized dish name to one
// Unsplash photo; only links and attribution are stored because Unsplash's API terms require
// hotlinking. Unknown names are searched in the background, links are verified before they
// are saved and re-checked daily, and a moderator can pick another photo or none.
package stockphotos

import (
	"strings"

	"golang.org/x/text/unicode/norm"
)

// maxNameRunes bounds dictionary keys (dish names are at most 150 characters).
const maxNameRunes = 200

// Key returns the dictionary key of a dish name: Unicode NFC, lower case, single spaces.
// "Rántott  Csirke" and "rántott csirke" share one photo.
func Key(name string) string {
	k := strings.Join(strings.Fields(strings.ToLower(norm.NFC.String(name))), " ")
	if r := []rune(k); len(r) > maxNameRunes {
		k = string(r[:maxNameRunes])
	}
	return k
}
