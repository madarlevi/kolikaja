// SPDX-License-Identifier: AGPL-3.0-only
// Copyright (C) 2026 madarlevi
//
// Meal poster card (DESIGN §4.1): 3:4 photo area, name over a scrim, community average with its
// count, recommendation share from 3 votes, and the caller's own rating. One link, one focus stop.
import { MessageSquare, Star, ThumbsUp } from "lucide-react";
import { useTranslation } from "react-i18next";
import { Link } from "react-router";
import type { Schemas } from "@/api/client";
import { formatNumber } from "@/lib/dates";
import { cn } from "@/lib/cn";
import { useState } from "react";
import { useDormitoryContext } from "@/app/Layout";
import { ReportButton } from "@/features/photos/ReportDialog";
import { MealImage, shownStockPhoto, StockAttribution, type MealImageStatus } from "./MealImage";

type Meal = Schemas["MealSummary"];

export function StatsLine({ stats, compact = false }: { stats: Schemas["MealStats"]; compact?: boolean }) {
  const { t, i18n } = useTranslation();
  const votes = stats.recommended_count + stats.not_recommended_count;
  const share = votes >= 3 ? Math.round((stats.recommended_count / votes) * 100) : null;
  if (stats.rating_count === 0) {
    return <span className="text-sm text-muted">{t("stats.noRatings")}</span>;
  }
  return (
    <span className={cn("tabular flex flex-wrap items-center gap-x-3 gap-y-1", compact ? "text-xs" : "text-sm")}>
      <span className="flex items-center gap-1">
        <Star size={14} aria-hidden="true" className="text-accent" />
        {stats.rating_average !== null ? (
          <>
            <span className="font-semibold">{formatNumber(stats.rating_average, i18n.language)}</span>
            <span className="text-muted">· {t("stats.count", { count: stats.rating_count })}</span>
          </>
        ) : (
          <span className="text-muted">{t("stats.fewRatings", { count: stats.rating_count })}</span>
        )}
      </span>
      {share !== null && (
        <span className="flex items-center gap-1">
          <ThumbsUp size={14} aria-hidden="true" />
          {t("stats.recommendShare", { percent: share })}
        </span>
      )}
    </span>
  );
}

export function MealCard({ meal, href, compact = false }: { meal: Meal; href: string; compact?: boolean }) {
  const { t } = useTranslation();
  const [imageStatus, setImageStatus] = useState<MealImageStatus>("loading");
  const stock = shownStockPhoto(meal);
  const { dormitoryId } = useDormitoryContext();
  return (
    <li className="relative overflow-hidden rounded-card bg-surface">
      <Link to={href} className="group block overflow-hidden rounded-card bg-surface transition-colors duration-150 hover:bg-raised">
        <div className={cn("relative w-full overflow-hidden bg-raised", compact ? "aspect-[4/3]" : "aspect-[3/4]")}>
          <MealImage meal={meal} variant="card" onStatus={setImageStatus} />
          <div className="absolute inset-x-0 bottom-0 bg-gradient-to-t from-[color-mix(in_srgb,var(--kk-bg)_85%,transparent)] to-transparent p-3 pt-10">
            {meal.category && <span className="mb-1 block text-xs font-medium text-muted">{meal.category.name}</span>}
            <span className={cn("line-clamp-2 font-semibold text-fg", compact ? "text-sm" : "text-base")}>{meal.name}</span>
          </div>
        </div>
        <div className="flex flex-col gap-1 p-3">
          <StatsLine stats={meal.stats} compact={compact} />
          {meal.comment_count > 0 && (
            <span className="tabular flex items-center gap-1 text-xs text-muted">
              <MessageSquare size={14} aria-hidden="true" />
              {t("comments.count", { count: meal.comment_count })}
            </span>
          )}
          {meal.my_rating !== null && (
            <span className="text-xs text-muted">
              {t("stats.mine")}: <span className="font-semibold text-fg">{meal.my_rating}</span>
            </span>
          )}
        </div>
      </Link>
      {(meal.cover_photo !== null || stock !== null) && (
        <ReportButton
          overlay
          dormitoryId={dormitoryId}
          targetType={meal.cover_photo ? "photo" : "stock_photo"}
          targetId={meal.cover_photo ? meal.cover_photo.id : meal.id}
          className="absolute top-2 right-2"
        />
      )}
      {stock && imageStatus === "loaded" && (
        <div className="px-3 pb-2">
          <StockAttribution photo={stock} compact />
        </div>
      )}
    </li>
  );
}

/** Meals grouped by category in the dormitory's order (meals without category last). */
export function groupByCategory(meals: Meal[]): Array<{ name: string | null; meals: Meal[] }> {
  const groups = new Map<string, { name: string | null; position: number; meals: Meal[] }>();
  for (const meal of meals) {
    const key = meal.category?.id ?? "";
    const group = groups.get(key) ?? { name: meal.category?.name ?? null, position: meal.category?.position ?? Number.MAX_SAFE_INTEGER, meals: [] };
    group.meals.push(meal);
    groups.set(key, group);
  }
  return [...groups.values()].sort((a, b) => a.position - b.position).map(({ name, meals: m }) => ({ name, meals: m }));
}
