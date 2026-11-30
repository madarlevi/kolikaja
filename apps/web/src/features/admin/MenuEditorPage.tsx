// SPDX-License-Identifier: AGPL-3.0-only
// Copyright (C) 2026 madarlevi
//
// Weekly menu editor. Menus normally arrive from the dormitory's menu application through the
// import API (docs/integration/menu-api.md); this page is for corrections and manual entry.
import { ChevronLeft, ChevronRight, ImageIcon, Info, Pencil, Plus, Trash2 } from "lucide-react";
import { useState, type FormEvent } from "react";
import { useTranslation } from "react-i18next";
import { Link, useSearchParams } from "react-router";
import type { Schemas } from "@/api/client";
import { Badge, Button, Card, CheckboxField, SelectField, TextAreaField, TextField } from "@/components/ui/controls";
import { Dialog, useSnackbar } from "@/components/ui/overlay";
import { PageTitle } from "@/components/ui/page";
import { QueryView, Skeleton, useErrorMessage } from "@/components/ui/states";
import { useMeta } from "@/features/auth/queries";
import { atLeast, useDormitory } from "@/features/dormitories/queries";
import { sortMenus } from "@/features/menus/MenuSections";
import { addDays, formatDay, todayIn, weekStart } from "@/lib/dates";
import { isFormLevel, useFieldErrors } from "@/lib/useFieldErrors";
import { useAdminContext } from "./AdminLayout";
import { StockPhotoDialog } from "./StockPhotoDialog";
import {
  useCategories,
  useCreateMeal,
  useCreateMenu,
  useDeleteMeal,
  useDeleteMenu,
  useMenuRange,
  useUpdateMeal,
  useUpdateMenu,
} from "./queries";

type Menu = Schemas["Menu"];
type Meal = Schemas["MealSummary"];
type Period = Schemas["MealPeriod"];
type Allergen = Schemas["Allergen"];

export const PERIODS: Period[] = ["breakfast", "lunch", "dinner", "all_day"];
export const ALLERGENS: Allergen[] = [
  "gluten",
  "crustaceans",
  "eggs",
  "fish",
  "peanuts",
  "soybeans",
  "milk",
  "tree_nuts",
  "celery",
  "mustard",
  "sesame",
  "sulphites",
  "lupin",
  "molluscs",
];
const DATE = /^\d{4}-\d{2}-\d{2}$/;

export default function MenuEditorPage() {
  const { t, i18n } = useTranslation();
  const { dormitoryId, membership } = useAdminContext();
  const [params, setParams] = useSearchParams();
  const requested = params.get("week");
  const start = weekStart(requested && DATE.test(requested) ? requested : todayIn("Europe/Budapest"));
  const end = addDays(start, 6);
  const range = useMenuRange(dormitoryId, start, end);
  const days = Array.from({ length: 7 }, (_, i) => addDays(start, i));
  const isAdmin = atLeast(membership.role, "admin");

  return (
    <>
      <PageTitle title={t("admin.menus.title")}>{t("admin.menus.title")}</PageTitle>
      <Card className="mb-5 flex gap-3 text-sm">
        <Info size={18} aria-hidden="true" className="mt-0.5 shrink-0 text-accent" />
        <p>
          {t("admin.menus.integrationNote")}{" "}
          {isAdmin && (
            <Link to="../api-keys" className="font-semibold text-accent underline">
              {t("admin.apiKeys.title")}
            </Link>
          )}
        </p>
      </Card>
      <div className="mb-5 flex items-center justify-between gap-2">
        <Button variant="ghost" className="px-2" aria-label={t("menu.prevWeek")} onClick={() => setParams({ week: addDays(start, -7) })}>
          <ChevronLeft aria-hidden="true" />
        </Button>
        <p className="tabular text-sm font-medium" aria-live="polite">
          {formatDay(start, i18n.language, { year: "numeric", month: "short", day: "numeric" })} – {formatDay(end, i18n.language, { month: "short", day: "numeric" })}
        </p>
        <Button variant="ghost" className="px-2" aria-label={t("menu.nextWeek")} onClick={() => setParams({ week: addDays(start, 7) })}>
          <ChevronRight aria-hidden="true" />
        </Button>
      </div>
      <QueryView
        query={range}
        loading={
          <div className="flex flex-col gap-3">
            {days.map((d) => (
              <Skeleton key={d} className="h-24 w-full" />
            ))}
          </div>
        }
      >
        {(data) => (
          <ol className="flex flex-col gap-4">
            {days.map((day) => (
              <DayEditor key={day} day={day} menus={sortMenus(data.data.filter((m) => m.menu_date === day))} dormitoryId={dormitoryId} />
            ))}
          </ol>
        )}
      </QueryView>
    </>
  );
}

