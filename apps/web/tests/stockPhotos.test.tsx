// SPDX-License-Identifier: AGPL-3.0-only
// Copyright (C) 2026 madarlevi
//
// Internet (Unsplash) photos: card and detail rendering, fallback, moderator dialog, setting.
import "@/i18n";
import { fireEvent, render, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http, HttpResponse, type RequestHandler } from "msw";
import { describe, expect, it } from "vitest";
import { App, createQueryClient } from "@/app/App";
import { createTestRouter } from "@/app/router";
import { API, apiError, DORM, dormitory, meal, MEAL, menu, metaHandler, server, signedIn, stockPhoto } from "./server";

function renderAt(path: string) {
  render(<App router={createTestRouter(path)} queryClient={createQueryClient()} />);
}

const today = { date: "2026-11-28", timezone: "Europe/Budapest" };
const withStock = { ...meal("Gulyásleves"), stock_photo: stockPhoto };

function todayWith(m: ReturnType<typeof meal>) {
  return [...signedIn(), http.get(`${API}/dormitories/:id/menus/today`, () => HttpResponse.json({ ...today, menus: [menu(today.date, [m])] }))];
}

describe("stock photo on cards", () => {
  it("shows the internet photo with its badge only after it loaded", async () => {
    server.use(...todayWith(withStock));
    renderAt(`/d/${DORM}`);
    const img = await screen.findByRole("img", { name: "Gulyásleves" });
    expect(img).toHaveAttribute("src", stockPhoto.thumb_url);
    expect(img).toHaveAttribute("referrerpolicy", "no-referrer");
    expect(img).toHaveAttribute("loading", "lazy");
    expect(img).toHaveClass("opacity-0");
    expect(screen.queryByText("Internetes fotó")).not.toBeInTheDocument();
    fireEvent.load(img);
    expect(screen.getByText("Internetes fotó")).toBeInTheDocument();
    expect(img).toHaveClass("opacity-100");
    expect(screen.getByText("Internetes fotó").closest("span")).toHaveAttribute("title", "Fotó: Jane Fotos / Unsplash");
  });

  it("shows a visible credit with both links outside the card link, only after load", async () => {
    server.use(...todayWith(withStock));
    renderAt(`/d/${DORM}`);
    const img = await screen.findByRole("img", { name: "Gulyásleves" });
    expect(screen.queryByRole("link", { name: "Jane Fotos" })).not.toBeInTheDocument();
    fireEvent.load(img);
    const author = screen.getByRole("link", { name: "Jane Fotos" });
    const page = screen.getByRole("link", { name: "Unsplash" });
    expect(author).toHaveAttribute("href", stockPhoto.author_url);
    expect(page).toHaveAttribute("href", stockPhoto.photo_url);
    for (const a of [author, page]) {
      expect(a).toHaveAttribute("target", "_blank");
      expect(a).toHaveAttribute("rel", "noopener noreferrer");
      expect(a.parentElement?.closest("a")).toBeNull();
    }
    expect(img.closest("a")).toHaveAttribute("href", `/d/${DORM}/meals/${MEAL}`);
  });

  it("shows no credit when the image fails", async () => {
    server.use(...todayWith(withStock));
    renderAt(`/d/${DORM}`);
    fireEvent.error(await screen.findByRole("img", { name: "Gulyásleves" }));
    expect(screen.queryByRole("link", { name: "Jane Fotos" })).not.toBeInTheDocument();
  });

  it("does not render images from other hosts", async () => {
    server.use(...todayWith({ ...withStock, stock_photo: { ...stockPhoto, thumb_url: "https://evil.example/x.jpg" } }));
    renderAt(`/d/${DORM}`);
    await screen.findByRole("link", { name: /Gulyásleves/ });
    expect(screen.queryByRole("img", { name: "Gulyásleves" })).not.toBeInTheDocument();
  });

  it("falls back to the placeholder when the image fails", async () => {
    server.use(...todayWith(withStock));
    renderAt(`/d/${DORM}`);
    const img = await screen.findByRole("img", { name: "Gulyásleves" });
    fireEvent.error(img);
    expect(screen.queryByRole("img", { name: "Gulyásleves" })).not.toBeInTheDocument();
    expect(screen.queryByText("Internetes fotó")).not.toBeInTheDocument();
  });

  it("prefers the user photo and labels it", async () => {
    const photo = { id: "p1", width: 800, height: 600, urls: { thumb: "/t.jpg", medium: "/m.jpg", large: "/l.jpg" }, review: { state: "approved" as const, likes: 6, dislikes: 1, my_vote: null } };
    server.use(...todayWith({ ...withStock, cover_photo: photo }));
    renderAt(`/d/${DORM}`);
    const img = await screen.findByRole("img", { name: "Gulyásleves" });
    expect(img).toHaveAttribute("src", "/m.jpg");
    fireEvent.load(img);
    expect(screen.getByText("Felhasználói fotó")).toBeInTheDocument();
  });
});

