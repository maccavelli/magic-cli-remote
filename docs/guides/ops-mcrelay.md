# mcrelay operations (E4)

Operator runbook for the public-edge join router. Design: [0015](../decisions/0015-MADR-mcrelay-transport-security.md).
Config reference: [config-mcrelay.md](config-mcrelay.md). Audit hardening: [0016](../decisions/0016-MADR-mcrelay-audit-hardening.md).

## What mcrelay is (and is not)

| Does | Does not |
|------|----------|
| Accept host registration (`/v1/host`) with allowlist secret | Authenticate phone devices or client keys |
| Accept phone join by `host_id` (`/v1/phone`) | See protocol-v1 plaintext (opaque splice + inner TLS) |
| Splice phone ↔ host tunnel (`/v1/tunnel`) | Store history, tokens, or pair codes |
| Outer TLS (files, or ACME HTTP-01 / DNS-01) | Replace mesh/Tailscale when direct works |

Pair QR still points at **mcremote** identity (`fp` / `mode`); `relay` + `hid` only select the join path.

---

## 1. Install binary + config

```bash
# From repo
make build-relay
make install-relay   # → ~/.local/bin/mcrelay

mkdir -p ~/.config/mcrelay ~/.local/share/mcrelay
cp configs/mcrelay.example.yaml ~/.config/mcrelay/config.yaml
chmod 600 ~/.config/mcrelay/config.yaml
```

Templates (keep in sync with [config-mcrelay.md](config-mcrelay.md)):

| File | Role |
|------|------|
| [configs/mcrelay.example.yaml](../../configs/mcrelay.example.yaml) | Annotated example (all keys + env/flag comments) |
| [internal/cli/service/defaults_mcrelay.yaml](../../internal/cli/service/defaults_mcrelay.yaml) | Written by `setup-service` when config missing |
| [internal/cli/service/mcrelay.user.service.tmpl](../../internal/cli/service/mcrelay.user.service.tmpl) | Embedded by `mcrelay setup-service` (slim `PATH`, `UMask=0077`) |
| [deploy/systemd/mcrelay.user.service](../../deploy/systemd/mcrelay.user.service) | Manual unit; comments list every `MCRELAY_*` env |

Edit:

1. `hosts[].id` / `hosts[].secret` (or leave secrets only in env — preferred)
2. `tls.letsencrypt.domains` + `email`, or `tls.mode: files` PEMs
3. `listen.port` — `443` for production HTTP-01 + public WSS
4. Optional: `trusted_proxies` if behind a reverse proxy. A tunnel is claimed by the dial token only: a host that
   gets a `dial` with no `tunnel_token` does not open the tunnel, and mcrelay refuses a `tunnel` frame that carries
   `secret` as `bad_payload`

Generate a registration secret:

```bash
openssl rand -base64 32
```

Prefer runtime secrets (unit `Environment=` or drop-in; see commented lines in the unit file):

```bash
export MCRELAY_HOSTS='devbox-1:long-random-registration-secret'
# optional edge knobs:
# export MCRELAY_TRUSTED_PROXIES='127.0.0.1/32'
# export MCRELAY_LIMITS_MAX_PHONES_PER_HOST=8
```

---

## 2. Background service (systemd / launchd)

Preferred:

```bash
mcrelay setup-service --force --service-config ~/.config/mcrelay/config.yaml
# or
mcrelay --setup-service
```

**Linux (systemd --user):**

```bash
systemctl --user status mcrelay
journalctl --user -u mcrelay -f
loginctl enable-linger "$USER"   # keep running after logout (default from setup-service)
```

Manual unit: [deploy/systemd/mcrelay.user.service](../../deploy/systemd/mcrelay.user.service).

**If you copied a manual unit before
[MADR 0240](../decisions/0240-MADR-make-the-shipped-user-units-match-the-templates-and-gate-them.md):**

- **mcrelay:** the old copy set `PrivateDevices=true` and `RestrictNamespaces=true`. On a host that restricts user
  namespaces, as stock Ubuntu 24.04 and later does, the unit restarts in a loop with `status=218/CAPABILITIES`
  and mcrelay does not run. A host with the restriction turned off (for example by
  `scripts/bwrap-apparmor-fix.sh`) starts it, but the file is still wrong. Delete both lines from
  `~/.config/systemd/user/mcrelay.service`, or replace the file with `mcrelay setup-service --force`.
- **Either manual unit:** delete the `Environment=GOCACHE=/cache/go` and `Environment=GOTMPDIR=/cache/tmp` lines.
  Agents inherit them, and their Go commands fail on a host where `/cache` is not writable.

