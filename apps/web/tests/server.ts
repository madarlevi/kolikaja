// SPDX-License-Identifier: AGPL-3.0-only
// Copyright (C) 2026 madarlevi
//
// MSW server and contract-shaped test fixtures (tests only; never shipped).
import { http, HttpResponse } from "msw";
import { setupServer } from "msw/node";
import type { Schemas } from "@/api/client";

export const API = `${window.location.origin}/api/v1`;
export const DORM = "0190a000-0000-7000-8000-000000000001";
export const MEAL = "0190a000-0000-7000-8000-0000000000a1";

export const user: Schemas["CurrentUser"] = {
  id: "0190a000-0000-7000-8000-0000000000u1",
  email: "tag@example.test",
  display_name: "Teszt Tag",
  locale: "hu",
  avatar: null,
  is_global_admin: false,
  notification_settings: {} as Schemas["NotificationSettings"],
  restriction: null,
  created_at: "2026-11-01T10:00:00Z",
  password_changed_at: null,
};

export function membership(role: Schemas["DormitoryRole"] = "member"): Schemas["Membership"] {
  return {
    dormitory: {
      id: DORM,
      slug: "teszt-kollegium",
      name: "Teszt Kollégium",
      city: "Budapest",
      description: null,
      visibility: "private",
      join_policy: "invite_only",
      member_count: 3,
      is_member: true,
    },
    role,
    is_trusted_reviewer: false,
    joined_at: "2026-11-01T10:00:00Z",
    restriction: null,
  };
}

export const stats: Schemas["MealStats"] = {
  rating_count: 4,
  rating_average: 3.5,
  rating_distribution: [0, 1, 1, 1, 1],
  trusted_rating_count: 0,
  trusted_rating_average: null,
  recommended_count: 0,
  not_recommended_count: 0,
};

export function meal(name: string, category: string | null = "Leves"): Schemas["MealSummary"] {
  return {
    id: MEAL,
    menu_id: "0190a000-0000-7000-8000-0000000000m1",
    category: category ? { id: `cat-${category}`, name: category, position: 0 } : null,
    name,
    description: null,
    allergens: ["celery"],
    allergen_note: null,
    position: 0,
    stats,
    my_rating: null,
    my_recommendation: null,
    comment_count: 0,
    photo_count: 0,
    cover_photo: null,
    cover_mode: "auto",
    stock_photo: null,
  };
}

export function menu(date: string, meals: Schemas["MealSummary"][]): Schemas["Menu"] {
  return {
    id: "0190a000-0000-7000-8000-0000000000m1",
    dormitory_id: DORM,
    menu_date: date,
    meal_period: "lunch",
    title: null,
    note: null,
    status: "published",
    published_at: "2026-11-27T08:00:00Z",
    meals,
    created_at: "2026-11-27T08:00:00Z",
    updated_at: "2026-11-27T08:00:00Z",
  };
}

/** A meal detail (published lunch, ratings open) for the meal page. */
export function mealDetail(name: string, extra: Partial<Schemas["MealDetail"]> = {}): Schemas["MealDetail"] {
  return {
    ...meal(name),
    menu: { id: "m", menu_date: "2026-11-28", meal_period: "lunch", status: "published" },
    rating_open: true,
    rating_closes_at: null,
    ...extra,
  } as Schemas["MealDetail"];
}

export const stockPhoto: Schemas["StockPhoto"] = {
  source: "unsplash",
  image_url: "https://images.unsplash.com/photo-1?w=1080",
  thumb_url: "https://images.unsplash.com/photo-1?w=400",
  width: 4000,
  height: 3000,
  color: "#aa5522",
  author_name: "Jane Fotos",
  author_url: "https://unsplash.com/@jane?utm_source=kolikaja&utm_medium=referral",
  license_name: "Unsplash License",
  license_url: "https://unsplash.com/license",
  photo_url: "https://unsplash.com/photos/abc?utm_source=kolikaja&utm_medium=referral",
};

export function dormitory(stockPhotosEnabled = true): Schemas["Dormitory"] {
  const m = membership("admin").dormitory;
  return {
    id: m.id,
    slug: m.slug,
    name: m.name,
    description: null,
    city: m.city,
    address: null,
    visibility: "private",
    join_policy: "invite_only",
    timezone: "Europe/Budapest",
    settings: { comments_enabled: true, photos_enabled: true, user_photo_uploads_enabled: true, stock_photos_enabled: stockPhotosEnabled, stock_photo_sources: ["unsplash"], rating_window_days: null },
    member_count: 3,
    created_at: "2026-11-01T10:00:00Z",
    updated_at: "2026-11-01T10:00:00Z",
    my_membership: null,
  };
}

export function apiError(status: number, code: Schemas["ErrorCode"], requestId = "req-test-1") {
  return HttpResponse.json({ error: { code, message: code, request_id: requestId } }, { status });
}

/** Instance metadata; `setup_required` is false by default. */
export function metaHandler(setupRequired: boolean | (() => boolean) = false, stockPhotosAvailable = false) {
  return http.get(`${API}/meta`, () =>
    HttpResponse.json({
      name: "KoliKaja",
      api_version: "v1",
      server_version: "0.2.0",
      license: "AGPL-3.0-only",
      source_code_url: "https://github.com/madarlevi/kolikaja",
      stock_photos_available: stockPhotosAvailable,
      stock_photo_sources_available: stockPhotosAvailable ? ["unsplash"] : [],
      setup_required: typeof setupRequired === "function" ? setupRequired() : setupRequired,
      dormitory_creation: "global_admins",
      legal: { privacy_policy_url: null, terms_url: null, trademarks_url: null, operator_contact: null },
      limits: { photo_max_bytes: 10 * 1024 * 1024, photo_content_types: ["image/jpeg", "image/png", "image/webp"], password_min_length: 12, password_max_length: 128 },
    }),
  );
}

/** Handlers for a signed-in member of one dormitory. */
export function signedIn(role: Schemas["DormitoryRole"] = "member") {
  return [
    http.get(`${API}/me`, () => HttpResponse.json(user)),
    http.get(`${API}/me/dormitories`, () => HttpResponse.json({ data: [membership(role)] })),
  ];
}

/** Background requests every signed-in view makes; tests override them with server.use. */
export const baseHandlers = [
  http.get(`${API}/me/notifications/unread-count`, () => HttpResponse.json({ count: 0 })),
  http.get(`${API}/dormitories/:id/meals/:mealId/photos`, () => HttpResponse.json({ data: [], next_cursor: null })),
  http.get(`${API}/dormitories/:id`, () => HttpResponse.json(dormitory(true))),
  http.get(`${API}/dormitories/:id/meals/:mealId/comments`, () => HttpResponse.json({ data: [], next_cursor: null })),
  http.get(`${API}/me/dormitories/:id/preferences`, () => HttpResponse.json({ hidden_meal_periods: [] })),
];

export const server = setupServer(metaHandler(), ...baseHandlers);
