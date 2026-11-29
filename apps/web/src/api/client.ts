// SPDX-License-Identifier: AGPL-3.0-only
// Copyright (C) 2026 madarlevi
//
// The only place that talks HTTP to /api/v1 (apps/web/CLAUDE.md). Authentication uses the
// HttpOnly cookies set by the server; JavaScript never sees a token. The readable CSRF cookie
// is echoed in X-CSRF-Token on state-changing requests (docs/ARCHITECTURE.md §4.4).
import createClient from "openapi-fetch";
import type { components, paths } from "./schema";

export type Schemas = components["schemas"];
export type ErrorCode = Schemas["ErrorCode"];
export type ErrorDetail = Schemas["ErrorDetail"];

export const API_BASE = "/api/v1";
const REFRESH_PATH = `${API_BASE}/auth/web/refresh`;
const NO_REFRESH = [`${API_BASE}/auth/web/login`, REFRESH_PATH, `${API_BASE}/auth/logout`, `${API_BASE}/auth/register`];

/** ApiError carries the error envelope of the API (never stack traces or SQL). */
export class ApiError extends Error {
  readonly status: number;
  readonly code: ErrorCode | "network_error";
  readonly requestId: string | null;
  readonly details: ErrorDetail[];

  constructor(status: number, code: ErrorCode | "network_error", message: string, requestId: string | null, details: ErrorDetail[] = []) {
    super(message);
    this.name = "ApiError";
    this.status = status;
    this.code = code;
    this.requestId = requestId;
    this.details = details;
  }

  /** The first detail for a field path such as `name` or `menus[0].meals[1].name`. */
  field(path: string): ErrorDetail | undefined {
    return this.details.find((d) => d.field === path);
  }
}

/** Reads the CSRF cookie (`__Host-kk_csrf` on HTTPS, `kk_csrf` on plain HTTP). */
export function csrfToken(): string | null {
  let plain: string | null = null;
  for (const part of document.cookie.split(";")) {
    const [rawName, ...rest] = part.trim().split("=");
    // The __Host- prefixed cookie cannot be planted by a sibling subdomain, so it always wins.
    if (rawName === "__Host-kk_csrf") return decodeURIComponent(rest.join("="));
    if (rawName === "kk_csrf") plain = decodeURIComponent(rest.join("="));
  }
  return plain;
}

const UNSAFE = new Set(["POST", "PUT", "PATCH", "DELETE"]);

function withCsrf(request: Request): Request {
  if (!UNSAFE.has(request.method)) return request;
  const token = csrfToken();
  if (!token) return request;
  const headers = new Headers(request.headers);
  headers.set("X-CSRF-Token", token);
  return new Request(request, { headers });
}

let refreshing: Promise<boolean> | null = null;
let onSessionLost: () => void = () => {};

/** Called once a refresh failed: the app clears its user state and shows the login page. */
export function setSessionLostHandler(handler: () => void): void {
  onSessionLost = handler;
}

/** Rotates the session cookies. Concurrent callers share one request. */
export function refreshSession(): Promise<boolean> {
  refreshing ??= (async () => {
    try {
      const res = await fetch(withCsrf(new Request(`${window.location.origin}${REFRESH_PATH}`, { method: "POST", credentials: "same-origin" })));
      return res.ok;
    } catch {
      return false;
    } finally {
      // Callers that are already waiting hold the promise; later 401s start a new refresh.
      refreshing = null;
    }
  })();
  return refreshing;
}

/** fetch with CSRF header and one refresh-and-retry when the access cookie expired. */
async function apiFetch(input: Request): Promise<Response> {
  const retry = input.clone();
  const res = await fetch(withCsrf(input));
  const path = new URL(input.url).pathname;
  if (res.status !== 401 || NO_REFRESH.includes(path)) return res;
  if (await refreshSession()) {
    return fetch(withCsrf(retry));
  }
  onSessionLost();
  return res;
}

export const api = createClient<paths>({
  // Absolute same-origin URL (the web app and the API share one origin, docs/DECISIONS.md T-54).
  baseUrl: `${window.location.origin}${API_BASE}`,
  credentials: "same-origin",
  fetch: apiFetch,
});

type FetchResult<T> = { data?: T; error?: unknown; response: Response };

/** Unwraps an openapi-fetch result: returns data or throws ApiError. */
export async function unwrap<T>(promise: Promise<FetchResult<T>>): Promise<T> {
  let result: FetchResult<T>;
  try {
    result = await promise;
  } catch {
    throw new ApiError(0, "network_error", "Network error", null);
  }
  const { data, error, response } = result;
  if (response.ok) {
    return data as T;
  }
  const envelope = (error as Schemas["Error"] | undefined)?.error;
  throw new ApiError(
    response.status,
    envelope?.code ?? (response.status >= 500 ? "internal_error" : "bad_request"),
    envelope?.message ?? response.statusText,
    envelope?.request_id ?? response.headers.get("X-Request-ID"),
    envelope?.details ?? [],
  );
}
