// SPDX-License-Identifier: AGPL-3.0-only
// Copyright (C) 2026 madarlevi
import { DropdownMenu } from "radix-ui";
import { CalendarDays, Check, ChevronDown, Settings2, Sun, User, UtensilsCrossed } from "lucide-react";
import { useEffect, type ReactNode } from "react";
import { useTranslation } from "react-i18next";
import { Link, Navigate, NavLink, Outlet, useLocation, useOutletContext, useParams } from "react-router";
import type { Schemas } from "@/api/client";
import { Button } from "@/components/ui/controls";
import { PageTitle } from "@/components/ui/page";
import { EmptyState, ErrorState, LoadingState, OfflineBanner } from "@/components/ui/states";
import { useMe, useMeta } from "@/features/auth/queries";
import { NotificationBell } from "@/features/notifications/NotificationsPage";
import { atLeast, useMyDormitories } from "@/features/dormitories/queries";
import { cn } from "@/lib/cn";
import { readPref, writePref } from "@/lib/storage";

export function Shell() {
  const { t } = useTranslation();
  return (
    <div className="flex min-h-dvh flex-col">
      <a href="#main" className="sr-only focus:not-sr-only focus:absolute focus:top-2 focus:left-2 focus:z-50 focus:rounded-control focus:bg-accent focus:px-4 focus:py-2 focus:text-on-accent">
        {t("nav.skip")}
      </a>
      <OfflineBanner />
      <SetupGate />
    </div>
  );
}

/** While the first-run setup is open every route leads to /setup (and /setup alone is reachable). */
function SetupGate() {
  const meta = useMeta();
  const { pathname } = useLocation();
  if (meta.isPending) return <FullPageLoading />;
  if (meta.isError) {
    return (
      <main id="main" className="mx-auto w-full max-w-xl p-4">
        <ErrorState error={meta.error} onRetry={() => void meta.refetch()} />
      </main>
    );
  }
  if (meta.data.setup_required && pathname !== "/setup") return <Navigate to="/setup" replace />;
  return <Outlet />;
}

export function RequireAuth() {
  const me = useMe();
  const location = useLocation();
  if (me.isPending) return <FullPageLoading />;
  if (me.isError) {
    return (
      <main id="main" className="mx-auto w-full max-w-xl p-4">
        <ErrorState error={me.error} onRetry={() => void me.refetch()} />
      </main>
    );
  }
  if (!me.data) {
    const next = location.pathname + location.search;
    return <Navigate to={next === "/" ? "/login" : `/login?next=${encodeURIComponent(next)}`} replace />;
  }
  return <AppFrame user={me.data} />;
}

export function PublicOnly({ children }: { children: ReactNode }) {
  const me = useMe();
  if (me.isPending) return <FullPageLoading />;
  if (me.data) return <Navigate to="/" replace />;
  return <>{children}</>;
}

function FullPageLoading() {
  return (
    <main id="main" className="mx-auto w-full max-w-xl p-6">
      <LoadingState />
    </main>
  );
}

/** Root: the last used dormitory, otherwise the first membership, otherwise onboarding. */
export function HomeRedirect() {
  const mine = useMyDormitories();
  if (mine.isPending) return <LoadingState />;
  if (mine.isError) return <ErrorState error={mine.error} onRetry={() => void mine.refetch()} />;
  const list = mine.data.data;
  if (list.length === 0) return <Navigate to="/dormitories" replace />;
  const last = readPref("kolikaja.dormitory");
  const target = list.find((m) => m.dormitory.id === last) ?? list[0];
  return <Navigate to={`/d/${target?.dormitory.id ?? ""}`} replace />;
}

export interface DormitoryContext {
  membership: Schemas["Membership"];
  dormitoryId: string;
}

export function useDormitoryContext() {
  return useOutletContext<DormitoryContext>();
}

