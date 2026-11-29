// SPDX-License-Identifier: AGPL-3.0-only
// Copyright (C) 2026 madarlevi

package menus

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/madarlevi/kolikaja/apps/api/internal/authz"
	"github.com/madarlevi/kolikaja/apps/api/internal/platform/apierror"
	"github.com/madarlevi/kolikaja/apps/api/internal/platform/db"
	"github.com/madarlevi/kolikaja/apps/api/internal/platform/httpx"
	"github.com/madarlevi/kolikaja/apps/api/internal/platform/validate"
	"github.com/madarlevi/kolikaja/apps/api/internal/principal"
)

// UpdateMenuRequest is the contract schema UpdateMenuRequest.
type UpdateMenuRequest struct {
	MenuDate   httpx.Optional[string] `json:"menu_date"`
	MealPeriod httpx.Optional[string] `json:"meal_period"`
	Title      httpx.Optional[string] `json:"title"`
	Note       httpx.Optional[string] `json:"note"`
	Status     httpx.Optional[string] `json:"status"`
}

// UpdateMealRequest is the contract schema UpdateMealRequest.
type UpdateMealRequest struct {
	Name         httpx.Optional[string]   `json:"name"`
	Description  httpx.Optional[string]   `json:"description"`
	CategoryID   httpx.Optional[string]   `json:"category_id"`
	Allergens    httpx.Optional[[]string] `json:"allergens"`
	AllergenNote httpx.Optional[string]   `json:"allergen_note"`
	Position     httpx.Optional[int]      `json:"position"`
}

// CategoryRequest is CreateMealCategoryRequest / UpdateMealCategoryRequest.
type CategoryRequest struct {
	Name     httpx.Optional[string] `json:"name"`
	Position httpx.Optional[int]    `json:"position"`
}

func emptyUpdate() error {
	var v validate.Collector
	v.Add("body", "required")
	return v.Err()
}

type menuRow struct {
	Date   time.Time
	Period string
	Status string
}

func loadMenuRow(ctx context.Context, q db.Querier, dormitoryID, menuID uuid.UUID, lock bool) (menuRow, error) {
	var m menuRow
	sql := `SELECT menu_date, meal_period, status FROM menus WHERE id = $1 AND dormitory_id = $2 AND deleted_at IS NULL`
	if lock {
		sql += ` FOR UPDATE`
	}
	err := q.QueryRow(ctx, sql, menuID, dormitoryID).Scan(&m.Date, &m.Period, &m.Status)
	if errors.Is(err, pgx.ErrNoRows) {
		return m, apierror.ErrNotFound
	}
	if err != nil {
		return m, fmt.Errorf("menus: menu: %w", err)
	}
	return m, nil
}

// menuByID returns a menu with its meals; drafts only for moderators and write keys.
func (s *Service) menuByID(ctx context.Context, p principal.Principal, m *authz.Membership, dormitoryID, menuID uuid.UUID) (Menu, error) {
	row, err := loadMenuRow(ctx, s.pool, dormitoryID, menuID, false)
	if err != nil {
		return Menu{}, err
	}
	drafts := authz.AtLeast(m.Role, authz.RoleModerator)
	if row.Status != "published" && !drafts {
		return Menu{}, apierror.ErrNotFound
	}
	menus, err := s.loadMenus(ctx, dormitoryID, p.UserID, row.Date, row.Date, drafts)
	if err != nil {
		return Menu{}, err
	}
	for _, x := range menus {
		if x.ID == menuID {
			return x, nil
		}
	}
	return Menu{}, apierror.ErrNotFound
}

// GetMenu returns one menu with its meals.
func (s *Service) GetMenu(ctx context.Context, p principal.Principal, dormitoryID, menuID uuid.UUID) (Menu, error) {
	m, _, err := s.member(ctx, p, dormitoryID, authz.RoleMember, readScopes...)
	if err != nil {
		return Menu{}, err
	}
	return s.menuByID(ctx, p, m, dormitoryID, menuID)
}

// writer authorizes a menu change (moderators, menus:write keys; not while suspended).
func (s *Service) writer(ctx context.Context, p principal.Principal, dormitoryID uuid.UUID) (*authz.Membership, error) {
	m, _, err := s.member(ctx, p, dormitoryID, authz.RoleModerator, writeScopes...)
	if err != nil {
		return nil, err
	}
	return m, authz.Writable(ctx, s.pool, p, dormitoryID)
}

