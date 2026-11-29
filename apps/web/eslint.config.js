// SPDX-License-Identifier: AGPL-3.0-only
// Copyright (C) 2026 madarlevi
import js from "@eslint/js";
import globals from "globals";
import reactHooks from "eslint-plugin-react-hooks";
import security from "eslint-plugin-security";
import tseslint from "typescript-eslint";

export default tseslint.config(
  { ignores: ["dist", "node_modules", "src/api/schema.d.ts", "scripts"] },
  {
    files: ["**/*.{ts,tsx}"],
    extends: [js.configs.recommended, ...tseslint.configs.strict, security.configs.recommended],
    languageOptions: { ecmaVersion: 2023, globals: globals.browser },
    plugins: { "react-hooks": reactHooks },
    rules: {
      ...reactHooks.configs.recommended.rules,
      // TypeScript types the keys of every Record/array lookup as closed unions or numbers; the
      // rule cannot see types and flags each lookup (docs/DECISIONS.md T-58). Other rules stay on.
      "security/detect-object-injection": "off",
      "no-restricted-syntax": [
        "error",
        {
          selector: "CallExpression[callee.name='fetch']",
          message: "Use the generated API client in src/api (apps/web/CLAUDE.md).",
        },
      ],
      "no-restricted-properties": [
        "error",
        { object: "localStorage", property: "setItem", message: "Use src/lib/storage.ts (non-sensitive values only)." },
      ],
    },
  },
  {
    files: ["src/api/**", "src/lib/storage.ts", "tests/**"],
    rules: { "no-restricted-syntax": "off", "no-restricted-properties": "off" },
  },
);
