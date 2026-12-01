// SPDX-License-Identifier: AGPL-3.0-only
// Copyright (C) 2026 madarlevi
//
// Like/dislike buttons for a user photo (T-71) and the review state chip. Clicking the active
// vote again removes it (deletePhotoVote). Own photos get no buttons (the caller decides).
import { ThumbsDown, ThumbsUp } from "lucide-react";
import { useTranslation } from "react-i18next";
import { Badge } from "@/components/ui/controls";
import { useSnackbar } from "@/components/ui/overlay";
import { useErrorMessage } from "@/components/ui/states";
import { cn } from "@/lib/cn";
import { useVotePhoto, type PhotoReview, type VoteValue } from "./queries";

export function ReviewChip({ review }: { review: PhotoReview }) {
  const { t } = useTranslation();
  return <Badge tone={review.state === "approved" ? "accent" : review.state === "declined" ? "danger" : "neutral"}>{t(`photos.state.${review.state}`)}</Badge>;
}

export function PhotoVote({
  dormitoryId,
  mealId,
  photoId,
  review,
  size = "normal",
  prompt = false,
}: {
  dormitoryId: string;
  mealId: string;
  photoId: string;
  review: PhotoReview;
  size?: "normal" | "small";
  /** Shows the "New photo - do you like it?" banner text (photo in its trial). */
  prompt?: boolean;
}) {
  const { t } = useTranslation();
  const vote = useVotePhoto(dormitoryId, mealId);
  const snackbar = useSnackbar();
  const message = useErrorMessage();
  const click = (value: VoteValue) =>
    vote.mutate({ photoId, value: review.my_vote === value ? null : value }, { onError: (e) => snackbar(message(e)) });
  const base = cn(
    "inline-flex min-h-11 items-center justify-center gap-1.5 rounded-control border border-line-strong font-semibold transition-colors duration-150 hover:bg-raised",
    size === "normal" ? "px-4 text-sm" : "px-3 text-xs",
  );
  const icon = size === "normal" ? 18 : 14;
  return (
    <div className={cn("flex flex-wrap items-center gap-2", prompt && "rounded-control bg-raised p-3")}>
      {prompt && <p className="mr-auto text-sm font-semibold">{t("photos.trialPrompt")}</p>}
      <div className="flex gap-2" role="group" aria-label={t("photos.voteGroup")}>
        <button
          type="button"
          aria-pressed={review.my_vote === "like"}
          aria-label={t("photos.like")}
          onClick={() => click("like")}
          className={cn(base, review.my_vote === "like" && "border-rating-5 bg-surface text-rating-5")}
        >
          <ThumbsUp size={icon} aria-hidden="true" />
          <span className="tabular">{review.likes}</span>
        </button>
        <button
          type="button"
          aria-pressed={review.my_vote === "dislike"}
          aria-label={t("photos.dislike")}
          onClick={() => click("dislike")}
          className={cn(base, review.my_vote === "dislike" && "border-rating-1 bg-surface text-rating-1")}
        >
          <ThumbsDown size={icon} aria-hidden="true" />
          <span className="tabular">{review.dislikes}</span>
        </button>
      </div>
    </div>
  );
}
