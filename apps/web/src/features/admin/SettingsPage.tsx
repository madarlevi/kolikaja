// SPDX-License-Identifier: AGPL-3.0-only
// Copyright (C) 2026 madarlevi
import { ArrowDown, ArrowUp } from "lucide-react";
import { useState, type FormEvent } from "react";
import { useTranslation } from "react-i18next";
import { useNavigate } from "react-router";
import type { Schemas } from "@/api/client";
import { Button, Card, CheckboxField, SelectField, TextAreaField, TextField } from "@/components/ui/controls";
import { Dialog, useSnackbar } from "@/components/ui/overlay";
import { PageTitle, Section } from "@/components/ui/page";
import { QueryView, useErrorMessage } from "@/components/ui/states";
import { useMeta } from "@/features/auth/queries";
import { useDormitory } from "@/features/dormitories/queries";
import { writePref } from "@/lib/storage";
import { isFormLevel, useFieldErrors } from "@/lib/useFieldErrors";
import { useAdminContext } from "./AdminLayout";
import { useDeleteDormitory, useUpdateDormitory } from "./queries";

type Dormitory = Schemas["Dormitory"];
type Source = Schemas["StockPhotoSource"];

/** Rows of the source list: enabled sources in priority order, then the offered but disabled ones. */
function sourceRows(enabled: Source[], available: Source[]): Array<{ source: Source; on: boolean }> {
  const on = enabled.filter((s) => available.includes(s));
  return [...on.map((source) => ({ source, on: true })), ...available.filter((s) => !on.includes(s)).map((source) => ({ source, on: false }))];
}

export default function SettingsPage() {
  const { t } = useTranslation();
  const { dormitoryId } = useAdminContext();
  const dormitory = useDormitory(dormitoryId);
  return (
    <>
      <PageTitle title={t("admin.settings.title")}>{t("admin.settings.title")}</PageTitle>
      <QueryView query={dormitory}>
        {(d) => (
          <>
            <SettingsForm key={d.updated_at} dormitory={d} />
            <DangerZone dormitory={d} />
          </>
        )}
      </QueryView>
    </>
  );
}

function timeZones(): string[] {
  try {
    return Intl.supportedValuesOf("timeZone");
  } catch {
    return ["Europe/Budapest"];
  }
}

