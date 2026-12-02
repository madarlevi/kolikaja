// SPDX-License-Identifier: AGPL-3.0-only
// Copyright (C) 2026 madarlevi
//
// Round 3: comments, member preferences, dormitory photo settings, the moderator photo picker,
// multi-source credit lines and cover_mode.
import i18n from "@/i18n";
import { fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http, HttpResponse, type RequestHandler } from "msw";
import { describe, expect, it } from "vitest";
import type { Schemas } from "@/api/client";
import { App, createQueryClient } from "@/app/App";
import { createTestRouter } from "@/app/router";
import { API, apiError, DORM, dormitory, MEAL, meal, mealDetail, menu, server, signedIn, stockPhoto, user } from "./server";

function renderAt(path: string) {
  render(<App router={createTestRouter(path)} queryClient={createQueryClient()} />);
}

const OTHER = "0190a000-0000-7000-8000-0000000000u2";
const today = { date: "2026-11-28", timezone: "Europe/Budapest" };

/** Instance metadata offering the given internet photo sources. */
function metaSources(available: Schemas["StockPhotoSource"][]) {
  return http.get(`${API}/meta`, () =>
    HttpResponse.json({
      name: "KoliKaja",
      api_version: "v1",
      server_version: "0.6.0",
      license: "AGPL-3.0-only",
      source_code_url: "https://github.com/madarlevi/kolikaja",
      stock_photos_available: available.length > 0,
      stock_photo_sources_available: available,
      setup_required: false,
      dormitory_creation: "global_admins",
      legal: { privacy_policy_url: null, terms_url: null, trademarks_url: null, operator_contact: null },
      limits: { photo_max_bytes: 10485760, photo_content_types: ["image/jpeg"], password_min_length: 12, password_max_length: 128 },
    }),
  );
}

// ---------------------------------------------------------------------------------------------
// Credit line, cover_mode and cards
// ---------------------------------------------------------------------------------------------

const wiki: Schemas["StockPhoto"] = {
  source: "wikimedia",
  image_url: "/api/v1/dormitories/d/stock-images/i/medium",
  thumb_url: "/api/v1/dormitories/d/stock-images/i/thumb",
  width: 1080,
  height: 720,
  color: null,
  author_name: "Kati Kép",
  author_url: "https://commons.wikimedia.org/wiki/User:Kati",
  photo_url: "https://commons.wikimedia.org/wiki/File:Leves.jpg",
  license_name: "CC BY-SA 4.0",
  license_url: "https://creativecommons.org/licenses/by-sa/4.0/",
};

