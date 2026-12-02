// SPDX-License-Identifier: AGPL-3.0-only
// Copyright (C) 2026 madarlevi
//
// "Which meals should we show?": per dormitory, the meal periods the member wants on the menu pages.
// Stored on the server (hidden_meal_periods), filtered by the clients.
import { useEffect, useState, type FormEvent } from "react";
import { useTranslation } from "react-i18next";
import { useLocation } from "react-router";
import type { Schemas } from "@/api/client";
import { Button, Card, CheckboxField } from "@/components/ui/controls";
import { useSnackbar } from "@/components/ui/overlay";
import { Section } from "@/components/ui/page";
import { LoadingState, useErrorMessage } from "@/components/ui/states";
import { MEAL_PERIODS, usePreferences, useUpdatePreferences, type MealPeriod } from "@/features/menus/preferences";

function DormitoryPreferences({ membership: m }: { membership: Schemas["Membership"] }) {
  const { t } = useTranslation();
  const prefs = usePreferences(m.dormitory.id);
  return (
    <Card as="li" className="flex flex-col gap-3">
      <p className="font-semibold">{m.dormitory.name}</p>
      {prefs.isPending ? (
        <LoadingState />
      ) : prefs.isError ? (
        <p role="alert" className="text-sm text-danger">
          {t("preferences.loadError")}
        </p>
      ) : (
        <PreferencesForm dormitoryId={m.dormitory.id} name={m.dormitory.name} hidden={prefs.data.hidden_meal_periods} />
      )}
    </Card>
  );
}

function PreferencesForm({ dormitoryId, name, hidden }: { dormitoryId: string; name: string; hidden: MealPeriod[] }) {
  const { t } = useTranslation();
  const update = useUpdatePreferences(dormitoryId);
  const snackbar = useSnackbar();
  const message = useErrorMessage();
  const [shown, setShown] = useState<MealPeriod[]>(() => MEAL_PERIODS.filter((p) => !hidden.includes(p)));

  const toggle = (period: MealPeriod, on: boolean) => setShown(on ? MEAL_PERIODS.filter((p) => p === period || shown.includes(p)) : shown.filter((p) => p !== period));

  const submit = (e: FormEvent) => {
    e.preventDefault();
    update.mutate({ hidden_meal_periods: MEAL_PERIODS.filter((p) => !shown.includes(p)) }, { onSuccess: () => snackbar(t("preferences.saved")) });
  };

  return (
    <form onSubmit={submit} className="flex flex-col gap-3">
      <fieldset className="flex flex-col gap-2">
        <legend className="sr-only">{`${t("preferences.title")} ${name}`}</legend>
        {MEAL_PERIODS.map((p) => (
          <CheckboxField key={p} label={t(`menu.period.${p}`)} checked={shown.includes(p)} onChange={(e) => toggle(p, e.target.checked)} />
        ))}
      </fieldset>
      {update.isError && (
        <p role="alert" className="text-sm text-danger">
          {message(update.error)}
        </p>
      )}
      <div>
        <Button type="submit" variant="primary" busy={update.isPending} aria-label={`${t("action.save")}: ${name}`}>
          {t("action.save")}
        </Button>
      </div>
    </form>
  );
}

export function PreferencesSection({ memberships }: { memberships: Schemas["Membership"][] }) {
  const { t } = useTranslation();
  const { hash } = useLocation();
  useEffect(() => {
    const anchor = hash.replace(/^#/, "");
    if (anchor) document.getElementById(anchor)?.scrollIntoView({ block: "start" });
  }, [hash, memberships.length]);
  if (memberships.length === 0) return null;
  return (
    <div id="preferences">
      <Section title={t("preferences.title")}>
        <p className="mb-3 text-sm text-muted">{t("preferences.text")}</p>
        <ul className="grid gap-3 sm:grid-cols-2">
          {memberships.map((m) => (
            <DormitoryPreferences key={m.dormitory.id} membership={m} />
          ))}
        </ul>
      </Section>
    </div>
  );
}
