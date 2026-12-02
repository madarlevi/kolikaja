// SPDX-License-Identifier: AGPL-3.0-only
// Copyright (C) 2026 madarlevi
//
// Moderation (T-71): queue of reports (open first) with a preview of the reported photo, and the active
// photo upload blocks that can be lifted.
import { Flag, ImageOff } from "lucide-react";
import { useState } from "react";
import { useTranslation } from "react-i18next";
import { Link } from "react-router";
import type { Schemas } from "@/api/client";
import { Badge, Button, Card } from "@/components/ui/controls";
import { useSnackbar } from "@/components/ui/overlay";
import { PageTitle, Section } from "@/components/ui/page";
import { EmptyState, ErrorState, LoadingState, useErrorMessage } from "@/components/ui/states";
import { StockAttribution, usableStockPhoto } from "@/features/menus/MealImage";
import { useMeal } from "@/features/menus/queries";
import { formatDateTime } from "@/lib/dates";
import { useAdminContext } from "./AdminLayout";
import { useReportedPhoto, useReports, useResolveReport, useRevokeSanction, useUploadBlocks, type Report } from "./moderationQueries";
import { StockPhotoDialog } from "./StockPhotoDialog";

function Thumb({ src, alt }: { src: string | null; alt: string }) {
  const [broken, setBroken] = useState(false);
  return (
    <div className="relative aspect-[4/3] w-28 shrink-0 overflow-hidden rounded-control bg-surface sm:w-36">
      {src && !broken ? (
        <img src={src} alt={alt} loading="lazy" decoding="async" referrerPolicy="no-referrer" onError={() => setBroken(true)} className="absolute inset-0 size-full object-cover" />
      ) : (
        <div className="absolute inset-0 flex items-center justify-center text-muted" aria-hidden="true">
          <ImageOff size={28} />
        </div>
      )}
    </div>
  );
}

function MealName({ dormitoryId, mealId, name }: { dormitoryId: string; mealId: string; name: string }) {
  return (
    <Link to={`/d/${dormitoryId}/meals/${mealId}`} className="font-semibold underline underline-offset-2">
      {name}
    </Link>
  );
}

/** Photo thumbnail, meal name and (for internet photos) the action to choose another photo. */
function Target({ report, dormitoryId, onChangeStock }: { report: Report; dormitoryId: string; onChangeStock: (dish: string) => void }) {
  const { t } = useTranslation();
  const isPhoto = report.target_type === "photo";
  const isStock = report.target_type === "stock_photo";
  const photo = useReportedPhoto(dormitoryId, isPhoto ? report.target_id : null);
  const mealId = isStock ? report.target_id : (photo.data?.meal_id ?? null);
  const meal = useMeal(dormitoryId, mealId ?? "");
  const enabledMeal = mealId !== null;
  const mealName = enabledMeal && meal.data ? meal.data.name : null;

  if (report.target_type === "comment") {
    return <blockquote className="min-w-0 text-sm italic">{report.content_snapshot ?? t("admin.reports.gone")}</blockquote>;
  }
  if (report.target_type === "user") {
    return <p className="text-sm">{t("admin.reports.userTarget", { name: report.subject_user?.display_name ?? t("user.deleted") })}</p>;
  }
  if (report.target_id === null || (isPhoto && photo.isError) || (isStock && meal.isError)) {
    return <p className="text-sm text-muted">{t("admin.reports.gone")}</p>;
  }
  const stock = isStock ? usableStockPhoto(meal.data?.stock_photo ?? null) : null;
  const src = isPhoto ? (photo.data?.urls?.thumb ?? null) : (stock?.thumb_url ?? null);
  return (
    <div className="flex min-w-0 gap-3">
      <Thumb src={src} alt={isStock ? t("admin.reports.stockAlt") : t("admin.reports.photoAlt")} />
      <div className="flex min-w-0 flex-col gap-1 text-sm">
        <Badge>{t(isStock ? "stockPhoto.badge.stock" : "stockPhoto.badge.user")}</Badge>
        {mealId && mealName && <MealName dormitoryId={dormitoryId} mealId={mealId} name={mealName} />}
        {stock && <StockAttribution photo={stock} compact />}
        {isStock && mealName && (
          <Button variant="secondary" className="self-start px-3 text-xs" onClick={() => onChangeStock(mealName)}>
            {t("admin.reports.changeStock")}
          </Button>
        )}
      </div>
    </div>
  );
}

