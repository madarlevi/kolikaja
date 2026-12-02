// SPDX-License-Identifier: AGPL-3.0-only
// Copyright (C) 2026 madarlevi
//
// User photos (T-71): upload, votes, reports, notifications and the moderation queue.
import "@/i18n";
import { render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http, HttpResponse, type RequestHandler } from "msw";
import { describe, expect, it } from "vitest";
import type { Schemas } from "@/api/client";
import { App, createQueryClient } from "@/app/App";
import { createTestRouter } from "@/app/router";
import { API, apiError, DORM, meal, MEAL, menu, server, signedIn, stockPhoto, user } from "./server";

function renderAt(path: string) {
  render(<App router={createTestRouter(path)} queryClient={createQueryClient()} />);
}

const OTHER = "0190a000-0000-7000-8000-0000000000u2";
const PHOTO = "0190a000-0000-7000-8000-0000000000p1";

const review = (over: Partial<Schemas["PhotoReview"]> = {}): Schemas["PhotoReview"] => ({ state: "trial", likes: 1, dislikes: 0, my_vote: null, ...over });
const ref = (rev = review()): Schemas["PhotoRef"] => ({ id: PHOTO, width: 800, height: 600, urls: { thumb: "/t.jpg", medium: "/m.jpg", large: "/l.jpg" }, review: rev });
const userRef = (id: string, name: string): Schemas["UserRef"] => ({ id, display_name: name, avatar: null, deleted: false });
const photo = (authorId = OTHER, rev = review(), id = PHOTO): Schemas["Photo"] => ({
  id,
  meal_id: MEAL,
  author: userRef(authorId, authorId === user.id ? "Teszt Tag" : "Másik Tag"),
  status: "ready",
  width: 800,
  height: 600,
  urls: { thumb: "/t.jpg", medium: "/m.jpg", large: "/l.jpg" },
  created_at: "2026-11-28T10:00:00Z",
  permissions: { can_edit: false, can_delete: authorId === user.id, can_report: authorId !== user.id },
  review: rev,
});

const detail = (over: Record<string, unknown> = {}) => ({
  ...meal("Gulyásleves"),
  menu: { id: "m", menu_date: "2026-11-28", meal_period: "lunch", status: "published" },
  rating_open: true,
  rating_closes_at: null,
  ...over,
});

function mealPage(handlers: RequestHandler[], over: Record<string, unknown> | (() => Record<string, unknown>) = {}) {
  server.use(...signedIn(), http.get(`${API}/dormitories/:id/meals/:mealId`, () => HttpResponse.json(detail(typeof over === "function" ? over() : over))), ...handlers);
  renderAt(`/d/${DORM}/meals/${MEAL}`);
}

const listOf = (...items: Schemas["Photo"][]) => http.get(`${API}/dormitories/:id/meals/:mealId/photos`, () => HttpResponse.json({ data: items, next_cursor: null }));
const jpeg = (name = "etel.jpg", type = "image/jpeg") => new File([new Uint8Array(16)], name, { type });