// UpdateMenu changes date, period, title, note or status ("published" publishes, "draft"
// unpublishes).
func (s *Service) UpdateMenu(ctx context.Context, p principal.Principal, dormitoryID, menuID uuid.UUID, req UpdateMenuRequest) (Menu, error) {
	m, err := s.writer(ctx, p, dormitoryID)
	if err != nil {
		return Menu{}, err
	}
	if !req.MenuDate.Set && !req.MealPeriod.Set && !req.Title.Set && !req.Note.Set && !req.Status.Set {
		return Menu{}, emptyUpdate()
	}
	now := s.now().UTC()
	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		row, err := loadMenuRow(ctx, tx, dormitoryID, menuID, true)
		if err != nil {
			return err
		}
		var v validate.Collector
		date, period, status := row.Date, row.Period, row.Status
		if req.MenuDate.Set {
			d, err := time.Parse(dateLayout, req.MenuDate.Value)
			if req.MenuDate.Null || err != nil || d.Year() < 2000 || d.Year() > 2100 {
				v.Add("menu_date", "invalid_format")
			}
			date = d
		}
		if req.MealPeriod.Set {
			period = req.MealPeriod.Value
			v.OneOf("meal_period", period, MealPeriods...)
		}
		if req.Status.Set {
			status = req.Status.Value
			v.OneOf("status", status, "draft", "published")
		}
		var title, note *string
		if req.Title.Set {
			title = optionalText(&v, "title", req.Title.Ptr(), 1, 100, false)
		}
		if req.Note.Set {
			note = optionalText(&v, "note", req.Note.Ptr(), 0, 1000, true)
		}
		if err := v.Err(); err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `
			UPDATE menus SET menu_date = $3, meal_period = $4, status = $5,
			       published_at = CASE WHEN $5 = 'published' THEN coalesce(published_at, $6) ELSE NULL END,
			       title = CASE WHEN $7 THEN $8 ELSE title END, note = CASE WHEN $9 THEN $10 ELSE note END,
			       updated_by = $11, updated_at = $6
			WHERE id = $1 AND dormitory_id = $2`,
			menuID, dormitoryID, date, period, status, now, req.Title.Set, title, req.Note.Set, note, actorUser(p))
		if db.Is(err, db.UniqueViolation, "menus_dormitory_date_period_key") {
			return apierror.ConflictCode(apierror.Conflict, "A menu for this date and meal period already exists.")
		}
		if err != nil {
			return fmt.Errorf("menus: update menu: %w", err)
		}
		return s.audit(ctx, tx, p, dormitoryID, "menu.updated", "menu", menuID, map[string]any{"status": status})
	})
	if err != nil {
		return Menu{}, err
	}
	return s.menuByID(ctx, p, m, dormitoryID, menuID)
}

