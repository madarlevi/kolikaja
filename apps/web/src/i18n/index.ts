// SPDX-License-Identifier: AGPL-3.0-only
// Copyright (C) 2026 madarlevi
import i18n from "i18next";
import { initReactI18next } from "react-i18next";
import { readPref, writePref } from "@/lib/storage";
import en from "./en.json";
import hu from "./hu.json";

export const LOCALES = ["hu", "en"] as const;
export type AppLocale = (typeof LOCALES)[number];

function initialLocale(): AppLocale {
  const stored = readPref("kolikaja.locale");
  if (stored === "hu" || stored === "en") return stored;
  return "hu";
}

void i18n.use(initReactI18next).init({
  resources: { hu: { translation: hu }, en: { translation: en } },
  lng: initialLocale(),
  fallbackLng: "hu",
  interpolation: { escapeValue: false },
  returnNull: false,
});

document.documentElement.lang = i18n.language;

export function setLocale(locale: AppLocale): void {
  void i18n.changeLanguage(locale);
  document.documentElement.lang = locale;
  writePref("kolikaja.locale", locale);
}

export default i18n;
