// SPDX-License-Identifier: AGPL-3.0-only
// Copyright (C) 2026 madarlevi
//
// Shows a one-time secret (invitation code or API key). It lives only in component state:
// never stored, logged or cached; closing the dialog discards it.
import { Copy } from "lucide-react";
import { useState } from "react";
import { useTranslation } from "react-i18next";
import { Button } from "@/components/ui/controls";

export function SecretReveal({ value, warning }: { value: string; warning: string }) {
  const { t } = useTranslation();
  const [copied, setCopied] = useState(false);
  return (
    <div className="flex flex-col gap-3">
      <p className="text-sm text-danger">{warning}</p>
      <output className="block rounded-control bg-surface p-3 font-mono text-base break-all select-all">{value}</output>
      <Button
        icon={<Copy size={16} aria-hidden="true" />}
        onClick={() => {
          void navigator.clipboard?.writeText(value).then(
            () => setCopied(true),
            () => setCopied(false),
          );
        }}
      >
        {copied ? t("action.copied") : t("action.copy")}
      </Button>
    </div>
  );
}