function AppFrame({ user }: { user: Schemas["CurrentUser"] }) {
  const { t } = useTranslation();
  const { dormitoryId } = useParams();
  const mine = useMyDormitories();
  // Outside dormitory pages (profile, discovery) the links lead to the last used dormitory.
  const activeId = dormitoryId ?? readPref("kolikaja.dormitory");
  const membership = mine.data?.data.find((m) => m.dormitory.id === activeId);
  const base = membership ? `/d/${membership.dormitory.id}` : null;
  const isStaff = atLeast(membership?.role, "moderator");

  const links = [
    ...(base
      ? [
          { to: base, label: t("nav.today"), icon: <Sun size={20} aria-hidden="true" />, end: true },
          { to: `${base}/week`, label: t("nav.week"), icon: <CalendarDays size={20} aria-hidden="true" />, end: false },
        ]
      : []),
    ...(base && isStaff ? [{ to: `${base}/admin`, label: t("nav.admin"), icon: <Settings2 size={20} aria-hidden="true" />, end: false }] : []),
    { to: "/profile", label: t("nav.profile"), icon: <User size={20} aria-hidden="true" />, end: false },
  ];

  return (
    <>
      <header className="sticky top-0 z-30 border-b border-line bg-bg/95 backdrop-blur">
        <div className="mx-auto flex h-14 w-full max-w-6xl items-center gap-3 px-4">
          <Link to="/" className="flex min-h-11 items-center gap-2 font-bold" aria-label={t("app.home")}>
            <UtensilsCrossed aria-hidden="true" size={22} className="text-accent" />
            <span className="hidden sm:inline">KoliKaja</span>
          </Link>
          <DormitorySwitcher memberships={mine.data?.data ?? []} current={membership} />
          <nav aria-label={t("nav.main")} className="ml-auto hidden sm:block">
            <ul className="flex gap-1">
              {links.map((l) => (
                <li key={l.to}>
                  <NavLink
                    to={l.to}
                    end={l.end}
                    className={({ isActive }) =>
                      cn("flex min-h-11 items-center gap-2 rounded-control px-3 text-sm font-medium hover:bg-raised", isActive && "bg-raised text-accent")
                    }
                  >
                    {l.icon}
                    {l.label}
                  </NavLink>
                </li>
              ))}
            </ul>
          </nav>
          <NotificationBell />
          <span className="sr-only">{t("nav.signedInAs", { name: user.display_name })}</span>
        </div>
      </header>
      <main id="main" className="mx-auto w-full max-w-6xl flex-1 px-4 pt-5 pb-24 sm:pb-10">
        <Outlet />
      </main>
      <nav aria-label={t("nav.main")} className="fixed inset-x-0 bottom-0 z-30 border-t border-line bg-bg/95 backdrop-blur sm:hidden">
        <ul className="flex">
          {links.map((l) => (
            <li key={l.to} className="flex-1">
              <NavLink
                to={l.to}
                end={l.end}
                className={({ isActive }) => cn("flex min-h-14 flex-col items-center justify-center gap-0.5 text-xs", isActive ? "text-accent" : "text-muted")}
              >
                {l.icon}
                {l.label}
              </NavLink>
            </li>
          ))}
        </ul>
      </nav>
    </>
  );
}

function DormitorySwitcher({ memberships, current }: { memberships: Schemas["Membership"][]; current: Schemas["Membership"] | undefined }) {
  const { t } = useTranslation();
  return (
    <DropdownMenu.Root>
      <DropdownMenu.Trigger asChild>
        <Button variant="ghost" className="max-w-[60vw] px-2 sm:max-w-xs" aria-label={t("nav.switchDormitory")}>
          <span className="truncate">{current?.dormitory.name ?? t("nav.chooseDormitory")}</span>
          <ChevronDown size={16} aria-hidden="true" />
        </Button>
      </DropdownMenu.Trigger>
      <DropdownMenu.Portal>
        <DropdownMenu.Content align="start" sideOffset={4} className="z-50 min-w-60 rounded-control border border-line bg-raised p-1 shadow-lg">
          {memberships.map((m) => (
            <DropdownMenu.Item key={m.dormitory.id} asChild>
              <Link
                to={`/d/${m.dormitory.id}`}
                className="flex min-h-11 items-center justify-between gap-3 rounded-control px-3 text-sm outline-none data-[highlighted]:bg-surface"
              >
                <span className="truncate">{m.dormitory.name}</span>
                {m.dormitory.id === current?.dormitory.id && <Check size={16} aria-label={t("nav.current")} />}
              </Link>
            </DropdownMenu.Item>
          ))}
          {memberships.length > 0 && <DropdownMenu.Separator className="my-1 h-px bg-line" />}
          <DropdownMenu.Item asChild>
            <Link to="/dormitories" className="flex min-h-11 items-center rounded-control px-3 text-sm text-accent outline-none data-[highlighted]:bg-surface">
              {t("nav.joinOrCreate")}
            </Link>
          </DropdownMenu.Item>
        </DropdownMenu.Content>
      </DropdownMenu.Portal>
    </DropdownMenu.Root>
  );
}

/** Dormitory routes: only for members (the server enforces it again on every request). */
export function DormitoryLayout() {
  const { t } = useTranslation();
  const { dormitoryId = "" } = useParams();
  const mine = useMyDormitories();
  const membership = mine.data?.data.find((m) => m.dormitory.id === dormitoryId);
  useEffect(() => {
    if (membership) writePref("kolikaja.dormitory", dormitoryId);
  }, [membership, dormitoryId]);
  if (mine.isPending) return <LoadingState />;
  if (mine.isError) return <ErrorState error={mine.error} onRetry={() => void mine.refetch()} />;
  if (!membership) {
    return (
      <EmptyState
        title={t("dormitory.notMember.title")}
        text={t("dormitory.notMember.text")}
        action={
          <Link to="/dormitories" className="font-semibold text-accent underline">
            {t("nav.joinOrCreate")}
          </Link>
        }
      />
    );
  }
  return <Outlet context={{ membership, dormitoryId } satisfies DormitoryContext} />;
}

export function NotFoundPage() {
  const { t } = useTranslation();
  return (
    <main id="main" className="mx-auto w-full max-w-xl p-6">
      <PageTitle title={t("notFound.title")}>{t("notFound.title")}</PageTitle>
      <EmptyState
        title={t("notFound.text")}
        action={
          <Link to="/" className="font-semibold text-accent underline">
            {t("notFound.home")}
          </Link>
        }
      />
    </main>
  );
}