describe("stock photo on the meal page", () => {
  it("renders attribution links only for https addresses", async () => {
    const bad = { ...stockPhoto, author_url: "http://evil.example/u", photo_url: "javascript:alert(1)", license_url: "javascript:alert(2)" };
    const detail = { ...meal("Gulyásleves"), stock_photo: bad, menu: { id: "m", menu_date: "2026-11-28", meal_period: "lunch", status: "published" }, rating_open: true, rating_closes_at: null };
    server.use(...signedIn(), http.get(`${API}/dormitories/:id/meals/:mealId`, () => HttpResponse.json(detail)));
    renderAt(`/d/${DORM}/meals/${MEAL}`);
    fireEvent.load(await screen.findByRole("img", { name: "Gulyásleves" }));
    expect(screen.getByText("Jane Fotos")).toBeInTheDocument();
    expect(screen.queryByRole("link", { name: "Jane Fotos" })).not.toBeInTheDocument();
    expect(screen.queryByRole("link", { name: "Unsplash" })).not.toBeInTheDocument();
    expect(screen.queryByRole("link", { name: "Unsplash License" })).not.toBeInTheDocument();
    expect(screen.getByText("Unsplash License")).toBeInTheDocument();
  });

  it("shows the attribution with links", async () => {
    const detail = { ...withStock, menu: { id: "m", menu_date: "2026-11-28", meal_period: "lunch", status: "published" }, rating_open: true, rating_closes_at: null };
    server.use(...signedIn(), http.get(`${API}/dormitories/:id/meals/:mealId`, () => HttpResponse.json(detail)));
    renderAt(`/d/${DORM}/meals/${MEAL}`);
    const img = await screen.findByRole("img", { name: "Gulyásleves" });
    expect(img).toHaveAttribute("src", stockPhoto.image_url);
    fireEvent.load(img);
    const author = screen.getByRole("link", { name: "Jane Fotos" });
    expect(author).toHaveAttribute("href", stockPhoto.author_url);
    expect(author).toHaveAttribute("target", "_blank");
    expect(author).toHaveAttribute("rel", "noopener noreferrer");
    expect(screen.getByRole("link", { name: "Unsplash" })).toHaveAttribute("href", stockPhoto.photo_url);
  });
});

