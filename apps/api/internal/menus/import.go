// SPDX-License-Identifier: AGPL-3.0-only
// Copyright (C) 2026 madarlevi

package menus

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/madarlevi/kolikaja/apps/api/internal/platform/validate"
	"github.com/madarlevi/kolikaja/apps/api/internal/principal"
)

// ImportRequest is the contract schema MenuImportRequest.
type ImportRequest struct {
	Menus []ImportItem `json:"menus"`
}

// ImportItem is the contract schema MenuImportItem.
type ImportItem struct {
	MenuDate   string        `json:"menu_date"`
	MealPeriod *string       `json:"meal_period"`
	Title      *string       `json:"title"`
	Note       *string       `json:"note"`
	Status     *string       `json:"status"`
	Meals      *[]ImportMeal `json:"meals"`
}

// ImportMeal is the contract schema MenuImportMeal.
type ImportMeal struct {
	Name         string    `json:"name"`
	Description  *string   `json:"description"`
	Category     *string   `json:"category"`
	Allergens    *[]string `json:"allergens"`
	AllergenNote *string   `json:"allergen_note"`
	Position     *int      `json:"position"`
}

// ImportResultItem is one entry of MenuImportResult.data.
type ImportResultItem struct {
	MenuID       uuid.UUID `json:"menu_id"`
	MenuDate     string    `json:"menu_date"`
	MealPeriod   string    `json:"meal_period"`
	Outcome      string    `json:"outcome"`
	MealsCreated int       `json:"meals_created"`
	MealsUpdated int       `json:"meals_updated"`
	MealsRemoved int       `json:"meals_removed"`
}

// ImportResult is the contract schema MenuImportResult.
type ImportResult struct {
	Data []ImportResultItem `json:"data"`
}

const maxImportMenus = 31

type importMeal struct {
	key          string // lower-cased name for matching
	name         string
	description  *string
	category     *string
	allergens    *[]string
	allergenNote *string
	position     int
}

type importMenu struct {
	date             time.Time
	dateText, period string
	title, note      *string
	status           string
	meals            []importMeal
}

// validateImport checks the whole request before anything is written.
func validateImport(req ImportRequest) ([]importMenu, error) {
	var v validate.Collector
	if len(req.Menus) < 1 {
		v.Add("menus", "too_short")
		return nil, v.Err()
	}
	if len(req.Menus) > maxImportMenus {
		v.Add("menus", "too_long")
		return nil, v.Err()
	}
	out := make([]importMenu, 0, len(req.Menus))
	slots := map[string]bool{}
	for i, item := range req.Menus {
		f := fieldIndex("menus", i)
		m := importMenu{dateText: item.MenuDate, period: "lunch", status: "published"}
		d, err := time.Parse(dateLayout, item.MenuDate)
		if err != nil || d.Year() < 2000 || d.Year() > 2100 {
			v.Add(f+".menu_date", "invalid_format")
		}
		m.date = d
		if item.MealPeriod != nil {
			m.period = *item.MealPeriod
			v.OneOf(f+".meal_period", m.period, MealPeriods...)
		}
		if item.Status != nil {
			m.status = *item.Status
			v.OneOf(f+".status", m.status, "draft", "published")
		}
		m.title = optionalText(&v, f+".title", item.Title, 1, 100, false)
		m.note = optionalText(&v, f+".note", item.Note, 0, 1000, true)
		slot := item.MenuDate + "|" + m.period
		if slots[slot] {
			v.Add(f, "duplicate")
		}
		slots[slot] = true
		if item.Meals == nil {
			v.Add(f+".meals", "required")
			continue
		}
		if len(*item.Meals) > maxMealsPerMenu {
			v.Add(f+".meals", "too_long")
			continue
		}
		names := map[string]bool{}
		for j, meal := range *item.Meals {
			mf := fieldIndex(f+".meals", j)
			im := importMeal{name: validate.Text(meal.Name), position: j}
			v.Length(mf+".name", im.name, 1, 150, false)
			im.key = strings.ToLower(im.name)
			if names[im.key] {
				v.Add(mf+".name", "duplicate")
			}
			names[im.key] = true
			im.description = optionalText(&v, mf+".description", meal.Description, 0, 1000, true)
			im.allergenNote = optionalText(&v, mf+".allergen_note", meal.AllergenNote, 0, 300, true)
			im.category = optionalText(&v, mf+".category", meal.Category, 1, 50, false)
			if meal.Allergens != nil {
				list, ok := checkAllergens(*meal.Allergens)
				if !ok {
					v.Add(mf+".allergens", "invalid_value")
				}
				im.allergens = &list
			}
			if meal.Position != nil {
				if *meal.Position < 0 || *meal.Position > 1000 {
					v.Add(mf+".position", "out_of_range")
				}
				im.position = *meal.Position
			}
			m.meals = append(m.meals, im)
		}
		out = append(out, m)
	}
	return out, v.Err()
}

