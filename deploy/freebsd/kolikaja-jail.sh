#!/bin/sh
# SPDX-License-Identifier: AGPL-3.0-only
# Copyright (C) 2026 madarlevi
#
# KoliKaja in FreeBSD jails (docs/DECISIONS.md T-77): the same layout as docker-compose.yml.
#
#   jail "kolikaja"     /app/api as uid 65532, the web app and the API on port 8080
#   jail "kolikaja-db"  PostgreSQL 17 without any network (ip4/ip6 disabled, no TCP listener);
#                       the app reaches it only through a shared socket directory
#
# Data lives outside the jails, like the Docker volumes, so the jails can be rebuilt at any time:
#   /var/db/kolikaja/data       kolikaja:/data              (kolikaja-data: generated login key)
#   /var/db/kolikaja/postgres   kolikaja-db:/var/db/postgres (kolikaja-db: the database)
#   /var/db/kolikaja/socket     kolikaja-db:/var/run/postgresql and kolikaja:/run/postgresql
#                                                           (kolikaja-db-socket)
#   /usr/local/etc/kolikaja/kolikaja.env                    (the optional .env, read-only in the jail)
#
# Run as root on the FreeBSD host (14 or newer) from an extracted release archive
# kolikaja-vX.Y.Z-freebsd-<arch>.tar.gz:
#   sh kolikaja-jail.sh install              create both jails and start KoliKaja
#   sh kolikaja-jail.sh update               install this archive's version and restart the app
#   sh kolikaja-jail.sh start|stop|restart|status
#   sh kolikaja-jail.sh logs [db]            follow the app (or database) log
#   sh kolikaja-jail.sh admin <command>...   the admin CLI: promote, demo-data
#   sh kolikaja-jail.sh psql                 a database shell
#   sh kolikaja-jail.sh backup <file>        pg_dump of the database (custom format)
#
# Settings (environment variables of this script; install writes them into the jail configuration):
#   KOLIKAJA_IP4, KOLIKAJA_IP6   addresses of the app jail, e.g. "em0|192.168.1.50/24"; empty: the
#                                jail shares the host's addresses (port 8080 on every interface,
#                                like the Docker port mapping 8080:8080)
#   KOLIKAJA_JAILS_DIR           /usr/local/jails      KOLIKAJA_DATA  /var/db/kolikaja
#   KOLIKAJA_ETC                 /usr/local/etc/kolikaja
#   KOLIKAJA_RELEASE             FreeBSD release of the jails (default: the host's, e.g. 14.3-RELEASE)
#   KOLIKAJA_BASE                a local base.txz instead of downloading it
#   KOLIKAJA_MIRROR              https://download.freebsd.org
set -eu

app_jail=kolikaja
db_jail=kolikaja-db
app_uid=65532
pg_major=17

jails_dir="${KOLIKAJA_JAILS_DIR:-/usr/local/jails}"
data="${KOLIKAJA_DATA:-/var/db/kolikaja}"
etc="${KOLIKAJA_ETC:-/usr/local/etc/kolikaja}"
mirror="${KOLIKAJA_MIRROR:-https://download.freebsd.org}"
app_root="$jails_dir/$app_jail"
db_root="$jails_dir/$db_jail"
dist="$(cd "$(dirname "$0")" && pwd)"

say() { printf '==> %s\n' "$*"; }
die() { printf 'kolikaja-jail: %s\n' "$*" >&2; exit 1; }

# The settings are written into jail.conf and fstab-style mount lines: no blanks, quotes or separators.
for v in "$jails_dir" "$data" "$etc" "${KOLIKAJA_IP4:-}" "${KOLIKAJA_IP6:-}"; do
  case "$v" in
    *[[:space:]]* | *[\"\;{}]* | *"\\"*) die "invalid setting: $v" ;;
  esac
done
for v in "$jails_dir" "$data" "$etc"; do
  case "$v" in /?*) ;; *) die "paths must be absolute: $v" ;; esac
done
case "$mirror" in
  https://*) ;;
  *) die "KOLIKAJA_MIRROR must be an https:// address (base.txz is checked against the mirror's MANIFEST)" ;;
