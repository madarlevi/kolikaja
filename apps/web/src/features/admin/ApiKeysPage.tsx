// SPDX-License-Identifier: AGPL-3.0-only
// Copyright (C) 2026 madarlevi
//
// API keys let the dormitory's menu application push menus (POST .../menus/import with the
// menus:write scope). A key is shown once and belongs in the integration's secret store only.
import { KeyRound, Plus } from "lucide-react";
import { useEffect, useState, type FormEvent } from "react";
import { useTranslation } from "react-i18next";
import type { Schemas } from "@/api/client";
import { Badge, Button, Card, CheckboxField, TextField } from "@/components/ui/controls";
import { Dialog } from "@/components/ui/overlay";
import { PageTitle } from "@/components/ui/page";
import { EmptyState, QueryView, useErrorMessage } from "@/components/ui/states";
import { formatDateTime } from "@/lib/dates";
import { isFormLevel, useFieldErrors } from "@/lib/useFieldErrors";
import { useAdminContext } from "./AdminLayout";
import { useApiKeys, useCreateApiKey, useRevokeApiKey } from "./queries";
import { SecretReveal } from "./SecretReveal";

type Scope = Schemas["ApiKeyScope"];
const SCOPES: Scope[] = ["menus:write", "menus:read", "stats:read", "dormitories:read", "announcements:write"];

export default function ApiKeysPage() {
  const { t, i18n } = useTranslation();
  const { dormitoryId } = useAdminContext();
  const keys = useApiKeys(dormitoryId);
  const revoke = useRevokeApiKey(dormitoryId);
  const message = useErrorMessage();
  const [creating, setCreating] = useState(false);

  return (
    <>
      <PageTitle
        title={t("admin.apiKeys.title")}
        actions={
          <Button variant="primary" icon={<Plus size={18} aria-hidden="true" />} onClick={() => setCreating(true)}>
            {t("admin.apiKeys.create")}
          </Button>
        }
      >
        {t("admin.apiKeys.title")}
      </PageTitle>
      <Card className="mb-5 flex flex-col gap-2 text-sm">
        <p>{t("admin.apiKeys.text")}</p>
        <p className="text-muted">
          {t("admin.apiKeys.endpoint")} <code className="font-mono break-all text-fg">POST /api/v1/dormitories/{dormitoryId}/menus/import</code>
        </p>
        <p className="text-muted">{t("admin.apiKeys.docs")}</p>
      </Card>
      {revoke.isError && (
        <p role="alert" className="mb-3 text-sm text-danger">
          {message(revoke.error)}
        </p>
      )}
      <QueryView query={keys} isEmpty={(d) => d.data.length === 0} empty={<EmptyState icon={<KeyRound size={32} />} title={t("admin.apiKeys.empty")} />}>
        {(d) => (
          <Card as="section" className="p-0">
            <ul className="divide-y divide-line">
              {d.data.map((k) => (
                <li key={k.id} className="flex flex-wrap items-center gap-3 px-4 py-3">
                  <div className="min-w-0 flex-1">
                    <p className="font-medium">
                      {k.name} <span className="font-mono text-sm text-muted">kk_{k.prefix}_…</span>
                    </p>
                    <p className="text-xs text-muted">{k.scopes.join(", ")}</p>
                    <p className="tabular text-xs text-muted">
                      {t("admin.apiKeys.expires", { date: formatDateTime(k.expires_at, i18n.language) })} ·{" "}
                      {k.last_used_at ? t("admin.apiKeys.lastUsed", { date: formatDateTime(k.last_used_at, i18n.language), count: k.use_count }) : t("admin.apiKeys.neverUsed")}
                    </p>
                  </div>
                  <Badge tone={k.status === "active" ? "accent" : "neutral"}>{t(`admin.apiKeys.status.${k.status}`)}</Badge>
                  {k.status === "active" && (
                    <Button variant="ghost" className="text-sm" busy={revoke.isPending && revoke.variables === k.id} onClick={() => revoke.mutate(k.id)}>
                      {t("admin.revoke")}
                    </Button>
                  )}
                </li>
              ))}
            </ul>
          </Card>
        )}
      </QueryView>
      <Dialog open={creating} onOpenChange={setCreating} title={t("admin.apiKeys.create")}>
        {creating && <CreateApiKey dormitoryId={dormitoryId} />}
      </Dialog>
    </>
  );
}

function CreateApiKey({ dormitoryId }: { dormitoryId: string }) {
  const { t } = useTranslation();
  const create = useCreateApiKey(dormitoryId);
  const { reset } = create;
  // The dialog content unmounts on close: drop the one-time secret from mutation state.
  useEffect(() => reset, [reset]);
  const message = useErrorMessage();
  const fieldError = useFieldErrors(create.error);
  const [form, setForm] = useState({ name: "", scopes: new Set<Scope>(["menus:write"]), expires_in_days: "365", rate_limit_per_minute: "60" });

  if (create.data) {
    return <SecretReveal value={create.data.key} warning={t("admin.apiKeys.showOnce")} />;
  }

  const toggle = (s: Scope) => {
    const next = new Set(form.scopes);
    if (next.has(s)) next.delete(s);
    else next.add(s);
    setForm({ ...form, scopes: next });
  };

  const submit = (e: FormEvent) => {
    e.preventDefault();
    create.mutate({
      name: form.name.trim(),
      scopes: SCOPES.filter((s) => form.scopes.has(s)),
      expires_in_days: Number(form.expires_in_days) || 365,
      rate_limit_per_minute: Number(form.rate_limit_per_minute) || 60,
    });
  };

  return (
    <form onSubmit={submit} className="flex flex-col gap-4">
      <TextField label={t("admin.apiKeys.name")} hint={t("admin.apiKeys.nameHint")} required maxLength={100} value={form.name} error={fieldError("name")} onChange={(e) => setForm({ ...form, name: e.target.value })} />
      <fieldset className="flex flex-col gap-2">
        <legend className="mb-1 text-sm font-medium">{t("admin.apiKeys.scopes")}</legend>
        {SCOPES.map((s) => (
          <CheckboxField key={s} label={s} hint={t(`admin.apiKeys.scope.${s}`)} checked={form.scopes.has(s)} onChange={() => toggle(s)} />
        ))}
        {fieldError("scopes") && <p className="text-sm text-danger">{fieldError("scopes")}</p>}
      </fieldset>
      <TextField
        label={t("admin.apiKeys.days")}
        type="number"
        min={1}
        max={730}
        required
        value={form.expires_in_days}
        error={fieldError("expires_in_days")}
        onChange={(e) => setForm({ ...form, expires_in_days: e.target.value })}
      />
      <TextField
        label={t("admin.apiKeys.rateLimit")}
        type="number"
        min={1}
        max={1000}
        required
        value={form.rate_limit_per_minute}
        error={fieldError("rate_limit_per_minute")}
        onChange={(e) => setForm({ ...form, rate_limit_per_minute: e.target.value })}
      />
      {isFormLevel(create.error, ["name", "scopes", "expires_in_days", "rate_limit_per_minute"]) && (
        <p role="alert" className="text-sm text-danger">
          {message(create.error)}
        </p>
      )}
      <Button type="submit" variant="primary" busy={create.isPending} disabled={form.scopes.size === 0}>
        {t("admin.apiKeys.create")}
      </Button>
    </form>
  );
}