function DayEditor({ day, menus, dormitoryId }: { day: string; menus: Menu[]; dormitoryId: string }) {
  const { t, i18n } = useTranslation();
  const [adding, setAdding] = useState(false);
  const taken = new Set(menus.map((m) => m.meal_period));
  const free = PERIODS.filter((p) => !taken.has(p));
  return (
    <li>
      <Card as="section" className="flex flex-col gap-3">
        <div className="flex flex-wrap items-center justify-between gap-2">
          <h2 className="font-semibold first-letter:uppercase">{formatDay(day, i18n.language)}</h2>
          {free.length > 0 && (
            <Button variant="ghost" className="text-sm" icon={<Plus size={16} aria-hidden="true" />} onClick={() => setAdding(true)}>
              {t("admin.menus.addMenu")}
            </Button>
          )}
        </div>
        {menus.length === 0 && <p className="text-sm text-muted">{t("menu.noMenu")}</p>}
        {menus.map((menu) => (
          <MenuBlock key={menu.id} menu={menu} dormitoryId={dormitoryId} />
        ))}
      </Card>
      <Dialog open={adding} onOpenChange={setAdding} title={t("admin.menus.addMenu")}>
        <MenuForm dormitoryId={dormitoryId} day={day} periods={free} onDone={() => setAdding(false)} />
      </Dialog>
    </li>
  );
}