Then reload and restart, and check. For the mcremote unit, use `mcremote` in place of `mcrelay`. The `--since`
window keeps journal lines from before the fix out of the check:

```bash
systemctl --user daemon-reload
systemctl --user restart mcrelay
systemctl --user is-active mcrelay                # want: active
journalctl --user -u mcrelay --since "-5min" | grep 218   # want: no output
```

An existing unit does **not** pick up template changes — 0091 hardening (slim
`PATH`, `UMask=0077`, `RestrictAddressFamilies`), or the 0099 F4a removal of
`PrivateDevices=`/`RestrictNamespaces=` that made the unit unstartable — until
the file itself is rewritten. The running process is unchanged until then.

```bash
mcrelay setup-service --refresh    # re-render from this binary's template
```

`--refresh` ([MADR 0100](../decisions/0100-MADR-update-unit-refresh-and-daemon-reload.md))
keeps the options baked into the installed unit (`--listen-port`,
`--service-config`, `--env`, and the unit's own `PATH`), rewrites only a unit
`setup-service` wrote and can reproduce, backs the old one up as
`mcrelay.service.prev`, and reloads the user manager. It declines — and says so
— on a hand-edited unit; `--force` is the sledgehammer for that case, and
re-derives every value from defaults.

`mcrelay update` runs the refresh itself after a swap, so a release that fixes
the unit now delivers it. Drop-ins under `mcrelay.service.d/` are never read,
written, or removed by either path.

**macOS (launchd user LaunchAgent — no sudo; stops on logout):**

```bash
launchctl print "gui/$(id -u)/com.magiccliremote.mcrelay"
tail -f ~/Library/Logs/mcrelay/mcrelay.err.log
```

Manual plist: [deploy/launchd/com.magiccliremote.mcrelay.plist](../../deploy/launchd/com.magiccliremote.mcrelay.plist).
See [0058-MADR](../decisions/0058-MADR-macos-launchd-service-hardening.md).

### Low ports (80 / 443)

- **HTTP-01** ACME needs **port 80** reachable by the CA.
- **DNS-01** does not need port 80 (Route 53 only).
- Join plane is usually **443** either way.

Options when using HTTP-01:

```bash
# capability on the binary (re-apply after each install)
sudo setcap 'cap_net_bind_service=+ep' ~/.local/bin/mcrelay

# or reverse-proxy TLS termination (then mcrelay can listen on high ports;
# still present outer TLS or terminate carefully — see trust model in 0015)
# or set tls.letsencrypt.challenge: dns-01
```

Firewall: allow `443/tcp` (and `80/tcp` if using HTTP-01), or `8443` if not using standard ports.

---

## 3. Let's Encrypt (HTTP-01 or DNS-01)

Choose the ACME challenge with `tls.letsencrypt.challenge` (default **`http-01`**).

| Challenge | Use when |
|-----------|----------|
| `http-01` | Port **80** is free and public; simplest for a dedicated public edge |
| `dns-01` | Port 80 unavailable, or you already have Route 53 IAM for mcremote |

### HTTP-01 (default)

Staging first:

```yaml
listen:
  host: "0.0.0.0"
  port: 443
tls:
  mode: letsencrypt
  letsencrypt:
    domains:
      - relay.example.com
    email: ops@example.com
    challenge: http-01
    staging: true
    http_port: 0   # 0 = 80
```

```bash
# DNS A/AAAA for relay.example.com → this host
systemctl --user restart mcrelay
curl -fsS https://relay.example.com/healthz
# expect: {"ok":true}
```

Then set `staging: false` and restart. Certificates live under
`$XDG_DATA_HOME/mcrelay/acme` (or `tls.letsencrypt.cache_dir`).

**Note:** This is the **relay leaf** only. Phone pins / `mode` still target **mcremote** (inner hop).

If something else binds `:80`, certmagic assumes that occupant will answer
`/.well-known/acme-challenge/` (it does not fail the bind). HTTP-01 therefore
needs **exclusive** ownership of the challenge port. On a shared host use
`tls.letsencrypt.challenge: dns-01`. Do not point public Let's Encrypt at a
non-80 `http_port`.

The outer hop is TLS 1.3 only (0142 F21). A TLS 1.2-only client will fail the
handshake; first-party phones and `relayhost` speak 1.3. To roll that floor
back, revert the Phase 6 commit.

### DNS-01 (Route 53)

No public port 80 required. Uses the same certmagic DNS-01 path as mcremote
([iam-route53-acme.md](iam-route53-acme.md), [config.md](config.md#tls-modes)).

```yaml
tls:
  mode: letsencrypt
  letsencrypt:
    domains:
      - relay.example.com
    email: ops@example.com
    challenge: dns-01
    staging: true
    route53:
      hosted_zone_id: Z0123456789ABCDEFGHIJ
      region: us-east-1
```

Ensure the unit/process has AWS credentials (env, profile, or instance role).
Example drop-in:

```bash
mkdir -p ~/.config/systemd/user/mcrelay.service.d
cat > ~/.config/systemd/user/mcrelay.service.d/aws.conf <<'EOF'
[Service]
Environment=AWS_PROFILE=acme
# or AWS_ACCESS_KEY_ID / AWS_SECRET_ACCESS_KEY / AWS_REGION
EOF
systemctl --user daemon-reload
systemctl --user restart mcrelay
```

---

## 4. Wire mcremote to the relay

On each agent host (`~/.config/mcremote/config.yaml` or env):

```yaml
relay:
  url: "wss://relay.example.com"
  host_id: "devbox-1"
  secret: "same-as-mcrelay-allowlist"  # never on the phone / QR
```

Restart mcremote. Logs should show registration with mcrelay. Pair URI emission includes `relay` + `hid` when configured.

Rotate registration secret without re-pairing phones:

1. Add new secret on **mcrelay** for the same `host_id` (or update the one entry)
2. Update **mcremote** `relay.secret` (or `MCREMOTE_RELAY_SECRET`)
3. Restart mcremote (re-registers)
4. Phones keep using the same `hid` + `relay` URL

Never put the registration secret in the pair QR.

---

## 5. Limits & stability knobs

| Key | Default | Purpose |
|-----|---------|---------|
| `limits.register_idle_seconds` | 30 | Host-control WebSocket ping interval (R5) |
| `limits.splice_idle_seconds` | 300 | End silent opaque splice (R15); `-1` disables |
| `limits.splice_max_seconds` | 43200 | Hard max splice life 12h (R15); `-1` disables |
| `limits.accept_per_minute` | 120 | Pre-auth upgrades per client IP |
| `limits.tunnel_wait_seconds` | 15 | Host must open tunnel after dial |
| `trusted_proxies` | *(empty)* | CIDRs of reverse proxies that may set `X-Forwarded-For` (E1); empty ignores XFF |
| `limits.max_conns` | 1024 | Concurrent accepted TCP connections (blocking accept; ceiling 8192) |
| HTTP `IdleTimeout` | 120s | Keep-alives on `/healthz` and 404s; hijacked splices are unaffected. `WriteTimeout` stays unset. |

If nginx/Caddy terminates TLS in front of mcrelay, set `trusted_proxies` to the
proxy’s source address(es) so accept/join rate limits apply per real client.
Leave empty when phones/hosts dial mcrelay directly.

The process sets a 512 MiB soft heap ceiling (`debug.SetMemoryLimit`) unless
`GOMEMLIMIT` is already in the environment, in which case that value wins.
Raise `GOMEMLIMIT` in the unit file if `max_message_bytes`,
`max_phones_per_host`, or `max_conns` are moved toward their ceilings.

Shutdown (`SIGTERM` / unit stop) cancels live splices so the process exits cleanly (R17).

---

## 6. Health & logs

```bash
curl -fsS https://relay.example.com/healthz
systemctl --user status mcrelay
journalctl --user -u mcrelay -n 100 --no-pager
```

Useful log lines: `host registered`, `join ok`, `splice ended`, `register denied`, `join denied`, `join timeout`, `phone slot divergence corrected` (0068 P6 sweep — the symptom self-heals in ≤60 s,
but a recurring line means a release-pairing bug worth reporting).

### Refused join-plane frames (0251 P8a)

mcrelay checks the first frame on `/v1/host` (`register`), `/v1/phone` (`join`) and `/v1/tunnel` (`tunnel`) against the
wire schema's `relay.*` defs before it acts on it. A frame that does not match (an unknown key, a wrong type, a missing
`host_id` or `session_id`, a `type` outside the join plane's closed list) is answered with an `error` envelope, code
`bad_payload`, message `invalid <type> payload: <path>: <rule>` for the first violation only, and the connection is
closed 1008 `bad_payload`. The message never carries a value, so a `register` refusal does not echo the secret.
mcrelay counts each refusal by type and path, keeps at most 256 keys (the rest count under `(overflow)`), and logs at
most one warning per frame, and at most one a minute for each type and path: `join-plane frame refused by the schema
check`, with the type, the path, the rule and how many violations the frame held. The current phone, host and mcrelay
send frames that match. A phone that gets `bad_payload` on its `join` retries once, then stops and shows the message.
A phone refused with `version_mismatch` (a different build of the schema) reaches mcremote, not mcrelay: see
[protocol-v2.md](protocol-v2.md), "Phone and daemon match versions". The mcremote daemon's refusal message names the
side to update: `version mismatch: phone schema rev <n> (<8 hex>), host rev <m> (<8 hex>); update <the phone|the host|both>`.

### Goroutine-leak triage (debug builds only, 0068 P6)

Release binaries contain no profiling surface. To chase a suspected goroutine
leak in mcrelay **or** mcremote:

```bash
make debug            # builds bin/ with -tags debugpprof + GOEXPERIMENT=goroutineleakprofile
MC_DEBUG_ADDR=127.0.0.1:6060 bin/mcrelay serve …   # same env works for mcremote serve
go tool pprof http://127.0.0.1:6060/debug/pprof/goroutineleak
curl -s http://127.0.0.1:6060/debug/pprof/goroutine?debug=2 | head -100   # classic dump
```

`MC_DEBUG_ADDR` must be loopback — the listener refuses anything else, because
pprof output includes memory contents. Unset means off even in a debug build.
The `goroutineleak` profile (Go 1.26) reports goroutines the runtime has proven
can never be unblocked; the plain `goroutine` profile shows everything.

---

## 7. Phase E smoke checklist (manual)

Use this for **E.3 exit** (device off-mesh). Automated CI covers join-plane e2e (`go test ./internal/relay/...`); full chat needs a live mcremote + phone.

### Automated (CI / local)

```bash
go test ./internal/relay/... ./internal/relayhost/... ./internal/certs/...
go test -race ./internal/relay/... ./internal/relayhost/...
cd apps/mobile && flutter test test/relay_transport_test.dart test/relay_path_test.dart
```

### Manual off-mesh path

| # | Step | Pass? |
|---|------|-------|
| 1 | mcrelay up with TLS; `/healthz` OK | |
| 2 | mcremote registers (`registered with mcrelay` in logs) | |
| 3 | Phone **not** on mesh; pair / connect uses relay path | |
| 4 | Auth (device token + client key) succeeds to mcremote | |
| 5 | Create session, send prompt, receive stream | |
| 6 | Permission request + approve (if tools enabled) | |
| 7 | History / `models.list` picker works | |
| 8 | Disable relay on phone or kill mcrelay → mesh-direct still works when reachable | |
| 9 | Stop mcremote or revoke host → live relay path ends | |
| 10 | Wrong registration secret cannot register; join alone cannot mint sessions | |

### Security review notes

- Compromised **relay** credentials ≠ mcremote session mint (device token + client key still required on inner hop).
- Evil outer splice cannot inject valid protocol-v1 under inner TLS (integrity fails).
- Outer-only connection without inner auth never reaches agent actions.

---

## 8. Troubleshooting

| Symptom | Check |
|---------|--------|
| Host never registers | URL scheme `wss://`, secret match, outbound 443 from host, mcrelay logs `register denied` |
| Join `host_offline` | Host control dropped (NAT idle) — confirm R5 pings; firewall; mcremote still running |
| Join `timeout` | Host cannot open `/v1/tunnel` (TLS, URL, secret) |
| ACME fails | Port 80 free, DNS correct, staging vs prod rate limits |
| Phone stuck after join | Inner TLS pin/`mode` wrong host; mobile outer buffer (0016 R6) |
| Capacity / `limit` forever | Fixed in 0016 P1–P2; restart still clears if on old build |

---

## 9. Related

- [config-mcrelay.md](config-mcrelay.md) — full flags / env
- [iam-route53-acme.md](iam-route53-acme.md) — Route 53 IAM for DNS-01
- [config.md](config.md#tls-modes) — mcremote TLS modes (DNS-01 only; recovery pin)
- [0009-MADR-post-hardening-action-plan.md](../decisions/0009-MADR-post-hardening-action-plan.md) Phase E
- [0016-MADR-mcrelay-audit-hardening.md](../decisions/0016-MADR-mcrelay-audit-hardening.md) backlog R10+

## 0115: parked-tunnel symptom retired

Before the 0115 P2 fix, a phone whose join timed out in the same instant the
host claimed the tunnel left a parked `/v1/tunnel` connection (no relay-side
deadline) and a leaked phone slot that only the 30 s slot sweep healed —
visible as `phone slot divergence corrected` WARN lines attributable to join
timeouts. After 0115 those lines should no longer appear for this cause; a
divergence WARN now indicates a genuinely new accounting bug and is worth a
report. The join/claim race is resolved under one lock (`hub.phoneGone`),
and both sides observe the outcome immediately. 0142 F18 covers the reverse
order (`abandonTunnel` then `phoneGone`): a receive from the already-closed
`ready` channel no longer double-releases the slot.
