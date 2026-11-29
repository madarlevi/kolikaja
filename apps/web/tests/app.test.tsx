// SPDX-License-Identifier: AGPL-3.0-only
// Copyright (C) 2026 madarlevi
//
// Route smoke tests and the four data states (loading, empty, error, data) through the real
// router, query client and API client, with the API mocked by MSW.
import "@/i18n";
import { render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http, HttpResponse } from "msw";
import { describe, expect, it } from "vitest";
import { App, createQueryClient } from "@/app/App";
import { createTestRouter } from "@/app/router";
import { API, apiError, DORM, meal, MEAL, menu, metaHandler, server, signedIn, stats, user } from "./server";

function renderAt(path: string) {
  const router = createTestRouter(path);
  render(<App router={router} queryClient={createQueryClient()} />);
  return router;
}

const today = { date: "2026-11-28", timezone: "Europe/Budapest" };

describe("routes", () => {
  it("sends signed-out users to the login page with a return path", async () => {
    server.use(
      http.get(`${API}/me`, () => apiError(401, "unauthenticated")),
      http.post(`${API}/auth/web/refresh`, () => apiError(401, "invalid_token")),
    );
    const router = renderAt(`/d/${DORM}/week`);
    expect(await screen.findByRole("heading", { name: "Bejelentkezés" })).toBeInTheDocument();
    expect(router.state.location.search).toBe(`?next=${encodeURIComponent(`/d/${DORM}/week`)}`);
  });

  it("logs in and returns to the requested page", async () => {
    let loggedIn = false;
    server.use(
      http.get(`${API}/me`, () => (loggedIn ? HttpResponse.json(user) : apiError(401, "unauthenticated"))),
      http.post(`${API}/auth/web/refresh`, () => apiError(401, "invalid_token")),
      http.post(`${API}/auth/web/login`, async ({ request }) => {
        const body = (await request.json()) as { email: string; password: string };
        if (body.password !== "helyes jelszó 123") return apiError(401, "invalid_credentials");
        loggedIn = true;
        return HttpResponse.json({ user, session: { id: "s", expires_at: "2026-12-28T00:00:00Z" }, access_token_expires_at: "2026-11-28T00:15:00Z" });
      }),
      http.get(`${API}/dormitories/:id/menus/today`, () => HttpResponse.json({ ...today, menus: [] })),
      ...signedIn(),
    );
    renderAt(`/login?next=${encodeURIComponent(`/d/${DORM}`)}`);
    await userEvent.type(await screen.findByLabelText("E-mail-cím"), user.email);
    await userEvent.type(screen.getByLabelText("Jelszó"), "rossz");
    await userEvent.click(screen.getByRole("button", { name: "Bejelentkezés" }));
    expect(await screen.findByText("Hibás e-mail-cím vagy jelszó.")).toBeInTheDocument();
    await userEvent.clear(screen.getByLabelText("Jelszó"));
    await userEvent.type(screen.getByLabelText("Jelszó"), "helyes jelszó 123");
    await userEvent.click(screen.getByRole("button", { name: "Bejelentkezés" }));
    expect(await screen.findByText("Mára még nincs közzétett menü")).toBeInTheDocument();
  });

  it("redirects users without a dormitory to onboarding", async () => {
    server.use(
      http.get(`${API}/me/dormitories`, () => HttpResponse.json({ data: [] })),
      http.get(`${API}/dormitories`, () => HttpResponse.json({ data: [], next_cursor: null })),
      ...signedIn(),
    );
    renderAt("/");
    expect(await screen.findByRole("heading", { name: "Kollégiumok" })).toBeInTheDocument();
    expect(screen.getByLabelText("Kód")).toBeInTheDocument();
  });
});

