<!-- SPDX-License-Identifier: AGPL-3.0-only -->
<!-- Copyright (C) 2026 madarlevi -->

# Third-party licences

KoliKaja itself is licensed under the GNU Affero General Public License v3.0 only (see
[LICENSE](LICENSE)). The API binaries (`api`, `migrate`, `admin`) link the third-party Go
modules below. The full licence texts are shipped in the API container image under
`/usr/share/doc/kolikaja/licenses/` (collected at build time by `deploy/docker/api.Dockerfile`
from the modules that are actually linked) and, the same way, in the FreeBSD release archives
under `doc/licenses/` (`deploy/freebsd/build-dist.sh`; installed into the jail as
`/usr/share/doc/kolikaja/`).

This list was compiled from `go list -deps ./cmd/...` and the licence files in the module cache
on 2026-11-28 (updated 2026-12-01). Update it whenever `apps/api/go.mod` changes. This is a list of notices, not legal
advice.

## Go modules linked into the API binaries

| Module | Version | Licence | Source |
|---|---|---|---|
| github.com/go-chi/chi/v5 | v5.5.0 | MIT | https://github.com/go-chi/chi |
| github.com/golang-jwt/jwt/v5 | v5.3.1 | MIT | https://github.com/golang-jwt/jwt |
| github.com/golang-migrate/migrate/v4 | v4.20.1 | MIT | https://github.com/golang-migrate/migrate |
| github.com/google/uuid | v1.6.0 | BSD-3-Clause | https://github.com/google/uuid |
| github.com/jackc/pgx/v5 | v5.13.0 | MIT | https://github.com/jackc/pgx |
| github.com/jackc/pgerrcode | v0.0.0-20220416144525-469b46aa5efa | MIT | https://github.com/jackc/pgerrcode |
| github.com/jackc/pgpassfile | v1.0.0 | MIT | https://github.com/jackc/pgpassfile |
| github.com/jackc/pgservicefile | v0.0.0-20240606120523-5a60cdf6a761 | MIT | https://github.com/jackc/pgservicefile |
| github.com/jackc/puddle/v2 | v2.2.3 | MIT | https://github.com/jackc/puddle |
| github.com/kr/text | v0.2.0 (indirect, not linked into the binaries) | MIT | https://github.com/kr/text |
| github.com/rogpeppe/go-internal | v1.16.0 (indirect, not linked into the binaries) | BSD-3-Clause | https://github.com/rogpeppe/go-internal |
| golang.org/x/crypto | v0.59.0 | BSD-3-Clause (with PATENTS grant) | https://go.googlesource.com/crypto |
| golang.org/x/image | v0.48.0 | BSD-3-Clause (with PATENTS grant) | https://go.googlesource.com/image |
| golang.org/x/text | v0.44.0 | BSD-3-Clause (with PATENTS grant) | https://go.googlesource.com/text |
| golang.org/x/sync | v0.25.0 | BSD-3-Clause (with PATENTS grant) | https://go.googlesource.com/sync |
| golang.org/x/sys | v0.50.0 | BSD-3-Clause (with PATENTS grant) | https://go.googlesource.com/sys |
| Go standard library (including `time/tzdata`) | go1.27.4 | BSD-3-Clause (with PATENTS grant) | https://go.dev |

Test-only dependency (not in the binaries): gopkg.in/yaml.v3 (MIT and Apache-2.0).

## Container base image

The API image is built on `gcr.io/distroless/static-debian12:nonroot`, which contains Debian
packages under their own licences; their copyright files are in the image under
`/usr/share/doc/`. The `postgres:17-alpine` image (PostgreSQL License) is pulled by the operator
from Docker Hub and is not redistributed by this project. The FreeBSD install (T-77) contains no
base system: the operator's host downloads the FreeBSD base system and the PostgreSQL 17 package
from the FreeBSD project's servers, and this project does not redistribute them.

## Web app (bundled into the JavaScript and fonts served to browsers)

The web app (`apps/web`) bundles the npm packages below, their runtime dependencies and the code that Tailwind CSS
(preflight and generated CSS), Vite (module preload helper) and Rolldown (runtime helpers) inject into the
output (92 packages on 2026-11-29: 89 MIT, 1 ISC, 1 0BSD, 1 OFL-1.1). `npm run build` writes the full licence
texts of every bundled package to `third-party-licenses.txt`; the server publishes it at
`/third-party-licenses.txt` and copies `LICENSE` next to it (served as `/LICENSE.txt`); and the About section and the
login and registration pages link to both (docs/DECISIONS.md T-60). Direct dependencies:

| Package | Version | Licence | Source |
|---|---|---|---|
| @fontsource-variable/inter (Inter typeface) | 5.3.0 | OFL-1.1 | https://github.com/fontsource/font-files |
| @tanstack/react-query | 5.108.4 | MIT | https://github.com/TanStack/query |
| i18next | 27.2.10 | MIT | https://github.com/i18next/i18next |
| lucide-react | 1.83.0 | ISC | https://github.com/lucide-icons/lucide |
| openapi-fetch | 0.17.0 | MIT | https://github.com/openapi-ts/openapi-typescript |
| radix-ui | 1.8.1 | MIT | https://github.com/radix-ui/primitives |
| react, react-dom | 19.3.1 | MIT | https://github.com/facebook/react |
| react-i18next | 18.0.3 | MIT | https://github.com/i18next/react-i18next |
| react-router | 8.5.3 | MIT | https://github.com/remix-run/react-router |
| rolldown (runtime helpers only, via Vite) | 1.3.4 | MIT | https://github.com/rolldown/rolldown |
| tailwindcss (injected CSS only) | 4.3.5 | MIT | https://github.com/tailwindlabs/tailwindcss |
| vite (module preload helper only) | 8.4.0 | MIT | https://github.com/vitejs/vite |

Apart from the code Tailwind CSS, Vite and Rolldown inject into the output, build and test tools (the
rest of Vite, Rolldown and Tailwind CSS with their dependencies, TypeScript, ESLint, Vitest, Testing Library, MSW,
openapi-typescript) are not shipped; their licences are in `apps/web/node_modules` after
`npm ci`. The `node:24-alpine` and `golang:1.27.4-alpine` images are only used to build the web app and
the Go binaries and are not part of the published image.

## Website (`site/`, GitHub Pages)

The website ships the Inter typeface (`@fontsource-variable/inter` 5.3.0, SIL Open Font License 1.1,
`site/assets/fonts/OFL.txt`, https://github.com/rsms/inter) and inline SVG paths of Lucide icons (`lucide-react`
1.83.0, ISC with MIT portions from Feather, https://lucide.dev). Their notices are in `site/THIRD_PARTY.txt`, which is published with the site.

## Internet photos (Unsplash, optional)

When an operator sets `UNSPLASH_ACCESS_KEY` (docs/DECISIONS.md T-69), dish images without a user photo come from
Unsplash. They are not shipped with KoliKaja and not covered by its licence: clients load them directly from
`images.unsplash.com` under the [Unsplash License](https://unsplash.com/license) and the Unsplash API Guidelines,
and show the photographer and Unsplash with links wherever an image appears.
