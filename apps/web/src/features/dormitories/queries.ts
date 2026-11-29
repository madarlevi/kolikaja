// SPDX-License-Identifier: AGPL-3.0-only
// Copyright (C) 2026 madarlevi
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { api, unwrap, type Schemas } from "@/api/client";

export type Role = Schemas["DormitoryRole"];

export const dormKeys = {
  mine: ["me", "dormitories"] as const,
  all: ["dormitories"] as const,
  search: (q: string) => ["dormitories", "search", q] as const,
  one: (id: string) => ["dormitories", id] as const,
};

const rank: Record<Role, number> = { member: 1, moderator: 2, admin: 3 };

export function atLeast(role: Role | undefined | null, min: Role): boolean {
  return role ? rank[role] >= rank[min] : false;
}

export function useMyDormitories(enabled = true) {
  return useQuery({
    queryKey: dormKeys.mine,
    queryFn: () => unwrap(api.GET("/me/dormitories")),
    enabled,
  });
}

export function useDormitory(id: string) {
  return useQuery({
    queryKey: dormKeys.one(id),
    queryFn: () => unwrap(api.GET("/dormitories/{dormitoryId}", { params: { path: { dormitoryId: id } } })),
  });
}

export function useDormitorySearch(q: string) {
  return useQuery({
    queryKey: dormKeys.search(q),
    queryFn: () => unwrap(api.GET("/dormitories", { params: { query: { ...(q ? { q } : {}), limit: 30 } } })),
  });
}

function useInvalidateMemberships() {
  const qc = useQueryClient();
  return () => Promise.all([qc.invalidateQueries({ queryKey: dormKeys.mine }), qc.invalidateQueries({ queryKey: dormKeys.all })]);
}

export function useJoinDormitory() {
  const invalidate = useInvalidateMemberships();
  return useMutation({
    mutationFn: (id: string) => unwrap(api.POST("/dormitories/{dormitoryId}/join", { params: { path: { dormitoryId: id } } })),
    onSuccess: invalidate,
  });
}

export function useCreateDormitory() {
  const invalidate = useInvalidateMemberships();
  return useMutation({
    mutationFn: (body: Schemas["CreateDormitoryRequest"]) => unwrap(api.POST("/dormitories", { body })),
    onSuccess: invalidate,
  });
}

export function usePreviewInvitation() {
  return useMutation({
    mutationFn: (code: string) => unwrap(api.POST("/invitations/preview", { body: { code } })),
  });
}

export function useRedeemInvitation() {
  const invalidate = useInvalidateMemberships();
  return useMutation({
    mutationFn: (code: string) => unwrap(api.POST("/invitations/redeem", { body: { code } })),
    onSuccess: invalidate,
  });
}

export function useLeaveDormitory() {
  const invalidate = useInvalidateMemberships();
  return useMutation({
    mutationFn: (id: string) => unwrap(api.POST("/dormitories/{dormitoryId}/leave", { params: { path: { dormitoryId: id } } })),
    onSuccess: invalidate,
  });
}
