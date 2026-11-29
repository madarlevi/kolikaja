// SPDX-License-Identifier: AGPL-3.0-only
// Copyright (C) 2026 madarlevi
import { Pencil, Plus, Tags, Trash2 } from "lucide-react";
import { useState, type FormEvent } from "react";
import { useTranslation } from "react-i18next";
import type { Schemas } from "@/api/client";
import { Button, Card, TextField } from "@/components/ui/controls";
import { Dialog } from "@/components/ui/overlay";
import { PageTitle } from "@/components/ui/page";
import { EmptyState, QueryView, useErrorMessage } from "@/components/ui/states";
import { isFormLevel, useFieldErrors } from "@/lib/useFieldErrors";
import { useAdminContext } from "./AdminLayout";
import { useCategories, useCreateCategory, useDeleteCategory, useUpdateCategory } from "./queries";

type Category = Schemas["MealCategory"];

export default function CategoriesPage() {
  const { t } = useTranslation();
  const { dormitoryId } = useAdminContext();
  const categories = useCategories(dormitoryId);
  const [dialog, setDialog] = useState<Category | "new" | null>(null);
  const count = categories.data?.data.length ?? 0;
  return (
    <>
      <PageTitle
        title={t("admin.categories.title")}
        actions={
          <Button variant="primary" icon={<Plus size={18} aria-hidden="true" />} onClick={() => setDialog("new")}>
            {t("admin.categories.add")}
          </Button>
        }
      >
        {t("admin.categories.title")}
      </PageTitle>
      <p className="mb-4 max-w-prose text-sm text-muted">{t("admin.categories.text")}</p>
      <QueryView
        query={categories}
        isEmpty={(d) => d.data.length === 0}
        empty={<EmptyState icon={<Tags size={32} />} title={t("admin.categories.empty")} text={t("admin.categories.emptyText")} />}
      >
        {(d) => (
          <Card as="section" className="p-0">
            <ul className="divide-y divide-line">
              {d.data.map((c) => (
                <li key={c.id} className="flex items-center gap-3 px-4 py-2">
                  <span className="tabular w-10 text-sm text-muted">{c.position}</span>
                  <span className="flex-1 font-medium">{c.name}</span>
                  <Button variant="ghost" className="px-3" aria-label={t("admin.categories.editNamed", { name: c.name })} onClick={() => setDialog(c)}>
                    <Pencil size={16} aria-hidden="true" />
                  </Button>
                </li>
              ))}
            </ul>
          </Card>
        )}
      </QueryView>
      <Dialog open={dialog !== null} onOpenChange={(o) => !o && setDialog(null)} title={dialog === "new" ? t("admin.categories.add") : t("admin.categories.edit")}>
        {dialog !== null && <CategoryForm dormitoryId={dormitoryId} category={dialog === "new" ? null : dialog} nextPosition={count} onDone={() => setDialog(null)} />}
      </Dialog>
    </>
  );
}

function CategoryForm({ dormitoryId, category, nextPosition, onDone }: { dormitoryId: string; category: Category | null; nextPosition: number; onDone: () => void }) {
  const { t } = useTranslation();
  const create = useCreateCategory(dormitoryId);
  const update = useUpdateCategory(dormitoryId);
  const remove = useDeleteCategory(dormitoryId);
  const mutation = category ? update : create;
  const message = useErrorMessage();
  const fieldError = useFieldErrors(mutation.error);
  const [name, setName] = useState(category?.name ?? "");
  const [position, setPosition] = useState(category?.position ?? nextPosition);

  const submit = (e: FormEvent) => {
    e.preventDefault();
    const body = { name: name.trim(), position };
    if (category) update.mutate({ categoryId: category.id, body }, { onSuccess: onDone });
    else create.mutate(body, { onSuccess: onDone });
  };

  return (
    <form onSubmit={submit} className="flex flex-col gap-4">
      <TextField label={t("admin.categories.name")} required maxLength={50} value={name} error={fieldError("name")} onChange={(e) => setName(e.target.value)} />
      <TextField
        label={t("admin.menus.position")}
        hint={t("admin.categories.positionHint")}
        type="number"
        min={0}
        max={1000}
        value={position}
        error={fieldError("position")}
        onChange={(e) => setPosition(Math.max(0, Math.min(1000, Number(e.target.value) || 0)))}
      />
      {(isFormLevel(mutation.error, ["name", "position"]) || remove.isError) && (
        <p role="alert" className="text-sm text-danger">
          {message(mutation.error ?? remove.error)}
        </p>
      )}
      <div className="flex flex-wrap justify-between gap-2">
        {category ? (
          <Button variant="danger" busy={remove.isPending} icon={<Trash2 size={16} aria-hidden="true" />} onClick={() => remove.mutate(category.id, { onSuccess: onDone })}>
            {t("action.delete")}
          </Button>
        ) : (
          <span />
        )}
        <Button type="submit" variant="primary" busy={mutation.isPending}>
          {t("action.save")}
        </Button>
      </div>
    </form>
  );
}
