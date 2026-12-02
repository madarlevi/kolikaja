// SPDX-License-Identifier: AGPL-3.0-only
// Copyright (C) 2026 madarlevi
import { useState } from "react";
import { useTranslation } from "react-i18next";
import { Link } from "react-router";
import type { Schemas } from "@/api/client";
import { cn } from "@/lib/cn";
import { groupByCategory, MealCard } from "./MealCard";
import { usePeriodFilter } from "./preferences";

type Menu = Schemas["Menu"];

const PERIOD_ORDER: Schemas["MealPeriod"][] = ["breakfast", "lunch", "dinner", "all_day"];

export function sortMenus(menus: Menu[]): Menu[] {
  return [...menus].sort((a, b) => PERIOD_ORDER.indexOf(a.meal_period) - PERIOD_ORDER.indexOf(b.meal_period));
}

/** "N meals hidden – settings": shown where the member's preferences hid meal periods. */
export function HiddenPeriodsLink({ count }: { count: number }) {
  const { t } = useTranslation();
  if (count === 0) return null;
  return (
    <p className="mb-3 text-xs text-muted">
      <Link to="/profile#preferences" className="inline-flex min-h-11 items-center underline underline-offset-2 hover:text-fg">
        {t("preferences.hiddenLink", { count })}
      </Link>
    </p>
  );
}

/** The menus of one day: a meal-period switcher when there is more than one, then poster cards by category. */
export function DayMenusView({ menus, dormitoryId, compact = false }: { menus: Menu[]; dormitoryId: string; compact?: boolean }) {
  const { t } = useTranslation();
  const filter = usePeriodFilter(dormitoryId);
  const { visible, hiddenCount } = filter(menus);
  const sorted = sortMenus(visible);
  const [selected, setSelected] = useState<string | null>(null);
  const current = sorted.find((m) => m.id === selected) ?? sorted[0];
  if (!current) {
    return hiddenCount > 0 ? (
      <div>
        <p className="text-sm text-muted">{t("preferences.allHidden")}</p>
        <HiddenPeriodsLink count={hiddenCount} />
      </div>
    ) : null;
  }
  return (
    <div>
      <HiddenPeriodsLink count={hiddenCount} />
      {sorted.length > 1 && (
        <div role="tablist" aria-label={t("menu.periods")} className="mb-4 inline-flex rounded-control bg-surface p-1">
          {sorted.map((m) => (
            <button
              key={m.id}
              type="button"
              role="tab"
              aria-selected={m.id === current.id}
              onClick={() => setSelected(m.id)}
              className={cn("min-h-11 rounded-control px-4 text-sm font-medium", m.id === current.id ? "bg-accent text-on-accent" : "text-muted hover:text-fg")}
            >
              {t(`menu.period.${m.meal_period}`)}
            </button>
          ))}
        </div>
      )}
      {(current.title || current.note) && (
        <div className="mb-4">
          {current.title && <p className="font-semibold">{current.title}</p>}
          {current.note && <p className="text-sm text-muted">{current.note}</p>}
        </div>
      )}
      {current.meals.length === 0 ? (
        <p className="text-sm text-muted">{t("menu.noMeals")}</p>
      ) : (
        groupByCategory(current.meals).map((g) => (
          <section key={g.name ?? "-"} className="mb-6" aria-label={g.name ?? t("menu.otherMeals")}>
            {g.name && <h2 className="mb-3 text-sm font-semibold tracking-wide text-muted uppercase">{g.name}</h2>}
            <ul
              className={cn(
                "grid gap-3",
                compact ? "grid-cols-2 sm:grid-cols-3 lg:grid-cols-5" : "grid-cols-2 sm:grid-cols-3 lg:grid-cols-4 xl:grid-cols-5",
              )}
            >
              {g.meals.map((meal) => (
                <MealCard key={meal.id} meal={meal} href={`/d/${dormitoryId}/meals/${meal.id}`} compact={compact} />
              ))}
            </ul>
          </section>
        ))
      )}
    </div>
  );
}
