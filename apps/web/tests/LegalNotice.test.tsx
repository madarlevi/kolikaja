// SPDX-License-Identifier: AGPL-3.0-only
// Copyright (C) 2026 madarlevi
import "@/i18n";
import { QueryClientProvider } from "@tanstack/react-query";
import { render, screen } from "@testing-library/react";
import { http, HttpResponse } from "msw";
import { describe, expect, it } from "vitest";
import { createQueryClient } from "@/app/App";
import { LegalNotice } from "@/components/LegalNotice";
import { API, server } from "./server";

function metaWith(legal: Record<string, string | null>) {
  return http.get(`${API}/meta`, () =>
    HttpResponse.json({
      name: "KoliKaja",
      api_version: "v1",
      server_version: "0.2.0",
      license: "AGPL-3.0-only",
      source_code_url: "https://github.com/madarlevi/kolikaja",
      dormitory_creation: "global_admins",
      limits: { photo_max_bytes: 1, photo_content_types: [], password_min_length: 12, password_max_length: 128 },
      legal: { privacy_policy_url: null, terms_url: null, trademarks_url: null, operator_contact: null, ...legal },
    }),
  );
}

function renderNotice() {
  render(
    <QueryClientProvider client={createQueryClient()}>
      <LegalNotice />
    </QueryClientProvider>,
  );
}

describe("LegalNotice", () => {
  it("shows copyright and the licence links", async () => {
    server.use(metaWith({}));
    renderNotice();
    expect(screen.getByText("Copyright (C) 2026 madarlevi")).toBeInTheDocument();
    expect(screen.getByRole("link", { name: /Licenc \(/ })).toHaveAttribute("href", "/LICENSE.txt");
    expect(screen.getByRole("link", { name: /licencei/ })).toHaveAttribute("href", "/third-party-licenses.txt");
    expect(await screen.findByRole("link", { name: "Forráskód" })).toHaveAttribute("href", "https://github.com/madarlevi/kolikaja");
  });

  it("renders only http(s) operator links", async () => {
    server.use(metaWith({ privacy_policy_url: "javascript:alert(1)", terms_url: "https://example.org/terms" }));
    renderNotice();
    expect(await screen.findByRole("link", { name: "Felhasználási feltételek" })).toHaveAttribute("href", "https://example.org/terms");
    expect(screen.queryByRole("link", { name: "Adatvédelmi tájékoztató" })).not.toBeInTheDocument();
  });
});
