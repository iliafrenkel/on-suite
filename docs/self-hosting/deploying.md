# Deploying ON Suite

> New here? Start with the [main README](../../README.md) for what ON Suite is.
> For working on the code, see the
> [developer guide](https://github.com/iliafrenkel/on-suite/blob/main/docs/developers/getting-started.md).
> This guide covers running it on a server. Just want it on your own
> computer? See [Running ON Suite on your own computer](running-locally.md).

ON Suite is one static binary plus one data directory. The data directory holds
the database, the backups and, if you use built-in TLS, the certificates —
copying it is a complete backup of the system.

## Install from a release

Download the archive for your server from the
[releases page](https://github.com/iliafrenkel/on-suite/releases). Archives
are named `on-suite_<version>_<os>_<arch>`: `.tar.gz` for `linux_amd64`,
`linux_arm64` (64-bit Raspberry Pi OS included) and `darwin_arm64`, and
`.zip` for `windows_amd64`. To confirm it was built by this project's release
workflow, see
[Verifying a release](https://github.com/iliafrenkel/on-suite/blob/main/docs/developers/releasing.md#verifying-a-release)
(optional).

The archive holds the binary, this guide and the systemd unit. Unpack it on
the server and install both:

```bash
tar -xzf on-suite_2.0.0_linux_arm64.tar.gz
sudo install -m 0755 onsuite /usr/local/bin/onsuite
sudo install -m 0644 docs/self-hosting/onsuite.service /etc/systemd/system/ && sudo systemctl daemon-reload
```

## Build from source

Alternatively, build the binary yourself from a checkout of the repository:

```bash
CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build \
  -trimpath -ldflags "-s -w -X main.version=$(git describe --tags --always)" \
  -o onsuite ./cmd/onsuite
```

`CGO_ENABLED=0` works because the SQLite driver is pure Go. The result has no
dynamic library dependencies and runs on any kernel of the right architecture.
Copy it and the systemd unit to the server:

```bash
scp onsuite server:/tmp/onsuite
ssh server 'sudo install -m 0755 /tmp/onsuite /usr/local/bin/onsuite'
scp docs/self-hosting/onsuite.service server:/tmp/
ssh server 'sudo install -m 0644 /tmp/onsuite.service /etc/systemd/system/ && sudo systemctl daemon-reload'
```

## Create the first account

Create the first account before starting the service, so there is never a
window in which the suite is running with no accounts:

```bash
sudo -u root onsuite user add ilia --admin --data-dir /var/lib/onsuite
sudo systemctl enable --now onsuite
```

The command prompts for a password without echoing it. Note that with
`DynamicUser=yes` systemd owns `/var/lib/onsuite`; if you create the account
before the first start, `chown` the directory to match or simply run
`onsuite user add` again afterwards with the service stopped.

Once you can sign in as an administrator, you can add further accounts at
**Admin → Manage users** (`/admin/users`) with the service running. Each new
account gets a one-time generated password that you pass on, and the user can
change it under **Account**. If an account (even the only admin) cannot sign
in, reset it from the server — this works with the service running:

```bash
sudo -u root onsuite user reset-password <name> --data-dir /var/lib/onsuite
```

## Choose a TLS story

**Behind a reverse proxy (recommended).** The service listens on
`127.0.0.1:8080` and the proxy terminates TLS. Because the process itself only
sees plain HTTP, pass `--secure-cookies` so session cookies are still marked
`Secure`. A minimal Caddy configuration:

```
on.example.com {
	reverse_proxy 127.0.0.1:8080
}
```

Run the proxy on the same machine. The sign-in limit and the AI access
limits count attempts per visitor, and when a request comes from
`127.0.0.1` the service takes the visitor's address from the last entry of
the `X-Forwarded-For` header. So the proxy must set that header, making
the address it actually saw the last entry, rather than passing the
visitor's own value through untouched. Caddy does this by default (it
replaces any incoming value with the address it saw). Without the header,
everyone behind the proxy shares one limit. Only put an HTTP proxy that
sets the header on `127.0.0.1`: a plain TCP or TLS pass-through there
(an SSH tunnel, say) would let visitors choose their own address.

**On its own.** Drop the proxy and let the binary obtain its own certificate:

```bash
onsuite serve --data-dir /var/lib/onsuite --tls-domain on.example.com
```

The listen address defaults to `:443`, and a plain-HTTP listener on `:80`
answers ACME challenges and redirects to HTTPS. If port 80 is unavailable, pass
`--tls-http-addr ""`; certificates are then obtained over TLS-ALPN-01 on 443
alone. Both ports are privileged, so the unit needs
`AmbientCapabilities=CAP_NET_BIND_SERVICE`.

## AI access

AI access (people connecting Claude, ChatGPT or Gemini to their own data)
is off by default. To turn it on, set `ONSUITE_MCP=on` and
`ONSUITE_PUBLIC_URL=https://on.example.com` (or `--mcp on` and
`--public-url`) and restart. The assistants' companies connect from their
own servers, so the public URL must be reachable from the internet, and
the proxy must pass `/.well-known/*`, `/oauth/*` and `/mcp` through
unchanged — no rewriting, no extra authentication in front of them. The
Caddy configuration above already does. The per-visitor limits on those
endpoints rely on `X-Forwarded-For` as described above. The
[admin guide](../user/admin.md#ai-access) covers the redirect allowlist
and managing connections.

## Time zone

Anything that works in calendar days follows the server's time zone: ON Notes'
due dates, ON Flash's daily limits, streak and Reviews-per-day chart, and ON
Reader's daily stats. The day rolls over at the server's midnight, so set the
server to the household's zone. On a normal Linux host that is the system
zone (`timedatectl set-timezone Australia/Melbourne`). The `TZ` environment
variable overrides it, e.g. `Environment=TZ=Australia/Melbourne` in the
systemd unit. The binary carries its own zone database, so this works on any
host.

## Backups

The server snapshots itself every 24 hours by default, keeping 7 snapshots in
`<data-dir>/backups`:

```bash
onsuite serve --backup-interval 24h --backup-keep 7 ...
```

Set `--backup-interval 0` to disable that and drive it externally instead:

```bash
onsuite backup --data-dir /var/lib/onsuite --keep 30
```

To take a one-off snapshot from the browser — before an upgrade, say — open
**Admin → Manage jobs** and press **Run now** on *database snapshot*. It works
even with `--backup-interval 0`, and it does not change the schedule.

Snapshots use SQLite's `VACUUM INTO`, so they are consistent without taking the
database offline. **Copying `onsuite.db` with `cp` while the server runs is not
safe** — use the command.

To restore: stop the service, replace `onsuite.db` with a snapshot, delete any
`onsuite.db-wal` and `onsuite.db-shm` beside it, start the service.

```bash
sudo systemctl stop onsuite
sudo cp /var/lib/onsuite/backups/onsuite-20260818T030000Z.db /var/lib/onsuite/onsuite.db
sudo rm -f /var/lib/onsuite/onsuite.db-wal /var/lib/onsuite/onsuite.db-shm
sudo systemctl start onsuite
```

Snapshots are not encrypted and contain everything every user has written. Send
them somewhere private.

## Update checks

Release builds contact GitHub (`api.github.com/repos/iliafrenkel/on-suite/releases/latest`)
once a day to check whether a newer ON Suite release is available. When one is,
administrators see a quiet dot on **Admin** in the sidebar and a note on
`/admin/` linking to its release notes. Nothing about your server or its users
is sent beyond the standard HTTPS request with `User-Agent: on-suite/<version>`.

Only builds whose version is a plain `X.Y.Z` (optionally `v`-prefixed) check:
`dev` builds, and self-built binaries whose `git describe` version is not
exactly on a tag (such as `v7.2.0-3-gabcdef`), never contact GitHub.

To turn update checks off completely, pass `--check-updates=false` or set
`ONSUITE_CHECK_UPDATES=false` and restart.

## Upgrades

**Take a snapshot first, with the binary currently installed** — before
replacing it. Migrations are forward-only and run automatically at startup,
and also on any command that touches the database, including `onsuite
backup`; once the new binary has been installed, even taking a snapshot runs
its migrations first, so a snapshot taken after that point is already past
them and can't serve as the rollback for the upgrade you're about to do.

```bash
onsuite backup --data-dir /var/lib/onsuite --keep 30
```

Then replace the binary and restart. There is no separate migration step:

```bash
sudo install -m 0755 /tmp/onsuite /usr/local/bin/onsuite
sudo systemctl restart onsuite
```

There are no down migrations, so rolling back a schema change means restoring
the backup taken above.

## Adding people

```bash
onsuite user add sasha --data-dir /var/lib/onsuite
```

There is no public sign-up page, by design. Omit `--admin` for an ordinary
account.

## Exporting your data

```bash
onsuite export ilia --data-dir /var/lib/onsuite --out ilia.json
```

Plain JSON, readable without this software. Shared ON Notes bullets keep
their share link in the file, so treat the file as private. ON Paste's
share links aren't included, and neither are the files uploaded to ON Flash
cards (cards keep the web address of any picture or sound added from one)
or the pictures in ON Later articles (each keeps the address it came from);
use a snapshot if you need a fully restorable copy.

## Checking on it

```bash
curl -s localhost:8080/healthz          # version and a database ping
journalctl -u onsuite -f                # structured JSON logs
```

Once the server is up, an administrator can open `/admin/` to see which
settings this process actually resolved (and whether each came from a flag,
the environment, or a default), when the last snapshot ran, how large the
database and its write-ahead log have grown, and which routes are reachable
without signing in. It is read-only — nothing on it changes state.

## Docker, if you prefer

Every release also publishes a multi-arch (amd64/arm64) image, so there's no
need to build one yourself:

```bash
docker run -d --name onsuite -p 8080:8080 -v onsuite-data:/data ghcr.io/iliafrenkel/on-suite:latest
docker exec -it onsuite /onsuite user add ilia --admin --data-dir /data
```

A container has no system time zone of its own, so it runs in UTC unless you
pass one with `-e TZ=Australia/Melbourne` (see [Time zone](#time-zone)).

Pin a specific version instead of `latest` by tag, e.g.
`ghcr.io/iliafrenkel/on-suite:2.0.0` (image tags have no leading `v`). To build the image yourself instead:

```bash
docker build --build-arg VERSION=$(git describe --tags --always) -t onsuite .
docker run -d --name onsuite -p 8080:8080 -v onsuite-data:/data onsuite
docker exec -it onsuite /onsuite user add ilia --admin --data-dir /data
```
