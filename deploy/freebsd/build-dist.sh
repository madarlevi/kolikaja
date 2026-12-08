#!/bin/sh
# SPDX-License-Identifier: AGPL-3.0-only
# Copyright (C) 2026 madarlevi
#
# Builds the FreeBSD release archive of KoliKaja (docs/DECISIONS.md T-77): the same programs, web app
# and licence files as the container image (deploy/docker/api.Dockerfile), cross-compiled for FreeBSD,
# plus the jail installer.
#
#   deploy/freebsd/build-dist.sh <version> <output dir> <arch>...      arch: amd64, arm64
#
# Example: deploy/freebsd/build-dist.sh v0.7.0 dist amd64 arm64
# writes dist/kolikaja-v0.7.0-freebsd-amd64.tar.gz and .sha256 (and the same for arm64).
# Runs on Linux, macOS or FreeBSD with Go (version from apps/api/go.mod), Node.js and npm.
# Set KOLIKAJA_SKIP_WEB_BUILD=1 to reuse an existing apps/web/dist.
set -eu

if [ "$#" -lt 3 ]; then
  echo "usage: $0 <version> <output dir> <amd64|arm64>..." >&2
  exit 2
fi
version="$1"
out="$2"
shift 2
case "$version" in
  *[!A-Za-z0-9._-]* | "") echo "invalid version: $version" >&2; exit 2 ;;
esac

root="$(cd "$(dirname "$0")/../.." && pwd)"
mkdir -p "$out"
out="$(cd "$out" && pwd)"
work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT

if [ "${KOLIKAJA_SKIP_WEB_BUILD:-0}" != 1 ]; then
  (cd "$root/apps/web" && npm ci --ignore-scripts --no-audit --no-fund && npm run build)
fi
for f in index.html LICENSE.txt third-party-licenses.txt; do
  [ -f "$root/apps/web/dist/$f" ] || { echo "apps/web/dist/$f is missing (npm run build)" >&2; exit 1; }
done

sha256_line() {
  if command -v sha256sum >/dev/null 2>&1; then
    sha256sum "$1"
  else
    printf '%s  %s\n' "$(sha256 -q "$1")" "$1"
  fi
}

for arch in "$@"; do
  case "$arch" in
    amd64 | arm64) ;;
    *) echo "unsupported arch: $arch (amd64, arm64)" >&2; exit 2 ;;
  esac
  name="kolikaja-${version}-freebsd-${arch}"
  stage="$work/$name"
  mkdir -p "$stage/app" "$stage/doc/licenses" "$stage/jail"

  # Same flags as the image build: static, trimmed, version stamped into the API.
  (
    cd "$root/apps/api"
    export CGO_ENABLED=0 GOOS=freebsd GOARCH="$arch" GOFLAGS=-trimpath
    go build -ldflags "-s -w -X main.version=${version}" -o "$stage/app/api" ./cmd/api
    go build -ldflags "-s -w" -o "$stage/app/migrate" ./cmd/migrate
    go build -ldflags "-s -w" -o "$stage/app/admin" ./cmd/admin

    # Licence texts of the Go toolchain and every linked module, like the image (/usr/share/doc/kolikaja).
    mkdir -p "$stage/doc/licenses/go"
    cp "$(go env GOROOT)/LICENSE" "$(go env GOROOT)/PATENTS" "$stage/doc/licenses/go/"
    go list -deps -f '{{with .Module}}{{if not .Main}}{{.Path}}@{{.Version}} {{.Dir}}{{end}}{{end}}' ./cmd/... | sort -u |
      while read -r mod dir; do
        mkdir -p "$stage/doc/licenses/$mod"
        for f in "$dir"/LICENSE* "$dir"/LICENCE* "$dir"/COPYING* "$dir"/NOTICE* "$dir"/PATENTS*; do
          if [ -f "$f" ]; then cp "$f" "$stage/doc/licenses/$mod/"; fi
        done
        if [ -z "$(ls -A "$stage/doc/licenses/$mod")" ]; then echo "no licence file for $mod" >&2; exit 1; fi
      done
  )
  cp -R "$root/apps/web/dist" "$stage/app/web"
  cp "$root/LICENSE" "$root/THIRD_PARTY_LICENSES.md" "$stage/doc/"
  cp "$root/LICENSE" "$stage/LICENSE"

  cp "$root/deploy/freebsd/kolikaja-jail.sh" "$stage/kolikaja-jail.sh"
  cp "$root/deploy/freebsd/README.md" "$stage/README.md"
  cp "$root/deploy/env.example" "$stage/env.example"
  cp "$root/deploy/freebsd/jail/kolikaja.rc" "$root/deploy/freebsd/jail/kolikaja-run" \
    "$root/deploy/freebsd/jail/newsyslog-kolikaja.conf" "$stage/jail/"
  printf '%s\n' "$version" > "$stage/VERSION"
  printf '%s\n' "$arch" > "$stage/ARCH"
  chmod 0555 "$stage/app/api" "$stage/app/migrate" "$stage/app/admin" "$stage/kolikaja-jail.sh" \
    "$stage/jail/kolikaja.rc" "$stage/jail/kolikaja-run"

  if tar --version 2>/dev/null | grep -q GNU; then
    tar -C "$work" --owner=0 --group=0 --numeric-owner -czf "$out/$name.tar.gz" "$name"
  else
    tar -C "$work" --uid 0 --gid 0 -czf "$out/$name.tar.gz" "$name"
  fi
  (cd "$out" && sha256_line "$name.tar.gz" > "$name.tar.gz.sha256" && cat "$name.tar.gz.sha256")
done
