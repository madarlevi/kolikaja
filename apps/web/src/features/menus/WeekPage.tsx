// SPDX-License-Identifier: AGPL-3.0-only
// Copyright (C) 2026 madarlevi
import { ChevronLeft, ChevronRight } from "lucide-react";
import { useTranslation } from "react-i18next";
import { useSearchParams } from "react-router";
import { useDormitoryContext } from "@/app/Layout";
import { Button } from "@/components/ui/controls";
import { PageTitle } from "@/components/ui/page";
import { QueryView } from "@/components/ui/states";
import { addDays, formatDay, todayIn } from "@/lib/dates";
import { cn } from "@/lib/cn";
import { DayMenusView } from "./MenuSections";
import { usePeriodFilter } from "./preferences";
import { useWeek } from "./queries";
import { CardGridSkeleton } from "./TodayPage";

const DATE = /^\d{4}-\d{2}-\d{2}$/;

export function WeekPage() {
  const { t, i18n } = useTranslation();
  const { dormitoryId } = useDormitoryContext();
  const [params, setParams] = useSearchParams();
  const requested = params.get("date");
  const date = requested && DATE.test(requested) ? requested : "";
  const week = useWeek(dormitoryId, date);
  const filter = usePeriodFilter(dormitoryId);
  const tz = week.data?.timezone ?? "Europe/Budapest";
  const today = todayIn(tz);
  const selectedDay = params.get("day");

  const go = (next: string) => setParams({ date: next }, { replace: false });

  return (
    <>
      <PageTitle title={t("nav.week")}>{t("nav.week")}</PageTitle>
      <QueryView query={week} loading={<CardGridSkeleton />}>
        {(w) => {
          const active = w.days.find((d) => d.date === selectedDay) ?? w.days.find((d) => d.date === today) ?? w.days[0];
          return (
            <>
              <div className="mb-4 flex items-center justify-between gap-2">
                <Button variant="ghost" className="px-2" aria-label={t("menu.prevWeek")} onClick={() => go(addDays(w.week_start, -7))}>
                  <ChevronLeft aria-hidden="true" />
                </Button>
                <p className="tabular text-center text-sm font-medium" aria-live="polite">
                  {formatDay(w.week_start, i18n.language, { month: "short", day: "numeric" })} – {formatDay(w.week_end, i18n.language, { month: "short", day: "numeric" })}
                </p>
                <Button variant="ghost" className="px-2" aria-label={t("menu.nextWeek")} onClick={() => go(addDays(w.week_start, 7))}>
                  <ChevronRight aria-hidden="true" />
                </Button>
              </div>
              <div role="tablist" aria-label={t("menu.days")} className="mb-5 grid grid-cols-7 gap-1">
                {w.days.map((d) => {
                  const selected = d.date === active?.date;
                  const has = filter(d.menus).visible.length > 0;
                  return (
                    <button
                      key={d.date}
                      type="button"
                      role="tab"
                      aria-selected={selected}
                      aria-label={`${formatDay(d.date, i18n.language)}${has ? "" : ` – ${t("menu.noMenu")}`}`}
                      onClick={() => setParams({ ...(date ? { date } : {}), day: d.date }, { replace: true })}
                      className={cn(
                        "flex min-h-14 flex-col items-center justify-center rounded-control text-xs",
                        selected ? "bg-accent text-on-accent" : "bg-surface hover:bg-raised",
                        d.date === today && !selected && "ring-2 ring-accent",
                      )}
                    >
                      <span className="font-semibold">{formatDay(d.date, i18n.language, { weekday: "short" })}</span>
                      <span className="tabular">{formatDay(d.date, i18n.language, { day: "numeric" })}</span>
                      <span aria-hidden="true" className={cn("mt-0.5 size-1.5 rounded-full", has ? (selected ? "bg-on-accent" : "bg-accent") : "bg-transparent")} />
                    </button>
                  );
                })}
              </div>
              {active && (
                <section aria-label={formatDay(active.date, i18n.language)}>
                  <h2 className="mb-3 text-lg font-semibold first-letter:uppercase">{formatDay(active.date, i18n.language)}</h2>
                  {active.menus.length === 0 ? (
                    <p className="rounded-card bg-surface p-6 text-center text-muted">{t("menu.noMenu")}</p>
                  ) : (
                    <DayMenusView key={active.date} menus={active.menus} dormitoryId={dormitoryId} compact />
                  )}
                </section>
              )}
            </>
          );
        }}
      </QueryView>
    </>
  );
}
