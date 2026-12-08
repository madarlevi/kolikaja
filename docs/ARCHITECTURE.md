# KoliKaja – architecture

Status: written in phase 1 (2026-11-26). Sections about later phases describe the planned design;
they become binding when the phase is implemented, and this document is updated whenever the design changes.
Order of authority: `docs/DECISIONS.md` > `docs/SPEC.md` > this document.

Contents
1. Overview
2. Repository layout
3. Backend structure
4. Authentication and sessions
5. Authorization and tenant isolation
6. Data model
7. Menus, ratings and recommendations
8. Photo pipeline
9. Notifications and announcements
10. Moderation, reputation and audit
11. Rate limits, request limits and security headers
12. API contract and client generation
13. Deployment topology
14. Clients
15. Logging, privacy and telemetry
16. Licensing notes
17. Extension points (out of scope for this version)
18. Verification status and open questions
19. Continuous integration, releases and security gates

---

## 1. Overview

KoliKaja is a self-hostable, multi-tenant platform. Each dormitory is a tenant. One Go API is the only
source of truth; the web app, the Android app and the iOS app use the same versioned REST API (`/api/v1`).

```
                 ┌────────────────── docker compose (T-66) ──────────────────┐
 Browser ──HTTP(S)┤► kolikaja (Go, distroless, non-root, port 8080)           │
 (PWA)           │    ├─ /            static React build                     │
 Android ─HTTP(S)┤    ├─ /api/v1/*    API (photos stored in /data, §8)       │
 iOS ─────HTTP(S)┤    └─ /healthz, /readyz                                   │
 Integrations ───┤        │ Unix socket (shared volume)                      │
 (X-API-Key)     │        ▼                                                  │
                 │ kolikaja-db (postgres:17-alpine, no network)             │
                 └───────────────────────────────────────────────────────────┘
 TLS: terminated by the operator's reverse proxy in front of port 8080 (optional).
```

Design goals, in order: security and tenant isolation, low resource use (single small VM), maintainability,
user experience. No microservices: one API process and one database; files (photos, keys) live in the data volume.

**Repositories (D-06).** This repository (madarlevi/kolikaja) holds the API, the web app, the deployment,
the documentation and the contract. The Android app is developed in madarlevi/kolikaja-android and the iOS
app in madarlevi/kolikaja-ios; they talk to the API only through the released contract (§12, D-09).

## 2. Repository layout

```
apps/api/                  Go backend (module github.com/madarlevi/kolikaja/apps/api)
  cmd/api/                 HTTP server (wiring only); `api healthcheck` subcommand for Docker
  cmd/migrate/             migration runner (golang-migrate, migrations embedded with go:embed)
  cmd/admin/               operator CLI: promote first global admin, issue password reset token
  internal/config/         environment parsing, fail-fast validation
  internal/http/           router, middleware/ (request id, logging, recovery, security headers,
                           body limit, CORS, auth, CSRF, rate limit)
  internal/platform/       db (pgxpool), storage (S3 client), logging (slog), apierror, clock
  internal/authz/          principal, membership lookup, role checks (shared by all modules)
  internal/<module>/       auth, users, dormitories, memberships, invitations, menus, ratings,
                           recommendations, comments, photos, announcements, notifications,
                           moderation, apikeys, audit, stats, admin
                           each: handler.go, service.go, repo.go, types.go (+ _test.go)
  internal/contract/       OpenAPI loader used by tooling and test harnesses (not by the server)
  internal/authzmatrix/    generator and checker of docs/api/authz-matrix.md
  migrations/              NNNN_name.up.sql / NNNN_name.down.sql
  tools/authzmatrix/       CLI behind scripts/check-authz-matrix.sh
  tests/authz/             cross-tenant authorization tests, TestAuthz_<OperationId>
  tests/integration/       migration and schema-constraint tests against PostgreSQL
  tests/security/          SQL injection and XSS payload harness generated from the contract
apps/web/                  React + TypeScript + Vite (src/app, src/features, src/api, src/components/ui,
                           src/i18n, src/lib)
deploy/                    docker/ (Dockerfiles), freebsd/ (jail installer, T-77), proxy/ (Caddyfile),
                           scripts/ (smoke test)
docs/                      SPEC, DECISIONS, ARCHITECTURE, PROGRESS, ENVIRONMENT, SECURITY-PLAN, DESIGN,
                           LEGAL_AUDIT, api/openapi.yaml, api/authz-matrix.md
scripts/                   repository tooling (check-authz-matrix.sh; web client generation in phase 4)
.github/                   CI and release workflows, CodeQL config, Dependabot, issue and PR templates
.semgrep/                  custom Semgrep rules (SQL string building in Go and TypeScript) with tests
.zap/                      OWASP ZAP baseline rule levels
redocly.yaml               OpenAPI lint configuration (+ .redocly.lint-ignore.yaml)
```
The Android app (madarlevi/kolikaja-android, application ID `io.github.madarlevi.kolikaja`, still to be
confirmed) and the iOS app (madarlevi/kolikaja-ios) have their own repositories, documentation and CI.

## 3. Backend structure

### 3.1 Layers
`handler -> service -> repo`, dependencies point inward. Handlers parse and validate HTTP input and map
errors; services hold business rules and **all authorization decisions**; repos contain parameterized SQL
only (pgx placeholders, explicit column lists, no string building). DTOs are separate from DB rows.

### 3.2 Middleware order
request ID (server-generated) → real IP (only from `TRUSTED_PROXIES`) → structured logger → panic recovery →
security headers → body size limit → CORS → timeout → authentication (one credential type per request) →
CSRF (cookie-authenticated unsafe methods) → rate limit → handler.

### 3.3 Route groups
`/api/v1/meta`, `/api/v1/auth/*` (public or refresh-only), `/api/v1/me/*`, `/api/v1/avatars/*`,
`/api/v1/dormitories/*` (directory plus `/{dormitoryId}/...` tenant routes), `/api/v1/invitations/*`,
`/api/v1/admin/*` (global administrators only), plus `/healthz` and `/readyz` at the root.
The full list is the OpenAPI contract (§12).

### 3.4 Configuration (environment variables)
Read once at startup in `internal/config`. Missing or weak secrets stop the process with a clear message.
There are no default secrets anywhere.

| Variable | Required | Default | Notes |
|----------|----------|---------|-------|
| `KOLIKAJA_ENV` | no | `production` | `development` relaxes only `AUTH_COOKIE_SECURE` |
| `HTTP_ADDR` | no | `:8080` | |
| `PUBLIC_BASE_URL` | yes | – | e.g. `https://kolikaja.example`; used for Origin checks, JWT `iss`/`aud` |
| `DATABASE_URL` | yes | – | pgx DSN; built by Compose from `POSTGRES_*` |
| `DB_MAX_CONNS` | no | `10` | |
| `DB_STATEMENT_TIMEOUT` | no | `5s` | set per connection |
| `JWT_SECRET` | yes | – | ≥ 32 random bytes (base64); HS256 signing key |
| `JWT_SECRET_PREVIOUS` | no | – | accepted for verification only, for key rotation |
| `CSRF_SECRET` | yes | – | ≥ 32 random bytes (base64); HMAC key for CSRF tokens |
| `ACCESS_TOKEN_TTL` | no | `10m` | |
| `REFRESH_TOKEN_TTL` | no | `720h` (30 days) | idle lifetime of each refresh token |
| `SESSION_MAX_AGE` | no | `2160h` (90 days) | absolute session lifetime |
| `AUTH_COOKIE_SECURE` | no | `true` | `false` allowed only with `KOLIKAJA_ENV=development` |
| `DATA_DIR` | no | `/data` | generated keys and meal photos (`photos/`, §8); the `kolikaja-data` volume |
| `PHOTO_MAX_BYTES` | no | `10485760` | 1–25 MiB (25 MiB is also the DB check) |
| `PHOTO_DECODE_MEMORY_MB` | no | `256` | 64–2048; memory budget of concurrent photo decodes (§8, T-72) |
| `PHOTO_UPLOAD_CONCURRENCY` | no | `4` | 1–64; uploads received or processed at once (§8, T-72) |
| `CORS_ALLOWED_ORIGINS` | no | empty | cross-origin access is off by default |
| `TRUSTED_PROXIES` | yes in Compose | empty | CIDRs whose `X-Forwarded-For` is honoured. Compose sets it to the fixed subnet of the `frontend` network; the API uses the right-most address that is not a trusted proxy. When empty in production the API logs a warning, because every client would then share the proxy's IP for rate limits (§11). |
| `DORMITORY_CREATION` | no | `global_admins` | or `all_users` |
| `INSTANCE_NAME` | no | `KoliKaja` | |
| `SOURCE_CODE_URL` | no | upstream repository | **must** point at the modified source if the operator changes the code (§16) |
| `PRIVACY_POLICY_URL`, `TERMS_URL`, `TRADEMARKS_URL`, `OPERATOR_CONTACT` | no | empty | `TODO(operator)`; returned by `GET /meta` |
| `ARGON2_MAX_CONCURRENCY` | no | `4` | bounds memory used by password hashing |
| `AUDIT_LOG_RETENTION_DAYS` | no | `365` | minimum 30 (the database rejects deleting younger rows) |
| `SOFT_DELETE_RETENTION_DAYS` | no | `30` | purge of soft-deleted content |
| `LOG_LEVEL` | no | `info` | |