describe("credit line and cover_mode", () => {
  const mealPage = (m: Partial<Schemas["MealDetail"]>, role: Schemas["DormitoryRole"] = "member") => {
    server.use(...signedIn(role), http.get(`${API}/dormitories/:id/meals/:mealId`, () => HttpResponse.json(mealDetail("Gulyásleves", m))));
    renderAt(`/d/${DORM}/meals/${MEAL}`);
  };

  it("shows author / source · licence with links and a same-origin image", async () => {
    mealPage({ stock_photo: wiki });
    const img = await screen.findByRole("img", { name: "Gulyásleves" });
    expect(img).toHaveAttribute("src", wiki.image_url);
    fireEvent.load(img);
    const credit = await screen.findByTestId("stock-credit");
    expect(credit).toHaveTextContent("Fotó: Kati Kép / Wikimedia Commons · CC BY-SA 4.0");
    expect(within(credit).getByRole("link", { name: "Kati Kép" })).toHaveAttribute("href", wiki.author_url);
    expect(within(credit).getByRole("link", { name: "Wikimedia Commons" })).toHaveAttribute("href", wiki.photo_url);
    expect(within(credit).getByRole("link", { name: "CC BY-SA 4.0" })).toHaveAttribute("href", wiki.license_url);
    expect(screen.getByText("Internetes fotó")).toBeInTheDocument();
  });

  it("credits Unsplash photos the way Unsplash asks: photographer and Unsplash, both linked", async () => {
    const unsplash: Schemas["StockPhoto"] = {
      ...wiki,
      source: "unsplash",
      image_url: "https://images.unsplash.com/photo-1?w=1080",
      thumb_url: "https://images.unsplash.com/photo-1?w=400",
      author_name: "Annie Spratt",
      author_url: "https://unsplash.com/@anniespratt?utm_source=kolikaja&utm_medium=referral",
      photo_url: "https://unsplash.com/photos/1?utm_source=kolikaja&utm_medium=referral",
      license_name: "Unsplash License",
      license_url: "https://unsplash.com/license",
    };
    mealPage({ stock_photo: unsplash });
    fireEvent.load(await screen.findByRole("img", { name: "Gulyásleves" }));
    const credit = await screen.findByTestId("stock-credit");
    expect(credit).toHaveTextContent("Fotó: Annie Spratt – Unsplash · Unsplash License");
    expect(within(credit).getByRole("link", { name: "Annie Spratt" })).toHaveAttribute("href", unsplash.author_url);
    expect(within(credit).getByRole("link", { name: "Unsplash" })).toHaveAttribute("href", unsplash.photo_url);
    await i18n.changeLanguage("en");
    try {
      await waitFor(() => expect(screen.getByTestId("stock-credit")).toHaveTextContent("Photo by Annie Spratt on Unsplash · Unsplash License"));
    } finally {
      await i18n.changeLanguage("hu");
    }
  });

  it("shows the licence as plain text when it has no link", async () => {
    mealPage({ stock_photo: { ...wiki, license_name: "Public domain", license_url: null } });
    fireEvent.load(await screen.findByRole("img", { name: "Gulyásleves" }));
    const credit = await screen.findByTestId("stock-credit");
    expect(credit).toHaveTextContent("· Public domain");
    expect(within(credit).queryByRole("link", { name: "Public domain" })).not.toBeInTheDocument();
  });

  it("shows the licence on cards too", async () => {
    server.use(
      ...signedIn(),
      http.get(`${API}/dormitories/:id/menus/today`, () => HttpResponse.json({ ...today, menus: [menu(today.date, [{ ...meal("Gulyásleves"), stock_photo: wiki, comment_count: 3 }])] })),
    );
    renderAt(`/d/${DORM}`);
    fireEvent.load(await screen.findByRole("img", { name: "Gulyásleves" }));
    expect(await screen.findByRole("link", { name: "CC BY-SA 4.0" })).toHaveAttribute("href", wiki.license_url);
    expect(screen.getByText("3 hozzászólás")).toBeInTheDocument();
  });

  it("rejects image paths outside the API", async () => {
    mealPage({ stock_photo: { ...wiki, image_url: "/evil/x.jpg" } });
    await screen.findByRole("heading", { name: "Gulyásleves" });
    expect(screen.queryByRole("img", { name: "Gulyásleves" })).not.toBeInTheDocument();
  });

  it("cover_mode none shows the placeholder, not the internet photo", async () => {
    mealPage({ stock_photo: stockPhoto, cover_mode: "none" }, "moderator");
    expect(await screen.findByText("Még nincs fotó")).toBeInTheDocument();
    expect(screen.queryByRole("img", { name: "Gulyásleves" })).not.toBeInTheDocument();
    expect(screen.getByText(/Ennél az ételnél nincs fotó/)).toBeInTheDocument();
  });

  it("cover_mode photo shows a hint to moderators only", async () => {
    mealPage({ cover_mode: "photo" }, "moderator");
    expect(await screen.findByText("Kiemelt fotó")).toBeInTheDocument();
  });

  it("does not show the hint or the picker button to members", async () => {
    mealPage({ cover_mode: "photo" });
    await screen.findByRole("heading", { name: "Gulyásleves" });
    expect(screen.queryByText("Kiemelt fotó")).not.toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "Fotó kiválasztása" })).not.toBeInTheDocument();
  });
});

// ---------------------------------------------------------------------------------------------
// Comments
// ---------------------------------------------------------------------------------------------

const comment = (id: string, body: string, over: Partial<Schemas["Comment"]> = {}, mine = true): Schemas["Comment"] => ({
  id,
  meal_id: MEAL,
  author: { id: mine ? user.id : OTHER, display_name: mine ? "Teszt Tag" : "Másik Tag", avatar: null, deleted: false },
  body,
  created_at: "2026-11-28T10:00:00Z",
  edited_at: null,
  permissions: { can_edit: mine, can_delete: mine, can_report: !mine },
  ...over,
});

