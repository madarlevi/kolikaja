// SPDX-License-Identifier: AGPL-3.0-only
// Copyright (C) 2026 madarlevi
//
// Per-member, per-dormitory display preferences (docs/DECISIONS.md T-73). The server stores them;
// the menu pages filter with them (the server does not).
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { api, unwrap, type Schemas } from "@/api/client";

export type MealPeriod = Schemas["MealPeriod"];
export const MEAL_PERIODS: MealPeriod[] = ["breakfast", "lunch", "dinner", "all_day"];

export const preferenceKeys = {
  one: (d: string) => ["preferences", d] as const,
};

export function usePreferences(dormitoryId: string) {
  return useQuery({
    queryKey: preferenceKeys.one(dormitoryId),
    queryFn: () => unwrap(api.GET("/me/dormitories/{dormitoryId}/preferences", { params: { path: { dormitoryId } } })),
  });
}

export function useUpdatePreferences(dormitoryId: string) {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (body: Schemas["MemberPreferences"]) => unwrap(api.PUT("/me/dormitories/{dormitoryId}/preferences", { params: { path: { dormitoryId } }, body })),
    onSuccess: (saved) => qc.setQueryData(preferenceKeys.one(dormitoryId), saved),
  });
}

/** Splits menus into the ones to show and the number hidden by the member's preferences (all shown while loading). */
export function usePeriodFilter(dormitoryId: string) {
  const prefs = usePreferences(dormitoryId);
  const hidden = prefs.data?.hidden_meal_periods ?? [];
  return <M extends { meal_period: MealPeriod }>(menus: M[]): { visible: M[]; hiddenCount: number } => {
    const visible = menus.filter((m) => !hidden.includes(m.meal_period));
    return { visible, hiddenCount: menus.length - visible.length };
  };
}