function MenuBlock({ menu, dormitoryId }: { menu: Menu; dormitoryId: string }) {
  const { t } = useTranslation();
  const update = useUpdateMenu(dormitoryId);
  const remove = useDeleteMenu(dormitoryId);
  const snackbar = useSnackbar();
  const message = useErrorMessage();
  const [editing, setEditing] = useState(false);
  const [confirmDelete, setConfirmDelete] = useState(false);
  const [mealDialog, setMealDialog] = useState<Meal | "new" | null>(null);
  const [photoMeal, setPhotoMeal] = useState<Meal | null>(null);
  const meta = useMeta();
  const dormitory = useDormitory(dormitoryId);
  const stockPhotos = meta.data?.stock_photos_available === true && dormitory.data?.settings.stock_photos_enabled === true;
  const published = menu.status === "published";

  return (
    <div className="rounded-control border border-line p-3">
      <div className="flex flex-wrap items-center gap-2">
        <h3 className="font-medium">{t(`menu.period.${menu.meal_period}`)}</h3>
        <Badge tone={published ? "accent" : "neutral"}>{t(`menu.status.${menu.status}`)}</Badge>
        {menu.title && <span className="text-sm text-muted">· {menu.title}</span>}
        <div className="ml-auto flex flex-wrap gap-1">
          <Button
            variant={published ? "secondary" : "primary"}
            className="text-sm"
            busy={update.isPending}
            onClick={() =>
              update.mutate(
                { menuId: menu.id, body: { status: published ? "draft" : "published" } },
                { onSuccess: () => snackbar(t(published ? "admin.menus.unpublished" : "admin.menus.published")), onError: (e) => snackbar(message(e)) },
              )
            }
          >
            {t(published ? "admin.menus.unpublish" : "admin.menus.publish")}
          </Button>
          <Button variant="ghost" className="px-3" aria-label={t("admin.menus.editMenu")} onClick={() => setEditing(true)}>
            <Pencil size={16} aria-hidden="true" />
          </Button>
          <Button variant="ghost" className="px-3" aria-label={t("admin.menus.deleteMenu")} onClick={() => setConfirmDelete(true)}>
            <Trash2 size={16} aria-hidden="true" />
          </Button>
        </div>
      </div>
      <ul className="mt-2 divide-y divide-line">
        {menu.meals.map((meal) => (
          <li key={meal.id} className="flex items-center gap-2 py-1.5">
            <div className="min-w-0 flex-1">
              <p className="truncate text-sm font-medium">{meal.name}</p>
              <p className="truncate text-xs text-muted">
                {[meal.category?.name, meal.allergens === null ? t("meal.allergensUnknownShort") : meal.allergens.map((a) => t(`allergen.${a}`)).join(", ")]
                  .filter(Boolean)
                  .join(" · ")}
              </p>
            </div>
            {stockPhotos && (
              <Button variant="ghost" className="px-3 text-sm" aria-label={t("stockPhoto.admin.openNamed", { name: meal.name })} icon={<ImageIcon size={16} aria-hidden="true" />} onClick={() => setPhotoMeal(meal)}>
                {t("stockPhoto.admin.open")}
              </Button>
            )}
            <Button variant="ghost" className="px-3" aria-label={t("admin.menus.editMealNamed", { name: meal.name })} onClick={() => setMealDialog(meal)}>
              <Pencil size={16} aria-hidden="true" />
            </Button>
          </li>
        ))}
      </ul>
      <Button variant="ghost" className="mt-1 text-sm" icon={<Plus size={16} aria-hidden="true" />} disabled={menu.meals.length >= 30} onClick={() => setMealDialog("new")}>
        {t("admin.menus.addMeal")}
      </Button>

      {photoMeal && <StockPhotoDialog key={photoMeal.id} dormitoryId={dormitoryId} dishName={photoMeal.name} open onOpenChange={(o) => !o && setPhotoMeal(null)} />}
      <Dialog open={editing} onOpenChange={setEditing} title={t("admin.menus.editMenu")}>
        <MenuForm dormitoryId={dormitoryId} day={menu.menu_date} menu={menu} periods={PERIODS} onDone={() => setEditing(false)} />
      </Dialog>
      <Dialog open={mealDialog !== null} onOpenChange={(o) => !o && setMealDialog(null)} title={mealDialog === "new" ? t("admin.menus.addMeal") : t("admin.menus.editMeal")}>
        {mealDialog !== null && (
          <MealForm dormitoryId={dormitoryId} menuId={menu.id} meal={mealDialog === "new" ? null : mealDialog} nextPosition={menu.meals.length} onDone={() => setMealDialog(null)} />
        )}
      </Dialog>
      <Dialog open={confirmDelete} onOpenChange={setConfirmDelete} title={t("admin.menus.deleteMenu")} description={t("admin.menus.deleteMenuText")}>
        {remove.isError && (
          <p role="alert" className="mb-3 text-sm text-danger">
            {message(remove.error)}
          </p>
        )}
        <div className="flex justify-end gap-2">
          <Button onClick={() => setConfirmDelete(false)}>{t("action.cancel")}</Button>
          <Button variant="danger" busy={remove.isPending} onClick={() => remove.mutate(menu.id, { onSuccess: () => setConfirmDelete(false) })}>
            {t("action.delete")}
          </Button>
        </div>
      </Dialog>
    </div>
  );
}