function SettingsForm({ dormitory: d }: { dormitory: Dormitory }) {
  const { t } = useTranslation();
  const update = useUpdateDormitory(d.id);
  const snackbar = useSnackbar();
  const message = useErrorMessage();
  const availableSources = useMeta().data?.stock_photo_sources_available ?? [];
  const initialSources = d.settings.stock_photo_sources.filter((s) => availableSources.includes(s));
  const fieldError = useFieldErrors(update.error);
  const [form, setForm] = useState({
    name: d.name,
    slug: d.slug,
    description: d.description ?? "",
    city: d.city ?? "",
    address: d.address ?? "",
    visibility: d.visibility,
    join_policy: d.join_policy,
    timezone: d.timezone,
    comments_enabled: d.settings.comments_enabled,
    photos_enabled: d.settings.photos_enabled,
    user_photo_uploads_enabled: d.settings.user_photo_uploads_enabled,
    stock_photos_enabled: d.settings.stock_photos_enabled,
    sources: sourceRows(initialSources, availableSources),
    rating_window_days: d.settings.rating_window_days === null ? "" : String(d.settings.rating_window_days),
  });

  const submit = (e: FormEvent) => {
    e.preventDefault();
    const text = (v: string) => (v.trim() ? v.trim() : null);
    const windowDays = form.rating_window_days.trim() === "" ? null : Number(form.rating_window_days);
    const body: Schemas["UpdateDormitoryRequest"] = {};
    if (form.name.trim() !== d.name) body.name = form.name.trim();
    if (form.slug.trim() !== d.slug) body.slug = form.slug.trim();
    if (text(form.description) !== d.description) body.description = text(form.description);
    if (text(form.city) !== d.city) body.city = text(form.city);
    if (text(form.address) !== d.address) body.address = text(form.address);
    if (form.visibility !== d.visibility) body.visibility = form.visibility;
    const joinPolicy = form.visibility === "private" ? "invite_only" : form.join_policy;
    if (joinPolicy !== d.join_policy) body.join_policy = joinPolicy;
    if (form.timezone !== d.timezone) body.timezone = form.timezone;
    const settings: Schemas["DormitorySettingsInput"] = {};
    if (form.comments_enabled !== d.settings.comments_enabled) settings.comments_enabled = form.comments_enabled;
    if (form.photos_enabled !== d.settings.photos_enabled) settings.photos_enabled = form.photos_enabled;
    if (form.user_photo_uploads_enabled !== d.settings.user_photo_uploads_enabled) settings.user_photo_uploads_enabled = form.user_photo_uploads_enabled;
    const chosenSources = form.sources.filter((r) => r.on).map((r) => r.source);
    if (availableSources.length > 0 && chosenSources.join() !== initialSources.join()) settings.stock_photo_sources = chosenSources;
    if (form.stock_photos_enabled !== d.settings.stock_photos_enabled) settings.stock_photos_enabled = form.stock_photos_enabled;
    if (windowDays !== d.settings.rating_window_days) settings.rating_window_days = windowDays;
    if (Object.keys(settings).length > 0) body.settings = settings;
    if (Object.keys(body).length === 0) {
      snackbar(t("admin.noChanges"));
      return;
    }
    update.mutate(body, { onSuccess: () => snackbar(t("admin.saved")) });
  };

  const fields = ["settings.stock_photo_sources", "name", "slug", "description", "city", "address", "visibility", "join_policy", "timezone", "settings.rating_window_days"];

  return (
    <form onSubmit={submit} className="flex flex-col gap-8">
      <Section title={t("admin.settings.general")}>
        <Card className="grid gap-4 sm:grid-cols-2">
          <TextField label={t("admin.settings.name")} required minLength={2} maxLength={100} value={form.name} error={fieldError("name")} onChange={(e) => setForm({ ...form, name: e.target.value })} />
          <TextField
            label={t("admin.settings.slug")}
            hint={t("admin.settings.slugHint")}
            required
            minLength={3}
            maxLength={64}
            pattern="^[a-z0-9]+(-[a-z0-9]+)*$"
            value={form.slug}
            error={fieldError("slug")}
            onChange={(e) => setForm({ ...form, slug: e.target.value })}
          />
          <TextField label={t("admin.settings.city")} maxLength={100} value={form.city} error={fieldError("city")} onChange={(e) => setForm({ ...form, city: e.target.value })} />
          <TextField label={t("admin.settings.address")} maxLength={200} value={form.address} error={fieldError("address")} onChange={(e) => setForm({ ...form, address: e.target.value })} />
          <div className="sm:col-span-2">
            <TextAreaField
              label={t("admin.settings.description")}
              maxLength={2000}
              value={form.description}
              error={fieldError("description")}
              onChange={(e) => setForm({ ...form, description: e.target.value })}
            />
          </div>
          <SelectField label={t("admin.settings.timezone")} value={form.timezone} error={fieldError("timezone")} onChange={(e) => setForm({ ...form, timezone: e.target.value })}>
            {timeZones().map((tz) => (
              <option key={tz} value={tz}>
                {tz}
              </option>
            ))}
          </SelectField>
        </Card>
      </Section>

      <Section title={t("admin.settings.access")}>
        <Card className="grid gap-4 sm:grid-cols-2">
          <SelectField
            label={t("admin.settings.visibility")}
            hint={t("admin.settings.visibilityHint")}
            value={form.visibility}
            error={fieldError("visibility")}
            onChange={(e) => setForm({ ...form, visibility: e.target.value as Dormitory["visibility"] })}
          >
            <option value="private">{t("admin.settings.visibilities.private")}</option>
            <option value="public">{t("admin.settings.visibilities.public")}</option>
          </SelectField>
          <SelectField
            label={t("admin.settings.joinPolicy")}
            value={form.visibility === "private" ? "invite_only" : form.join_policy}
            disabled={form.visibility === "private"}
            error={fieldError("join_policy")}
            onChange={(e) => setForm({ ...form, join_policy: e.target.value as Dormitory["join_policy"] })}
          >
            <option value="invite_only">{t("admin.settings.joinPolicies.invite_only")}</option>
            <option value="open">{t("admin.settings.joinPolicies.open")}</option>
          </SelectField>
        </Card>
      </Section>

      <Section title={t("admin.settings.ratings")}>
        <Card className="flex flex-col gap-4">
          <TextField
            label={t("admin.settings.ratingWindow")}
            hint={t("admin.settings.ratingWindowHint")}
            type="number"
            min={1}
            max={365}
            value={form.rating_window_days}
            error={fieldError("settings.rating_window_days")}
            onChange={(e) => setForm({ ...form, rating_window_days: e.target.value })}
          />
          <p className="text-sm text-muted">{t("admin.settings.customRatingsNote")}</p>
        </Card>
      </Section>

      <Section title={t("admin.settings.photosSection")}>
        <Card className="flex flex-col gap-4">
          <CheckboxField
            label={t("admin.settings.comments")}
            hint={t("admin.settings.commentsHint")}
            checked={form.comments_enabled}
            onChange={(e) => setForm({ ...form, comments_enabled: e.target.checked })}
          />
          <CheckboxField
            label={t("admin.settings.photos")}
            hint={t("admin.settings.photosHint")}
            checked={form.photos_enabled}
            onChange={(e) => setForm({ ...form, photos_enabled: e.target.checked })}
          />
          <CheckboxField
            label={t("admin.settings.userUploads")}
            hint={t("admin.settings.userUploadsHint")}
            checked={form.user_photo_uploads_enabled}
            onChange={(e) => setForm({ ...form, user_photo_uploads_enabled: e.target.checked })}
          />
          {availableSources.length > 0 && (
            <>
              <CheckboxField
                label={t("stockPhoto.setting.label")}
                hint={t("stockPhoto.setting.hint")}
                checked={form.stock_photos_enabled}
                onChange={(e) => setForm({ ...form, stock_photos_enabled: e.target.checked })}
              />
              <SourceList rows={form.sources} onChange={(sources) => setForm({ ...form, sources })} />
            </>
          )}
        </Card>
      </Section>

      {isFormLevel(update.error, fields) && (
        <p role="alert" className="text-sm text-danger">
          {message(update.error)}
        </p>
      )}
      <div>
        <Button type="submit" variant="primary" busy={update.isPending}>
          {t("action.save")}
        </Button>
      </div>
    </form>
  );
}

