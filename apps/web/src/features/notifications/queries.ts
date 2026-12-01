// SPDX-License-Identifier: AGPL-3.0-only
// Copyright (C) 2026 madarlevi
import { useInfiniteQuery, useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { api, unwrap, type Schemas } from "@/api/client";

export type Notification = Schemas["Notification"];

export const notificationKeys = {
  all: ["me", "notifications"] as const,
  list: ["me", "notifications", "list"] as const,
  unread: ["me", "notifications", "unread-count"] as const,
};

/** Unread badge: polled every 60 s while the tab is visible (TanStack pauses the interval in background tabs). */
export function useUnreadCount() {
  return useQuery({
    queryKey: notificationKeys.unread,
    queryFn: () => unwrap(api.GET("/me/notifications/unread-count")),
    refetchInterval: 60_000,
    refetchIntervalInBackground: false,
  });
}

export function useNotifications() {
  return useInfiniteQuery({
    queryKey: notificationKeys.list,
    queryFn: ({ pageParam }) => unwrap(api.GET("/me/notifications", { params: { query: { limit: 30, ...(pageParam ? { cursor: pageParam } : {}) } } })),
    initialPageParam: "",
    getNextPageParam: (last) => last.next_cursor ?? undefined,
  });
}

export function useMarkRead() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (id: string) => unwrap(api.POST("/me/notifications/{notificationId}/read", { params: { path: { notificationId: id } } })),
    onSettled: () => qc.invalidateQueries({ queryKey: notificationKeys.all }),
  });
}

export function useMarkAllRead() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: () => unwrap(api.POST("/me/notifications/read-all")),
    onSettled: () => qc.invalidateQueries({ queryKey: notificationKeys.all }),
  });
}