describe("photo upload", () => {
  it("uploads the file with the CSRF header and thanks the user", async () => {
    document.cookie = "kk_csrf=tok123";
    const seen: { csrf: string | null; name: string | null } = { csrf: null, name: null };
    mealPage([
      http.post(`${API}/dormitories/:id/meals/:mealId/photos`, async ({ request }) => {
        seen.csrf = request.headers.get("x-csrf-token");
        expect(request.headers.get("content-type")).toMatch(/^multipart\/form-data; boundary=/);
        seen.name = /name="file"; filename="([^"]+)"/.exec(await request.text())?.[1] ?? null;
        return HttpResponse.json(photo(user.id), { status: 201 });
      }),
    ]);
    const input = await screen.findByLabelText("Fotó feltöltése");
    expect(input).toHaveAttribute("capture", "environment");
    expect(input).toHaveAttribute("accept", "image/jpeg,image/png,image/webp");
    await userEvent.upload(input, jpeg());
    expect(await screen.findByText(/Köszönjük! A fotódról néhány tag szavaz/)).toBeInTheDocument();
    expect(seen).toEqual({ csrf: "tok123", name: "etel.jpg" });
  });

  it("is not offered when ratings are closed or photos are turned off", async () => {
    mealPage([], { rating_open: false });
    await screen.findByRole("heading", { name: "Fotók" });
    expect(screen.queryByLabelText("Fotó feltöltése")).not.toBeInTheDocument();
  });

  it("shows the upload block message on 403 photo_upload_blocked", async () => {
    mealPage([http.post(`${API}/dormitories/:id/meals/:mealId/photos`, () => apiError(403, "photo_upload_blocked"))]);
    await userEvent.upload(await screen.findByLabelText("Fotó feltöltése"), jpeg());
    expect(await screen.findByText(/A fotófeltöltés átmenetileg tiltva van/)).toBeInTheDocument();
  });

  it("rejects a too large file in the browser without sending it", async () => {
    let posts = 0;
    mealPage([
      http.post(`${API}/dormitories/:id/meals/:mealId/photos`, () => {
        posts += 1;
        return apiError(413, "payload_too_large");
      }),
    ]);
    const big = jpeg();
    Object.defineProperty(big, "size", { value: 11 * 1024 * 1024 });
    await userEvent.upload(await screen.findByLabelText("Fotó feltöltése"), big);
    expect(await screen.findByText(/A fájl túl nagy \(legfeljebb 10 MB lehet\)/)).toBeInTheDocument();
    expect(posts).toBe(0);
  });

  it("rejects an unsupported type in the browser", async () => {
    mealPage([]);
    const user2 = userEvent.setup({ applyAccept: false });
    await user2.upload(await screen.findByLabelText("Fotó feltöltése"), jpeg("x.gif", "image/gif"));
    expect(await screen.findByText(/Ez a fájltípus nem támogatott/)).toBeInTheDocument();
  });

  it.each([
    [409, "rating_closed", /már nem lehet fotót feltölteni/],
    [413, "payload_too_large", /A fájl túl nagy\.$/],
    [415, "unsupported_media_type", /Ez a fájltípus nem támogatott/],
    [422, "image_rejected", /nem tudtuk feldolgozni/],
    [429, "rate_limited", /Túl sok feltöltés/],
  ] as const)("explains the server answer %i", async (status, code, text) => {
    mealPage([http.post(`${API}/dormitories/:id/meals/:mealId/photos`, () => apiError(status, code))]);
    await userEvent.upload(await screen.findByLabelText("Fotó feltöltése"), jpeg());
    expect(await screen.findByText(text)).toBeInTheDocument();
  });
});

describe("photo votes", () => {
  it("votes on a photo in its trial and undoes the vote by clicking again", async () => {
    const calls: string[] = [];
    let cover = review();
    mealPage(
      [
        http.get(`${API}/dormitories/:id/meals/:mealId/photos`, () => HttpResponse.json({ data: [photo(OTHER, cover)], next_cursor: null })),
        http.put(`${API}/dormitories/:id/photos/:photoId/my-vote`, async ({ request }) => {
          const { value } = (await request.json()) as { value: string };
          calls.push(`PUT ${value}`);
          cover = review({ likes: 2, my_vote: "like" });
          return HttpResponse.json(cover);
        }),
        http.delete(`${API}/dormitories/:id/photos/:photoId/my-vote`, () => {
          calls.push("DELETE");
          cover = review();
          return new HttpResponse(null, { status: 204 });
        }),
      ],
      () => ({ cover_photo: ref(cover) }),
    );
    expect(await screen.findByText("Új fotó – tetszik?")).toBeInTheDocument();
    const [like] = screen.getAllByRole("button", { name: "Tetszik" });
    expect(like).toHaveTextContent("1");
    await userEvent.click(like as HTMLElement);
    await waitFor(() => expect(screen.getAllByRole("button", { name: "Tetszik" })[0]).toHaveAttribute("aria-pressed", "true"));
    expect(screen.getAllByRole("button", { name: "Tetszik" })[0]).toHaveTextContent("2");
    await userEvent.click(screen.getAllByRole("button", { name: "Tetszik" })[0] as HTMLElement);
    await waitFor(() => expect(screen.getAllByRole("button", { name: "Tetszik" })[0]).toHaveAttribute("aria-pressed", "false"));
    expect(screen.getAllByRole("button", { name: "Tetszik" })[0]).toHaveTextContent("1");
    expect(calls).toEqual(["PUT like", "DELETE"]);
  });

  it("shows smaller vote buttons for an approved photo and no prompt", async () => {
    mealPage([listOf(photo(OTHER, review({ state: "approved", likes: 8 })))], { cover_photo: ref(review({ state: "approved", likes: 8 })) });
    await screen.findAllByRole("button", { name: "Nem tetszik" });
    expect(screen.queryByText("Új fotó – tetszik?")).not.toBeInTheDocument();
  });

  it("offers no vote on the user's own photo", async () => {
    mealPage([listOf(photo(user.id))], { cover_photo: ref() });
    expect(await screen.findByText("Te")).toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "Tetszik" })).not.toBeInTheDocument();
    expect(screen.queryByText("Új fotó – tetszik?")).not.toBeInTheDocument();
  });

  it("lists gallery photos with author and review state", async () => {
    mealPage([listOf(photo(OTHER, review({ state: "declined" })))]);
    expect(await screen.findByRole("img", { name: "Fotó, feltöltő: Másik Tag" })).toHaveAttribute("src", "/t.jpg");
    expect(screen.getByText("Elutasítva")).toBeInTheDocument();
  });
});

