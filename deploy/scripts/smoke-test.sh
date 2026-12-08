#!/usr/bin/env bash
# SPDX-License-Identifier: AGPL-3.0-only
# Copyright (C) 2026 madarlevi
#
# Smoke test of a running Compose stack (used by CI, also handy after an update):
# health probes, the web app on the same port, first-run setup or registration, the admin CLI, demo data,
# native and web (cookie + CSRF) login, menus, a rating, a menu import through an API key
# and a cross-check that anonymous access is refused.
#
#   deploy/scripts/smoke-test.sh [base-url]        (default http://localhost:8080)
#
# Creates a throw-away user and the demo dormitory, so run it only on test instances.
# When SMOKE_TOKEN_FILE is set, the access token of the test user is written there (CI
# passes it to the payload harness). Requires curl, jq and the docker compose CLI (or SMOKE_ADMIN).
set -euo pipefail

base="${1:-http://localhost:8080}"
api="$base/api/v1"
tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT
email="smoke-$(date +%s)-${RANDOM}@example.test"
password="smoke-$(od -An -N12 -tx1 /dev/urandom | tr -d ' \n')"

fail() { echo "smoke test FAILED: $*" >&2; exit 1; }
json() { jq -n --arg e "$email" --arg p "$password" "$1"; }

echo "waiting for $base/readyz"
for _ in $(seq 1 90); do
  if curl -fsS "$base/readyz" >/dev/null 2>&1; then break; fi
  sleep 2
done
curl -fsS "$base/readyz" | jq -e '.status == "ok"' >/dev/null || fail "readyz"
curl -fsS "$base/healthz" | jq -e '.status == "ok"' >/dev/null || fail "healthz"
curl -fsS "$api/meta" | jq -e '.license == "AGPL-3.0-only" and .api_version == "v1"' >/dev/null || fail "meta"

headers="$(curl -fsS -D - -o /dev/null "$base/healthz")"
grep -qi '^x-content-type-options: nosniff' <<<"$headers" || fail "nosniff header"
grep -qi "^content-security-policy: default-src 'none'" <<<"$headers" || fail "CSP header"

# The web app is served on the same port (docs/DECISIONS.md T-54).
page="$(curl -fsS -D "$tmp/index.h" "$base/")"
grep -q '<div id="root">' <<<"$page" || fail "web app index"
grep -qi "^content-security-policy: default-src 'self'; script-src 'self'" "$tmp/index.h" || fail "web CSP"
grep -qi '^cache-control: no-cache' "$tmp/index.h" || fail "index cache-control"
# The response is read into a variable first: "curl | grep -q" fails under pipefail when grep stops
# reading early and curl cannot write the rest (curl exit 23).
spa="$(curl -fsS "$base/d/00000000-0000-0000-0000-000000000000/week")"
grep -q '<div id="root">' <<<"$spa" || fail "SPA fallback"
asset="$(grep -oE '/assets/[A-Za-z0-9_.-]+\.js' <<<"$page" | head -1)"
[ -n "$asset" ] || fail "no script in index.html"
asset_headers="$(curl -fsS -D - -o /dev/null "$base$asset")"
grep -qi '^cache-control: public, max-age=31536000, immutable' <<<"$asset_headers" || fail "asset caching"
curl -fsS -o "$tmp/licences.txt" "$base/third-party-licenses.txt" && grep -q 'react@' "$tmp/licences.txt" || fail "third-party licences"
curl -fsS -o "$tmp/LICENSE.txt" "$base/LICENSE.txt" && grep -q 'GNU AFFERO GENERAL PUBLIC LICENSE' "$tmp/LICENSE.txt" || fail "LICENSE.txt"
code="$(curl -sS -o "$tmp/404.json" -w '%{http_code}' "$api/does-not-exist")"
{ [ "$code" = 404 ] && jq -e '.error.code == "not_found"' "$tmp/404.json" >/dev/null; } || fail "API 404 must stay JSON"

# A new instance first needs its administrator (first-run setup, T-65); registration is refused
# until then. On an instance that is already set up (CI runs this again after a restart) the test
# user registers normally. (403 before setup and 409 after it: tests/flows; setup and registration
# share the "register" rate limit of 5 per hour.)
account="$(json '{email: $e, password: $p, display_name: "Smoke Test"}')"
if curl -fsS "$api/meta" | jq -e '.setup_required == true' >/dev/null; then
  code="$(curl -sS -o /dev/null -w '%{http_code}' -H 'Content-Type: application/json' --data "$account" "$api/auth/setup")"
  [ "$code" = 201 ] || fail "setup returned $code"
  curl -fsS "$api/meta" | jq -e '.setup_required == false' >/dev/null || fail "setup_required after setup"
else
  code="$(curl -sS -o /dev/null -w '%{http_code}' -H 'Content-Type: application/json' --data "$account" "$api/auth/register")"
  [ "$code" = 201 ] || fail "register returned $code"
fi

