# magic-cli-remote (`mcremote` / `mcrelay`)

Provider-agnostic **Go daemon** that multiplexes coding-agent CLI sessions and
exposes secure remote control over **WebSocket + JSON** to a **Flutter** phone
app. Access paths: **Tailscale/Headscale** (direct), **mcrelay** (public join
plane when the phone is off-mesh), or loopback/LAN for development.

| Binary | Role |
|--------|------|
| **`mcremote`** | Host daemon: providers, sessions, TLS, pairing, protocol v1/v2 |
| **`mcrelay`** | Optional public-edge join router: host register + phone join + opaque WS splice |

Documentation index: [docs/README.md](docs/README.md).

---

## Install on Linux and macOS

One command. No Go toolchain, no cloning, and no `sudo` anywhere:

```bash
curl -fsSL https://github.com/maccavelli/magic-cli-remote/releases/latest/download/install.sh | sh
```

That is the whole installation. On Linux with systemd you get a daemon that
comes back after a reboot. On macOS you get a LaunchAgent that runs for the
login session (it stops on logout — keep a login session for an always-on Mac).

### What it actually does

Each release publishes its own `install.sh`, generated from the release by
[go-selfupdate-lib](https://github.com/maccavelli/go-selfupdate-lib)
([0054-MADR-standardize-self-update-on-go-selfupdate-lib.md](docs/decisions/0054-MADR-standardize-self-update-on-go-selfupdate-lib.md)).
It works through five steps:

1. **Works out what machine it is on.** It reads `uname` and picks the right
   build for your CPU — `amd64` on Linux, `arm64` on Apple Silicon macOS. If
   you are on something that has no published build (Linux on arm64 or 32-bit
   ARM, for example) it stops immediately and says so, rather than downloading
   something that cannot run.
2. **Downloads the two binaries** for its release, `mcremote` and `mcrelay`,
   over HTTPS only. It uses `curl`, or a `wget` that can refuse plain HTTP.
   BusyBox `wget` cannot, so it is refused: on Alpine, install `curl` first.
3. **Checks them before trusting them.** Every release publishes a
   `SHA256SUMS` file, and the script compares what it downloaded against the
   published checksum. If the two disagree it stops and installs nothing —
   and if you already had a working copy, that copy is left exactly as it was.
4. **Installs them to `~/.local/bin`.** Downloads are staged beside the
   binaries and renamed into place, and each new binary must report the
   release's version, or the previous ones are put back. If `~/.local/bin` is
   not on your `PATH`, the script prints the line to add. It will not edit
   your shell profile behind your back.
5. **Sets up the background service,** by running
   `mcremote setup-service --from-installer`, then the same for `mcrelay`. On
   a normal systemd machine that installs a user service and enables
   *lingering*, which is the piece that lets the daemon keep running after you
   log out and start again after a reboot. On macOS it installs a user
   LaunchAgent (`~/Library/LaunchAgents`); there is no user-level linger, so
   the agent is session-bound. `mcrelay` gets no service unless you ask for
   one (below).

Everything lands under your home directory. The script refuses to run as
root, and unless you pass `--dir` it touches nothing outside `$HOME`.

### Passing options

Flags go after `sh -s --`:

```bash
URL=https://github.com/maccavelli/magic-cli-remote/releases/latest/download/install.sh

# install the binaries but do not run setup-service
curl -fsSL "$URL" | sh -s -- --no-hooks

# install somewhere other than ~/.local/bin
curl -fsSL "$URL" | sh -s -- --dir "$HOME/bin"
```

Each has an environment form too: `MCREMOTE_NO_HOOKS=1`,
`MCREMOTE_INSTALL_DIR` and `MCREMOTE_VERSION`. The environment also reaches
`setup-service`, so these work on the one-liner:

```bash
# also set up mcrelay as a service, beside mcremote's
curl -fsSL "$URL" | MCREMOTE_WITH_RELAY_SERVICE=1 sh

# skip lingering on Linux
curl -fsSL "$URL" | MCREMOTE_NO_LINGER=1 sh
```

If you would rather read the script before running it — a reasonable habit
with any `curl | sh` — download it first and run it with normal flags:

```bash
curl -fsSLO https://github.com/maccavelli/magic-cli-remote/releases/latest/download/install.sh
less install.sh
sh install.sh --dry-run     # shows what it would download and where, changes nothing
sh install.sh --help        # full flag list
```

**Renamed in this installer.** `--no-service` and `MCREMOTE_NO_SERVICE` are
now `--no-hooks` and `MCREMOTE_NO_HOOKS`. `--with-relay-service`,
`--no-linger` and `--force-service` are now the variables
`MCREMOTE_WITH_RELAY_SERVICE=1`, `MCREMOTE_NO_LINGER=1` and
`MCREMOTE_FORCE_SERVICE=1`, which `setup-service` reads. `--verbose` is gone.

### Upgrading later

You only need the installer once. After that the daemon updates itself:

```bash
mcremote update
```

Releases are immutable `vX.Y.Z` tags and binaries are stamped with the tag
(MADR 0005). `--version vX.Y.Z` installs an exact release, and a lower tag is
an explicit rollback; `--force` is only for a local `make` build or a
same-version reinstall. Each command recycles only its own unit, if one exists.
An agent in a phone session can run `mcremote update --yes` too: on systemd,
launchd and Task Scheduler it hands itself off to the service manager, and
under runit, s6 and OpenRC to a detached process. Under OpenRC, when the update
shares the service's cgroup, it refuses instead and leaves the service running
(MADR 0210, 0212).

Binaries published before v0.16.0 carry the superseded `BASE.N` build serial
(e.g. `0.13.9.1`); an installed one still updates forward, because v0.16.0
publishes both the canonical and the legacy asset names.

`update` also reconciles the service definition: if the release changed the
systemd unit or the launchd plist, it re-renders yours from the new template —
keeping the options you baked in at setup time — and reloads the service manager
before restarting. A definition you hand-edited is left alone and reported.

Re-running the installer is also safe. It swaps in the new binaries, and
`setup-service --from-installer` then refreshes the service definition the
same way `update` does and restarts the daemon on the new binary. A stopped
service that is enabled is started; a disabled one is left stopped. A
definition you hand-edited is kept as you wrote it, and so is one that runs a
binary from another folder. To overwrite yours from defaults, set
`MCREMOTE_FORCE_SERVICE=1`.

To install a release published before this installer, use that release's own
installer, from
`https://github.com/maccavelli/magic-cli-remote/releases/download/<tag>/install.sh`.
This installer's `--version` refuses those releases: their binaries report
their version in an older form, so it puts back what was there and exits `2`.

### Uninstall

```bash
curl -fsSL https://github.com/maccavelli/magic-cli-remote/releases/latest/download/install.sh | sh -s -- --uninstall
```

Before it deletes each binary, the installer runs that binary's
`setup-service --uninstall --from-installer`, which stops and removes that
product's services. Then it deletes the binaries. Configuration and data stay.
If you installed with `--dir`, pass the same `--dir` to `--uninstall`.

If a service cannot be removed, nothing is deleted and the installer exits `1`;
`--force` deletes the binaries anyway and exits `3`. An install made by v0.21.0
or earlier cannot run that step: see
[Uninstall](docs/guides/ops-linux-install.md#uninstall) in the Linux guide.

### If your machine has no systemd

Plenty of Linux environments do not have a per-user systemd: Alpine,
containers, WSL1, and WSL2 unless you have explicitly turned systemd on. The
installer still works on all of them — it verifies and installs the binaries
exactly the same way, then `setup-service` tells you honestly that it could
not configure a background service and shows you how to start the daemon
yourself.

Where a rootless supervisor *is* available it will use it. runit, s6 and
OpenRC 0.60+ user services are all supported, and `setup-service` writes the
service definition for you.

One honest limitation, worth understanding rather than discovering later:
**only systemd can give you start-on-boot without root.** Something running
as root at boot has to launch your service, and systemd's lingering is the
mechanism that does that for a normal user. runit and s6 will happily
supervise the daemon and restart it if it crashes, but making *them* start at
boot needs a one-time root action. `setup-service` always tells you which of
the two you got, and never claims persistence it did not actually set up.

Full per-environment detail, including WSL2 setup and the AppArmor note for
Ubuntu 24.04 and newer, is in
[docs/guides/ops-linux-install.md](docs/guides/ops-linux-install.md).

### macOS notes

The same one-liner installs on macOS. Full Disk Access is **not** granted by
the installer — add `~/.local/bin/mcremote` in System Settings → Privacy &
Security after install; `setup-service` prints the steps. Unsigned upgrades
drop that grant; to keep it, sign with `MC_CODESIGN_IDENTITY` (see
[docs/guides/ops-macos-tcc.md](docs/guides/ops-macos-tcc.md)).

## Install on Windows

`windows/amd64` is supported natively — WSL2 is no longer required. In
PowerShell:

```powershell
irm https://github.com/maccavelli/magic-cli-remote/releases/latest/download/install.ps1 | iex
```

Both binaries land in `%LOCALAPPDATA%\Programs\magic-cli-remote\`, which is
added to your User `Path`, and the installer then runs
`mcremote setup-service --from-installer`, which registers a Task Scheduler
at-logon task — **no elevation at any point**. An install in the older
per-product folders moves to the new one on its next update, or when you
re-run the installer.

Read [docs/guides/ops-windows-install.md](docs/guides/ops-windows-install.md) before relying
on it: the binaries are not Authenticode-signed yet, the background task starts
at logon rather than boot, and there is a durability caveat on NTFS.

## Supported platforms

| Target | Tier | Notes |
| --- | --- | --- |
| `linux/amd64` | 1 | primary |
| `linux/arm64` | — | **retired** after v0.26.0; see [0253-MADR](docs/decisions/0253-MADR-remove-the-linux-arm64-and-windows-arm64-build-targets.md) and below |
| `darwin/arm64` | 1 | |
| `darwin/amd64` | — | **retired** after v0.14.10; see [MADR 0120](docs/decisions/0120-MADR-retire-the-darwin-amd64-target.md) |
| `windows/amd64` | **2** | built and tested in CI, not exercised by the live provider suites |
| `windows/arm64` | — | **not supported**; see below |

**Tier 2** means the target is built and unit-tested in CI on every push (on a
tag, the release build also runs each binary's `version` command on that
platform's runner), but is not covered by the live provider suites and ships
with a documented list of unsupported surfaces.

`windows/arm64` is **not supported** — not built, not published. That is a
decision, not a gap: it is not a first-class Go port, it has no local
acceptance host, and its CI image is the most divergent
([MADR 0116](docs/decisions/0116-MADR-windows-and-linux-arm64-build-targets.md) D19).
Windows on Arm runs the amd64 build under emulation, but the installer will
not select it for you.

`linux/arm64` is **retired**: v0.26.0 is the last release that publishes
`mcremote-linux-arm64` and `mcrelay-linux-arm64`
([0253-MADR](docs/decisions/0253-MADR-remove-the-linux-arm64-and-windows-arm64-build-targets.md)).
An installed linux/arm64 copy keeps running but can no longer update:
`update` fails with "unsupported platform" before downloading anything. The
installer refuses the platform, and from v0.27.0 the
`releases/latest/download/…-linux-arm64` URLs return 404. Earlier releases'
versioned URLs still work.

---

**Current product surface:** gobble (ACP), Grok Build ACP, OpenCode v2 (ACP),
Codex, Kilo, and Fake providers; remote tool permissions; session modes / model
catalogs / thinking levels; stream coalescing; protocol v2 reconnect/resume;
native path layout per platform — XDG on Linux/macOS, Known Folders on
Windows (`mcremote paths`); engine lifecycle
(`mcremote engines`); outbound mcrelay registration; Android companion
(shipped release target) with iOS and Linux-desktop dev targets.

Module: `github.com/maccavelli/magic-cli-remote`

---

## Architecture (grounded)

```text
  Flutter app (Android product; Linux desktop for dev)
       │  wss:// (or ws:// offline/dev)
       │  pair QR: mcremote://pair?host=…&code=…&fp=…&mode=…
       ▼
  ┌──────────────── mcremote (host) ────────────────┐
  │  TLS (letsencrypt DNS-01 / selfsigned / off)    │
  │  HTTP: GET /healthz, GET /v1/hello, GET /v1/ws  │
  │  auth (device token + optional client TLS key)  │
  │  session manager + event bus + history ring     │
  │  providers: gobble, grok, opencode, codex,      │
  │             kilo, fake                          │
  │  admin.sock (local Unix, pair-revoke kick)      │
  └───────────┬─────────────┬───────────────────────┘
              │             │ optional outbound
              │             ▼
              │        mcrelay (public edge)
              │        register / join / splice
              ▼
     agent engines (shared processes where applicable)
       gobble acp · grok agent stdio · opencode acp (+ serve --stdio) · codex app-server · kilo serve
```

Design spine: [docs/decisions/0001-MADR-architecture-mcremote.md](docs/decisions/0001-MADR-architecture-mcremote.md),
wire contract: [docs/guides/protocol-v1.md](docs/guides/protocol-v1.md).

**Phone → daemon transport choices** (app path selection, not daemon config):
mesh direct, relay join, or LAN — see
[docs/decisions/0062-MADR-phone-transport-selection.md](docs/decisions/0062-MADR-phone-transport-selection.md)
and [docs/decisions/0061-MADR-relay-pair-advertise-and-path-selection.md](docs/decisions/0061-MADR-relay-pair-advertise-and-path-selection.md).

---

## Requirements

- **Go 1.27.4** (module pins `go 1.27.4`)
- **Linux** (primary), **macOS**, or **Windows 10 1809+** (`amd64`, Tier 2)
- Optional mesh: Headscale + Tailscale clients ([docs/guides/headscale.md](docs/guides/headscale.md))
- For `setup-service`: Linux **systemd --user**, **runit**, **s6** or
  **OpenRC 0.60+** user services, macOS **launchd** user LaunchAgent, or
  Windows **Task Scheduler** at-logon task (no sudo and no elevation on any of
  them)
- Provider binaries on `PATH` as needed: `grok`, `opencode`, `codex`,
  `kilo` (enabled providers missing a binary are listed as not ready; daemon
  still starts)
- Flutter companion: **Flutter 3.47.x** (CI pins Flutter **3.47.9**); `apps/mobile/pubspec.yaml`
  requires Dart `^3.12.2`

---

## Quick start

Building from source, for development or on a platform the installer does not
cover. To install prebuilt binaries on Linux instead, see
[Install on Linux and macOS](#install-on-linux-and-macos) at the top.

```bash
make build
./bin/mcremote version
./bin/mcremote --version
./bin/mcremote serve
```

Install **both** host OS/arch binaries into the user bin directory
(`~/.local/bin` on Linux and macOS). `make install` builds first, then atomic-
swaps each binary and restarts an enabled service if present:

```bash
make install
# → ~/.local/bin/mcremote
# → ~/.local/bin/mcrelay

# optional overrides:
make install USER_BIN_DIR=$HOME/bin
make build GOOS=windows GOARCH=amd64 # cross-compile only (no install)
# install refuses cross-arch targets (MADR 0060): use build alone for that
```

Relay-only install:

```bash
make install-relay   # → ~/.local/bin/mcrelay
```

**Build versions:** a release is an immutable strict tag and nothing else
(MADR 0005). The tag build passes `VERSION=<tag> BUILD_KIND=release`, so a
release binary is stamped with exactly the tag it was published under. A local
`make build` / `make install` stamps `<base>.g<commit>` with
`BUILD_KIND=local`, which `update` refuses to replace without `--force`.

| Piece | Role |
|-------|------|
| Release tags `vX.Y.Z` | The whole release identity — immutable once published |
| `BUILD_KIND` | `release` only on a tag build; `local` everywhere else |

The `build/X.Y.Z.N` ledger, `.build-counter`, and
`scripts/next-build-version.sh` are **gone**. Rebuilding a fix now means a new
patch tag rather than a new serial under an old tag, which is what makes
release assets immutable and verifiable. Historical MADRs 0065, 0100 and 0103
describe the superseded scheme and are kept as history.

Override: `make build VERSION=v1.2.3 BUILD_KIND=release` (without `BUILD_KIND`
the build stays `local`, which the updater refuses to replace without `--force`).

All long flags use a **double dash** (`--help`, `--config`, `--listen-host`,
`--setup-service`, …). Short `-h` is help; `update` also takes `-y` for `--yes`.

---

## Service installation

`setup-service` installs a background service definition that manages the
daemon. It does **not** copy the binary — install first with `make install`.

| Platform | Backend | Survives logout? |
|----------|---------|------------------|
| Linux | systemd `--user` unit | Yes (linger enabled by default) |
| Linux | runit or s6 user service (`run` script) | Yes, while its supervisor runs; at boot only if your `runsvdir` / `s6-svscan` starts at boot |
| Linux | OpenRC 0.60+ user service | Yes, while your OpenRC user session runs |
| macOS | launchd **user LaunchAgent** (`~/Library/LaunchAgents`) | **No** — session-bound; no sudo system daemon |
| Windows | Task Scheduler at-logon task | **No** — starts at logon |

On a Linux host with none of these (`systemctl` with no reachable user
manager, OpenRC older than 0.60, or no service manager), `setup-service`
writes nothing, prints how to run the daemon yourself, and exits 0. After
starting the service it waits up to 60 s (75 s on runit, s6 and OpenRC) to
confirm it is running, or `MCREMOTE_SVC_WAIT_SECS` seconds when that is set,
which must be above the 10 s settle window. See
[docs/guides/config.md](docs/guides/config.md#mcremote-setup-service--mcremote---setup-service).

Design notes: [docs/decisions/0058-MADR-macos-launchd-service-hardening.md](docs/decisions/0058-MADR-macos-launchd-service-hardening.md).

### Step-by-step

**1. Build and install the binary**

```bash
make build
make install
# Binary lands at ~/.local/bin/mcremote (and mcrelay)
```

**2. Install the service**

```bash
# Auto-detects the binary, writes the service definition, enables, and starts.
mcremote setup-service

# Same thing, using the root flag form:
mcremote --setup-service
```

**3. Provide a config file**

```bash
# Copy the mesh + agents example config:
cp configs/config.mesh-grok.yaml ~/.config/mcremote/config.yaml
chmod 600 ~/.config/mcremote/config.yaml
# Edit: TLS domains, provider options, listen host, etc.
```

Or let `setup-service` write a default config automatically (it creates
`~/.config/mcremote/config.yaml` with built-in defaults when the file is missing;
never overwrites an existing file).

**4. (Recommended) Bake listen settings and config path into the service**

```bash
mcremote setup-service \
  --listen-host tailscale --listen-port 7531 \
  --config ~/.config/mcremote/config.mesh-grok.yaml \
  --force
```

**5. Verify it's running**

Linux:

```bash
systemctl --user status mcremote
journalctl --user -u mcremote -f
```

macOS:

```bash
launchctl print "gui/$(id -u)/com.magiccliremote.mcremote"
tail -f ~/Library/Logs/mcremote/mcremote.err.log
```

**6. Linux linger** (survives logout — done automatically by `setup-service` on Linux)

```bash
loginctl enable-linger $USER
```

On macOS there is no user-level linger. LaunchAgents stop when you log out. For
always-on Macs, keep a login session (auto-login or Screen Sharing). macOS 13+
may show a **Background Items** notification; System Settings → General → Login
Items can disable the agent.

### What `setup-service` actually does

| Step | Linux | macOS |
|------|-------|-------|
| **Config** | Ensures `~/.config/mcremote/config.yaml` (0600; never overwrites) | Same |
| **Definition** | `~/.config/systemd/user/mcremote.service` | `~/Library/LaunchAgents/com.magiccliremote.mcremote.plist` |
| **Enable / start** | `systemctl --user enable` + `restart` | `launchctl enable` + `bootstrap gui/$UID` + `kickstart -k` |
| **Linger** | `loginctl enable-linger` | n/a (session-bound) |
| **Binary swap** | `make install` stops/starts the unit around an atomic rename | Same pattern for the LaunchAgent (no sudo) |

### Preview without installing

```bash
mcremote setup-service --print-only
# Linux: systemd unit text
# macOS: launchd plist XML
```

### Customize

```bash
mcremote setup-service \
  --env MCREMOTE_LOG_LEVEL=debug \
  --env MCREMOTE_LOG_FORMAT=json \
  --force

mcremote setup-service --binary /usr/local/bin/mcremote --force

mcremote setup-service --no-enable --no-start --no-linger --print-only
# --no-linger is Linux-only; no-op on macOS
```

### Uninstall

```bash
mcremote setup-service --remove      # this service only
mcremote setup-service --uninstall   # every mcremote and mcrelay service from this binary's folder
```

Stops the daemon, disables the service, and deletes the unit/plist. The binary
and config directory are left intact.

Manual plist examples:
[deploy/launchd/com.magiccliremote.mcremote.plist](deploy/launchd/com.magiccliremote.mcremote.plist),
[deploy/launchd/com.magiccliremote.mcrelay.plist](deploy/launchd/com.magiccliremote.mcrelay.plist).

---

## TLS

The daemon serves HTTPS/WSS by default, in one of three modes selected by
`tls.mode`:

| `tls.mode` | Certificate | How the phone trusts it |
|------------|-------------|--------------------------|
| `letsencrypt` | ACME **DNS-01** via Route 53, renewed automatically | Platform chain validation **or** recovery pin (`fp`) |
| `selfsigned` | Long-lived P-256 leaf in `<data_dir>/tls.{crt,key}` | SHA-256 fingerprint **only** (pinned from the pair QR) |
| `off` | none (plaintext `ws://`) | n/a |

Leave `tls.mode` empty and it resolves automatically: **`letsencrypt` once a
domain and an ACME email are configured, `selfsigned` otherwise.**

The pair URI always carries `mode=` (`selfsigned` | `letsencrypt` | `off`) and
carries `fp=` in both TLS-on modes. See
[docs/guides/protocol-v1.md](docs/guides/protocol-v1.md) (transport security).

### Let's Encrypt (default when configured)

```bash
mcremote serve \
  --tls-domain devbox.ts.example.com \
  --tls-email ops@example.com \
  --tls-route53-zone-id Z0123456789ABCDEFGHIJ \
  --tls-route53-region us-east-1 \
  --tls-acme-staging          # drop once staging works
```

Only the **DNS-01** challenge is supported for mcremote: daemon nodes are often
mesh-only, so an ACME validator cannot reach them for HTTP-01 or TLS-ALPN-01.
DNS-01 needs a `_acme-challenge` TXT record in a **public** Route 53 zone.

Consequences for pairing:

- The QR advertises the **DNS name** (`devbox.ts.example.com:7531`), never the
  `100.64.0.0/10` mesh IP — Let's Encrypt does not issue for IPs.
- The QR **does** carry `fp=` and `mode=letsencrypt`. The pin is the
  **self-signed fallback leaf**, not the ACME leaf. While ACME is healthy the
  client validates the public chain and ignores the pin; if issuance fails the
  daemon falls back to that self-signed cert and the pin keeps an already-paired
  phone working. Trust rule: **valid chain OR fingerprint match** — never
  fingerprint-only for this mode.

If ACME fails at start, the daemon logs an error and **falls back to the
self-signed certificate rather than refusing to start**. Certificates last ~90
days; a host left dark longer returns with an expired cert until renewal
succeeds.

IAM / zone setup for DNS-01:
**[docs/guides/iam-route53-acme.md](docs/guides/iam-route53-acme.md)**.
Config matrix: **[docs/guides/config.md](docs/guides/config.md)**.

### Self-signed (fallback, and the right choice for bare mesh IPs)

On first run the daemon writes a self-signed P-256 certificate to
`~/.local/share/mcremote/{tls.crt,tls.key}` (mode `0600`) covering the machine
hostname, `localhost`, and its LAN/mesh IPs, then reuses it on every later run.
The phone trusts the daemon by pinning the certificate's SHA-256 fingerprint,
which `mcremote pair` prints and embeds in the QR as `fp=…` with
`mode=selfsigned`.

```bash
mcremote serve --tls-mode selfsigned
mcremote pair code --name phone --qr   # prints Cert: sha256:… and encodes it in the QR

# Verify what the daemon is actually serving:
echo | openssl s_client -connect 127.0.0.1:7531 2>/dev/null \
  | openssl x509 -noout -fingerprint -sha256
```

If the fingerprint the app reports on a mismatch does not match that output,
stop — something is intercepting the connection.

### Plaintext / external terminator

```bash
mcremote serve --tls-mode off       # or --tls=false, tls.enabled: false, MCREMOTE_TLS_MODE=off
```

The pair QR then advertises `ws://`, `mode=off`, and no fingerprint. To serve a
certificate you manage yourself, set `tls.cert_file` and `tls.key_file`
(self-signed mode); the daemon uses them as-is, never regenerates them, and
still advertises their fingerprint for pinning.

---

## Device pairing

```bash
# Preferred: 8-char code (5 min, one-shot). Phone: Enter code or Scan QR
mcremote pair code --name phone --qr
# or:
./scripts/start-mcremote-grok.sh --pair phone

# Long-lived token (advanced / offline):
mcremote pair create --name phone --qr
./scripts/start-mcremote-grok.sh --pair-token phone

mcremote pair list
mcremote pair revoke <id-or-name>
mcremote pair prune --keyless                 # drop devices with no client key
mcremote pair prune --stale 2160h             # unused for ≥ 90 days
```

Short-code QR encodes
`mcremote://pair?host=wss://…&code=…&fp=…&mode=…` (no permanent secret in the
QR). Long-token QR still supports `…&token=mcr_…`. Host defaults to the ACME
domain in `letsencrypt` mode, else `pair.advertise_host`, else an explicit
`listen.host`, else the Tailscale IPv4, else loopback. After a successful claim/connect the app stores the durable `mcr_…`
token for reconnect — re-pair only if you revoke.

Tokens are stored as **SHA-256** hashes under
`~/.local/share/mcremote/devices.json` (mode `0600`). Device identity also binds
to an enrolled client TLS key when `auth.require_client_key` is true (default).

`pair revoke` kicks live WebSocket clients via the local **admin socket** when
the daemon is running; if the socket is missing, revoke is disk-only until the
client reconnects and fails auth.

---

## CLI reference

```text
mcremote [--config PATH] [--log-level LEVEL] [--log-format FORMAT] [--version] [--help]
mcremote serve [--listen-host HOST] [--listen-port PORT] [--data-dir DIR]
               [--tls|--tls=false] [--tls-mode letsencrypt|selfsigned|off]
               [--tls-domain NAME] [--tls-email ADDR] [--tls-acme-directory URL]
               [--tls-acme-staging] [--tls-route53-zone-id ID]
               [--tls-route53-region REGION] [--tls-route53-profile PROFILE]
               [--relay-url URL] [--relay-host-id ID] [--relay-secret SECRET]
mcremote pair [code] | pair create | pair list | pair revoke | pair prune
mcremote setup-service | mcremote --setup-service
mcremote engines [--reap]
mcremote paths [--json] [--data-dir DIR]
mcremote receipts list [--device ID] | verify --device ID | show --device ID --permission ID
mcremote auth-recovery status [provider] | choose <provider> <live|current|previous|logged-out>
mcremote doctor
mcremote update [--check] [--version vX.Y.Z] [--yes|-y] [--force] [--dry-run] [--json] [--channel NAME]
mcremote version
mcremote completion bash|zsh|fish|powershell
```

| Command | Purpose |
|---------|---------|
| `serve` | Run the daemon in the foreground |
| `pair` / `pair code` | 8-char short code (5 min, one-shot) — preferred phone pairing |
| `pair create` | Long-lived `mcr_…` device token |
| `pair list` / `pair revoke` | Manage devices |
| `pair prune` | Remove stale (`--stale`) or keyless (`--keyless`) devices |
| `setup-service` / `--setup-service` | Install background service + start (Linux systemd --user, runit, s6 or OpenRC / macOS launchd agent / Windows task; `--remove` to remove it, `--uninstall` to remove every service of both products) |
| `engines` | List agent engine processes (ACP agents, OpenCode's control plane, `kilo serve`, `codex app-server`), each with its provider, and whether their owning daemon is alive (`--reap` to stop orphans) |
| `paths` | Print the resolved XDG layout — config, data, state, cache, runtime, admin socket, engine registry, log dir (`--json` for machine-readable). Read-only: creates nothing |
| `receipts list` / `verify` / `show` | Inspect and verify signed permission-decision receipts (opt-in, see [Signed receipts](#signed-receipts)) |
| `doctor` | Diagnose host-level problems the daemon cannot fix itself: the service, macOS privacy, engines |
| `update` | Install the newest release, or an exact one with `--version`; `--check` only reports. See [Upgrading later](#upgrading-later) |
| `version` / `--version` | Print version |
| `completion` | Shell completion scripts |

### Global flags

| Flag | Description |
|------|-------------|
| `--config` | Config YAML (`MCREMOTE_CONFIG`) |
| `--log-level` | `debug` \| `info` \| `warn` \| `error` |
| `--log-format` | `text` \| `json` |
| `--help` / `-h` | Help |
| `--version` | Version |
| `--setup-service` | Install + enable + start background service (Linux systemd, runit, s6 or OpenRC / macOS launchd / Windows task) |

Root-level flags also include the full `setup-service` option set (`--binary`,
`--force`, `--print-only`, `--remove`, `--uninstall`, `--env`, …) so `mcremote --setup-service`
works without a subcommand.

### `serve` flags

| Flag | Description |
|------|-------------|
| `--listen-host` | Override `listen.host` (config default `127.0.0.1`). `tailscale` resolves to this host's Tailscale IPv4 at startup; waits for one rather than binding `0.0.0.0` |
| `--listen-port` | Override `listen.port` (config default `7531`) |
| `--data-dir` | State directory (devices, pair codes, sessions, TLS cert) |
| `--tls` | Legacy on/off switch; `--tls=false` == `--tls-mode off` |
| `--tls-mode` | `letsencrypt` \| `selfsigned` \| `off` (default: auto) |
| `--tls-domain` | DNS name to request from the ACME CA (repeatable); first is advertised to phones |
| `--tls-email` | ACME account email (required for `letsencrypt`) |
| `--tls-acme-directory` | ACME directory URL (default: Let's Encrypt production) |
| `--tls-acme-staging` | Use the Let's Encrypt staging CA |
| `--tls-route53-zone-id` | Route 53 hosted zone ID for DNS-01 |
| `--tls-route53-region` / `--tls-route53-profile` | AWS region / shared-config profile |
| `--relay-url` | mcrelay base URL (`wss://…`); env `MCREMOTE_RELAY_URL` |
| `--relay-host-id` | Public host id for mcrelay registration; env `MCREMOTE_RELAY_HOST_ID` |
| `--relay-secret` | mcrelay registration secret (min 16); env `MCREMOTE_RELAY_SECRET` |

### `engines` flags

| Flag | Description |
|------|-------------|
| `--reap` | Stop every engine whose owning daemon is gone |

### `paths` flags

| Flag | Description |
|------|-------------|
| `--json` | Emit the layout as JSON instead of aligned text |
| `--data-dir` | Resolve as if `serve` were given this data directory |

### `pair` flags (by subcommand)

| Subcommand | Flags |
|------------|--------|
| `pair` / `pair code` | `--name`, `--qr`, `--host`, `--ttl` (default `5m`), `--copy` (the pair URI to the clipboard through the terminal, OSC 52, or `tmux load-buffer -w` inside tmux; unconfirmed; needs a terminal), `--data-dir` |
| `pair create` | `--name`, `--qr`, `--host`, `--data-dir` |
| `pair list` / `pair revoke <id\|name>` | `--data-dir` |
| `pair prune` | `--keyless`, `--stale <duration>`, `--data-dir` (at least one of keyless/stale) |

### `setup-service` flags

| Flag | Default | Description |
|------|---------|-------------|
| `--unit-name` | `mcremote` (setup); the recorded name (`--refresh`, `--remove`) | Linux unit name; macOS maps to `com.magiccliremote.<name>` Label. Setup records the name it used, so later commands find a custom-named service without the flag (MADR 0201 D30). Refused on Windows |
| `--binary` | `~/.local/bin/mcremote` if present, else this executable | Path used for serve (not copied) |
| `--service-config` | | Config path embedded in service (else `--config`) |
| `--data-dir` | | Passed through to `serve` |
| `--listen-host` | *(empty — follow config)* | Only baked into the service when set; `tailscale` binds the tailnet IPv4 only |
| `--listen-port` | `0` (follow config) | Only baked into the service when non-zero |
| `--working-directory` | `$HOME` | Working directory |
| `--env KEY=VAL` | | Extra environment (repeatable) |
| `--print-only` | | Print unit/plist; do not install |
| `--force` | | Overwrite existing definition |
| `--no-enable` / `--no-start` / `--no-linger` | | Skip enable / start / linger (`--no-linger` is no-op on macOS) |
| `--remove` | | Stop, disable, and delete the service definition |
| `--refresh` | | Re-render the installed definition from this binary's template, keeping its baked options |
| `--json` | | With `--refresh`, print the result as JSON |
| `--uninstall` | | Remove every `mcremote` and `mcrelay` service that runs a program from this binary's folder |
| `--from-installer` | | Run by the release installer: set the service up on a first install, or refresh and restart a definition this binary's folder owns. With `--uninstall`, remove only mcremote's own definitions |

Environment: `MCREMOTE_NO_LINGER=1` and `MCREMOTE_FORCE_SERVICE=1` act as
`--no-linger` and `--force`; `MCREMOTE_WITH_RELAY_SERVICE=1` also sets up
`mcrelay` beside `mcremote`; `MCREMOTE_SVC_WAIT_SECS` bounds the verified
start. The first three take `1` or `0`; any other value is refused.

```bash
# Listen from config.yaml (recommended):
mcremote setup-service --config ~/.config/mcremote/config.yaml --force
# Or bake listen settings into the unit:
mcremote setup-service --listen-host tailscale --listen-port 7531 --force
mcremote setup-service --env 'MCREMOTE_LOG_LEVEL=debug' --force
mcremote setup-service --binary ~/.local/bin/mcremote --force
```

---

## Environment variables

| Variable | Description |
|----------|-------------|
| `MCREMOTE_CONFIG` | Config file path |
| `MCREMOTE_LISTEN_HOST` | Bind address |
| `MCREMOTE_LISTEN_PORT` | Bind port |
| `MCREMOTE_LOG_LEVEL` | Log level |
| `MCREMOTE_LOG_FORMAT` | `text` or `json` |
| `MCREMOTE_DATA_DIR` | Data directory |
| `MCREMOTE_AUTH_REQUIRE_DEVICE_TOKEN` | Require device tokens (`true`/`false`) |
| `MCREMOTE_AUTH_REQUIRE_CLIENT_KEY` | Require enrolled TLS client key (`true`/`false`) |
| `MCREMOTE_AUTH_ALLOWED_ORIGINS` | Browser Origin allowlist (comma-separated) |
| `MCREMOTE_TLS_ENABLED` | Serve TLS (`true`/`false`, default `true`); `false` == mode `off` |
| `MCREMOTE_TLS_MODE` | `letsencrypt` \| `selfsigned` \| `off` |
| `MCREMOTE_TLS_DOMAINS` | Comma-separated DNS names to request from the ACME CA |
| `MCREMOTE_TLS_EMAIL` | ACME account email |
| `MCREMOTE_TLS_ACME_DIRECTORY_URL` / `MCREMOTE_TLS_ACME_STAGING` / `MCREMOTE_TLS_ACME_CACHE_DIR` | ACME endpoint / cache |
| `MCREMOTE_TLS_ROUTE53_HOSTED_ZONE_ID` / `_REGION` / `_PROFILE` | Route 53 DNS-01 solver |
| `MCREMOTE_TLS_LETSENCRYPT_ROUTE53_MAX_RETRIES` | Route 53 API attempts (`0` = the provider's default). No short `MCREMOTE_TLS_ROUTE53_*` alias exists; only this full name works |
| `MCREMOTE_TLS_CERT_FILE` / `MCREMOTE_TLS_KEY_FILE` | Use an operator-managed certificate instead of the generated one |
| `MCREMOTE_PAIR_ADVERTISE_HOST` / `MCREMOTE_PAIR_HOST` | Host shown in pair QR/code (e.g. tailnet IP). Ignored in `letsencrypt` mode |
| `MCREMOTE_RELAY_URL` / `MCREMOTE_RELAY_HOST_ID` / `MCREMOTE_RELAY_SECRET` / `MCREMOTE_RELAY_INSECURE_SKIP_VERIFY` | mcrelay outbound relay config |

Viper also maps other keys as `MCREMOTE_` + uppercased path with `_` (e.g.
`MCREMOTE_PROVIDERS_GROK_PREWARM`, `MCREMOTE_PROVIDERS_GROK_SANDBOX`). Full table:
[docs/guides/config.md](docs/guides/config.md).

```bash
export MCREMOTE_LISTEN_HOST=tailscale       # tailnet IPv4 only; 0.0.0.0 is an explicit opt-in
export MCREMOTE_LISTEN_PORT=7531
export MCREMOTE_LOG_LEVEL=info
export MCREMOTE_PAIR_HOST=100.x.y.z:7531   # selfsigned mode only

# Let's Encrypt over Route 53 DNS-01
export MCREMOTE_TLS_DOMAINS=devbox.ts.example.com
export MCREMOTE_TLS_EMAIL=ops@example.com
export MCREMOTE_TLS_ROUTE53_HOSTED_ZONE_ID=Z0123456789ABCDEFGHIJ
```

---

## Configuration

Default config path: `~/.config/mcremote/config.yaml` (XDG on Linux **and**
macOS; see `mcremote paths`).

### Resolved path layout

The daemon resolves every directory through the XDG variables on **both** Linux
and macOS — macOS does not get Apple's `~/Library/Application Support` layout,
deliberately, so a single set of paths documents both platforms
([MADR 0059](docs/decisions/0059-MADR-native-paths-and-linux-macos-parity.md)).
`mcremote paths` prints exactly what the daemon will use, creating nothing:

```bash
mcremote paths            # aligned text
mcremote paths --json     # machine-readable
```

| Entry | Default | Holds |
|-------|---------|-------|
| `config_dir` | `$XDG_CONFIG_HOME/mcremote` → `~/.config/mcremote` | `config.yaml` |
| `data_dir` | `$XDG_DATA_HOME/mcremote` → `~/.local/share/mcremote` | `devices.json`, pair codes, sessions, `tls.{crt,key}`, ACME cache |
| `state_dir` | `$XDG_STATE_HOME/mcremote` → `~/.local/state/mcremote` | Per-instance state |
| `cache_dir` | `$XDG_CACHE_HOME/mcremote` → `~/.cache/mcremote` | Regenerable caches |
| `runtime_dir` | `$XDG_RUNTIME_DIR/mcremote/<instance_key>`; else a secure temp leaf | Admin control socket (instance-keyed) |
| `admin_socket` | `<runtime_dir>/admin.sock` | Local control socket (unix domain, mode `0600`, never network-exposed) |
| `engine_registry` | `<state_dir>/instances/<instance_key>/engines` | Engine ownership records read by `mcremote engines` |
| `instance_key` | Derived from the resolved data dir | Keeps two daemons with different `--data-dir` from colliding |
| `log_dir` | macOS: `~/Library/Logs/mcremote` | LaunchAgent stdout/stderr. On Linux the unit logs to journald instead |

Relative `XDG_*` values are ignored with a diagnostic, per the XDG absolute-path
rule. `--data-dir` (or `MCREMOTE_DATA_DIR`) re-bases the data directory and the
derived instance key; pass it to `paths` to preview the result.

Default listen (built-in): **`127.0.0.1:7531`** (mesh examples use `tailscale`).
Precedence: **CLI flags > environment > config file > defaults**.

### Provider matrix

| Provider | Default | Transport | Notes |
|----------|---------|-----------|-------|
| `fake` | `enabled: false` | stdio | Dev/smoke only |
| `grok` | `enabled: true` | stdio (`grok agent --no-leader stdio`) | ACP; remote permissions via WebSocket; optional prewarm |
| `opencode` | `enabled: true` | ACP over stdio (`opencode acp`), plus a lease-bound `opencode serve --stdio` control plane | One agent process per session; OpenCode 2.1.0 or later; subagents in the subagent panel ([MADR 0214](docs/decisions/0214-MADR-run-opencode-v2-over-acp-with-a-lease-bound-http-control-plane.md)) |
| `codex` | `enabled: true` | app-server JSON-RPC over stdio (`codex app-server --listen stdio://`) | One shared app-server engine; approval policy and sandbox mode are configurable |
| `kilo` | `enabled: true` | HTTP + SSE | One shared `kilo serve` engine, an OpenCode fork with its own HTTP dialect (MADR 0075) |

### Remote shell policy (off by default)

One OpenCode capability is **disabled unless you turn it on for this host**
([MADR 0112](docs/decisions/0112-MADR-opencode-1.18.21-surface-parity.md) A9, kept for v2 by
[MADR 0214](docs/decisions/0214-MADR-run-opencode-v2-over-acp-with-a-lease-bound-http-control-plane.md) D11):

```yaml
providers:
  opencode:
    allow_remote_shell: false   # run a command in the session directory
```

| Flag | What it permits | Why it is off by default |
|------|-----------------|--------------------------|
| `allow_remote_shell` | A paired phone runs a command in the session's working directory | This is **remote command execution on this host**: OpenCode's shell endpoint bypasses normal model tool-permission checks |

The phone additionally asks for confirmation before each shell command, but
that is a second line of defence. The first is leaving it false.

The environment equivalent is `MCREMOTE_PROVIDERS_OPENCODE_ALLOW_REMOTE_SHELL`.

OpenCode v2 has no share API, so `allow_remote_share` went with the 1.x
dialect (MADR 0214 D4, D11), and a config that still sets it fails to load.

### Example configs

| File | Use |
|------|-----|
| [configs/config.example.yaml](configs/config.example.yaml) | Dev / localhost defaults (every key annotated) |
| [configs/config.mesh-grok.yaml](configs/config.mesh-grok.yaml) | Mesh + Grok + OpenCode (+ other agents) |
| [configs/config.prod.example.yaml](configs/config.prod.example.yaml) | Production-oriented |
| [internal/cli/service/defaults_mcremote.yaml](internal/cli/service/defaults_mcremote.yaml) | Written by `setup-service` when config is missing |

### YAML surface

See [configs/config.example.yaml](configs/config.example.yaml) for every key
annotated with defaults and comments. See [docs/guides/config.md](docs/guides/config.md) for
the full defaults table and env map.

| Section | Keys |
|---------|------|
| `listen` | `host`, `port` |
| `tls` | `mode`, `enabled`, `cert_file`, `key_file`, `letsencrypt.{domains,email,directory_url,staging,cache_dir,route53.{hosted_zone_id,region,profile,max_retries}}` |
| `log` | `level`, `format` |
| `data_dir` | path (empty = XDG) |
| `display_name` | friendly host name shown on the phone (empty = dialled address) |
| `auth` | `require_device_token`, `require_client_key`, `allowed_origins` |
| `pair` | `advertise_host` |
| `providers.fake` | `enabled` |
| `providers.gobble` | `enabled`, `bin`, `args`, `always_approve`, `default_cwd`, `model`, `prewarm`, `turn_stall_notice_seconds`, `fs_roots`, `auth_method_id`, `mcp_servers`; no `permission_timeout_seconds`: a gobble prompt waits until it is answered, and a value set is read as `0` with a warning |
| `providers.grok` | `enabled`, `bin`, `args`, `always_approve`, `default_cwd`, `model`, `reasoning_effort`, `permission_mode`, `no_subagents`, `disable_web_search`, `sandbox`, `permission_timeout_seconds`, `prewarm`, `turn_stall_notice_seconds`, `stream_coalesce_ms`, `fs_roots`, `auth_method_id`, `mcp_servers` |
| `providers.opencode` | `enabled`, `bin`, `args`, `always_approve`, `default_cwd`, `model`, `permission_timeout_seconds`, `prewarm`, `turn_stall_notice_seconds`, `fs_roots`, `auth_method_id`, `mcp_servers`, `allow_remote_shell` |
| `providers.codex` | `enabled`, `bin`, `always_approve`, `default_cwd`, `model`, `permission_timeout_seconds` (default `900`), `prewarm`, `turn_stall_notice_seconds`, `stream_coalesce_ms`, `approval_policy`, `sandbox_mode`, `allow_full_access`, `sandbox_broken_policy`, `transport`, `listen_address`, `ws_auth_mode`, `reconnect_attempts`, `environments`, `standalone_processes_enabled`, `standalone_process_env_allowlist` |
| `providers.kilo` | `enabled` (default `true`), `bin`, `always_approve`, `default_cwd`, `model`, `permission_timeout_seconds`, `prewarm`, `turn_stall_notice_seconds`, `stream_coalesce_ms`, `session_tree` (default `false`), `pure` |
| `headscale` | `control_url` |
| `relay` | `url`, `host_id`, `secret`, `insecure_skip_verify`, `max_frame_bytes` |
| `limits` | `max_ws_clients`, `max_live_sessions`, `ws_read_deadline_seconds`, `ws_resume_window_seconds`, `tcp_keepalive.{disable,idle_seconds,interval_seconds,count}` |
| `receipts` | `enabled`, `allow_patterns`, `deny_patterns`, `handoffs` ([docs/guides/receipts.md](docs/guides/receipts.md)) |

### Stream coalescing

`grok`, `codex`, and `kilo` support `stream_coalesce_ms`
(default `80`) — hold assistant/thought text this long so it ships as one event instead
of one per model token, capping mid-stream updates at ~12/s. The first chunk of
a reply and the tail before any control event are never delayed. `0` disables
coalescing; max `1000`. OpenCode coalesces at a fixed 80 ms: its
`stream_coalesce_ms` went with the 1.x dialect
([0214 PLAN](docs/decisions/0214-PLAN-run-opencode-v2-over-acp-with-a-lease-bound-http-control-plane.md) P7),
and a config that still sets it fails to load.

### `listen.host: tailscale`

`listen.host` accepts the sentinel **`tailscale`**. At startup the daemon
replaces it with this host's Tailscale IPv4 (`tailscale ip -4`), so the listener
binds the mesh interface only and nothing else on the machine's networks can
reach 7531.

It **fails closed**: it never falls back to `0.0.0.0`. If the tailnet address
is late (common just after reboot), `serve` waits and binds when
`tailscale ip -4` succeeds.

`0.0.0.0` remains available as an explicit opt-in for serving clients that are
not on the tailnet; the daemon logs a warning when it is used.

```bash
# Explicit opt-in (dev only — anyone on your network can reach the daemon):
mcremote serve --listen-host 0.0.0.0 --listen-port 7531
```

### `pair.advertise_host`

`pair.advertise_host` (env `MCREMOTE_PAIR_ADVERTISE_HOST` or legacy
`MCREMOTE_PAIR_HOST`) pins the host (or host:port) printed into the pair QR/URI,
overriding dynamic detection. A bare host inherits `listen.port`. Ignored in
`letsencrypt` mode (the ACME domain is used). Per-run `mcremote pair --host`
overrides this at runtime.

### MCP servers

The `grok` provider supports an `mcp_servers` list that advertises extra
tools/context to the agent. Each entry is forwarded only if the agent advertises
the matching transport (`mcpCapabilities.http` or `mcpCapabilities.sse`):

```yaml
providers:
  grok:
    mcp_servers:
      - name: docs
        transport: http
        url: https://mcp.example.com/sse
        headers:
          Authorization: "Bearer <token>"
```

`mcp_servers` is config-file only (no env / flag — MCP server URLs are sensitive).

---

## Protocol snapshot

Transport: **WebSocket** at `GET /v1/ws` (TLS by default) — the same endpoint
serves both protocol versions. Also:

| Endpoint | Auth | Purpose |
|----------|------|---------|
| `GET /healthz` | none | Liveness only |
| `GET /v1/hello` | device token (+ client key when required) | Authenticated hello / capability probe; reports `protocols: [1, 2]` |
| `GET /v1/ws` | device token after upgrade | Protocol v1/v2 control plane |

Every client→daemon frame is capped at **1 MiB** serialized UTF-8 JSON.

**Protocol v2** ([docs/guides/protocol-v2.md](docs/guides/protocol-v2.md), MADR 0068) is a
fully shipped delta over v1, negotiated per-connection (client offers
`protocols` on `auth`/`pair.claim`; server picks the highest mutual version —
absent an offer, a client stays plain v1). It adds, on top of the unchanged v1
envelope/messages/auth/errors: a capability block (`auth_ok.caps`), WS-ping
liveness with a pong-extended deadline, connection replacement (close code
`4001` on a newer login), gap signalling (`first_seq`/`latest_seq`/`epoch` so
a truncated or stale history read is never silent), and reconnect **resume**
(`resume_token` + `auth.resume`, skipping the reconcile walk when nothing
changed).

Representative client messages (full schema in
[docs/guides/protocol-v1.md](docs/guides/protocol-v1.md), v2 delta in
[docs/guides/protocol-v2.md](docs/guides/protocol-v2.md)):

| Type | Purpose |
|------|---------|
| `auth` / `pair.claim` | Authenticate or claim a short code |
| `session.create` / `.list` / `.close` / `.delete` / `.prompt` / `.cancel` | Session lifecycle |
| `session.set_mode` / `.set_config_option` | Session mode and config options |
| `session.history` / `.pending_asks` | History ring + outstanding permission asks |
| `permission.respond` / `question.respond` | Tool approval and agent questions |
| `providers.list` / `models.list` / `agents.list` / `commands.list` | Catalogs |
| `session.fork` / `.revert` / `.unrevert` / `.diff` / `.rename` / `.diagnostics` | Provider-native ops where available |
| `ping` | Keepalive |

Canonical slash commands (`/help`, `/plan`, `/mode`, `/model`, `/thinking`, …)
are documented in protocol-v1 and
[docs/decisions/0023-MADR-canonical-slash-commands.md](docs/decisions/0023-MADR-canonical-slash-commands.md).

---

## Provider: Grok

Requires a logged-in Grok Build CLI (`grok` on `PATH`).

From the phone you can paste an xAI API key (`xai:api`) or start device-code
sign-in (`xai:device`): the card shows a URL to open **on the phone** and a
code to copy. The host browser is not used. `grok login --oauth` / Grok.com
stays host-only.

```json
{ "v":1, "type":"session.create", "id":"2",
  "payload": { "provider":"grok", "name":"task", "cwd":"/path/to/repo" } }
```

When the agent needs tool approval, the server pushes `permission_request`
events; answer with `permission.respond` (see
[docs/guides/protocol-v1.md](docs/guides/protocol-v1.md)).

Grok supports live mid-session model switching (`/model`) via ACP
`session/set_model`, and exposes canonical slash commands `/deep-research`,
`/workflow`, `/loop`, and `/review` (the last two measured on grok 1.0.3).

Set `providers.grok.always_approve: true` in config to skip remote permission
prompts (process-wide). Per-session auto-approve is a **session mode** in the
app (MADR 0044 / 0049), distinct from config `always_approve`.

| Setting | Description |
|---------|-------------|
| `args` | Override the default argv; empty uses `--no-auto-update agent --no-leader stdio` (plus `-m MODEL` / `--reasoning-effort` when set — accepted globals, ACP no-ops on 1.0.5) |
| `model` | Model override applied as session/new\|load `_meta.modelId` (empty = grok's default). The picker lists grok's live catalog, else the last one saved on this host, else go-llmprovider-sdk's grok list ([MADR 0235](docs/decisions/0235-MADR-save-the-last-live-model-catalog-and-take-groks-fallback-from-the-sdk.md)) |
| `reasoning_effort` | `low` \| `medium` \| `high` \| `xhigh` applied as `_meta.reasoningEffort` when set. Also emitted as `--reasoning-effort` (ACP no-op on 1.0.5). Each live model advertises the levels it accepts |
| `permission_mode` | Default **`default`**. Valid: `default`, `acceptEdits`, `auto`, `dontAsk`, `bypassPermissions`, `plan`. Process-wide / launch-scoped |
| `sandbox` | OS-level sandbox profile (`--sandbox`): `off`, `workspace`, `devbox`, `read-only`, `strict`, or a custom name from `~/.grok/sandbox.toml` |
| `no_subagents` | Disables subagent spawning when true |
| `disable_web_search` | Disables built-in web search when true |
| `fs_roots` | Confine `fs/read_text_file` / `fs/write_text_file` to these roots (+ session cwd). Empty = unrestricted. Defense-in-depth, not a sandbox |
| `auth_method_id` | ACP auth method to invoke automatically if the agent reports it needs authentication |
| `mcp_servers` | Extra MCP tools/context (config-file only) |
| `prewarm` | Default `false` — keep one spare initialized agent process; off until the phone or config turns it on (MADR 0089 D5) |
| `stream_coalesce_ms` | Default `80` |

grok's tool allow/deny lists (`allowed_tools`, `disallowed_tools`, `allow_rules`,
`deny_rules`) were removed: grok ignores them over ACP, and a config that still
sets one fails to load. See [docs/guides/config.md](docs/guides/config.md). Use
`permission_mode`, session modes, or `sandbox` for policy.

---

## Provider: OpenCode

OpenCode (opencode.ai) 2.1.0 or later is driven over ACP: each session runs its
own `opencode acp` process in the session's directory ([MADR 0214](docs/decisions/0214-MADR-run-opencode-v2-over-acp-with-a-lease-bound-http-control-plane.md) D1).
What ACP lacks runs on one control plane, an `opencode serve --stdio --port 0`
that the daemon starts on first use and stops when idle. It is bound to the
daemon by its stdin and a per-launch password (D2), and serves phone sign-in,
the grouped model catalog, the workspace, diagnostics, diff, undo and redo, and
the `!` shell. An older engine is refused by name, with
`https://opencode.ai/v2/install`. Pick OpenCode per session from the phone's
provider menu.

```json
{ "v":1, "type":"session.create", "id":"2",
  "payload": { "provider":"opencode", "name":"task", "cwd":"/path/to/repo" } }
```

Subagents appear in the phone's subagent panel with no setting (D5).

### What OpenCode v2 does not offer

These have no v2 route, and each is named where the phone would offer it rather
than faked (MADR 0214 D10, D11):

| Feature | Why |
|---------|-----|
| Share links | v2 has no share API |
| Todo panel | experimental in v2, with no read API |
| LSP and formatter status | no v2 route |
| Workspace text search | no v2 route ([#34](https://github.com/maccavelli/magic-cli-remote/issues/34)) |
| Skill refresh and plugins | not yet: each has a record of its own, proposed |

### Model pinning

OpenCode's default model depends on its own configuration. Pin one explicitly:

```yaml
providers:
  opencode:
    model: "opencode/deepseek-v4.1-flash-free"   # free; the 0214 gates ran on it
    # or: "anthropic/claude-haiku-4-5"           # with a paid key
```

| Setting | Default | Notes |
|---------|---------|-------|
| `prewarm` | `false` | Keep one spare `opencode acp` ready. A cold start took 6.7 s to about 45 s in the 0214 gates (MADR 0214 A6) |
| `allow_remote_shell` | `false` | See [Remote shell policy](#remote-shell-policy-off-by-default) |

The 1.x keys `pure`, `session_tree` and `stream_coalesce_ms`, `allow_remote_share`
and the old `transport` are not keys any more: a config that still sets one fails
to load and names it ([0214 PLAN](docs/decisions/0214-PLAN-run-opencode-v2-over-acp-with-a-lease-bound-http-control-plane.md) P7,
[0208 MADR](docs/decisions/0208-MADR-make-the-provider-layer-agent-neutral.md) D6).

---

## Provider: Codex

Codex is driven through one shared, supervised `codex app-server` engine —
JSON-RPC over daemon-owned stdio by default, with opt-in local WebSocket and
managed-daemon transports. Every session is multiplexed over the same engine. Requires
`codex` on `PATH`; the daemon logs a warning at startup if the provider is
enabled and the binary is missing.

```json
{ "v":1, "type":"session.create", "id":"2",
  "payload": { "provider":"codex", "name":"task", "cwd":"/path/to/repo" } }
```

| Setting | Default | Description |
|---------|---------|-------------|
| `bin` | `codex` | Executable path |
| `always_approve` | `false` | Skip remote permission prompts |
| `default_cwd` | *(empty)* | Default working directory (empty = daemon user's home) |
| `model` | *(empty)* | Model selection (empty = Codex's own default) |
| `permission_timeout_seconds` | `900` | How long a remote permission request waits. Longer than other providers on purpose. `0` waits forever |
| `prewarm` | `false` | Boot the shared app-server at daemon start (~500ms cold start otherwise) |
| `turn_stall_notice_seconds` | `120` | Notice when a running turn produces no output (0 = off) |
| `stream_coalesce_ms` | `80` | Hold streamed text; 0 = one per token; max 1000 |
| `approval_policy` | *(empty)* | Override: `untrusted`, `on-request`, `never`. Empty with empty sandbox seeds mcremote default mode (`on-request` + `workspace-write`, MADR 0047) |
| `sandbox_mode` | *(empty)* | Override: `read-only`, `workspace-write`, `danger-full-access` |
| `allow_full_access` | `false` | Advertise the `full-access` session mode (no approval **and** no sandbox). Opt-in ([MADR 0044](docs/decisions/0044-MADR-auto-approve-modes.md) D5) |
| `transport` | `stdio` | `stdio`, `unix_ws`, `ws`, or Unix-only `managed_daemon_proxy` |
| `listen_address` | *(empty)* | Optional `ws` loopback host and port. Wildcard and non-loopback binds are rejected |
| `ws_auth_mode` | *(empty)* | `capability_token` or `signed_bearer`; `ws` defaults internally to a generated capability token |
| `reconnect_attempts` | `3` | Replacement attempts after unexpected engine death; maximum 3 |
| `sandbox_broken_policy` | `warn` | When the Linux workspace-write sandbox probe fails: `warn`, `require_full_access`, or `refuse` ([MADR 0048](docs/decisions/0048-MADR-codex-sandbox-namespace.md)) |
| `environments` | `[]` | Remote execution servers this host runs turns on (config-file only); phones see ids, never URLs |
| `standalone_processes_enabled` | `false` | Permit unsandboxed standalone processes, each confirmed on the phone |
| `standalone_process_env_allowlist` | `[]` | Environment variable names a phone may set on a standalone spawn; secret-looking names fail the load |

The Codex listener is an internal control-plane resource. Unix sockets live in
a daemon-owned `0700` runtime directory and are `0600`; TCP listeners bind only
loopback and use Codex's native bearer authentication. The phone connects only
to mcremote's authenticated WSS/TLS endpoint and receives neither the Codex
socket/port nor bearer material. `managed_daemon_proxy` takes ownership only
when `codex app-server daemon start` reports `started`; an already-running
daemon is treated as foreign and is never attached to, restarted, or stopped.

Some Codex slash commands have no app-server equivalent and report that rather
than failing silently — `/deep-research`, `/workflow`, and similar.

**Ubuntu 24.04+ note:** Codex sandboxes need unprivileged user namespaces. If
kernel policy blocks them, sandboxed tools fail and only `danger-full-access` /
full-access mode works — see [docs/guides/config.md](docs/guides/config.md) and
[MADR 0048](docs/decisions/0048-MADR-codex-sandbox-namespace.md).

**macOS note:** in `auto`/default modes Codex enforces `workspace-write` with
an Apple Seatbelt sandbox — operations outside the session cwd fail with
`operation not permitted`. That error is the sandbox, not a macOS privacy
(TCC) denial; the escape is the full-access mode, which requires
`allow_full_access: true`. Configs provisioned by `setup-service` before
MADR 0069 omitted the key entirely, hiding the mode on exactly the hosts
that needed the explanation — see
[MADR 0069](docs/decisions/0069-MADR-macos-permissions-and-sandbox-parity.md).
The *other* macOS "operation not permitted" — privacy protection (TCC)
on Documents/Desktop/Downloads — is a separate layer: diagnose with
`mcremote doctor` and see
[docs/guides/ops-macos-tcc.md](docs/guides/ops-macos-tcc.md), including how to keep a
Full Disk Access grant across upgrades with
`make install MC_CODESIGN_IDENTITY=…`.

Design: [MADR 0028](docs/decisions/0028-MADR-codex-provider.md),
[0035](docs/decisions/0035-MADR-codex-ui-ux-remediation.md),
[0047](docs/decisions/0047-MADR-codex-default-mode.md),
[0048](docs/decisions/0048-MADR-codex-sandbox-namespace.md).

---

## Provider: Kilo

Kilo CLI (kilo.ai, an OpenCode fork with its own Gateway, agents, and model
aliases) is driven through one shared `kilo serve` engine — HTTP + SSE, same
architecture as OpenCode but a distinct dialect (MADR 0075). Enabled by default
(`providers.kilo.enabled: true`); set it to `false` to turn kilo off on a host.

Install: `npm i -g @kilocode/cli` or `brew install Kilo-Org/tap/kilo`.
Known-good CLI: **kilo 7.8.18** (wire shapes live-tested via `-tags live_kilo`).

```json
{ "v":1, "type":"session.create", "id":"2",
  "payload": { "provider":"kilo", "name":"task", "cwd":"/path/to/repo" } }
```

Agents: `code` (default), `ask`, `debug`, `plan`, `orchestrator` — Kilo has no
`build`. Model ids are `providerID/modelID` split on the **first** slash (Kilo
model ids may contain slashes and `~vendor` aliases): `kilo/kilo-auto/free`,
`openrouter/openrouter/free`, `kilo/~anthropic/claude-sonnet-4-5`. The engine
default is Gateway-auth-state-dependent (`kilo-auto/free` logged out,
`kilo-auto/balanced` with a Gateway session), so leaving `model` empty follows
whatever the host's `kilo auth` state provides.

From the phone you can add an API key for any upstream kilo can configure, or
start a device sign-in that the kilo engine runs (MADR 0074). Host-side
credentials still work: `kilo auth login`, a Gateway session, or env keys such
as `OPENROUTER_API_KEY`. `session_tree` stays `false` until child-event fixtures prove tree demux on
this fork (MADR 0075 Q7).

Design: [docs/decisions/0075-MADR-kilo-cli-provider.md](docs/decisions/0075-MADR-kilo-cli-provider.md).

---

## Session modes, models, and thinking

- **Session modes** (`session.set_mode` / `/mode` / `/plan`): provider-specific
  ids (`default`/`plan` on grok; agent names like `build`/`plan` on OpenCode;
  Codex pairs approval+sandbox). Modes marked `dangerous: true` arm auto-approve
  for that session ([MADR 0044](docs/decisions/0044-MADR-auto-approve-modes.md)).
- **Model catalogs** (`models.list`): scope `models` or `providers` (model
  *providers* such as anthropic/openai, distinct from agent CLI providers).
  Options may advertise `thinking_levels`.
- **Thinking / reasoning** (`thinking_level` on create, `/thinking`): next-turn
  on Codex; spawn-scoped on Grok; OpenCode's effort option where the model has one
  ([MADR 0052](docs/decisions/0052-MADR-thinking-levels-and-settings.md)).

---

## `mcremote engines` — engine lifecycle

The daemon spawns an ACP agent per session (`opencode acp`, grok's agent),
OpenCode's `serve --stdio` control plane, and the shared `kilo serve` and
`codex app-server` engines. Use `mcremote engines` to inspect them; its
PROVIDER column names each, and OpenCode's control plane is `opencode-control`:

```bash
# List engine processes and whether their owning daemon is alive
mcremote engines

# Stop engines whose daemon is gone (the daemon also does this at startup)
mcremote engines --reap
```

Only processes carrying mcremote's ownership marker are ever listed or stopped —
an `opencode` you started by hand is never touched. The daemon also reaps
orphaned engines at startup, skipping any engine owned by another live mcremote.

Ownership is tracked through the on-disk **engine registry**
(`mcremote paths` → `engine_registry`), which is the cross-platform contract.
Linux additionally carries environment markers and `PR_SET_PDEATHSIG` as
defense in depth, neither of which macOS provides
([MADR 0059](docs/decisions/0059-MADR-native-paths-and-linux-macos-parity.md) D8).

---

## Signed receipts

Opt-in (`receipts.enabled: false` by default): a durable, device-signed,
hash-chained record of a human's permission decision on a paired phone —
"which device approved this, and can I prove it wasn't tampered with after
the fact." Matching decisions (`receipts.allow_patterns`/`deny_patterns`,
shell-glob syntax) get a JWS-signed
[in-toto-style Statement](docs/guides/receipts.md#the-statement-shape) appended to
`<data_dir>/receipts/<device_id>.jsonl`.

```bash
mcremote receipts list                                    # every device's chain
mcremote receipts verify --device dev_abc123               # full integrity check
mcremote receipts show --device dev_abc123 --permission per_a1b2
```

**On the phone:** when a daemon keeps receipts, Settings → **Signed receipts**
lists this device's own chain, each entry's signature re-verified *on device*
(✓/✗/⚠) — never a daemon-asserted verdict (MADR 0078 D9).

### Session handoff

A session is owned by the device that created it; other devices can't see or
drive it. To move one to another device, the owner **releases** it and the
other device **claims** it.

**On the phone:** a session's ⋮ menu has **Hand off…** — pick another paired
device (from the fleet roster) to target it, or release openly for any device
to claim. On the receiving device the session appears as **Released ·
claimable** with a **Claim** action that takes ownership. Under the hood these
are the `session.release` / `session.claim` protocol verbs (targeted release
carries `to_device_id`; an open release omits it), with the phone reading the
`devices.list` roster to offer targets.

A handoff is the minimal, safe relaxation of single-ownership: release returns
the session to the unowned state the system already handles everywhere, and
claim is the existing first-touch ownership path, optionally gated to one
target device. When receipts are enabled (`receipts.handoffs: true`, the
default), each handoff records **two** signed receipts — the releaser signs a
`session-handoff-release` into its chain, the claimer a `session-handoff-claim`
into its — linked by a shared handoff subject so an auditor can tie the two
halves together across the two devices' separate chains.

**Design and complete reference:** [docs/guides/receipts.md](docs/guides/receipts.md) ·
[MADR 0077](docs/decisions/0077-MADR-signed-receipts-permission-handoffs.md) ·
[MADR 0078](docs/decisions/0078-MADR-session-handoff-and-receipt-surfacing.md).

---

## mcrelay (public join-plane edge)

Outbound join router for phones that cannot reach mcremote on the mesh
([MADR 0015](docs/decisions/0015-MADR-mcrelay-transport-security.md)). Opaque WebSocket
splice with end-to-end TLS to mcremote — mcrelay does not authenticate devices,
run agents, or see protocol-v1 plaintext on the inner hop.

**Complete config, flags, env, TLS, and limits:**
**[docs/guides/config-mcrelay.md](docs/guides/config-mcrelay.md)**. Ops runbook:
[docs/guides/ops-mcrelay.md](docs/guides/ops-mcrelay.md).

```bash
make build-relay
make install-relay                    # → ~/.local/bin/mcrelay
# or: make install   (installs both binaries)
mkdir -p ~/.config/mcrelay
cp configs/mcrelay.example.yaml ~/.config/mcrelay/config.yaml
chmod 600 ~/.config/mcrelay/config.yaml
# edit hosts + TLS (or use MCRELAY_HOSTS for secrets)
mcrelay setup-service --force --service-config ~/.config/mcrelay/config.yaml
systemctl --user status mcrelay   # Linux
```

### mcrelay TLS / Let's Encrypt

`tls.mode` auto-select: domains+email → `letsencrypt`; cert+key files → `files`;
else `off`. Explicit: `letsencrypt` | `files` | `off`.

**mcrelay supports both ACME challenges** for `tls.mode: letsencrypt`
(`tls.letsencrypt.challenge` / `--tls-acme-challenge` / `MCRELAY_TLS_ACME_CHALLENGE`):

| Challenge | Default? | When to use | Requirements |
|-----------|----------|-------------|--------------|
| **`http-01`** | **Yes** | Public edge with free port 80 | Domain A/AAAA points at this host; CA can `GET /.well-known/acme-challenge/` (port **80**, or `tls.letsencrypt.http_port`) |
| **`dns-01`** | No | Port 80 blocked, multi-homed, or same Route 53 path as mcremote | Route 53 zone + ambient AWS credentials (`tls.letsencrypt.route53.*`) |

This is **not** the same as mcremote: mcremote is **DNS-01 only** (mesh-only
hosts). mcrelay is a public edge, so HTTP-01 is the default and DNS-01 is fully
supported as well. Full matrix, examples, and flags:
[docs/guides/config-mcrelay.md § TLS (outer edge)](docs/guides/config-mcrelay.md#tls-outer-edge) and
[§ ACME challenge selection](docs/guides/config-mcrelay.md#acme-challenge-selection).

```bash
# HTTP-01 (default) — public VPS, port 80 free
mcrelay serve --tls-mode letsencrypt --tls-acme-challenge http-01 \
  --tls-domain relay.example.com --tls-email ops@example.com \
  --listen-port 443 --allow 'devbox-1:your-long-registration-secret'

# DNS-01 — no port 80; same Route 53 path as mcremote
mcrelay serve --tls-mode letsencrypt --tls-acme-challenge dns-01 \
  --tls-domain relay.example.com --tls-email ops@example.com \
  --tls-route53-zone-id Z0123456789ABCDEFGHIJ \
  --allow 'devbox-1:your-long-registration-secret'
```

### mcrelay CLI reference

```text
mcrelay [--config PATH] [--log-level LEVEL] [--log-format FORMAT] [--setup-service] [--version]
mcrelay serve [--listen-host HOST] [--listen-port PORT] [--data-dir DIR]
               [--tls-mode letsencrypt|files|off]
               [--tls-domain NAME] [--tls-email ADDR]
               [--tls-acme-challenge http-01|dns-01] [--tls-acme-http-port N]
               [--tls-acme-staging] [--tls-route53-zone-id ID] …
               [--tls-cert PATH] [--tls-key PATH]
               [--allow HOST_ID:SECRET] [--allow-legacy-tunnel-secret]
               [--trusted-proxy CIDR] ...
mcrelay paths [--json] [--data-dir DIR]
mcrelay setup-service | mcrelay update | mcrelay version | mcrelay completion …
```

| Command | Purpose |
|---------|---------|
| `serve` | Run the relay daemon |
| `paths` | Print resolved XDG layout (read-only) |
| `setup-service` | Install background service (Linux systemd, runit, s6 or OpenRC / macOS launchd / Windows task) |
| `update` | Install the newest release, or an exact one with `--version`; the same flags as `mcremote update` |
| `version` | Print version |
| `completion` | Shell completion scripts |

Precedence: CLI flags > `MCRELAY_*` env > config.yaml > defaults.
See **[docs/guides/config-mcrelay.md](docs/guides/config-mcrelay.md)** for every key.

### Key limits (config file / env only — no CLI flags)

| Setting | Default | Max |
|---------|---------|-----|
| `limits.max_hosts` | 32 | 1024 |
| `limits.max_phones_per_host` | 8 | 256 |
| `limits.max_message_bytes` | 10485760 (10 MiB) | 16777216 (16 MiB) |
| `limits.max_concurrent_join` | 64 | 4096 |
| All per-minute rate limits | varies | 100000/min |
| Duration fields | varies | 604800 (7 days) |

| Artifact | Path |
|----------|------|
| **Config / flags / env (source of truth)** | [docs/guides/config-mcrelay.md](docs/guides/config-mcrelay.md) |
| Example config (all keys) | [configs/mcrelay.example.yaml](configs/mcrelay.example.yaml) |
| setup-service default | [internal/cli/service/defaults_mcrelay.yaml](internal/cli/service/defaults_mcrelay.yaml) |
| User unit (all env commented) | [deploy/systemd/mcrelay.user.service](deploy/systemd/mcrelay.user.service) |
| Ops runbook | [docs/guides/ops-mcrelay.md](docs/guides/ops-mcrelay.md) |
| Provider credential backup and recovery | [docs/guides/ops-credential-recovery.md](docs/guides/ops-credential-recovery.md) |
| Hardening plan | [docs/decisions/0017-MADR-mcrelay-memory-security-action-plan.md](docs/decisions/0017-MADR-mcrelay-memory-security-action-plan.md) |

---

## Deploy

| Method | Path |
|--------|------|
| **User service (preferred)** | `mcremote --setup-service` — embedded template (`internal/cli/service/mcremote.user.service.tmpl`) |
| User unit example | [deploy/systemd/mcremote.user.service](deploy/systemd/mcremote.user.service) — mirrors the embedded unit (`Restart=always`, hardening, config-driven listen), except `Type=simple` where the template has `Type=notify` |
| System-wide unit | [deploy/systemd/mcremote.service](deploy/systemd/mcremote.service) |
| launchd agent (mcremote) | [deploy/launchd/com.magiccliremote.mcremote.plist](deploy/launchd/com.magiccliremote.mcremote.plist) |
| launchd agent (mcrelay) | [deploy/launchd/com.magiccliremote.mcrelay.plist](deploy/launchd/com.magiccliremote.mcrelay.plist) |
| **mcrelay user unit** | `mcrelay setup-service` + [deploy/systemd/mcrelay.user.service](deploy/systemd/mcrelay.user.service) |

Unit options (user template): `Restart=always`, `TimeoutStopSec=45`,
`KillMode=control-group`, XDG env, `NoNewPrivileges` / `PrivateTmp` /
`RestrictSUIDSGID` / `ProtectKernelTunables` / `ProtectControlGroups` /
`SystemCallArchitectures=native` / `LimitNOFILE=65536`. Full table:
[docs/guides/config.md](docs/guides/config.md).

Useful after setup:

```bash
systemctl --user status mcremote
systemctl --user restart mcremote
journalctl --user -u mcremote -f
systemctl --user disable --now mcremote
```

---

## Mobile companion (Magic CLI Remote)

Flutter app lives in [`apps/mobile`](apps/mobile).

| Platform | Status |
|----------|--------|
| **Android** | Shipped target — the release APK is the GitHub Release artifact (tag builds only) |
| **iOS** | Software-complete dev target (MADR 0067): builds and runs on the simulator, full test suite green. **Hardware validation is parked** — no physical iPhone to validate on; not part of CI and not a release artifact yet |
| **Linux desktop** | Dev convenience target — same UI against a localhost daemon, no emulator needed |

```bash
cd apps/mobile
flutter pub get
flutter run                 # pick a device
flutter run -d linux        # desktop, no emulator required
open ios/Runner.xcworkspace  # iOS: build/run from Xcode against a simulator
```

Use host `10.0.2.2:7531` from the Android emulator (the daemon must listen on
`0.0.0.0` — an explicit dev-only change from the `127.0.0.1` default). Full app
docs: [apps/mobile/README.md](apps/mobile/README.md).

**Product capabilities (current):**

- Pairing: 8-char code, QR (`mcremote://pair…`), long-lived token
- TLS modes: pin-only (self-signed), chain-or-pin (Let's Encrypt), cleartext
  rejected on Android
- Provider picker: what the daemon's `providers.list` returns (gobble, grok, opencode, codex, kilo, and fake when enabled); providers that are not ready are listed disabled
- Model catalog + model-provider scope + thinking levels
- Session modes (including dangerous/auto-approve where the daemon offers them)
- Live chat: thoughts, tools, assistant text, permissions, questions
- Transcript persistence: daemon history ring + bounded phone cache
- Foreground resume / connection path selection (mesh, relay, LAN)
- Settings, notifications, secure storage (with upgrade-resilience path)

Local APK (debug-signed for sideload):

```bash
./scripts/build-apk.sh
# or: make apk
```

Release signing for CI/canonical tags:
[apps/mobile/docs/guides/ops-android-signing.md](apps/mobile/docs/guides/ops-android-signing.md).

---

## CI / CD (GitHub Actions)

Workflows live under [`.github/workflows/`](.github/workflows/):

Three workflows run there
([0203-MADR-skip-full-ci-for-docs-only-pushes.md](docs/decisions/0203-MADR-skip-full-ci-for-docs-only-pushes.md)):

- `ci.yml` runs on push to `master`, pull request, tag `v*`, or manual
  dispatch, except that a push or pull request that changes only Markdown
  skips it. A tag always runs it in full. Its jobs are in the table below.
- `docs.yml` runs for a push or pull request that changes Markdown: the
  records check, markdownlint, and the Go tests that read Markdown.
- `ci-flake-ledger.yml` runs after each `CI` run, and daily, and commits the
  tests that `ci.yml` retried to `ci-flakes.tsv`.

`ci.yml`'s jobs:

| Job | When | What it does |
|-----|------|--------------|
| `go` | always | records check, markdownlint, gofmt, `go mod tidy` cleanliness, govulncheck, vet (also under every build tag), race and cgo-free tests, systemd unit validation, build-tag policy, staticcheck (linux, darwin, windows), the Python scripts' `unittest` tests (`make test-scripts`), golangci-lint (pinned; linux, darwin, windows and every opt-in build tag), and the `install-binary.sh` tests |
| `go-native` | always | the Go tests natively on **windows/amd64** and **darwin/arm64**, each retried once and recorded in the flake ledger |
| `live-supervisors` | always | the runit and s6 service backends against live supervisors |
| `flutter` | always | `dart format` check, Flutter analyze, Flutter test (Flutter **3.47.9** pinned) |
| `flutter-windows` | always | Flutter test on Windows |
| `android-apk` | tag or manual dispatch | arm64 **release** APK (signing rules in workflow + ops-android-signing); asserted by `scripts/assert-flutter-release-apk.sh`. PRs/branches: build with `make apk` locally |
| `build` | tag or manual dispatch | go-selfupdate-lib's reusable workflow builds **mcremote** + **mcrelay** for **linux/amd64, darwin/arm64, windows/amd64**, checks each binary's identity on its own platform, writes `SHA256SUMS` and the installers, and stages the APK. A dispatch is a rehearsal |
| `publish` | tag only | go-selfupdate-lib's reusable workflow: validates the staged set, creates a draft release, attests every asset, publishes it, and waits for it to be immutable |

**Build tags:** local `make` builds use `netgo,osusergo` on Linux (pure-Go DNS
and passwd resolution) and no tags on Darwin or Windows; `make
verify-build-metadata` checks them. Release binaries are built cgo-free with
no tags by go-selfupdate-lib's `build` workflow.

**Node.js:** CI pins **Node.js 26 LTS** via `actions/setup-node`, `.node-version` and
`.nvmrc`. JavaScript actions themselves run on Node 24 (`FORCE_JAVASCRIPT_ACTIONS_TO_NODE24`).

Download binaries/APK from Actions **Artifacts**, or from a Release after tagging:

```bash
git tag v0.7.1
git push origin v0.7.1
```

### Running a downloaded macOS binary

Go ad-hoc signs every `darwin/arm64` binary at link time, including CI
cross-compiles, so a released binary satisfies the Apple Silicon loader with no
Developer ID and no notarization. Gatekeeper only intervenes when the file
carries a quarantine attribute, which a **browser** download sets:

```bash
xattr -d com.apple.quarantine ./mcremote-darwin-arm64
chmod +x ./mcremote-darwin-arm64
```

`gh release download` does **not** set the attribute, so the step is unnecessary
when fetching through the CLI — and it never applies to `make install`, which
produces a local file that was never quarantined. Rationale:
[docs/decisions/0060-MADR-local-unsigned-build-and-install.md](docs/decisions/0060-MADR-local-unsigned-build-and-install.md).

---

## Headless protocol smoke (no GUI)

```bash
./bin/mcremote serve --listen-host 127.0.0.1 --listen-port 7531
./bin/mcremote pair create --name smoke   # copy token
./scripts/smoke-protocol.sh -token 'mcr_…' -provider fake
```

`auth.require_client_key` defaults to `true`, so either run this daemon with it
off (`MCREMOTE_AUTH_REQUIRE_CLIENT_KEY=false`) or pass `-client-cert` and
`-client-key`. `-provider fake` needs `providers.fake.enabled: true`, which is
off by default.

---

## Development

```bash
make test          # go test ./...
make race          # race detector
make vet
make fmt           # gofmt (not gofumpt)
make lint          # golangci-lint v2.15.0: linux, darwin, windows, every opt-in build tag
make staticcheck
make test-scripts  # unittest files of the Python scripts: scripts/<name>_test.py beside scripts/<name>.py
make vulncheck     # govulncheck
make tidy
make test-all      # race suite + Flutter tests
cd apps/mobile && flutter test

# Pre-push gate: mirrors the go + flutter CI jobs before you push
make preflight

# Verifications CI also runs
make verify-build-metadata   # per-OS build tags (Linux netgo,osusergo / Darwin none)
make verify-units            # systemd unit directives
make pre-add-check           # gofmt + golangci-lint + govulncheck (the staging rule)

# Before moving a library pin (network; needs a ../go-shared checkout; not in CI)
make check-libs              # latest acp-go-sdk2, go-selfupdate-lib and go-llmprovider-sdk tags against HEAD

# Live provider suites (require the real CLI on PATH + network; spend quota; not in CI)
make live-grok
make live-opencode
make live-codex
make live-kilo

# Android runtime profiling (physical device / emulator + DevTools)
make profile-devices
make profile                 # flutter run --profile
make profile-apk             # arm64 profile APK
# → apps/mobile/docs/guides/mobile-profiling.md
```

### Repository layout

```text
cmd/mcremote, cmd/mcrelay   # binaries
internal/
  cli/          # cobra commands, setup-service templates
  config/       # YAML + env + defaults
  daemon/       # serve lifecycle, TLS ensure
  ws/           # protocol v1/v2 WebSocket server
  protocol/     # wire types and version negotiation
  session/      # session manager
  provider/     # gobble, grok, opencode, codex, kilo, fake, ACP helpers
  auth/         # devices, pair codes, tokens
  certs/        # TLS: self-signed, ACME DNS-01
  receipt/      # signed permission-decision receipts
  updateclient/ # self-update through go-selfupdate-lib
  relay/        # mcrelay server
  relayhost/    # mcremote → mcrelay client
  appdirs/      # XDG paths
  admin/        # local Unix control socket
  …
apps/mobile/                # Flutter companion
configs/                    # example YAML
deploy/                     # systemd + launchd unit examples
docs/                       # MADRs, plans, ops, protocol, config
scripts/                    # build, install, smoke, precheck, records and CI checks
```

### Code standards

See [AGENTS.md](AGENTS.md) for the **pre-add rule** (`gofmt` + `golangci-lint` +
`govulncheck` before staging Go), Dart format, and agent conventions.
Language/style guides live under `docs/guides/standards/`.

---

## Documentation

### Operator / product

| Doc | Description |
|-----|-------------|
| [CHANGELOG.md](CHANGELOG.md) | What changed in each release, from v0.26.0 |
| [docs/guides/protocol-v1.md](docs/guides/protocol-v1.md) | WebSocket JSON schema (source of truth for the wire) |
| [docs/guides/protocol-v2.md](docs/guides/protocol-v2.md) | v1 delta: negotiation, resume, gap signalling (shipped) |
| [docs/guides/config.md](docs/guides/config.md) | mcremote config, flags, and env reference |
| [docs/guides/receipts.md](docs/guides/receipts.md) | Signed permission-decision receipts: Statement shape, `predicateType` registry, CLI reference |
| [docs/guides/config-mcrelay.md](docs/guides/config-mcrelay.md) | mcrelay config, flags, env, setup-service |
| [docs/guides/ops-mcrelay.md](docs/guides/ops-mcrelay.md) | mcrelay ops: systemd/launchd, LE, secret rotation, smoke |
| [docs/guides/headscale.md](docs/guides/headscale.md) | Mesh grants & pairing |
| [docs/guides/iam-route53-acme.md](docs/guides/iam-route53-acme.md) | Route 53 IAM for ACME DNS-01 |
| [apps/mobile/docs/guides/ops-android-signing.md](apps/mobile/docs/guides/ops-android-signing.md) | Release APK keystore / CI secrets |
| [apps/mobile/README.md](apps/mobile/README.md) | Flutter companion runbook |
| [apps/mobile/docs/guides/mobile-profiling.md](apps/mobile/docs/guides/mobile-profiling.md) | Android profile mode / DevTools |
| [docs/guides/chat-performance.md](docs/guides/chat-performance.md) | Mobile chat scroll/stream notes |

### Architecture & key decisions

| Doc | Description |
|-----|-------------|
| [docs/decisions/0001-MADR-architecture-mcremote.md](docs/decisions/0001-MADR-architecture-mcremote.md) | Architecture MADR |
| [docs/decisions/0003-MADR-phase1-decisions.md](docs/decisions/0003-MADR-phase1-decisions.md) | Phase 1 locked decisions |
| [docs/decisions/0176-MADR-phase-2-grok-acp-provider.md](docs/decisions/0176-MADR-phase-2-grok-acp-provider.md) | Phase 2 Grok ACP |
| [docs/decisions/0015-MADR-mcrelay-transport-security.md](docs/decisions/0015-MADR-mcrelay-transport-security.md) | mcrelay outbound relay (E2E TLS splice) |
| [docs/decisions/0020-MADR-opencode-session-tree.md](docs/decisions/0020-MADR-opencode-session-tree.md) | OpenCode multi-agent session tree (the 1.x HTTP provider, replaced for OpenCode by 0214) |
| [docs/decisions/0023-MADR-canonical-slash-commands.md](docs/decisions/0023-MADR-canonical-slash-commands.md) | Canonical slash commands |
| [docs/decisions/0024-MADR-stream-coalescing.md](docs/decisions/0024-MADR-stream-coalescing.md) | Stream text coalescing |
| [docs/decisions/0160-MADR-remove-goose-cli-support.md](docs/decisions/0160-MADR-remove-goose-cli-support.md) | Goose provider removed (supersedes 0025) |
| [docs/decisions/0028-MADR-codex-provider.md](docs/decisions/0028-MADR-codex-provider.md) | Codex provider |
| [docs/decisions/0044-MADR-auto-approve-modes.md](docs/decisions/0044-MADR-auto-approve-modes.md) | Auto-approve as session modes |
| [docs/decisions/0047-MADR-codex-default-mode.md](docs/decisions/0047-MADR-codex-default-mode.md) | Codex default session mode |
| [docs/decisions/0048-MADR-codex-sandbox-namespace.md](docs/decisions/0048-MADR-codex-sandbox-namespace.md) | Codex sandbox / user namespaces |
| [docs/decisions/0052-MADR-thinking-levels-and-settings.md](docs/decisions/0052-MADR-thinking-levels-and-settings.md) | Thinking levels |
| [docs/decisions/0058-MADR-macos-launchd-service-hardening.md](docs/decisions/0058-MADR-macos-launchd-service-hardening.md) | macOS launchd design (agent-only) |
| [docs/decisions/0059-MADR-native-paths-and-linux-macos-parity.md](docs/decisions/0059-MADR-native-paths-and-linux-macos-parity.md) | XDG paths + functional parity |
| [docs/decisions/0060-MADR-local-unsigned-build-and-install.md](docs/decisions/0060-MADR-local-unsigned-build-and-install.md) | Local install / ad-hoc sign |
| [docs/decisions/0061-MADR-relay-pair-advertise-and-path-selection.md](docs/decisions/0061-MADR-relay-pair-advertise-and-path-selection.md) | Relay pair advertise |
| [docs/decisions/0062-MADR-phone-transport-selection.md](docs/decisions/0062-MADR-phone-transport-selection.md) | Phone transport selection |
| [docs/decisions/0063-MADR-connection-liveness-truth.md](docs/decisions/0063-MADR-connection-liveness-truth.md) | Connection liveness |
| [docs/decisions/0065-MADR-update-automation.md](docs/decisions/0065-MADR-update-automation.md) | Update automation (superseded for the host update path; the phone's in-app update stands) |
| [apps/mobile/docs/decisions/0067-MADR-ios-port.md](apps/mobile/docs/decisions/0067-MADR-ios-port.md) | iOS port of the mobile companion (software-complete; hardware validation parked) |
| [docs/decisions/0068-MADR-protocol-v2-reconnect-resilient-transport.md](docs/decisions/0068-MADR-protocol-v2-reconnect-resilient-transport.md) | Protocol v2: negotiation, liveness, resume, gap signalling (shipped) |
| [docs/decisions/0069-MADR-macos-permissions-and-sandbox-parity.md](docs/decisions/0069-MADR-macos-permissions-and-sandbox-parity.md) | macOS permissions / sandbox parity (TCC, full-access mode) |
| [docs/decisions/0074-MADR-remote-provider-auth-from-phone.md](docs/decisions/0074-MADR-remote-provider-auth-from-phone.md) | Remote provider auth from phone (implemented; P22's live acceptance run outstanding) |
| [docs/decisions/0075-MADR-kilo-cli-provider.md](docs/decisions/0075-MADR-kilo-cli-provider.md) | Kilo CLI provider |
| [docs/decisions/0077-MADR-signed-receipts-permission-handoffs.md](docs/decisions/0077-MADR-signed-receipts-permission-handoffs.md) | Signed receipts for permission decisions |

Further numbered MADRs and plans live under [`docs/`](docs/)
(`NNNN-MADR-*.md` / `NNNN-PLAN-*.md`). Standards: [`docs/guides/standards/`](docs/guides/standards).

---

## License

Licensed under the [Apache License, Version 2.0](LICENSE).