describe("reports", () => {
  const today = { date: "2026-11-28", timezone: "Europe/Budapest" };
  const todayWith = (m: Schemas["MealSummary"]) => [
    ...signedIn(),
    http.get(`${API}/dormitories/:id/menus/today`, () => HttpResponse.json({ ...today, menus: [menu(today.date, [m])] })),
  ];

  async function report(bodies: unknown[], answer: () => Response = () => HttpResponse.json({}, { status: 201 })) {
    server.use(
      http.post(`${API}/dormitories/:id/reports`, async ({ request }) => {
        bodies.push(await request.json());
        return answer();
      }),
    );
    await userEvent.click(await screen.findByRole("button", { name: "Jelentés" }));
    const dialog = await screen.findByRole("dialog");
    expect(within(dialog).getByRole("radio", { name: "Nem ide való" })).toBeChecked();
    return dialog;
  }

  it("reports a user photo from the card", async () => {
    server.use(...todayWith({ ...meal("Gulyásleves"), cover_photo: ref() }));
    renderAt(`/d/${DORM}`);
    const bodies: unknown[] = [];
    const dialog = await report(bodies);
    await userEvent.click(within(dialog).getByRole("radio", { name: "Spam" }));
    await userEvent.type(within(dialog).getByLabelText("Részletek"), "reklám");
    await userEvent.click(within(dialog).getByRole("button", { name: "Jelentés küldése" }));
    expect(await screen.findByText(/a moderátorok megkapták a jelentést/)).toBeInTheDocument();
    expect(bodies).toEqual([{ target_type: "photo", target_id: PHOTO, reason: "spam", details: "reklám" }]);
  });

  it("reports an internet photo as stock_photo with the meal id", async () => {
    server.use(...todayWith({ ...meal("Gulyásleves"), stock_photo: stockPhoto }));
    renderAt(`/d/${DORM}`);
    const bodies: unknown[] = [];
    const dialog = await report(bodies);
    await userEvent.click(within(dialog).getByRole("button", { name: "Jelentés küldése" }));
    await waitFor(() => expect(bodies).toHaveLength(1));
    expect(bodies).toEqual([{ target_type: "stock_photo", target_id: MEAL, reason: "not_suitable" }]);
  });

  it("reports the internet photo on the meal page", async () => {
    mealPage([], { stock_photo: stockPhoto });
    const bodies: unknown[] = [];
    const dialog = await report(bodies);
    await userEvent.click(within(dialog).getByRole("button", { name: "Jelentés küldése" }));
    await waitFor(() => expect(bodies).toEqual([{ target_type: "stock_photo", target_id: MEAL, reason: "not_suitable" }]));
  });

  it("tells the user when the photo was already reported", async () => {
    server.use(...todayWith({ ...meal("Gulyásleves"), cover_photo: ref() }));
    renderAt(`/d/${DORM}`);
    const dialog = await report([], () => apiError(409, "already_reported"));
    await userEvent.click(within(dialog).getByRole("button", { name: "Jelentés küldése" }));
    expect(await within(dialog).findByText("Ezt már jelentetted.")).toBeInTheDocument();
  });
});

