// SPDX-License-Identifier: AGPL-3.0-only
// Copyright (C) 2026 madarlevi
//
// The 1–5 rating control (DESIGN §4.2): a radio group of five ≥44 px segments; one tap saves.
// Labels come from i18n only (rating.label.1 … rating.label.5, exact texts in docs/DECISIONS.md).
import { useRef, type KeyboardEvent } from "react";
import { useTranslation } from "react-i18next";
import { cn } from "@/lib/cn";
import type { RatingValue } from "./queries";

export const RATING_VALUES: RatingValue[] = [1, 2, 3, 4, 5];

const tone: Record<RatingValue, string> = {
  1: "border-rating-1 text-rating-1",
  2: "border-rating-2 text-rating-2",
  3: "border-rating-3 text-rating-3",
  4: "border-rating-4 text-rating-4",
  5: "border-rating-5 text-rating-5",
};

const selectedTone: Record<RatingValue, string> = {
  1: "bg-rating-1 text-bg border-rating-1",
  2: "bg-rating-2 text-bg border-rating-2",
  3: "bg-rating-3 text-bg border-rating-3",
  4: "bg-rating-4 text-bg border-rating-4",
  5: "bg-rating-5 text-bg border-rating-5",
};

export function RatingControl({
  value,
  onChange,
  disabled = false,
  disabledReason,
}: {
  value: RatingValue | null;
  onChange: (value: RatingValue) => void;
  disabled?: boolean;
  disabledReason?: string | undefined;
}) {
  const { t } = useTranslation();
  const refs = useRef<Array<HTMLButtonElement | null>>([]);
  const focusIndex = value ? value - 1 : 0;

  const onKey = (e: KeyboardEvent<HTMLButtonElement>, index: number) => {
    const moves: Record<string, number> = {
      ArrowRight: Math.min(4, index + 1),
      ArrowDown: Math.min(4, index + 1),
      ArrowLeft: Math.max(0, index - 1),
      ArrowUp: Math.max(0, index - 1),
      Home: 0,
      End: 4,
    };
    const next = Object.hasOwn(moves, e.key) ? moves[e.key] : undefined;
    if (next === undefined) return;
    e.preventDefault();
    refs.current[next]?.focus();
  };

  return (
    <div>
      <div role="radiogroup" aria-label={t("rating.groupLabel")} aria-disabled={disabled || undefined} className="grid grid-cols-5 gap-2">
        {RATING_VALUES.map((v, i) => {
          const selected = value === v;
          return (
            <button
              key={v}
              ref={(el) => {
                refs.current[i] = el;
              }}
              type="button"
              role="radio"
              aria-checked={selected}
              aria-label={`${v} – ${t(`rating.label.${v}`)}`}
              tabIndex={i === focusIndex ? 0 : -1}
              disabled={disabled}
              onKeyDown={(e) => onKey(e, i)}
              onClick={() => {
                if (!selected) onChange(v);
              }}
              className={cn(
                "tabular flex min-h-12 min-w-11 items-center justify-center rounded-control border-2 text-lg font-bold transition-colors duration-150 disabled:cursor-not-allowed disabled:opacity-40",
                selected ? selectedTone[v] : cn("bg-surface", tone[v]),
              )}
            >
              {v}
            </button>
          );
        })}
      </div>
      <p className="mt-2 min-h-6 text-sm" aria-live="polite">
        {disabled && disabledReason ? <span className="text-muted">{disabledReason}</span> : value ? t(`rating.label.${value}`) : <span className="text-muted">{t("rating.prompt")}</span>}
      </p>
    </div>
  );
}