function MenuForm({ dormitoryId, day, menu, periods, onDone }: { dormitoryId: string; day: string; menu?: Menu; periods: Period[]; onDone: () => void }) {
  const { t } = useTranslation();
  const create = useCreateMenu(dormitoryId);
  const update = useUpdateMenu(dormitoryId);
  const mutation = menu ? update : create;
  const message = useErrorMessage();
  const fieldError = useFieldErrors(mutation.error);
  const [form, setForm] = useState({
    meal_period: menu?.meal_period ?? periods[0] ?? "lunch",
    title: menu?.title ?? "",
    note: menu?.note ?? "",
    status: menu?.status ?? "draft",
  });

  const submit = (e: FormEvent) => {
    e.preventDefault();
    const title = form.title.trim();
    const note = form.note.trim();
    if (menu) {
      update.mutate(
        { menuId: menu.id, body: { meal_period: form.meal_period, status: form.status, title: title || null, note: note || null } },
        { onSuccess: onDone },
      );
    } else {
      create.mutate(
        { menu_date: day, meal_period: form.meal_period, status: form.status, ...(title ? { title } : {}), ...(note ? { note } : {}) },
        { onSuccess: onDone },
      );
    }
  };

  return (
    <form onSubmit={submit} className="flex flex-col gap-4">
      <SelectField label={t("admin.menus.period")} value={form.meal_period} error={fieldError("meal_period")} onChange={(e) => setForm({ ...form, meal_period: e.target.value as Period })}>
        {periods.map((p) => (
          <option key={p} value={p}>
            {t(`menu.period.${p}`)}
          </option>
        ))}
      </SelectField>
      <TextField label={t("admin.menus.menuTitle")} hint={t("admin.optional")} maxLength={100} value={form.title} error={fieldError("title")} onChange={(e) => setForm({ ...form, title: e.target.value })} />
      <TextAreaField label={t("admin.menus.note")} hint={t("admin.optional")} maxLength={1000} value={form.note} error={fieldError("note")} onChange={(e) => setForm({ ...form, note: e.target.value })} />
      <SelectField label={t("admin.menus.status")} value={form.status} onChange={(e) => setForm({ ...form, status: e.target.value as Schemas["MenuStatus"] })}>
        <option value="draft">{t("menu.status.draft")}</option>
        <option value="published">{t("menu.status.published")}</option>
      </SelectField>
      {isFormLevel(mutation.error, ["meal_period", "title", "note"]) && (
        <p role="alert" className="text-sm text-danger">
          {message(mutation.error)}
        </p>
      )}
      <Button type="submit" variant="primary" busy={mutation.isPending}>
        {t("action.save")}
      </Button>
    </form>
  );
}

