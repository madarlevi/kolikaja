# Environment capabilities

Update this file whenever the environment changes. The agent reads it before deciding what it can verify.
Last checked: 2026-11-26 (session 2), Windows 11 Pro, Git Bash.

**Verification environment (D-08):** everything that cannot run locally – Docker images, the Compose stack,
the ZAP scan, PostgreSQL-based tests in a container, Android and iOS builds – is verified by GitHub Actions.
Record the run URL in `docs/PROGRESS.md`; a step without a local run or a CI run URL is "not verified".

| Capability | Local status | Notes |
|------------|--------------|-------|
| Go toolchain | **available** | `go.mod` pins `toolchain go1.27.4`; Go downloads it automatically (installed: go1.26.5). |
| Node.js + npm | **available** | Node `v24.13.1`, npm `11.21.0`. npm registry reachable. |
| PostgreSQL (integration tests) | no server installed; embedded binaries work | `fergusstrange/embedded-postgres` v1.34.0 runs PostgreSQL 17 from a helper module in the git-ignored `apps/api/tmp/` (session 3: `go run . -- go -C ../.. test -p 1 ./tests/...` with the database name `kolikaja_test`); the in-repo tests take any empty database via `KOLIKAJA_TEST_DATABASE_URL`. CI uses a PostgreSQL 17 service container. |
| Docker daemon | **not available** | Docker CLI 29.5.3 is installed but not on `PATH`, the Compose plugin is missing (`docker compose` is an unknown command) and the daemon is not running (D-01). CI builds images and runs Compose; locally the binaries are smoke-tested with the Compose environment variables instead. |
| Android SDK / Gradle | not available locally | Out of this repository since the split (D-06); kolikaja-android builds in GitHub Actions. Running a downloaded Gradle distribution locally (to generate the wrapper) was blocked by the permission policy in session 3 (kolikaja-android A-09). |
| macOS + Xcode | not available locally | Out of this repository since the split (D-06); kolikaja-ios builds on `macos-latest` runners. |
| Java | available | Eclipse Temurin JDK 21; runs the OpenAPI Generator for the mobile clients. |
| Python | available | Python 3.13.5 with PyYAML; Semgrep 1.187.0 works in a scratch virtual environment. |
| golangci-lint, gosec, govulncheck, actionlint | via `go run` / `go install` | Versions pinned in `.github/workflows/ci.yml`; all ran locally in sessions 2 and 3 (session 3 installed them into the git-ignored `apps/api/tmp/bin`; run gosec with `-exclude-dir=tmp`; run govulncheck with `go run` so it uses the go1.27.4 toolchain). Local actionlint runs without shellcheck, so shellcheck findings only appear in CI. |
| Redocly CLI | via `npx` | `npx @redocly/cli@2.84.0 lint docs/api/openapi.yaml`. |
| `jq` | **not installed** | Both project hooks exit early without `jq`, so the secret-file guard and auto-formatting are **inactive**. |
| `shellcheck` | not installed | actionlint uses it in CI (ubuntu runners have it), and the `workflows` job checks the deploy scripts. Locally: the `shellcheck-py` wheel in a scratch directory (session 14). |
| FreeBSD (jails) | **not available** | The FreeBSD install (T-77) is verified by the `FreeBSD jails` CI job: `vmactions/freebsd-vm` runs FreeBSD 14.5 and 15.1 virtual machines on ubuntu runners. Locally only the cross-compilation (`GOOS=freebsd`, amd64 and arm64) and the archive build run. |
| GitHub CLI `gh` | not installed at the start of session 2 | Needed for pull requests, merges, run URLs, description and topics; the maintainer installs and authenticates it (`winget install GitHub.cli`, `gh auth login`). |
| Git credentials | Git Credential Manager | Pushes to `origin` use the maintainer's stored credentials. |
| Outbound network | available | npm, Go proxy, Maven Central, PyPI, the Semgrep registry and gnu.org were reachable. Commands outside the permission settings can still be blocked by the Claude Code permission policy; do not work around such blocks. |

## When a capability becomes available
1. Change its status here.
2. Run the verification commands listed in the app's `CLAUDE.md`.
3. Update `docs/PROGRESS.md` items that were marked "not verified".
