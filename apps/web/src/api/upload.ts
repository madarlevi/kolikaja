// SPDX-License-Identifier: AGPL-3.0-only
// Copyright (C) 2026 madarlevi
//
// Photo upload (createPhotoUpload, multipart/form-data with the part `file`). openapi-fetch cannot
// report upload progress, so this small typed helper uses XMLHttpRequest. Cookies and the CSRF header
// work as in client.ts; one refresh-and-retry when the access cookie expired.
import { API_BASE, ApiError, csrfToken, refreshSession, type ErrorCode, type Schemas } from "./client";

function send(url: string, file: File, onProgress: ((fraction: number) => void) | undefined, signal: AbortSignal | undefined): Promise<{ status: number; body: unknown; requestId: string | null }> {
  return new Promise((resolve, reject) => {
    const xhr = new XMLHttpRequest();
    xhr.open("POST", url);
    xhr.withCredentials = true;
    xhr.responseType = "text";
    xhr.setRequestHeader("Accept", "application/json");
    const token = csrfToken();
    if (token) xhr.setRequestHeader("X-CSRF-Token", token);
    xhr.upload.onprogress = (e) => {
      if (e.lengthComputable && e.total > 0) onProgress?.(e.loaded / e.total);
    };
    xhr.onerror = () => reject(new ApiError(0, "network_error", "Network error", null));
    xhr.onabort = () => reject(new ApiError(0, "network_error", "Aborted", null));
    xhr.onload = () => {
      let body: unknown;
      try {
        body = xhr.responseText ? JSON.parse(xhr.responseText) : null;
      } catch {
        body = null;
      }
      resolve({ status: xhr.status, body, requestId: xhr.getResponseHeader("X-Request-ID") });
    };
    signal?.addEventListener("abort", () => xhr.abort(), { once: true });
    const form = new FormData();
    form.append("file", file);
    xhr.send(form);
  });
}

/** Uploads a meal photo and returns it (it starts in its trial). Throws ApiError. */
export async function uploadMealPhoto(
  dormitoryId: string,
  mealId: string,
  file: File,
  opts: { onProgress?: (fraction: number) => void; signal?: AbortSignal } = {},
): Promise<Schemas["Photo"]> {
  const url = `${window.location.origin}${API_BASE}/dormitories/${encodeURIComponent(dormitoryId)}/meals/${encodeURIComponent(mealId)}/photos`;
  let res = await send(url, file, opts.onProgress, opts.signal);
  if (res.status === 401 && (await refreshSession())) res = await send(url, file, opts.onProgress, opts.signal);
  if (res.status >= 200 && res.status < 300) return res.body as Schemas["Photo"];
  const envelope = (res.body as Schemas["Error"] | null)?.error;
  throw new ApiError(
    res.status,
    (envelope?.code as ErrorCode | undefined) ?? (res.status >= 500 ? "internal_error" : "bad_request"),
    envelope?.message ?? `HTTP ${res.status}`,
    envelope?.request_id ?? res.requestId,
    envelope?.details ?? [],
  );
}
