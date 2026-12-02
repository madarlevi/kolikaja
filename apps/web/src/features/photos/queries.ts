// SPDX-License-Identifier: AGPL-3.0-only
// Copyright (C) 2026 madarlevi
//
// User photos (docs/DECISIONS.md T-71): list, upload, votes and reports.
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { api, unwrap, type Schemas } from "@/api/client";
import { uploadMealPhoto } from "@/api/upload";
import { menuKeys, type MealDetail } from "@/features/menus/queries";

export type Photo = Schemas["Photo"];
export type PhotoReview = Schemas["PhotoReview"];
export type VoteValue = Schemas["PhotoVoteValue"];
export type ReportReason = Schemas["ReportReason"];
export type ReportTarget = Schemas["ReportTargetType"];

export const photoKeys = {
  meal: (d: string, m: string) => ["dormitories", d, "meals", m, "photos"] as const,
};

export function useMealPhotos(dormitoryId: string, mealId: string) {
  return useQuery({
    queryKey: photoKeys.meal(dormitoryId, mealId),
    queryFn: () => unwrap(api.GET("/dormitories/{dormitoryId}/meals/{mealId}/photos", { params: { path: { dormitoryId, mealId }, query: { limit: 50 } } })),
  });
}

/** The review after the caller changed their vote (null removes it). */
export function applyVote(review: PhotoReview, value: VoteValue | null): PhotoReview {
  const was = review.my_vote;
  return {
    ...review,
    likes: review.likes - (was === "like" ? 1 : 0) + (value === "like" ? 1 : 0),
    dislikes: review.dislikes - (was === "dislike" ? 1 : 0) + (value === "dislike" ? 1 : 0),
    my_vote: value,
  };
}

type PageData = { data: Photo[]; next_cursor: string | null };

/** Votes (or removes the vote) with an optimistic update of the gallery and the cover (DESIGN §4.2 style). */
export function useVotePhoto(dormitoryId: string, mealId: string) {
  const qc = useQueryClient();
  const listKey = photoKeys.meal(dormitoryId, mealId);
  const mealKey = menuKeys.meal(dormitoryId, mealId);
  const patch = (photoId: string, fn: (r: PhotoReview) => PhotoReview) => {
    qc.setQueryData<PageData>(listKey, (p) => (p ? { ...p, data: p.data.map((x) => (x.id === photoId ? { ...x, review: fn(x.review) } : x)) } : p));
    qc.setQueryData<MealDetail>(mealKey, (m) => (m?.cover_photo?.id === photoId ? { ...m, cover_photo: { ...m.cover_photo, review: fn(m.cover_photo.review) } } : m));
  };
  return useMutation({
    mutationFn: async ({ photoId, value }: { photoId: string; value: VoteValue | null }): Promise<PhotoReview | null> => {
      const params = { path: { dormitoryId, photoId } };
      if (value === null) {
        await unwrap(api.DELETE("/dormitories/{dormitoryId}/photos/{photoId}/my-vote", { params }));
        return null;
      }
      return unwrap(api.PUT("/dormitories/{dormitoryId}/photos/{photoId}/my-vote", { params, body: { value } }));
    },
    onMutate: async ({ photoId, value }) => {
      await Promise.all([qc.cancelQueries({ queryKey: listKey }), qc.cancelQueries({ queryKey: mealKey })]);
      const previous = { list: qc.getQueryData<PageData>(listKey), meal: qc.getQueryData<MealDetail>(mealKey) };
      patch(photoId, (r) => applyVote(r, value));
      return previous;
    },
    onError: (_e, _v, ctx) => {
      if (ctx?.list) qc.setQueryData(listKey, ctx.list);
      if (ctx?.meal) qc.setQueryData(mealKey, ctx.meal);
    },
    onSuccess: (review, { photoId }) => {
      if (review) patch(photoId, () => review);
    },
    onSettled: () => Promise.all([qc.invalidateQueries({ queryKey: listKey }), qc.invalidateQueries({ queryKey: mealKey }), qc.invalidateQueries({ queryKey: menuKeys.menus(dormitoryId) })]),
  });
}

export function useUploadPhoto(dormitoryId: string, mealId: string) {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: ({ file, onProgress }: { file: File; onProgress?: (fraction: number) => void }) =>
      uploadMealPhoto(dormitoryId, mealId, file, onProgress ? { onProgress } : {}),
    onSuccess: () =>
      Promise.all([
        qc.invalidateQueries({ queryKey: photoKeys.meal(dormitoryId, mealId) }),
        qc.invalidateQueries({ queryKey: menuKeys.meal(dormitoryId, mealId) }),
        qc.invalidateQueries({ queryKey: menuKeys.menus(dormitoryId) }),
      ]),
  });
}

export function useCreateReport(dormitoryId: string) {
  return useMutation({
    mutationFn: (body: Schemas["CreateReportRequest"]) => unwrap(api.POST("/dormitories/{dormitoryId}/reports", { params: { path: { dormitoryId } }, body })),
  });
}

/** Pins a user photo, turns the cover off or hands it back to the community review (moderators). */
export function useSetMealCover(dormitoryId: string, mealId: string) {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (body: Schemas["SetMealCoverRequest"]) =>
      unwrap(api.PUT("/dormitories/{dormitoryId}/meals/{mealId}/cover", { params: { path: { dormitoryId, mealId } }, body })),
    onSuccess: (detail) => {
      qc.setQueryData<MealDetail>(menuKeys.meal(dormitoryId, mealId), detail);
      return Promise.all([qc.invalidateQueries({ queryKey: menuKeys.menus(dormitoryId) }), qc.invalidateQueries({ queryKey: photoKeys.meal(dormitoryId, mealId) })]);
    },
  });
}
