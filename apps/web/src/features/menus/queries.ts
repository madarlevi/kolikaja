// SPDX-License-Identifier: AGPL-3.0-only
// Copyright (C) 2026 madarlevi
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { api, unwrap, type Schemas } from "@/api/client";

export type MealDetail = Schemas["MealDetail"];
export type RatingValue = 1 | 2 | 3 | 4 | 5;
export type Recommendation = Schemas["RecommendationValue"];

export const menuKeys = {
  menus: (d: string) => ["dormitories", d, "menus"] as const,
  today: (d: string) => ["dormitories", d, "menus", "today"] as const,
  week: (d: string, date: string) => ["dormitories", d, "menus", "week", date] as const,
  meal: (d: string, m: string) => ["dormitories", d, "meals", m] as const,
};

export function useToday(dormitoryId: string) {
  return useQuery({
    queryKey: menuKeys.today(dormitoryId),
    queryFn: () => unwrap(api.GET("/dormitories/{dormitoryId}/menus/today", { params: { path: { dormitoryId } } })),
  });
}

export function useWeek(dormitoryId: string, date: string) {
  return useQuery({
    queryKey: menuKeys.week(dormitoryId, date),
    queryFn: () =>
      unwrap(api.GET("/dormitories/{dormitoryId}/menus/week", { params: { path: { dormitoryId }, query: date ? { date } : {} } })),
    placeholderData: (prev) => prev,
  });
}

export function useMeal(dormitoryId: string, mealId: string, enabled = true) {
  return useQuery({
    enabled: enabled && mealId !== "",
    queryKey: menuKeys.meal(dormitoryId, mealId),
    queryFn: () => unwrap(api.GET("/dormitories/{dormitoryId}/meals/{mealId}", { params: { path: { dormitoryId, mealId } } })),
  });
}

type RatingVars = { value: RatingValue | null };

/** Saves or removes the caller's rating with an optimistic update and rollback (DESIGN §4.2). */
export function useRateMeal(dormitoryId: string, mealId: string) {
  const qc = useQueryClient();
  const key = menuKeys.meal(dormitoryId, mealId);
  const path = { path: { dormitoryId, mealId } };
  return useMutation({
    mutationFn: async ({ value }: RatingVars) => {
      if (value === null) {
        await unwrap(api.DELETE("/dormitories/{dormitoryId}/meals/{mealId}/my-rating", { params: path }));
        return null;
      }
      return unwrap(api.PUT("/dormitories/{dormitoryId}/meals/{mealId}/my-rating", { params: path, body: { value } }));
    },
    onMutate: async ({ value }) => {
      await qc.cancelQueries({ queryKey: key });
      const previous = qc.getQueryData<MealDetail>(key);
      if (previous) qc.setQueryData<MealDetail>(key, { ...previous, my_rating: value });
      return { previous };
    },
    onError: (_e, _v, ctx) => {
      if (ctx?.previous) qc.setQueryData(key, ctx.previous);
    },
    onSuccess: (result) => {
      if (result) qc.setQueryData<MealDetail>(key, (m) => (m ? { ...m, my_rating: result.rating.value, stats: result.stats } : m));
    },
    onSettled: () => Promise.all([qc.invalidateQueries({ queryKey: key }), qc.invalidateQueries({ queryKey: menuKeys.menus(dormitoryId) })]),
  });
}

export function useRecommendMeal(dormitoryId: string, mealId: string) {
  const qc = useQueryClient();
  const key = menuKeys.meal(dormitoryId, mealId);
  const path = { path: { dormitoryId, mealId } };
  return useMutation({
    mutationFn: async (value: Recommendation | null) => {
      if (value === null) {
        await unwrap(api.DELETE("/dormitories/{dormitoryId}/meals/{mealId}/my-recommendation", { params: path }));
        return null;
      }
      return unwrap(api.PUT("/dormitories/{dormitoryId}/meals/{mealId}/my-recommendation", { params: path, body: { value } }));
    },
    onMutate: async (value) => {
      await qc.cancelQueries({ queryKey: key });
      const previous = qc.getQueryData<MealDetail>(key);
      if (previous) qc.setQueryData<MealDetail>(key, { ...previous, my_recommendation: value });
      return { previous };
    },
    onError: (_e, _v, ctx) => {
      if (ctx?.previous) qc.setQueryData(key, ctx.previous);
    },
    onSettled: () => Promise.all([qc.invalidateQueries({ queryKey: key }), qc.invalidateQueries({ queryKey: menuKeys.menus(dormitoryId) })]),
  });
}
