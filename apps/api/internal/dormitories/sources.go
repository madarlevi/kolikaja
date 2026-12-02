// SPDX-License-Identifier: AGPL-3.0-only
// Copyright (C) 2026 madarlevi

package dormitories

import (
	"slices"

	"github.com/madarlevi/kolikaja/apps/api/internal/platform/validate"
)

// allSources are the internet photo sources of the contract (StockPhotoSource) in the default
// priority order of new dormitories (docs/DECISIONS.md T-74): the sources that know Hungarian
// dish names best come first.
var allSources = []string{"wikimedia", "openverse", "unsplash", "pexels", "pixabay"}

// DefaultSources returns the default source list of a dormitory.
func DefaultSources() []string { return slices.Clone(allSources) }

// WithStockSources sets the internet photo sources the instance offers (keys configured).
func (s *Service) WithStockSources(available []string) *Service {
	s.available = slices.Clone(available)
	return s
}

// effectiveSources is the stored list limited to the sources the instance offers, in order.
func (s *Service) effectiveSources(stored []string) []string {
	out := []string{}
	for _, src := range stored {
		if slices.Contains(s.available, src) {
			out = append(out, src)
		}
	}
	return out
}

// validSources checks a requested source list: known, offered by the instance, no duplicates,
// at most five. It returns nil when the list is invalid.
func (s *Service) validSources(v *validate.Collector, in []string) []string {
	if len(in) > len(allSources) {
		v.Add("settings.stock_photo_sources", "too_long")
		return nil
	}
	out := make([]string, 0, len(in))
	for _, src := range in {
		if !slices.Contains(allSources, src) || !slices.Contains(s.available, src) || slices.Contains(out, src) {
			v.Add("settings.stock_photo_sources", "invalid_value")
			return nil
		}
		out = append(out, src)
	}
	return out
}