describe("notifications", () => {
  const note = (id: string, kind: Schemas["Notification"]["kind"], over: Partial<Schemas["Notification"]> = {}): Schemas["Notification"] => ({
    id,
    kind,
    dormitory_id: DORM,
    payload: { meal_id: MEAL, meal_name: "Gulyásleves" },
    occurrences: 1,
    occurred_at: "2026-11-28T10:00:00Z",
    read_at: null,
    ...over,
  });

  it("shows the unread count on the bell", async () => {
    server.use(...signedIn(), http.get(`${API}/me/notifications/unread-count`, () => HttpResponse.json({ count: 3 })), http.get(`${API}/dormitories/:id/menus/today`, () => HttpResponse.json({ date: "2026-11-28", timezone: "Europe/Budapest", menus: [] })));
    renderAt(`/d/${DORM}`);
    const bell = await screen.findByRole("link", { name: "Értesítések, 3 olvasatlan" });
    expect(bell).toHaveAttribute("href", "/notifications");
    expect(within(bell).getByTestId("unread-badge")).toHaveTextContent("3");
  });

  it("lists readable texts with links and marks everything read", async () => {
    let unread = 2;
    let markedAll = 0;
    server.use(
      ...signedIn(),
      http.get(`${API}/me/notifications/unread-count`, () => HttpResponse.json({ count: unread })),
      http.get(`${API}/me/notifications`, () =>
        HttpResponse.json({
          data: [note("n1", "photo.approved"), note("n2", "photo.upload_blocked"), note("n3", "moderation.report_created", { payload: { report_id: "r1" } })],
          next_cursor: null,
        }),
      ),
      http.post(`${API}/me/notifications/read-all`, () => {
        markedAll += 1;
        unread = 0;
        return new HttpResponse(null, { status: 204 });
      }),
    );
    renderAt("/notifications");
    expect(await screen.findByText("A fotód elfogadták: Gulyásleves")).toBeInTheDocument();
    expect(screen.getByText(/A fotófeltöltésed átmenetileg tiltva lett/)).toBeInTheDocument();
    expect(screen.getByRole("link", { name: /A fotód elfogadták/ })).toHaveAttribute("href", `/d/${DORM}/meals/${MEAL}`);
    expect(screen.getByRole("link", { name: /Új bejelentés érkezett/ })).toHaveAttribute("href", `/d/${DORM}/admin/reports`);
    await userEvent.click(await screen.findByRole("button", { name: "Mind olvasott" }));
    await waitFor(() => expect(markedAll).toBe(1));
    await waitFor(() => expect(screen.getByRole("button", { name: "Mind olvasott" })).toBeDisabled());
    await waitFor(() => expect(screen.getByRole("link", { name: "Értesítések" })).toBeInTheDocument());
  });

  it("marks one notification read", async () => {
    const reads: string[] = [];
    server.use(
      ...signedIn(),
      http.get(`${API}/me/notifications`, () => HttpResponse.json({ data: [note("n1", "photo.declined")], next_cursor: null })),
      http.post(`${API}/me/notifications/:id/read`, ({ params }) => {
        reads.push(String(params.id));
        return new HttpResponse(null, { status: 204 });
      }),
    );
    renderAt("/notifications");
    await userEvent.click(await screen.findByRole("button", { name: "Megjelölés olvasottként" }));
    await waitFor(() => expect(reads).toEqual(["n1"]));
  });
});

