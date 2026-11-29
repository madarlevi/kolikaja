// SPDX-License-Identifier: AGPL-3.0-only
// Copyright (C) 2026 madarlevi
import "@/i18n";
import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it, vi } from "vitest";
import { RatingControl } from "@/features/menus/RatingControl";

describe("RatingControl", () => {
  it("is a radio group of five values with the full labels", () => {
    render(<RatingControl value={4} onChange={() => {}} />);
    const radios = screen.getAllByRole("radio");
    expect(radios).toHaveLength(5);
    expect(screen.getByRole("radio", { name: "1 – Le se menj" })).toBeInTheDocument();
    expect(screen.getByRole("radio", { name: "4 – Amúgy eskü nem olyan szar" })).toHaveAttribute("aria-checked", "true");
    expect(screen.getByText("Amúgy eskü nem olyan szar")).toBeInTheDocument();
  });

  it("saves with one click and ignores the selected value", async () => {
    const onChange = vi.fn();
    render(<RatingControl value={2} onChange={onChange} />);
    await userEvent.click(screen.getByRole("radio", { name: /^5 – / }));
    await userEvent.click(screen.getByRole("radio", { name: /^2 – / }));
    expect(onChange).toHaveBeenCalledTimes(1);
    expect(onChange).toHaveBeenCalledWith(5);
  });

  it("moves focus with the arrow keys and selects with Enter", async () => {
    const onChange = vi.fn();
    render(<RatingControl value={null} onChange={onChange} />);
    const first = screen.getByRole("radio", { name: /^1 – / });
    first.focus();
    await userEvent.keyboard("{ArrowRight}{ArrowRight}");
    expect(screen.getByRole("radio", { name: /^3 – / })).toHaveFocus();
    await userEvent.keyboard("{Enter}");
    expect(onChange).toHaveBeenCalledWith(3);
  });

  it("is disabled with the reason shown", () => {
    render(<RatingControl value={null} onChange={() => {}} disabled disabledReason="Az értékelési idő lejárt." />);
    for (const radio of screen.getAllByRole("radio")) expect(radio).toBeDisabled();
    expect(screen.getByText("Az értékelési idő lejárt.")).toBeInTheDocument();
  });
});