# The admin CLI: in the Compose stack by default; SMOKE_ADMIN replaces the command for other
# installs, e.g. "sh kolikaja-jail.sh admin" for the FreeBSD jails (T-77).
read -r -a admin <<<"${SMOKE_ADMIN:-docker compose exec -T kolikaja /app/admin}"
"${admin[@]}" demo-data --owner-email "$email"

token="$(curl -fsS -H 'Content-Type: application/json' \
  --data "$(json '{email: $e, password: $p, device_label: "smoke test"}')" "$api/auth/native/login" | jq -r '.access_token')"
if [ -z "$token" ] || [ "$token" = null ]; then fail "login"; fi
auth=(-H "Authorization: Bearer $token")

dorm="$(curl -fsS "${auth[@]}" "$api/me/dormitories" |
  jq -r '.data[] | select(.dormitory.slug == "demo-kollegium") | .dormitory.id')"
[ -n "$dorm" ] || fail "demo dormitory membership"

meal="$(curl -fsS "${auth[@]}" "$api/dormitories/$dorm/menus/today" | jq -r '.menus[0].meals[0].id')"
if [ -z "$meal" ] || [ "$meal" = null ]; then fail "today's menu"; fi
curl -fsS "${auth[@]}" "$api/dormitories/$dorm/menus/week" | jq -e '.days | length == 7' >/dev/null || fail "week"

code="$(curl -sS -o /dev/null -w '%{http_code}' -X PUT "${auth[@]}" -H 'Content-Type: application/json' \
  --data '{"value":4}' "$api/dormitories/$dorm/meals/$meal/my-rating")"
[ "$code" = 201 ] || fail "rating returned $code"
curl -fsS "${auth[@]}" "$api/dormitories/$dorm/meals/$meal" | jq -e '.my_rating == 4' >/dev/null || fail "my_rating"

code="$(curl -sS -o /dev/null -w '%{http_code}' "$api/dormitories/$dorm/menus/today")"
[ "$code" = 401 ] || fail "anonymous request returned $code"

# Web login: HttpOnly cookies, CSRF header required on unsafe requests.
jar="$tmp/cookies"
curl -fsS -c "$jar" -H "Origin: $base" -H 'Content-Type: application/json' \
  --data "$(json '{email: $e, password: $p}')" "$api/auth/web/login" |
  jq -e '.user.email != null and (has("access_token") | not)' >/dev/null || fail "web login"
csrf="$(awk '$6 == "kk_csrf" || $6 == "__Host-kk_csrf" {print $7}' "$jar")"
[ -n "$csrf" ] || fail "CSRF cookie"
curl -fsS -b "$jar" "$api/me" | jq -e '.email != null' >/dev/null || fail "cookie session"
code="$(curl -sS -o /dev/null -w '%{http_code}' -b "$jar" -H "Origin: $base" -X POST "$api/dormitories/$dorm/leave")"
[ "$code" = 403 ] || fail "unsafe cookie request without CSRF token returned $code"

# Menu integration: an API key with menus:write imports a menu that members then see.
key="$(curl -fsS "${auth[@]}" -H 'Content-Type: application/json' \
  --data '{"name":"smoke test","scopes":["menus:write"],"expires_in_days":1}' "$api/dormitories/$dorm/api-keys" | jq -r '.key')"
if [ -z "$key" ] || [ "$key" = null ]; then fail "API key"; fi
day="$(date -u -d '+20 days' +%F 2>/dev/null || date -u -v+20d +%F)"
# The script also runs again on a restarted stack (CI), where the menu of that day exists: the
# first import creates or updates it but must add this run's meal; the repeat changes nothing new.
dish="Smoke lecsó $(od -An -N4 -tx1 /dev/urandom | tr -d ' \n')"
import='{"menus":[{"menu_date":"'"$day"'","meals":[{"name":"'"$dish"'","category":"Főétel","allergens":[]}]}]}'
curl -fsS -H "X-API-Key: $key" -H 'Content-Type: application/json' --data "$import" "$api/dormitories/$dorm/menus/import" |
  jq -e '.data[0].meals_created == 1' >/dev/null || fail "import"
curl -fsS -H "X-API-Key: $key" -H 'Content-Type: application/json' --data "$import" "$api/dormitories/$dorm/menus/import" |
  jq -e '.data[0].outcome == "updated" and .data[0].meals_updated == 1 and .data[0].meals_created == 0 and .data[0].meals_removed == 0' >/dev/null ||
  fail "import is not idempotent"
curl -fsS "${auth[@]}" "$api/dormitories/$dorm/menus/week?date=$day" |
  jq -e --arg d "$dish" '[.days[].menus[].meals[].name] | index($d) != null' >/dev/null || fail "imported menu not visible"
code="$(curl -sS -o /dev/null -w '%{http_code}' -H "X-API-Key: $key" "$api/me")"
[ "$code" = 403 ] || fail "API key on a user-only endpoint returned $code"

if [ -n "${SMOKE_TOKEN_FILE:-}" ]; then
  umask 077
  printf '%s' "$token" >"$SMOKE_TOKEN_FILE"
fi
echo "smoke test passed"