describe("comments", () => {
  function page(handlers: RequestHandler[], role: Schemas["DormitoryRole"] = "member") {
    server.use(...signedIn(role), http.get(`${API}/dormitories/:id/meals/:mealId`, () => HttpResponse.json(mealDetail("Gulyásleves"))), ...handlers);
    renderAt(`/d/${DORM}/meals/${MEAL}`);
  }

  it("lists comments with load more by cursor", async () => {
    const cursors: Array<string | null> = [];
    page([
      http.get(`${API}/dormitories/:id/meals/:mealId/comments`, ({ request }) => {
        const cursor = new URL(request.url).searchParams.get("cursor");
        cursors.push(cursor);
        return cursor
          ? HttpResponse.json({ data: [comment("c2", "Régi vélemény", {}, false)], next_cursor: null })
          : HttpResponse.json({ data: [comment("c1", "Finom <b>volt</b>")], next_cursor: "n1" });
      }),
    ]);
    // Text only, never HTML.
    expect(await screen.findByText("Finom <b>volt</b>")).toBeInTheDocument();
    await userEvent.click(screen.getByRole("button", { name: "Régebbi hozzászólások" }));
    expect(await screen.findByText("Régi vélemény")).toBeInTheDocument();
    expect(cursors).toEqual([null, "n1"]);
    expect(screen.queryByRole("button", { name: "Régebbi hozzászólások" })).not.toBeInTheDocument();
  });

  it("creates a comment with a character counter and refreshes the list", async () => {
    const posted: unknown[] = [];
    const items: Schemas["Comment"][] = [];
    page([
      http.get(`${API}/dormitories/:id/meals/:mealId/comments`, () => HttpResponse.json({ data: items, next_cursor: null })),
      http.post(`${API}/dormitories/:id/meals/:mealId/comments`, async ({ request }) => {
        const body = (await request.json()) as { body: string };
        posted.push(body);
        const created = comment("c9", body.body);
        items.unshift(created);
        return HttpResponse.json(created, { status: 201 });
      }),
    ]);
    expect(await screen.findByText("Még nincs hozzászólás. Írj elsőként!")).toBeInTheDocument();
    const field = screen.getByLabelText("Új hozzászólás");
    expect(screen.getByRole("button", { name: "Hozzászólás küldése" })).toBeDisabled();
    await userEvent.type(field, " Szia ");
    expect(screen.getByText("6 / 2000")).toBeInTheDocument();
    expect(field).toHaveAttribute("maxlength", "2000");
    await userEvent.click(screen.getByRole("button", { name: "Hozzászólás küldése" }));
    expect(await screen.findByText("Hozzászólás elküldve.")).toBeInTheDocument();
    expect(posted).toEqual([{ body: "Szia" }]);
    expect(await screen.findByText("Szia")).toBeInTheDocument();
    expect(field).toHaveValue("");
  });

  it("shows feature_disabled when posting is refused", async () => {
    page([
      http.get(`${API}/dormitories/:id/meals/:mealId/comments`, () => HttpResponse.json({ data: [], next_cursor: null })),
      http.post(`${API}/dormitories/:id/meals/:mealId/comments`, () => apiError(403, "feature_disabled")),
    ]);
    await userEvent.type(await screen.findByLabelText("Új hozzászólás"), "Szia");
    await userEvent.click(screen.getByRole("button", { name: "Hozzászólás küldése" }));
    expect(await screen.findByText("Ez a funkció ki van kapcsolva.")).toBeInTheDocument();
  });

  it("edits an own comment", async () => {
    const patched: unknown[] = [];
    let current = comment("c1", "Régi szöveg");
    page([
      http.get(`${API}/dormitories/:id/meals/:mealId/comments`, () => HttpResponse.json({ data: [current], next_cursor: null })),
      http.patch(`${API}/dormitories/:id/comments/:commentId`, async ({ params, request }) => {
        const body = (await request.json()) as { body: string };
        patched.push({ id: params.commentId, ...body });
        current = { ...current, body: body.body, edited_at: "2026-11-28T10:05:00Z" };
        return HttpResponse.json(current);
      }),
    ]);
    await userEvent.click(await screen.findByRole("button", { name: "Szerkesztés" }));
    const field = screen.getByLabelText("Hozzászólás szerkesztése");
    expect(field).toHaveValue("Régi szöveg");
    await userEvent.clear(field);
    await userEvent.type(field, "Új szöveg");
    await userEvent.click(screen.getByRole("button", { name: "Mentés" }));
    expect(await screen.findByText("Új szöveg")).toBeInTheDocument();
    expect(patched).toEqual([{ id: "c1", body: "Új szöveg" }]);
    expect(await screen.findByText(/szerkesztve/)).toBeInTheDocument();
  });

  it("explains a 409 when the 15 minutes passed", async () => {
    page([
      http.get(`${API}/dormitories/:id/meals/:mealId/comments`, () => HttpResponse.json({ data: [comment("c1", "Régi szöveg")], next_cursor: null })),
      http.patch(`${API}/dormitories/:id/comments/:commentId`, () => apiError(409, "conflict")),
    ]);
    await userEvent.click(await screen.findByRole("button", { name: "Szerkesztés" }));
    await userEvent.type(screen.getByLabelText("Hozzászólás szerkesztése"), "!");
    await userEvent.click(screen.getByRole("button", { name: "Mentés" }));
    expect(await screen.findByText(/a szerkesztésre 15 perc van/)).toBeInTheDocument();
  });

  it("deletes after a confirmation", async () => {
    const deleted: string[] = [];
    page([
      http.get(`${API}/dormitories/:id/meals/:mealId/comments`, () => HttpResponse.json({ data: [comment("c1", "Törlendő")], next_cursor: null })),
      http.delete(`${API}/dormitories/:id/comments/:commentId`, ({ params }) => {
        deleted.push(String(params.commentId));
        return new HttpResponse(null, { status: 204 });
      }),
    ]);
    await userEvent.click(await screen.findByRole("button", { name: "Törlés" }));
    const dialog = await screen.findByRole("dialog");
    expect(deleted).toEqual([]);
    await userEvent.click(within(dialog).getByRole("button", { name: "Törlés" }));
    expect(await screen.findByText("Hozzászólás törölve.")).toBeInTheDocument();
    expect(deleted).toEqual(["c1"]);
  });

  it("lets a moderator delete and report someone else's comment (server permissions decide)", async () => {
    const reports: unknown[] = [];
    page(
      [
        http.get(`${API}/dormitories/:id/meals/:mealId/comments`, () =>
          HttpResponse.json({ data: [comment("c2", "Szabálytalan", { permissions: { can_edit: false, can_delete: true, can_report: true } }, false)], next_cursor: null }),
        ),
        http.post(`${API}/dormitories/:id/reports`, async ({ request }) => {
          reports.push(await request.json());
          return HttpResponse.json({}, { status: 201 });
        }),
      ],
      "moderator",
    );
    expect(await screen.findByText("Szabálytalan")).toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "Szerkesztés" })).not.toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Törlés" })).toBeInTheDocument();
    await userEvent.click(screen.getByRole("button", { name: "Jelentés" }));
    const dialog = await screen.findByRole("dialog", { name: "Hozzászólás jelentése" });
    await userEvent.click(within(dialog).getByRole("radio", { name: "Spam" }));
    await userEvent.click(within(dialog).getByRole("button", { name: "Jelentés küldése" }));
    await waitFor(() => expect(reports).toHaveLength(1));
    expect(reports).toEqual([{ target_type: "comment", target_id: "c2", reason: "spam" }]);
  });

  it("hides the section with a note when comments are off", async () => {
    let listed = 0;
    page([
      http.get(`${API}/dormitories/:id`, () => HttpResponse.json({ ...dormitory(), settings: { ...dormitory().settings, comments_enabled: false } })),
      http.get(`${API}/dormitories/:id/meals/:mealId/comments`, () => {
        listed++;
        return HttpResponse.json({ data: [], next_cursor: null });
      }),
    ]);
    expect(await screen.findByText("A hozzászólások ki vannak kapcsolva ebben a kollégiumban.")).toBeInTheDocument();
    expect(screen.queryByLabelText("Új hozzászólás")).not.toBeInTheDocument();
    expect(listed).toBe(0);
  });
});