// ImportMenus applies an import (docs/integration/menu-api.md): idempotent per date and meal
// period, meals synchronized by name, categories created by name, one transaction.
func (s *Service) ImportMenus(ctx context.Context, p principal.Principal, dormitoryID uuid.UUID, req ImportRequest) (ImportResult, error) {
	if _, err := s.writer(ctx, p, dormitoryID); err != nil {
		return ImportResult{}, err
	}
	menus, err := validateImport(req)
	if err != nil {
		return ImportResult{}, err
	}
	now := s.now().UTC()
	result := ImportResult{Data: make([]ImportResultItem, 0, len(menus))}
	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		categories, err := s.importCategories(ctx, tx, dormitoryID, menus, now)
		if err != nil {
			return err
		}
		totals := [3]int{}
		for _, m := range menus {
			item, err := s.importMenu(ctx, tx, p, dormitoryID, m, categories, now)
			if err != nil {
				return err
			}
			totals[0] += item.MealsCreated
			totals[1] += item.MealsUpdated
			totals[2] += item.MealsRemoved
			result.Data = append(result.Data, item)
		}
		return s.audit(ctx, tx, p, dormitoryID, "menu.imported", "dormitory", dormitoryID, map[string]any{
			"menus": len(menus), "meals_created": totals[0], "meals_updated": totals[1], "meals_removed": totals[2],
		})
	})
	if err != nil {
		return ImportResult{}, err
	}
	return result, nil
}

// categoryIndex resolves category names case-insensitively with the same Unicode folding as
// insertCategory (strings.EqualFold), so the import never creates a category that
// insertCategory would reject as a duplicate.
type categoryIndex []Category

func (ci categoryIndex) find(name string) (uuid.UUID, bool) {
	for _, c := range ci {
		if strings.EqualFold(c.Name, name) {
			return c.ID, true
		}
	}
	return uuid.Nil, false
}

// importCategories returns the dormitory's categories, creating missing ones at the end.
func (s *Service) importCategories(ctx context.Context, tx pgx.Tx, dormitoryID uuid.UUID, menus []importMenu, now time.Time) (categoryIndex, error) {
	existing, err := listCategories(ctx, tx, dormitoryID)
	if err != nil {
		return nil, err
	}
	index := categoryIndex(existing)
	next := 0
	for _, c := range existing {
		if c.Position >= next {
			next = c.Position + 1
		}
	}
	for _, m := range menus {
		for _, meal := range m.meals {
			if meal.category == nil {
				continue
			}
			if _, ok := index.find(*meal.category); ok {
				continue
			}
			c := Category{ID: uuid.Must(uuid.NewV7()), Name: *meal.category, Position: min(next, 1000)}
			if err := insertCategory(ctx, tx, dormitoryID, c, now); err != nil {
				return nil, err
			}
			index = append(index, c)
			next++
		}
	}
	return index, nil
}

