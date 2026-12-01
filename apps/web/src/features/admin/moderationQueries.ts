// SPDX-License-Identifier: AGPL-3.0-only
// Copyright (C) 2026 madarlevi
//
// Report queue and sanctions of a dormitory (moderators and administrators; the server checks the role).
import { useInfiniteQuery, useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { api, unwrap, type Schemas } from "@/api/client";

export type Report = Schemas["Report"];
export type Sanction = Schemas["Sanction"];

export const moderationKeys = {
  reports: (d: string) => ["dormitories", d, "reports"] as const,
  reportList: (d: string, status: Schemas["ReportStatus"]) => ["dormitories", d, "reports", status] as const,
  photo: (d: string, p: string) => ["dormitories", d, "photos", p] as const,
  sanctions: (d: string) => ["dormitories", d, "sanctions"] as const,
};

export function useReports(dormitoryId: string, status: Schemas["ReportStatus"], enabled = true) {
  return useInfiniteQuery({
    queryKey: moderationKeys.reportList(dormitoryId, status),
    queryFn: ({ pageParam }) =>
      unwrap(api.GET("/dormitories/{dormitoryId}/reports", { params: { path: { dormitoryId }, query: { status, limit: 30, ...(pageParam ? { cursor: pageParam } : {}) } } })),
    initialPageParam: "",
    getNextPageParam: (last) => last.next_cursor ?? undefined,
    enabled,
  });
}

export function useResolveReport(dormitoryId: string) {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: ({ reportId, resolution }: { reportId: string; resolution: Schemas["ReportResolution"] }) =>
      unwrap(api.POST("/dormitories/{dormitoryId}/reports/{reportId}/resolve", { params: { path: { dormitoryId, reportId } }, body: { resolution } })),
    onSuccess: () =>
      Promise.all([qc.invalidateQueries({ queryKey: moderationKeys.reports(dormitoryId) }), qc.invalidateQueries({ queryKey: ["dormitories", dormitoryId, "meals"] }), qc.invalidateQueries({ queryKey: ["dormitories", dormitoryId, "menus"] })]),
  });
}

export function useReportedPhoto(dormitoryId: string, photoId: string | null) {
  return useQuery({
    queryKey: moderationKeys.photo(dormitoryId, photoId ?? ""),
    queryFn: () => unwrap(api.GET("/dormitories/{dormitoryId}/photos/{photoId}", { params: { path: { dormitoryId, photoId: photoId ?? "" } } })),
    enabled: photoId !== null,
    retry: false,
  });
}

export function useUploadBlocks(dormitoryId: string) {
  return useQuery({
    queryKey: moderationKeys.sanctions(dormitoryId),
    queryFn: () => unwrap(api.GET("/dormitories/{dormitoryId}/sanctions", { params: { path: { dormitoryId }, query: { active_only: true, limit: 100 } } })),
    select: (page) => page.data.filter((s) => s.kind === "photo_upload_block" && s.active),
  });
}

export function useRevokeSanction(dormitoryId: string) {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: ({ sanctionId, reason }: { sanctionId: string; reason: string }) =>
      unwrap(api.POST("/dormitories/{dormitoryId}/sanctions/{sanctionId}/revoke", { params: { path: { dormitoryId, sanctionId } }, body: { reason } })),
    onSuccess: () => qc.invalidateQueries({ queryKey: moderationKeys.sanctions(dormitoryId) }),
  });
}