esac

usage() {
  sed -n '/^# Run as root/,/^#   sh kolikaja-jail.sh backup/p' "$0" | sed 's/^# \{0,1\}//'
  exit 2
}

need_root() {
  [ "$(uname -s)" = FreeBSD ] || die "this script runs on FreeBSD"
  [ "$(id -u)" = 0 ] || die "run it as root"
}

running() { jls -j "$1" jid >/dev/null 2>&1; }

# Runs a command that may start daemons (jails, services) with its input from /dev/null and its
# output in a file, so that no daemon keeps the caller's terminal or pipe open (an SSH session
# running this script would never end); the output is shown only when the command fails.
detached() {
  out="$(mktemp -t kolikaja-jail)"
  st=0
  "$@" </dev/null >"$out" 2>&1 || st=$?
  [ "$st" = 0 ] || cat "$out" >&2
  rm -f "$out"
  return "$st"
}

# Runs a command in the database jail with a clean environment and the shared socket directory.
db_exec() { jexec -l -d / "$db_jail" env PGHOST=/var/run/postgresql "$@"; }

# Runs a KoliKaja program in the app jail as the app user, with the Docker settings (kolikaja-run).
app_exec() { jexec -l -d / -U kolikaja "$app_jail" /usr/local/libexec/kolikaja-run "$@"; }

check_dist() {
  [ -x "$dist/app/api" ] && [ -f "$dist/app/web/index.html" ] && [ -f "$dist/jail/kolikaja.rc" ] ||
    die "run this script from an extracted kolikaja-vX.Y.Z-freebsd-<arch>.tar.gz (app/ and jail/ next to it)"
  host_arch="$(uname -p)"
  [ "$host_arch" = aarch64 ] && host_arch=arm64
  dist_arch="$(cat "$dist/ARCH" 2>/dev/null || echo unknown)"
  [ "$dist_arch" = "$host_arch" ] || die "this archive is for $dist_arch, the host is $host_arch"
}

# --- FreeBSD base system for the jails -------------------------------------------------------------

base_txz() {
  if [ -n "${KOLIKAJA_BASE:-}" ]; then
    [ -f "$KOLIKAJA_BASE" ] || die "KOLIKAJA_BASE=$KOLIKAJA_BASE does not exist"
    echo "$KOLIKAJA_BASE"
    return
  fi
  release="${KOLIKAJA_RELEASE:-$(freebsd-version -u | sed 's/-p[0-9]*$//')}"
  case "$release" in
    *-RELEASE) ;;
    *) die "the host runs $release; set KOLIKAJA_RELEASE (for example 14.3-RELEASE) or KOLIKAJA_BASE" ;;
  esac
  m="$(uname -m)"
  p="$(uname -p)"
  dir="$m"
  [ "$m" = "$p" ] || dir="$m/$p"
  url="$mirror/releases/$dir/$release"
  cache="$jails_dir/media/$release-$p"
  if [ ! -f "$cache/base.txz" ]; then
    mkdir -p "$cache"
    say "downloading $url/base.txz" >&2
    fetch -q -o "$cache/MANIFEST" "$url/MANIFEST"
    fetch -q -o "$cache/base.txz.part" "$url/base.txz"
    want="$(awk '$1 == "base.txz" { print $2 }' "$cache/MANIFEST")"
    got="$(sha256 -q "$cache/base.txz.part")"
    [ -n "$want" ] && [ "$want" = "$got" ] || { rm -f "$cache/base.txz.part"; die "base.txz checksum mismatch"; }
    mv "$cache/base.txz.part" "$cache/base.txz"
  fi
  echo "$cache/base.txz"
}

make_root() {
  root="$1"
  if [ -d "$root" ]; then
    return
  fi
  [ ! -e "$root.part" ] ||
    die "$root.part is left from an interrupted install; remove it (chflags -R noschg $root.part; rm -r $root.part) and run install again"
  say "creating $root"
  mkdir -p "$root.part"
  tar -xpf "$2" -C "$root.part"
  cp /etc/resolv.conf "$root.part/etc/resolv.conf" 2>/dev/null || true
  # The CA certificates (outgoing HTTPS of the photo sources, pkg).
  certctl -D "$root.part" rehash >/dev/null 2>&1 || true
  mv "$root.part" "$root"
}

