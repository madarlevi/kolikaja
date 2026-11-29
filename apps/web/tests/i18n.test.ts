// SPDX-License-Identifier: AGPL-3.0-only
// Copyright (C) 2026 madarlevi
import { describe, expect, it } from "vitest";
import en from "@/i18n/en.json";
import hu from "@/i18n/hu.json";

function keys(obj: unknown, prefix = ""): string[] {
  if (typeof obj !== "object" || obj === null) return [prefix];
  return Object.entries(obj).flatMap(([k, v]) => keys(v, prefix ? `${prefix}.${k}` : k));
}

describe("i18n resources", () => {
  it("hu and en have the same keys", () => {
    expect(keys(en).sort()).toEqual(keys(hu).sort());
  });

  it("uses the exact Hungarian rating labels (docs/DECISIONS.md)", () => {
    expect(hu.rating.label).toEqual({
      "1": "Le se menj",
      "2": "Ha nem vagy éhenhalás szélén, hagyd",
      "3": "Ehető, ha nincs más",
      "4": "Amúgy eskü nem olyan szar",
      "5": "Már határozottan ehetőnek nevezhető",
    });
  });

  it("has a message for every API error code", async () => {
    const { readFileSync } = await import("node:fs");
    const { resolve } = await import("node:path");
    const schema = readFileSync(resolve(process.cwd(), "src/api/schema.d.ts"), "utf8");
    const line = schema.split(/\r?\n/).find((l) => l.trim().startsWith("ErrorCode:")) ?? "";
    const codes = [...line.matchAll(/"([a-z_]+)"/g)].map((m) => m[1]);
    expect(codes.length).toBeGreaterThan(10);
    for (const code of codes) {
      expect(Object.keys(hu.error), code).toContain(code);
    }
  });
});
