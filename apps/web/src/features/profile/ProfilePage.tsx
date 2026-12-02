// SPDX-License-Identifier: AGPL-3.0-only
// Copyright (C) 2026 madarlevi
import { LegalNotice } from "@/components/LegalNotice";
import { LogOut, Moon, Sun } from "lucide-react";
import { useState } from "react";
import { useTranslation } from "react-i18next";
import { Link, useNavigate } from "react-router";
import type { Schemas } from "@/api/client";
import { Badge, Button, Card } from "@/components/ui/controls";
import { Dialog } from "@/components/ui/overlay";
import { PageTitle, Section } from "@/components/ui/page";
import { EmptyState, QueryView, useErrorMessage } from "@/components/ui/states";
import { useLogout, useMe, useMeta } from "@/features/auth/queries";
import { useLeaveDormitory, useMyDormitories } from "@/features/dormitories/queries";
import { LOCALES, setLocale, type AppLocale } from "@/i18n";
import { applyTheme, currentTheme, type Theme } from "@/lib/theme";
import { PreferencesSection } from "./PreferencesSection";

export function ProfilePage() {
  const { t, i18n } = useTranslation();
  const me = useMe();
  const meta = useMeta();
  const mine = useMyDormitories();
  const logout = useLogout();
  const navigate = useNavigate();
  const [theme, setTheme] = useState<Theme>(currentTheme);
  const user = me.data;

  return (
    <>
      <PageTitle title={t("nav.profile")}>{t("nav.profile")}</PageTitle>
      {user && (
        <Card className="mb-8 flex flex-wrap items-center justify-between gap-4">
          <div>
            <p className="text-lg font-semibold">{user.display_name}</p>
            <p className="text-sm text-muted">{user.email}</p>
            {user.is_global_admin && (
              <span className="mt-1 inline-block">
                <Badge tone="accent">{t("profile.globalAdmin")}</Badge>
              </span>
            )}
          </div>
          <Button
            variant="secondary"
            busy={logout.isPending}
            icon={<LogOut size={18} aria-hidden="true" />}
            onClick={() => logout.mutate(undefined, { onSettled: () => void navigate("/login", { replace: true }) })}
          >
            {t("auth.logout")}
          </Button>
        </Card>
      )}

      <Section
        title={t("profile.dormitories")}
        actions={
          <Link to="/dormitories" className="inline-flex min-h-11 items-center text-sm font-semibold text-accent underline">
            {t("nav.joinOrCreate")}
          </Link>
        }
      >
        <QueryView
          query={mine}
          isEmpty={(d) => d.data.length === 0}
          empty={<EmptyState title={t("profile.noDormitories")} text={t("dormitories.onboarding")} />}
        >
          {(d) => (
            <ul className="grid gap-3 sm:grid-cols-2">
              {d.data.map((m) => (
                <MembershipCard key={m.dormitory.id} membership={m} />
              ))}
            </ul>
          )}
        </QueryView>
      </Section>

      <PreferencesSection memberships={mine.data?.data ?? []} />

      <Section title={t("settings.title")}>
        <Card className="flex flex-col gap-5">
          <fieldset>
            <legend className="mb-2 text-sm font-medium">{t("settings.language")}</legend>
            <div className="flex gap-2">
              {LOCALES.map((l: AppLocale) => (
                <Button key={l} variant={i18n.language === l ? "primary" : "secondary"} aria-pressed={i18n.language === l} onClick={() => setLocale(l)} lang={l}>
                  {t(`settings.locale.${l}`)}
                </Button>
              ))}
            </div>
          </fieldset>
          <fieldset>
            <legend className="mb-2 text-sm font-medium">{t("settings.themeTitle")}</legend>
            <div className="flex gap-2">
              {(["dark", "light"] as const).map((th) => (
                <Button
                  key={th}
                  variant={theme === th ? "primary" : "secondary"}
                  aria-pressed={theme === th}
                  icon={th === "dark" ? <Moon size={18} aria-hidden="true" /> : <Sun size={18} aria-hidden="true" />}
                  onClick={() => {
                    applyTheme(th);
                    setTheme(th);
                  }}
                >
                  {t(`settings.themes.${th}`)}
                </Button>
              ))}
            </div>
          </fieldset>
        </Card>
      </Section>

      <Section title={t("about.title")}>
        <Card className="flex flex-col gap-2 text-sm">
          {meta.data && (
            <p className="text-muted">
              {meta.data.name} · {t("about.version", { version: meta.data.server_version })}
            </p>
          )}
          <LegalNotice />
        </Card>
      </Section>
    </>
  );
}

function MembershipCard({ membership: m }: { membership: Schemas["Membership"] }) {
  const { t } = useTranslation();
  const leave = useLeaveDormitory();
  const message = useErrorMessage();
  const [confirm, setConfirm] = useState(false);
  return (
    <Card as="li" className="flex flex-col gap-2">
      <div className="flex items-start justify-between gap-2">
        <Link to={`/d/${m.dormitory.id}`} className="font-semibold underline-offset-2 hover:underline">
          {m.dormitory.name}
        </Link>
        <Badge tone={m.role === "member" ? "neutral" : "accent"}>{t(`role.${m.role}`)}</Badge>
      </div>
      {m.is_trusted_reviewer && <p className="text-xs text-muted">{t("profile.trusted")}</p>}
      <div className="mt-auto pt-2">
        <Button variant="ghost" className="px-2 text-sm" onClick={() => setConfirm(true)}>
          {t("profile.leave")}
        </Button>
      </div>
      <Dialog open={confirm} onOpenChange={setConfirm} title={t("profile.leaveTitle", { name: m.dormitory.name })} description={t("profile.leaveText")}>
        {leave.isError && (
          <p role="alert" className="mb-3 text-sm text-danger">
            {message(leave.error)}
          </p>
        )}
        <div className="flex justify-end gap-2">
          <Button onClick={() => setConfirm(false)}>{t("action.cancel")}</Button>
          <Button variant="danger" busy={leave.isPending} onClick={() => leave.mutate(m.dormitory.id, { onSuccess: () => setConfirm(false) })}>
            {t("profile.leave")}
          </Button>
        </div>
      </Dialog>
    </Card>
  );
}
