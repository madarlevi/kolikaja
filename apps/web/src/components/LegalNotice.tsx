// SPDX-License-Identifier: AGPL-3.0-only
// Copyright (C) 2026 madarlevi
//
// "Appropriate Legal Notices" (AGPL-3.0 §0, §13): copyright, no warranty, licence text, source
// code, third-party licences, and the operator's legal links from GET /meta when configured.
import { useTranslation } from "react-i18next";
import { useMeta } from "@/features/auth/queries";
import { cn } from "@/lib/cn";

/** Only absolute http(s) URLs become links (operator configuration is not trusted as markup). */
function safeUrl(value: string | null | undefined): string | null {
  if (!value) return null;
  try {
    const url = new URL(value);
    return url.protocol === "https:" || url.protocol === "http:" ? url.toString() : null;
  } catch {
    return null;
  }
}

const link = "inline-flex min-h-11 items-center font-semibold text-accent underline";

export function LegalNotice({ compact = false }: { compact?: boolean }) {
  const { t } = useTranslation();
  const meta = useMeta();
  const legal = meta.data?.legal;
  const source = safeUrl(meta.data?.source_code_url);
  const operatorLinks = [
    { key: "privacy", href: safeUrl(legal?.privacy_policy_url) },
    { key: "terms", href: safeUrl(legal?.terms_url) },
    { key: "trademarks", href: safeUrl(legal?.trademarks_url) },
  ].filter((l): l is { key: string; href: string } => l.href !== null);

  return (
    <div className={cn("flex flex-col gap-1 text-sm", compact && "text-center text-xs text-muted")}>
      <p>{t("about.copyright")}</p>
      <p className={compact ? "" : "text-muted"}>{t("about.noWarranty")}</p>
      <p className={compact ? "" : "text-muted"}>{t("about.trademark")}</p>
      <ul className={cn("flex flex-wrap gap-x-4", compact && "justify-center")}>
        <li>
          <a href="/LICENSE.txt" className={link}>
            {t("about.licenseText")}
          </a>
        </li>
        {source && (
          <li>
            <a href={source} rel="noopener noreferrer" target="_blank" className={link}>
              {t("about.source")}
            </a>
          </li>
        )}
        <li>
          <a href="/third-party-licenses.txt" className={link}>
            {t("about.thirdParty")}
          </a>
        </li>
        {operatorLinks.map((l) => (
          <li key={l.key}>
            <a href={l.href} rel="noopener noreferrer" target="_blank" className={link}>
              {t(`about.operator.${l.key}`)}
            </a>
          </li>
        ))}
      </ul>
      {legal?.operator_contact && (
        <p className={compact ? "" : "text-muted"}>
          {t("about.operator.contact")}: <span className="break-all">{legal.operator_contact}</span>
        </p>
      )}
    </div>
  );
}
