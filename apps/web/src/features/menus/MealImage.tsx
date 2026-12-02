// SPDX-License-Identifier: AGPL-3.0-only
// Copyright (C) 2026 madarlevi
//
// Image area of a meal (cards and detail page). Order: the community's own photo (`cover_photo`),
// then the internet photo (`stock_photo`: Unsplash hotlinked as its API terms require, other sources
// served same-origin by the API), then the placeholder. `cover_mode: none` shows the placeholder only. An image is shown only after it has loaded; on error the placeholder appears.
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
  cover_mode?: Schemas["MealCoverMode"];
};
export type MealImageStatus = "none" | "loading" | "loaded" | "error";

const UNSPLASH_IMAGES = "https://images.unsplash.com/";
const SAME_ORIGIN_IMAGES = "/api/v1/dormitories/";

function allowedImage(url: string): boolean {
  return url.startsWith(UNSPLASH_IMAGES) || url.startsWith(SAME_ORIGIN_IMAGES);
}

/** Defence in depth: only Unsplash image hosts and same-origin API paths are rendered; anything else counts as no stock photo. */
export function usableStockPhoto(photo: Schemas["StockPhoto"] | null): Schemas["StockPhoto"] | null {
  return photo && allowedImage(photo.image_url) && allowedImage(photo.thumb_url) ? photo : null;
}

/** The internet photo a meal shows: none when a user photo exists or a moderator turned the cover off. */
export function shownStockPhoto(meal: MealImageSource): Schemas["StockPhoto"] | null {
  return meal.cover_photo === null && meal.cover_mode !== "none" ? usableStockPhoto(meal.stock_photo) : null;
}

/** Links are only rendered for https addresses (the contract guarantees it; this guards against anything else). */
function safeHref(url: string | null): string | null {
  return url !== null && url.startsWith("https://") ? url : null;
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
  const stock = shownStockPhoto(meal);
  let image: Loaded | null = null;
  if (meal.cover_mode === "none") return <Placeholder variant={variant} />;
  if (photo) {
    // A user photo always wins over the internet photo (T-71); PhotoRef carries the three variants.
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
      title: t("stockPhoto.byline", { author: stock.author_name, source: t(`stockPhoto.source.${stock.source}`) }),
    };
  }
  if (!image) return <Placeholder variant={variant} />;
  return (
    <Picture key={image.src} image={image} name={meal.name} variant={variant} {...(onStatus ? { onStatus } : {})} />
  );
}

/** Visible credit "Photo: <author> / <Source> · <licence>" with links (author, photo page, licence). */
export function StockAttribution({ photo, compact = false }: { photo: Schemas["StockPhoto"]; compact?: boolean }) {
  const { t } = useTranslation();
  const link = "underline underline-offset-2 hover:text-fg";
  const authorHref = safeHref(photo.author_url);
  const pageHref = safeHref(photo.photo_url);
  const licenseHref = safeHref(photo.license_url);
  const source = t(`stockPhoto.source.${photo.source}`);
  const shrink = cn(compact && "shrink-0");
  const external = { target: "_blank", rel: "noopener noreferrer" } as const;
  return (
    <p className={cn("text-xs text-muted", compact ? "flex min-w-0 gap-1" : "mt-2 flex flex-wrap gap-1")} data-testid="stock-credit">
      {/* Unsplash asks for exactly "Photo by <author> on Unsplash" (API guidelines, T-76). */}
      <span className={shrink}>{t(photo.source === "unsplash" ? "stockPhoto.unsplashBefore" : "stockPhoto.photoBy")}</span>{" "}
      {authorHref ? (
        <a href={authorHref} {...external} className={cn(link, compact && "min-w-0 truncate")} title={photo.author_name}>
          {photo.author_name}
        </a>
      ) : (
        <span className={cn(compact && "min-w-0 truncate")}>{photo.author_name}</span>
      )}{" "}
      <span className={shrink}>{photo.source === "unsplash" ? t("stockPhoto.unsplashMiddle") : "/"}</span>{" "}
      {pageHref ? (
        <a href={pageHref} {...external} className={cn(link, shrink)}>
          {source}
        </a>
      ) : (
        <span className={shrink}>{source}</span>
      )}{" "}
      <span className={shrink}>·</span>{" "}
      {licenseHref ? (
        <a href={licenseHref} {...external} className={cn(link, compact && "min-w-0 truncate")} title={photo.license_name}>
          {photo.license_name}
        </a>
      ) : (
        <span className={cn(compact && "min-w-0 truncate")} title={photo.license_name}>
          {photo.license_name}
        </span>
      )}
    </p>
  );
}
