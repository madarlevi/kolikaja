// SPDX-License-Identifier: AGPL-3.0-only
// Copyright (C) 2026 madarlevi
import { useTranslation } from "react-i18next";
import { ApiError } from "@/api/client";

/** Maps 422 details of the error envelope to localized messages per field path. */
export function useFieldErrors(error: unknown) {
  const { t } = useTranslation();
  return (field: string): string | undefined => {
    if (!(error instanceof ApiError)) return undefined;
    const detail = error.field(field);
    return detail ? t(`validation.${detail.reason}`) : undefined;
  };
}

/** True when the error has no field details that the form shows next to its inputs. */
export function isFormLevel(error: unknown, fields: string[]): boolean {
  if (!error) return false;
  if (!(error instanceof ApiError)) return true;
  return !error.details.some((d) => fields.includes(d.field));
}
