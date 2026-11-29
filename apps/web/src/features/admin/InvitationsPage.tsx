// SPDX-License-Identifier: AGPL-3.0-only
// Copyright (C) 2026 madarlevi
import { Plus, Ticket } from "lucide-react";
import { useEffect, useState, type FormEvent } from "react";
import { useTranslation } from "react-i18next";
import { Badge, Button, Card, TextField } from "@/components/ui/controls";
import { Dialog } from "@/components/ui/overlay";
import { PageTitle } from "@/components/ui/page";
import { EmptyState, QueryView, useErrorMessage } from "@/components/ui/states";
import { formatDateTime } from "@/lib/dates";
import { isFormLevel, useFieldErrors } from "@/lib/useFieldErrors";
import { useAdminContext } from "./AdminLayout";
import { useCreateInvitation, useInvitations, useRevokeInvitation } from "./queries";
import { SecretReveal } from "./SecretReveal";

export default function InvitationsPage() {
  const { t, i18n } = useTranslation();
  const { dormitoryId } = useAdminContext();
  const invitations = useInvitations(dormitoryId);
  const revoke = useRevokeInvitation(dormitoryId);
  const message = useErrorMessage();
  const [creating, setCreating] = useState(false);

  return (
    <>
      <PageTitle
        title={t("admin.invitations.title")}
        actions={
          <Button variant="primary" icon={<Plus size={18} aria-hidden="true" />} onClick={() => setCreating(true)}>
            {t("admin.invitations.create")}
          </Button>
        }
      >
        {t("admin.invitations.title")}
      </PageTitle>
      <p className="mb-4 max-w-prose text-sm text-muted">{t("admin.invitations.text")}</p>
      {revoke.isError && (
        <p role="alert" className="mb-3 text-sm text-danger">
          {message(revoke.error)}
        </p>
      )}
      <QueryView
        query={invitations}
        isEmpty={(d) => d.data.length === 0}
        empty={<EmptyState icon={<Ticket size={32} />} title={t("admin.invitations.empty")} />}
      >
        {(d) => (
          <Card as="section" className="p-0">
            <ul className="divide-y divide-line">
              {d.data.map((inv) => (
                <li key={inv.id} className="flex flex-wrap items-center gap-3 px-4 py-3">
                  <div className="min-w-0 flex-1">
                    <p className="font-medium">
                      {inv.label ?? t("admin.invitations.unlabelled")} <span className="font-mono text-sm text-muted">…{inv.code_hint}</span>
                    </p>
                    <p className="tabular text-xs text-muted">
                      {t("admin.invitations.uses", { used: inv.use_count, max: inv.max_uses ?? "∞" })} ·{" "}
                      {t("admin.invitations.expires", { date: formatDateTime(inv.expires_at, i18n.language) })}
                    </p>
                  </div>
                  <Badge tone={inv.status === "active" ? "accent" : "neutral"}>{t(`admin.invitations.status.${inv.status}`)}</Badge>
                  {inv.status === "active" && (
                    <Button variant="ghost" className="text-sm" busy={revoke.isPending && revoke.variables === inv.id} onClick={() => revoke.mutate(inv.id)}>
                      {t("admin.revoke")}
                    </Button>
                  )}
                </li>
              ))}
            </ul>
          </Card>
        )}
      </QueryView>
      <Dialog open={creating} onOpenChange={setCreating} title={t("admin.invitations.create")}>
        {creating && <CreateInvitation dormitoryId={dormitoryId} />}
      </Dialog>
    </>
  );
}

function CreateInvitation({ dormitoryId }: { dormitoryId: string }) {
  const { t } = useTranslation();
  const create = useCreateInvitation(dormitoryId);
  const { reset } = create;
  // The dialog content unmounts on close: drop the one-time secret from mutation state.
  useEffect(() => reset, [reset]);
  const message = useErrorMessage();
  const fieldError = useFieldErrors(create.error);
  const [form, setForm] = useState({ label: "", max_uses: "", expires_in_days: "14" });

  if (create.data) {
    return <SecretReveal value={create.data.code} warning={t("admin.invitations.showOnce")} />;
  }

  const submit = (e: FormEvent) => {
    e.preventDefault();
    create.mutate({
      expires_in_days: Number(form.expires_in_days) || 14,
      ...(form.label.trim() ? { label: form.label.trim() } : {}),
      ...(form.max_uses.trim() ? { max_uses: Number(form.max_uses) } : {}),
    });
  };

  return (
    <form onSubmit={submit} className="flex flex-col gap-4">
      <TextField label={t("admin.invitations.label")} hint={t("admin.invitations.labelHint")} maxLength={100} value={form.label} error={fieldError("label")} onChange={(e) => setForm({ ...form, label: e.target.value })} />
      <TextField
        label={t("admin.invitations.maxUses")}
        hint={t("admin.invitations.maxUsesHint")}
        type="number"
        min={1}
        max={10000}
        value={form.max_uses}
        error={fieldError("max_uses")}
        onChange={(e) => setForm({ ...form, max_uses: e.target.value })}
      />
      <TextField
        label={t("admin.invitations.days")}
        type="number"
        min={1}
        max={180}
        required
        value={form.expires_in_days}
        error={fieldError("expires_in_days")}
        onChange={(e) => setForm({ ...form, expires_in_days: e.target.value })}
      />
      {isFormLevel(create.error, ["label", "max_uses", "expires_in_days"]) && (
        <p role="alert" className="text-sm text-danger">
          {message(create.error)}
        </p>
      )}
      <Button type="submit" variant="primary" busy={create.isPending}>
        {t("admin.invitations.create")}
      </Button>
    </form>
  );
}
