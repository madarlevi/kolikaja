// SPDX-License-Identifier: AGPL-3.0-only
// Copyright (C) 2026 madarlevi
import { Users } from "lucide-react";
import { useDeferredValue, useState } from "react";
import { useTranslation } from "react-i18next";
import type { Schemas } from "@/api/client";
import { Badge, Button, Card, CheckboxField, SelectField, TextField } from "@/components/ui/controls";
import { Dialog, useSnackbar } from "@/components/ui/overlay";
import { PageTitle } from "@/components/ui/page";
import { EmptyState, ErrorState, LoadingState, useErrorMessage } from "@/components/ui/states";
import { useMe } from "@/features/auth/queries";
import { atLeast, type Role } from "@/features/dormitories/queries";
import { formatDateTime } from "@/lib/dates";
import { useAdminContext } from "./AdminLayout";
import { useMembers, useRemoveMember, useUpdateMember } from "./queries";

type Member = Schemas["Member"];
const ROLES: Role[] = ["member", "moderator", "admin"];
const RANK: Record<Role, number> = { member: 1, moderator: 2, admin: 3 };

export default function MembersPage() {
  const { t, i18n } = useTranslation();
  const { dormitoryId, membership } = useAdminContext();
  const [role, setRole] = useState<"" | Role>("");
  const [q, setQ] = useState("");
  const query = useDeferredValue(q.trim());
  const members = useMembers(dormitoryId, role, query);
  const [selected, setSelected] = useState<Member | null>(null);
  const me = useMe();
  const all = members.data?.pages.flatMap((p) => p.data) ?? [];

  return (
    <>
      <PageTitle title={t("admin.members.title")}>{t("admin.members.title")}</PageTitle>
      <div className="mb-4 grid gap-3 sm:grid-cols-2">
        <TextField label={t("admin.members.search")} type="search" maxLength={100} value={q} onChange={(e) => setQ(e.target.value)} />
        <SelectField label={t("admin.members.role")} value={role} onChange={(e) => setRole(e.target.value as "" | Role)}>
          <option value="">{t("admin.members.allRoles")}</option>
          {ROLES.map((r) => (
            <option key={r} value={r}>
              {t(`role.${r}`)}
            </option>
          ))}
        </SelectField>
      </div>
      {members.isPending ? (
        <LoadingState />
      ) : members.isError ? (
        <ErrorState error={members.error} onRetry={() => void members.refetch()} />
      ) : all.length === 0 ? (
        <EmptyState icon={<Users size={32} />} title={t("admin.members.empty")} />
      ) : (
        <Card as="section" className="p-0">
          <ul className="divide-y divide-line">
            {all.map((m) => {
              const self = m.user.id === me.data?.id;
              const canManage = !self && RANK[membership.role] > RANK[m.role];
              return (
                <li key={m.user.id} className="flex flex-wrap items-center gap-3 px-4 py-2">
                  <div className="min-w-0 flex-1">
                    <p className="truncate font-medium">
                      {m.user.display_name ?? t("user.deleted")} {self && <span className="text-sm text-muted">({t("admin.members.you")})</span>}
                    </p>
                    <p className="text-xs text-muted">{t("admin.members.joined", { date: formatDateTime(m.joined_at, i18n.language) })}</p>
                  </div>
                  {m.is_trusted_reviewer && <Badge>{t("admin.members.trusted")}</Badge>}
                  <Badge tone={m.role === "member" ? "neutral" : "accent"}>{t(`role.${m.role}`)}</Badge>
                  {canManage && (
                    <Button variant="ghost" className="text-sm" onClick={() => setSelected(m)}>
                      {t("admin.members.manage")}
                    </Button>
                  )}
                </li>
              );
            })}
          </ul>
          {members.hasNextPage && (
            <div className="p-3 text-center">
              <Button busy={members.isFetchingNextPage} onClick={() => void members.fetchNextPage()}>
                {t("action.loadMore")}
              </Button>
            </div>
          )}
        </Card>
      )}
      <Dialog open={selected !== null} onOpenChange={(o) => !o && setSelected(null)} title={selected?.user.display_name ?? t("user.deleted")}>
        {selected && <ManageMember dormitoryId={dormitoryId} member={selected} myRole={membership.role} onDone={() => setSelected(null)} />}
      </Dialog>
    </>
  );
}

function ManageMember({ dormitoryId, member, myRole, onDone }: { dormitoryId: string; member: Member; myRole: Role; onDone: () => void }) {
  const { t } = useTranslation();
  const update = useUpdateMember(dormitoryId);
  const remove = useRemoveMember(dormitoryId);
  const snackbar = useSnackbar();
  const message = useErrorMessage();
  const [role, setRole] = useState<Role>(member.role);
  const [trusted, setTrusted] = useState(member.is_trusted_reviewer);
  const [confirmRemove, setConfirmRemove] = useState(false);
  const isAdmin = atLeast(myRole, "admin");

  const save = () => {
    const body: Schemas["UpdateMemberRequest"] = {};
    if (isAdmin && role !== member.role) body.role = role;
    if (trusted !== member.is_trusted_reviewer) body.is_trusted_reviewer = trusted;
    if (Object.keys(body).length === 0) return onDone();
    update.mutate(
      { userId: member.user.id, body },
      {
        onSuccess: () => {
          snackbar(t("admin.saved"));
          onDone();
        },
      },
    );
  };

  return (
    <div className="flex flex-col gap-4">
      {isAdmin && (
        <SelectField label={t("admin.members.role")} hint={t("admin.members.roleHint")} value={role} onChange={(e) => setRole(e.target.value as Role)}>
          {ROLES.map((r) => (
            <option key={r} value={r}>
              {t(`role.${r}`)}
            </option>
          ))}
        </SelectField>
      )}
      <CheckboxField label={t("admin.members.trusted")} hint={t("admin.members.trustedHint")} checked={trusted} onChange={(e) => setTrusted(e.target.checked)} />
      {(update.isError || remove.isError) && (
        <p role="alert" className="text-sm text-danger">
          {message(update.error ?? remove.error)}
        </p>
      )}
      <div className="flex flex-wrap justify-between gap-2">
        {confirmRemove ? (
          <Button variant="danger" busy={remove.isPending} onClick={() => remove.mutate(member.user.id, { onSuccess: onDone })}>
            {t("admin.members.confirmRemove")}
          </Button>
        ) : (
          <Button variant="danger" onClick={() => setConfirmRemove(true)}>
            {t("admin.members.remove")}
          </Button>
        )}
        <Button variant="primary" busy={update.isPending} onClick={save}>
          {t("action.save")}
        </Button>
      </div>
    </div>
  );
}