describe("report queue", () => {
  const openPhoto: Schemas["Report"] = {
    id: "r1",
    dormitory_id: DORM,
    reporter: userRef(OTHER, "Jelentő Jani"),
    target_type: "photo",
    target_id: PHOTO,
    subject_user: userRef(OTHER, "Feltöltő Fanni"),
    reason: "not_suitable",
    details: "Ez nem leves",
    content_snapshot: null,
    status: "open",
    resolution: null,
    resolution_note: null,
    resolved_by: null,
    resolved_at: null,
    escalated_at: null,
    created_at: "2026-11-28T10:00:00Z",
  };
  const openStock: Schemas["Report"] = { ...openPhoto, id: "r2", target_type: "stock_photo", target_id: MEAL, details: null, reason: "inappropriate" };

  function queue(resolved: unknown[]) {
    server.use(
      ...signedIn("moderator"),
      http.get(`${API}/dormitories/:id/reports`, ({ request }) => {
        const open = new URL(request.url).searchParams.get("status") === "open";
        return HttpResponse.json({ data: open ? [openPhoto, openStock] : [], next_cursor: null });
      }),
      http.get(`${API}/dormitories/:id/photos/:photoId`, () => HttpResponse.json(photo())),
      http.get(`${API}/dormitories/:id/meals/:mealId`, () => HttpResponse.json(detail({ stock_photo: stockPhoto }))),
      http.get(`${API}/dormitories/:id/sanctions`, () =>
        HttpResponse.json({
          data: [
            {
              id: "s1",
              user: userRef(OTHER, "Tiltott Teri"),
              dormitory_id: DORM,
              kind: "photo_upload_block",
              reason: "auto",
              report_id: null,
              starts_at: "2026-11-28T10:00:00Z",
              ends_at: "2026-12-28T10:00:00Z",
              created_by: userRef(OTHER, "x"),
              created_at: "2026-11-28T10:00:00Z",
              revoked_at: null,
              revoked_by: null,
              revoke_reason: null,
              active: true,
            },
          ],
          next_cursor: null,
        }),
      ),
      http.post(`${API}/dormitories/:id/reports/:reportId/resolve`, async ({ request, params }) => {
        resolved.push({ id: params.reportId, ...((await request.json()) as object) });
        return HttpResponse.json({ ...openPhoto, status: "resolved" });
      }),
    );
    renderAt(`/d/${DORM}/admin/reports`);
  }

  it("shows previews and removes or keeps the reported content", async () => {
    const resolved: unknown[] = [];
    queue(resolved);
    expect(await screen.findByText("Ez nem leves")).toBeInTheDocument();
    expect(screen.getAllByText("Nem ide való").length).toBeGreaterThan(0);
    expect(await screen.findByRole("img", { name: "A bejelentett fotó" })).toHaveAttribute("src", "/t.jpg");
    expect(await screen.findByRole("img", { name: "A bejelentett internetes fotó" })).toHaveAttribute("src", stockPhoto.thumb_url);
    // Internet photos carry their credit (author, source, licence) in the queue too.
    expect(screen.getByRole("link", { name: stockPhoto.author_name })).toHaveAttribute("href", stockPhoto.author_url);
    expect(screen.getAllByRole("link", { name: "Gulyásleves" })).toHaveLength(2);
    expect(screen.getAllByText(/Bejelentő: Jelentő Jani · Érintett: Feltöltő Fanni/)).toHaveLength(2);

    const items = screen.getAllByRole("listitem").filter((li) => li.textContent?.includes("Bejelentő:"));
    await userEvent.click(within(items[0] as HTMLElement).getByRole("button", { name: "Eltávolítás" }));
    await waitFor(() => expect(resolved).toContainEqual({ id: "r1", resolution: "content_removed" }));
    await userEvent.click(within(items[1] as HTMLElement).getByRole("button", { name: "Rendben, marad" }));
    await waitFor(() => expect(resolved).toContainEqual({ id: "r2", resolution: "dismissed" }));
  });

  it("opens the internet photo chooser for a stock photo report", async () => {
    queue([]);
    await userEvent.click(await screen.findByRole("button", { name: "Internetes fotó cseréje" }));
    expect(await screen.findByRole("dialog")).toHaveTextContent("Internetes fotó: Gulyásleves");
  });

  it("lifts a photo upload block", async () => {
    const revokes: unknown[] = [];
    server.use(
      http.post(`${API}/dormitories/:id/sanctions/:sanctionId/revoke`, async ({ request, params }) => {
        revokes.push({ id: params.sanctionId, ...((await request.json()) as object) });
        return HttpResponse.json({});
      }),
    );
    queue([]);
    expect(await screen.findByText("Tiltott Teri")).toBeInTheDocument();
    await userEvent.click(screen.getByRole("button", { name: "Feloldás" }));
    await waitFor(() => expect(revokes).toEqual([{ id: "s1", reason: "Feloldva a moderátor által." }]));
  });
});
