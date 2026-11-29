// SPDX-License-Identifier: AGPL-3.0-only
// Copyright (C) 2026 madarlevi
import { http, HttpResponse } from "msw";
import { describe, expect, it, vi } from "vitest";
import { api, ApiError, csrfToken, setSessionLostHandler, unwrap } from "@/api/client";
import { safeNext } from "@/features/auth/queries";
import { API, apiError, DORM, server, user } from "./server";

describe("API client", () => {
  it("sends the CSRF cookie as X-CSRF-Token on unsafe requests only", async () => {
    document.cookie = "kk_csrf=csrf-value; path=/";
    const seen: Array<string | null> = [];
    server.use(
      http.get(`${API}/me`, ({ request }) => {
        seen.push(request.headers.get("X-CSRF-Token"));
        return HttpResponse.json(user);
      }),
      http.post(`${API}/dormitories/:id/join`, ({ request }) => {
        seen.push(request.headers.get("X-CSRF-Token"));
        return HttpResponse.json({}, { status: 201 });
      }),
    );
    await unwrap(api.GET("/me"));
    await unwrap(api.POST("/dormitories/{dormitoryId}/join", { params: { path: { dormitoryId: DORM } } }));
    expect(seen).toEqual([null, "csrf-value"]);
  });

  it("refreshes once on 401 and retries the request", async () => {
    let calls = 0;
    let refreshes = 0;
    server.use(
      http.get(`${API}/me`, () => {
        calls += 1;
        return calls === 1 ? apiError(401, "invalid_token") : HttpResponse.json(user);
      }),
      http.post(`${API}/auth/web/refresh`, () => {
        refreshes += 1;
        return HttpResponse.json({});
      }),
    );
    const me = await unwrap(api.GET("/me"));
    expect(me.email).toBe(user.email);
    expect(calls).toBe(2);
    expect(refreshes).toBe(1);
  });

  it("reports a lost session when the refresh fails", async () => {
    const lost = vi.fn();
    setSessionLostHandler(lost);
    server.use(
      http.get(`${API}/me`, () => apiError(401, "invalid_token")),
      http.post(`${API}/auth/web/refresh`, () => apiError(401, "invalid_token")),
    );
    await expect(unwrap(api.GET("/me"))).rejects.toMatchObject({ status: 401 });
    expect(lost).toHaveBeenCalledOnce();
    setSessionLostHandler(() => {});
  });

  it("maps the error envelope to ApiError with request ID and field details", async () => {
    server.use(
      http.post(`${API}/dormitories`, () =>
        HttpResponse.json(
          { error: { code: "validation_failed", message: "x", request_id: "req-42", details: [{ field: "slug", reason: "invalid_format" }] } },
          { status: 422 },
        ),
      ),
    );
    const err = await unwrap(api.POST("/dormitories", { body: { slug: "X", name: "Ab", visibility: "private", join_policy: "invite_only", timezone: "Europe/Budapest" } })).catch((e: unknown) => e);
    expect(err).toBeInstanceOf(ApiError);
    expect((err as ApiError).code).toBe("validation_failed");
    expect((err as ApiError).requestId).toBe("req-42");
    expect((err as ApiError).field("slug")?.reason).toBe("invalid_format");
  });

  it("accepts only same-app return paths", () => {
    expect(safeNext("/d/x/week")).toBe("/d/x/week");
    expect(safeNext("//evil.example")).toBe("/");
    expect(safeNext("/\\evil.example")).toBe("/");
    expect(safeNext("https://evil.example")).toBe("/");
    expect(safeNext(null)).toBe("/");
    expect(safeNext("/today?x=1")).toBe("/today?x=1");
    expect(safeNext("/\\evil")).toBe("/");
  });
});

describe("csrfToken", () => {
  it("prefers the __Host- cookie over a planted plain cookie", () => {
    // jsdom drops __Host- cookies on plain HTTP (they require Secure), so stub the cookie string.
    const spy = vi.spyOn(document, "cookie", "get");
    spy.mockReturnValue("kk_csrf=planted; __Host-kk_csrf=real");
    expect(csrfToken()).toBe("real");
    spy.mockReturnValue("__Host-kk_csrf=real; kk_csrf=planted");
    expect(csrfToken()).toBe("real");
    spy.mockReturnValue("kk_csrf=plain");
    expect(csrfToken()).toBe("plain");
    spy.mockRestore();
  });
});