### 3.5 Errors
Domain errors (`ErrNotFound`, `ErrForbidden`, `ErrConflict`, `ErrValidation`, …) are mapped at the handler
boundary to the `Error` envelope of the contract (`code`, `message`, `details`, `request_id`). Anything
unexpected becomes `500 internal_error` with the request ID; the cause is logged server-side only.
JSON bodies are decoded with `DisallowUnknownFields` (unknown field → `400`), then validated explicitly (`422`).

### 3.6 Background jobs
Run inside the API process on tickers. Each job takes a PostgreSQL advisory lock
(`pg_try_advisory_lock`) so running several API replicas stays safe.
- expire abandoned uploads (`pending_upload` past `upload_expires_at`, objects deleted);
- delete expired or revoked sessions and refresh tokens 30 days after expiry;
- flush API key usage counters (`last_used_at`, `use_count`) every minute;
- retention purge: audit logs, read notifications older than 90 days, soft-deleted content after
  `SOFT_DELETE_RETENTION_DAYS` (only content without open reports, see §6.4).

### 3.7 Time and IDs
All timestamps are `timestamptz`, handled in UTC in Go. Dormitory-local dates use the dormitory's IANA time
zone (`time/tzdata` is embedded so the distroless image needs no zoneinfo). IDs are **UUIDv7**
(`github.com/google/uuid`), generated in Go: time-ordered for index locality and cursor pagination; the
embedded creation time is not sensitive because `created_at` is returned anyway.

## 4. Authentication and sessions

### 4.1 Passwords
Argon2id (`golang.org/x/crypto/argon2`), parameters m = 19 456 KiB (19 MiB), t = 2, p = 1, 16-byte salt,
32-byte key (OWASP minimum, chosen for low memory). Stored as PHC string `$argon2id$v=19$m=19456,t=2,p=1$…`.
At most `ARGON2_MAX_CONCURRENCY` hashes run at once (peak ≈ 76 MiB). Hashes with outdated parameters are
upgraded on the next successful login. Length 12–128 code points; the most common passwords and the e-mail
address itself are rejected. Login with an unknown e-mail verifies against a dummy hash so timing does not
reveal registered addresses. Login, registration and password reset are rate limited (§11).

### 4.2 Access tokens
JWT HS256 signed with `JWT_SECRET` (with `kid` to support `JWT_SECRET_PREVIOUS` during rotation).
Claims: `sub` (user ID), `sid` (session ID), `iat`, `exp` (10 minutes), `iss` and `aud` (= `PUBLIC_BASE_URL`),
`typ` = `access`. The verifier pins the algorithm and rejects `none` and all others.
HS256 instead of EdDSA because only the API both signs and verifies; a symmetric key is one secret fewer
for operators to manage. On every authenticated request the API also loads the session by primary key and
rejects revoked or expired sessions, so logout, "log out everywhere", password change and bans take effect
immediately rather than after up to 10 minutes. Only `POST /auth/logout` accepts an access token whose
`exp` has passed (signature, `iss`, `aud` and `typ` still verified), solely to find the session to revoke;
it always clears the web cookies.

### 4.3 Sessions and refresh-token rotation
A row in `user_sessions` is one refresh-token family. Refresh tokens are 32 random bytes (`crypto/rand`,
base64url). Only their SHA-256 hash is stored in `refresh_tokens`.

Refresh (one transaction):
1. Look up the token hash together with its session. Unknown → `401 invalid_token`.
2. The session's `client_type` must match the endpoint (`web` for `/auth/web/refresh`, `native` for
   `/auth/native/refresh`), otherwise `401 invalid_token`. A web refresh token therefore cannot be
   exchanged on the native endpoint to skip the CSRF and Origin checks.
3. Token already used (`used_at IS NOT NULL`) → **reuse**, regardless of its expiry: revoke the session
   (`revoke_reason = 'refresh_token_reuse'`), write `auth.refresh_token_reused` to the audit log,
   return `401 session_revoked`.
4. Token past its own `expires_at` (idle timeout) → `401 invalid_token`.
   Session revoked or past its `expires_at` (absolute lifetime) → `401 session_revoked`.
5. `UPDATE refresh_tokens SET used_at = now() WHERE id = $1 AND used_at IS NULL AND expires_at > now()`.
   If no row changed, a concurrent request used it first → treat as reuse (step 3).
6. Insert the successor token (expires at `min(now + REFRESH_TOKEN_TTL, session.expires_at)`), update
   `last_used_at`, issue a new access token.
Phase 2 adds tests for each branch (expired token, wrong client type, reuse, concurrent use).

The partial unique index `refresh_tokens_session_active_key` (at most one unused token per session) makes
two concurrent refreshes with the same token impossible even if application logic had a bug. There is no
grace period, so clients must serialize refreshes: the web app uses the Web Locks API across tabs, Android
a `Mutex`, iOS a single shared refresh `Task`.

### 4.4 Web: cookies and CSRF
| Cookie | Content | Attributes |
|--------|---------|------------|
| `__Host-kk_access` | access JWT | HttpOnly, Secure, SameSite=Lax, Path=/ |
| `__Secure-kk_refresh` | refresh token | HttpOnly, Secure, SameSite=Strict, Path=/api/v1/auth/web/refresh |
| `__Host-kk_csrf` | CSRF token | Secure, SameSite=Strict, Path=/ (readable by JavaScript) |

CSRF uses the **signed double-submit cookie** pattern: token = `random.HMAC-SHA256(CSRF_SECRET, sid || random)`.
Every unsafe cookie-authenticated request (POST, PUT, PATCH, DELETE) must send `X-CSRF-Token` equal to the
cookie and with a valid HMAC for the session; it is checked in constant time before the handler runs. In
addition the `Origin` header must match the origin of `PUBLIC_BASE_URL` **or** the `Host` the request was
sent to (same-origin requests on a LAN address, T-55); a missing `Origin` or the value `null` is rejected
(`403 csrf_failed`). Login has no session yet, so `POST /auth/web/login` relies on the `Origin` check plus
SameSite. JavaScript never sees access or refresh tokens; `loginWeb` and `refreshWeb` return the user and
session, not tokens. A refresh token issued to a native client is rejected by `refreshWeb` and vice versa.
The CSRF key is derived from the JWT key (HMAC-SHA256 keyed with `JWT_SECRET` over a fixed label), so no extra
secret is needed;
tokens signed with the key derived from `JWT_SECRET_PREVIOUS` stay valid during a key rotation. When cookies are
`Secure`, the Origin = Host branch accepts only `https` origins. Logout through the cookie session requires a
same-origin `Origin` (otherwise `403` and no cookie is touched) and clears the cookies only after the CSRF check
passes or when the token is unusable.
Cookies are `Secure` (with the `__Host-`/`__Secure-` names) when `PUBLIC_BASE_URL` is `https://`;
`AUTH_COOKIE_SECURE=true|false` overrides it; `KOLIKAJA_ENV=production` with an `https://` `PUBLIC_BASE_URL`
and `AUTH_COOKIE_SECURE=false` stops startup. On plain HTTP (LAN tests) the prefixes are dropped
(`kk_access`, `kk_refresh`, `kk_csrf`) because browsers require `Secure` for them.

