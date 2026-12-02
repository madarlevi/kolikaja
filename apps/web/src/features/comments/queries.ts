// SPDX-License-Identifier: AGPL-3.0-only
// Copyright (C) 2026 madarlevi
//
// Meal comments: newest first, cursor pages, create / edit (own, 15 minutes) / delete.
import { useInfiniteQuery, useMutation, useQueryClient } from "@tanstack/react-query";
import { api, unwrap, type Schemas } from "@/api/client";
import { menuKeys } from "@/features/menus/queries";

export type Comment = Schemas["Comment"];

export const commentKeys = {
  meal: (d: string, m: string) => ["dormitories", d, "meals", m, "comments"] as const,
};

export function useComments(dormitoryId: string, mealId: string, enabled: boolean) {
  return useInfiniteQuery({
    enabled,
    queryKey: commentKeys.meal(dormitoryId, mealId),
    initialPageParam: undefined as string | undefined,
    queryFn: ({ pageParam }) =>
      unwrap(
        api.GET("/dormitories/{dormitoryId}/meals/{mealId}/comments", {
          params: { path: { dormitoryId, mealId }, query: { limit: 20, ...(pageParam ? { cursor: pageParam } : {}) } },
        }),
      ),
    getNextPageParam: (last) => last.next_cursor ?? undefined,
  });
}

/** Refreshes the list and the counters shown on the meal page and the cards. */
function useRefresh(dormitoryId: string, mealId: string) {
  const qc = useQueryClient();
  return () =>
    Promise.all([
      qc.invalidateQueries({ queryKey: commentKeys.meal(dormitoryId, mealId) }),
      qc.invalidateQueries({ queryKey: menuKeys.meal(dormitoryId, mealId), exact: true }),
      qc.invalidateQueries({ queryKey: menuKeys.menus(dormitoryId) }),
    ]);
}

export function useCreateComment(dormitoryId: string, mealId: string) {
  const refresh = useRefresh(dormitoryId, mealId);
  return useMutation({
    mutationFn: (body: string) => unwrap(api.POST("/dormitories/{dormitoryId}/meals/{mealId}/comments", { params: { path: { dormitoryId, mealId } }, body: { body } })),
    onSuccess: refresh,
  });
}

export function useUpdateComment(dormitoryId: string, mealId: string) {
  const refresh = useRefresh(dormitoryId, mealId);
  return useMutation({
    mutationFn: ({ commentId, body }: { commentId: string; body: string }) =>
      unwrap(api.PATCH("/dormitories/{dormitoryId}/comments/{commentId}", { params: { path: { dormitoryId, commentId } }, body: { body } })),
    onSettled: refresh,
  });
}

export function useDeleteComment(dormitoryId: string, mealId: string) {
  const refresh = useRefresh(dormitoryId, mealId);
  return useMutation({
    mutationFn: (commentId: string) => unwrap(api.DELETE("/dormitories/{dormitoryId}/comments/{commentId}", { params: { path: { dormitoryId, commentId } } })),
    onSuccess: refresh,
  });
}
