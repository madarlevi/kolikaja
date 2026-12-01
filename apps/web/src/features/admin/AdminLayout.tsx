// SPDX-License-Identifier: AGPL-3.0-only
// Copyright (C) 2026 madarlevi
//
// Dormitory administration (DESIGN §2): separate from the member views. Tabs are hidden by role
// for convenience only; the server checks every request (docs/api/authz-matrix.md).
import { ShieldAlert } from "lucide-react";
import { useTranslation } from "react-i18next";
import { NavLink, Outlet, useLocation } from "react-router";
import { useDormitoryContext, type DormitoryContext } from "@/app/Layout";
import { EmptyState } from "@/components/ui/states";
import { atLeast, type Role } from "@/features/dormitories/queries";
import { cn } from "@/lib/cn";

const TABS: Array<{ path: string; key: string; min: Role }> = [
  { path: "menus", key: "admin.menus.title", min: "moderator" },
  { path: "categories", key: "admin.categories.title", min: "moderator" },
  { path: "reports", key: "admin.reports.title", min: "moderator" },
  { path: "members", key: "admin.members.title", min: "moderator" },
  { path: "invitations", key: "admin.invitations.title", min: "admin" },
  { path: "api-keys", key: "admin.apiKeys.title", min: "admin" },
  { path: "settings", key: "admin.settings.title", min: "admin" },
];

export function useAdminContext(): DormitoryContext {
  return useDormitoryContext();
}

export default function AdminLayout() {
  const { t } = useTranslation();
  const ctx = useDormitoryContext();
  const location = useLocation();
  const role = ctx.membership.role;
  const tabs = TABS.filter((tab) => atLeast(role, tab.min));
  const current = TABS.find((tab) => location.pathname.endsWith(`/admin/${tab.path}`));

  if (!atLeast(role, "moderator") || (current && !atLeast(role, current.min))) {
    return <EmptyState icon={<ShieldAlert size={32} />} title={t("admin.forbidden.title")} text={t("admin.forbidden.text")} />;
  }

  return (
    <div>
      <p className="mb-1 text-sm text-muted">
        {t("admin.title")} · {ctx.membership.dormitory.name}
      </p>
      <nav aria-label={t("admin.title")} className="-mx-4 mb-6 overflow-x-auto px-4">
        <ul className="flex min-w-max gap-1 border-b border-line">
          {tabs.map((tab) => (
            <li key={tab.path}>
              <NavLink
                to={tab.path}
                className={({ isActive }) =>
                  cn("flex min-h-11 items-center border-b-2 px-3 text-sm font-medium", isActive ? "border-accent text-accent" : "border-transparent text-muted hover:text-fg")
                }
              >
                {t(tab.key)}
              </NavLink>
            </li>
          ))}
        </ul>
      </nav>
      <Outlet context={ctx} />
    </div>
  );
}