### 4.5 Native apps
`POST /auth/native/login` and `POST /auth/native/refresh` return tokens in the body. Access token in
`Authorization: Bearer`; refresh token only in the request body, never in a URL. Tokens are stored in the
Android Keystore (AES-GCM, ciphertext in DataStore) and the iOS Keychain
(`kSecAttrAccessibleWhenUnlockedThisDeviceOnly`). Certificate pinning is not used, because every
self-hosted instance has its own certificate; the platform trust store and ATS / network security config apply.

### 4.6 Credentials per request
A request may carry exactly one of: API key, bearer token, auth cookie. More than one → `400
ambiguous_credentials`. This prevents confused-deputy mixes such as a cookie-authenticated request
borrowing an API key.

### 4.7 API keys (server-to-server)
Format `kk_<prefix>_<secret>`: `prefix` = 12 random base32 characters (public, unique, used for lookup),
`secret` = 32 random bytes base64url. The base64url secret may itself contain `_`, so the key is split into
at most three parts at the first two underscores. The full key is shown once; only `SHA-256(full key)` is
stored and compared in constant time. Keys have scopes, a mandatory expiry (≤ 730 days), revocation, a per-key rate
limit and usage counters (`use_count`, `last_used_at`, written only for requests the per-key limit allows, so a
flood answered with `429` causes no database writes); creation and revocation are audit-logged, failed key
authentication is logged (warning with the key ID, never the key) but not written to `audit_logs`, because a row per
failure would itself be a write-amplification vector (T-63). A key authenticates only while its creator is
still an active administrator of the key's dormitory, has not deleted the account and has no active ban or
suspension there or instance-wide (defence in depth for the rule below; a suspended administrator cannot keep
writing through a key).
- **Dormitory keys** (created by dormitory administrators) act on exactly one dormitory. Scopes:
  `menus:read`, `menus:write`, `stats:read`, `announcements:write`, `dormitories:read`.
- **Instance service keys** (created by global administrators, `dormitory_id` NULL) may only read the
  public dormitory directory (`dormitories:read`); a database check enforces this.
An API key never reaches `/me`, `/admin`, ratings, comments, photos, reports or member data, and on
dormitory routes the key's dormitory must equal the path dormitory, otherwise `404` (instance service keys,
which have no dormitory, always get `404` there). Keys never go into
the web, Android or iOS apps. Meal objects returned to keys contain only aggregate statistics; the
per-user fields are null.

**Credentials do not outlive their creator's authority.** When a user stops being an administrator of a
dormitory (demotion, removal, ban, leaving, account deletion, dormitory deletion), the API keys and
invitation codes that user created for that dormitory are revoked in the same transaction, audit-logged,
and the remaining administrators can issue new ones. Instance service keys are revoked when their creator
loses global administrator rights.

### 4.8 Password reset, account deletion, first administrator
- There is no e-mail delivery in this version. A global administrator issues a one-time reset token
  (`POST /admin/users/{id}/password-reset-tokens`, 32 random bytes, 1 hour, shown once, hash stored) and hands
  it over out of band; `POST /auth/password-reset` sets the new password and revokes all sessions.
  Restrictions: no tokens for oneself, for other global administrators, or for users who were global
  administrators within the last 30 days (their recovery goes through the operator CLI); the account owner
  gets an `account.password_reset_issued` notification and every other global administrator an
  `admin.oversight` notification (peer oversight that the account holder's own inbox cannot provide once
  the account is taken over); the action is audit-logged; outstanding tokens are consumed when the
  password changes or the account is deleted. A global administrator can still take over an ordinary
  account this way; that power is inherent to the feature and is made visible to the other global
  administrators rather than prevented (operators also control the database).
- Account deletion requires the password, deletes all sessions and refresh tokens (including user agent and
  network), consumes reset tokens, ends memberships, removes avatar and photos
  (objects deleted), clears comment texts, deletes ratings, recommendations and notifications, and scrubs
  e-mail, password hash and display name. The `users` row stays as a tombstone so foreign keys from reports,
  sanctions and audit rows remain valid; it no longer contains personal data. The only administrator of a
  dormitory with other members must hand over the role first (`409 last_admin`).
- The first global administrator is created in the web app on first start (T-65): while the instance has
  no account at all, `GET /meta` returns `setup_required: true`, the web app shows only the setup page,
  `register` returns `403 setup_required`, and `completeSetup` (`POST /auth/setup`, `register` rate limit)
  creates the first account as global administrator in one transaction that serializes concurrent attempts
  (advisory lock, re-check, audit row `admin.global_admin_granted` with `via: setup`); afterwards it returns
  `409 setup_completed`. Against DNS rebinding the request's `Host` must be an IP literal, `localhost`, a
  single-label name, a name under `.local`, `.lan`, `.home.arpa` or `.internal`, or the host of `PUBLIC_BASE_URL`
  (otherwise `403 setup_host_not_allowed`). Accounts are never hard-deleted (tombstones), so setup never reopens on a used instance,
  even if every administrator is gone (recovery then goes through `admin promote`). Whoever reaches a fresh instance first can claim it, so the
  operator completes setup right after the first start (the README says so). Further global administrators:
  `docker compose exec kolikaja /app/admin promote --email <address>` (the account must already be registered).

## 5. Authorization and tenant isolation

### 5.1 Principals
`User` (from a verified JWT and an active session), `ApiKey` (from a verified key), or anonymous. The
principal is put into the request context by middleware; the user ID never comes from a request body,
header or query string.

### 5.2 Roles and permissions
Dormitory roles live in `dormitory_members.role` (`member` < `moderator` < `admin`). Global administrators
are flagged in `users.is_global_admin`.

| Action | member | moderator | admin | global admin (`/admin/*`) | API key scope |
|--------|:------:|:---------:|:-----:|:-------------------------:|---------------|
| Read published menus, meals, statistics, comments, photos | ✓ | ✓ | ✓ | – | `menus:read`, `stats:read` (menus and statistics only) |
| Rate, recommend, comment, upload photos, report | ✓ | ✓ | ✓ | – | – |
| Edit or delete own content | ✓ | ✓ | ✓ | – | – |
| Manage menus, meals, categories; see drafts | – | ✓ | ✓ | – | `menus:write` |
| Publish announcements | – | ✓ | ✓ | – | `announcements:write` |
| Review reports, remove content, escalate | – | ✓ | ✓ | escalated reports | – |
| Suspend or ban | – | members | members, moderators | instance-wide | – |
| Trusted reviewer flag, member list | – | ✓ | ✓ | – | – |
| Roles, invitations, settings, API keys, audit log, delete dormitory | – | – | ✓ | delete, restore, assign admin | – |
| Create a dormitory | `DORMITORY_CREATION=all_users` | | | ✓ | – |

Nobody can act on a user with an equal or higher role, change their own role or trusted reviewer flag,
sanction themselves, or see or handle a report about themselves (§10). This includes administrators: one
administrator cannot demote or remove another; an administrator stops being one only by leaving (refused with
`409 last_admin` for the last administrator while members remain), and disputes between administrators go to
a global administrator. Role changes, removals and leaving lock the dormitory row and re-read the
caller's role under that lock, so concurrent requests cannot leave a dormitory without an administrator or act
with a role the caller just lost.

