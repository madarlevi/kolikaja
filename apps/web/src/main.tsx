// SPDX-License-Identifier: AGPL-3.0-only
// Copyright (C) 2026 madarlevi
import "@fontsource-variable/inter";
import "./index.css";
import "./i18n";
import { StrictMode } from "react";
import { createRoot } from "react-dom/client";
import { App } from "./app/App";

const root = document.getElementById("root");
if (root) {
  createRoot(root).render(
    <StrictMode>
      <App />
    </StrictMode>,
  );
}
