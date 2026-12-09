# mcremote configuration

## Locations

Paths are **native to each platform** (MADR 0059, extended by MADR 0116 D3).
Linux **and** macOS use the [XDG Base Directory
Specification](https://specifications.freedesktop.org/basedir-spec/0.8/);
macOS does **not** use `~/Library/Application Support` for config/data.
**Windows uses Known Folders** — see the table below and
[ops-windows-install.md](ops-windows-install.md).

Whatever the platform, `mcremote paths` prints the resolved layout; prefer it
over reading the table. Relative `$XDG_*` values are
ignored with a diagnostic; product env overrides (`MCREMOTE_CONFIG`,
`MCREMOTE_DATA_DIR`) must be absolute. CLI path flags may be relative to CWD.
Relative YAML filesystem fields resolve against the directory containing the
loaded config file. There is no `${HOME}` / tilde expansion in YAML.

| Item | Path |
|------|------|
| Config dir | `$XDG_CONFIG_HOME/mcremote` or `~/.config/mcremote` |
| Config file | `config.yaml` inside config dir |
| Data dir | `$XDG_DATA_HOME/mcremote` or `~/.local/share/mcremote` |
| State dir | `$XDG_STATE_HOME/mcremote` or `~/.local/state/mcremote` |
| Cache dir | `$XDG_CACHE_HOME/mcremote` or `~/.cache/mcremote` (disposable) |
| Runtime dir | under `$XDG_RUNTIME_DIR/mcremote/<instance-key>` (or secure fallback) |
| Admin socket | `<runtime_dir>/admin.sock` (not under data dir) |
| Engine registry | `<state_dir>/instances/<instance-key>/engines/` |
| Devices | `<data_dir>/devices.json` (mode `0600`) |
| Pair codes | `<data_dir>/pair_codes.json` (mode `0600`) |
| TLS certificate (selfsigned) | `<data_dir>/tls.crt` (mode `0600`) |
| TLS private key (selfsigned) | `<data_dir>/tls.key` (mode `0600`) |
| ACME storage (letsencrypt) | `<data_dir>/acme/` (durable — not cache) |
| User unit (Linux) | `~/.config/systemd/user/mcremote.service` |
| LaunchAgent (macOS) | `~/Library/LaunchAgents/com.magiccliremote.mcremote.plist` |
| Scheduled task (Windows) | Task Scheduler task `mcremote` (at logon, LeastPrivilege) |

### Windows (Known Folders)

Config roams; everything machine-specific does not.

| Item | Path |
|------|------|
| Config dir | `%AppData%\mcremote` |
| Data dir | `%LocalAppData%\mcremote` |
| State dir | `%LocalAppData%\mcremote\State` |
| Cache dir | `%LocalAppData%\mcremote\Cache` (disposable) |
| Runtime dir | `%LocalAppData%\mcremote\Runtime\<instance-key>` |
| Logs | `%LocalAppData%\mcremote\Logs` |

The `0600` modes above are Unix; on Windows the equivalent is an owner-only
DACL applied to the containing directory, because `os.Chmod` there grants no
access control. Directories are created private and a directory owned by
another user is refused rather than repaired.

On macOS the LaunchAgent's stdout and stderr go to `~/Library/Logs/mcremote/`.

Inspect the effective layout (no mutation):

```text
mcremote paths
mcremote paths --json
```

Override config path: `--config /path/to.yaml` or absolute `MCREMOTE_CONFIG`.

`mcremote setup-service` writes a **default** `config.yaml` into the config dir
when missing (0600, never overwrites an existing file) and bakes that path into
the unit’s `ExecStart`. The service exports the same absolute `XDG_*` roots the
daemon resolves.

### Platform constraints (not silent failures)

| Constraint | Linux | macOS |
|------------|-------|-------|
| Survive logout | Optional `loginctl enable-linger` | User LaunchAgent ends at logout |
| Privileged ports 80/443 | Capabilities / proxy / DNS-01 | Proxy / redirection / DNS-01 |

## Precedence

1. CLI flags (`--listen-host`, …)  
2. Environment (`MCREMOTE_*`)  
3. Config file  
4. Built-in defaults  

## Defaults

Values match `config.Defaults()` in `internal/config/config.go`, and each
`providers.<id>` section's defaults in `internal/provider/<id>/section.go`. Keep
`configs/*.yaml` in sync when keys change: a test loads every shipped config
through the provider sections.

| Key | Default |
|-----|---------|
| `listen.host` | `127.0.0.1` (the `Defaults()` value; mesh launch paths set `tailscale`) |
| `listen.port` | `7531` |
| `tls.mode` | *(empty — `letsencrypt` when `tls.letsencrypt.domains` + `email` are set, else `selfsigned`)* |
| `tls.enabled` | `true` (legacy switch; `false` == `tls.mode: off`) |
| `tls.cert_file` / `tls.key_file` | *(empty — generate and manage automatically; `selfsigned` only)* |
| `tls.letsencrypt.domains` | *(empty)* |
| `tls.letsencrypt.email` | *(empty)* |
| `tls.letsencrypt.directory_url` | *(empty — Let's Encrypt production)* |
| `tls.letsencrypt.staging` | `false` |
| `tls.letsencrypt.cache_dir` | *(empty — `<data_dir>/acme`)* |
| `tls.letsencrypt.route53.hosted_zone_id` | *(empty — discovered from the zone name)* |
| `tls.letsencrypt.route53.region` | *(empty — `AWS_REGION`)* |
| `tls.letsencrypt.route53.profile` | *(empty — `AWS_PROFILE`)* |
| `tls.letsencrypt.route53.max_retries` | `0` (the Route 53 provider's default: five attempts) |
| `log.level` | `info` |
| `log.format` | `text` |
| `data_dir` | *(empty — XDG data home)* |
| `display_name` | *(empty — phones show the dialled address)* — friendly host name reported to phones at auth/pair and shown at the top of the sessions screen (MADR 0102). Max 128 characters; takes effect on the phone's next connect |
| `auth.require_device_token` | `true` |
| `auth.require_client_key` | `true` — tokens bound to the device's enrolled TLS client key (ADR 0005); keyless legacy devices must re-pair |
| `auth.allowed_origins` | `[]` — browser Origin allowlist for the WS upgrade; empty is the secure baseline (native clients + same-origin accepted, cross-origin rejected). Never `"*"` |
| `providers.fake.enabled` | `false` (dev/smoke only) |
| `providers.gobble.enabled` | `true` — harmless when the binary is absent (listed as not ready). Supported minimum: **gobble 0.12.0**; an older gobble may not be read fully (MADR 0179 D5; 0249 R7). See "gobble" below |
| `providers.gobble.bin` | `gobble` |
| `providers.gobble.args` | `[]` — empty runs the built-in argv, `acp` (config-file only) |
| `providers.gobble.always_approve` | `false` |
| `providers.gobble.default_cwd` | *(empty — sessions start in the daemon user's home directory)* |
| `providers.gobble.model` | *(empty — gobble's own default, `defaultProvider` and `defaultModel` in gobble's `settings.yaml`)*. Pin `<upstream>/<model>`, e.g. `opencode-zen/deepseek-v4.1-flash` |
| `providers.gobble.permission_timeout_seconds` | *(not set)* — a gobble permission or question waits until it is answered, so there is no timeout and the key is not in the shipped configs. A value set in the file or the environment is read as `0`, with one warning at start naming the key; remove it ([0257-MADR-prompt-cards-for-gobbles-live-prompt-queue.md](../decisions/0257-MADR-prompt-cards-for-gobbles-live-prompt-queue.md), AR5). A phone permission notification for gobble therefore stays actionable until the prompt is answered or cancelled (Stop, or gobble withdrawing the request) (MADR 0101) |
| `providers.gobble.prewarm` | `false` — keep one spare `gobble acp` ready. Off so the first session pays the cold start (about half a second in the 0179 capture) instead of holding a process idle (MADR 0089 D5). Turn on from the phone or set `true` here |
| `providers.gobble.turn_stall_notice_seconds` | `120` — notice when a running turn goes silent (`0` = off) |
| `providers.gobble.fs_roots` | `[]` — has no effect: the daemon offers gobble no client files, and gobble reads and writes locally in the session's directory (MADR 0179 D2) |
| `providers.gobble.auth_method_id` | *(empty — the first upstream with a usable credential and no reason, in gobble's order)* — pins the upstream the handshake authenticates. One of `gemini`, `openai`, `claude`, `grok`, `opencode-zen`, `opencode-go`, `huggingface`, `kilo`, `together`; any other value fails the load |
| `providers.gobble.mcp_servers` | `[]` — MCP servers advertised to each session (config-file only; not env/flags). gobble 0.12.0 advertises `http` only |
| `providers.grok.enabled` | `true` |
| `providers.grok.bin` | `grok` |
| `providers.grok.args` | `[]` — empty runs grok with the global flags the keys below set (`-m`, `--reasoning-effort`, `--always-approve`, `--permission-mode`, `--sandbox`, `--no-subagents`, `--disable-web-search`), then `--no-auto-update agent --no-leader stdio` (MADR 0081 P1.3). A non-empty `args` replaces all of it, `--no-auto-update` included (config-file only) |
| `providers.grok.always_approve` | `false` |
| `providers.grok.default_cwd` | *(empty — sessions start in the daemon user's home directory)* |
| `providers.grok.model` | *(empty)* |
| `providers.grok.reasoning_effort` | *(empty — still passed as `--reasoning-effort <EFFORT>` (ACP no-op on grok 1.0.5) and applied as session/new\|load `_meta.reasoningEffort`. Each live model advertises the levels it accepts, from `low`, `medium`, `high` and `xhigh`)* |
| `providers.grok.permission_mode` | **`default`** — passed as `--permission-mode <MODE>`. Valid: `default`, `acceptEdits`, `auto`, `dontAsk`, `bypassPermissions`, `plan`; empty inherits grok's own config. Rejected at load if unrecognised. **Process-wide and launch-scoped**: applies to every grok session, changing it needs an engine restart. Distinct from the per-session `auto` **mode** in the app's mode menu, which is daemon-enforced (MADR 0049). See the note below on why this is pinned. |
| `providers.grok.sandbox` | *(empty — grok's own default)* — OS-level sandbox profile (`--sandbox <PROFILE>`). Built-ins: `off`, `workspace`, `devbox`, `read-only`, `strict`. Any other value is treated as a custom profile name and resolved by grok from `~/.grok/sandbox.toml` or `.grok/sandbox.toml`; grok errors clearly if it is missing. Also settable via the `GROK_SANDBOX` env var. See the sandbox note below. |
| `providers.grok.allowed_tools`, `.disallowed_tools`, `.allow_rules`, `.deny_rules` | Removed ([0208 PLAN](../decisions/0208-PLAN-make-the-provider-layer-agent-neutral.md) P8): grok ignores them over ACP, so a config that still sets one fails to load and names it. Delete the setting. See the note below |
| `providers.grok.no_subagents` | `false` — disable subagent spawning (`--no-subagents`) |
| `providers.grok.disable_web_search` | `false` — disable built-in web search (`--disable-web-search`) |
| `providers.grok.permission_timeout_seconds` | `120` (`0` = wait forever). Also bounds how long a phone permission notification stays actionable: at expiry the daemon answers cancelled and the phone replaces the Allow/Deny alert with a "timed out" notice (MADR 0101) |
| `providers.grok.prewarm` | `false` — keep one spare initialized agent; off so idle RAM stays free (MADR 0089 D5). Turn on from the phone or set `true` here |
| `providers.grok.turn_stall_notice_seconds` | `120` — notice when a running turn goes silent (`0` = off) |
| `providers.grok.stream_coalesce_ms` | `80` — hold assistant/thought text this long so it ships as one event instead of one per model token (MADR 0024 / 0057). `0` = one event per token; max `1000` |
| `providers.grok.fs_roots` | `[]` — confine the agent's `fs/read_text_file` & `fs/write_text_file` callbacks to these roots (plus the session cwd). Empty = unrestricted. Defense-in-depth/audit only: the agent has terminal access as the same user, so this is not a sandbox |
| `providers.grok.auth_method_id` | *(empty)* — ACP auth method to invoke if the agent reports it needs authentication |
| `providers.grok.mcp_servers` | `[]` — MCP servers advertised to the agent (config-file only; not env/flags) |
| `providers.goose.*` | Retired (MADR 0160), as is every `MCREMOTE_PROVIDERS_GOOSE_*` variable. A config or variable that still sets one fails to load: goose is not a provider ([0208 PLAN](../decisions/0208-PLAN-make-the-provider-layer-agent-neutral.md) P8). Delete the setting. |
| `providers.opencode.enabled` | `true` — pick OpenCode per session from the phone's new-session provider menu; harmless when the binary is absent (listed as not ready) |
| `providers.opencode.bin` | `opencode` — OpenCode 2.1.0 or later; an older engine is refused by name ([MADR 0214](../decisions/0214-MADR-run-opencode-v2-over-acp-with-a-lease-bound-http-control-plane.md) D3) |
| `providers.opencode.args` | `[]` — empty runs the built-in argv, `acp` (config-file only) |
| `providers.opencode.always_approve` | `false` |
| `providers.opencode.default_cwd` | *(empty — sessions start in the daemon user's home directory)* |
| `providers.opencode.model` | *(empty — OpenCode's own default; pin e.g. `opencode/deepseek-v4.1-flash-free` or `anthropic/claude-haiku-4-5`)* |
| `providers.opencode.allow_remote_shell` | `false` — permit a paired phone to run a command in the session's working directory (`session.shell`). **This is remote command execution on the daemon host: OpenCode's shell endpoint bypasses normal model tool-permission checks.** The phone confirms each command, but that is a second line of defence, not the first |
| `providers.opencode.permission_timeout_seconds` | `120` (`0` = wait forever). Also bounds how long a phone permission notification stays actionable: at expiry the daemon answers cancelled and the phone replaces the Allow/Deny alert with a "timed out" notice (MADR 0101) |
| `providers.opencode.prewarm` | `false` — keep one spare `opencode acp` ready. Off so the first session pays the cold start (6.7 s to about 45 s in the 0214 gates, MADR 0214 A6) instead of holding a process idle (MADR 0089 D5). Turn on from the phone or set `true` here |
| `providers.opencode.turn_stall_notice_seconds` | `120` — notice when a running turn goes silent (`0` = off) |
| `providers.opencode.fs_roots` | `[]` — confine the agent's `fs/read_text_file` & `fs/write_text_file` callbacks to these roots (plus the session cwd). Empty = unrestricted. Defense-in-depth/audit only, not a sandbox (config-file only) |
| `providers.opencode.auth_method_id` | *(empty)* — leave it empty: the phone's sign-in runs on the control plane, and OpenCode's one ACP method, `opencode-login`, opens a terminal login |
| `providers.opencode.mcp_servers` | `[]` — MCP servers advertised to each session (config-file only; not env/flags). The control plane loads none of OpenCode's own |
| `providers.opencode.pure`, `.session_tree`, `.stream_coalesce_ms` | Retired with OpenCode 1.x ([0214 PLAN](../decisions/0214-PLAN-run-opencode-v2-over-acp-with-a-lease-bound-http-control-plane.md) P7), as are their `MCREMOTE_PROVIDERS_OPENCODE_*` variables. A config or variable that still sets one fails to load and names it ([0208 PLAN](../decisions/0208-PLAN-make-the-provider-layer-agent-neutral.md) P8). OpenCode coalesces text at a fixed 80 ms. Delete the setting. |
| `providers.opencode.allow_remote_share` | Gone with OpenCode 1.x: v2 has no share API (MADR 0214 D4, D11). A config that still sets it fails to load. Delete the setting |
| `providers.opencode.transport` | Retired in MADR 0019, as is its environment variable. A config or variable that still sets it fails to load and names it. Delete the setting |
| `providers.codex.enabled` | `true` — pick Codex per session from the phone's new-session provider menu; harmless when the binary is absent (listed as not ready) |
| `providers.codex.bin` | `codex` |
| `providers.codex.always_approve` | `false` |
| `providers.codex.default_cwd` | *(empty — sessions start in the daemon user's home directory)* |
| `providers.codex.model` | *(empty — Codex's own default from `~/.codex/config.toml`; pin e.g. `gpt-5.6-terra`)* |
| `providers.codex.permission_timeout_seconds` | `900` (`0` = wait forever) — longer than other providers because Codex sandboxed tools may run for minutes. Also bounds how long a phone permission notification stays actionable (MADR 0101) |
| `providers.codex.prewarm` | `false` — boot the shared `codex app-server` engine at daemon start so the first session create skips the ~500ms cold start. `true` pre-warms; `false` boots lazily on first use |
| `providers.codex.turn_stall_notice_seconds` | `120` — notice when a running turn goes silent (`0` = off). Match other providers; `0` left phones looking frozen during multi-minute tools after a WS blip (MADR 0072 D1) |
| `providers.codex.stream_coalesce_ms` | `80` — same coalescing as other providers (MADR 0024). `0` = one event per token; max `1000` |
| `providers.codex.approval_policy` | *(empty — mcremote `default` session mode: `on-request`)*. Valid: `untrusted`, `on-request`, `never`. Empty with empty sandbox seeds the normal mode pair (MADR 0047); `never` alone is repaired to auto (`never` + `workspace-write`). Set **both** fields to pin a custom pair |
| `providers.codex.sandbox_mode` | *(empty — mcremote `default` session mode: `workspace-write`)*. Valid: `read-only`, `workspace-write`, `danger-full-access`. See approval_policy; both empty → default mode, not silent engine-file inheritance for remote sessions |
| `providers.codex.allow_full_access` | `false` — advertise the `full-access` session mode (no approval prompts **and** no sandbox). Opt-in; see [MADR 0044](../decisions/0044-MADR-auto-approve-modes.md) D5 |
| `providers.codex.transport` | `stdio` — the shared engine's transport: `stdio`, `unix_ws`, `ws` (loopback only), or `managed_daemon_proxy`. `unix_ws` and `managed_daemon_proxy` are Unix-only. See "Codex engine transports and authority boundary" below |
| `providers.codex.listen_address` | *(empty)* — `ws` only: an optional loopback `host:port`. Wildcard and non-loopback binds are rejected |
| `providers.codex.ws_auth_mode` | *(empty — a generated capability token)* — `ws` only: `capability_token` or `signed_bearer`. Bearer material is generated into the daemon's runtime directory, never configured |
| `providers.codex.reconnect_attempts` | `3` — replacement attempts after the engine dies unexpectedly; `0` disables, maximum `3` |
| `providers.codex.environments` | `[]` — remote execution servers this host runs turns on (MADR 0109 D36; config-file only). Each entry has `id`, `exec_server_url` (`wss://`, or `ws://` on loopback only; no credentials in the URL), `connect_timeout_ms` (`1`–`60000`) and `runtime_workspace_roots` (absolute, no duplicates). Phones select an id and read status; they never see the URL |
| `providers.codex.standalone_processes_enabled` | `false` — permit unsandboxed standalone processes (MADR 0109 D37). Each spawn still needs a per-command confirmation on the phone |
| `providers.codex.standalone_process_env_allowlist` | `[]` — environment variable names a phone may set on a standalone spawn; empty allows none. A secret-looking name (`TOKEN`, `SECRET`, `PASSWORD`, `API_KEY`, …) or a duplicate fails the load |
| `providers.codex.sandbox_broken_policy` | `warn` (default) — when the daemon's workspace-write probe fails (Linux userns/bwrap): `warn` = notice only; `require_full_access` = seed full-access (needs `allow_full_access: true`) or fail create; `refuse` = fail create. See [MADR 0048](../decisions/0048-MADR-codex-sandbox-namespace.md) |
| `providers.kilo.enabled` | `true` — default-on since MADR 0075 acceptance (2026-08-10); set `false` per host to drop it from the phone's new-session provider menu. Known-good CLI: **kilo 7.8.18** (`npm i -g @kilocode/cli` or `brew install Kilo-Org/tap/kilo`) |
| `providers.kilo.bin` | `kilo` |
| `providers.kilo.always_approve` | `false` |
| `providers.kilo.default_cwd` | *(empty — sessions start in the daemon user's home directory)* |
| `providers.kilo.model` | *(empty — Kilo's own default, which is Gateway-auth-state-dependent: `kilo-auto/free` logged out, `kilo-auto/balanced` with a Gateway session)*. Pin `providerID/modelID` split on the **first** slash — Kilo model ids may contain slashes: `kilo/kilo-auto/free`, `openrouter/openrouter/free`, `kilo/~anthropic/claude-sonnet-4-5` |
| `providers.kilo.permission_timeout_seconds` | `120` (`0` = wait forever). Also bounds how long a phone permission notification stays actionable: at expiry the daemon answers cancelled and the phone replaces the Allow/Deny alert with a "timed out" notice (MADR 0101) |
| `providers.kilo.prewarm` | `false` — boot the shared `kilo serve` engine at daemon start. Off so the first session pays the Bun-class cold start (MADR 0089 D5). Turn on from the phone or set `true` here |
| `providers.kilo.turn_stall_notice_seconds` | `120` — notice when a running turn goes silent (`0` = off) |
| `providers.kilo.stream_coalesce_ms` | `80` — same coalescing as other providers (MADR 0024). `0` = one event per token; max `1000` |
| `providers.kilo.session_tree` | `false` — stays off until child-session SSE fixtures prove tree demux on the kilo fork (MADR 0075 Q7); flip is config-only once proven |
| `providers.kilo.pure` | `false` — run `kilo serve` with `--pure` (without loading external third-party plugins) |
| `headscale.control_url` | `http://localhost:8080` |
| `limits.max_ws_clients` | `8` (simultaneous WebSocket clients; `0` falls back to default 8 via `Resolved()`) |
| `limits.max_live_sessions` | `16` (concurrent live agent sessions; `0` falls back to default 16) |
| `limits.ws_read_deadline_seconds` | `120` — rolling authenticated-WS read deadline (floor 15; `0` → 120). Advertised in v2 caps (MADR 0068 / 0072 D2) |
| `limits.ws_resume_window_seconds` | `120` — v2 resume-token validity after issue (`0` → 120) |
| `limits.tcp_keepalive.disable` | `false` — kernel TCP keepalive on accepted connections (MADR 0068). `true` turns probes off |
| `limits.tcp_keepalive.idle_seconds` | `25` — idle time before the first probe (`0` → 25) |
| `limits.tcp_keepalive.interval_seconds` | `5` — interval between probes (`0` → 5) |
| `limits.tcp_keepalive.count` | `4` — failed probes before the OS closes the connection (`0` → 4). Defaults reap a silent peer at ~25+4×5 = 45 s, inside the 120 s app deadline |
| `relay.url` | *(empty — outbound mcrelay disabled)* |
| `relay.host_id` | *(empty)* — public id for join routing (`hid=` in pair URI) |
| `relay.secret` | *(empty)* — registration secret (min 16); prefer env. Required for **serve** registration only; `pair` can advertise url+host_id without the secret in-process |
| `relay.insecure_skip_verify` | `false` — skip TLS verify of **mcrelay** only (dev) |
| `relay.max_frame_bytes` | `0` — bridge frame cap (0115 F6); `0` = 10 MiB. Set 4096–16777216 to match a raised relay `limits.max_message_bytes` |
| `pair.advertise_host` | *(empty — follows the bind: an explicit `listen.host`, including the default `127.0.0.1`, is advertised as is; an empty, `tailscale` or wildcard bind advertises the Tailscale IPv4, else loopback)* — host (or host:port) advertised in the pair QR/URI. A bare host inherits `listen.port`. Ignored in `letsencrypt` mode (the ACME domain is used); `mcremote pair --host` overrides per run |
| `receipts.enabled` | `false` — signed receipts for permission decisions are opt-in (MADR 0077). See `docs/guides/receipts.md` |
| `receipts.allow_patterns` | `[]` — shell-glob patterns (`*`, `?`, `[set]`) matched against `"<tool_name> <detail>"`; a match triggers a device-signed, hash-chained receipt for that decision |
| `receipts.deny_patterns` | `[]` — same syntax; a match here wins over `allow_patterns` on the same decision |
| `receipts.handoffs` | `true` — when receipts are enabled, sign a receipt for each device-to-device session handoff (release + claim, MADR 0078). Only consulted when `receipts.enabled`. The handoff feature is always available; this gates only its attestation. |

### Provider sections are strict

Each `providers.<id>` section belongs to its provider ([0208 PLAN](../decisions/0208-PLAN-make-the-provider-layer-agent-neutral.md) P8).
A config fails to load, naming what it found, when it has:

- a key the section does not have, at any depth, for example a retired or
  misspelled one;
- a `providers.<id>` table for an id that is not a provider, such as `goose`;
- an `MCREMOTE_PROVIDERS_*` variable that names no provider, or no key of
  one, or a key that is config-file only (the lists: `args`, `fs_roots`,
  `mcp_servers`, codex's `environments`).

Delete the setting the error names. Nothing is ignored silently.

### gobble

gobble runs as `gobble acp`, one process per session ([MADR 0179](../decisions/0179-MADR-gobble-native-acp-provider.md)).
The daemon passes it no settings of its own: gobble reads its own `settings.yaml` and credentials as the daemon's user.

- **Credentials are gobble's.** The phone's provider sign-in writes gobble's store through gobble's own CLI, the key
  on standard input, never in a command line or a file this daemon writes. `gobble auth login <upstream>` on the host
  works too, and the phone sees the result. The phone's device sign-in shows the code gobble prints and ends when
  gobble has stored the sign-in, or with gobble's reason. A session authenticates the first upstream with a usable
  credential and no reason, in gobble's order, unless `auth_method_id` pins one.
- **`bypass` mode** appears only when gobble's own `permissions.allowBypass` is set, and the phone confirms it before
  switching.
- **Version:** gobble 0.12.0 is the supported minimum. Another version starts, with a warning. An older gobble may
  not be read fully: before 0.7.0 it spells its error and retry kinds differently, so a rate-limit failure that names
  no limit scope shows only the error's text; before 0.4.0 it shows no compaction progress, because it reports
  compaction in a notification this daemon does not read. Before 0.7.0 gobble also prints its sign-in in a shape this
  daemon does not read, so the phone's device sign-in fails there.

### Grok's tool allow/deny lists were removed

`allowed_tools`, `disallowed_tools`, `allow_rules` and `deny_rules` passed
grok's `--tools`, `--disallowed-tools`, `--allow` and `--deny`. grok accepts
the flags and starts cleanly with them, but they have **no observable effect
on sessions driven over ACP** (`grok agent stdio`), which is how mcremote runs
grok. [0208 PLAN](../decisions/0208-PLAN-make-the-provider-layer-agent-neutral.md) P8 removed them, and a config that still sets one
fails to load and names it.

Measured by asking the agent to write a file in each configuration, on grok
**0.2.114** (2026-07-29) and again on **1.0.70** (2026-11-04):

| config | result on both |
|---|---|
| control, `always_approve: true` | writes the file |
| `disallowed_tools: [Write]` | writes the file |
| `allowed_tools: [Read]` | writes the file |
| `deny_rules: [Write]` (0.2.114 also `[Write(*)]`) | writes the file |
| `allow_rules: [Write]`, prompting (1.0.70) | still asks, as the control does |

On 0.2.114, repeated under a prompting mode (`permission_mode: default`), all
four configurations produced an identical permission request — the deny rules
did not short-circuit it. grok's own reference marks `--tools` and
`--disallowed-tools` as headless-only, which is consistent with this.

Use `permission_mode`, the per-session `auto` mode, or `sandbox` for policy
that binds remote sessions. The live test
`TestLiveGrokToolPolicyFlagsStillHaveNoEffect` passes each flag by hand and
fails if grok starts honouring one; the keys come back only then.

### Grok sandbox profiles

`providers.grok.sandbox` maps to grok's own `--sandbox <PROFILE>`, an OS-level
filesystem and network containment layer independent of the permission mode.
Built-in profiles: `off` (grok's default), `workspace`, `devbox`, `read-only`,
`strict`. Anything else is a custom profile name grok resolves from
`~/.grok/sandbox.toml` or `.grok/sandbox.toml`.

Leave it empty to inherit grok's own configuration. The daemon does not
enum-validate the value beyond documenting the built-ins — custom profiles are
a supported grok feature, and a hard-coded enum would break the day grok adds
one. An unknown name surfaces grok's own error:

```text
sandbox profile resolve failed: Custom sandbox profile 'x' not found.
Define it in ~/.grok/sandbox.toml or .grok/sandbox.toml
```

On Linux hosts where AppArmor restricts unprivileged user namespaces, a
containment profile may hit the same wall as the codex sandbox — see the
section below and [MADR 0048](../decisions/0048-MADR-codex-sandbox-namespace.md).

### Grok permission mode is pinned, not inherited

`providers.grok.permission_mode` defaults to **`default`** rather than empty.

Empty means "whatever this host's grok resolves to" — `~/.grok/config.toml`,
project config, or (since grok 0.2.102) **fleet-wide remote config when no
local setting exists**. The daemon cannot see any of those, yet it advertises
session modes and a `dangerous` flag as though it knows the session's approval
posture. On a host that resolves to something permissive, the phone shows a
mode chip for a policy nobody set and the agent never asks for anything.

Pinning `default` makes grok ask, which is what gives the mode chip, the
`dangerous` flag and the per-session `auto` mode (MADR 0049) their meaning.

**Upgrade note — this is a behaviour change.** Grok sessions on hosts that were
silently permissive will start prompting for approvals. To keep the previous
behaviour, choose one:

- `providers.grok.permission_mode: bypassPermissions` — process-wide, no prompts;
- switch the session to the **`auto`** mode from the app's mode menu — the
  supported per-session answer, gated behind a confirmation;
- `providers.grok.permission_mode: ""` — inherit grok's own config again, with
  the caveats above.

Background: [MADR 0050](../decisions/0050-MADR-grok-cli-surface-drift.md) D3.

### Codex engine transports and authority boundary

Codex defaults to a child app-server over stdio. Other modes are explicit:

```yaml
providers:
  codex:
    transport: stdio  # stdio | unix_ws | ws | managed_daemon_proxy
    listen_address: "" # ws only; optional 127.0.0.1:port
    ws_auth_mode: ""   # capability_token | signed_bearer; ws defaults securely
    reconnect_attempts: 3
```

`unix_ws` creates a private socket below the daemon runtime directory.
`ws` reserves and binds a loopback port, writes generated bearer material to a
daemon-owned `0600` file, waits for both `/readyz` and `/healthz`, then proves
application readiness with authenticated `initialize`. Wildcard and
non-loopback binds are rejected. The phone never receives the Codex endpoint
or credential: it remains on mcremote's authenticated WSS/TLS protocol, whose
typed operations do not accept raw Codex JSON-RPC frames.

`managed_daemon_proxy` is Unix-only and opt-in. mcremote accepts a lease only
from a single lifecycle JSON object with status `started` and matching process,
path, socket, CLI, managed-binary, and app-server identity. `alreadyRunning`
means another owner: mcremote does not attach, restart, proxy, or stop it. A
lost lease falls back to supervised stdio after connection-owned callbacks are
cancelled. Secret values are generated at runtime and cannot be supplied
inline in configuration.

### Codex sandbox: unprivileged user namespaces (Ubuntu 24.04+)

Codex runs every sandboxed shell command and `apply_patch` through
**bubblewrap**, which needs an unprivileged user namespace. On Ubuntu 24.04+
AppArmor restricts those by default, and the symptom is that the agent looks
healthy but cannot write:

```text
bwrap: No permissions to create a new namespace, likely because the kernel
does not allow non-privileged user namespaces.
```

The mode chip still says `default` or `auto`, the policy is correct on the
wire, and every edit fails. Only `danger-full-access` (no sandbox) works.

Check the host — and note that the obvious check is wrong:

```bash
unshare -Ur true    # fails ⇒ restricted. THIS is the discriminating check
bwrap --unshare-user --ro-bind / / true    # passes even when broken — do not use
```

`bwrap` ships its own AppArmor profiles so it never transitions into the
restrictive one; codex fails because it reaches bwrap through node, which does.
Confirm with `sudo dmesg | grep -i 'apparmor.*DENIED.*unprivileged_userns'`.

To fix:

```bash
sh scripts/bwrap-apparmor-fix.sh
# the daemon and its agent children inherit the old policy until restarted
systemctl --user restart mcremote
```

That sets `kernel.apparmor_restrict_unprivileged_userns=0` and persists it to
`/etc/sysctl.d/60-mcremote-userns.conf`. **It is a host-wide security
loosening** — it restores pre-24.04 behaviour where any unprivileged user can
create user namespaces — so decide deliberately on a shared machine. Undo:

```bash
sudo rm /etc/sysctl.d/60-mcremote-userns.conf
sudo sysctl -w kernel.apparmor_restrict_unprivileged_userns=1
```

Granting the capability back inside the AppArmor profile (a
`local/unprivileged_userns` override) does **not** work: the profile's
`audit deny capability,` wins, because in AppArmor deny always beats allow.
Background and the narrower per-binary-profile alternative:
[MADR 0048](../decisions/0048-MADR-codex-sandbox-namespace.md) §2.1.1–§2.1.2.

If you cannot change host policy, set `providers.codex.allow_full_access: true`
and use the `full-access` session mode — auto-approve with no sandbox, so only
on a machine where that is acceptable. For a daemon-side escape hatch when the
probe fails every time:

```yaml
providers:
  codex:
    allow_full_access: true
    sandbox_broken_policy: require_full_access  # or refuse to block create
```

Prefer fixing the host over permanent full-access on shared machines. The
daemon probes at engine start and emits a session notice under `warn` (default)
so the phone is not left with a silent write-failure loop.

### `listen.host: tailscale`

`listen.host` accepts the sentinel **`tailscale`**. At startup the daemon
replaces it with this host's Tailscale IPv4 (`tailscale ip -4`), so the listener
binds the mesh interface only and nothing else on the machine's networks can
reach 7531.

It **fails closed**: it never falls back to `0.0.0.0`. If the tailnet address
is not there yet (typical right after reboot, before `tailscaled` has one),
`serve` waits and binds as soon as `tailscale ip -4` succeeds. A cancelled
wait — Ctrl-C, SIGTERM — is the only way that path exits without an address.

`0.0.0.0` remains available as an explicit opt-in for serving clients that are
not on the tailnet; the daemon logs a warning when it is used. It is no longer
the default anywhere.

> **Note:** The shipped mesh configs (`configs/config.mesh-grok.yaml`,
> `config.prod.example.yaml`) and `scripts/start-mcremote-grok.sh` set
> `listen.host` / `--listen-host` to **`tailscale`**. Interactive `serve`
> without flags or a config file still defaults to `127.0.0.1`.
> `setup-service` does **not** bake listen flags into the unit unless you pass
> `--listen-host` / `--listen-port` — the unit then follows config.yaml.

## Environment variables

All use the `MCREMOTE_` prefix. Nested YAML keys use underscores.

| Variable | Maps to | Description |
|----------|---------|-------------|
| `MCREMOTE_CONFIG` | config file path | Explicit config YAML path |
| `MCREMOTE_LISTEN_HOST` | `listen.host` | Bind address; `tailscale` binds the tailnet IPv4 only |
| `MCREMOTE_LISTEN_PORT` | `listen.port` | Bind port (1–65535) |
| `MCREMOTE_LOG_LEVEL` | `log.level` | `debug` \| `info` \| `warn` \| `error` |
| `MCREMOTE_LOG_FORMAT` | `log.format` | `text` \| `json` |
| `MCREMOTE_DATA_DIR` | `data_dir` | Devices, pair codes, session meta |
| `MCREMOTE_DISPLAY_NAME` | `display_name` | Friendly host name shown on the phone's sessions screen (max 128 chars) |
| `MCREMOTE_AUTH_REQUIRE_DEVICE_TOKEN` | `auth.require_device_token` | Require device token on WebSocket |
| `MCREMOTE_AUTH_REQUIRE_CLIENT_KEY` | `auth.require_client_key` | Require enrolled TLS client key |
| `MCREMOTE_AUTH_ALLOWED_ORIGINS` | `auth.allowed_origins` | Comma-separated browser Origin allowlist |
| `MCREMOTE_TLS_ENABLED` | `tls.enabled` | Serve HTTPS/WSS (`true`/`false`) |
| `MCREMOTE_TLS_CERT_FILE` | `tls.cert_file` | Operator-managed certificate (with key file) |
| `MCREMOTE_TLS_KEY_FILE` | `tls.key_file` | Operator-managed private key (with cert file) |
| `MCREMOTE_TLS_MODE` | `tls.mode` | `letsencrypt` \| `selfsigned` \| `off` |
| `MCREMOTE_TLS_DOMAINS` | `tls.letsencrypt.domains` | Comma-separated DNS names to request |
| `MCREMOTE_TLS_EMAIL` | `tls.letsencrypt.email` | ACME account contact |
| `MCREMOTE_TLS_ACME_DIRECTORY_URL` | `tls.letsencrypt.directory_url` | ACME directory URL |
| `MCREMOTE_TLS_ACME_STAGING` | `tls.letsencrypt.staging` | Use the Let's Encrypt staging CA |
| `MCREMOTE_TLS_ACME_CACHE_DIR` | `tls.letsencrypt.cache_dir` | ACME storage dir |
| `MCREMOTE_TLS_ROUTE53_HOSTED_ZONE_ID` | `tls.letsencrypt.route53.hosted_zone_id` | Route 53 hosted zone ID |
| `MCREMOTE_TLS_ROUTE53_REGION` | `tls.letsencrypt.route53.region` | AWS region |
| `MCREMOTE_TLS_ROUTE53_PROFILE` | `tls.letsencrypt.route53.profile` | AWS shared-config profile |
| `MCREMOTE_TLS_LETSENCRYPT_ROUTE53_MAX_RETRIES` | `tls.letsencrypt.route53.max_retries` | AWS API attempts (`0` = the Route 53 provider's default of five). Unlike the three above, this key has **no** short `MCREMOTE_TLS_ROUTE53_*` alias — it is reachable only by its full path. The short spelling is silently ignored. |
| `MCREMOTE_PROVIDERS_GOBBLE_ENABLED` | `providers.gobble.enabled` | Enable the gobble provider (`true`/`false`) |
| `MCREMOTE_PROVIDERS_GOBBLE_BIN` | `providers.gobble.bin` | gobble executable path |
| `MCREMOTE_PROVIDERS_GOBBLE_ALWAYS_APPROVE` | `providers.gobble.always_approve` | Auto-approve gobble tool requests |
| `MCREMOTE_PROVIDERS_GOBBLE_DEFAULT_CWD` | `providers.gobble.default_cwd` | gobble fallback session CWD |
| `MCREMOTE_PROVIDERS_GOBBLE_MODEL` | `providers.gobble.model` | gobble model (`<upstream>/<model>`) |
| `MCREMOTE_PROVIDERS_GOBBLE_PERMISSION_TIMEOUT_SECONDS` | `providers.gobble.permission_timeout_seconds` | gobble permission timeout seconds: read as 0, with a warning, when set (0257 AR5) |
| `MCREMOTE_PROVIDERS_GOBBLE_PREWARM` | `providers.gobble.prewarm` | Keep a spare `gobble acp` ready |
| `MCREMOTE_PROVIDERS_GOBBLE_TURN_STALL_NOTICE_SECONDS` | `providers.gobble.turn_stall_notice_seconds` | gobble turn stall notice threshold |
| `MCREMOTE_PROVIDERS_GOBBLE_AUTH_METHOD_ID` | `providers.gobble.auth_method_id` | The upstream gobble's handshake authenticates |
| `MCREMOTE_PROVIDERS_GROK_ENABLED` | `providers.grok.enabled` | Enable Grok provider (`true`/`false`) |
| `MCREMOTE_PROVIDERS_GROK_BIN` | `providers.grok.bin` | Grok executable path |
| `MCREMOTE_PROVIDERS_GROK_ALWAYS_APPROVE` | `providers.grok.always_approve` | Auto-approve Grok tool requests |
| `MCREMOTE_PROVIDERS_GROK_DEFAULT_CWD` | `providers.grok.default_cwd` | Grok fallback session CWD |
| `MCREMOTE_PROVIDERS_GROK_MODEL` | `providers.grok.model` | Grok model override |
| `MCREMOTE_PROVIDERS_GROK_REASONING_EFFORT` | `providers.grok.reasoning_effort` | Grok reasoning effort level |
| `MCREMOTE_PROVIDERS_GROK_PERMISSION_MODE` | `providers.grok.permission_mode` | Grok permission mode (`default`, `acceptEdits`, `auto`, `dontAsk`, `bypassPermissions`, `plan`) |
| `MCREMOTE_PROVIDERS_GROK_NO_SUBAGENTS` | `providers.grok.no_subagents` | Disable subagent spawning (`true`/`false`) |
| `MCREMOTE_PROVIDERS_GROK_DISABLE_WEB_SEARCH` | `providers.grok.disable_web_search` | Disable built-in web search (`true`/`false`) |
| `MCREMOTE_PROVIDERS_GROK_PERMISSION_TIMEOUT_SECONDS` | `providers.grok.permission_timeout_seconds` | Grok permission decision timeout seconds |
| `MCREMOTE_PROVIDERS_GROK_PREWARM` | `providers.grok.prewarm` | Pre-warm Grok agent instance |
| `MCREMOTE_PROVIDERS_GROK_TURN_STALL_NOTICE_SECONDS` | `providers.grok.turn_stall_notice_seconds` | Grok turn stall notice threshold |
| `MCREMOTE_PROVIDERS_GROK_STREAM_COALESCE_MS` | `providers.grok.stream_coalesce_ms` | Grok stream coalescing window (ms) |
| `MCREMOTE_PROVIDERS_GROK_SANDBOX` | `providers.grok.sandbox` | Grok OS-level sandbox profile |
| `MCREMOTE_PROVIDERS_GROK_AUTH_METHOD_ID` | `providers.grok.auth_method_id` | Grok ACP auth method id |
| `MCREMOTE_PROVIDERS_OPENCODE_ENABLED` | `providers.opencode.enabled` | Enable OpenCode provider |
| `MCREMOTE_PROVIDERS_OPENCODE_BIN` | `providers.opencode.bin` | OpenCode executable path |
| `MCREMOTE_PROVIDERS_OPENCODE_ALWAYS_APPROVE` | `providers.opencode.always_approve` | Auto-approve OpenCode tool requests |
| `MCREMOTE_PROVIDERS_OPENCODE_MODEL` | `providers.opencode.model` | OpenCode model override |
| `MCREMOTE_PROVIDERS_OPENCODE_PERMISSION_TIMEOUT_SECONDS` | `providers.opencode.permission_timeout_seconds` | OpenCode permission timeout seconds |
| `MCREMOTE_PROVIDERS_OPENCODE_PREWARM` | `providers.opencode.prewarm` | Keep a spare `opencode acp` ready |
| `MCREMOTE_PROVIDERS_OPENCODE_TURN_STALL_NOTICE_SECONDS` | `providers.opencode.turn_stall_notice_seconds` | OpenCode turn stall notice threshold |
| `MCREMOTE_PROVIDERS_OPENCODE_AUTH_METHOD_ID` | `providers.opencode.auth_method_id` | OpenCode ACP auth method id |
| `MCREMOTE_PROVIDERS_OPENCODE_ALLOW_REMOTE_SHELL` | `providers.opencode.allow_remote_shell` | Permit remote command execution (default off) |
| `MCREMOTE_PROVIDERS_CODEX_ENABLED` | `providers.codex.enabled` | Enable Codex provider |
| `MCREMOTE_PROVIDERS_CODEX_BIN` | `providers.codex.bin` | Codex executable path |
| `MCREMOTE_PROVIDERS_CODEX_ALWAYS_APPROVE` | `providers.codex.always_approve` | Auto-approve Codex tool requests |
| `MCREMOTE_PROVIDERS_CODEX_MODEL` | `providers.codex.model` | Codex model override |
| `MCREMOTE_PROVIDERS_CODEX_PERMISSION_TIMEOUT_SECONDS` | `providers.codex.permission_timeout_seconds` | Codex permission timeout seconds |
| `MCREMOTE_PROVIDERS_CODEX_PREWARM` | `providers.codex.prewarm` | Pre-warm Codex app-server engine |
| `MCREMOTE_PROVIDERS_CODEX_TURN_STALL_NOTICE_SECONDS` | `providers.codex.turn_stall_notice_seconds` | Codex turn stall notice threshold |
| `MCREMOTE_PROVIDERS_CODEX_STREAM_COALESCE_MS` | `providers.codex.stream_coalesce_ms` | Codex stream coalescing window (ms) |
| `MCREMOTE_PROVIDERS_CODEX_APPROVAL_POLICY` | `providers.codex.approval_policy` | Codex approval policy (`untrusted`, `on-request`, `never`) |
| `MCREMOTE_PROVIDERS_CODEX_SANDBOX_MODE` | `providers.codex.sandbox_mode` | Codex sandbox mode (`read-only`, `workspace-write`, `danger-full-access`) |
| `MCREMOTE_PROVIDERS_CODEX_ALLOW_FULL_ACCESS` | `providers.codex.allow_full_access` | Advertise full-access session mode (`true`/`false`) |
| `MCREMOTE_PROVIDERS_KILO_ENABLED` | `providers.kilo.enabled` | Enable the Kilo provider (`true`/`false`) |
| `MCREMOTE_PROVIDERS_KILO_MODEL` | `providers.kilo.model` | Kilo model (`providerID/modelID`, first-slash split) |
| `MCREMOTE_PROVIDERS_KILO_SESSION_TREE` | `providers.kilo.session_tree` | Kilo session-tree demux (`true`/`false`) |
| `MCREMOTE_PROVIDERS_KILO_PURE` | `providers.kilo.pure` | Kilo `--pure` flag |
| `MCREMOTE_HEADSCALE_CONTROL_URL` | `headscale.control_url` | Headscale control URL |
| `MCREMOTE_LIMITS_MAX_WS_CLIENTS` | `limits.max_ws_clients` | Max simultaneous WebSocket connections |
| `MCREMOTE_LIMITS_MAX_LIVE_SESSIONS` | `limits.max_live_sessions` | Max concurrent provider sessions |
| `MCREMOTE_LIMITS_WS_READ_DEADLINE_SECONDS` | `limits.ws_read_deadline_seconds` | Authenticated WebSocket read deadline (seconds) |
| `MCREMOTE_LIMITS_WS_RESUME_WINDOW_SECONDS` | `limits.ws_resume_window_seconds` | v2 resume-token validity (seconds) |
| `MCREMOTE_LIMITS_TCP_KEEPALIVE_DISABLE` | `limits.tcp_keepalive.disable` | Turn kernel TCP keepalive probes off (`true`/`false`) |
| `MCREMOTE_LIMITS_TCP_KEEPALIVE_IDLE_SECONDS` | `limits.tcp_keepalive.idle_seconds` | Idle time before the first probe |
| `MCREMOTE_LIMITS_TCP_KEEPALIVE_INTERVAL_SECONDS` | `limits.tcp_keepalive.interval_seconds` | Interval between probes |
| `MCREMOTE_LIMITS_TCP_KEEPALIVE_COUNT` | `limits.tcp_keepalive.count` | Failed probes before the OS closes the connection |
| `MCREMOTE_PAIR_ADVERTISE_HOST` | `pair.advertise_host` | Host (or host:port) advertised in the pair QR/code, overriding auto-detection. Ignored in `letsencrypt` mode, where the primary ACME domain is used |
| `MCREMOTE_PAIR_HOST` | `pair.advertise_host` | Legacy alias for `MCREMOTE_PAIR_ADVERTISE_HOST` (same key) |
| `MCREMOTE_RELAY_URL` | `relay.url` | mcrelay base URL (`wss://…`) |
| `MCREMOTE_RELAY_HOST_ID` | `relay.host_id` | Public host registration id |
| `MCREMOTE_RELAY_SECRET` | `relay.secret` | Registration secret (min 16 chars) |
| `MCREMOTE_RELAY_INSECURE_SKIP_VERIFY` | `relay.insecure_skip_verify` | Skip relay TLS verify (dev only) |
| `MCREMOTE_RELAY_MAX_FRAME_BYTES` | `relay.max_frame_bytes` | Bridge frame cap; 0 = 10 MiB |
| `MCREMOTE_RECEIPTS_ENABLED` | `receipts.enabled` | Enable signed receipts for permission decisions (`true`/`false`) |
| `MCREMOTE_RECEIPTS_ALLOW_PATTERNS` | `receipts.allow_patterns` | Comma-separated glob patterns; a match triggers a receipt |
| `MCREMOTE_RECEIPTS_DENY_PATTERNS` | `receipts.deny_patterns` | Comma-separated glob patterns; a match wins over `allow_patterns` |
| `MCREMOTE_RECEIPTS_HANDOFFS` | `receipts.handoffs` | Sign a receipt for each session handoff when receipts are enabled (`true`/`false`) |

AWS credentials for the DNS-01 solver are **not** mcremote settings: the
`route53` provider reads the standard chain (`AWS_ACCESS_KEY_ID` /
`AWS_SECRET_ACCESS_KEY` / `AWS_SESSION_TOKEN`, `AWS_PROFILE`, or an instance
role). See [iam-route53-acme.md](iam-route53-acme.md) for the IAM policy.

Viper also accepts automatic env for other keys using `MCREMOTE_` + uppercased path with `_` (e.g. `MCREMOTE_PROVIDERS_GROK_BIN`, `MCREMOTE_PROVIDERS_GROK_PREWARM`, `MCREMOTE_AUTH_ALLOWED_ORIGINS`).
Prefer the explicit table above for production.

### Examples

```bash
export MCREMOTE_LISTEN_HOST=tailscale   # or an explicit address; 0.0.0.0 opts out of tailnet-only
export MCREMOTE_LISTEN_PORT=7531
export MCREMOTE_LOG_LEVEL=debug
export MCREMOTE_LOG_FORMAT=json
export MCREMOTE_DATA_DIR=/var/lib/mcremote
export MCREMOTE_CONFIG=/etc/mcremote/config.yaml
export MCREMOTE_PAIR_ADVERTISE_HOST=100.x.y.z:7531   # pair QR host; selfsigned mode (== config pair.advertise_host)

# Let's Encrypt (DNS-01 via Route 53)
export MCREMOTE_TLS_DOMAINS=devbox.ts.example.com
export MCREMOTE_TLS_EMAIL=ops@example.com
export MCREMOTE_TLS_ROUTE53_HOSTED_ZONE_ID=Z0123456789ABCDEFGHIJ
export MCREMOTE_TLS_ROUTE53_REGION=us-east-1
export MCREMOTE_TLS_ACME_STAGING=true      # drop once staging succeeds
```

## TLS modes

| `tls.mode` | Certificate | Phone trust | When |
|------------|-------------|-------------|------|
| `letsencrypt` | ACME DNS-01 via Route 53, auto-renewed by certmagic | Platform chain validation **or** recovery pin (`fp=` + `mode=letsencrypt`). The pin is the self-signed fallback leaf, not the ACME leaf — see [protocol-v1.md](protocol-v1.md) | Default once a domain + email are configured |
| `selfsigned` | Long-lived leaf in `<data_dir>/tls.{crt,key}` | SHA-256 fingerprint **only** (`fp=` + `mode=selfsigned`) | Mesh IPs with no public DNS; also the automatic fallback if ACME fails |
| `off` | none | n/a — plaintext `ws://` (`mode=off`, no `fp`) | Only behind another TLS terminator |

Only DNS-01 is implemented for mcremote. Daemon nodes are often mesh-only and
their MagicDNS names are not in public DNS, so an ACME validator cannot reach
them for HTTP-01 or TLS-ALPN-01. IAM / zone setup:
[iam-route53-acme.md](iam-route53-acme.md). Wire trust rules:
[protocol-v1.md](protocol-v1.md) (transport security). Product overview:
[README.md](../../README.md#tls).

## CLI flags

Long options always use **two dashes** (`--flag`). Help is `--help` or `-h`. Version is `--version` or `mcremote version`.

### Global (all commands)

| Flag | Env / config | Description |
|------|----------------|-------------|
| `--config` | `MCREMOTE_CONFIG` | Config file path |
| `--log-level` | `MCREMOTE_LOG_LEVEL` | Log level |
| `--log-format` | `MCREMOTE_LOG_FORMAT` | Log format |
| `--help` / `-h` | | Help |
| `--version` | | Version (root) |
| `--setup-service` | | Root alias: install + enable + start user systemd unit |

### `mcremote serve`

| Flag | Description |
|------|-------------|
| `--listen-host` | Override `listen.host` |
| `--listen-port` | Override `listen.port` |
| `--data-dir` | Override `data_dir` |
| `--tls` | Legacy on/off switch; `--tls=false` == `--tls-mode off` |
| `--tls-mode` | `letsencrypt` \| `selfsigned` \| `off` |
| `--tls-domain` | DNS name to request (repeatable / comma-separated); first is advertised to phones |
| `--tls-email` | ACME account email |
| `--tls-acme-directory` | ACME directory URL |
| `--tls-acme-staging` | Use the Let's Encrypt staging CA |
| `--tls-route53-zone-id` | Route 53 hosted zone ID |
| `--tls-route53-region` | AWS region |
| `--tls-route53-profile` | AWS shared-config profile |
| `--relay-url` | mcrelay base URL (`wss://…`); env `MCREMOTE_RELAY_URL` |
| `--relay-host-id` | Public host id for registration; env `MCREMOTE_RELAY_HOST_ID` |
| `--relay-secret` | Registration secret (min 16); env `MCREMOTE_RELAY_SECRET` |

When `relay.url` is set, `mcremote pair` adds `relay=` and `hid=` to the pair URI
(secret is never on the QR). See [0015](../decisions/0015-MADR-mcrelay-transport-security.md).

### `mcremote engines`

| Flag | Description |
|------|-------------|
| `--reap` | Stop every engine whose owning daemon is gone |

### `mcremote receipts list` / `receipts verify` / `receipts show`

Inspect and verify signed permission-decision receipts (MADR 0077, opt-in —
see [docs/guides/receipts.md](receipts.md)).

| Flag | Description |
|------|-------------|
| `--data-dir` | Data directory (overrides config) — where `receipts/<device_id>.jsonl` and `devices.json` live |
| `--device` | Device id: optional filter on `list`; **required** on `verify` and `show` |
| `--permission` | Permission id or handoff nonce (`show` only, required): which decision to decode |

`verify` exits non-zero on a broken chain (reporting the exact 1-indexed
line), so it is safe to use in an audit script. Both `verify` and `show`
resolve the daemon's own signing key the same way `mcremote pair` resolves
the advertised fingerprint (`EnsureCerts` on the resolved data dir), so
`receipt-unavailable` markers verify against the real key that produced them.
The device's key comes from its live `devices.json` record, falling back to
the key archived beside the chain (`receipts/<device_id>.spki`) — so a
**revoked** device's chain still verifies (see
[docs/guides/receipts.md](receipts.md#revoked-devices)).

### `mcremote pair` / `pair code` / `pair create`

| Flag | Description |
|------|-------------|
| `--name` | Device label (default `device`) |
| `--qr` | Print terminal QR (default on TTY) |
| `--host` | Advertise host:port in QR/URI. Overrides `pair.advertise_host` for this run. Default: the primary ACME domain in `letsencrypt` mode; else `pair.advertise_host`; else the bind address (the Tailscale IPv4 only when `listen.host` is empty, `tailscale` or a wildcard) |
| `--ttl` | Pair **code** lifetime (default `5m`; `pair code` / bare `pair` only) |
| `--copy` | Copy the pair URI to the clipboard through the terminal (OSC 52, or `tmux load-buffer -w` inside tmux); needs a terminal (`pair code` / bare `pair` only) |
| `--data-dir` | Data directory for devices / pair codes |

### `mcremote pair list` / `pair revoke`

| Flag | Description |
|------|-------------|
| `--data-dir` | Data directory |

`pair revoke` takes one positional argument: device id or name.

### `mcremote pair prune`

| Flag | Description |
|------|-------------|
| `--keyless` | Prune devices with no enrolled client key |
| `--stale` | Prune devices unused for at least this duration (e.g. `2160h` for 90d) |
| `--data-dir` | Data directory |

At least one of `--keyless` or `--stale` is required.

### `mcremote setup-service` / `mcremote --setup-service`

| Platform | Definition | Enable / start | Linger |
|----------|------------|----------------|--------|
| Linux, systemd | `~/.config/systemd/user/mcremote.service` from `internal/cli/service/mcremote.user.service.tmpl` | `systemctl --user` | `loginctl enable-linger` (default) |
| Linux, runit | `$XDG_DATA_HOME/runit/service/mcremote/run` | no `down` file; `sv restart` through your `runsvdir`, or one started for this session | **None** (see below) |
| Linux, s6 | `$XDG_DATA_HOME/s6/service/mcremote/run` | no `down` file; `s6-svc -r` through your `s6-svscan`, or one started for this session | **None** (see below) |
| Linux, OpenRC 0.60+ | `$XDG_CONFIG_HOME/rc/init.d/mcremote` (`openrc-run` script) | `rc-update --user add mcremote default`; `rc-service --user mcremote restart` | **None** (see below) |
| macOS | `~/Library/LaunchAgents/com.magiccliremote.mcremote.plist` (LaunchAgent) | `launchctl` `gui/$UID` | **None** (session-bound; no sudo) |
| Windows | Task Scheduler task `mcremote` (at logon, no elevation) | `schtasks` | **None** (see [ops-windows-install.md](ops-windows-install.md)) |

Examples: `deploy/systemd/mcremote.user.service`, `deploy/systemd/mcremote.service`,
`deploy/launchd/com.magiccliremote.mcremote.plist`. See MADR/PLAN 0058.

**Which service manager.** On Linux, `setup-service` detects the service manager in this order:
a present `systemctl` decides alone, then runit, s6 and OpenRC
([`0054-MADR-standardize-self-update-on-go-selfupdate-lib.md`](../decisions/0054-MADR-standardize-self-update-on-go-selfupdate-lib.md), PLAN S5a). It records the one it
used in `service-backend` in the state directory, beside `service-unit`. `--refresh`, `--remove`,
`update` and `doctor` follow that record. An install made before the record existed follows what is
detected, or the OS default.

**runit and s6.** The definition is a `run` script carrying the same environment, working
directory and `serve` arguments as the systemd unit. If a `runsvdir` or `s6-svscan` of yours
already watches the service directory, the service is restarted through it. Otherwise
`setup-service` starts one, detached from the terminal, and the result says `At boot: NOT
configured`: nothing starts that supervisor again after a reboot. Running `setup-service` again
starts it. `--no-enable` writes a `down` file, so the supervisor leaves the service stopped.

**OpenRC.** User services need OpenRC 0.60 or later. If your OpenRC user session is not running,
`setup-service` starts it, and the result says that it starts at boot only if `pam_openrc` starts
user sessions at login. Unless `--no-enable`, the service is added to the user `default` runlevel.

**Hosts with nothing to supervise.** On `systemd-broken` (`systemctl` present, user manager
unreachable), on `openrc-system` (OpenRC older than 0.60) and on `none`, `setup-service` writes
nothing and exits 0. It prints:

- `service:  not configured (no supported service manager detected: <kind>)`;
- how to run the daemon yourself, in the foreground or with `nohup`;
- the likely cause: entering the session with `su`, a PID 1 that is not systemd, WSL2 without
  `systemd=true`, or WSL1;
- on `openrc-system`, the root steps for a system service: an `/etc/init.d/<name>` script that
  runs the daemon as you, then `rc-update add` and `rc-service start`.

`--print-only` still prints the systemd unit there.

**The verified start** (PLAN S5c; MADR 0207 D4). A start command that returns 0 means the start
was accepted, not that the daemon stayed up. `setup-service` starts the service through the same
backend `update` uses, and confirms the start the same way:

- A new instance of the daemon must stay up for 10 seconds.
- Then the daemon's own health check must answer: `mcremote`'s admin socket, or `mcrelay`'s
  `/healthz`.

It waits up to 60 seconds, 75 on runit, s6 and OpenRC, or `MCREMOTE_SVC_WAIT_SECS` seconds when set.
Then it reports one of three outcomes:

| Output | Meaning | Exit |
|--------|---------|------|
| `Running:           yes, confirmed after the start` | Confirmed running | 0 |
| `Running:           not yet confirmed — still starting when the wait ended`, and a `warning:` | Still coming up when the wait ended. Check it with the printed status command | 0 |
| `<name> is not running after setup: <why>. The definition is installed; see why with:`, then the command | Confirmed not running: failed, never seen up, or restarting over and over | non-zero |

- **A restart.** On systemd, launchd, runit, s6 and OpenRC, a service that is running is stopped,
  then started. Only an instance other than the one stopped counts, so the old daemon, still
  draining, is not taken for the new one. On Windows a running task is stopped first only with
  `--force`.
- **Not running** is what the service manager reports as failed, or a daemon that exits or
  restarts while it is watched: OpenRC's `crashed`, or runit or s6 reporting it down while
  wanting it up. For systemd the failure also prints the journal's last lines.
- **Still starting** includes a daemon that is up but whose health check has not answered when the
  wait ends.
- **From inside the service**, such as from an agent in a phone session, `setup-service` refuses
  to stop it, and so does `--remove`. Run it from a shell.
- `--no-start` skips the wait. `MCREMOTE_SVC_WAIT_SECS` must be a whole number of seconds above
  10, above 45 on runit, and for `mcremote` on Windows above its 30-second drain. Any other value
  is refused before anything is written.

**The installer's options as environment variables** (PLAN S5d). The release installer passes
its environment to `setup-service --from-installer`, so a variable set on the installer's command
line, such as `curl … | MCREMOTE_WITH_RELAY_SERVICE=1 sh`, reaches it:

| Variable | Effect | Read by |
|----------|--------|---------|
| `MCREMOTE_NO_LINGER` | Same as `--no-linger` | `mcremote` and `mcrelay` |
| `MCREMOTE_FORCE_SERVICE` | Same as `--force` | `mcremote` and `mcrelay` |
| `MCREMOTE_WITH_RELAY_SERVICE` | Once `mcremote`'s service is set up, set up `mcrelay` from the same folder as `--binary` | `mcremote` |
| `MCREMOTE_SVC_WAIT_SECS` | Seconds the verified start waits at most (default `60`; `75` on runit, s6 and OpenRC) | `mcremote` and `mcrelay` |

- `1` turns an option on, and unset or `0` leaves it off. Any other value, empty included, is
  refused with an error naming the variable, before anything is written. A flag also turns its
  option on.
- With `MCREMOTE_WITH_RELAY_SERVICE=1`, a missing `mcrelay` beside `mcremote` fails the command.
  If `mcrelay` does not start, `mcremote` is left set up and running, and the command says so and
  exits non-zero. On a host with nothing to supervise, neither is set up.
- `--print-only` reads none of the first three.

**Uninstall** (PLAN S5e). `setup-service --uninstall` removes the background services before the
binaries go. It looks for `mcremote` and `mcrelay`, under the recorded name and the product name,
on every service manager of the OS.

- A definition whose program is in the same folder as the binary running the command is stopped,
  disabled and deleted, and its records are forgotten. It prints `removed: <product> <kind>
  service <path>`.
- Any other definition is left in place and reported: `left: … — runs <program>, not a program
  from <folder>`.
- One it could not remove is reported as `failed: …`, and the command exits non-zero. With nothing
  found it prints so and exits 0.
- Configuration and data stay. Remove the binaries with the installer's `--uninstall`.
- `--uninstall` cannot be combined with `--refresh` or `--remove`.
- **With `--from-installer`** it is the release installer's `before_uninstall` hook, which runs
  before the installer deletes each binary. It looks only at its own product's definitions, so
  removing only `mcrelay` leaves `mcremote`'s service. A failure makes the installer delete
  nothing ([0054-MADR-standardize-self-update-on-go-selfupdate-lib.md](../decisions/0054-MADR-standardize-self-update-on-go-selfupdate-lib.md),
  amendment S9).

| Flag | Default | Description |
|------|---------|-------------|
| `--setup-service` | false | Root flag alias for this command |
| `--unit-name` | `mcremote` (setup); the recorded name (`--refresh`, `--remove`) | Linux unit name, runit or s6 service directory, or OpenRC script name; macOS maps to `com.magiccliremote.<name>` Label. Setup records the name it used, so later commands find a custom-named service without the flag (MADR 0201 D30). Refused on Windows |
| `--binary` | `~/.local/bin/mcremote` if present, else this executable | Serve path only (never copies the binary; use `make install`) |
| `--service-config` | | Config path embedded in service (else `--config`) |
| `--data-dir` | | Passed to `serve` |
| `--listen-host` | *(empty — follow config)* | Baked into the service only when set; `"tailscale"` binds the tailnet IPv4 only |
| `--listen-port` | `0` (follow config) | Baked into the service only when non-zero |
| `--working-directory` | `$HOME` | Working directory |
| `--env` | | Extra `KEY=VALUE` (repeatable) |
| `--print-only` | false | Print unit/plist to stdout only |
| `--force` | false | Overwrite existing definition. Also `MCREMOTE_FORCE_SERVICE=1` |
| `--no-enable` | false | Skip enable (runit and s6: write a `down` file) |
| `--no-start` | false | Skip start/restart, and the verified start |
| `--no-linger` | false | Linux: skip linger. macOS: no effect. Also `MCREMOTE_NO_LINGER=1` |
| `--remove` | false | Stop, disable, and delete the service definition |
| `--refresh` | false | Re-render the installed definition from this binary's template, keeping the options baked into it. Rewrites only a definition this binary wrote. `update` runs it after a swap. On Windows it also moves an install out of the per-product folders ([ops-windows-install.md](ops-windows-install.md)) |
| `--json` | false | With `--refresh`, print the result as one JSON object |
| `--uninstall` | false | Remove every `mcremote` and `mcrelay` service definition that runs a program from this binary's folder, on every service manager; report the rest. Cannot be combined with `--refresh` or `--remove` |
| `--from-installer` | false | What the release installer runs after every install. No service: a first install, as plain `setup-service`. A definition this binary's folder owns: refresh it, keeping its options, then restart it if running, or start it if stopped and enabled, with the verified start. A definition another folder's binary runs: report it and leave it, exit 0. On Windows a task in the per-product folders is moved. `MCREMOTE_FORCE_SERVICE=1` makes an owned definition a `--force` setup. Afterwards it prints the AppArmor notice on a Linux host that restricts unprivileged user namespaces, and the Full Disk Access note on macOS. With `--uninstall`: what the installer runs before it deletes this binary, removing only `mcremote`'s own definitions. Cannot be combined with `--refresh`, `--remove` or `--print-only` |

### `mcremote update` / `mcrelay update` (MADR 0065 and 0103, superseded by MADR 0005, and 0054)

User-initiated upgrade from GitHub Releases. The update is
[go-selfupdate-lib](https://github.com/maccavelli/go-selfupdate-lib)'s, bound here by
`internal/updateclient`.

- **Release.** The update discovers the release, selects the exact `<product>-<goos>-<goarch>`
  asset and `SHA256SUMS`, and verifies the GitHub asset digest and the checksum entry. Only the
  selected binary and `SHA256SUMS` are checked, so an unrelated asset never blocks an update. The
  embedded release spec, `internal/updateclient/selfupdate-release.json`, names the products,
  platforms and extras.
- **Install.** It stages the binary in the target directory and replaces it, keeping a backup,
  and rolls back on failure.
- **The service.** It recycles a user service only when **this** product has one installed.
  - A running service is restarted.
  - A stopped service is started again only when it is enabled. A service the operator disabled
    stays stopped.
  - With no service, the update replaces the binary alone.
  - The service manager is the one `setup-service` recorded, so a runit, s6 or OpenRC user service
    is restarted too, and its start is confirmed with `setup-service`'s verified start (PLAN S5f).
    A runit or s6 service with a `down` file, or an OpenRC service outside the `default`
    runlevel, counts as disabled, so a stopped one stays stopped.
- **Failure.** A definition reconcile, start, or health-check failure is fatal and rolls the
  binary and the definition back together.

Versions are strict `vMAJOR.MINOR.PATCH` tags. The running binary's version comes from its build
identity, the first line of `version`: only a tagged release build counts as a release. A local
build is replaced only with `--force`.

**Streams.** Progress, prompts and the outcome go to stderr, and stdout is empty unless `--json`
is given.

- **The outcome** is one line, such as `mcremote: update available: v0.17.0 -> v0.17.1`,
  `mcremote: up to date (v0.17.1)` or `mcremote: updated v0.17.0 -> v0.17.1`.
- **A failure** is one line, `update failed: <message>`.
- **`--json`** writes JSON Lines to stdout: the progress events, then one result object, `"kind":
  "result"`, which carries `exit_code` and is schema version 4.

**Exit status.** `0` means up to date, declined or installed. `10` means `--check` found an
update. `1` means any error, including a usage error.

| Flag | Description |
|------|-------------|
| `--check` | Report whether an update is available, and install nothing. Contradicts `--yes`, `--force` and `--dry-run` |
| `--yes`, `-y` | Install without asking. Without it, the update asks on a terminal, and refuses where there is none ("pass --yes …"). An input that ends before an answer declines |
| `--force` | Replace a local build, or reinstall the same version. It never bypasses version, asset, size, integrity, target, or health rules |
| `--dry-run` | Download and verify the release, and install nothing |
| `--json` | Write JSON Lines to stdout, and everything else to stderr |
| `--version vX.Y.Z` | Install exactly that release. A lower tag is reported as an explicit rollback before confirmation |
| `--channel NAME` | Follow a prerelease channel. No channel is offered, so it is refused: `channel "NAME" is not offered by the version policy` |

**After the update** the update can leave two kinds of file, and can end with a warning:

- **The journal.** Before it replaces the binary, the update writes a journal,
  `.<binary>.selfupdate.pending`, beside it. It removes the journal once the replacement is
  committed or rolled back.
- **Kept backups.** If an update is interrupted between those two points, its backup is kept as
  `.<binary>.selfupdate-kept-<n>`, and not removed.
- **Warnings.** An error after the update has done its work does not fail it. It is printed as
  `warning: <text>`, and the update still exits 0. Under `--json` it is in the result object.

Optional env: `GH_TOKEN` or `GITHUB_TOKEN` (API rate limits, sent only to the
GitHub API origin), `MC_CODESIGN_IDENTITY` (macOS re-sign after verification so
TCC/FDA grants survive — see [ops-macos-tcc.md](ops-macos-tcc.md); the installed
digest then intentionally differs from the release digest).

### Unit file options (embedded user template)

| Directive | Value / notes |
|-----------|----------------|
| `Type` | `notify`: the daemon sends `READY=1` once its listener is open, so `systemctl --user start` returns, and the unit is active, only when it serves. `mcrelay`'s unit stays `simple` |
| `TimeoutStartSec` | `240`: longer than the three-minute bound on a first Let's Encrypt issuance, which runs before the listener opens |
| `WorkingDirectory` | installer's home (override with `--working-directory`) |
| `ExecStart` | `<binary> serve` plus optional `--config`, `--data-dir`, `--listen-host`, `--listen-port`, `--log-level`, `--log-format` |
| `Restart` | `always` (not `on-failure`) |
| `RestartSec` | `5` |
| `StartLimitIntervalSec` / `StartLimitBurst` | `300` / `30` (survives a tailscaled boot race even with a fail-fast binary) |
| `TimeoutStopSec` | `45` |
| `KillMode` / `KillSignal` | `control-group` / `SIGTERM` |
| `Environment` | `HOME`, `USER`, `LOGNAME`, `PATH`, `XDG_*` (+ optional `--env` extras) |
| Hardening | On by default (`=true` / `native`): `NoNewPrivileges`, `PrivateTmp`, `RestrictSUIDSGID`, `LockPersonality`, `RestrictRealtime`, `ProtectKernelTunables`, `ProtectControlGroups`, `SystemCallArchitectures=native`. Disable in a drop-in. Also `LimitNOFILE=65536` |
| `WantedBy` | `default.target` |

## Examples

- Dev: [configs/config.example.yaml](../../configs/config.example.yaml)
- Prod-oriented: [configs/config.prod.example.yaml](../../configs/config.prod.example.yaml)
- Mesh + Grok: [configs/config.mesh-grok.yaml](../../configs/config.mesh-grok.yaml)

## OpenCode remote shell control (MADR 0112 A9)

`allow_remote_shell` is **off by default**, and cannot be turned on from the
phone. [MADR 0214](../decisions/0214-MADR-run-opencode-v2-over-acp-with-a-lease-bound-http-control-plane.md) D11 keeps it for v2, through the control plane.

| | `allow_remote_shell` |
|---|---|
| Permits | Running one command in the session's working directory, on an idle session |
| Risk | **Remote command execution on this host.** OpenCode's shell endpoint bypasses the model's tool-permission checks |
| Phone confirmation | Shows the exact command **non-editable**; needs a second deliberate tap |
| Limits | Command ≤8,192 bytes, UTF-8, NUL-free; 30-minute deadline |
| Retries | **Never** — a timed-out command may still be running |
| Error codes | `shell_disabled`, `invalid_command`, `turn_busy`, `session_shell_failed` |

OpenCode 1.x also had `allow_remote_share`, for share links. v2 has no share
API, so the setting went with the 1.x dialect (MADR 0214 D4, D11), and a
config that still sets it fails to load.

A shell timeout **cannot roll back what the command already did**, and cannot
guarantee its descendants stopped. Residual host effects are disclosed, not
contained. There is no terminal, stdin, PTY, environment editor, command
history, or background-job control, and none is planned on this surface.

### What remains engine-owned

mcremote **reads** skill and MCP state and never writes it. OpenCode v2 has
no route for LSP or formatter state, so neither is read (MADR 0214 D10). There
is no daemon skill-write API, no raw Markdown editor, and no MCP
add/connect/disconnect/OAuth path under any configuration. Skill authoring is
agent-mediated: the phone composes an ordinary prompt, and OpenCode's own write
and permission rules decide what happens. OpenCode v2 does not yet offer
`session.refresh_skills`; that has a record of its own, proposed.
