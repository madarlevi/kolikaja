// SPDX-License-Identifier: AGPL-3.0-only
// Copyright (C) 2026 madarlevi

// Package mealwindow computes when a meal is open for ratings, recommendations and photos:
// from the day of its published menu (in the dormitory's time zone) until the end of the
// dormitory's rating window (docs/ARCHITECTURE.md §7).
package mealwindow

import "time"

// Today returns the current date in loc as a UTC midnight.
func Today(loc *time.Location, now time.Time) time.Time {
	t := now.In(loc)
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC)
}

// Open reports whether a meal of a menu with the given status and date is open now, and when
// the window closes (nil: never). windowDays nil means no limit.
func Open(menuStatus string, menuDate time.Time, loc *time.Location, windowDays *int, now time.Time) (bool, *time.Time) {
	if menuStatus != "published" {
		return false, nil
	}
	day := Today(loc, now)
	menuDay := time.Date(menuDate.Year(), menuDate.Month(), menuDate.Day(), 0, 0, 0, 0, time.UTC)
	if day.Before(menuDay) {
		return false, nil
	}
	if windowDays == nil {
		return true, nil
	}
	last := menuDay.AddDate(0, 0, *windowDays)
	closes := time.Date(last.Year(), last.Month(), last.Day(), 0, 0, 0, 0, loc).AddDate(0, 0, 1).UTC()
	return !day.After(last), &closes
}