function MealForm({ dormitoryId, menuId, meal, nextPosition, onDone }: { dormitoryId: string; menuId: string; meal: Meal | null; nextPosition: number; onDone: () => void }) {
  const { t } = useTranslation();
  const categories = useCategories(dormitoryId);
  const create = useCreateMeal(dormitoryId);
  const update = useUpdateMeal(dormitoryId);
  const remove = useDeleteMeal(dormitoryId);
  const mutation = meal ? update : create;
  const message = useErrorMessage();
  const fieldError = useFieldErrors(mutation.error);
  const [form, setForm] = useState({
    name: meal?.name ?? "",
    description: meal?.description ?? "",
    category_id: meal?.category?.id ?? "",
    allergensKnown: meal ? meal.allergens !== null : true,
    allergens: new Set<Allergen>(meal?.allergens ?? []),
    allergen_note: meal?.allergen_note ?? "",
    position: meal?.position ?? nextPosition,
  });

  const toggle = (a: Allergen) => {
    const next = new Set(form.allergens);
    if (next.has(a)) next.delete(a);
    else next.add(a);
    setForm({ ...form, allergens: next });
  };

  const submit = (e: FormEvent) => {
    e.preventDefault();
    const allergens = form.allergensKnown ? ALLERGENS.filter((a) => form.allergens.has(a)) : null;
    const description = form.description.trim();
    const note = form.allergen_note.trim();
    if (meal) {
      update.mutate(
        {
          mealId: meal.id,
          body: {
            name: form.name.trim(),
            description: description || null,
            category_id: form.category_id || null,
            allergens,
            allergen_note: note || null,
            position: form.position,
          },
        },
        { onSuccess: onDone },
      );
    } else {
      create.mutate(
        {
          menuId,
          body: {
            name: form.name.trim(),
            category_id: form.category_id || null,
            allergens,
            position: form.position,
            ...(description ? { description } : {}),
            ...(note ? { allergen_note: note } : {}),
          },
        },
        { onSuccess: onDone },
      );
    }
  };

  return (
    <form onSubmit={submit} className="flex flex-col gap-4">
      <TextField label={t("admin.menus.mealName")} required maxLength={150} value={form.name} error={fieldError("name")} onChange={(e) => setForm({ ...form, name: e.target.value })} />
      <TextAreaField
        label={t("admin.menus.mealDescription")}
        hint={t("admin.optional")}
        maxLength={1000}
        value={form.description}
        error={fieldError("description")}
        onChange={(e) => setForm({ ...form, description: e.target.value })}
      />
      <SelectField
        label={t("admin.menus.category")}
        hint={categories.data?.data.length ? undefined : t("admin.menus.noCategories")}
        value={form.category_id}
        error={fieldError("category_id")}
        onChange={(e) => setForm({ ...form, category_id: e.target.value })}
      >
        <option value="">{t("admin.menus.noCategory")}</option>
        {categories.data?.data.map((c) => (
          <option key={c.id} value={c.id}>
            {c.name}
          </option>
        ))}
      </SelectField>
      <fieldset className="flex flex-col gap-3">
        <legend className="mb-1 text-sm font-medium">{t("meal.allergens")}</legend>
        <CheckboxField
          label={t("admin.menus.allergensKnown")}
          hint={t("admin.menus.allergensKnownHint")}
          checked={form.allergensKnown}
          onChange={(e) => setForm({ ...form, allergensKnown: e.target.checked })}
        />
        {form.allergensKnown && (
          <div className="grid grid-cols-2 gap-2 sm:grid-cols-3">
            {ALLERGENS.map((a) => (
              <CheckboxField key={a} label={t(`allergen.${a}`)} checked={form.allergens.has(a)} onChange={() => toggle(a)} />
            ))}
          </div>
        )}
        {fieldError("allergens") && <p className="text-sm text-danger">{fieldError("allergens")}</p>}
      </fieldset>
      <TextField
        label={t("admin.menus.allergenNote")}
        hint={t("admin.optional")}
        maxLength={300}
        value={form.allergen_note}
        error={fieldError("allergen_note")}
        onChange={(e) => setForm({ ...form, allergen_note: e.target.value })}
      />
      <TextField
        label={t("admin.menus.position")}
        type="number"
        min={0}
        max={1000}
        value={form.position}
        error={fieldError("position")}
        onChange={(e) => setForm({ ...form, position: Math.max(0, Math.min(1000, Number(e.target.value) || 0)) })}
      />
      {isFormLevel(mutation.error, ["name", "description", "category_id", "allergens", "allergen_note", "position"]) && (
        <p role="alert" className="text-sm text-danger">
          {message(mutation.error)}
        </p>
      )}
      <div className="flex flex-wrap justify-between gap-2">
        {meal ? (
          <Button variant="danger" busy={remove.isPending} icon={<Trash2 size={16} aria-hidden="true" />} onClick={() => remove.mutate(meal.id, { onSuccess: onDone })}>
            {t("admin.menus.deleteMeal")}
          </Button>
        ) : (
          <span />
        )}
        <Button type="submit" variant="primary" busy={mutation.isPending}>
          {t("action.save")}
        </Button>
      </div>
      {meal && <p className="text-xs text-muted">{t("admin.menus.deleteMealNote")}</p>}
    </form>
  );
}
