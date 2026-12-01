// SPDX-License-Identifier: AGPL-3.0-only
// Copyright (C) 2026 madarlevi
//
// Photo parts of the meal page: the panel under the cover (vote prompt for a photo in its trial,
// report button for user and internet photos) and the gallery with the upload action.
import { Camera, ImageOff } from "lucide-react";
import { useState, type ReactNode } from "react";
import { useTranslation } from "react-i18next";
import { Card } from "@/components/ui/controls";
import { ErrorState, LoadingState } from "@/components/ui/states";
import { useMe } from "@/features/auth/queries";
import { useDormitory } from "@/features/dormitories/queries";
import { usableStockPhoto } from "@/features/menus/MealImage";
import type { MealDetail } from "@/features/menus/queries";
import { PhotoVote, ReviewChip } from "./PhotoVote";
import { ReportButton } from "./ReportDialog";
import { useMealPhotos, type Photo } from "./queries";

/** Under the cover: vote prompt (not on own photos) and the report button for whatever photo is shown. */
export function CoverPanel({ dormitoryId, meal }: { dormitoryId: string; meal: MealDetail }) {
  const me = useMe();
  const photos = useMealPhotos(dormitoryId, meal.id);
  const cover = meal.cover_photo;
  const stock = cover === null ? usableStockPhoto(meal.stock_photo) : null;
  if (!cover && !stock) return null;

  if (stock) {
    return (
      <div className="mt-1 flex justify-end">
        <ReportButton dormitoryId={dormitoryId} targetType="stock_photo" targetId={meal.id} />
      </div>
    );
  }
  if (!cover) return null;
  // PhotoRef has no author: the gallery entry tells whether the cover is the caller's own photo.
  const entry = photos.data?.data.find((p) => p.id === cover.id);
  const mine = entry !== undefined && me.data !== undefined && me.data !== null && entry.author.id === me.data.id;
  const known = entry !== undefined;
  const canVote = known && !mine && meal.rating_open;
  return (
    <div className="mt-2 flex flex-col gap-2">
      {canVote && cover.review.state === "trial" && (
        <PhotoVote dormitoryId={dormitoryId} mealId={meal.id} photoId={cover.id} review={cover.review} prompt />
      )}
      <div className="flex flex-wrap items-center justify-between gap-2">
        <div className="flex flex-wrap items-center gap-2">
          {mine && <ReviewChip review={cover.review} />}
          {canVote && cover.review.state !== "trial" && <PhotoVote dormitoryId={dormitoryId} mealId={meal.id} photoId={cover.id} review={cover.review} size="small" />}
        </div>
        {(entry?.permissions.can_report ?? !mine) && <ReportButton dormitoryId={dormitoryId} targetType="photo" targetId={cover.id} />}
      </div>
    </div>
  );
}

function GalleryItem({ photo, dormitoryId, mealId, mine, open }: { photo: Photo; dormitoryId: string; mealId: string; mine: boolean; open: boolean }) {
  const { t } = useTranslation();
  const [broken, setBroken] = useState(false);
  const author = photo.author.display_name ?? t("user.deleted");
  return (
    <li className="flex flex-col gap-2 rounded-card bg-raised p-2">
      <div className="relative aspect-[4/3] w-full overflow-hidden rounded-control bg-surface">
        {photo.urls && !broken ? (
          <img
            src={photo.urls.thumb}
            alt={t("photos.alt", { author })}
            width={photo.width ?? 400}
            height={photo.height ?? 300}
            loading="lazy"
            decoding="async"
            onError={() => setBroken(true)}
            className="absolute inset-0 size-full object-cover"
          />
        ) : (
          <div className="absolute inset-0 flex items-center justify-center text-muted" aria-hidden="true">
            <ImageOff size={32} />
          </div>
        )}
      </div>
      <div className="flex flex-wrap items-center justify-between gap-2 px-1">
        <span className="min-w-0 truncate text-sm">{mine ? t("photos.you") : author}</span>
        <ReviewChip review={photo.review} />
      </div>
      <div className="flex flex-wrap items-center justify-between gap-1">
        {mine ? (
          <span className="tabular px-1 text-xs text-muted">{t("photos.counts", { likes: photo.review.likes, dislikes: photo.review.dislikes })}</span>
        ) : (
          open && <PhotoVote dormitoryId={dormitoryId} mealId={mealId} photoId={photo.id} review={photo.review} size="small" />
        )}
        {photo.permissions.can_report && <ReportButton dormitoryId={dormitoryId} targetType="photo" targetId={photo.id} />}
      </div>
    </li>
  );
}

/** Gallery of the meal's user photos; the upload action is offered while ratings are open. */
export function PhotoGallery({ dormitoryId, meal, upload }: { dormitoryId: string; meal: MealDetail; upload: ReactNode }) {
  const { t } = useTranslation();
  const me = useMe();
  const photos = useMealPhotos(dormitoryId, meal.id);
  const items = (photos.data?.data ?? []).filter((p) => p.status === "ready");
  return (
    <Card as="section">
      <h2 className="mb-3 flex items-center gap-2 font-semibold">
        <Camera size={18} aria-hidden="true" />
        {t("photos.title")}
      </h2>
      {upload}
      <div className="mt-4">
        {photos.isPending ? (
          <LoadingState />
        ) : photos.isError ? (
          <ErrorState error={photos.error} onRetry={() => void photos.refetch()} />
        ) : items.length === 0 ? (
          <p className="text-sm text-muted">{t("photos.empty")}</p>
        ) : (
          <ul className="grid grid-cols-2 gap-3 md:grid-cols-3 lg:grid-cols-4">
            {items.map((p) => (
              <GalleryItem key={p.id} photo={p} dormitoryId={dormitoryId} mealId={meal.id} mine={me.data?.id === p.author.id} open={meal.rating_open} />
            ))}
          </ul>
        )}
      </div>
    </Card>
  );
}

/** Upload action only for open ratings and dormitories with photos enabled. */
export function useCanUpload(dormitoryId: string, meal: MealDetail): boolean {
  const dormitory = useDormitory(dormitoryId);
  return meal.rating_open && dormitory.data?.settings.photos_enabled === true;
}
