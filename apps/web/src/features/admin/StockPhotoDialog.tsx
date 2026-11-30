// SPDX-License-Identifier: AGPL-3.0-only
// Copyright (C) 2026 madarlevi
//
// Moderator dialog: search Unsplash for a dish name and choose its internet photo, let the server
// pick one automatically, or turn the internet photo off for that name.
import { useState, type FormEvent } from "react";
import { useTranslation } from "react-i18next";
import type { Schemas } from "@/api/client";
import { Button, TextField } from "@/components/ui/controls";
import { Dialog, useSnackbar } from "@/components/ui/overlay";
import { useErrorMessage } from "@/components/ui/states";
import { StockAttribution, usableStockPhoto } from "@/features/menus/MealImage";
import { useSetStockPhoto, useStockPhotoSearch } from "./queries";

type Candidate = Schemas["StockPhotoCandidate"];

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

export function StockPhotoDialog({ dormitoryId, dishName, open, onOpenChange }: { dormitoryId: string; dishName: string; open: boolean; onOpenChange: (open: boolean) => void }) {
  const { t } = useTranslation();
  const message = useErrorMessage();
  const snackbar = useSnackbar();
  const [input, setInput] = useState(dishName);
  const [term, setTerm] = useState(dishName);
  const search = useStockPhotoSearch(dormitoryId, open ? term : "");
  const set = useSetStockPhoto(dormitoryId);

  const apply = (body: Omit<Schemas["SetStockPhotoRequest"], "dish_name">, done: string) =>
    set.mutate(
      { dish_name: dishName, ...body },
      {
        onSuccess: () => {
          snackbar(done);
          onOpenChange(false);
        },
      },
    );

  const submit = (e: FormEvent) => {
    e.preventDefault();
    if (input.trim()) setTerm(input.trim());
  };

  return (
    <Dialog open={open} onOpenChange={onOpenChange} title={t("stockPhoto.admin.title", { name: dishName })} description={t("stockPhoto.admin.description")}>
      <div className="flex flex-col gap-4">
        <form onSubmit={submit} className="flex items-end gap-2" role="search">
          <div className="flex-1">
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
            {search.data.data.filter((c) => usableStockPhoto(c) !== null).map((c) => (
              <CandidateButton
                key={c.unsplash_id}
                candidate={c}
                disabled={set.isPending}
                onChoose={() => apply({ mode: "unsplash", unsplash_id: c.unsplash_id }, t("stockPhoto.admin.saved"))}
              />
            ))}
          </ul>
        )}
        <p className="text-xs text-muted">{t("stockPhoto.admin.attribution")}</p>

        {set.isError && (
          <p role="alert" className="text-sm text-danger">
            {message(set.error)}
          </p>
        )}
        <div className="flex flex-wrap gap-2">
          <Button disabled={set.isPending} onClick={() => apply({ mode: "auto" }, t("stockPhoto.admin.savedAuto"))}>
            {t("stockPhoto.admin.auto")}
          </Button>
          <Button disabled={set.isPending} onClick={() => apply({ mode: "none" }, t("stockPhoto.admin.savedNone"))}>
            {t("stockPhoto.admin.none")}
          </Button>
        </div>
      </div>
    </Dialog>
  );
}