### 5.3 Enforcement layers
1. **Route**: every tenant resource is under `/dormitories/{dormitoryId}/…`, or the dormitory is derived from
   the owning resource on the server.
2. **Service**: `authz.RequireMembership(ctx, principal, dormitoryID, minRole)` runs
   `SELECT role, is_trusted_reviewer FROM dormitory_members m JOIN dormitories d ON d.id = m.dormitory_id
   WHERE m.dormitory_id = $1 AND m.user_id = $2 AND m.left_at IS NULL AND d.deleted_at IS NULL`
   (index-only via `dormitory_members_active_key`). Write operations also check active sanctions, including
the dormitory administration writes (dormitory settings and deletion, members, invitations, API keys).
Creating an invitation or an API key re-checks the caller's administrator membership inside the write
transaction (`FOR SHARE`), so a concurrent demotion cannot leave a credential behind.
3. **Query scoping**: every read and write includes the dormitory, e.g.
   `WHERE id = $1 AND dormitory_id = $2 AND deleted_at IS NULL`. `WHERE id = $1` alone is never used on
   tenant tables. Reads of meals and their children (ratings, recommendations, comments, photos, meal
   statistics) also join `menus` and require `menus.deleted_at IS NULL` and, for callers who may not see
   drafts, `menus.status = 'published'`; otherwise `404`. Client-supplied IDs in bodies (`category_id`,
   `target_id`, `user_id`, `report_id`) are resolved with the same dormitory condition.
4. **Database backstop**: child tables reference their parent with composite foreign keys
   `(parent_id, dormitory_id)` (meals → menus/categories, ratings/comments/photos/recommendations → meals,
   reports → comments/photos, sanctions → reports, members → invitations). A bug cannot attach a rating to a
   meal of another dormitory; the migration tests prove these rejections (§18).
5. **Audit**: moderator and administrator actions write `audit_logs` rows in the same transaction.

**404 versus 403**: a caller who is not an active member gets `404` for anything inside a dormitory, so
existence is not revealed. A member lacking the role gets `403`. Private dormitories return `404` to
non-members even on `GET /dormitories/{id}`.

### 5.4 Sanctions
`user_sanctions` rows are keyed by user and dormitory (not by membership), so leaving and rejoining does not
lift them. Dormitory `suspension` = read-only in that dormitory; dormitory `ban` = membership ended and
rejoining blocked; instance `suspension` = read-only everywhere; instance `ban` = login refused and sessions
revoked. Active means `revoked_at IS NULL AND starts_at <= now() AND (ends_at IS NULL OR ends_at > now())`.

### 5.5 Global administrators
They are not implicit members of any dormitory and cannot read dormitory content through dormitory routes.
They act only through `/admin/*`: user search, instance-wide sanctions, password reset tokens, dormitory
list (metadata and counts), delete/restore dormitories, assign a dormitory administrator, escalated reports,
instance API keys, instance audit log and statistics. Every `/admin/*` write is audit-logged.

Assigning a dormitory administrator is limited so that it cannot become a back door into private
dormitories: the target must already be an active, unbanned member; the caller cannot assign themselves;
no membership is ever created; a reason is required and is sent, with the assignment, to the promoted user
and to all current administrators and moderators of the dormitory.

Global administrators cannot act against peers: no reset tokens or sanctions for current global
administrators or for users demoted within the last 30 days (determined from the audit log), and every
grant or revocation of global administrator rights, reset token and instance-wide sanction notifies all
other global administrators (`admin.oversight`). Escalated reports about a global administrator are never
shown to that administrator.

### 5.6 Authorization tests (phase 2)
`apps/api/tests/authz/` holds table-driven tests for every dormitory-scoped operation, following the
`authz-tenant-isolation` skill: anonymous → 401; non-member → 404; member of dormitory B using A's IDs → 404;
member below the required role → 403; required role → 2xx; forged `role`/`dormitory_id` in body or query →
ignored. The `x-required-role` and `x-api-key-scopes` extensions in the contract are the expected values,
so the test tables can be checked against the contract automatically.

## 6. Data model

### 6.1 Conventions
- PostgreSQL ≥ 15 (`ON DELETE SET NULL (column)` is used); target and tested version 17.
- No extensions. Primary keys `uuid` from Go. `created_at timestamptz NOT NULL DEFAULT now()`;
  `updated_at` maintained by the application.
- Enumerations are `text` with named `CHECK` constraints (easier to evolve than PostgreSQL enums).
- Every constraint has a stable name (`<table>_<what>_check|key|fkey|idx`) so the repo layer can map
  violations (23505, 23503, 23514) to domain errors.
- Secrets are stored only as hashes in columns named `*_hash`.
- `users`, `dormitories` and `api_keys` are never hard-deleted (tombstone, soft delete, revocation), so
  foreign keys to them use `RESTRICT`; `audit_logs` stays append-only.
- `*_by` actor columns (`created_by`, `revoked_by`, `deleted_by`, `resolved_by`, …) are not indexed: no query
  filters on them and the referenced rows are never deleted, so no foreign-key check needs the index.

