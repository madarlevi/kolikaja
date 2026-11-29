// SPDX-License-Identifier: AGPL-3.0-only
// Copyright (C) 2026 madarlevi
import { Building2, Search, Ticket } from "lucide-react";
import { useDeferredValue, useState, type FormEvent } from "react";
import { useTranslation } from "react-i18next";
import { Link, useNavigate } from "react-router";
import type { Schemas } from "@/api/client";
import { Badge, Button, Card, SelectField, TextAreaField, TextField } from "@/components/ui/controls";
import { Dialog } from "@/components/ui/overlay";
import { PageTitle, Section } from "@/components/ui/page";
import { EmptyState, QueryView, Skeleton, useErrorMessage } from "@/components/ui/states";
import { useMe, useMeta } from "@/features/auth/queries";
import { formatDateTime } from "@/lib/dates";
import { isFormLevel, useFieldErrors } from "@/lib/useFieldErrors";
import { useCreateDormitory, useDormitorySearch, useJoinDormitory, useMyDormitories, usePreviewInvitation, useRedeemInvitation } from "./queries";

export function DormitoriesPage() {
  const { t } = useTranslation();
  const mine = useMyDormitories();
  const hasAny = (mine.data?.data.length ?? 0) > 0;
  return (
    <>
      <PageTitle title={t("dormitories.title")}>{t("dormitories.title")}</PageTitle>
      {!hasAny && mine.isSuccess && <p className="mb-6 max-w-prose text-muted">{t("dormitories.onboarding")}</p>}
      <div className="grid gap-8 lg:grid-cols-2">
        <InvitationForm />
        <CreateDormitory />
      </div>
      <DormitorySearch />
    </>
  );
}

function InvitationForm() {
  const { t, i18n } = useTranslation();
  const navigate = useNavigate();
  const preview = usePreviewInvitation();
  const redeem = useRedeemInvitation();
  const message = useErrorMessage();
  const [code, setCode] = useState("");

  const submit = (e: FormEvent) => {
    e.preventDefault();
    preview.mutate(code.trim());
  };

  return (
    <Section title={t("dormitories.invitation.title")}>
      <Card>
        <form onSubmit={submit} className="flex flex-col gap-3">
          <TextField
            label={t("dormitories.invitation.code")}
            hint={t("dormitories.invitation.hint")}
            autoComplete="off"
            autoCapitalize="characters"
            spellCheck={false}
            required
            maxLength={40}
            className="font-mono uppercase"
            value={code}
            onChange={(e) => {
              setCode(e.target.value);
              preview.reset();
            }}
          />
          {preview.isError && (
            <p role="alert" className="text-sm text-danger">
              {message(preview.error)}
            </p>
          )}
          {!preview.data && (
            <Button type="submit" variant="primary" busy={preview.isPending} icon={<Ticket size={18} aria-hidden="true" />}>
              {t("dormitories.invitation.check")}
            </Button>
          )}
        </form>
        {preview.data && (
          <div className="mt-4 flex flex-col gap-3 rounded-control bg-raised p-4" role="status">
            <p>
              {t("dormitories.invitation.preview", { name: preview.data.dormitory.name })}
              <span className="block text-xs text-muted">
                {t("dormitories.invitation.expires", { date: formatDateTime(preview.data.expires_at, i18n.language) })}
              </span>
            </p>
            {redeem.isError && (
              <p role="alert" className="text-sm text-danger">
                {message(redeem.error)}
              </p>
            )}
            <Button
              variant="primary"
              busy={redeem.isPending}
              onClick={() => redeem.mutate(code.trim(), { onSuccess: (m) => void navigate(`/d/${m.dormitory.id}`) })}
            >
              {t("dormitories.invitation.join")}
            </Button>
          </div>
        )}
      </Card>
    </Section>
  );
}

function DormitorySearch() {
  const { t } = useTranslation();
  const [q, setQ] = useState("");
  const deferred = useDeferredValue(q.trim());
  const search = useDormitorySearch(deferred);
  return (
    <Section title={t("dormitories.search.title")}>
      <div className="relative mb-4 max-w-lg">
        <TextField label={t("dormitories.search.label")} type="search" value={q} onChange={(e) => setQ(e.target.value)} maxLength={100} />
        <Search size={18} aria-hidden="true" className="pointer-events-none absolute right-3 bottom-3 text-muted" />
      </div>
      <QueryView
        query={search}
        loading={
          <div className="grid gap-3 sm:grid-cols-2">
            <Skeleton className="h-28" />
            <Skeleton className="h-28" />
          </div>
        }
        isEmpty={(d) => d.data.length === 0}
        empty={<EmptyState icon={<Building2 size={32} />} title={t("dormitories.search.empty")} text={t("dormitories.search.emptyText")} />}
      >
        {(d) => (
          <ul className="grid gap-3 sm:grid-cols-2">
            {d.data.map((dorm) => (
              <DormitoryResult key={dorm.id} dorm={dorm} />
            ))}
          </ul>
        )}
      </QueryView>
    </Section>
  );
}

