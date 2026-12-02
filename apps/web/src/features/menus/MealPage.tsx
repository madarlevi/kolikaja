// SPDX-License-Identifier: AGPL-3.0-only
// Copyright (C) 2026 madarlevi
import { ArrowLeft, ThumbsDown, ThumbsUp } from "lucide-react";
import { useState } from "react";
import { useTranslation } from "react-i18next";
import { useNavigate, useParams } from "react-router";
import type { Schemas } from "@/api/client";
import { useDormitoryContext } from "@/app/Layout";
import { Badge, Button, Card } from "@/components/ui/controls";
import { useSnackbar } from "@/components/ui/overlay";
import { PageTitle } from "@/components/ui/page";
import { QueryView, Skeleton, useErrorMessage } from "@/components/ui/states";
import { formatDateTime, formatDay, formatNumber } from "@/lib/dates";
import { cn } from "@/lib/cn";
import { StatsLine } from "./MealCard";
import { MealImage, shownStockPhoto, StockAttribution, type MealImageStatus } from "./MealImage";
import { useMeal, useRateMeal, useRecommendMeal, type MealDetail, type RatingValue, type Recommendation } from "./queries";
import { RATING_VALUES, RatingControl } from "./RatingControl";
import { CoverPanel, PhotoGallery, useCanUpload } from "@/features/photos/PhotoSection";
import { UploadPhoto } from "@/features/photos/UploadPhoto";
import { CoverPickerButton } from "@/features/photos/CoverPickerDialog";
import { CommentSection } from "@/features/comments/CommentSection";
import { atLeast } from "@/features/dormitories/queries";

export function MealPage() {
  const { t } = useTranslation();
  const { dormitoryId } = useDormitoryContext();
  const { mealId = "" } = useParams();
  const meal = useMeal(dormitoryId, mealId);
  const navigate = useNavigate();
  return (
    <>
      <button
        type="button"
        onClick={() => (window.history.length > 1 ? void navigate(-1) : void navigate(`/d/${dormitoryId}`))}
        className="mb-3 inline-flex min-h-11 items-center gap-2 text-sm text-muted hover:text-fg"
      >
        <ArrowLeft size={16} aria-hidden="true" />
        {t("action.back")}
      </button>
      <QueryView
        query={meal}
        loading={
          <div className="grid gap-6 md:grid-cols-[minmax(0,2fr)_minmax(0,3fr)]">
            <Skeleton className="aspect-[3/4] w-full rounded-card" />
            <div className="flex flex-col gap-3">
              <Skeleton className="h-8 w-2/3" />
              <Skeleton className="h-14 w-full" />
              <Skeleton className="h-40 w-full" />
            </div>
          </div>
        }
      >
        {(m) => <MealDetailView meal={m} dormitoryId={dormitoryId} />}
      </QueryView>
    </>
  );
}

