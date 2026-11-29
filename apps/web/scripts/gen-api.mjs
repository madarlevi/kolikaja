// SPDX-License-Identifier: AGPL-3.0-only
// Copyright (C) 2026 madarlevi
//
// Regenerates src/api/schema.d.ts from the OpenAPI contract (contract first, CLAUDE.md).
// CI runs it and fails when the committed file differs.
import { writeFileSync } from "node:fs";
import { dirname, join } from "node:path";
import { fileURLToPath, pathToFileURL } from "node:url";
import openapiTS, { astToString } from "openapi-typescript";

const root = join(dirname(fileURLToPath(import.meta.url)), "..");
const spec = pathToFileURL(join(root, "..", "..", "docs", "api", "openapi.yaml"));
const ast = await openapiTS(spec);
const header =
  "// SPDX-License-Identifier: AGPL-3.0-only\n" +
  "// Copyright (C) 2026 madarlevi\n" +
  "// Generated from docs/api/openapi.yaml by scripts/gen-api.mjs (openapi-typescript). Do not edit.\n\n";
writeFileSync(join(root, "src", "api", "schema.d.ts"), header + astToString(ast));
console.log("src/api/schema.d.ts regenerated");
