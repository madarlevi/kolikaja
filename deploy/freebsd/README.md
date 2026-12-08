<!-- SPDX-License-Identifier: AGPL-3.0-only -->
<!-- Copyright (C) 2026 madarlevi -->

# KoliKaja on FreeBSD (jails)

KoliKaja runs on FreeBSD 14 and 15 (amd64 and arm64) in two jails, built the same way as the
Docker install (`docker-compose.yml`, docs/DECISIONS.md T-77):

| Docker Compose                         | FreeBSD jails                                                     |
|----------------------------------------|-------------------------------------------------------------------|
| container `kolikaja` (`/app/api`, uid 65532) | jail `kolikaja`: the same programs in `/app`, run as `kolikaja` (uid 65532) by daemon(8) |
| container `kolikaja-db` (`postgres:17-alpine`, `network_mode: none`, `listen_addresses=`) | jail `kolikaja-db`: PostgreSQL 17 from pkg, `ip4`/`ip6` disabled, no TCP listener |
| volume `kolikaja-db-socket`            | `/var/db/kolikaja/socket`, shared by both jails (nullfs)          |
| volume `kolikaja-data` (`/data`)       | `/var/db/kolikaja/data` (`/data` in the jail)                     |
| volume `kolikaja-db`                   | `/var/db/kolikaja/postgres`                                       |
| optional `.env`                        | optional `/usr/local/etc/kolikaja/kolikaja.env` (same names and format) |
| port `8080:8080`                       | port 8080 on the host's addresses (or a jail address of its own)  |
| `restart: unless-stopped`, health check | daemon(8) restarts the API; `service kolikaja healthcheck` in the jail |

Data lives outside the jails, so a jail can be deleted and created again at any time, like a container.
Like `/var/lib/docker`, the data and jail directories are open to root only (mode 0700). The database
is a little stricter than in Docker: its socket is only for the group of the app user (mode 0770), and
peer authentication lets only the app user and root inside the database jail connect, as the role
`kolikaja`.

Deliberate differences from Docker:

- **Network:** by default the app jail shares the host's addresses (`ip4 = inherit`), so the API
  listens on port 8080 of every host address, like the Docker port mapping, but it can also reach
  services that listen only on the host's loopback (127.0.0.1, ::1), which a Docker container cannot.
  If the host runs such services, give the jail an address of its own (`KOLIKAJA_IP4`, below).
- **Patches:** the jails start from the base system of the host's `x.y-RELEASE`. Apply the security
  patches right after `install` (see Updates).

## Install

You need root on a FreeBSD 14 or 15 host with `pkg` and internet access (for the FreeBSD base system
of the jails and the PostgreSQL package). Each release on
<https://github.com/madarlevi/kolikaja/releases> has an archive per architecture
(`uname -p`: `amd64`, or `aarch64` = `arm64`):

```sh
v=v0.7.0                                   # the release you want
a=amd64                                    # or arm64
fetch https://github.com/madarlevi/kolikaja/releases/download/$v/kolikaja-$v-freebsd-$a.tar.gz
fetch https://github.com/madarlevi/kolikaja/releases/download/$v/kolikaja-$v-freebsd-$a.tar.gz.sha256
sha256sum -c kolikaja-$v-freebsd-$a.tar.gz.sha256
tar -xzf kolikaja-$v-freebsd-$a.tar.gz
sh kolikaja-$v-freebsd-$a/kolikaja-jail.sh install
```

`install` downloads the FreeBSD base system of the host's release (checked against its MANIFEST),
creates `/usr/local/jails/kolikaja-db` and `/usr/local/jails/kolikaja`, installs PostgreSQL 17 into
the database jail from the host (that jail has no network), writes `/etc/jail.conf.d/kolikaja-db.conf`
and `/etc/jail.conf.d/kolikaja.conf`, adds both jails to `jail_list` (they start at boot) and starts
them. Open `http://<server>:8080` and create the first administrator, as with Docker.

Options are environment variables of the script, for example a separate address for the app jail
instead of the host's addresses:

```sh
KOLIKAJA_IP4="em0|192.168.1.50/24" sh kolikaja-$v-freebsd-$a/kolikaja-jail.sh install
```

| Variable | Default | Meaning |
|----------|---------|---------|
| `KOLIKAJA_IP4`, `KOLIKAJA_IP6` | empty: the host's addresses (`ip4 = inherit`) | address of the app jail, `interface\|address/prefix` |
| `KOLIKAJA_JAILS_DIR` | `/usr/local/jails` | where the jails are created |
| `KOLIKAJA_DATA` | `/var/db/kolikaja` | data, database and socket directories |
| `KOLIKAJA_ETC` | `/usr/local/etc/kolikaja` | the settings file |
| `KOLIKAJA_RELEASE` | the host's (`freebsd-version -u`) | FreeBSD release of the jails, e.g. `14.3-RELEASE` |
| `KOLIKAJA_BASE` | download | a local `base.txz` instead |
| `KOLIKAJA_MIRROR` | `https://download.freebsd.org` | mirror for `base.txz` |

Running `install` again with the same options is safe: it keeps the data and rewrites the jail
configuration. If `jail_list` was empty while `/etc/jail.conf` defines other jails, `install` leaves
`jail_list` alone (an empty list starts every jail) and tells you to add `kolikaja-db kolikaja` yourself.

## Settings

Every setting of the Docker install works here with the same name: copy the lines you need from
`/usr/local/etc/kolikaja/kolikaja.env.sample` into `/usr/local/etc/kolikaja/kolikaja.env`, then run
`sh kolikaja-jail.sh restart`. The format is the Docker `.env` format: `KEY=value` lines, `#` comments,
optional quotes, no shell expansion. The file is readable by root and the app user only (mode 0640):
keep the photo API keys in it to yourself.