// ---------------------------------------------------------------------------------------------
// Member preferences
// ---------------------------------------------------------------------------------------------

describe("member preferences", () => {
  const dinner = { ...menu(today.date, [meal("Vacsorás étel")]), id: "m-dinner", meal_period: "dinner" as const };
  const lunch = { ...menu(today.date, [meal("Ebédes étel")]), id: "m-lunch" };

  it("hides the hidden period on the today page and links to the settings", async () => {
    server.use(
      ...signedIn(),
      http.get(`${API}/me/dormitories/:id/preferences`, () => HttpResponse.json({ hidden_meal_periods: ["dinner"] })),
      http.get(`${API}/dormitories/:id/menus/today`, () => HttpResponse.json({ ...today, menus: [lunch, dinner] })),
    );
    renderAt(`/d/${DORM}`);
    expect(await screen.findByRole("link", { name: "1 étkezés elrejtve – beállítások" })).toHaveAttribute("href", "/profile#preferences");
    expect(screen.getByRole("link", { name: /Ebédes étel/ })).toBeInTheDocument();
    expect(screen.queryByRole("link", { name: /Vacsorás étel/ })).not.toBeInTheDocument();
    expect(screen.queryByRole("tab", { name: "Vacsora" })).not.toBeInTheDocument();
  });

  it("hides periods in the week view as well", async () => {
    server.use(
      ...signedIn(),
      http.get(`${API}/me/dormitories/:id/preferences`, () => HttpResponse.json({ hidden_meal_periods: ["lunch"] })),
      http.get(`${API}/dormitories/:id/menus/week`, () =>
        HttpResponse.json({
          timezone: "Europe/Budapest",
          week_start: "2026-11-23",
          week_end: "2026-11-29",
          days: ["23", "24", "25", "26", "27", "28", "29"].map((d) => ({ date: `2026-11-${d}`, menus: d === "28" ? [lunch, dinner] : [] })),
        }),
      ),
    );
    renderAt(`/d/${DORM}/week?day=2026-11-28`);
    expect(await screen.findByRole("link", { name: "1 étkezés elrejtve – beállítások" })).toBeInTheDocument();
    expect(screen.getByRole("link", { name: /Vacsorás étel/ })).toBeInTheDocument();
    expect(screen.queryByRole("link", { name: /Ebédes étel/ })).not.toBeInTheDocument();
  });

  it("says so when every period of the day is hidden", async () => {
    server.use(
      ...signedIn(),
      http.get(`${API}/me/dormitories/:id/preferences`, () => HttpResponse.json({ hidden_meal_periods: ["lunch"] })),
      http.get(`${API}/dormitories/:id/menus/today`, () => HttpResponse.json({ ...today, menus: [lunch] })),
    );
    renderAt(`/d/${DORM}`);
    expect(await screen.findByText("Ezen a napon minden étkezés el van rejtve.")).toBeInTheDocument();
  });

  it("saves the checked periods on the profile page", async () => {
    const puts: unknown[] = [];
    server.use(
      ...signedIn(),
      http.get(`${API}/me/dormitories/:id/preferences`, () => HttpResponse.json({ hidden_meal_periods: ["breakfast"] })),
      http.put(`${API}/me/dormitories/:id/preferences`, async ({ request }) => {
        const body = await request.json();
        puts.push(body);
        return HttpResponse.json(body);
      }),
    );
    renderAt("/profile");
    expect(await screen.findByText("Mely étkezéseket mutassuk?")).toBeInTheDocument();
    const breakfast = await screen.findByRole("checkbox", { name: "Reggeli" });
    expect(breakfast).not.toBeChecked();
    expect(screen.getByRole("checkbox", { name: "Ebéd" })).toBeChecked();
    await userEvent.click(breakfast);
    await userEvent.click(screen.getByRole("checkbox", { name: "Vacsora" }));
    await userEvent.click(screen.getByRole("button", { name: "Mentés: Teszt Kollégium" }));
    expect(await screen.findByText("Beállítások mentve.")).toBeInTheDocument();
    expect(puts).toEqual([{ hidden_meal_periods: ["dinner"] }]);
  });
});