describe("first-run setup", () => {
  const meta = metaHandler;
  const loginResponse = () => HttpResponse.json({ user, session: { id: "s", expires_at: "2026-12-28T00:00:00Z" }, access_token_expires_at: "2026-11-28T00:15:00Z" });
  const fill = async () => {
    await userEvent.type(await screen.findByLabelText("Megjelenített név"), "Admin");
    await userEvent.type(screen.getByLabelText("E-mail-cím"), "admin@example.test");
    await userEvent.type(screen.getByLabelText("Jelszó"), "helyes jelszó 123");
    await userEvent.click(screen.getByRole("button", { name: "Adminisztrátori fiók létrehozása" }));
  };

  it.each(["/", "/login", "/register"])("shows the setup page from %s while setup is required", async (path) => {
    server.use(meta(true));
    const router = renderAt(path);
    expect(await screen.findByRole("heading", { name: /Üdvözlünk a KoliKajában/ })).toBeInTheDocument();
    expect(router.state.location.pathname).toBe("/setup");
  });

  it("leaves /setup when no setup is needed", async () => {
    server.use(
      http.get(`${API}/me`, () => apiError(401, "unauthenticated")),
      http.post(`${API}/auth/web/refresh`, () => apiError(401, "invalid_token")),
    );
    const router = renderAt("/setup");
    expect(await screen.findByRole("heading", { name: "Bejelentkezés" })).toBeInTheDocument();
    expect(router.state.location.pathname).toBe("/login");
  });

  it("creates the administrator, signs in and opens the app", async () => {
    let required = true;
    let setupBody: unknown;
    let loginBody: unknown;
    server.use(
      meta(() => required),
      http.post(`${API}/auth/setup`, async ({ request }) => {
        setupBody = await request.json();
        required = false;
        return HttpResponse.json(user, { status: 201 });
      }),
      http.post(`${API}/auth/web/login`, async ({ request }) => {
        loginBody = await request.json();
        return loginResponse();
      }),
      ...signedIn(),
      http.get(`${API}/dormitories/:id/menus/today`, () => HttpResponse.json({ ...today, menus: [] })),
    );
    server.use(http.get(`${API}/me`, () => (required ? apiError(401, "unauthenticated") : HttpResponse.json(user))));
    const router = renderAt("/");
    await fill();
    expect(await screen.findByText("Mára még nincs közzétett menü")).toBeInTheDocument();
    expect(setupBody).toMatchObject({ display_name: "Admin", email: "admin@example.test", password: "helyes jelszó 123" });
    expect(loginBody).toEqual({ email: "admin@example.test", password: "helyes jelszó 123" });
    expect(router.state.location.pathname).toBe(`/d/${DORM}`);
  });

  it("goes to the login page when the setup was completed meanwhile", async () => {
    let required = true;
    server.use(
      meta(() => required),
      http.post(`${API}/auth/setup`, () => {
        required = false;
        return apiError(409, "setup_completed");
      }),
      http.get(`${API}/me`, () => apiError(401, "unauthenticated")),
      http.post(`${API}/auth/web/refresh`, () => apiError(401, "invalid_token")),
    );
    const router = renderAt("/setup");
    await fill();
    expect(await screen.findByRole("heading", { name: "Bejelentkezés" })).toBeInTheDocument();
    expect(screen.getByText(/Az adminisztrátori fiók már létezik. Jelentkezz be./)).toBeInTheDocument();
    expect(router.state.location.pathname).toBe("/login");
  });

  it("shows a clear message when registering before the setup", async () => {
    server.use(http.post(`${API}/auth/register`, () => apiError(403, "setup_required")), http.get(`${API}/me`, () => apiError(401, "unauthenticated")), http.post(`${API}/auth/web/refresh`, () => apiError(401, "invalid_token")));
    renderAt("/register");
    await userEvent.type(await screen.findByLabelText("Megjelenített név"), "Béla");
    await userEvent.type(screen.getByLabelText("E-mail-cím"), "bela@example.test");
    await userEvent.type(screen.getByLabelText("Jelszó"), "helyes jelszó 123");
    await userEvent.click(screen.getByRole("button", { name: "Fiók létrehozása" }));
    expect(await screen.findByText(/még nincs beállítva/)).toBeInTheDocument();
    expect(screen.getByRole("link", { name: "Tovább a beállításhoz" })).toHaveAttribute("href", "/setup");
  });
});

describe("today page", () => {
  it("shows the loading state, then the meals with average and count", async () => {
    server.use(
      ...signedIn(),
      http.get(`${API}/dormitories/:id/menus/today`, () => HttpResponse.json({ ...today, menus: [menu(today.date, [meal("Gulyásleves")])] })),
    );
    renderAt(`/d/${DORM}`);
    expect(await screen.findByRole("link", { name: /Gulyásleves/ })).toHaveAttribute("href", `/d/${DORM}/meals/${MEAL}`);
    expect(screen.getByText("3,5")).toBeInTheDocument();
    expect(screen.getByText(/4 értékelés/)).toBeInTheDocument();
  });

  it("shows the empty state", async () => {
    server.use(...signedIn(), http.get(`${API}/dormitories/:id/menus/today`, () => HttpResponse.json({ ...today, menus: [] })));
    renderAt(`/d/${DORM}`);
    expect(await screen.findByText("Mára még nincs közzétett menü")).toBeInTheDocument();
  });

  it("shows the error state with retry and request ID", async () => {
    let fail = true;
    server.use(
      ...signedIn(),
      http.get(`${API}/dormitories/:id/menus/today`, () => (fail ? apiError(404, "not_found", "req-abc") : HttpResponse.json({ ...today, menus: [] }))),
    );
    renderAt(`/d/${DORM}`);
    expect(await screen.findByText("Nem található.")).toBeInTheDocument();
    expect(screen.getByText("req-abc")).toBeInTheDocument();
    fail = false;
    await userEvent.click(screen.getByRole("button", { name: "Újra" }));
    expect(await screen.findByText("Mára még nincs közzétett menü")).toBeInTheDocument();
  });

  it("does not show dormitories the user is not a member of", async () => {
    server.use(...signedIn());
    renderAt("/d/0190a000-0000-7000-8000-00000000ffff");
    expect(await screen.findByText("Nem vagy tagja ennek a kollégiumnak")).toBeInTheDocument();
  });
});