// DeleteMenu soft-deletes a menu and its meals.
func (s *Service) DeleteMenu(ctx context.Context, p principal.Principal, dormitoryID, menuID uuid.UUID) error {
	if _, err := s.writer(ctx, p, dormitoryID); err != nil {
		return err
	}
	now := s.now().UTC()
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if _, err := loadMenuRow(ctx, tx, dormitoryID, menuID, true); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE meals SET deleted_at = $3, updated_at = $3 WHERE menu_id = $1 AND dormitory_id = $2 AND deleted_at IS NULL`,
			menuID, dormitoryID, now); err != nil {
			return fmt.Errorf("menus: delete meals: %w", err)
		}
		if _, err := tx.Exec(ctx, `UPDATE menus SET deleted_at = $3, updated_at = $3, updated_by = $4 WHERE id = $1 AND dormitory_id = $2`,
			menuID, dormitoryID, now, actorUser(p)); err != nil {
			return fmt.Errorf("menus: delete menu: %w", err)
		}
		return s.audit(ctx, tx, p, dormitoryID, "menu.deleted", "menu", menuID, nil)
	})
}

// CreateMeal adds a meal to a menu.
func (s *Service) CreateMeal(ctx context.Context, p principal.Principal, dormitoryID, menuID uuid.UUID, req CreateMealRequest) (MealDetail, error) {
	if _, err := s.writer(ctx, p, dormitoryID); err != nil {
		return MealDetail{}, err
	}
	if _, err := loadMenuRow(ctx, s.pool, dormitoryID, menuID, false); err != nil {
		return MealDetail{}, err
	}
	var v validate.Collector
	var count int
	if err := s.pool.QueryRow(ctx, `SELECT count(*)::int FROM meals WHERE menu_id = $1 AND dormitory_id = $2 AND deleted_at IS NULL`,
		menuID, dormitoryID).Scan(&count); err != nil {
		return MealDetail{}, fmt.Errorf("menus: count meals: %w", err)
	}
	if count >= maxMealsPerMenu {
		v.Add("meals", "too_long")
		return MealDetail{}, v.Err()
	}
	nm, err := s.validateMeal(ctx, &v, dormitoryID, "", req, count)
	if err != nil {
		return MealDetail{}, err
	}
	if err := v.Err(); err != nil {
		return MealDetail{}, err
	}
	now := s.now().UTC()
	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if err := insertMeal(ctx, tx, dormitoryID, menuID, nm, now); err != nil {
			return err
		}
		return s.audit(ctx, tx, p, dormitoryID, "meal.created", "meal", nm.ID, nil)
	})
	if err != nil {
		return MealDetail{}, err
	}
	return s.meal(ctx, p, dormitoryID, nm.ID, writeScopes...)
}

func insertMeal(ctx context.Context, q db.Querier, dormitoryID, menuID uuid.UUID, m newMeal, now time.Time) error {
	_, err := q.Exec(ctx, `
		INSERT INTO meals (id, dormitory_id, menu_id, category_id, name, description, allergens, allergen_note, position, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $10)`,
		m.ID, dormitoryID, menuID, m.CategoryID, m.Name, m.Description, m.Allergens, m.AllergenNote, m.Position, now)
	if err != nil {
		return fmt.Errorf("menus: insert meal: %w", err)
	}
	return nil
}

// UpdateMeal changes a meal; ratings stay attached.
func (s *Service) UpdateMeal(ctx context.Context, p principal.Principal, dormitoryID, mealID uuid.UUID, req UpdateMealRequest) (MealDetail, error) {
	if _, err := s.writer(ctx, p, dormitoryID); err != nil {
		return MealDetail{}, err
	}
	if !req.Name.Set && !req.Description.Set && !req.CategoryID.Set && !req.Allergens.Set && !req.AllergenNote.Set && !req.Position.Set {
		return MealDetail{}, emptyUpdate()
	}
	if _, err := loadMeal(ctx, s.pool, dormitoryID, mealID); err != nil {
		return MealDetail{}, apierror.ErrNotFound
	}
	var v validate.Collector
	sets := map[string]any{}
	if req.Name.Set {
		name := validate.Text(req.Name.Value)
		if req.Name.Null {
			v.Add("name", "invalid_value")
		}
		v.Length("name", name, 1, 150, false)
		sets["name"] = name
	}
	if req.Description.Set {
		sets["description"] = optionalText(&v, "description", req.Description.Ptr(), 0, 1000, true)
	}
	if req.AllergenNote.Set {
		sets["allergen_note"] = optionalText(&v, "allergen_note", req.AllergenNote.Ptr(), 0, 300, true)
	}
	if req.Position.Set {
		if req.Position.Null || req.Position.Value < 0 || req.Position.Value > 1000 {
			v.Add("position", "out_of_range")
		}
		sets["position"] = req.Position.Value
	}
	if req.Allergens.Set {
		if req.Allergens.Null {
			sets["allergens"] = nil
		} else {
			list, ok := checkAllergens(req.Allergens.Value)
			if !ok {
				v.Add("allergens", "invalid_value")
			}
			sets["allergens"] = list
		}
	}
	if req.CategoryID.Set {
		if req.CategoryID.Null {
			sets["category_id"] = nil
		} else if cid, err := uuid.Parse(req.CategoryID.Value); err != nil {
			v.Add("category_id", "invalid_format")
		} else if ok, err := categoryExists(ctx, s.pool, dormitoryID, cid); err != nil {
			return MealDetail{}, err
		} else if !ok {
			v.Add("category_id", "invalid_value")
		} else {
			sets["category_id"] = cid
		}
	}
	if err := v.Err(); err != nil {
		return MealDetail{}, err
	}
	now := s.now().UTC()
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		// Column names come from the fixed keys above, values are parameters.
		for _, col := range []string{"name", "description", "allergen_note", "position", "allergens", "category_id"} {
			val, ok := sets[col]
			if !ok {
				continue
			}
			if err := updateMealColumn(ctx, tx, col, dormitoryID, mealID, val, now); err != nil {
				return err
			}
		}
		return s.audit(ctx, tx, p, dormitoryID, "meal.updated", "meal", mealID, nil)
	})
	if err != nil {
		return MealDetail{}, err
	}
	return s.meal(ctx, p, dormitoryID, mealID, writeScopes...)
}

// updateMealColumn updates one column; each statement is a constant (no SQL is built from input).
func updateMealColumn(ctx context.Context, q db.Querier, col string, dormitoryID, mealID uuid.UUID, val any, now time.Time) error {
	statements := map[string]string{
		"name":          `UPDATE meals SET name = $3, updated_at = $4 WHERE id = $1 AND dormitory_id = $2`,
		"description":   `UPDATE meals SET description = $3, updated_at = $4 WHERE id = $1 AND dormitory_id = $2`,
		"allergen_note": `UPDATE meals SET allergen_note = $3, updated_at = $4 WHERE id = $1 AND dormitory_id = $2`,
		"position":      `UPDATE meals SET position = $3, updated_at = $4 WHERE id = $1 AND dormitory_id = $2`,
		"allergens":     `UPDATE meals SET allergens = $3, updated_at = $4 WHERE id = $1 AND dormitory_id = $2`,
		"category_id":   `UPDATE meals SET category_id = $3, updated_at = $4 WHERE id = $1 AND dormitory_id = $2`,
	}
	if _, err := q.Exec(ctx, statements[col], mealID, dormitoryID, val, now); err != nil {
		return fmt.Errorf("menus: update meal %s: %w", col, err)
	}
	return nil
}

// DeleteMeal soft-deletes a meal.
func (s *Service) DeleteMeal(ctx context.Context, p principal.Principal, dormitoryID, mealID uuid.UUID) error {
	if _, err := s.writer(ctx, p, dormitoryID); err != nil {
		return err
	}
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `UPDATE meals SET deleted_at = $3, updated_at = $3 WHERE id = $1 AND dormitory_id = $2 AND deleted_at IS NULL`,
			mealID, dormitoryID, s.now().UTC())
		if err != nil {
			return fmt.Errorf("menus: delete meal: %w", err)
		}
		if tag.RowsAffected() == 0 {
			return apierror.ErrNotFound
		}
		return s.audit(ctx, tx, p, dormitoryID, "meal.deleted", "meal", mealID, nil)
	})
}

// checkAllergens validates and de-duplicates allergen codes.
func checkAllergens(in []string) ([]string, bool) {
	if len(in) > len(Allergens) {
		return nil, false
	}
	seen := map[string]bool{}
	out := []string{}
	for _, a := range in {
		if !Allergens[a] || seen[a] {
			return nil, false
		}
		seen[a] = true
		out = append(out, a)
	}
	return out, true
}

// ListCategories lists the dormitory's meal categories.
func (s *Service) ListCategories(ctx context.Context, p principal.Principal, dormitoryID uuid.UUID) ([]Category, error) {
	if _, _, err := s.member(ctx, p, dormitoryID, authz.RoleMember, readScopes...); err != nil {
		return nil, err
	}
	return listCategories(ctx, s.pool, dormitoryID)
}

func listCategories(ctx context.Context, q db.Querier, dormitoryID uuid.UUID) ([]Category, error) {
	rows, err := q.Query(ctx, `SELECT id, name, position FROM meal_categories WHERE dormitory_id = $1 AND deleted_at IS NULL
		ORDER BY position, lower(name), id`, dormitoryID)
	if err != nil {
		return nil, fmt.Errorf("menus: categories: %w", err)
	}
	defer rows.Close()
	out := []Category{}
	for rows.Next() {
		var c Category
		if err := rows.Scan(&c.ID, &c.Name, &c.Position); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

func validateCategory(v *validate.Collector, req CategoryRequest, create bool) (string, int) {
	name := validate.Text(req.Name.Value)
	if req.Name.Set || create {
		if req.Name.Null {
			v.Add("name", "invalid_value")
		}
		v.Length("name", name, 1, 50, false)
	}
	position := 0
	if req.Position.Set {
		position = req.Position.Value
		if req.Position.Null || position < 0 || position > 1000 {
			v.Add("position", "out_of_range")
		}
	}
	return name, position
}

var errCategoryTaken = apierror.ConflictCode(apierror.AlreadyExists, "A category with this name already exists.")

// CreateCategory creates a meal category.
func (s *Service) CreateCategory(ctx context.Context, p principal.Principal, dormitoryID uuid.UUID, req CategoryRequest) (Category, error) {
	if _, err := s.writer(ctx, p, dormitoryID); err != nil {
		return Category{}, err
	}
	var v validate.Collector
	name, position := validateCategory(&v, req, true)
	if err := v.Err(); err != nil {
		return Category{}, err
	}
	c := Category{ID: uuid.Must(uuid.NewV7()), Name: name, Position: position}
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if err := insertCategory(ctx, tx, dormitoryID, c, s.now().UTC()); err != nil {
			return err
		}
		return s.audit(ctx, tx, p, dormitoryID, "meal_category.created", "meal_category", c.ID, nil)
	})
	return c, err
}

// categoryNameTaken compares names case-insensitively in Go (Unicode), independent of the
// database locale, which may fold only ASCII letters.
func categoryNameTaken(ctx context.Context, q db.Querier, dormitoryID, exceptID uuid.UUID, name string) (bool, error) {
	existing, err := listCategories(ctx, q, dormitoryID)
	if err != nil {
		return false, err
	}
	for _, c := range existing {
		if c.ID != exceptID && strings.EqualFold(c.Name, name) {
			return true, nil
		}
	}
	return false, nil
}

func insertCategory(ctx context.Context, q db.Querier, dormitoryID uuid.UUID, c Category, now time.Time) error {
	if taken, err := categoryNameTaken(ctx, q, dormitoryID, uuid.Nil, c.Name); err != nil || taken {
		if err != nil {
			return err
		}
		return errCategoryTaken
	}
	_, err := q.Exec(ctx, `INSERT INTO meal_categories (id, dormitory_id, name, position, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $5)`, c.ID, dormitoryID, c.Name, c.Position, now)
	if db.Is(err, db.UniqueViolation, "meal_categories_name_key") {
		return errCategoryTaken
	}
	if err != nil {
		return fmt.Errorf("menus: insert category: %w", err)
	}
	return nil
}

// UpdateCategory renames or reorders a category.
func (s *Service) UpdateCategory(ctx context.Context, p principal.Principal, dormitoryID, categoryID uuid.UUID, req CategoryRequest) (Category, error) {
	if _, err := s.writer(ctx, p, dormitoryID); err != nil {
		return Category{}, err
	}
	if !req.Name.Set && !req.Position.Set {
		return Category{}, emptyUpdate()
	}
	var v validate.Collector
	name, position := validateCategory(&v, req, false)
	if err := v.Err(); err != nil {
		return Category{}, err
	}
	var c Category
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if req.Name.Set {
			taken, err := categoryNameTaken(ctx, tx, dormitoryID, categoryID, name)
			if err != nil {
				return err
			}
			if taken {
				return errCategoryTaken
			}
		}
		err := tx.QueryRow(ctx, `
			UPDATE meal_categories SET name = CASE WHEN $3 THEN $4 ELSE name END,
			       position = CASE WHEN $5 THEN $6 ELSE position END, updated_at = $7
			WHERE id = $1 AND dormitory_id = $2 AND deleted_at IS NULL
			RETURNING id, name, position`, categoryID, dormitoryID, req.Name.Set, name, req.Position.Set, position, s.now().UTC()).
			Scan(&c.ID, &c.Name, &c.Position)
		if errors.Is(err, pgx.ErrNoRows) {
			return apierror.ErrNotFound
		}
		if db.Is(err, db.UniqueViolation, "meal_categories_name_key") {
			return errCategoryTaken
		}
		if err != nil {
			return fmt.Errorf("menus: update category: %w", err)
		}
		return s.audit(ctx, tx, p, dormitoryID, "meal_category.updated", "meal_category", categoryID, nil)
	})
	return c, err
}

// DeleteCategory soft-deletes a category; its meals are shown without a category.
func (s *Service) DeleteCategory(ctx context.Context, p principal.Principal, dormitoryID, categoryID uuid.UUID) error {
	if _, err := s.writer(ctx, p, dormitoryID); err != nil {
		return err
	}
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `UPDATE meal_categories SET deleted_at = $3, updated_at = $3 WHERE id = $1 AND dormitory_id = $2 AND deleted_at IS NULL`,
			categoryID, dormitoryID, s.now().UTC())
		if err != nil {
			return fmt.Errorf("menus: delete category: %w", err)
		}
		if tag.RowsAffected() == 0 {
			return apierror.ErrNotFound
		}
		return s.audit(ctx, tx, p, dormitoryID, "meal_category.deleted", "meal_category", categoryID, nil)
	})
}

func fieldIndex(prefix string, i int) string { return prefix + "[" + strconv.Itoa(i) + "]" }