add_app_user() {
  pw -R "$1" groupshow kolikaja >/dev/null 2>&1 || pw -R "$1" groupadd kolikaja -g "$app_uid"
  pw -R "$1" usershow kolikaja >/dev/null 2>&1 ||
    pw -R "$1" useradd kolikaja -u "$app_uid" -g kolikaja -c "KoliKaja" -d /nonexistent -s /usr/sbin/nologin
}

# --- database jail -----------------------------------------------------------------------------------

setup_db_root() {
  if [ ! -x "$db_root/usr/local/bin/postgres" ]; then
    say "installing PostgreSQL $pg_major into $db_jail (pkg from the host; the jail has no network)"
    pkg -N >/dev/null 2>&1 || ASSUME_ALWAYS_YES=yes pkg bootstrap -y >/dev/null
    cp /etc/resolv.conf "$db_root/etc/resolv.conf"
    devfs_mounted=0
    if ! running "$db_jail"; then
      mount -t devfs devfs "$db_root/dev"
      devfs_mounted=1
      # Only the devices a jail sees (ruleset 4, devfsrules_jail) for the package scripts.
      devfs -m "$db_root/dev" ruleset 4
      devfs -m "$db_root/dev" rule applyset
    fi
    status=0
    ASSUME_ALWAYS_YES=yes pkg -c "$db_root" install -y "postgresql${pg_major}-server" || status=$?
    [ "$devfs_mounted" = 0 ] || umount "$db_root/dev"
    rm -f "$db_root/etc/resolv.conf"
    [ "$status" = 0 ] || die "pkg install postgresql${pg_major}-server failed"
  fi
  # The app user exists in the database jail too: peer authentication maps uid 65532 to "kolikaja".
  # PostgreSQL gives its socket the group kolikaja (mode 0770), so postgres has to be a member.
  add_app_user "$db_root"
  pw -R "$db_root" groupmod kolikaja -m postgres
  mkdir -p "$db_root/var/db/postgres" "$db_root/var/run/postgresql"
  sysrc -f "$db_root/etc/rc.conf" sendmail_enable=NONE syslogd_flags=-ss \
    postgresql_data="/var/db/postgres/data$pg_major" >/dev/null
  pg_uid="$(pw -R "$db_root" usershow postgres | cut -d: -f3)"
  pg_gid="$(pw -R "$db_root" usershow postgres | cut -d: -f4)"
  install -d -o "$pg_uid" -g "$pg_gid" -m 0700 "$data/postgres"
  install -d -o "$pg_uid" -g "$app_uid" -m 0750 "$data/socket"
}

# Writes stdin to a file of the database cluster as postgres inside the jail, so that nothing in the
# cluster directory (writable by postgres) can redirect a write of host root through a symlink.
pg_write() { jexec -l -d / -U postgres "$db_jail" /bin/sh -c 'umask 077 && cat > "$1"' sh "$1"; }
pg_append() { jexec -l -d / -U postgres "$db_jail" /bin/sh -c 'umask 077 && cat >> "$1"' sh "$1"; }

