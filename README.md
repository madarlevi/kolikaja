<!-- SPDX-License-Identifier: AGPL-3.0-only -->
<!-- Copyright (C) 2026 madarlevi -->

# KoliKaja

**Website: [madarlevi.github.io/kolikaja](https://madarlevi.github.io/kolikaja/)** (GitHub Pages) · mirror on GitLab Pages: [madarlevi.gitlab.io/kolikaja](https://madarlevi.gitlab.io/kolikaja/)

KoliKaja is a self-hostable menu and community rating platform for dormitories
(kollégiumok). Residents see today's and this week's menu of their dormitory and rate each
meal with one tap on a five-step scale:

| | |
|---|---|
| 1 | Le se menj |
| 2 | Ha nem vagy éhenhalás szélén, hagyd |
| 3 | Ehető, ha nincs más |
| 4 | Amúgy eskü nem olyan szar |
| 5 | Már határozottan ehetőnek nevezhető |

One server can host many dormitories. Menus, ratings and other content of a dormitory are
visible only to its members, and the server checks membership on every request; public
dormitories appear in the directory with their name and description.

This repository holds the Go API, the web app, the database migrations, the Docker Compose
setup, the FreeBSD jail installer, the OpenAPI contract and the documentation. One container serves the web app and the
API on **one port**, like most self-hosted applications: open it in a browser, or point the mobile apps
at the same address. The mobile apps live in separate repositories:

- **Android**: [madarlevi/kolikaja-android](https://github.com/madarlevi/kolikaja-android)
- **iOS**: [madarlevi/kolikaja-ios](https://github.com/madarlevi/kolikaja-ios) (no app yet)

> **Status: early preview (0.x).** It is not ready for production use. What works today:
> the web app (Hungarian and English, dark and light theme), accounts (register, log in,
> sessions with refresh-token rotation, log out), the dormitory directory, joining public
> dormitories and joining with invitation codes, daily and weekly menus, meal details, ratings,
> recommendations and meal statistics, and dormitory administration in the web app (weekly menu
> editor, meal categories, members and roles, invitation codes, API keys, dormitory settings).
> Menus normally arrive from the dormitory's own menu application through the
> [menu integration API](docs/integration/menu-api.md). Comments, photos, moderation,
> announcements, notifications and the iOS app come in later versions. Other operations in the
> [API contract](docs/api/openapi.yaml) answer `404` until they are implemented.

## Install (Docker)

You need Docker with the Compose plugin, version 2.24 or newer (Docker Desktop on Windows and macOS,
or Docker Engine with `docker compose` on Linux). The image is built for `linux/amd64` and
`linux/arm64` (for example a 64-bit ARM home server), so there is nothing to build. It is published in
three places; choose one and use its `image:` line in step 3:

<details open>
<summary><b>GitHub Container Registry</b> (default): <code>ghcr.io/madarlevi/kolikaja:latest</code></summary>

Built by GitHub Actions from [github.com/madarlevi/kolikaja](https://github.com/madarlevi/kolikaja), the
primary repository. This is the line in the file below:

```yaml
    image: ghcr.io/madarlevi/kolikaja:latest
```
</details>

<details>
<summary><b>Docker Hub</b>: <code>madarlevi/kolikaja:latest</code></summary>

The same image, published to [hub.docker.com/r/madarlevi/kolikaja](https://hub.docker.com/r/madarlevi/kolikaja)
by the same GitHub workflow. Replace the `image:` line in step 3 with:

```yaml
    image: madarlevi/kolikaja:latest
```
</details>

<details>
<summary><b>GitLab Container Registry</b>: <code>registry.gitlab.com/madarlevi/kolikaja:latest</code></summary>

Built independently by GitLab CI from the backup at
[gitlab.com/madarlevi/kolikaja](https://gitlab.com/madarlevi/kolikaja) (`:edge` follows `main`, release tags
give `:X.Y.Z`, `:X.Y` and `:latest`). Replace the `image:` line in step 3 with:

```yaml
    image: registry.gitlab.com/madarlevi/kolikaja:latest
```
</details>


1. Create a folder, for example `kolikaja`.
2. In it, create a file called `docker-compose.yml`.
3. Paste this into it:

   ```yaml
   services:
     kolikaja:
       image: ghcr.io/madarlevi/kolikaja:latest
       container_name: kolikaja
       env_file:
         - path: .env
           required: false
       environment:
         - TZ=Europe/Budapest
         # - PUBLIC_BASE_URL=https://kolikaja.example.org  #optional: the public https address behind a reverse proxy
       volumes:
         - kolikaja-data:/data
         - kolikaja-db-socket:/run/postgresql
       ports:
         - 8080:8080
       depends_on:
         kolikaja-db:
           condition: service_healthy
       restart: unless-stopped

     kolikaja-db:
       image: postgres:17-alpine
       container_name: kolikaja-db
       environment:
         - POSTGRES_USER=kolikaja
         - POSTGRES_HOST_AUTH_METHOD=trust
       command: postgres -c listen_addresses=
       network_mode: none
       volumes:
         - kolikaja-db:/var/lib/postgresql/data
         - kolikaja-db-socket:/var/run/postgresql
       healthcheck:
         test: ["CMD", "pg_isready", "-U", "kolikaja"]
         interval: 5s
         timeout: 5s
         retries: 30
       restart: unless-stopped

   volumes:
     kolikaja-data:
     kolikaja-db:
     kolikaja-db-socket:
   ```

   (The same file is [`docker-compose.yml`](docker-compose.yml) in this repository.)
4. Optional: put settings into a file called `.env` in the same folder, one `NAME=value` per line, for
   example an Unsplash key for more internet photos (`UNSPLASH_ACCESS_KEY=…`). All settings are in
   [`deploy/env.example`](deploy/env.example). Without a `.env` everything runs with the defaults.
5. Run `docker compose up -d` in that folder.
6. Open **http://&lt;this computer's address&gt;:8080** (on the same computer: http://localhost:8080)
   and create the **administrator account**. Done.

Then create your dormitory in the web app (**Kollégiumok → Új kollégium**) and invite people.
The same port serves the API under `/api/v1` for the Android and iOS apps and for the
dormitory's menu software; use the same address there.

**Why there is no password in the file:** the database container has no network at all
(`network_mode: none`) and PostgreSQL listens on no port (`listen_addresses=` is empty), so nobody
can connect to it over the network. Only the `kolikaja`
container (through the socket in the shared `kolikaja-db-socket` volume) and people with Docker
access on this host can reach it. The key that signs logins is generated on the first start into the
`kolikaja-data` volume. All data stays in the three Docker volumes.

**First start and security:** until the administrator account exists, whoever opens the web app
first can create it, and registration is closed. Create the account right after the first start,
before you share the address. Open it by the IP address (or `localhost`) for this step; a public
domain name only works once it is set as `PUBLIC_BASE_URL`. Port 8080 is reachable from your network. Do not start it on a host
that the internet can reach before the administrator account exists; on such a host publish the
port as `- 127.0.0.1:8080:8080` until then. For access from the internet see
[Running a server for real users](#running-a-server-for-real-users).

Check that it is running: `curl http://localhost:8080/readyz` returns
`{"status":"ok","checks":{"database":"ok"}}`.

### Demo data, more administrators

For testing, create the public demo dormitory **Demó Kollégium** with lunch menus for this week
and next week (the given account becomes its administrator):

```sh
docker compose exec kolikaja /app/admin demo-data --owner-email you@example.com
```

The demo menus are fictional and carry no allergen data. Running the command again only adds
missing menus. To give another registered account global administrator rights:
`docker compose exec kolikaja /app/admin promote --email someone@example.com`.

As a dormitory administrator you find everything under **Kezelés** (Manage):

| Tab | What you can do |
|---|---|
| Heti menü (weekly menu) | Add, correct, publish or unpublish menus and meals, day by day |
| Kategóriák (categories) | Meal groups such as Leves, A menü, Desszert, and their order |
| Tagok (members) | Search members, change roles (member, moderator, administrator), mark trusted reviewers, remove members |
| Meghívók (invitations) | Create invitation codes (`XXXX-XXXX-XXXX-XXXX`, shown once) with expiry and use limit; revoke them |
| API-kulcsok (API keys) | Keys for the dormitory's menu application (see below) |
| Beállítások (settings) | Name, description, visibility, joining, time zone, rating period; delete the dormitory |

Moderators see the menu, category and member tabs. Members never see the admin area, and
the server enforces every rule again.

### Sending menus from a menu application

The usual way to fill the menu is automatic: the dormitory's menu software sends the week to
`POST /api/v1/dormitories/{id}/menus/import` with an API key (created under
**Kezelés → API-kulcsok**, permission `menus:write`). The import is idempotent: sending the same
week again updates it and keeps the ratings of unchanged dishes. The request format, error codes,
limits and examples (curl, Python) are in **[docs/integration/menu-api.md](docs/integration/menu-api.md)**.

## Install (FreeBSD jails)

KoliKaja also runs on FreeBSD 14 and 15 (amd64, arm64) in two jails built like the Compose stack: the app
in jail `kolikaja` (uid 65532, port 8080) and PostgreSQL 17 in jail `kolikaja-db` without any network,
connected through a shared socket directory. Data lives outside the jails in `/var/db/kolikaja`, like the
Docker volumes, and the optional settings file `/usr/local/etc/kolikaja/kolikaja.env` takes the same
settings as `.env`. Every release (from v0.7.0) has an archive per architecture; as root on the host:

```sh
v=v0.7.0 a=amd64                           # a=arm64 on 64-bit ARM (uname -p: aarch64)
fetch https://github.com/madarlevi/kolikaja/releases/download/$v/kolikaja-$v-freebsd-$a.tar.gz
fetch https://github.com/madarlevi/kolikaja/releases/download/$v/kolikaja-$v-freebsd-$a.tar.gz.sha256
sha256sum -c kolikaja-$v-freebsd-$a.tar.gz.sha256
tar -xzf kolikaja-$v-freebsd-$a.tar.gz
sh kolikaja-$v-freebsd-$a/kolikaja-jail.sh install
```

Then open `http://<server>:8080` and create the first administrator. The same script does updates
(`update` from the new release's archive), `status`, `logs`, `restart`, `admin promote --email ...`,
`psql` and `backup <file>`. Everything else, the Docker-to-jail command table and the options (for
example a separate address for the jail) are in **[deploy/freebsd/README.md](deploy/freebsd/README.md)**.
CI installs it in real FreeBSD 14.5 and 15.1 virtual machines and runs the same smoke test as the
Docker stack.

## Android app

Choose where to get the app:

<details open>
<summary><b>GitHub</b>: debug APK from GitHub Actions</summary>

Open the latest successful run of the
[Android CI workflow](https://github.com/madarlevi/kolikaja-android/actions/workflows/ci.yml) and download
the `kolikaja-debug-apk` artifact. You need to be signed in to GitHub. The artifact is a ZIP file with the
APK inside.
</details>

<details>
<summary><b>GitLab</b>: debug APK from GitLab CI</summary>

Open the latest passed `main` pipeline of the backup at
[gitlab.com/madarlevi/kolikaja-android/-/pipelines](https://gitlab.com/madarlevi/kolikaja-android/-/pipelines?ref=main),
choose the `android` job and download its artifacts (a ZIP file with the APK and the licence files).
</details>

<details>
<summary><b>F-Droid</b>: coming later</summary>

The app is prepared for F-Droid (store texts in `fastlane/`, build metadata in the Android repository's
[`docs/FDROID.md`](https://github.com/madarlevi/kolikaja-android/blob/main/docs/FDROID.md)). F-Droid asks for
about three months of development before it includes a new app, so it will be submitted again later.
</details>

Then:

1. Install it on the phone. Copy the APK to the device and open it, and allow installing from
   this source when Android asks. Or use `adb install app-debug.apk`.
2. On the first screen enter the server address:
   - Phone on the same Wi-Fi: `http://<the server's LAN IP>:8080` (for example
     `http://192.168.1.20:8080`). Allow incoming connections on port 8080 in the server's
     firewall if it has one. The test setup uses plain HTTP, so do this on a network you trust.
   - Android emulator on the same computer: `http://10.0.2.2:8080`
3. Register or log in, join a dormitory (for example the demo dormitory) and rate today's
   meals.

The debug build accepts plain `http://` addresses so it can reach a test server on your
network. Release builds will require `https://`.

## Configuration

Nothing needs to be configured. To change a setting, add it under `environment:` of the
`kolikaja` service and run `docker compose up -d` again. Useful settings (the full list is in
[`deploy/env.example`](deploy/env.example)):

| Variable | Default | Meaning |
|---|---|---|
| `PUBLIC_BASE_URL` | `http://localhost:8080` | Public address of the instance; set it to your `https://` address behind a reverse proxy (enables HSTS and `Secure` cookies). LAN addresses work without it |
| `INSTANCE_NAME` | `KoliKaja` | Name shown in the apps |
| `DORMITORY_CREATION` | `global_admins` | `all_users` lets every user create dormitories |
| `TRUSTED_PROXIES` | empty | CIDR ranges of reverse proxies whose `X-Forwarded-For` header is trusted |
| `PRIVACY_POLICY_URL`, `TERMS_URL`, `TRADEMARKS_URL`, `OPERATOR_CONTACT` | empty | Your legal links and contact, shown in the apps |
| `SOURCE_CODE_URL` | this repository | Where users can get the source code. Change it if you run a modified version (AGPL-3.0) |
| `STOCK_PHOTO_SOURCES` | all | Internet photo sources the server may use for dishes without a user photo, comma-separated: `wikimedia`, `openverse`, `unsplash`, `pexels`, `pixabay`; `none` turns internet photos (and every outgoing request) off. Unsplash, Pexels and Pixabay are used only with their key, so by default Wikimedia Commons and Openverse are used without any key. The server sends dish names (and moderators' search words) to the sources; photos other than Unsplash are downloaded once and served by your server, so the sources do not see your visitors. Each dormitory can choose and order its sources or switch internet photos off. Name the sources you use in your privacy policy. **Upgrading:** from v0.6.0 dish names are also sent to Wikimedia Commons and Openverse by default; set `STOCK_PHOTO_SOURCES=none` to turn outgoing photo searches off, and name the sources in your privacy policy. From v0.6.1 the automatic photos chosen before v0.6.0 are searched again once (T-75); they reappear over the following hours |
| `UNSPLASH_ACCESS_KEY` | empty | Your [Unsplash API](https://unsplash.com/developers) access key. Adds Unsplash as a source (images load directly from Unsplash, which then sees the visitors' IP addresses). Keep the key private (it can also be read from a file with `UNSPLASH_ACCESS_KEY_FILE`) |
| `UNSPLASH_REQUESTS_PER_HOUR` | `40` | Unsplash request budget of the server: set it a little below your Unsplash application's limit (demo applications get 50 an hour; after Unsplash approves production access, 1000 an hour, so for example `950`). Half is reserved for moderators' searches; the background search uses the other half |
| `UNSPLASH_APP_NAME` | `kolikaja` | Application name for the Unsplash attribution links |
| `PEXELS_API_KEY` | empty | Your [Pexels API](https://www.pexels.com/api/) key; adds Pexels as a source (or `PEXELS_API_KEY_FILE`) |
| `PIXABAY_API_KEY` | empty | Your [Pixabay API](https://pixabay.com/api/docs/) key; adds Pixabay as a source, safe search on (or `PIXABAY_API_KEY_FILE`) |
| `WIKIMEDIA_REQUESTS_PER_HOUR`, `OPENVERSE_REQUESTS_PER_HOUR`, `PEXELS_REQUESTS_PER_HOUR`, `PIXABAY_REQUESTS_PER_HOUR` | `200`, `4`, `150`, `100` | Request budget of the server per source (1–5000); moderators may use at most half. Openverse allows about 100 anonymous requests a day |
| `PHOTO_DECODE_MEMORY_MB` | `256` | Memory the server may use for decoding photos at the same time (64–2048). Larger values allow bigger or more simultaneous uploads; a photo that alone needs more is refused |
| `GOMEMLIMIT` | none | Go runtime soft memory limit; recommended: about `PHOTO_DECODE_MEMORY_MB` plus 256 MiB, for example `GOMEMLIMIT=512MiB` |
| `PHOTO_UPLOAD_CONCURRENCY` | `4` | Photo uploads received or processed at the same time (1–64, at most 2 per user); more get "try again in a few seconds" |
| `PHOTO_MAX_BYTES` | `10485760` (10 MiB) | Largest accepted photo upload (1–25 MiB). Members' meal photos are stored in the `kolikaja-data` volume as JPEG copies without metadata (location, camera) |

To use another host port, change the left side of the port mapping, for example `- 8090:8080`.
To pin a version instead of following the newest release, change the image tag, for example
`ghcr.io/madarlevi/kolikaja:0.3.0` (`edge` follows the newest state of `main`). The same image is also
published as `docker.io/madarlevi/kolikaja` (Docker Hub) and `registry.gitlab.com/madarlevi/kolikaja`
(GitLab backup); any of them works in the `image:` line.

## Running a server for real users

This preview is meant for testing. Before you let real users in from the internet:

- **Use HTTPS.** Put a TLS reverse proxy (for example Caddy or nginx) in front of port 8080, set
  `PUBLIC_BASE_URL=https://kolikaja.example.org` (your address) and `TRUSTED_PROXIES` to the
  proxy's address range. Publish the port only to the proxy, for example `- 127.0.0.1:8080:8080`
  when the proxy runs on the same machine: ports published by Docker bypass host firewalls such
  as ufw.
- **Back up** the database regularly:

  ```sh
  docker compose exec -T kolikaja-db pg_dump -U kolikaja -Fc kolikaja > kolikaja-$(date +%F).dump
  ```

  Keep the `kolikaja-data` volume as well (`docker volume ls`): it holds the login signing key.
- **Updates:** `docker compose pull && docker compose up -d`. Database migrations run
  automatically when the new version starts.
- Logs: `docker compose logs -f kolikaja`. The API is designed not to log passwords, tokens or
  other secrets.
- Stop: `docker compose down`. `docker compose down -v` **deletes all data**.

To build the image yourself from a clone of this repository (development or a modified version):
`docker compose -f docker-compose.yml -f docker-compose.build.yml up -d --build`.
If you modify the code and let users reach it over a network, AGPL section 13 requires you to
offer them your modified source: set `SOURCE_CODE_URL` (under `environment:`) to a URL where that
source is available. Unmodified builds can keep the default.

Before opening an instance to other people, also review the data protection duties that apply
to you as its operator, and fill in the legal links (`PRIVACY_POLICY_URL`, `TERMS_URL`,
`OPERATOR_CONTACT`).

Allergen information is entered by dormitory staff and may be wrong; users should always
confirm it with the food provider.

## Mirrors

GitHub is the primary home of the code. Backups with their own CI, container registry and website live on
GitLab: https://gitlab.com/madarlevi/kolikaja (and `kolikaja-android`, `kolikaja-ios`), website
https://madarlevi.gitlab.io/kolikaja/.

## Development

| Path | Content |
|---|---|
| `apps/api/` | Go API (chi, pgx, PostgreSQL 17, golang-migrate); see `apps/api/CLAUDE.md` |
| `apps/web/` | Web app (React, TypeScript, Vite, Tailwind CSS, TanStack Query); see `apps/web/CLAUDE.md` |
| `docs/integration/` | Guides for integrations (menu import API) |
| `apps/api/migrations/` | SQL migrations (embedded into the binaries) |
| `docs/api/openapi.yaml` | OpenAPI 3.1 contract (the source of truth for the apps) |
| `docs/api/authz-matrix.md` | Generated authorization matrix, one row per operation |
| `docs/` | Architecture, decisions, progress, security plan, design |
| `deploy/` | Dockerfile (builds the web app into the image), optional settings, smoke test |

Common commands (from `apps/api`):

```sh
go test ./...                      # unit tests; database tests are skipped
KOLIKAJA_TEST_DATABASE_URL=postgres://user:pass@localhost:5432/kolikaja_test?sslmode=disable \
  go test -p 1 ./tests/...         # database, authorization and API flow tests
```

Web app (from `apps/web`, Node.js 24):

```sh
npm ci --ignore-scripts
npm run dev        # http://localhost:5173, proxies /api to a local API on :8080
npm run lint && npm run typecheck && npm run test && npm run build
```

To serve a local build from the Go server, set `WEB_DIR=../web/dist` when running `go run ./cmd/api`.

The database tests reset the schema, so they only run against a database whose name ends with
`_test`, `_ci` or `_it`. CI (GitHub Actions) runs the unit and database tests, golangci-lint,
gosec, govulncheck, Semgrep, CodeQL, gitleaks, the contract lint, the authorization matrix
check, the web app's lint, typecheck, tests and build, the Docker Compose smoke test, an
injection payload harness and an OWASP ZAP baseline scan.

## Security

Please report vulnerabilities privately as described in [SECURITY.md](SECURITY.md).

## License

KoliKaja is free software under the GNU Affero General Public License v3.0 only
(`AGPL-3.0-only`); see [LICENSE](LICENSE). If you run a modified version and let users interact
with it over a network, section 13 of the AGPL requires you to offer them its source code;
`SOURCE_CODE_URL` tells the apps where to find it. If you distribute copies (for example
container images or binaries), sections 4–6 apply. Third-party components and their licences
are listed in [THIRD_PARTY_LICENSES.md](THIRD_PARTY_LICENSES.md); the web app also serves the
licences of its bundled components at `/third-party-licenses.txt`.

Copyright (C) 2026 madarlevi.

## Trademarks

The AGPL licenses the code, not the name "KoliKaja". The rules for the name will be published
in a separate trademark policy; they do not restrict any right the AGPL grants. Forks are
welcome under a different name.