### 6.2 Tables
| Table | Migration | Purpose | Tenant key | Deletion | Notable constraints |
|-------|-----------|---------|------------|----------|---------------------|
| `users` | 0001 | accounts | – | tombstone (scrubbed, `deleted_at`) | unique `lower(email)`; only `$argon2id$` hashes; deleted rows hold no personal data |
| `user_sessions` | 0002 | session = refresh-token family | via user | `revoked_at` + purge | revoke reason enum; truncated `ip_network` |
| `refresh_tokens` | 0002 | rotating refresh tokens | via session | purge | unique 32-byte hash; ≤ 1 unused per session |
| `password_reset_tokens` | 0002 | admin-issued one-time tokens | via user | `consumed_at` | ≤ 1 outstanding per user |
| `dormitories` | 0003 | tenants and settings | itself | soft | unique slug; private ⇒ invite-only |
| `invitations` | 0004 | invitation codes (hash + hint) | `dormitory_id` | `revoked_at` | unique hash; `use_count ≤ max_uses` |
| `dormitory_members` | 0005 | membership history and roles | `dormitory_id` | `left_at` | one active row per (dormitory, user); invitation of same dormitory |
| `meal_categories` | 0006 | dormitory-defined categories | `dormitory_id` | soft | unique name per dormitory |
| `menus` | 0006 | menu of one date and meal period | `dormitory_id` | soft | one per (dormitory, date, period); published ⇔ `published_at` |
| `meals` | 0007 | meals of a menu | `dormitory_id` | soft | composite FKs to menu and category; allergen codes from a fixed list |
| `ratings` | 0008 | 1–5 ratings | `dormitory_id` | soft | one active per (meal, user); `value BETWEEN 1 AND 5` |
| `comments` | 0009 | comments | `dormitory_id` | soft; text cleared on author/account deletion | composite FK to meal |
| `meal_photos` | 0010 | meal photo metadata | `dormitory_id` | status `removed` | composite FK to meal; status machine checks |
| `user_avatars` | 0010 | profile pictures | via user | status `removed` | one `ready` per user |
| `recommendations` | 0011 | recommended / not recommended | `dormitory_id` | hard delete | one per (meal, user) |
| `announcements` | 0012 | dormitory announcements | `dormitory_id` | soft | priority enum |
| `notifications` | 0012 | in-app notifications | user (+ optional `dormitory_id`) | hard | one unread row per grouping key |
| `reports` | 0013 | reports of comments, photos, users | `dormitory_id` | never (status) | target in same dormitory; `subject_user_id` (who the report is about) ≠ reporter; one open report per reporter and target |
| `user_sanctions` | 0013 | suspensions and bans | `dormitory_id` or NULL (instance) | `revoked_at` | cited report in same dormitory and about the sanctioned user |
| `api_keys` | 0014 | server-to-server keys | `dormitory_id` or NULL (instance) | `revoked_at` | unique prefix and hash; instance keys only `dormitories:read` |
| `audit_logs` | 0015 | append-only audit trail | `dormitory_id` (optional) | retention purge only | triggers reject UPDATE, TRUNCATE and DELETE of rows younger than 30 days |
| `member_preferences` | 0018 | display preferences of a member (`hidden_meal_periods`) | `dormitory_id` | hard (cascade with the membership's dormitory or user) | PK (dormitory, user); known meal periods only |

The 15 tables required by SPEC §6 are all present; the six additional tables (`refresh_tokens`,
`password_reset_tokens`, `meal_categories`, `user_avatars`, `announcements`, `user_sanctions`) are recorded
in `docs/DECISIONS.md`. Detailed column comments are in the migration files.

### 6.3 Aggregates
Average, count and distribution of ratings and recommendation counts are computed on read. The unique
indexes include the value (`INCLUDE (value)`), so these are index-only scans over at most a few hundred rows
per meal. Counter tables can be added later if measurements require them.

### 6.4 Retention and purge
Soft-deleted content is invisible immediately and purged after `SOFT_DELETE_RETENTION_DAYS`. Reports keep a
`content_snapshot`; their foreign keys to purged content become NULL (`ON DELETE SET NULL (column)`), and a
check constraint prevents purging content that an **open** report still points at. Image objects are deleted
from storage as soon as a photo is removed. Audit logs are kept `AUDIT_LOG_RETENTION_DAYS`.

## 7. Menus, ratings and recommendations
- A menu is one meal period (`breakfast`, `lunch`, `dinner`, `all_day`) on one date. The weekly menu is the
  seven days of an ISO week; `GET …/menus/today` and `GET …/menus/week` compute "today" in the dormitory's
  time zone. Ranges are limited to 31 days.
- Only published menus are visible to members; moderators and `menus:write` keys can include drafts.
- **Menu import** (`POST …/menus/import`, T-56): the normal way menus arrive, sent by the dormitory's menu
  application with a `menus:write` key (or by a moderator). Up to 31 menus in one transaction; each is
  identified by date and meal period and created or updated; its meals are synchronised by name (case-
  insensitive: matching meals are updated in place and keep ratings, new names are added, missing ones are
  soft-deleted); categories are matched by name and created when missing; default status `published`.
  Guide for integrators: `docs/integration/menu-api.md`. Moderators can also edit menus, meals and
  categories one by one in the web app.
- Ratings, recommendations and photo uploads are accepted only when the menu is published, the menu date is
  today or earlier in the dormitory's time zone, and (if `rating_window_days` is set) the window has not
  closed. Otherwise `409 rating_closed`. Comments only require a published menu.
- `PUT …/my-rating` upserts with `INSERT … ON CONFLICT (meal_id, user_id) WHERE deleted_at IS NULL DO UPDATE`.
- Individual ratings are private: other users see only aggregates (privacy and less harassment). Each user
  sees their own rating history. Because trusted reviewers are known to members, the trusted reviewers'
  average is returned only when at least 3 trusted reviewers rated the meal.
- Allergens: codes of the 14 groups in Annex II of Regulation (EU) No 1169/2011. `NULL` = not provided,
  `[]` = declared none. All clients state that allergen data comes from the dormitory and must be verified
  with the food provider (DISCLAIMER, phase 7).

## 8. Photo pipeline
Meal photos are stored in the API's data volume (`DATA_DIR/photos`); there is no object storage (T-71 replaces the
earlier MinIO design).
1. `POST …/meals/{id}/photos` with `multipart/form-data` (one part, `file`). Before reading the body the API checks
   membership, suspension, the dormitory's photo switch, an active `photo_upload_block` sanction and the rating
   window. The body is limited by `http.MaxBytesReader` (`PHOTO_MAX_BYTES`, 10 MiB by default, 413 above it).
2. The file type is decided by magic bytes (JPEG, PNG, WebP; 415 otherwise). The header is read first and images
   over 40 megapixels or 20 000 px per side are rejected before full decoding (decompression-bomb protection).
   Decoding shares a memory budget (`PHOTO_DECODE_MEMORY_MB`, 256 MiB by default): each image is weighted by an
   upper bound of what its decoder and the scaling allocate (progressive JPEG coefficients, colour conversion,
   interlaced PNG, WebP), and an image that alone exceeds the budget is refused (T-72). At most
   `PHOTO_UPLOAD_CONCURRENCY` uploads (4), and 2 per user, are received or processed at once; the body must arrive
   within 60 s. Twice the large variant stays reserved until encoding ends; operators set `GOMEMLIMIT` to about the
   budget plus 256 MiB for everything else.
3. The image is shrunk by area averaging, one source row at a time (no full-size intermediate), the JPEG
   orientation tag is applied, and it is **re-encoded** to JPEG (quality 82) at `thumb` 400 px,
   `medium` 1080 px and `large` 2048 px (longest edge, never enlarged). Re-encoding drops all metadata (EXIF,
   GPS, XMP). Variants are written atomically through `os.Root` to
   `DATA_DIR/photos/<dormitoryId>/<photoId>/<variant>.jpg`; paths are derived from server IDs only. If the data
   directory is unusable, uploads and images answer 503 and the rest of the API keeps working.
4. Images are served by the API (`GET …/photos/{id}/images/{variant}`) after the membership check, with
   `Cache-Control: private, max-age=31536000, immutable` and an ETag. No public URLs are used, so photos of private
   dormitories never leak through shareable links. API keys cannot read images.
5. **Review (T-71).** A new photo is in `trial`. It is the cover for its uploader and for a stable sample of members
   (hash of viewer and photo: 20 %, 40 % when the uploader has at least 10 approved photos in the dormitory) until
   it has 5 votes; it is then `approved` at 60 % likes or more, otherwise `declined`. The cover for everyone else
   is the best approved photo: Wilson lower bound of the like ratio, then resolution (capped at 1080 px), then
   freshness (`internal/photos/review.go`). A user photo always wins over the internet photo (§8a / T-69). Three
   declined or moderator-removed photos in a row give an automatic 30-day `photo_upload_block` sanction.
When a photo with an open report is deleted, it disappears for members at once, but its `large` variant is kept as
evidence until the report is resolved and is deleted afterwards.
The iOS and Android apps downscale and convert to JPEG before upload (HEIC is not accepted by the server).
Avatars keep the contract's older upload schema and are not built yet.

**Cover (T-73).** `meals.cover_mode` is `auto` (the ranking above), `photo` (`cover_photo_id`, pinned by a moderator
with `setMealCover`: a ready photo of the meal in any review state, shown to everyone) or `none` (no user cover and
no internet photo). A pinned photo that is no longer ready falls back to `auto` when the meal is read. With
`photos_enabled = false` no cover and no internet photo is shown; with `user_photo_uploads_enabled = false`
uploads answer `403 feature_disabled` and existing photos stay.

## 8a. Internet photos (T-69, T-74)
Dishes without a user cover can show an internet photo from a per-dormitory dictionary
(`stock_photos`: normalised dish name → photo of one source, status `pending`/`auto`/`chosen`/`none`/`broken`,
optional moderator `search_words`). Package `internal/stockphotos`:
- **Sources** (`source` interface: `Search`, `Photo`, `Image`): Unsplash (`unsplash.go`, hotlinked), Wikimedia
  Commons (`wikimedia.go`), Openverse (`openverse.go`, thumbnail endpoint only), Pexels (`pexels.go`), Pixabay
  (`pixabay.go`). The operator offers sources with `STOCK_PHOTO_SOURCES` (default all; keyed sources only with a
  key); each dormitory orders the ones it uses (`stock_photo_sources`). Every source has its own hourly budget
  (`<SOURCE>_REQUESTS_PER_HOUR`); half is reserved for moderators, who may also use the rest (T-76).