init_db() {
  pgdata="$data/postgres/data$pg_major"
  if [ ! -f "$pgdata/PG_VERSION" ]; then
    say "creating the database cluster"
    # The superuser is "kolikaja", like POSTGRES_USER in docker-compose.yml. C.UTF-8 sorts by code
    # point, like the musl-based postgres:17-alpine image.
    jexec -l -d / -U postgres "$db_jail" /usr/local/bin/initdb -D "/var/db/postgres/data$pg_major" \
      -U kolikaja -E UTF8 --locale=C.UTF-8 --auth-local=peer --auth-host=reject >/dev/null
    # Peer authentication instead of the container's "trust": only the app user (uid 65532) and root
    # inside the database jail may connect, both as the role kolikaja; the socket itself is 0770
    # with the group kolikaja (T-77).
    jpgdata="/var/db/postgres/data$pg_major"
    pg_write "$jpgdata/pg_hba.conf" <<'EOF'
# KoliKaja (kolikaja-jail.sh): Unix socket only, peer authentication through the map in pg_ident.conf.
# TYPE  DATABASE  USER  METHOD
local   all       all   peer map=kolikaja
EOF
    pg_write "$jpgdata/pg_ident.conf" <<'EOF'
# KoliKaja (kolikaja-jail.sh): operating system user -> database role.
# MAPNAME   SYSTEM-USERNAME  PG-USERNAME
kolikaja    kolikaja         kolikaja
kolikaja    root             kolikaja
EOF
    pg_append "$jpgdata/postgresql.conf" <<'EOF'

# KoliKaja (kolikaja-jail.sh): no network listener at all, like "postgres -c listen_addresses=" in
# docker-compose.yml; the socket is in the directory shared with the app jail.
listen_addresses = ''
unix_socket_directories = '/var/run/postgresql'
unix_socket_group = 'kolikaja'
unix_socket_permissions = 0770
# The port's default is syslog; files in the cluster's log directory like the container's stderr log.
log_destination = 'stderr'
logging_collector = on
log_directory = 'log'
log_filename = 'postgresql-%a.log'
log_truncate_on_rotation = on
log_rotation_age = 1d
EOF
  fi
  sysrc -f "$db_root/etc/rc.conf" postgresql_enable=YES >/dev/null
  if ! jexec -l -d / "$db_jail" service postgresql status >/dev/null 2>&1; then
    detached jexec -l -d / "$db_jail" service postgresql start
  fi
  i=0
  until db_exec pg_isready -q -U kolikaja -d postgres; do
    i=$((i + 1))
    [ "$i" -lt 60 ] || die "PostgreSQL did not start (logs: $pgdata/log)"
    sleep 1
  done
  if [ "$(db_exec psql -U kolikaja -d postgres -Atc "select count(*) from pg_database where datname = 'kolikaja'")" != 1 ]; then
    db_exec createdb -U kolikaja -O kolikaja kolikaja
  fi
}

# --- app jail ----------------------------------------------------------------------------------------

install_app_files() {
  say "installing KoliKaja $(cat "$dist/VERSION") into $app_jail"
  rm -rf "$app_root/app.new"
  cp -Rp "$dist/app" "$app_root/app.new"
  chown -R root:wheel "$app_root/app.new"
  if [ -d "$app_root/app" ]; then
    rm -rf "$app_root/app.old"
    mv "$app_root/app" "$app_root/app.old"
  fi
  mv "$app_root/app.new" "$app_root/app"
  rm -rf "$app_root/app.old"
  rm -rf "$app_root/usr/share/doc/kolikaja"
  cp -Rp "$dist/doc" "$app_root/usr/share/doc/kolikaja"
  chown -R root:wheel "$app_root/usr/share/doc/kolikaja"
  mkdir -p "$app_root/usr/local/etc/rc.d" "$app_root/usr/local/libexec" "$app_root/usr/local/etc/newsyslog.conf.d"
  install -o root -g wheel -m 0555 "$dist/jail/kolikaja.rc" "$app_root/usr/local/etc/rc.d/kolikaja"
  install -o root -g wheel -m 0555 "$dist/jail/kolikaja-run" "$app_root/usr/local/libexec/kolikaja-run"
  install -o root -g wheel -m 0644 "$dist/jail/newsyslog-kolikaja.conf" \
    "$app_root/usr/local/etc/newsyslog.conf.d/kolikaja.conf"
  cp /etc/resolv.conf "$app_root/etc/resolv.conf" 2>/dev/null || true
}