// ---------------------------------------------------------------------------------------------
// Dormitory settings
// ---------------------------------------------------------------------------------------------

describe("dormitory photo settings", () => {
  const allSources: Schemas["StockPhotoSource"][] = ["unsplash", "wikimedia", "openverse", "pexels", "pixabay"];
  function settings(available: Schemas["StockPhotoSource"][], enabled: Schemas["StockPhotoSource"][], patches: unknown[]) {
    server.use(
      metaSources(available),
      ...signedIn("admin"),
      http.get(`${API}/dormitories/:id`, () => HttpResponse.json({ ...dormitory(true), settings: { ...dormitory().settings, stock_photo_sources: enabled } })),
      http.patch(`${API}/dormitories/:id`, async ({ request }) => {
        patches.push(await request.json());
        return HttpResponse.json({ ...dormitory(true), updated_at: "2026-11-30T10:00:00Z" });
      }),
    );
    renderAt(`/d/${DORM}/admin/settings`);
  }

  it("saves the toggles", async () => {
    const patches: unknown[] = [];
    settings(["unsplash"], ["unsplash"], patches);
    await userEvent.click(await screen.findByRole("checkbox", { name: "Hozzászólások engedélyezése" }));
    await userEvent.click(screen.getByRole("checkbox", { name: "Fotók engedélyezése" }));
    await userEvent.click(screen.getByRole("checkbox", { name: "Felhasználói fotók feltöltése" }));
    await userEvent.click(screen.getByRole("checkbox", { name: /^Internetes fotók az étel képe helyett/ }));
    await userEvent.click(screen.getByRole("button", { name: "Mentés" }));
    expect(await screen.findByText("Mentve")).toBeInTheDocument();
    expect(patches).toEqual([{ settings: { comments_enabled: false, photos_enabled: false, user_photo_uploads_enabled: false, stock_photos_enabled: false } }]);
  });

  it("orders the sources, saves only the offered ones in that order and explains that order matters", async () => {
    const patches: unknown[] = [];
    settings(allSources, ["unsplash", "pexels"], patches);
    expect(await screen.findByText(/A sorrend számít/)).toBeInTheDocument();
    const rows = () => screen.getAllByRole("listitem").filter((li) => within(li).queryByRole("checkbox"));
    expect(rows().map((r) => within(r).getByRole("checkbox").getAttribute("aria-label"))).toEqual([
      "Unsplash használata",
      "Pexels használata",
      "Wikimedia Commons használata",
      "Openverse használata",
      "Pixabay használata",
    ]);
    expect(screen.getByRole("checkbox", { name: "Unsplash használata" })).toBeChecked();
    expect(screen.getByRole("checkbox", { name: "Wikimedia Commons használata" })).not.toBeChecked();
    expect(screen.getByRole("button", { name: "Feljebb: Unsplash" })).toBeDisabled();
    await userEvent.click(screen.getByRole("button", { name: "Feljebb: Pexels" }));
    await userEvent.click(screen.getByRole("checkbox", { name: "Wikimedia Commons használata" }));
    await userEvent.click(screen.getByRole("button", { name: "Mentés" }));
    await screen.findByText("Mentve");
    expect(patches).toEqual([{ settings: { stock_photo_sources: ["pexels", "unsplash", "wikimedia"] } }]);
  });

  it("offers only the sources the instance has and sends nothing when unchanged", async () => {
    const patches: unknown[] = [];
    settings(["unsplash", "openverse"], ["unsplash", "pexels"], patches);
    await screen.findByRole("checkbox", { name: "Unsplash használata" });
    expect(screen.queryByRole("checkbox", { name: "Pexels használata" })).not.toBeInTheDocument();
    await userEvent.click(screen.getByRole("button", { name: "Mentés" }));
    expect(await screen.findByText("Nincs változás.")).toBeInTheDocument();
    expect(patches).toEqual([]);
  });
});