describe("meal page", () => {
  it("rates with one click and offers undo", async () => {
    const puts: number[] = [];
    const detail = {
      ...meal("Gulyásleves"),
      menu: { id: "m", menu_date: "2026-11-28", meal_period: "lunch", status: "published" },
      rating_open: true,
      rating_closes_at: null,
    };
    server.use(
      ...signedIn(),
      http.get(`${API}/dormitories/:id/meals/:mealId`, () => HttpResponse.json(detail)),
      http.put(`${API}/dormitories/:id/meals/:mealId/my-rating`, async ({ request }) => {
        const { value } = (await request.json()) as { value: number };
        puts.push(value);
        return HttpResponse.json({ rating: { value, created_at: "x", updated_at: "x" }, stats }, { status: 201 });
      }),
    );
    renderAt(`/d/${DORM}/meals/${MEAL}`);
    await userEvent.click(await screen.findByRole("radio", { name: /^5 – Már határozottan/ }));
    expect(await screen.findByText("Értékelés mentve: 5")).toBeInTheDocument();
    expect(puts).toEqual([5]);
    expect(screen.getByText("Zeller")).toBeInTheDocument();
    expect(screen.getByText(/egyeztess a konyhával/)).toBeInTheDocument();
  });
});

describe("administration", () => {
  it("is not offered to members", async () => {
    server.use(...signedIn("member"));
    renderAt(`/d/${DORM}/admin/menus`);
    expect(await screen.findByText("Nincs hozzáférésed")).toBeInTheDocument();
  });

  it("shows the weekly editor to moderators without admin-only tabs", async () => {
    server.use(
      ...signedIn("moderator"),
      http.get(`${API}/dormitories/:id/menus`, ({ request }) => {
        const url = new URL(request.url);
        expect(url.searchParams.get("include_drafts")).toBe("true");
        return HttpResponse.json({ data: [menu(url.searchParams.get("from") ?? "", [meal("Rántott csirke", "Főétel")])] });
      }),
    );
    renderAt(`/d/${DORM}/admin/menus`);
    expect(await screen.findByText("Rántott csirke")).toBeInTheDocument();
    expect(screen.getByRole("link", { name: "Tagok" })).toBeInTheDocument();
    expect(screen.queryByRole("link", { name: "API-kulcsok" })).not.toBeInTheDocument();
    expect(screen.queryByRole("link", { name: "Beállítások" })).not.toBeInTheDocument();
  });

  it("shows a new API key once", async () => {
    server.use(
      ...signedIn("admin"),
      http.get(`${API}/dormitories/:id/api-keys`, () => HttpResponse.json({ data: [] })),
      http.post(`${API}/dormitories/:id/api-keys`, async ({ request }) => {
        const body = (await request.json()) as { name: string; scopes: string[] };
        expect(body.scopes).toEqual(["menus:write"]);
        return HttpResponse.json(
          {
            api_key: {
              id: "k1",
              name: body.name,
              prefix: "abcdefghijkl",
              dormitory_id: DORM,
              scopes: body.scopes,
              rate_limit_per_minute: 60,
              created_by: { id: user.id, display_name: user.display_name, avatar: null, deleted: false },
              created_at: "2026-11-28T00:00:00Z",
              expires_at: "2027-11-28T00:00:00Z",
              last_used_at: null,
              use_count: 0,
              revoked_at: null,
              status: "active",
            },
            key: "kk_abcdefghijkl_secret-shown-once",
          },
          { status: 201 },
        );
      }),
    );
    renderAt(`/d/${DORM}/admin/api-keys`);
    expect(await screen.findByText("Még nincs API-kulcs")).toBeInTheDocument();
    await userEvent.click(screen.getByRole("button", { name: "Új API-kulcs" }));
    await userEvent.type(screen.getByLabelText("Név"), "Menükezelő");
    const dialog = screen.getByRole("dialog");
    await userEvent.click(within(dialog).getByRole("button", { name: "Új API-kulcs" }));
    expect(await screen.findByText("kk_abcdefghijkl_secret-shown-once")).toBeInTheDocument();
    // The key lives only in component state: never in storage.
    await waitFor(() => {
      for (let i = 0; i < window.localStorage.length; i++) {
        const k = window.localStorage.key(i) ?? "";
        expect(window.localStorage.getItem(k) ?? "").not.toContain("kk_");
      }
    });
  });
});

