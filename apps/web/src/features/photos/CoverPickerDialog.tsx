// SPDX-License-Identifier: AGPL-3.0-only
// Copyright (C) 2026 madarlevi
//
// Moderator photo picker on the meal page: pin one of the meal's user photos, choose an internet
// photo (any enabled source, search words to fix bad matches), or hand the cover back to automatic /
// turn it off. Authorization is enforced by the server (moderator role).
import { ImageIcon, ImageOff } from "lucide-react";
import { useState } from "react";
import { useTranslation } from "react-i18next";
import { Button } from "@/components/ui/controls";
import { Dialog, useSnackbar } from "@/components/ui/overlay";
import { LoadingState, useErrorMessage } from "@/components/ui/states";
import { StockPhotoPanel } from "@/features/admin/StockPhotoDialog";
import { useSetStockPhoto } from "@/features/admin/queries";
import type { MealDetail } from "@/features/menus/queries";
import { cn } from "@/lib/cn";
import { useMealPhotos, useSetMealCover, type Photo } from "./queries";

type Tab = "user" | "stock";

function UserPhotoChoice({ photo, pinned, disabled, onPin }: { photo: Photo; pinned: boolean; disabled: boolean; onPin: () => void }) {
  const { t } = useTranslation();
  const [broken, setBroken] = useState(false);
  const author = photo.author.display_name ?? t("user.deleted");
  return (
    <li className="flex flex-col gap-1">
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
      <Button
        variant={pinned ? "primary" : "secondary"}
        className="text-xs"
        aria-pressed={pinned}
        aria-label={t("cover.pinPhoto", { author })}
        disabled={disabled}
        onClick={onPin}
      >
        {pinned ? t("cover.pinned") : t("cover.pin")}
      </Button>
    </li>
  );
}

function UserPhotos({ dormitoryId, meal, busy, onPin }: { dormitoryId: string; meal: MealDetail; busy: boolean; onPin: (photoId: string) => void }) {
  const { t } = useTranslation();
  const message = useErrorMessage();
  const photos = useMealPhotos(dormitoryId, meal.id);
  if (photos.isPending) return <LoadingState />;
  if (photos.isError) {
    return (
      <p role="alert" className="text-sm text-danger">
        {message(photos.error)}
      </p>
    );
  }
  const ready = photos.data.data.filter((p) => p.status === "ready");
  if (ready.length === 0) return <p className="text-sm text-muted">{t("cover.noUserPhotos")}</p>;
  return (
    <ul className="grid grid-cols-2 gap-3 sm:grid-cols-3">
      {ready.map((p) => (
        <UserPhotoChoice key={p.id} photo={p} pinned={meal.cover_mode === "photo" && meal.cover_photo?.id === p.id} disabled={busy} onPin={() => onPin(p.id)} />
      ))}
    </ul>
  );
}

export function CoverPickerDialog({ dormitoryId, meal, open, onOpenChange }: { dormitoryId: string; meal: MealDetail; open: boolean; onOpenChange: (open: boolean) => void }) {
  const { t } = useTranslation();
  const message = useErrorMessage();
  const snackbar = useSnackbar();
  const [tab, setTab] = useState<Tab>("user");
  const cover = useSetMealCover(dormitoryId, meal.id);
  const stock = useSetStockPhoto(dormitoryId);
  const busy = cover.isPending || stock.isPending;
  const error = cover.error ?? stock.error;

  const close = () => onOpenChange(false);
  const setCover = (body: Parameters<typeof cover.mutate>[0], done: string) =>
    cover.mutate(body, {
      onSuccess: () => {
        snackbar(done);
        close();
      },
    });

  // "Automatic": the community review decides about user photos and the server searches the internet photo again.
  const automatic = () =>
    cover.mutate(
      { mode: "auto" },
      {
        onSuccess: () =>
          stock.mutate(
            { dish_name: meal.name, mode: "auto" },
            {
              onSuccess: () => {
                snackbar(t("cover.autoSaved"));
                close();
              },
            },
          ),
      },
    );

  const tabs: Array<{ id: Tab; label: string }> = [
    { id: "user", label: t("cover.userTab") },
    { id: "stock", label: t("cover.stockTab") },
  ];

  return (
    <Dialog open={open} onOpenChange={onOpenChange} title={t("cover.title", { name: meal.name })} description={t("cover.description")}>
      <div className="flex flex-col gap-4">
        <div role="tablist" aria-label={t("cover.tabs")} className="inline-flex self-start rounded-control bg-surface p-1">
          {tabs.map((x) => (
            <button
              key={x.id}
              type="button"
              role="tab"
              id={`cover-tab-${x.id}`}
              aria-selected={tab === x.id}
              aria-controls={`cover-panel-${x.id}`}
              onClick={() => setTab(x.id)}
              className={cn("min-h-11 rounded-control px-4 text-sm font-medium", tab === x.id ? "bg-accent text-on-accent" : "text-muted hover:text-fg")}
            >
              {x.label}
            </button>
          ))}
        </div>

        <div role="tabpanel" id={`cover-panel-${tab}`} aria-labelledby={`cover-tab-${tab}`}>
          {tab === "user" ? (
            <UserPhotos dormitoryId={dormitoryId} meal={meal} busy={busy} onPin={(photoId) => setCover({ mode: "photo", photo_id: photoId }, t("cover.pinnedSaved"))} />
          ) : (
            <StockPhotoPanel
              dormitoryId={dormitoryId}
              dishName={meal.name}
              withAutoNone={false}
              onDone={close}
              onChosen={() => {
                if (meal.cover_mode !== "auto") cover.mutate({ mode: "auto" });
              }}
            />
          )}
        </div>

        {error && (
          <p role="alert" className="text-sm text-danger">
            {message(error)}
          </p>
        )}
        <div className="flex flex-wrap gap-2 border-t border-line pt-4">
          <Button disabled={busy} onClick={automatic}>
            {t("cover.auto")}
          </Button>
          <Button disabled={busy} onClick={() => setCover({ mode: "none" }, t("cover.noneSaved"))}>
            {t("cover.none")}
          </Button>
        </div>
      </div>
    </Dialog>
  );
}

/** "Choose photo" button (moderators and administrators) with its dialog. */
export function CoverPickerButton({ dormitoryId, meal }: { dormitoryId: string; meal: MealDetail }) {
  const { t } = useTranslation();
  const [open, setOpen] = useState(false);
  return (
    <>
      <Button variant="secondary" icon={<ImageIcon size={18} aria-hidden="true" />} onClick={() => setOpen(true)}>
        {t("cover.open")}
      </Button>
      {open && <CoverPickerDialog dormitoryId={dormitoryId} meal={meal} open onOpenChange={setOpen} />}
    </>
  );
}