- **Outgoing HTTP** (`source.go`, `web`): https only, a host allowlist per source checked before every request and
  redirect (at most 3, same hosts), 8 MiB image limit, `image/*` required, errors without URLs, the instance
  User-Agent `KoliKaja/<version> (+SOURCE_CODE_URL)`.
- **Licenses**: CC0, public domain, CC BY, CC BY-SA and the Unsplash/Pexels/Pixabay licenses; NC, ND, GFDL-only and
  unknown licenses are dropped when results are converted.
- **Automatic pick** (background worker, never in a request): moderator search words on every source; otherwise the
  glossary translation (`glossary.go`, `Translate`) on every source in the dormitory's order; Wikimedia Commons is
  used only with those English words and only for files whose title matches them (`titleMatches`); candidates of at least 600 px, landscape first. Unsplash
  results must load; other photos are downloaded, re-encoded by `photos.Processor` (no metadata) and kept as
  `DATA_DIR/stock/<imageId>/{medium,thumb}.jpg` (`images.go`, `os.Root`). Nothing suitable: retried after 30 days;
  transient errors: after an hour.
- **Serving**: Unsplash photos are links to `images.unsplash.com`; copies are served by `getStockImage` after the
  membership check, only while a shown entry of that dormitory uses them and the dormitory has photos, internet
  photos and that source on. Moderator search previews of copy-based sources go through `getStockPhotoPreview`, which
  fetches only thumbnail URLs the server signed (HMAC-SHA-256 with a key generated at start, dormitory + source + URL +
  expiry, one hour; a restart invalidates links), caches the re-encoded previews in memory (LRU, 16 MiB, one hour),
  downloads at most four at once and counts downloads against the source's budget.
