// SPDX-License-Identifier: AGPL-3.0-only
// Copyright (C) 2026 madarlevi
//
// Dormitory administration. The UI hides what a role cannot do, but every rule is enforced
// by the server (tenant isolation and roles, docs/api/authz-matrix.md).
import { useInfiniteQuery, useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { api, unwrap, type Schemas } from "@/api/client";
import { dormKeys } from "@/features/dormitories/queries";
import { menuKeys } from "@/features/menus/queries";

export const adminKeys = {
  range: (d: string, from: string, to: string) => ["dormitories", d, "menus", "range", from, to] as const,
  categories: (d: string) => ["dormitories", d, "meal-categories"] as const,
  members: (d: string) => ["dormitories", d, "members"] as const,
  memberList: (d: string, role: string, q: string) => ["dormitories", d, "members", role, q] as const,
  invitations: (d: string) => ["dormitories", d, "invitations"] as const,
  apiKeys: (d: string) => ["dormitories", d, "api-keys"] as const,
};

const dormPath = (dormitoryId: string) => ({ path: { dormitoryId } });

// ---- Settings ----

export function useUpdateDormitory(dormitoryId: string) {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (body: Schemas["UpdateDormitoryRequest"]) => unwrap(api.PATCH("/dormitories/{dormitoryId}", { params: dormPath(dormitoryId), body })),
    onSuccess: (d) => {
      qc.setQueryData(dormKeys.one(dormitoryId), d);
      void qc.invalidateQueries({ queryKey: dormKeys.mine });
    },
  });
}

export function useDeleteDormitory(dormitoryId: string) {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (confirmSlug: string) =>
      unwrap(api.DELETE("/dormitories/{dormitoryId}", { params: { path: { dormitoryId }, query: { confirm_slug: confirmSlug } } })),
    onSuccess: () => {
      qc.removeQueries({ queryKey: dormKeys.one(dormitoryId) });
      return qc.invalidateQueries({ queryKey: dormKeys.mine });
    },
  });
}

// ---- Menus ----

export function useMenuRange(dormitoryId: string, from: string, to: string) {
  return useQuery({
    queryKey: adminKeys.range(dormitoryId, from, to),
    queryFn: () =>
      unwrap(api.GET("/dormitories/{dormitoryId}/menus", { params: { path: { dormitoryId }, query: { from, to, include_drafts: true } } })),
    placeholderData: (prev) => prev,
  });
}

function useMenuMutation<V, R>(dormitoryId: string, fn: (v: V) => Promise<R>) {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: fn,
    onSuccess: () => Promise.all([qc.invalidateQueries({ queryKey: menuKeys.menus(dormitoryId) }), qc.invalidateQueries({ queryKey: ["dormitories", dormitoryId, "meals"] })]),
  });
}

export function useCreateMenu(dormitoryId: string) {
  return useMenuMutation(dormitoryId, (body: Schemas["CreateMenuRequest"]) =>
    unwrap(api.POST("/dormitories/{dormitoryId}/menus", { params: dormPath(dormitoryId), body })),
  );
}

export function useUpdateMenu(dormitoryId: string) {
  return useMenuMutation(dormitoryId, ({ menuId, body }: { menuId: string; body: Schemas["UpdateMenuRequest"] }) =>
    unwrap(api.PATCH("/dormitories/{dormitoryId}/menus/{menuId}", { params: { path: { dormitoryId, menuId } }, body })),
  );
}

export function useDeleteMenu(dormitoryId: string) {
  return useMenuMutation(dormitoryId, (menuId: string) =>
    unwrap(api.DELETE("/dormitories/{dormitoryId}/menus/{menuId}", { params: { path: { dormitoryId, menuId } } })),
  );
}

export function useCreateMeal(dormitoryId: string) {
  return useMenuMutation(dormitoryId, ({ menuId, body }: { menuId: string; body: Schemas["CreateMealRequest"] }) =>
    unwrap(api.POST("/dormitories/{dormitoryId}/menus/{menuId}/meals", { params: { path: { dormitoryId, menuId } }, body })),
  );
}

export function useUpdateMeal(dormitoryId: string) {
  return useMenuMutation(dormitoryId, ({ mealId, body }: { mealId: string; body: Schemas["UpdateMealRequest"] }) =>
    unwrap(api.PATCH("/dormitories/{dormitoryId}/meals/{mealId}", { params: { path: { dormitoryId, mealId } }, body })),
  );
}

export function useDeleteMeal(dormitoryId: string) {
  return useMenuMutation(dormitoryId, (mealId: string) =>
    unwrap(api.DELETE("/dormitories/{dormitoryId}/meals/{mealId}", { params: { path: { dormitoryId, mealId } } })),
  );
}

// ---- Categories ----

export function useCategories(dormitoryId: string) {
  return useQuery({
    queryKey: adminKeys.categories(dormitoryId),
    queryFn: () => unwrap(api.GET("/dormitories/{dormitoryId}/meal-categories", { params: dormPath(dormitoryId) })),
  });
}

function useCategoryMutation<V, R>(dormitoryId: string, fn: (v: V) => Promise<R>) {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: fn,
    onSuccess: () =>
      Promise.all([qc.invalidateQueries({ queryKey: adminKeys.categories(dormitoryId) }), qc.invalidateQueries({ queryKey: menuKeys.menus(dormitoryId) })]),
  });
}

export function useCreateCategory(dormitoryId: string) {
  return useCategoryMutation(dormitoryId, (body: Schemas["CreateMealCategoryRequest"]) =>
    unwrap(api.POST("/dormitories/{dormitoryId}/meal-categories", { params: dormPath(dormitoryId), body })),
  );
}

