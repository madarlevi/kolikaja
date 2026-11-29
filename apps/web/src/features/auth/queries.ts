// SPDX-License-Identifier: AGPL-3.0-only
// Copyright (C) 2026 madarlevi
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { api, ApiError, unwrap, type Schemas } from "@/api/client";

export const authKeys = {
  me: ["me"] as const,
  meta: ["meta"] as const,
};

/** The signed-in user, or null when there is no (refreshable) session. */
export function useMe() {
  return useQuery({
    queryKey: authKeys.me,
    queryFn: async (): Promise<Schemas["CurrentUser"] | null> => {
      try {
        return await unwrap(api.GET("/me"));
      } catch (e) {
        if (e instanceof ApiError && e.status === 401) return null;
        throw e;
      }
    },
    staleTime: 60_000,
    retry: (count, e) => !(e instanceof ApiError && e.status < 500) && count < 2,
  });
}

export function useMeta() {
  return useQuery({
    queryKey: authKeys.meta,
    queryFn: () => unwrap(api.GET("/meta")),
    staleTime: 10 * 60_000,
  });
}

export function useLogin() {
  const qc = useQueryClient();
  return useMutation({
    gcTime: 0,
    mutationFn: (body: Schemas["LoginRequest"]) => unwrap(api.POST("/auth/web/login", { body })),
    onSuccess: (session) => {
      qc.removeQueries({ predicate: (q) => q.queryKey[0] !== "meta" });
      qc.setQueryData(authKeys.me, session.user);
    },
  });
}

export function useRegister() {
  return useMutation({
    gcTime: 0,
    mutationFn: (body: Schemas["RegisterRequest"]) => unwrap(api.POST("/auth/register", { body })),
  });
}

export function useCompleteSetup() {
  return useMutation({
    gcTime: 0,
    mutationFn: (body: Schemas["RegisterRequest"]) => unwrap(api.POST("/auth/setup", { body })),
  });
}

/** Marks the first-run setup as done in the cache right away and refetches the real value. */
export function useSetupDone() {
  const qc = useQueryClient();
  return () => {
    qc.setQueryData(authKeys.meta, (old: Schemas["InstanceMeta"] | undefined) => (old ? { ...old, setup_required: false } : old));
    void qc.invalidateQueries({ queryKey: authKeys.meta });
  };
}

export function useLogout() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: () => unwrap(api.POST("/auth/logout")),
    onSettled: () => {
      qc.clear();
      qc.setQueryData(authKeys.me, null);
    },
  });
}

/** Only same-app paths are accepted as a return URL (no open redirect). */
export function safeNext(next: string | null): string {
  if (!next || !next.startsWith("/") || next.startsWith("//") || next.startsWith("/\\")) return "/";
  try {
    const url = new URL(next, window.location.origin);
    if (url.origin !== window.location.origin) return "/";
    return `${url.pathname}${url.search}${url.hash}`;
  } catch {
    return "/";
  }
}