- **Upkeep**: Unsplash links are checked daily, copies at their source every 30 days (a second definite failure
  replaces an automatic pick or marks a moderator's choice broken); replaced copies are deleted at once, orphans by
  a daily sweep; entries unused for 180 days are removed (moderators' decisions stay).

## 8b. Comments and member preferences (T-73)
Comments (`internal/comments`): members of the dormitory on published meals (drafts for moderators), body 1–2000
characters, author edits within 15 minutes, author deletion clears the body, moderators remove comments of lower
roles (latest role) with an audit entry. `comments_enabled = false` refuses writes and lists an empty page. A new
comment notifies the meal's earlier commenters (`comment.created`, grouped per meal).
Member preferences (`member_preferences`, migration 0018): `hidden_meal_periods` per member and dormitory, stored by
the server and applied by the clients.

## 9. Notifications and announcements
- In-app only. Kinds: `comment.created` (earlier commenters of the same meal, grouped per meal while unread),
  `announcement.published` (priority `important`, every active member with announcement notifications on),
  `moderation.*` (content removed, sanction applied or lifted, report resolved), `membership.role_changed`,
  `membership.admin_assigned` (global administrator promoted a member), `account.password_reset_issued`
  (to the account owner), `admin.oversight` (to all other global administrators on sensitive admin actions),
  `moderation.report_created` (to the dormitory's moderators and administrators ranked above the subject, grouped
  per target, without the reporter's identity) and `photo.approved`, `photo.declined`, `photo.upload_blocked` (to
  the uploader).
- Notifications are written in the same transaction as the event. Fan-out uses one `INSERT … SELECT`.
- Dormitory notifications are listed only while the user is an active member and are deleted on leaving;
  moderation notifications about the user's own account have `dormitory_id = NULL`.
- **Extension point**: services call a `notifications.Dispatcher` interface; the in-app channel is the only
  implementation. A push channel (and a `push_subscriptions` table) can be added later without changing callers.

## 10. Moderation, reputation and audit
- Members report comments, photos or users of their dormitory; one open report per reporter and target.
  Each report stores its **subject** (the reported user, or the author of the reported content). Routing
  by the subject's current role prevents anyone from handling a report about themselves:
  subject `member` → moderators and administrators; subject `moderator` → administrators only; subject
  `admin` → escalated to the global administrators when filed. The subject never sees the report or the
  reporter's identity, also when the subject is a global administrator (escalated reports about the caller
  are excluded from `/admin/reports`).
- Handlers work the queue (oldest first), resolve with `content_removed`, `user_sanctioned`, `no_action` or
  `dismissed` (removal, sanction, notifications and audit row in one transaction), or escalate to global
  administrators. A sanction that cites a report must target the report's subject (database-enforced).
- **Reputation** (per dormitory, computed on read): `ratings + recommendations + 2 × comments + 3 × photos −
  10 × contributions removed by moderators`, minimum 0. Levels: `newcomer` < 10 ≤ `regular` < 50 ≤ `active`
  < 200 ≤ `veteran`.
- **Trusted reviewer** is a per-dormitory flag set by moderators (suggested for `active` and `veteran`
  members). Meal statistics show the trusted reviewers' average separately.
- **Audit log** actions use dotted names (`auth.login_failed`, `auth.refresh_token_reused`, `comment.removed`,
  `member.role_changed`, `sanction.created`, `api_key.created`, `dormitory.deleted`, …). Metadata never contains
  passwords, tokens, keys, cookies or e-mail addresses. IP addresses are stored truncated.

## 11. Rate limits, request limits and security headers

In-memory token buckets (single API instance; a shared store would be needed for horizontal scaling and is
not planned). Keys: user ID when authenticated, API key ID for keys, otherwise the client IP. Because all
traffic arrives through the reverse proxy, the client IP is taken from `X-Forwarded-For` only when the direct
peer is in `TRUSTED_PROXIES`, using the right-most address that is not a trusted proxy; Caddy replaces
(not appends to) client-supplied `X-Forwarded-For`. With an empty `TRUSTED_PROXIES` every client would share
one bucket, so Compose always sets it.

| Bucket (`x-rate-limit`) | Key | Default limit |
|-------------------------|-----|---------------|
| `login` | IP + e-mail, and IP | 5/min per IP+e-mail, 20/min per IP; exponential back-off per account **and IP** after 5 failures (max 15 min), so an attacker cannot lock a victim out from other networks; an additional per-account ceiling of 100 failures/hour across all IPs slows distributed guessing |
| `register` | IP | 5/hour |
| `refresh` | session (or IP) | 30/min |
| `read` | user, key or IP | 300/min |
| `write` | user or key | 60/min |
| `sensitive` | user | 10/hour (password, e-mail, deletion, API keys, admin writes) |
| `upload` | user | 30/hour |
| `image` | user | 600/min |
| `invitation` | user and IP | 10/hour (protects 80-bit codes against guessing) |
| `export` | user | 5/hour |
| `stock-photos` | user | 300/hour (`searchStockPhotos`, `setStockPhoto`); each source's budget keeps half for moderators (background work cannot use it), moderators may also use the rest, and search answers are cached for an hour (T-76); before 0.6.2: 20/hour (T-69, T-74). `getStockImage` uses the `image` bucket |
| `stock-preview` | user | 3000/hour (`getStockPhotoPreview`, one per search result); real downloads also count against an instance-wide budget of 3000 an hour, cached previews do not (T-74) |
| per API key | key | `rate_limit_per_minute` (default 60) in addition to the bucket above |

Responses carry `RateLimit-Limit`, `RateLimit-Remaining`, `RateLimit-Reset`; `429` adds `Retry-After`.

Request limits: JSON bodies 256 KiB (`http.MaxBytesReader`), server read/write timeouts, per-request
context timeout, DB statement timeout. Uploads never pass through the API.

Security headers (API): `Content-Security-Policy: default-src 'none'; frame-ancestors 'none'`,
`X-Content-Type-Options: nosniff`, `Referrer-Policy: no-referrer`, `Cross-Origin-Resource-Policy: same-origin`,
`Cache-Control: no-store` (except image variants), `Strict-Transport-Security` when served over TLS.
Web app (served by the API process from `WEB_DIR`, T-54): the same headers, with CSP
`default-src 'self'; script-src 'self'; style-src 'self'; img-src 'self' data: blob:; font-src 'self';
connect-src 'self'; manifest-src 'self'; worker-src 'self'; object-src 'none'; base-uri 'none';
form-action 'self'; frame-ancestors 'none'` (no inline scripts: the theme is applied by `/theme.js`),
`Cache-Control: no-cache` for `index.html` and other files, `public, max-age=31536000, immutable` for the
content-hashed `/assets/*`. Paths outside `/api/` without a file extension return `index.html` (client-side
routing); unknown files and unknown `/api/` paths return `404`. `X-Frame-Options: DENY`,
`Cross-Origin-Opener-Policy: same-origin`, `Cross-Origin-Embedder-Policy: require-corp` (T-51).
CORS is off unless `CORS_ALLOWED_ORIGINS` lists origins; native apps do not need CORS.

## 12. API contract and client generation
- Source of truth: `docs/api/openapi.yaml` (OpenAPI 3.1, 112 operations). Lint:
  `npx @redocly/cli lint docs/api/openapi.yaml` with `redocly.yaml`.
- Custom extensions: `x-required-role` (minimum role), `x-api-key-scopes` (scopes that unlock the operation),
  `x-rate-limit` (bucket). Security requirements model CSRF precisely: unsafe cookie operations require
  `cookieAuth` **and** `csrfToken`.
- Lists: `{ "data": [...], "next_cursor": "…" | null }`. Cursors are opaque base64url-encoded sort keys;
  they only move within the caller's already-authorized result set, so they are not signed.
- Authorization matrix: `docs/api/authz-matrix.md` has one row per operation (authentication, roles, tenant
  scoping, tenant check location, authorization test). It is generated from the contract by
  `scripts/check-authz-matrix.sh --write`; CI fails when a row is missing, unknown or stale.
- Web client generation (`scripts/gen-clients.sh`, phase 4; generated files are committed and never edited):
  TypeScript `openapi-typescript` + `openapi-fetch` → `apps/web/src/api/generated/`.
- **Contract distribution (D-09).** The contract exists only in this repository. A tag `vX.Y.Z` on `main`
  runs `.github/workflows/release.yml`, which checks that `info.version` is `X.Y.Z` and attaches
  `openapi-vX.Y.Z.yaml` and its SHA-256 to the GitHub release (0.x releases are pre-releases). The mobile
  repositories pin the version in `api-version.txt` and the checksum in `api-contract.sha256`; their CI
  downloads the asset, verifies the checksum, regenerates the client with a pinned OpenAPI Generator
  (Kotlin `jvm-retrofit2` + kotlinx.serialization; Swift `swift6` URLSession + async/await) and fails if the
  generated code differs from the committed code.
- Compatibility: `oasdiff breaking` against the previous released contract; breaking changes need `/api/v2`.
  From the first release on, released migrations are frozen (CLAUDE.md); schema changes go into new migrations.

## 13. Deployment topology (phase 3)
> **Current stack (2026-11-29, T-54, T-66):** `docker-compose.yml` has two services and needs no settings.
> `kolikaja` (the image; distroless, user 65532) applies the embedded migrations on start (golang-migrate lock;
> `MIGRATE_ON_START=false` turns it off), generates the JWT key into `DATA_DIR` (`/data`, volume `kolikaja-data`,
> file mode 0600) unless `JWT_SECRET(_FILE)` is set, and serves the web app (`WEB_DIR=/app/web`) and `/api/v1` on
> **one port**, published as `8080:8080` on all interfaces. `kolikaja-db` (`postgres:17-alpine`) runs with
> `listen_addresses=` empty and `network_mode: none`: no network and no TCP listener at all, so `trust` authentication applies only to the Unix socket,
> which the app reaches through the shared `kolikaja-db-socket` volume (`DB_HOST=/run/postgresql` is the default).
> A TLS reverse proxy in front of the one port is the operator's choice. Photos are stored in the data volume (T-71); there is no object storage.
> The `secrets-init` and `migrate` services of session 3 (T-46), the `.env` + `gen-secrets.sh` flow and the
> separate Caddy `web` service described below are replaced.
> **Images (T-64):** GitHub Actions publishes one multi-platform image (`linux/amd64`, `linux/arm64`),
> `ghcr.io/madarlevi/kolikaja`: `:edge` and `:sha-<commit>` for every push to `main`, `:X.Y.Z`, `:X.Y` and `:latest`
> for a release tag (after the release checks), with SBOM and provenance attestations. `docker-compose.yml` only
> pulls (`:latest`; the operator edits the tag to pin a version), so an installation needs nothing but that file;
> `docker-compose.build.yml` builds from the repository (CI and modified versions).
> **FreeBSD jails (T-77):** the same two-part layout without Docker. `deploy/freebsd/build-dist.sh` builds the
> release archive `kolikaja-vX.Y.Z-freebsd-<amd64|arm64>.tar.gz` (the image's programs cross-compiled with
> `CGO_ENABLED=0 GOOS=freebsd`, the web build and the same licence files); `kolikaja-jail.sh install` creates jail
> `kolikaja` (`/app`, `/data`, `/run/postgresql` like the image; daemon(8) runs `/app/api` as uid 65532 and restarts
> it; `kolikaja-run` applies the image defaults and the optional `kolikaja.env` in the Docker `.env` format) and jail
> `kolikaja-db` (PostgreSQL 17 from pkg, installed from the host with `pkg -c`; `ip4`/`ip6` disabled,
> `listen_addresses` empty, SysV IPC namespaces of its own). Host directories replace the volumes:
> `/var/db/kolikaja/{data,postgres,socket}` and `/usr/local/etc/kolikaja` (read-only in the jail), mounted with nullfs.
> The database uses **peer** authentication with a map (app uid 65532 and root -> role `kolikaja`) and a 0770 socket
> (group `kolikaja`) instead of the container's `trust`; `/var/db/kolikaja` and the jails directory are 0700 root. Port 8080 is on the host's addresses (`ip4 = inherit`) unless `KOLIKAJA_IP4/6` gives
> the jail its own. The release workflow attaches both archives; CI runs the install in FreeBSD 14.5 and 15.1 VMs.

*Original phase 1 design, superseded by T-66 and T-71 (kept for history):* Compose services: `postgres` (17-alpine, volume, `pg_isready`), `minio` (volume, health check; see the open
question in §18), `minio-init` (one-shot: bucket, lifecycle rule, least-privilege user and policy), `migrate`
(one-shot, API image, `/app/migrate up`), `api` (depends on healthy postgres and minio and on migrate
having completed; distroless static `nonroot` image, read-only root filesystem, `HEALTHCHECK` via
`/app/api healthcheck`), `web` (Caddy serving the static build and proxying `/api`, `/healthz`, `/readyz`,
`/storage`; non-root, port 8080). Networks: `backend` (internal: postgres, minio, api, migrate) and `frontend`
(web, api) with a fixed subnet that Compose passes to the API as `TRUSTED_PROXIES`. Only `web` publishes a
port. Caddy overwrites `X-Forwarded-For` and applies the `/storage` restrictions of §8. Every required secret uses `${VAR:?message}` so Compose stops with a
clear message; `deploy/scripts/gen-secrets.sh` fills `.env` with random values. Backup: `pg_dump --format=custom`
plus `mc mirror`; restore script with confirmation; documented test restore.
The database uses one role owned by the application in this version; splitting into a migration owner and
a DML-only runtime role is a documented hardening option for phase 3.

## 14. Clients
- **Web** (`apps/web`, built into the API image): React 19, TypeScript (strict), Vite, Tailwind CSS 4,
  React Router, TanStack Query, i18next (Hungarian default, English), Radix UI primitives, Lucide icons,
  self-hosted Inter. Typed client generated with `openapi-typescript` and called through `openapi-fetch`
  (`src/api/client.ts` is the only HTTP code). Auth via cookies only: the client echoes the readable CSRF
  cookie in `X-CSRF-Token` on unsafe requests and, on `401`, runs one shared `refreshWeb` and retries once;
  a failed refresh shows the login page with a same-app return path. Routes: `/login`, `/register`,
  `/dormitories` (invitation code, public directory, create), `/profile`, `/d/{id}` (today), `/d/{id}/week`,
  `/d/{id}/meals/{mealId}`, `/d/{id}/admin/{menus,categories,members,invitations,api-keys,settings}` (lazy
  loaded; tabs hidden by role, every rule enforced by the server). Every view has loading, empty, error
  (retry, request ID) and offline states. Dark mode default; a light system preference is respected on the
  first visit. PWA (service worker, manifest) and the Web Locks refresh coordination are not built yet
  (PROGRESS open items).
- **Android** (madarlevi/kolikaja-android, its own `docs/ARCHITECTURE.md`): Kotlin, Compose, Material 3,
  Retrofit + kotlinx.serialization, Keystore-backed token storage, minSdk 26.
- **iOS** (madarlevi/kolikaja-ios, its own `docs/ARCHITECTURE.md`): SwiftUI, minimum iOS 17 with
  `@Observable`, URLSession async/await, Keychain token storage.
- All clients: the server URL is configurable (any compatible self-hosted instance), an About / Legal screen
  shows the copyright, the AGPL notice, `source_code_url` from `GET /meta` and a trademark notice (the web
  app: "the AGPL licenses the code, not the name"); the link to `TRADEMARKS.md` is added when that file exists
  (phase 7).
  The UI direction for all clients is `docs/DESIGN.md`.

## 15. Logging, privacy and telemetry
- `log/slog` JSON logs with request ID, user ID (when known), route, status and duration. Redacted:
  `Authorization`, `Cookie`, `Set-Cookie`, `X-API-Key`, `X-CSRF-Token`, request bodies of auth endpoints,
  passwords, tokens, e-mail addresses in error paths.
- No telemetry, analytics or third-party calls of any kind, with one operator-controlled exception, internet
  photos (§8a, T-69, T-74): the server sends the dish names of the dormitory menus and moderators' search words
  (plus photo IDs for look-ups and checks) to the offered photo sources and downloads their images; the sources see
  the server's IP address and the User-Agent `KoliKaja/<version> (+SOURCE_CODE_URL)`, nothing about the users;
  sources that need a key (Unsplash, Pexels, Pixabay) also receive the operator's API key, which identifies the
  operator's account with them. By default (`STOCK_PHOTO_SOURCES` unset) the keyless sources Wikimedia Commons and Openverse are
  offered; `STOCK_PHOTO_SOURCES=none` turns all outgoing calls off. Only Unsplash photos are loaded by the clients
  directly from `images.unsplash.com` (Unsplash requires hotlinking), so only Unsplash sees viewers' IP addresses
  and user agents; every other source is served from the server. The operator's privacy policy
  (`PRIVACY_POLICY_URL`) must name the offered sources (TODO(operator)). Each dormitory can switch internet photos
  off or choose its sources; every such image is marked as an internet photo. Without Unsplash the web app loads
  no external resources.
- Personal data categories and retention will be described in `PRIVACY.md` (phase 7); operators complete it.

## 16. Licensing notes
- Internet photos (T-69, T-74) are not part of KoliKaja and not covered by AGPL-3.0-only. Unsplash photos stay on
  Unsplash under the Unsplash License and the Unsplash API Guidelines (hotlinked, credited with referral links).
  Copies of the other sources are kept under their own licenses (CC0, public domain, CC BY, CC BY-SA, Pexels
  License, Pixabay Content License): clients show "<author> / <source> · <license>" with links to the author, the
  photo page and the license wherever the image appears. The project treats resizing and re-encoding as an
  adaptation that CC BY-SA permits when the licence and credit are kept; operators should check this themselves
  (not legal advice). Forks that keep the feature must keep the credit.
The project is licensed AGPL-3.0-only (DECISIONS D-04). Because users interact with the software over a
network, AGPL-3.0 section 13 requires that users of a **modified** version are offered its source. The design
supports this: `GET /meta` returns `source_code_url` (configurable with `SOURCE_CODE_URL`), and every client
shows it in the About / Legal screen. Operators who modify the code must point it at their modified source.
This is a technical aid, not legal advice; the legal documents are written in phase 7.

## 17. Extension points (out of scope for this version)
PDF import, OCR and menu scraping: a future importer produces the same `CreateMenuRequest` payloads through a
`menus:write` API key, so no schema change is needed. Push notifications: new `notifications.Dispatcher`
channel. AI recommendations, n8n and external automation: separate services consuming the API with scoped keys.
Payments and subscriptions: not designed for. E-mail (verification, password reset): optional SMTP channel
behind the same dispatcher interface.

## 18. Verification status and open questions
Phase 1 verification (details in `docs/PROGRESS.md`):
- Migrations: applied to a real PostgreSQL 17.5 (embedded binaries) with golang-migrate v4.20.1: up, down 1,
  up, all steps down, step-wise up, identical schema fingerprints (10 checks), and 42 constraint tests
  (duplicate rating, cross-tenant inserts, report subject rules, sanction backstops, append-only audit log,
  scrubbed deleted accounts, …). PostgreSQL in Docker Compose: not verified.
- Security review: the `security-reviewer` subagent reviewed this design; its seven medium findings and the
  low findings are addressed in this document, the migrations and the contract (see `docs/PROGRESS.md`).
- Contract: `@redocly/cli` 2.84.0 lint passes (two documented ignores for health probes); project-rule checks
  (CSRF on unsafe cookie operations, scopes, 401/403/404 presence, bounded request schemas) pass.

Session 3 verification (2026-11-28, details in `docs/PROGRESS.md`): the MVP operations of T-45 run against
PostgreSQL 17 (embedded binaries) in 17 `TestAuthz_*` and 19 flow tests; the binaries were smoke-tested with the
Compose environment variables locally. The Docker image and the Compose stack were verified by the CI `docker`
job (D-08) on PR #3: https://github.com/madarlevi/kolikaja/actions/runs/46150503881.

Open questions (also listed in `docs/PROGRESS.md`):
1. ~~MinIO distribution~~: resolved by T-71, photos are stored in the data volume and no object storage is used.
2. **Android application ID** `io.github.madarlevi.kolikaja` is tracked in madarlevi/kolikaja-android.
3. ~~Presigned POST through `/storage`~~: resolved by T-71 (direct multipart upload to the API).

## 19. Continuous integration, releases and security gates
- `.github/workflows/ci.yml` runs on pushes to `main`, on pull requests, weekly and on demand. A `detect` job
  finds which components exist; jobs for missing components are skipped, so the workflow is green before
  the code exists. Jobs: actionlint, OpenAPI lint + authorization matrix, Go (gofmt, vet, race tests,
  golangci-lint with gosec, gosec, govulncheck), migrations and schema-constraint tests on a PostgreSQL 17
  service container, web (npm audit at `high`, eslint-plugin-security, lint, typecheck, tests, build),
  gitleaks, Semgrep (custom SQL rules with tests + Go and TypeScript rulesets, metrics off), CodeQL (Go and
  JavaScript/TypeScript, `security-extended`), dependency review on pull requests, Docker images + Compose
  smoke test, and the OWASP ZAP baseline scan.
- `.github/workflows/release.yml` (tags `vX.Y.Z`): release with the contract asset; images to GHCR once the
  Dockerfiles exist.
- Workflow hardening: top-level `permissions: contents: read`, job-level elevation only where needed, every
  third-party action pinned to a full commit SHA, `persist-credentials: false`, no secrets other than
  `GITHUB_TOKEN`. Dependabot updates Go modules, npm, GitHub Actions and Docker base images.
- Security gate (D-10): at the end of every phase all CI security jobs are green and the `security-reviewer`
  subagent has reviewed the phase; no high or critical finding may stay open. Details: `docs/SECURITY-PLAN.md`.