function MealDetailView({ meal, dormitoryId }: { meal: MealDetail; dormitoryId: string }) {
  const { t, i18n } = useTranslation();
  const rate = useRateMeal(dormitoryId, meal.id);
  const recommend = useRecommendMeal(dormitoryId, meal.id);
  const snackbar = useSnackbar();
  const message = useErrorMessage();

  const onRate = (value: RatingValue | null) => {
    const previous = meal.my_rating as RatingValue | null;
    rate.mutate(
      { value },
      {
        onSuccess: () =>
          snackbar(value === null ? t("rating.removed") : t("rating.saved", { value }), {
            label: t("action.undo"),
            run: () => rate.mutate({ value: previous }),
          }),
        onError: (e) => snackbar(message(e)),
      },
    );
  };

  const onRecommend = (value: Recommendation) => {
    recommend.mutate(meal.my_recommendation === value ? null : value, { onError: (e) => snackbar(message(e)) });
  };

  const [now] = useState(() => Date.now());
  const closed = meal.rating_closes_at !== null && new Date(meal.rating_closes_at).getTime() <= now;
  const closedReason = closed ? t("rating.closed") : t("rating.notYet");
  const stockPhoto = shownStockPhoto(meal);
  const { membership } = useDormitoryContext();
  const moderator = atLeast(membership.role, "moderator");
  const [imageStatus, setImageStatus] = useState<MealImageStatus>("loading");
  const canUpload = useCanUpload(dormitoryId, meal);

  return (
    <div className="flex flex-col gap-6">
      <div className="grid gap-6 md:grid-cols-[minmax(0,2fr)_minmax(0,3fr)]">
        <div>
          <div className="relative aspect-[3/4] w-full overflow-hidden rounded-card bg-raised">
            <MealImage meal={meal} variant="detail" onStatus={setImageStatus} />
          </div>
          {stockPhoto !== null && imageStatus === "loaded" && <StockAttribution photo={stockPhoto} />}
          <CoverPanel dormitoryId={dormitoryId} meal={meal} />
          {moderator && (
            <div className="mt-3 flex flex-col items-start gap-2">
              <CoverPickerButton dormitoryId={dormitoryId} meal={meal} />
              {meal.cover_mode === "photo" && <Badge tone="accent">{t("cover.pinnedHint")}</Badge>}
              {meal.cover_mode === "none" && <p className="text-xs text-muted">{t("cover.modeNone")}</p>}
            </div>
          )}
        </div>
  
        <div className="flex flex-col gap-5">
          <div>
            <PageTitle title={meal.name}>{meal.name}</PageTitle>
            <p className="-mt-3 flex flex-wrap items-center gap-2 text-sm text-muted">
              {meal.category && <Badge>{meal.category.name}</Badge>}
              <span className="first-letter:uppercase">{formatDay(meal.menu.menu_date, i18n.language)}</span>
              <span>· {t(`menu.period.${meal.menu.meal_period}`)}</span>
              {meal.menu.status === "draft" && <Badge tone="danger">{t("menu.status.draft")}</Badge>}
            </p>
            {meal.description && <p className="mt-3">{meal.description}</p>}
          </div>
  
          <Card as="section">
            <h2 className="mb-3 font-semibold">{t("rating.title")}</h2>
            <RatingControl value={meal.my_rating as RatingValue | null} onChange={onRate} disabled={!meal.rating_open} disabledReason={closedReason} />
            <div className="mt-2 flex flex-wrap items-center justify-between gap-2">
              {meal.my_rating !== null && meal.rating_open && (
                <Button variant="ghost" className="px-2 text-sm" onClick={() => onRate(null)}>
                  {t("rating.remove")}
                </Button>
              )}
              {meal.rating_open && meal.rating_closes_at && (
                <span className="text-xs text-muted">{t("rating.closesAt", { date: formatDateTime(meal.rating_closes_at, i18n.language) })}</span>
              )}
            </div>
            <div className="mt-4 flex flex-wrap gap-2" role="group" aria-label={t("recommend.title")}>
              <Button
                aria-pressed={meal.my_recommendation === "recommended"}
                disabled={!meal.rating_open}
                onClick={() => onRecommend("recommended")}
                className={cn(meal.my_recommendation === "recommended" && "border-rating-5 bg-raised text-rating-5")}
                icon={<ThumbsUp size={18} aria-hidden="true" />}
              >
                {t("recommend.yes")}
              </Button>
              <Button
                aria-pressed={meal.my_recommendation === "not_recommended"}
                disabled={!meal.rating_open}
                onClick={() => onRecommend("not_recommended")}
                className={cn(meal.my_recommendation === "not_recommended" && "border-rating-1 bg-raised text-rating-1")}
                icon={<ThumbsDown size={18} aria-hidden="true" />}
              >
                {t("recommend.no")}
              </Button>
            </div>
          </Card>
  
          <StatsCard stats={meal.stats} />
  
          <Card as="section">
            <h2 className="mb-2 font-semibold">{t("meal.allergens")}</h2>
            {meal.allergens === null ? (
              <p className="text-sm text-muted">{t("meal.allergensUnknown")}</p>
            ) : meal.allergens.length === 0 ? (
              <p className="text-sm">{t("meal.allergensNone")}</p>
            ) : (
              <ul className="flex flex-wrap gap-2">
                {meal.allergens.map((a) => (
                  <li key={a}>
                    <Badge>{t(`allergen.${a}`)}</Badge>
                  </li>
                ))}
              </ul>
            )}
            {meal.allergen_note && <p className="mt-2 text-sm">{meal.allergen_note}</p>}
            <p className="mt-3 text-xs text-muted">{t("meal.allergenNotice")}</p>
          </Card>
        </div>
      </div>
      <CommentSection dormitoryId={dormitoryId} mealId={meal.id} />
      <PhotoGallery dormitoryId={dormitoryId} meal={meal} upload={canUpload ? <UploadPhoto dormitoryId={dormitoryId} mealId={meal.id} /> : null} />
    </div>
  );
}

const BAR: Record<RatingValue, string> = { 1: "bg-rating-1", 2: "bg-rating-2", 3: "bg-rating-3", 4: "bg-rating-4", 5: "bg-rating-5" };

function StatsCard({ stats }: { stats: Schemas["MealStats"] }) {
  const { t, i18n } = useTranslation();
  const max = Math.max(1, ...stats.rating_distribution);
  const hasDistribution = stats.rating_average !== null;
  return (
    <Card as="section">
      <h2 className="mb-2 font-semibold">{t("stats.title")}</h2>
      <StatsLine stats={stats} />
      {hasDistribution && (
        <dl className="mt-4 flex flex-col gap-1.5">
          {RATING_VALUES.map((v, i) => {
            const count = stats.rating_distribution[i] ?? 0;
            return (
              <div key={v} className="grid grid-cols-[1.5rem_1fr_2.5rem] items-center gap-2 text-sm">
                <dt className="tabular font-semibold" title={t(`rating.label.${v}`)}>
                  {v}
                </dt>
                <dd className="h-2.5 overflow-hidden rounded-full bg-raised" aria-hidden="true">
                  <div className={cn("h-full rounded-full", BAR[v])} style={{ width: `${(count / max) * 100}%` }} />
                </dd>
                <dd className="tabular text-right text-muted">
                  <span className="sr-only">{t(`rating.label.${v}`)}: </span>
                  {count}
                </dd>
              </div>
            );
          })}
        </dl>
      )}
      {stats.trusted_rating_average !== null && (
        <p className="mt-3 text-sm">
          {t("stats.trusted", { average: formatNumber(stats.trusted_rating_average, i18n.language), count: stats.trusted_rating_count })}
        </p>
      )}
      {stats.recommended_count + stats.not_recommended_count > 0 && (
        <p className="tabular mt-2 text-sm text-muted">{t("stats.recommendCounts", { yes: stats.recommended_count, no: stats.not_recommended_count })}</p>
      )}
    </Card>
  );
}
