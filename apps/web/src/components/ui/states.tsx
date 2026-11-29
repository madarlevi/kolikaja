// SPDX-License-Identifier: AGPL-3.0-only
// Copyright (C) 2026 madarlevi
//
// The four data states every view implements (SPEC §7, DESIGN §4.4): loading (skeleton),
// empty (sentence and next action), error (retry and request ID), offline (banner).
import type { UseQueryResult } from "@tanstack/react-query";
import { AlertTriangle, Inbox, WifiOff } from "lucide-react";
import { useEffect, useState, type ReactNode } from "react";
import { useTranslation } from "react-i18next";
import { ApiError } from "@/api/client";
import { cn } from "@/lib/cn";
import { Button } from "./controls";

export function Skeleton({ className }: { className?: string }) {
  return <div aria-hidden="true" className={cn("animate-pulse rounded-control bg-raised", className)} />;
}

export function LoadingState({ children }: { children?: ReactNode }) {
  const { t } = useTranslation();
  return (
    <div role="status" aria-live="polite">
      <span className="sr-only">{t("state.loading")}</span>
      {children ?? (
        <div className="flex flex-col gap-3">
          <Skeleton className="h-6 w-1/3" />
          <Skeleton className="h-24 w-full" />
          <Skeleton className="h-24 w-full" />
        </div>
      )}
    </div>
  );
}

export function EmptyState({ title, text, action, icon }: { title: string; text?: string; action?: ReactNode; icon?: ReactNode }) {
  return (
    <div className="flex flex-col items-center gap-3 rounded-card bg-surface px-6 py-10 text-center">
      <span className="text-muted" aria-hidden="true">
        {icon ?? <Inbox size={32} />}
      </span>
      <p className="text-lg font-semibold">{title}</p>
      {text && <p className="max-w-prose text-sm text-muted">{text}</p>}
      {action}
    </div>
  );
}

/** Localized message for an API error code; unknown codes fall back to a generic text. */
export function useErrorMessage() {
  const { t, i18n } = useTranslation();
  return (error: unknown): string => {
    if (error instanceof ApiError) {
      const key = `error.${error.code}`;
      if (i18n.exists(key)) return t(key);
    }
    return t("error.generic");
  };
}

export function ErrorState({ error, onRetry }: { error: unknown; onRetry?: () => void }) {
  const { t } = useTranslation();
  const message = useErrorMessage()(error);
  const requestId = error instanceof ApiError ? error.requestId : null;
  return (
    <div role="alert" className="flex flex-col items-center gap-3 rounded-card bg-surface px-6 py-10 text-center">
      <AlertTriangle aria-hidden="true" className="text-danger" size={32} />
      <p className="font-semibold">{message}</p>
      {onRetry && (
        <Button onClick={onRetry} variant="secondary">
          {t("action.retry")}
        </Button>
      )}
      {requestId && (
        <p className="text-xs text-muted">
          {t("state.requestId")}: <span className="font-mono">{requestId}</span>
        </p>
      )}
    </div>
  );
}

/** Renders a query's loading, error, empty or data state. */
export function QueryView<T>({
  query,
  loading,
  empty,
  isEmpty,
  children,
}: {
  query: UseQueryResult<T>;
  loading?: ReactNode;
  empty?: ReactNode;
  isEmpty?: (data: T) => boolean;
  children: (data: T) => ReactNode;
}) {
  if (query.isPending) return <LoadingState>{loading}</LoadingState>;
  if (query.isError && query.data === undefined) return <ErrorState error={query.error} onRetry={() => void query.refetch()} />;
  const data = query.data as T;
  if (empty && isEmpty?.(data)) return <>{empty}</>;
  return <>{children(data)}</>;
}

export function useOnline(): boolean {
  const [online, setOnline] = useState(() => navigator.onLine);
  useEffect(() => {
    const on = () => setOnline(true);
    const off = () => setOnline(false);
    window.addEventListener("online", on);
    window.addEventListener("offline", off);
    return () => {
      window.removeEventListener("online", on);
      window.removeEventListener("offline", off);
    };
  }, []);
  return online;
}

export function OfflineBanner() {
  const { t } = useTranslation();
  const online = useOnline();
  if (online) return null;
  return (
    <div role="status" className="flex items-center gap-2 bg-raised px-4 py-2 text-sm">
      <WifiOff size={16} aria-hidden="true" />
      {t("state.offline")}
    </div>
  );
}
