// SPDX-License-Identifier: AGPL-3.0-only
// Copyright (C) 2026 madarlevi
//
// "Not suitable / against the rules" report for any photo (user photo: target `photo`, internet photo:
// target `stock_photo` with the meal id) and the flag button that opens it.
import { Flag } from "lucide-react";
import { useId, useState, type FormEvent } from "react";
import { useTranslation } from "react-i18next";
import { Button, TextAreaField } from "@/components/ui/controls";
import { Dialog, useSnackbar } from "@/components/ui/overlay";
import { useErrorMessage } from "@/components/ui/states";
import { cn } from "@/lib/cn";
import { useCreateReport, type ReportReason, type ReportTarget } from "./queries";

const REPORT_TEXT: Partial<Record<ReportTarget, string>> = { stock_photo: "report.textStock", comment: "report.textComment" };
const REASONS: ReportReason[] = ["not_suitable", "inappropriate", "spam", "harassment", "hate_speech", "other"];

function ReportForm({ dormitoryId, targetType, targetId, onDone }: { dormitoryId: string; targetType: ReportTarget; targetId: string; onDone: () => void }) {
  const { t } = useTranslation();
  const name = useId();
  const report = useCreateReport(dormitoryId);
  const snackbar = useSnackbar();
  const message = useErrorMessage();
  const [reason, setReason] = useState<ReportReason>("not_suitable");
  const [details, setDetails] = useState("");

  const submit = (e: FormEvent) => {
    e.preventDefault();
    const text = details.trim();
    report.mutate(
      { target_type: targetType, target_id: targetId, reason, ...(text ? { details: text } : {}) },
      {
        onSuccess: () => {
          snackbar(t("report.sent"));
          onDone();
        },
      },
    );
  };

  return (
    <form onSubmit={submit} className="flex flex-col gap-4">
      <fieldset className="flex flex-col gap-1">
        <legend className="mb-1 text-sm font-medium">{t("report.reason")}</legend>
        {REASONS.map((r) => (
          <label key={r} className="flex min-h-11 items-center gap-3 rounded-control px-2 text-sm hover:bg-surface">
            <input type="radio" name={name} value={r} checked={reason === r} onChange={() => setReason(r)} className="size-5 accent-[var(--kk-accent)]" />
            {t(`report.reasons.${r}`)}
          </label>
        ))}
      </fieldset>
      <TextAreaField label={t("report.details")} hint={t("admin.optional")} maxLength={1000} value={details} onChange={(e) => setDetails(e.target.value)} />
      {report.isError && (
        <p role="alert" className="text-sm text-danger">
          {message(report.error)}
        </p>
      )}
      <div className="flex justify-end gap-2">
        <Button onClick={onDone}>{t("action.cancel")}</Button>
        <Button type="submit" variant="primary" busy={report.isPending}>
          {t("report.submit")}
        </Button>
      </div>
    </form>
  );
}

export function ReportDialog({
  dormitoryId,
  targetType,
  targetId,
  open,
  onOpenChange,
}: {
  dormitoryId: string;
  targetType: ReportTarget;
  targetId: string;
  open: boolean;
  onOpenChange: (open: boolean) => void;
}) {
  const { t } = useTranslation();
  return (
    <Dialog open={open} onOpenChange={onOpenChange} title={t(targetType === "comment" ? "report.titleComment" : "report.title")} description={t(REPORT_TEXT[targetType] ?? "report.text")}>
      <ReportForm dormitoryId={dormitoryId} targetType={targetType} targetId={targetId} onDone={() => onOpenChange(false)} />
    </Dialog>
  );
}

/** Flag button with its dialog. `overlay` places a round button on top of an image. */
export function ReportButton({
  dormitoryId,
  targetType,
  targetId,
  overlay = false,
  className,
}: {
  dormitoryId: string;
  targetType: ReportTarget;
  targetId: string;
  overlay?: boolean;
  className?: string;
}) {
  const { t } = useTranslation();
  const [open, setOpen] = useState(false);
  return (
    <>
      <button
        type="button"
        aria-label={t("report.button")}
        title={t("report.button")}
        onClick={() => setOpen(true)}
        className={cn(
          "inline-flex min-h-11 min-w-11 items-center justify-center gap-1.5 rounded-control text-xs transition-colors duration-150",
          overlay ? "rounded-full bg-black/60 text-white hover:bg-black/80" : "text-muted hover:bg-raised hover:text-fg",
          className,
        )}
      >
        <Flag size={16} aria-hidden="true" />
        {!overlay && <span>{t("report.button")}</span>}
      </button>
      {open && <ReportDialog dormitoryId={dormitoryId} targetType={targetType} targetId={targetId} open onOpenChange={setOpen} />}
    </>
  );
}