setup_app_root() {
  add_app_user "$app_root"
  # Mount points of the shared directories, at the paths of the container image.
  mkdir -p "$app_root/data" "$app_root/run/postgresql" "$app_root/usr/local/etc/kolikaja"
  install_app_files
  sysrc -f "$app_root/etc/rc.conf" kolikaja_enable=YES sendmail_enable=NONE syslogd_flags=-ss >/dev/null
  install -d -o "$app_uid" -g "$app_uid" -m 0700 "$data/data"
  # The settings file (optional, like .env): readable by the app user, not by other users.
  install -d -o root -g "$app_uid" -m 0750 "$etc"
  install -o root -g wheel -m 0644 "$dist/env.example" "$etc/kolikaja.env.sample"
  if [ ! -e "$etc/kolikaja.env" ]; then
    cat > "$etc/kolikaja.env" <<'EOF'
# KoliKaja settings (optional). Same names and format as the .env file of the Docker install:
# KEY=value lines; see kolikaja.env.sample next to this file for every setting.
# Apply changes with: sh kolikaja-jail.sh restart
EOF
  fi
  chown root:"$app_uid" "$etc/kolikaja.env"
  chmod 0640 "$etc/kolikaja.env"
}

# --- jail configuration ------------------------------------------------------------------------------

common_params() {
  cat <<EOF
  path = "$1";
  host.hostname = "$2";
  mount.devfs;
  devfs_ruleset = 4;
  enforce_statfs = 2;
  children.max = 0;
  allow.unprivileged_proc_debug = 0;
  exec.clean;
  exec.start = "/bin/sh /etc/rc";
  exec.stop = "/bin/sh /etc/rc.shutdown jail";
  exec.consolelog = "/var/log/jail_console_$2.log";
EOF
}

write_jail_conf() {
  mkdir -p /etc/jail.conf.d
  {
    echo "# Generated by kolikaja-jail.sh (KoliKaja, docs/DECISIONS.md T-77). PostgreSQL without any network."
    echo "$db_jail {"
    common_params "$db_root" "$db_jail"
    cat <<EOF
  ip4 = disable;
  ip6 = disable;
  sysvshm = new;
  sysvsem = new;
  sysvmsg = new;
  mount += "$data/postgres $db_root/var/db/postgres nullfs rw 0 0";
  mount += "$data/socket $db_root/var/run/postgresql nullfs rw 0 0";
}
EOF
  } > "/etc/jail.conf.d/$db_jail.conf"

  {
    echo "# Generated by kolikaja-jail.sh (KoliKaja, docs/DECISIONS.md T-77)."
    echo "$app_jail {"
    common_params "$app_root" "$app_jail"
    if [ -n "${KOLIKAJA_IP4:-}${KOLIKAJA_IP6:-}" ]; then
      if [ -n "${KOLIKAJA_IP4:-}" ]; then echo "  ip4.addr = \"$KOLIKAJA_IP4\";"; else echo "  ip4 = disable;"; fi
      if [ -n "${KOLIKAJA_IP6:-}" ]; then echo "  ip6.addr = \"$KOLIKAJA_IP6\";"; else echo "  ip6 = disable;"; fi
    else
      echo "  ip4 = inherit;"
      echo "  ip6 = inherit;"
    fi
    cat <<EOF
  mount += "$data/data $app_root/data nullfs rw 0 0";
  mount += "$data/socket $app_root/run/postgresql nullfs rw 0 0";
  mount += "$etc $app_root/usr/local/etc/kolikaja nullfs ro 0 0";
}
EOF
  } > "/etc/jail.conf.d/$app_jail.conf"
}

enable_jails() {
  sysrc jail_enable=YES >/dev/null
  list="$(sysrc -n jail_list 2>/dev/null || true)"
  if [ -z "$list" ] && [ -f /etc/jail.conf ] && grep -q '{' /etc/jail.conf; then
    # An empty jail_list starts every jail of /etc/jail.conf; setting it would stop that.
    echo "note: jail_list is empty and /etc/jail.conf defines jails; add \"$db_jail $app_jail\" to jail_list" \
      "together with your jails so that KoliKaja starts at boot" >&2
  else
    sysrc jail_list+="$db_jail $app_jail" >/dev/null
  fi
}

start_jail() { running "$1" || detached service jail start "$1"; }

wait_healthy() {
  i=0
  until app_exec /app/api healthcheck >/dev/null 2>&1; do
    i=$((i + 1))
    if [ "$i" -ge 90 ]; then
      tail -n 30 "$app_root/var/log/kolikaja.log" >&2 || true
      app_exec /app/api healthcheck >&2 || true
      die "KoliKaja did not become ready"
    fi
    sleep 2
  done
}