function SourceList({ rows, onChange }: { rows: Array<{ source: Source; on: boolean }>; onChange: (rows: Array<{ source: Source; on: boolean }>) => void }) {
  const { t } = useTranslation();
  const move = (index: number, by: -1 | 1) => {
    const next = [...rows];
    const [row] = next.splice(index, 1);
    if (row) next.splice(index + by, 0, row);
    onChange(next);
  };
  return (
    <fieldset className="flex flex-col gap-2">
      <legend className="text-sm font-medium">{t("stockPhoto.setting.sources")}</legend>
      <p className="text-xs text-muted">{t("stockPhoto.setting.sourcesHint")}</p>
      <ol className="flex flex-col gap-1">
        {rows.map((row, i) => {
          const name = t(`stockPhoto.source.${row.source}`);
          return (
            <li key={row.source} className="flex items-center gap-2 rounded-control bg-raised px-3">
              <input
                id={`source-${row.source}`}
                type="checkbox"
                className="size-5 shrink-0 accent-[var(--kk-accent)]"
                checked={row.on}
                aria-label={t("stockPhoto.setting.enableSource", { name })}
                onChange={(e) => onChange(rows.map((r) => (r.source === row.source ? { ...r, on: e.target.checked } : r)))}
              />
              <span className="flex-1 text-sm font-medium" aria-hidden="true">
                {name}
              </span>
              <Button variant="ghost" className="px-2" aria-label={t("stockPhoto.setting.moveUp", { name })} disabled={i === 0} onClick={() => move(i, -1)}>
                <ArrowUp size={18} aria-hidden="true" />
              </Button>
              <Button variant="ghost" className="px-2" aria-label={t("stockPhoto.setting.moveDown", { name })} disabled={i === rows.length - 1} onClick={() => move(i, 1)}>
                <ArrowDown size={18} aria-hidden="true" />
              </Button>
            </li>
          );
        })}
      </ol>
    </fieldset>
  );
}

function DangerZone({ dormitory: d }: { dormitory: Dormitory }) {
  const { t } = useTranslation();
  const navigate = useNavigate();
  const remove = useDeleteDormitory(d.id);
  const message = useErrorMessage();
  const [open, setOpen] = useState(false);
  const [confirm, setConfirm] = useState("");
  return (
    <section className="mt-10">
      <h2 className="mb-3 text-lg font-semibold text-danger">{t("admin.settings.danger")}</h2>
      <Card className="flex flex-col items-start gap-3 border border-danger">
        <p className="text-sm">{t("admin.settings.deleteText")}</p>
        <Button variant="danger" onClick={() => setOpen(true)}>
          {t("admin.settings.delete")}
        </Button>
      </Card>
      <Dialog open={open} onOpenChange={setOpen} title={t("admin.settings.delete")} description={t("admin.settings.deleteConfirm", { slug: d.slug })}>
        <form
          className="flex flex-col gap-4"
          onSubmit={(e) => {
            e.preventDefault();
            remove.mutate(confirm.trim(), {
              onSuccess: () => {
                writePref("kolikaja.dormitory", null);
                void navigate("/", { replace: true });
              },
            });
          }}
        >
          <TextField label={t("admin.settings.slug")} autoComplete="off" spellCheck={false} required value={confirm} onChange={(e) => setConfirm(e.target.value)} />
          {remove.isError && (
            <p role="alert" className="text-sm text-danger">
              {message(remove.error)}
            </p>
          )}
          <Button type="submit" variant="danger" busy={remove.isPending} disabled={confirm.trim() !== d.slug}>
            {t("admin.settings.deleteFinal")}
          </Button>
        </form>
      </Dialog>
    </section>
  );
}