## Everyday commands

Run them as root from the extracted archive (any version):

| Docker Compose | FreeBSD jails |
|----------------|---------------|
| `docker compose ps` | `sh kolikaja-jail.sh status` |
| `docker compose logs -f kolikaja` | `sh kolikaja-jail.sh logs` (database: `logs db`) |
| `docker compose restart` | `sh kolikaja-jail.sh restart` |
| `docker compose down` / `up -d` | `sh kolikaja-jail.sh stop` / `start` |
| `docker compose exec kolikaja /app/admin promote --email you@example.org` | `sh kolikaja-jail.sh admin promote --email you@example.org` |
| `docker compose exec kolikaja-db psql -U kolikaja kolikaja` | `sh kolikaja-jail.sh psql` |
| `docker compose exec -T kolikaja-db pg_dump -U kolikaja -Fc kolikaja > file` | `sh kolikaja-jail.sh backup file` |

Inside the jails the usual FreeBSD tools work too: `jexec kolikaja service kolikaja status`,
`jexec kolikaja service kolikaja healthcheck`, `jls`.

## Updates

- **KoliKaja:** download and extract the archive of the new release, then
  `sh kolikaja-<new version>-freebsd-<arch>/kolikaja-jail.sh update`. It replaces `/app` in the app jail
  and restarts it; database migrations run automatically on start, as with Docker.
- **PostgreSQL 17 packages** (security fixes): `pkg -c /usr/local/jails/kolikaja-db upgrade`, then
  `sh kolikaja-jail.sh restart`.
- **FreeBSD base of the jails** (security patches; also right after `install`): for each jail,

  ```sh
  for j in kolikaja-db kolikaja; do
    freebsd-update -b /usr/local/jails/$j --currently-running "$(jexec $j freebsd-version -u)" fetch install
  done
  sh kolikaja-jail.sh restart
  ```

  After upgrading the host to a new major release, upgrade the jails too (or move them away and run
  `install` again: the data stays).

## Backups

`sh kolikaja-jail.sh backup /backup/kolikaja-$(date +%F).dump` writes the database (custom format,
mode 0600: it contains e-mail addresses and password hashes). Keep `/var/db/kolikaja/data` as well
(it holds the login signing key; keep its mode 0600 in the copy). To restore into a fresh install:
`jexec -l kolikaja-db env PGHOST=/var/run/postgresql pg_restore -U kolikaja -d kolikaja --clean --if-exists < file`.

## Running it for real users

The advice of the main README applies: put a TLS reverse proxy (for example `www/caddy` or
`www/nginx` from pkg, on the host or in a jail of its own) in front of port 8080, set
`PUBLIC_BASE_URL=https://...` and `TRUSTED_PROXIES` in `kolikaja.env`, and limit port 8080 to the
proxy with `pf` or by giving the app jail a private address (`KOLIKAJA_IP4="lo1|10.0.0.2/32"` with
`cloned_interfaces="lo1"` in `/etc/rc.conf`, a proxy on the host connecting to 10.0.0.2:8080, and `pf`
NAT for the jail's outgoing HTTPS to the photo sources). With `ip4 = inherit` (the default) the API
listens on all of the host's addresses, like a Docker port mapping, and can reach the host's loopback
services (see above).

Before opening an instance to other people, also review the data protection duties that apply to you
as its operator, and fill in the legal links (`PRIVACY_POLICY_URL`, `TERMS_URL`, `OPERATOR_CONTACT`)
in `kolikaja.env`.

## Removing it

`sh kolikaja-jail.sh stop`, remove `kolikaja-db kolikaja` from `jail_list` (`sysrc jail_list-="kolikaja-db kolikaja"`)
and delete `/etc/jail.conf.d/kolikaja*.conf`. **Check that `mount -t nullfs` lists nothing under
`/usr/local/jails/kolikaja*`** (the data directories are mounted there while the jails run, and deleting a
jail directory with a mount inside it deletes the data). The jail directories contain files with the
`schg` flag: `chflags -R noschg /usr/local/jails/kolikaja /usr/local/jails/kolikaja-db` before deleting them.
`/var/db/kolikaja` holds all data; delete it only if you want to delete everything.

## Building the archive yourself

From a clone of the repository, on any system with Go and Node.js:
`deploy/freebsd/build-dist.sh v0.7.0 dist amd64` (it builds the web app, the programs for FreeBSD and the
licence files exactly like the container image). If you modify the code and let users reach it over a
network, AGPL section 13 requires you to offer them your modified source: set `SOURCE_CODE_URL` in
`kolikaja.env` to a URL where that source is available. Unmodified builds can keep the default.

## Licence and source code

KoliKaja is licensed under the GNU Affero General Public License v3.0 only: see `LICENSE` in this
archive. The source code of an archive `kolikaja-vX.Y.Z-...` is the tag `vX.Y.Z` of
<https://github.com/madarlevi/kolikaja> (also the "Source code" downloads of that release). Notices
and licence texts of the third-party components: `doc/THIRD_PARTY_LICENSES.md`, `doc/licenses/`,
and `app/web/third-party-licenses.txt` (served at `/third-party-licenses.txt`).

## How it is tested

The `FreeBSD jails` job of the CI workflow builds the archive and runs this install in real FreeBSD 14.5
and 15.1 virtual machines: the same smoke test as the Docker stack, the user of the app, no network and no
TCP listener in the database jail, peer authentication and the socket permissions, that host users cannot
enter the data or socket directories, the permissions of the login key, the settings file and the
backup, the settings format, a reboot (`service jail start` from `jail_list`), `update`, `restart`, `backup`, and no
errors or credentials in the log.