# --- commands ----------------------------------------------------------------------------------------

cmd_install() {
  need_root
  check_dist
  base="$(base_txz)"
  # Only root may enter the data and jail directories on the host, like /var/lib/docker: the
  # nullfs mounts are also visible under the jail roots, and host users must not reach the socket
  # or the database files through either path (jails do not need the parent directories).
  mkdir -p "$jails_dir" "$data"
  chown root:wheel "$data"
  chmod 0700 "$data" "$jails_dir"
  make_root "$db_root" "$base"
  make_root "$app_root" "$base"
  setup_db_root
  setup_app_root
  write_jail_conf
  enable_jails
  start_jail "$db_jail"
  init_db
  start_jail "$app_jail"
  # A running app restarts, so that a newer archive's programs are in use.
  if jexec -l -d / "$app_jail" service kolikaja status >/dev/null 2>&1; then
    detached jexec -l -d / "$app_jail" service kolikaja restart
  else
    detached jexec -l -d / "$app_jail" service kolikaja start
  fi
  wait_healthy
  say "KoliKaja $(cat "$dist/VERSION") is running on port 8080. Open it in a browser to create the first administrator."
}

cmd_update() {
  need_root
  check_dist
  [ -d "$app_root/app" ] || die "KoliKaja is not installed; run: sh $0 install"
  if running "$app_jail"; then
    detached jexec -l -d / "$app_jail" service kolikaja stop || true
  fi
  install_app_files
  start_jail "$db_jail"
  if running "$app_jail"; then
    detached jexec -l -d / "$app_jail" service kolikaja start
  else
    start_jail "$app_jail"
  fi
  wait_healthy
  say "KoliKaja $(cat "$dist/VERSION") is running. Database migrations ran on start."
}

cmd_start() {
  start_jail "$db_jail"
  start_jail "$app_jail"
  wait_healthy
  cmd_status
}

# The app first, like "docker compose down" stops dependants before the database.
cmd_stop() {
  if running "$app_jail"; then detached service jail stop "$app_jail"; fi
  if running "$db_jail"; then detached service jail stop "$db_jail"; fi
}

cmd_status() {
  need_root
  for j in "$db_jail" "$app_jail"; do
    if running "$j"; then echo "$j: running"; else echo "$j: stopped"; fi
  done
  if running "$app_jail" && app_exec /app/api healthcheck >/dev/null 2>&1; then
    echo "kolikaja: ready"
  else
    echo "kolikaja: not ready"
    return 1
  fi
}

cmd="${1:-}"
[ "$#" -eq 0 ] || shift
case "$cmd" in
  install) cmd_install ;;
  update) cmd_update ;;
  start) need_root; cmd_start ;;
  stop) need_root; cmd_stop ;;
  restart) need_root; cmd_stop; cmd_start ;;
  status) cmd_status ;;
  logs)
    need_root
    if [ "${1:-}" = db ]; then
      # The newest file of the weekly ring (postgresql-Mon.log ... postgresql-Sun.log, in UTC),
      # read as postgres inside the jail.
      jexec -l -d / -U postgres "$db_jail" /bin/sh -c \
        'exec tail -n 100 -F "$(ls -t "$1"/log/postgresql-*.log | head -n 1)"' sh "/var/db/postgres/data$pg_major"
    else
      tail -n 100 -F "$app_root/var/log/kolikaja.log"
    fi
    ;;
  admin) need_root; app_exec /app/admin "$@" ;;
  psql) need_root; db_exec psql -U kolikaja kolikaja ;;
  backup)
    need_root
    [ "$#" -eq 1 ] || die "usage: $0 backup <file>"
    # The dump holds e-mail addresses and password hashes: readable by root only.
    (umask 077 && db_exec pg_dump -U kolikaja --format=custom kolikaja > "$1")
    say "database written to $1; keep $data/data as well (the login signing key)"
    ;;
  *) usage ;;
esac