function ReportItem({ report, dormitoryId }: { report: Report; dormitoryId: string }) {
  const { t, i18n } = useTranslation();
  const resolve = useResolveReport(dormitoryId);
  const snackbar = useSnackbar();
  const message = useErrorMessage();
  const [stockDish, setStockDish] = useState<string | null>(null);
  const act = (resolution: Schemas["ReportResolution"]) =>
    resolve.mutate({ reportId: report.id, resolution }, { onSuccess: () => snackbar(t(`admin.reports.done.${resolution}`, { defaultValue: t("admin.saved") })) });
  const canRemove = report.target_type !== "user";
  return (
    <li className="flex flex-col gap-3 px-4 py-4">
      <div className="flex flex-wrap items-center gap-2 text-sm">
        <Badge tone={report.status === "open" ? "danger" : "neutral"}>{t(`admin.reports.status.${report.status}`)}</Badge>
        <span className="font-semibold">{t(`report.reasons.${report.reason}`)}</span>
        <span className="text-muted">· {t(`admin.reports.target.${report.target_type}`)}</span>
        <span className="text-muted">· {formatDateTime(report.created_at, i18n.language)}</span>
      </div>
      <Target report={report} dormitoryId={dormitoryId} onChangeStock={setStockDish} />
      {report.details && <p className="text-sm">{report.details}</p>}
      <p className="text-xs text-muted">
        {t("admin.reports.reporter", { name: report.reporter.display_name ?? t("user.deleted") })}
        {report.subject_user && (
          <>
            {" · "}
            {t("admin.reports.subject", { name: report.subject_user.display_name ?? t("user.deleted") })}
          </>
        )}
      </p>
      {report.status === "resolved" && report.resolution && <p className="text-xs text-muted">{t(`admin.reports.resolution.${report.resolution}`)}</p>}
      {report.status === "open" && (
        <div className="flex flex-wrap gap-2">
          {canRemove && (
            <Button variant="danger" busy={resolve.isPending} onClick={() => act("content_removed")}>
              {t("admin.reports.remove")}
            </Button>
          )}
          <Button busy={resolve.isPending} onClick={() => act("dismissed")}>
            {t("admin.reports.keep")}
          </Button>
        </div>
      )}
      {resolve.isError && (
        <p role="alert" className="text-sm text-danger">
          {message(resolve.error)}
        </p>
      )}
      {stockDish !== null && <StockPhotoDialog key={stockDish} dormitoryId={dormitoryId} dishName={stockDish} open onOpenChange={(o) => !o && setStockDish(null)} />}
    </li>
  );
}

function ReportList({ status, dormitoryId }: { status: Schemas["ReportStatus"]; dormitoryId: string }) {
  const { t } = useTranslation();
  const query = useReports(dormitoryId, status);
  const all = query.data?.pages.flatMap((p) => p.data) ?? [];
  if (query.isPending) return <LoadingState />;
  if (query.isError) return <ErrorState error={query.error} onRetry={() => void query.refetch()} />;
  if (all.length === 0) {
    return <EmptyState icon={<Flag size={32} />} title={t(`admin.reports.empty.${status}`)} />;
  }
  return (
    <Card as="section" className="p-0">
      <ul className="divide-y divide-line">
        {all.map((r) => (
          <ReportItem key={r.id} report={r} dormitoryId={dormitoryId} />
        ))}
      </ul>
      {query.hasNextPage && (
        <div className="p-3 text-center">
          <Button busy={query.isFetchingNextPage} onClick={() => void query.fetchNextPage()}>
            {t("action.loadMore")}
          </Button>
        </div>
      )}
    </Card>
  );
}

function UploadBlocks({ dormitoryId }: { dormitoryId: string }) {
  const { t, i18n } = useTranslation();
  const blocks = useUploadBlocks(dormitoryId);
  const revoke = useRevokeSanction(dormitoryId);
  const snackbar = useSnackbar();
  const message = useErrorMessage();
  if (blocks.isPending) return <LoadingState />;
  if (blocks.isError) return <ErrorState error={blocks.error} onRetry={() => void blocks.refetch()} />;
  if (blocks.data.length === 0) return <p className="text-sm text-muted">{t("admin.sanctions.empty")}</p>;
  return (
    <Card as="section" className="p-0">
      <ul className="divide-y divide-line">
        {blocks.data.map((s) => (
          <li key={s.id} className="flex flex-wrap items-center gap-3 px-4 py-3">
            <div className="min-w-0 flex-1 text-sm">
              <p className="truncate font-medium">{s.user.display_name ?? t("user.deleted")}</p>
              <p className="text-xs text-muted">
                {s.ends_at ? t("admin.sanctions.until", { date: formatDateTime(s.ends_at, i18n.language) }) : t("admin.sanctions.indefinite")}
              </p>
            </div>
            <Button
              busy={revoke.isPending}
              onClick={() => revoke.mutate({ sanctionId: s.id, reason: t("admin.sanctions.revokeReason") }, { onSuccess: () => snackbar(t("admin.sanctions.lifted")), onError: (e) => snackbar(message(e)) })}
            >
              {t("admin.sanctions.lift")}
            </Button>
          </li>
        ))}
      </ul>
    </Card>
  );
}

export default function ReportsPage() {
  const { t } = useTranslation();
  const { dormitoryId } = useAdminContext();
  const [showResolved, setShowResolved] = useState(false);
  return (
    <>
      <PageTitle title={t("admin.reports.title")}>{t("admin.reports.title")}</PageTitle>
      <Section title={t("admin.reports.openTitle")}>
        <ReportList status="open" dormitoryId={dormitoryId} />
      </Section>
      <Section title={t("admin.sanctions.title")}>
        <p className="mb-3 text-sm text-muted">{t("admin.sanctions.text")}</p>
        <UploadBlocks dormitoryId={dormitoryId} />
      </Section>
      <Section
        title={t("admin.reports.resolvedTitle")}
        actions={
          <Button aria-expanded={showResolved} onClick={() => setShowResolved((v) => !v)}>
            {showResolved ? t("admin.reports.hideResolved") : t("admin.reports.showResolved")}
          </Button>
        }
      >
        {showResolved && <ReportList status="resolved" dormitoryId={dormitoryId} />}
      </Section>
    </>
  );
}
