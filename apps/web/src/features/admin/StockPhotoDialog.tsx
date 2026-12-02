// SPDX-License-Identifier: AGPL-3.0-only
// Copyright (C) 2026 madarlevi
//
// Moderator tools for the internet photo of a dish name: search the enabled photo sources and choose
// a photo, fix a bad automatic match with search words, let the server pick again, or turn the
// internet photo off. `StockPhotoPanel` is shared with the meal page's photo picker.
import { useState, type FormEvent } from "react";
import { useTranslation } from "react-i18next";
import { ApiError, type Schemas } from "@/api/client";
import { Button, SelectField, TextField } from "@/components/ui/controls";
import { Dialog, useSnackbar } from "@/components/ui/overlay";
import { LoadingState, useErrorMessage } from "@/components/ui/states";
import { useMeta } from "@/features/auth/queries";
import { useDormitory } from "@/features/dormitories/queries";
import { StockAttribution, usableStockPhoto } from "@/features/menus/MealImage";
import { useSetStockPhoto, useStockPhotoSearch } from "./queries";

type Candidate = Schemas["StockPhotoCandidate"];
type Source = Schemas["StockPhotoSource"];

/** The dormitory's enabled internet photo sources in priority order, limited to what the instance offers (null while loading). */
export function useEnabledStockSources(dormitoryId: string): Source[] | null {
  const dormitory = useDormitory(dormitoryId).data;
  const available = useMeta().data?.stock_photo_sources_available;
  if (!dormitory || !available) return null;
  if (!dormitory.settings.stock_photos_enabled || !dormitory.settings.photos_enabled) return [];
  return dormitory.settings.stock_photo_sources.filter((s) => available.includes(s));
}

function CandidateButton({ candidate, disabled, onChoose }: { candidate: Candidate; disabled: boolean; onChoose: () => void }) {
  const { t } = useTranslation();
  const [broken, setBroken] = useState(false);
  return (
    <li>
      <button
        type="button"
        disabled={disabled}
        aria-label={t("stockPhoto.admin.choose", { author: candidate.author_name })}
        onClick={onChoose}
        className="relative block aspect-[4/3] w-full overflow-hidden rounded-control bg-surface focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-[var(--kk-accent)] disabled:opacity-50"
      >
        {!broken && (
          <img
            src={candidate.thumb_url}
            alt=""
            width={candidate.width}
            height={candidate.height}
            loading="lazy"
            decoding="async"
            referrerPolicy="no-referrer"
            onError={() => setBroken(true)}
            className="absolute inset-0 size-full object-cover"
          />
        )}
      </button>
      <StockAttribution photo={candidate} compact />
    </li>
  );
}