func (s *Service) importMenu(ctx context.Context, tx pgx.Tx, p principal.Principal, dormitoryID uuid.UUID, m importMenu,
	categories categoryIndex, now time.Time) (ImportResultItem, error) {
	item := ImportResultItem{MenuDate: m.dateText, MealPeriod: m.period}
	var publishedAt *time.Time
	if m.status == "published" {
		publishedAt = &now
	}
	err := tx.QueryRow(ctx, `SELECT id FROM menus WHERE dormitory_id = $1 AND menu_date = $2 AND meal_period = $3 AND deleted_at IS NULL FOR UPDATE`,
		dormitoryID, m.date, m.period).Scan(&item.MenuID)
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		item.MenuID, item.Outcome = uuid.Must(uuid.NewV7()), "created"
		if _, err := tx.Exec(ctx, `
			INSERT INTO menus (id, dormitory_id, menu_date, meal_period, title, note, status, published_at, created_by, updated_by, created_at, updated_at)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $9, $10, $10)`,
			item.MenuID, dormitoryID, m.date, m.period, m.title, m.note, m.status, publishedAt, actorUser(p), now); err != nil {
			return item, fmt.Errorf("menus: import insert menu: %w", err)
		}
	case err != nil:
		return item, fmt.Errorf("menus: import find menu: %w", err)
	default:
		item.Outcome = "updated"
		if _, err := tx.Exec(ctx, `
			UPDATE menus SET title = $2, note = $3, status = $4,
			       published_at = CASE WHEN $4 = 'published' THEN coalesce(published_at, $5) ELSE NULL END,
			       updated_by = $6, updated_at = $5
			WHERE id = $1 AND dormitory_id = $7`, item.MenuID, m.title, m.note, m.status, now, actorUser(p), dormitoryID); err != nil {
			return item, fmt.Errorf("menus: import update menu: %w", err)
		}
	}

	existing := map[string]uuid.UUID{}
	rows, err := tx.Query(ctx, `SELECT id, name FROM meals WHERE menu_id = $1 AND dormitory_id = $2 AND deleted_at IS NULL`, item.MenuID, dormitoryID)
	if err != nil {
		return item, fmt.Errorf("menus: import meals: %w", err)
	}
	for rows.Next() {
		var id uuid.UUID
		var name string
		if err := rows.Scan(&id, &name); err != nil {
			rows.Close()
			return item, err
		}
		existing[strings.ToLower(validate.Text(name))] = id
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return item, err
	}

	for _, meal := range m.meals {
		var category *uuid.UUID
		if meal.category != nil {
			id, _ := categories.find(*meal.category)
			category = &id
		}
		if id, ok := existing[meal.key]; ok {
			delete(existing, meal.key)
			if _, err := tx.Exec(ctx, `
				UPDATE meals SET name = $3, description = $4, category_id = $5, allergens = $6, allergen_note = $7, position = $8, updated_at = $9
				WHERE id = $1 AND dormitory_id = $2`,
				id, dormitoryID, meal.name, meal.description, category, meal.allergens, meal.allergenNote, meal.position, now); err != nil {
				return item, fmt.Errorf("menus: import update meal: %w", err)
			}
			item.MealsUpdated++
			continue
		}
		nm := newMeal{ID: uuid.Must(uuid.NewV7()), Name: meal.name, Description: meal.description, CategoryID: category,
			Allergens: meal.allergens, AllergenNote: meal.allergenNote, Position: meal.position}
		if err := insertMeal(ctx, tx, dormitoryID, item.MenuID, nm, now); err != nil {
			return item, err
		}
		item.MealsCreated++
	}
	for _, id := range existing {
		if _, err := tx.Exec(ctx, `UPDATE meals SET deleted_at = $3, updated_at = $3 WHERE id = $1 AND dormitory_id = $2`, id, dormitoryID, now); err != nil {
			return item, fmt.Errorf("menus: import remove meal: %w", err)
		}
		item.MealsRemoved++
	}
	return item, nil
}
