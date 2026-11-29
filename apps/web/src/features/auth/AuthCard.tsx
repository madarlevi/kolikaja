// SPDX-License-Identifier: AGPL-3.0-only
// Copyright (C) 2026 madarlevi
import { UtensilsCrossed } from "lucide-react";
import type { ReactNode } from "react";
import { useTranslation } from "react-i18next";
import { LegalNotice } from "@/components/LegalNotice";
import { setLocale, type AppLocale } from "@/i18n";

export function AuthCard({ children }: { children: ReactNode }) {
  const { t, i18n } = useTranslation();
  const other: AppLocale = i18n.language === "hu" ? "en" : "hu";
  return (
    <main id="main" className="mx-auto flex w-full max-w-md flex-1 flex-col justify-center gap-6 px-4 py-10">
      <div className="flex items-center justify-between">
        <p className="flex items-center gap-2 text-xl font-bold">
          <UtensilsCrossed className="text-accent" aria-hidden="true" />
          KoliKaja
        </p>
        <button type="button" className="min-h-11 px-2 text-sm text-muted underline" onClick={() => setLocale(other)} lang={other}>
          {t("settings.switchLanguage")}
        </button>
      </div>
      <div className="rounded-card bg-surface p-6">{children}</div>
      <p className="text-center text-xs text-muted">{t("app.tagline")}</p>
      <footer>
        <LegalNotice compact />
      </footer>
    </main>
  );
}