export function useUpdateCategory(dormitoryId: string) {
  return useCategoryMutation(dormitoryId, ({ categoryId, body }: { categoryId: string; body: Schemas["UpdateMealCategoryRequest"] }) =>
    unwrap(api.PATCH("/dormitories/{dormitoryId}/meal-categories/{categoryId}", { params: { path: { dormitoryId, categoryId } }, body })),
  );
}

export function useDeleteCategory(dormitoryId: string) {
  return useCategoryMutation(dormitoryId, (categoryId: string) =>
    unwrap(api.DELETE("/dormitories/{dormitoryId}/meal-categories/{categoryId}", { params: { path: { dormitoryId, categoryId } } })),
  );
}

// ---- Members ----

export function useMembers(dormitoryId: string, role: "" | Schemas["DormitoryRole"], q: string) {
  return useInfiniteQuery({
    queryKey: adminKeys.memberList(dormitoryId, role, q),
    queryFn: ({ pageParam }) =>
      unwrap(
        api.GET("/dormitories/{dormitoryId}/members", {
          params: { path: { dormitoryId }, query: { limit: 50, ...(role ? { role } : {}), ...(q ? { q } : {}), ...(pageParam ? { cursor: pageParam } : {}) } },
        }),
      ),
    initialPageParam: "",
    getNextPageParam: (last) => last.next_cursor ?? undefined,
  });
}

export function useUpdateMember(dormitoryId: string) {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: ({ userId, body }: { userId: string; body: Schemas["UpdateMemberRequest"] }) =>
      unwrap(api.PATCH("/dormitories/{dormitoryId}/members/{userId}", { params: { path: { dormitoryId, userId } }, body })),
    onSuccess: () => Promise.all([qc.invalidateQueries({ queryKey: adminKeys.members(dormitoryId) }), qc.invalidateQueries({ queryKey: adminKeys.apiKeys(dormitoryId) })]),
  });
}

export function useRemoveMember(dormitoryId: string) {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (userId: string) => unwrap(api.DELETE("/dormitories/{dormitoryId}/members/{userId}", { params: { path: { dormitoryId, userId } } })),
    onSuccess: () => qc.invalidateQueries({ queryKey: adminKeys.members(dormitoryId) }),
  });
}

// ---- Invitations ----

export function useInvitations(dormitoryId: string) {
  return useQuery({
    queryKey: adminKeys.invitations(dormitoryId),
    queryFn: () => unwrap(api.GET("/dormitories/{dormitoryId}/invitations", { params: { path: { dormitoryId }, query: { limit: 100 } } })),
  });
}

export function useCreateInvitation(dormitoryId: string) {
  const qc = useQueryClient();
  return useMutation({
    gcTime: 0, // the one-time code must not linger in the MutationCache
    mutationFn: (body: Schemas["CreateInvitationRequest"]) => unwrap(api.POST("/dormitories/{dormitoryId}/invitations", { params: dormPath(dormitoryId), body })),
    onSuccess: () => qc.invalidateQueries({ queryKey: adminKeys.invitations(dormitoryId) }),
  });
}

export function useRevokeInvitation(dormitoryId: string) {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (invitationId: string) =>
      unwrap(api.DELETE("/dormitories/{dormitoryId}/invitations/{invitationId}", { params: { path: { dormitoryId, invitationId } } })),
    onSuccess: () => qc.invalidateQueries({ queryKey: adminKeys.invitations(dormitoryId) }),
  });
}

// ---- API keys ----

export function useApiKeys(dormitoryId: string) {
  return useQuery({
    queryKey: adminKeys.apiKeys(dormitoryId),
    queryFn: () => unwrap(api.GET("/dormitories/{dormitoryId}/api-keys", { params: dormPath(dormitoryId) })),
  });
}

export function useCreateApiKey(dormitoryId: string) {
  const qc = useQueryClient();
  return useMutation({
    gcTime: 0, // the one-time key must not linger in the MutationCache
    mutationFn: (body: Schemas["CreateApiKeyRequest"]) => unwrap(api.POST("/dormitories/{dormitoryId}/api-keys", { params: dormPath(dormitoryId), body })),
    onSuccess: () => qc.invalidateQueries({ queryKey: adminKeys.apiKeys(dormitoryId) }),
  });
}

export function useRevokeApiKey(dormitoryId: string) {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (apiKeyId: string) => unwrap(api.DELETE("/dormitories/{dormitoryId}/api-keys/{apiKeyId}", { params: { path: { dormitoryId, apiKeyId } } })),
    onSuccess: () => qc.invalidateQueries({ queryKey: adminKeys.apiKeys(dormitoryId) }),
  });
}

// ---- Internet (stock) photos ----

export function useStockPhotoSearch(dormitoryId: string, q: string, source?: Schemas["StockPhotoSource"]) {
  return useQuery({
    queryKey: ["dormitories", dormitoryId, "stock-photos", "search", source ?? "", q] as const,
    queryFn: () =>
      unwrap(api.GET("/dormitories/{dormitoryId}/stock-photos/search", { params: { path: { dormitoryId }, query: { q, ...(source ? { source } : {}) } } })),
    enabled: q.trim() !== "",
    retry: false,
    staleTime: 5 * 60_000,
  });
}

export function useSetStockPhoto(dormitoryId: string) {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (body: Schemas["SetStockPhotoRequest"]) => unwrap(api.PUT("/dormitories/{dormitoryId}/stock-photos", { params: dormPath(dormitoryId), body })),
    onSuccess: () =>
      Promise.all([qc.invalidateQueries({ queryKey: menuKeys.menus(dormitoryId) }), qc.invalidateQueries({ queryKey: ["dormitories", dormitoryId, "meals"] })]),
  });
}
