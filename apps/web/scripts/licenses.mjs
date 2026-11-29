// SPDX-License-Identifier: AGPL-3.0-only
// Copyright (C) 2026 madarlevi
//
// Writes dist/third-party-licenses.txt: the licence texts of every npm package whose code can
// end up in the web bundle (runtime dependencies, their dependencies and required peers, plus
// build tools that inject code into the output), and copies the project's LICENSE to
// dist/LICENSE.txt. The bundle is served to browsers, so the notices must accompany it
// (docs/DECISIONS.md T-60). The build fails when a package has no licence file or declares a
// licence outside the allowlist, so a new dependency cannot ship unreviewed.
import { copyFileSync, existsSync, readdirSync, readFileSync, writeFileSync } from "node:fs";
import { dirname, join } from "node:path";
import { fileURLToPath } from "node:url";

const root = join(dirname(fileURLToPath(import.meta.url)), "..");
const seen = new Map();

// Permissive licences compatible with distributing an AGPL-3.0-only work.
const ALLOWED = new Set(["MIT", "ISC", "0BSD", "BSD-2-Clause", "BSD-3-Clause", "Apache-2.0", "OFL-1.1"]);

// Build tools that put their own code into the output: Tailwind CSS (preflight and generated
// CSS), Vite (module preload helper) and Rolldown, Vite's bundler (runtime helpers).
const ALSO_BUNDLED = ["tailwindcss", "vite", "rolldown"];

// Packages that declare their licence in package.json and README but ship no licence file.
// Reviewed by hand for the exact version; the standard text is added with the author.
const DECLARED_ONLY = { "react-remove-scroll-bar@2.3.8": "MIT" };
const MIT_TEXT = `Permission is hereby granted, free of charge, to any person obtaining a copy of this software and
associated documentation files (the "Software"), to deal in the Software without restriction, including
without limitation the rights to use, copy, modify, merge, publish, distribute, sublicense, and/or sell
copies of the Software, and to permit persons to whom the Software is furnished to do so, subject to the
following conditions:

The above copyright notice and this permission notice shall be included in all copies or substantial
portions of the Software.

THE SOFTWARE IS PROVIDED "AS IS", WITHOUT WARRANTY OF ANY KIND, EXPRESS OR IMPLIED, INCLUDING BUT NOT
LIMITED TO THE WARRANTIES OF MERCHANTABILITY, FITNESS FOR A PARTICULAR PURPOSE AND NONINFRINGEMENT. IN NO
EVENT SHALL THE AUTHORS OR COPYRIGHT HOLDERS BE LIABLE FOR ANY CLAIM, DAMAGES OR OTHER LIABILITY, WHETHER
IN AN ACTION OF CONTRACT, TORT OR OTHERWISE, ARISING FROM, OUT OF OR IN CONNECTION WITH THE SOFTWARE OR THE
USE OR OTHER DEALINGS IN THE SOFTWARE.`;

function authorName(pkg) {
  const a = typeof pkg.author === "string" ? pkg.author : (pkg.author?.name ?? "");
  // "Name <e-mail> (url)" -> "Name"; the result goes into a plain-text file.
  return a.split(/[<(]/)[0].trim();
}

function repository(pkg) {
  const r = typeof pkg.repository === "string" ? pkg.repository : (pkg.repository?.url ?? pkg.homepage ?? "");
  return r.replace(/^git\+/, "").replace(/\.git$/, "");
}

function resolvePackage(name, fromDir) {
  let dir = fromDir;
  for (;;) {
    const candidate = join(dir, "node_modules", name);
    if (existsSync(join(candidate, "package.json"))) return candidate;
    const parent = dirname(dir);
    if (parent === dir) return null;
    dir = parent;
  }
}

function visit(name, fromDir, deep = true) {
  const dir = resolvePackage(name, fromDir);
  if (!dir) return; // optional dependency not installed for this platform
  const pkg = JSON.parse(readFileSync(join(dir, "package.json"), "utf8"));
  const id = `${pkg.name}@${pkg.version}`;
  if (seen.has(id)) return;
  const files = readdirSync(dir).filter((f) => /^(licen[cs]e|copying|notice)/i.test(f));
  const texts = files.map((f) => readFileSync(join(dir, f), "utf8").trim());
  if (texts.length === 0 && DECLARED_ONLY[id] === "MIT" && pkg.license === "MIT") {
    texts.push(
      `(No licence file in the package; package.json and README declare MIT. Source: ${repository(pkg)})\n\n` +
        `Copyright (c) ${authorName(pkg)}\n\n${MIT_TEXT}`,
    );
  }
  seen.set(id, { license: pkg.license ?? "UNKNOWN", source: repository(pkg), texts });
  if (!deep) return;
  for (const dep of Object.keys(pkg.dependencies ?? {})) visit(dep, dir);
  for (const dep of Object.keys(pkg.peerDependencies ?? {})) {
    if (!pkg.peerDependenciesMeta?.[dep]?.optional) visit(dep, dir);
  }
}

const app = JSON.parse(readFileSync(join(root, "package.json"), "utf8"));
for (const dep of Object.keys(app.dependencies ?? {})) visit(dep, root);
// Only the tool's own injected code reaches the output, not its (build-time) dependencies.
for (const dep of ALSO_BUNDLED) visit(dep, root, false);

const problems = [];
for (const [id, v] of seen) {
  if (v.texts.length === 0) problems.push(`${id}: no licence file`);
  if (!ALLOWED.has(v.license)) problems.push(`${id}: licence ${v.license} is not on the allowlist`);
}
if (problems.length > 0) {
  console.error(`Third-party licence check failed:\n  ${problems.join("\n  ")}`);
  process.exit(1);
}

const header =
  "KoliKaja web app – third-party components\n" +
  "KoliKaja is free software: Copyright (C) 2026 madarlevi, licensed under the GNU Affero General\n" +
  "Public License version 3 only (AGPL-3.0-only); see /LICENSE.txt and the source code.\n" +
  "The web app contains the following components under their own licences.\n";
const body = [...seen]
  .sort(([a], [b]) => a.localeCompare(b))
  .map(([id, v]) => `${"=".repeat(78)}\n${id} (${v.license})${v.source ? `\n${v.source}` : ""}\n${"=".repeat(78)}\n\n${v.texts.join("\n\n")}\n`)
  .join("\n");
writeFileSync(join(root, "dist", "third-party-licenses.txt"), `${header}\n${body}`);
copyFileSync(join(root, "..", "..", "LICENSE"), join(root, "dist", "LICENSE.txt"));
console.log(`third-party-licenses.txt: ${seen.size} packages; LICENSE.txt copied`);