describe("moderator photo dialog", () => {
  const menuHandler = http.get(`${API}/dormitories/:id/menus`, ({ request }) =>
    HttpResponse.json({ data: [menu(new URL(request.url).searchParams.get("from") ?? "", [meal("Rántott csirke", "Főétel")])] }),
  );

  function editor(extra: RequestHandler[]) {
    server.use(metaHandler(false, true), ...signedIn("moderator"), http.get(`${API}/dormitories/:id`, () => HttpResponse.json(dormitory(true))), menuHandler, ...extra);
    renderAt(`/d/${DORM}/admin/menus`);
  }

  it("searches and sets the chosen photo", async () => {
    const bodies: unknown[] = [];
    const queries: string[] = [];
    editor([
      http.get(`${API}/dormitories/:id/stock-photos/search`, ({ request }) => {
        queries.push(new URL(request.url).searchParams.get("q") ?? "");
        return HttpResponse.json({ data: [{ ...stockPhoto, source_id: "abc123", unsplash_id: "abc123" }] });
      }),
      http.put(`${API}/dormitories/:id/stock-photos`, async ({ request }) => {
        bodies.push(await request.json());
        return HttpResponse.json({ dish_name: "Rántott csirke", status: "chosen", photo: stockPhoto, updated_at: "2026-11-28T10:00:00Z" });
      }),
    ]);
    await userEvent.click(await screen.findByRole("button", { name: "Internetes fotó: Rántott csirke" }));
    const dialog = await screen.findByRole("dialog");
    expect(within(dialog).getByLabelText("Keresés")).toHaveValue("Rántott csirke");
    await userEvent.click(await within(dialog).findByRole("button", { name: /Jane Fotos/ }));
    expect(await screen.findByText("Fotó beállítva.")).toBeInTheDocument();
    expect(queries).toEqual(["Rántott csirke"]);
    expect(bodies).toEqual([{ dish_name: "Rántott csirke", mode: "photo", source: "unsplash", source_id: "abc123" }]);
  });

  it("shows the rate limit message and can turn the photo off", async () => {
    const bodies: unknown[] = [];
    editor([
      http.get(`${API}/dormitories/:id/stock-photos/search`, () => apiError(429, "rate_limited")),
      http.put(`${API}/dormitories/:id/stock-photos`, async ({ request }) => {
        bodies.push(await request.json());
        return HttpResponse.json({ dish_name: "Rántott csirke", status: "none", photo: null, updated_at: "2026-11-28T10:00:00Z" });
      }),
    ]);
    await userEvent.click(await screen.findByRole("button", { name: "Internetes fotó: Rántott csirke" }));
    const dialog = await screen.findByRole("dialog");
    // The source's hourly budget is used up: the message names the source and suggests another.
    expect(await within(dialog).findByText(/keresési kerete erre az órára elfogyott/)).toBeInTheDocument();
    await userEvent.click(within(dialog).getByRole("button", { name: "Ne legyen internetes fotó" }));
    await screen.findByText(/nem jelenik meg internetes fotó/);
    expect(bodies).toEqual([{ dish_name: "Rántott csirke", mode: "none" }]);
  });

  it.each([
    [403, "feature_disabled", /ki van kapcsolva/],
    [503, "service_unavailable", /átmenetileg nem érhető el/],
  ] as const)("shows the %i message in the dialog", async (status, code, text) => {
    editor([http.get(`${API}/dormitories/:id/stock-photos/search`, () => apiError(status, code))]);
    await userEvent.click(await screen.findByRole("button", { name: "Internetes fotó: Rántott csirke" }));
    expect(await within(await screen.findByRole("dialog")).findByText(text)).toBeInTheDocument();
  });

  it("hides the action when the instance does not offer internet photos", async () => {
    server.use(...signedIn("moderator"), http.get(`${API}/dormitories/:id`, () => HttpResponse.json(dormitory(true))), menuHandler);
    renderAt(`/d/${DORM}/admin/menus`);
    await screen.findByText("Rántott csirke");
    expect(screen.queryByRole("button", { name: /Internetes fotó/ })).not.toBeInTheDocument();
  });
});

describe("dormitory setting", () => {
  const label = /^Internetes fotók az étel képe helyett/;
  it("is shown when the instance offers internet photos", async () => {
    server.use(metaHandler(false, true), ...signedIn("admin"), http.get(`${API}/dormitories/:id`, () => HttpResponse.json(dormitory(true))));
    renderAt(`/d/${DORM}/admin/settings`);
    expect(await screen.findByRole("checkbox", { name: label })).toBeChecked();
  });

  it("is hidden when stock_photos_available is false", async () => {
    server.use(...signedIn("admin"), http.get(`${API}/dormitories/:id`, () => HttpResponse.json(dormitory(true))));
    renderAt(`/d/${DORM}/admin/settings`);
    await screen.findByRole("checkbox", { name: /Fotók engedélyezése/ });
    expect(screen.queryByRole("checkbox", { name: label })).not.toBeInTheDocument();
  });
});