// ---------------------------------------------------------------------------------------------
// Moderator photo picker
// ---------------------------------------------------------------------------------------------

const PHOTO = "0190a000-0000-7000-8000-0000000000p1";
const userPhoto: Schemas["Photo"] = {
  id: PHOTO,
  meal_id: MEAL,
  author: { id: OTHER, display_name: "Másik Tag", avatar: null, deleted: false },
  status: "ready",
  width: 800,
  height: 600,
  urls: { thumb: "/t.jpg", medium: "/m.jpg", large: "/l.jpg" },
  created_at: "2026-11-28T10:00:00Z",
  permissions: { can_edit: false, can_delete: false, can_report: true },
  review: { state: "trial", likes: 0, dislikes: 0, my_vote: null },
};

describe("moderator photo picker", () => {
  const entry = (status: Schemas["StockPhotoEntry"]["status"], photo: Schemas["StockPhoto"] | null = null): Schemas["StockPhotoEntry"] => ({
    dish_name: "Tej",
    status,
    photo,
    search_words: null,
    updated_at: "2026-11-28T10:00:00Z",
  });

  function open(extra: RequestHandler[], over: Partial<Schemas["MealDetail"]> = {}, sources: Schemas["StockPhotoSource"][] = ["unsplash"]) {
    server.use(
      metaSources(["unsplash", "wikimedia", "pexels"]),
      ...signedIn("moderator"),
      http.get(`${API}/dormitories/:id`, () => HttpResponse.json({ ...dormitory(true), settings: { ...dormitory().settings, stock_photo_sources: sources } })),
      http.get(`${API}/dormitories/:id/meals/:mealId`, () => HttpResponse.json(mealDetail("Tej", over))),
      http.get(`${API}/dormitories/:id/meals/:mealId/photos`, () => HttpResponse.json({ data: [userPhoto], next_cursor: null })),
      ...extra,
    );
    renderAt(`/d/${DORM}/meals/${MEAL}`);
  }

  const dialogOf = async () => {
    await userEvent.click(await screen.findByRole("button", { name: "Fotó kiválasztása" }));
    return screen.findByRole("dialog");
  };

  it("pins a user photo", async () => {
    const puts: unknown[] = [];
    open([
      http.put(`${API}/dormitories/:id/meals/:mealId/cover`, async ({ request }) => {
        puts.push(await request.json());
        return HttpResponse.json(mealDetail("Tej", { cover_mode: "photo" }));
      }),
    ]);
    const dialog = await dialogOf();
    await userEvent.click(await within(dialog).findByRole("button", { name: "Fotó kiemelése, feltöltő: Másik Tag" }));
    expect(await screen.findByText("A fotó kiemelve.")).toBeInTheDocument();
    expect(puts).toEqual([{ mode: "photo", photo_id: PHOTO }]);
  });

  it("turns the cover off", async () => {
    const puts: unknown[] = [];
    open([
      http.put(`${API}/dormitories/:id/meals/:mealId/cover`, async ({ request }) => {
        puts.push(await request.json());
        return HttpResponse.json(mealDetail("Tej", { cover_mode: "none" }));
      }),
    ]);
    await userEvent.click(within(await dialogOf()).getByRole("button", { name: "Nincs fotó" }));
    expect(await screen.findByText("Ennél az ételnél nem jelenik meg fotó.")).toBeInTheDocument();
    expect(puts).toEqual([{ mode: "none" }]);
  });

  it("automatic resets the cover and the internet photo", async () => {
    const calls: string[] = [];
    open([
      http.put(`${API}/dormitories/:id/meals/:mealId/cover`, async ({ request }) => {
        calls.push(`cover ${JSON.stringify(await request.json())}`);
        return HttpResponse.json(mealDetail("Tej"));
      }),
      http.put(`${API}/dormitories/:id/stock-photos`, async ({ request }) => {
        calls.push(`stock ${JSON.stringify(await request.json())}`);
        return HttpResponse.json(entry("auto"));
      }),
    ]);
    await userEvent.click(within(await dialogOf()).getByRole("button", { name: "Automatikus" }));
    await screen.findByText(/automatikus keresés választja/);
    expect(calls).toEqual(['cover {"mode":"auto"}', 'stock {"dish_name":"Tej","mode":"auto"}']);
  });

  it("saves search words for the dish name", async () => {
    const bodies: unknown[] = [];
    open([
      http.get(`${API}/dormitories/:id/stock-photos/search`, () => HttpResponse.json({ data: [] })),
      http.put(`${API}/dormitories/:id/stock-photos`, async ({ request }) => {
        bodies.push(await request.json());
        return HttpResponse.json(entry("pending"));
      }),
    ]);
    const dialog = await dialogOf();
    await userEvent.click(within(dialog).getByRole("tab", { name: "Internetes fotók" }));
    await userEvent.type(await within(dialog).findByLabelText("Keresőszavak"), " milk glass ");
    await userEvent.click(within(dialog).getByRole("button", { name: "Keresőszavak mentése" }));
    expect(await screen.findByText(/A keresőszavak mentve/)).toBeInTheDocument();
    expect(bodies).toEqual([{ dish_name: "Tej", mode: "auto", search_words: "milk glass" }]);
  });

  it("searches the selected source and chooses a photo by source and id", async () => {
    const queries: Array<[string | null, string | null]> = [];
    const bodies: unknown[] = [];
    const candidate = { ...wiki, source_id: "12345", thumb_url: `/api/v1/dormitories/${DORM}/stock-photos/preview?u=x&e=1&sig=${"a".repeat(24)}` };
    open(
      [
        http.get(`${API}/dormitories/:id/stock-photos/search`, ({ request }) => {
          const u = new URL(request.url);
          queries.push([u.searchParams.get("q"), u.searchParams.get("source")]);
          return HttpResponse.json({ data: u.searchParams.get("source") === "wikimedia" ? [candidate] : [] });
        }),
        http.put(`${API}/dormitories/:id/stock-photos`, async ({ request }) => {
          bodies.push(await request.json());
          return HttpResponse.json(entry("chosen", wiki));
        }),
      ],
      {},
      ["unsplash", "wikimedia"],
    );
    const dialog = await dialogOf();
    await userEvent.click(within(dialog).getByRole("tab", { name: "Internetes fotók" }));
    expect(await within(dialog).findByLabelText("Keresés")).toHaveValue("Tej");
    await waitFor(() => expect(queries).toEqual([["Tej", "unsplash"]]));
    // Only the enabled sources are offered (pexels is offered by the instance but not enabled here).
    const select = within(dialog).getByLabelText("Fotóforrás");
    expect(within(select).getAllByRole("option").map((o) => o.textContent)).toEqual(["Unsplash", "Wikimedia Commons"]);
    await userEvent.selectOptions(select, "wikimedia");
    const choice = await within(dialog).findByRole("button", { name: /Kati Kép/ });
    expect(within(dialog).getByTestId("stock-credit")).toHaveTextContent("Kati Kép / Wikimedia Commons · CC BY-SA 4.0");
    expect(queries.at(-1)).toEqual(["Tej", "wikimedia"]);
    await userEvent.click(choice);
    expect(await screen.findByText("Fotó beállítva.")).toBeInTheDocument();
    expect(bodies).toEqual([{ dish_name: "Tej", mode: "photo", source: "wikimedia", source_id: "12345" }]);
  });

  it("hands the cover back to automatic after choosing an internet photo while it was turned off", async () => {
    const covers: unknown[] = [];
    open(
      [
        http.get(`${API}/dormitories/:id/stock-photos/search`, () => HttpResponse.json({ data: [{ ...stockPhoto, source_id: "abc" }] })),
        http.put(`${API}/dormitories/:id/stock-photos`, () => HttpResponse.json(entry("chosen", stockPhoto))),
        http.put(`${API}/dormitories/:id/meals/:mealId/cover`, async ({ request }) => {
          covers.push(await request.json());
          return HttpResponse.json(mealDetail("Tej"));
        }),
      ],
      { cover_mode: "none" },
    );
    const dialog = await dialogOf();
    await userEvent.click(within(dialog).getByRole("tab", { name: "Internetes fotók" }));
    await userEvent.click(await within(dialog).findByRole("button", { name: /Jane Fotos/ }));
    await waitFor(() => expect(covers).toEqual([{ mode: "auto" }]));
  });

  it("explains when no internet photo source is enabled", async () => {
    open([], {}, []);
    const dialog = await dialogOf();
    await userEvent.click(within(dialog).getByRole("tab", { name: "Internetes fotók" }));
    expect(await within(dialog).findByText(/Nincs engedélyezett internetes fotóforrás/)).toBeInTheDocument();
  });
});
