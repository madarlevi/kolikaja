// SPDX-License-Identifier: AGPL-3.0-only
// Copyright (C) 2026 madarlevi
//
// Image area of a meal (cards and detail page). Order: the community's own photo (`cover_photo`),
// then the Unsplash internet photo (`stock_photo`, hotlinked as Unsplash's API terms require), then
// the placeholder. An image is shown only after it has loaded; on error the placeholder appears.
// A corner badge always tells whether the photo is a user photo or an internet photo.
import { Camera, Globe, UtensilsCrossed } from "lucide-react";
import { useState } from "react";
import { useTranslation } from "react-i18next";
import type { Schemas } from "@/api/client";
import { cn } from "@/lib/cn";

export type MealImageSource = {
  name: string;
  cover_photo: Schemas["PhotoRef"] | null;
  stock_photo: Schemas["StockPhoto"] | null;
};
export type MealImageStatus = "none" | "loading" | "loaded" | "error";

const IMAGE_PREFIX = "https://images.unsplash.com/";
const PAGE_PREFIX = "https://unsplash.com/";

/** Defence in depth: only Unsplash image hosts are rendered; anything else counts as no stock photo. */
export function usableStockPhoto(photo: Schemas["StockPhoto"] | null): Schemas["StockPhoto"] | null {
  return photo && photo.image_url.startsWith(IMAGE_PREFIX) && photo.thumb_url.startsWith(IMAGE_PREFIX) ? photo : null;
}

const HEX_COLOR = /^#[0-9a-f]{3,8}$/i;

function Placeholder({ variant }: { variant: "card" | "detail" }) {
  const { t } = useTranslation();
  if (variant === "detail") {
    return (
      <div className="absolute inset-0 flex flex-col items-center justify-center gap-2 text-muted">
        <UtensilsCrossed size={48} aria-hidden="true" />
        <span className="text-sm">{t("meal.noPhoto")}</span>
      </div>
    );
  }
  return (
    <div className="absolute inset-0 flex items-center justify-center text-muted" aria-hidden="true">
      <UtensilsCrossed size={40} />
    </div>
  );
}

function SourceBadge({ kind, title }: { kind: "user" | "stock"; title?: string | undefined }) {
  const { t } = useTranslation();
  const Icon = kind === "user" ? Camera : Globe;
  return (
    <span
      title={title}
      className="absolute top-2 left-2 inline-flex items-center gap-1 rounded-full bg-black/70 px-2 py-0.5 text-xs font-medium text-white"
    >
      <Icon size={12} aria-hidden="true" />
      {t(kind === "user" ? "stockPhoto.badge.user" : "stockPhoto.badge.stock")}
    </span>
  );
}

type Loaded = { src: string; srcSet?: string | undefined; sizes?: string | undefined; width: number; height: number; color: string | null; kind: "user" | "stock"; title?: string | undefined };

function Picture({ image, name, variant, onStatus }: { image: Loaded; name: string; variant: "card" | "detail"; onStatus?: (s: MealImageStatus) => void }) {
  const [state, setState] = useState<"loading" | "loaded" | "error">("loading");
  const update = (s: "loaded" | "error") => {
    setState(s);
    onStatus?.(s);
  };
  if (state === "error") return <Placeholder variant={variant} />;
  const color = image.color && HEX_COLOR.test(image.color) ? image.color : null;
  return (
    <div className="absolute inset-0 bg-raised" {...(state === "loading" && color ? { style: { backgroundColor: color } } : {})} data-testid="meal-image">
      <img
        src={image.src}
        srcSet={image.srcSet}
        sizes={image.sizes}
        width={image.width}
        height={image.height}
        alt={name}
        loading="lazy"
        decoding="async"
        referrerPolicy="no-referrer"
        onLoad={() => update("loaded")}
        onError={() => update("error")}
        className={cn("absolute inset-0 size-full object-cover transition-opacity duration-200", state === "loaded" ? "opacity-100" : "opacity-0")}
      />
      {state === "loaded" && <SourceBadge kind={image.kind} title={image.title} />}
    </div>
  );
}

/** Fills its (relative, positioned) parent. */
export function MealImage({ meal, variant, onStatus }: { meal: MealImageSource; variant: "card" | "detail"; onStatus?: (s: MealImageStatus) => void }) {
  const { t } = useTranslation();
  const { cover_photo: photo } = meal;
  const stock = usableStockPhoto(meal.stock_photo);
  let image: Loaded | null = null;
  if (photo) {
    // TODO(Round 2): user photo uploads are not exposed yet (cover_photo is null today); this path is the
    // precedence rule from the contract and uses the PhotoRef variants.
    image = {
      src: variant === "detail" ? photo.urls.large : photo.urls.medium,
      srcSet: variant === "detail" ? `${photo.urls.medium} 640w, ${photo.urls.large} 1280w` : `${photo.urls.thumb} 320w, ${photo.urls.medium} 640w, ${photo.urls.large} 1280w`,
      sizes: variant === "detail" ? "(min-width: 768px) 40vw, 100vw" : "(min-width: 1024px) 20vw, (min-width: 640px) 30vw, 50vw",
      width: photo.width,
      height: photo.height,
      color: null,
      kind: "user",
    };
  } else if (stock) {
    image = {
      src: variant === "detail" ? stock.image_url : stock.thumb_url,
      width: stock.width,
      height: stock.height,
      color: stock.color,
      kind: "stock",
      title: t("stockPhoto.byline", { author: stock.author_name }),
    };
  }
  if (!image) return <Placeholder variant={variant} />;
  return (
    <Picture key={image.src} image={image} name={meal.name} variant={variant} {...(onStatus ? { onStatus } : {})} />
  );
}

/** Visible credit "Photo: <author> / Unsplash" with links, as Unsplash's API terms require. */
export function StockAttribution({ photo, compact = false }: { photo: Schemas["StockPhoto"]; compact?: boolean }) {
  const { t } = useTranslation();
  const link = "underline underline-offset-2 hover:text-fg";
  const authorOk = photo.author_url.startsWith(PAGE_PREFIX);
  const pageOk = photo.photo_url.startsWith(PAGE_PREFIX);
  return (
    <p className={cn("text-xs text-muted", compact ? "flex min-w-0 gap-1" : "mt-2 flex flex-wrap gap-1")}>
      <span className={cn(compact && "shrink-0")}>{t("stockPhoto.photoBy")}</span>
      {authorOk ? (
        <a href={photo.author_url} target="_blank" rel="noopener noreferrer" className={cn(link, compact && "min-w-0 truncate")} title={photo.author_name}>
          {photo.author_name}
        </a>
      ) : (
        <span className={cn(compact && "min-w-0 truncate")}>{photo.author_name}</span>
      )}
      <span className={cn(compact && "shrink-0")}>/</span>
      {pageOk ? (
        <a href={photo.photo_url} target="_blank" rel="noopener noreferrer" className={cn(link, compact && "shrink-0")}>
          Unsplash
        </a>
      ) : (
        <span className={cn(compact && "shrink-0")}>Unsplash</span>
      )}
    </p>
  );
}