function DormitoryResult({ dorm }: { dorm: Schemas["DormitorySummary"] }) {
  const { t } = useTranslation();
  const navigate = useNavigate();
  const join = useJoinDormitory();
  const message = useErrorMessage();
  return (
    <Card as="li" className="flex flex-col gap-2">
      <div className="flex items-start justify-between gap-2">
        <div>
          <p className="font-semibold">{dorm.name}</p>
          {dorm.city && <p className="text-sm text-muted">{dorm.city}</p>}
        </div>
        <Badge>{t("dormitories.members", { count: dorm.member_count })}</Badge>
      </div>
      {dorm.description && <p className="line-clamp-3 text-sm">{dorm.description}</p>}
      {join.isError && (
        <p role="alert" className="text-sm text-danger">
          {message(join.error)}
        </p>
      )}
      <div className="mt-auto pt-2">
        {dorm.is_member ? (
          <Link to={`/d/${dorm.id}`} className="inline-flex min-h-11 items-center font-semibold text-accent underline">
            {t("dormitories.open")}
          </Link>
        ) : dorm.join_policy === "open" ? (
          <Button variant="primary" busy={join.isPending} onClick={() => join.mutate(dorm.id, { onSuccess: () => void navigate(`/d/${dorm.id}`) })}>
            {t("dormitories.join")}
          </Button>
        ) : (
          <p className="text-sm text-muted">{t("dormitories.inviteOnly")}</p>
        )}
      </div>
    </Card>
  );
}

// Contract pattern of Slug, used by the input (the server validates it again).
const SLUG_PATTERN = "^[a-z0-9]+(-[a-z0-9]+)*$";

function slugify(name: string): string {
  return name
    .normalize("NFD")
    .replace(/[̀-ͯ]/g, "")
    .toLowerCase()
    .replace(/[^a-z0-9]+/g, "-")
    .replace(/^-+|-+$/g, "")
    .slice(0, 64);
}

function CreateDormitory() {
  const { t } = useTranslation();
  const me = useMe();
  const meta = useMeta();
  const [open, setOpen] = useState(false);
  const allowed = me.data?.is_global_admin || meta.data?.dormitory_creation === "all_users";
  if (!allowed) return null;
  return (
    <Section title={t("dormitories.create.title")}>
      <Card className="flex flex-col items-start gap-3">
        <p className="text-sm text-muted">{t("dormitories.create.text")}</p>
        <Button variant="secondary" onClick={() => setOpen(true)} icon={<Building2 size={18} aria-hidden="true" />}>
          {t("dormitories.create.open")}
        </Button>
      </Card>
      <Dialog open={open} onOpenChange={setOpen} title={t("dormitories.create.title")}>
        <CreateDormitoryForm onDone={() => setOpen(false)} />
      </Dialog>
    </Section>
  );
}

function CreateDormitoryForm({ onDone }: { onDone: () => void }) {
  const { t } = useTranslation();
  const navigate = useNavigate();
  const create = useCreateDormitory();
  const message = useErrorMessage();
  const fieldError = useFieldErrors(create.error);
  const [slugTouched, setSlugTouched] = useState(false);
  const [form, setForm] = useState({
    name: "",
    slug: "",
    city: "",
    description: "",
    visibility: "private" as "public" | "private",
    join_policy: "invite_only" as "open" | "invite_only",
  });
  const slug = slugTouched ? form.slug : slugify(form.name);

  const submit = (e: FormEvent) => {
    e.preventDefault();
    create.mutate(
      {
        name: form.name.trim(),
        slug,
        visibility: form.visibility,
        join_policy: form.visibility === "private" ? "invite_only" : form.join_policy,
        timezone: "Europe/Budapest",
        ...(form.city.trim() ? { city: form.city.trim() } : {}),
        ...(form.description.trim() ? { description: form.description.trim() } : {}),
      },
      {
        onSuccess: (d) => {
          onDone();
          void navigate(`/d/${d.id}/admin/settings`);
        },
      },
    );
  };

  return (
    <form onSubmit={submit} className="flex flex-col gap-4">
      <TextField label={t("admin.settings.name")} required minLength={2} maxLength={100} value={form.name} error={fieldError("name")} onChange={(e) => setForm({ ...form, name: e.target.value })} />
      <TextField
        label={t("admin.settings.slug")}
        hint={t("admin.settings.slugHint")}
        required
        minLength={3}
        maxLength={64}
        pattern={SLUG_PATTERN}
        value={slug}
        error={fieldError("slug")}
        onChange={(e) => {
          setSlugTouched(true);
          setForm({ ...form, slug: e.target.value });
        }}
      />
      <TextField label={t("admin.settings.city")} maxLength={100} value={form.city} error={fieldError("city")} onChange={(e) => setForm({ ...form, city: e.target.value })} />
      <TextAreaField
        label={t("admin.settings.description")}
        maxLength={2000}
        value={form.description}
        error={fieldError("description")}
        onChange={(e) => setForm({ ...form, description: e.target.value })}
      />
      <SelectField
        label={t("admin.settings.visibility")}
        hint={t("admin.settings.visibilityHint")}
        value={form.visibility}
        onChange={(e) => setForm({ ...form, visibility: e.target.value as "public" | "private" })}
      >
        <option value="private">{t("admin.settings.visibilities.private")}</option>
        <option value="public">{t("admin.settings.visibilities.public")}</option>
      </SelectField>
      {form.visibility === "public" && (
        <SelectField label={t("admin.settings.joinPolicy")} value={form.join_policy} onChange={(e) => setForm({ ...form, join_policy: e.target.value as "open" | "invite_only" })}>
          <option value="invite_only">{t("admin.settings.joinPolicies.invite_only")}</option>
          <option value="open">{t("admin.settings.joinPolicies.open")}</option>
        </SelectField>
      )}
      {isFormLevel(create.error, ["name", "slug", "city", "description"]) && (
        <p role="alert" className="text-sm text-danger">
          {message(create.error)}
        </p>
      )}
      <Button type="submit" variant="primary" busy={create.isPending}>
        {t("dormitories.create.submit")}
      </Button>
    </form>
  );
}
