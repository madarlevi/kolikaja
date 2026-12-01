// SPDX-License-Identifier: AGPL-3.0-only
// Copyright (C) 2026 madarlevi
//
// In-app notifications (DESIGN §2 "Értesítések") and the bell with the unread count for the top bar.
import { Bell, BellOff, Check, CheckCheck } from "lucide-react";
import type { TFunction } from "i18next";
import { useTranslation } from "react-i18next";
import { Link } from "react-router";
import { Badge, Button, Card } from "@/components/ui/controls";
import { PageTitle } from "@/components/ui/page";
import { EmptyState, ErrorState, LoadingState } from "@/components/ui/states";
import { formatDateTime } from "@/lib/dates";
import { cn } from "@/lib/cn";
import { useMarkAllRead, useMarkRead, useNotifications, useUnreadCount, type Notification } from "./queries";

function text(value: unknown): string | null {
  return typeof value === "string" && value !== "" ? value : null;
}

/** Where the notification leads, from the kind and the identifiers in its payload (null = nowhere). */
export function notificationLink(n: Notification): string | null {
  const dormitory = n.dormitory_id;
  if (!dormitory) return null;
  if (n.kind === "moderation.report_created") return `/d/${dormitory}/admin/reports`;
  if (n.kind === "photo.upload_blocked") return null;
  const meal = text(n.payload.meal_id);
  return meal ? `/d/${dormitory}/meals/${meal}` : null;
}

export function notificationText(n: Notification, t: TFunction): string {
  const meal = text(n.payload.meal_name) ?? t("notifications.thisMeal");
  const title = text(n.payload.title) ?? "";
  const role = text(n.payload.role);
  return t(`notifications.kind.${n.kind}`, { meal, title, count: n.occurrences, role: role ? t(`role.${role}`, { defaultValue: role }) : "" });
}

export function NotificationBell() {
  const { t } = useTranslation();
  const unread = useUnreadCount();
  const count = unread.data?.count ?? 0;
  return (
    <Link
      to="/notifications"
      aria-label={count > 0 ? t("notifications.bellUnread", { count }) : t("notifications.bell")}
      className="relative ml-auto flex min-h-11 min-w-11 items-center justify-center rounded-control hover:bg-raised sm:ml-0"
    >
      <Bell size={20} aria-hidden="true" />
      {count > 0 && (
        <span aria-hidden="true" data-testid="unread-badge" className="tabular absolute top-1 right-0.5 min-w-5 rounded-full bg-accent px-1 text-center text-xs font-semibold text-on-accent">
          {count > 99 ? "99+" : count}
        </span>
      )}
    </Link>
  );
}

function Item({ n }: { n: Notification }) {
  const { t, i18n } = useTranslation();
  const markRead = useMarkRead();
  const link = notificationLink(n);
  const unread = n.read_at === null;
  const message = notificationText(n, t);
  const body = (
    <>
      <span className={cn("block", unread && "font-semibold")}>{message}</span>
      <span className="block text-xs text-muted">{formatDateTime(n.occurred_at, i18n.language)}</span>
    </>
  );
  return (
    <li className="flex items-center gap-3 px-4 py-3">
      <span className="w-12 shrink-0">{unread && <Badge tone="accent">{t("notifications.new")}</Badge>}</span>
      <div className="min-w-0 flex-1 text-sm">
        {link ? (
          <Link to={link} className="block hover:underline" onClick={() => unread && markRead.mutate(n.id)}>
            {body}
          </Link>
        ) : (
          body
        )}
      </div>
      {unread && (
        <Button variant="ghost" className="px-2" aria-label={t("notifications.markRead")} title={t("notifications.markRead")} onClick={() => markRead.mutate(n.id)}>
          <Check size={18} aria-hidden="true" />
        </Button>
      )}
    </li>
  );
}

export default function NotificationsPage() {
  const { t } = useTranslation();
  const list = useNotifications();
  const unread = useUnreadCount();
  const markAll = useMarkAllRead();
  const items = list.data?.pages.flatMap((p) => p.data) ?? [];
  return (
    <>
      <PageTitle
        title={t("notifications.title")}
        actions={
          <Button icon={<CheckCheck size={18} aria-hidden="true" />} disabled={(unread.data?.count ?? 0) === 0} busy={markAll.isPending} onClick={() => markAll.mutate()}>
            {t("notifications.markAll")}
          </Button>
        }
      >
        {t("notifications.title")}
      </PageTitle>
      {list.isPending ? (
        <LoadingState />
      ) : list.isError ? (
        <ErrorState error={list.error} onRetry={() => void list.refetch()} />
      ) : items.length === 0 ? (
        <EmptyState icon={<BellOff size={32} />} title={t("notifications.empty")} text={t("notifications.emptyText")} />
      ) : (
        <Card as="section" className="p-0">
          <ul className="divide-y divide-line">
            {items.map((n) => (
              <Item key={n.id} n={n} />
            ))}
          </ul>
          {list.hasNextPage && (
            <div className="p-3 text-center">
              <Button busy={list.isFetchingNextPage} onClick={() => void list.fetchNextPage()}>
                {t("action.loadMore")}
              </Button>
            </div>
          )}
        </Card>
      )}
    </>
  );
}
