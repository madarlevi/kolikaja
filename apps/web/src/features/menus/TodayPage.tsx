// SPDX-License-Identifier: AGPL-3.0-only
// Copyright (C) 2026 madarlevi
import { CalendarX } from "lucide-react";
import { useTranslation } from "react-i18next";
import { Link } from "react-router";
import { useDormitoryContext } from "@/app/Layout";
import { PageTitle } from "@/components/ui/page";
import { EmptyState, QueryView, Skeleton } from "@/components/ui/states";
import { atLeast } from "@/features/dormitories/queries";
import { formatDay } from "@/lib/dates";
import { DayMenusView } from "./MenuSections";
import { useToday } from "./queries";

export function CardGridSkeleton() {
  return (
    <div className="grid grid-cols-2 gap-3 sm:grid-cols-3 lg:grid-cols-4">
      {Array.from({ length: 6 }, (_, i) => (
        <Skeleton key={i} className="aspect-[3/4] w-full rounded-card" />
      ))}
    </div>
  );
}

export function TodayPage() {
  const { t, i18n } = useTranslation();
  const { dormitoryId, membership } = useDormitoryContext();
  const today = useToday(dormitoryId);
  const title = today.data ? formatDay(today.data.date, i18n.language) : t("nav.today");
  return (
    <>
      <PageTitle title={t("nav.today")}>
        <span className="block text-sm font-medium text-muted">{t("menu.todayAt", { name: membership.dormitory.name })}</span>
        <span className="first-letter:uppercase">{title}</span>
      </PageTitle>
      <QueryView
        query={today}
        loading={<CardGridSkeleton />}
        isEmpty={(d) => d.menus.length === 0}
        empty={
          <EmptyState
            icon={<CalendarX size={32} />}
            title={t("menu.today.empty")}
            text={t("menu.today.emptyText")}
            action={
              <div className="flex flex-wrap justify-center gap-4">
                <Link to={`/d/${dormitoryId}/week`} className="font-semibold text-accent underline">
                  {t("menu.openWeek")}
                </Link>
                {atLeast(membership.role, "moderator") && (
                  <Link to={`/d/${dormitoryId}/admin/menus`} className="font-semibold text-accent underline">
                    {t("admin.menus.title")}
                  </Link>
                )}
              </div>
            }
          />
        }
      >
        {(d) => <DayMenusView menus={d.menus} dormitoryId={dormitoryId} />}
      </QueryView>
    </>
  );
}
