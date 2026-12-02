// SPDX-License-Identifier: AGPL-3.0-only
// Copyright (C) 2026 madarlevi

package dormitories

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/madarlevi/kolikaja/apps/api/internal/authz"
	"github.com/madarlevi/kolikaja/apps/api/internal/platform/validate"
	"github.com/madarlevi/kolikaja/apps/api/internal/principal"
)

// Preferences is the contract schema MemberPreferences: display preferences of the caller in a
// dormitory (docs/DECISIONS.md T-73). The server stores them only; clients apply them.
type Preferences struct {
	HiddenMealPeriods []string `json:"hidden_meal_periods"`
}

// mealPeriods in the contract's order (MealPeriod).
var mealPeriods = []string{"breakfast", "lunch", "dinner", "all_day"}

const getPreferencesQuery = `
	SELECT hidden_meal_periods FROM member_preferences WHERE dormitory_id = $1 AND user_id = $2`

const putPreferencesQuery = `
	INSERT INTO member_preferences (dormitory_id, user_id, hidden_meal_periods, updated_at)
	VALUES ($1, $2, $3, $4)
	ON CONFLICT (dormitory_id, user_id) DO UPDATE SET
	       hidden_meal_periods = EXCLUDED.hidden_meal_periods, updated_at = EXCLUDED.updated_at`

// GetPreferences returns the caller's preferences in the dormitory (active members only).
func (s *Service) GetPreferences(ctx context.Context, p principal.Principal, dormitoryID uuid.UUID) (Preferences, error) {
	if _, err := authz.Require(ctx, s.pool, dormitoryID, p.UserID, authz.RoleMember); err != nil {
		return Preferences{}, err
	}
	out := Preferences{HiddenMealPeriods: []string{}}
	err := s.pool.QueryRow(ctx, getPreferencesQuery, dormitoryID, p.UserID).Scan(&out.HiddenMealPeriods)
	if errors.Is(err, pgx.ErrNoRows) {
		return Preferences{HiddenMealPeriods: []string{}}, nil
	}
	if err != nil {
		return Preferences{}, fmt.Errorf("dormitories: preferences: %w", err)
	}
	return out, nil
}

// UpdatePreferences replaces the caller's preferences. Suspended members can still change them:
// they are private display settings, not content.
func (s *Service) UpdatePreferences(ctx context.Context, p principal.Principal, dormitoryID uuid.UUID, req Preferences) (Preferences, error) {
	var v validate.Collector
	if req.HiddenMealPeriods == nil {
		v.Add("hidden_meal_periods", "required")
	}
	seen := map[string]bool{}
	for _, period := range req.HiddenMealPeriods {
		known := false
		for _, m := range mealPeriods {
			known = known || m == period
		}
		if !known || seen[period] {
			v.Add("hidden_meal_periods", "invalid_value")
			break
		}
		seen[period] = true
	}
	if err := v.Err(); err != nil {
		return Preferences{}, err
	}
	// Stored in the contract's order, so the answer does not depend on the request's order.
	periods := []string{}
	for _, m := range mealPeriods {
		if seen[m] {
			periods = append(periods, m)
		}
	}
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if err := authz.RequireLocked(ctx, tx, dormitoryID, p.UserID, authz.RoleMember); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, putPreferencesQuery, dormitoryID, p.UserID, periods, s.now().UTC()); err != nil {
			return fmt.Errorf("dormitories: preferences: %w", err)
		}
		return nil
	})
	if err != nil {
		return Preferences{}, err
	}
	return Preferences{HiddenMealPeriods: periods}, nil
}