export function StockPhotoPanel({
  dormitoryId,
  dishName,
  onDone,
  onChosen,
  withAutoNone,
}: {
  dormitoryId: string;
  dishName: string;
  onDone: () => void;
  /** Called after a photo was chosen (the meal page uses it to hand the cover back to automatic). */
  onChosen?: () => void;
  /** Shows the "automatic" and "no internet photo" buttons of the dish-name dialog. */
  withAutoNone: boolean;
}) {
  const { t } = useTranslation();
  const errorMessage = useErrorMessage();
  const snackbar = useSnackbar();
  const loadedSources = useEnabledStockSources(dormitoryId);
  const sources = loadedSources ?? [];
  const [source, setSource] = useState<Source | null>(null);
  const activeSource = source !== null && sources.includes(source) ? source : (sources[0] ?? null);
  // 429 here means the source's hourly request budget is used up (T-76): say which one and that
  // another source still works.
  const message = (error: unknown) =>
    error instanceof ApiError && error.status === 429 && activeSource
      ? t("stockPhoto.admin.budget", { source: t(`stockPhoto.source.${activeSource}`) })
      : errorMessage(error);
  const [input, setInput] = useState(dishName);
  const [term, setTerm] = useState(dishName);
  const [words, setWords] = useState("");
  const search = useStockPhotoSearch(dormitoryId, activeSource ? term : "", activeSource ?? undefined);
  const set = useSetStockPhoto(dormitoryId);

  const apply = (body: Omit<Schemas["SetStockPhotoRequest"], "dish_name">, done: string, chosen = false) =>
    set.mutate(
      { dish_name: dishName, ...body },
      {
        onSuccess: () => {
          snackbar(done);
          if (chosen) onChosen?.();
          onDone();
        },
      },
    );

  const submit = (e: FormEvent) => {
    e.preventDefault();
    if (input.trim()) setTerm(input.trim());
  };

  const saveWords = (e: FormEvent) => {
    e.preventDefault();
    apply({ mode: "auto", search_words: words.trim() === "" ? null : words.trim() }, t("stockPhoto.admin.wordsSaved"));
  };

  if (loadedSources === null) return <LoadingState />;
  if (activeSource === null) return <p className="text-sm text-muted">{t("stockPhoto.admin.noSources")}</p>;

  return (
    <div className="flex flex-col gap-4">
      <form onSubmit={submit} className="flex flex-wrap items-end gap-2" role="search">
        {sources.length > 1 && (
          <div className="w-44">
            <SelectField label={t("stockPhoto.admin.source")} value={activeSource} onChange={(e) => setSource(e.target.value as Source)}>
              {sources.map((s) => (
                <option key={s} value={s}>
                  {t(`stockPhoto.source.${s}`)}
                </option>
              ))}
            </SelectField>
          </div>
        )}
        <div className="min-w-40 flex-1">
          <TextField label={t("stockPhoto.admin.search")} value={input} maxLength={100} onChange={(e) => setInput(e.target.value)} />
        </div>
        <Button type="submit" variant="secondary" busy={search.isFetching}>
          {t("stockPhoto.admin.searchAction")}
        </Button>
      </form>

      {search.isFetching && <p className="text-sm text-muted">{t("state.loading")}</p>}
      {search.isError && (
        <p role="alert" className="text-sm text-danger">
          {message(search.error)}
        </p>
      )}
      {search.isSuccess && search.data.data.length === 0 && <p className="text-sm text-muted">{t("stockPhoto.admin.noResults")}</p>}
      {search.isSuccess && search.data.data.length > 0 && (
        <ul className="grid grid-cols-2 gap-3 sm:grid-cols-3">
          {search.data.data
            .filter((c) => usableStockPhoto(c) !== null)
            .map((c) => (
              <CandidateButton
                key={`${c.source}:${c.source_id}`}
                candidate={c}
                disabled={set.isPending}
                onChoose={() => apply({ mode: "photo", source: c.source, source_id: c.source_id }, t("stockPhoto.admin.saved"), true)}
              />
            ))}
        </ul>
      )}
      <p className="text-xs text-muted">{t("stockPhoto.admin.attribution")}</p>

      <form onSubmit={saveWords} className="flex flex-wrap items-end gap-2">
        <div className="min-w-40 flex-1">
          <TextField label={t("stockPhoto.admin.words")} hint={t("stockPhoto.admin.wordsHint")} value={words} maxLength={100} onChange={(e) => setWords(e.target.value)} />
        </div>
        <Button type="submit" variant="secondary" disabled={set.isPending}>
          {t("stockPhoto.admin.wordsSave")}
        </Button>
      </form>

      {set.isError && (
        <p role="alert" className="text-sm text-danger">
          {message(set.error)}
        </p>
      )}
      {withAutoNone && (
        <div className="flex flex-wrap gap-2">
          <Button disabled={set.isPending} onClick={() => apply({ mode: "auto" }, t("stockPhoto.admin.savedAuto"))}>
            {t("stockPhoto.admin.auto")}
          </Button>
          <Button disabled={set.isPending} onClick={() => apply({ mode: "none" }, t("stockPhoto.admin.savedNone"))}>
            {t("stockPhoto.admin.none")}
          </Button>
        </div>
      )}
    </div>
  );
}

export function StockPhotoDialog({ dormitoryId, dishName, open, onOpenChange }: { dormitoryId: string; dishName: string; open: boolean; onOpenChange: (open: boolean) => void }) {
  const { t } = useTranslation();
  return (
    <Dialog open={open} onOpenChange={onOpenChange} title={t("stockPhoto.admin.title", { name: dishName })} description={t("stockPhoto.admin.description")}>
      <StockPhotoPanel dormitoryId={dormitoryId} dishName={dishName} onDone={() => onOpenChange(false)} withAutoNone />
    </Dialog>
  );
}
