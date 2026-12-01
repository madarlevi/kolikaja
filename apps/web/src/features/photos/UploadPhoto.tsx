// SPDX-License-Identifier: AGPL-3.0-only
// Copyright (C) 2026 madarlevi
//
// "Upload photo": checks type and size in the browser (the server checks everything again, resizes and
// strips metadata), uploads with a progress bar and explains each failure.
import { Camera } from "lucide-react";
import { useRef, useState, type ChangeEvent } from "react";
import { useTranslation } from "react-i18next";
import { ApiError } from "@/api/client";
import { Button } from "@/components/ui/controls";
import { useSnackbar } from "@/components/ui/overlay";
import { useErrorMessage } from "@/components/ui/states";
import { useMeta } from "@/features/auth/queries";
import { useUploadPhoto } from "./queries";

const DEFAULT_TYPES = ["image/jpeg", "image/png", "image/webp"];
const DEFAULT_MAX = 10 * 1024 * 1024;
const UPLOAD_ERRORS = new Set(["photo_upload_blocked", "rating_closed", "payload_too_large", "unsupported_media_type", "image_rejected", "rate_limited", "feature_disabled"]);

export function UploadPhoto({ dormitoryId, mealId }: { dormitoryId: string; mealId: string }) {
  const { t } = useTranslation();
  const meta = useMeta();
  const input = useRef<HTMLInputElement>(null);
  const upload = useUploadPhoto(dormitoryId, mealId);
  const snackbar = useSnackbar();
  const generic = useErrorMessage();
  const [progress, setProgress] = useState<number | null>(null);
  const [problem, setProblem] = useState<string | null>(null);

  const limits = meta.data?.limits;
  const types = limits && limits.photo_content_types.length > 0 ? limits.photo_content_types : DEFAULT_TYPES;
  const maxBytes = limits && limits.photo_max_bytes > 1 ? limits.photo_max_bytes : DEFAULT_MAX;
  const mb = Math.round(maxBytes / (1024 * 1024));

  const describe = (e: unknown): string => {
    if (e instanceof ApiError && UPLOAD_ERRORS.has(e.code)) return t(`photos.upload.error.${e.code}`);
    return generic(e);
  };

  const onChange = (e: ChangeEvent<HTMLInputElement>) => {
    const file = e.target.files?.[0];
    e.target.value = "";
    if (!file) return;
    setProblem(null);
    if (!types.includes(file.type)) return setProblem(t("photos.upload.badType"));
    if (file.size > maxBytes) return setProblem(t("photos.upload.tooLarge", { mb }));
    setProgress(0);
    upload.mutate(
      { file, onProgress: setProgress },
      {
        onSuccess: () => snackbar(t("photos.upload.done")),
        onError: (err) => setProblem(describe(err)),
        onSettled: () => setProgress(null),
      },
    );
  };

  return (
    <div className="flex flex-col gap-2">
      <input
        ref={input}
        type="file"
        accept={types.join(",")}
        capture="environment"
        onChange={onChange}
        aria-label={t("photos.upload.button")}
        tabIndex={-1}
        aria-hidden="true"
        className="sr-only"
      />
      <div>
        <Button variant="primary" icon={<Camera size={18} aria-hidden="true" />} busy={upload.isPending} onClick={() => input.current?.click()}>
          {upload.isPending ? t("photos.upload.uploading") : t("photos.upload.button")}
        </Button>
      </div>
      {progress !== null && <progress value={Math.round(progress * 100)} max={100} aria-label={t("photos.upload.uploading")} className="h-2 w-full max-w-xs accent-[var(--kk-accent)]" />}
      <p className="text-xs text-muted">{t("photos.upload.hint", { mb })}</p>
      {problem && (
        <p role="alert" className="text-sm text-danger">
          {problem}
        </p>
      )}
    </div>
  );
}
