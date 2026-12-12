MODULE  := github.com/maccavelli/magic-cli-remote
# Version stamping (MADR 0005, 0054 S2).
#   Every build stamps go-selfupdate-lib's buildinfo variables, and each
#   product reports buildinfo.Identity(). A release is an immutable strict
#   tag: the tag build passes it, with its v, as VERSION= and stamps
#   BUILD_KIND=release, exactly the -X pair buildinfo.LDFlags renders. There is
#   no BASE.N build serial and no build/<BASE>.N ledger tag any more — a
#   rebuilt fix gets a new patch tag. A local build stamps <base>.g<commit>
#   and BUILD_KIND=local, which the updater refuses to replace without --force.
# Override: make build VERSION=v1.2.3 BUILD_KIND=release
BASE_VERSION ?= $(shell git tag -l --sort=v:refname 'v*.*.*' 2>/dev/null | grep -E '^v[0-9]+\.[0-9]+\.[0-9]+$$' | tail -1 | sed 's/^v//' || echo 0.0.0)
# -dirty marks binaries built from a modified tree (tracked changes, same rule
# as `git describe --dirty`) — otherwise a dirty build is indistinguishable
# from a clean build of HEAD when debugging from the version string.
COMMIT  ?= $(shell git rev-parse --short HEAD 2>/dev/null || echo none)$(shell git diff-index --quiet HEAD -- 2>/dev/null || echo -dirty)
# No build date is stamped. buildinfo reports the commit and its time from the
# binary's own VCS build settings (vcs.revision, vcs.time), so the same source
# still builds byte-identically every time (MADR 0060 D3): a wall-clock stamp
# made every build unique, which churns the binary's code identity, and on
# macOS re-prompts firewall and TCC decisions keyed to the old CDHash.

# buildinfo's package, whose version and kind every build stamps (MADR 0054 S2).
BUILDINFO := github.com/maccavelli/go-selfupdate-lib/buildinfo

# Release-grade build settings — shared by build, build-remote, build-relay so
# every mcremote/mcrelay artifact is identical in flags for a given GOOS.
#   CGO_ENABLED=0        → pure-Go binary (no cgo). On Linux this is fully
#                          static with netgo,osusergo. On Darwin, CGO=0 still
#                          uses the native DNS resolver and Directory Services
#                          user lookup via pure-Go syscalls (MADR 0059 D9) —
#                          do NOT force netgo/osusergo on Darwin.
#   -tags (Linux only)   → netgo,osusergo pin pure-Go DNS and passwd user
#                          lookup for static Linux deployment.
#   -trimpath            → strip absolute build paths → reproducible builds.
#   -ldflags -s -w       → drop the symbol table and DWARF debug info (smaller
#                          binary; panics still carry full stack traces).
# Shipped binaries are pure-Go and this is not overridable: the release
# targets refuse a non-zero value (see check-cgo-off). For a cgo build use
# `make debug`, which is never published (MADR 0116 D21).
CGO_ENABLED   ?= 0
# Tags are computed after GOOS is known (see below).
GO_LDFLAGS    := -s -w

# LOCAL_VERSION is the version of a build that is not a published release.
# buildinfo reports it verbatim, as a local build: only BUILD_KIND=release on a
# vMAJOR.MINOR.PATCH tag makes a release, since a bool cannot be set with the
# linker's -X flag.
LOCAL_VERSION := $(BASE_VERSION).g$(COMMIT)
BUILD_KIND ?= local

# True when the user passed VERSION=... on the command line.
VERSION_FROM_CLI := $(filter command line,$(origin VERSION))

# Host OS/arch → GOOS/GOARCH and user bin dir (override with GOOS=, GOARCH=, USER_BIN_DIR=).
UNAME_S := $(shell uname -s 2>/dev/null || echo unknown)
UNAME_M := $(shell uname -m 2>/dev/null || echo unknown)

# HOST_GOOS/HOST_GOARCH record what THIS machine can execute. They are set
# unconditionally (:=), unlike GOOS/GOARCH which are ?= defaults the caller may
# override to cross-compile. `install` compares the two and refuses to write a
# binary the host cannot run (MADR 0060 D8).
ifeq ($(UNAME_S),Linux)
  HOST_GOOS := linux
  GOOS   ?= linux
  # XDG user executables: ~/.local/bin
  USER_BIN_DIR ?= $(HOME)/.local/bin
else ifeq ($(UNAME_S),Darwin)
  HOST_GOOS := darwin
  GOOS   ?= darwin
  # Match Linux/XDG and setup-service default (~/.local/bin/mcremote).
  USER_BIN_DIR ?= $(HOME)/.local/bin
else ifneq (,$(findstring MINGW,$(UNAME_S)))
  HOST_GOOS := windows
  GOOS   ?= windows
  USER_BIN_DIR ?= $(HOME)/.local/bin
else ifneq (,$(findstring MSYS,$(UNAME_S)))
  HOST_GOOS := windows
  GOOS   ?= windows
  USER_BIN_DIR ?= $(HOME)/.local/bin
else ifneq (,$(findstring CYGWIN,$(UNAME_S)))
  HOST_GOOS := windows
  GOOS   ?= windows
  USER_BIN_DIR ?= $(HOME)/.local/bin
else
  HOST_GOOS := $(shell go env GOOS 2>/dev/null || echo linux)
  GOOS   ?= $(shell go env GOOS 2>/dev/null || echo linux)
  USER_BIN_DIR ?= $(HOME)/.local/bin
endif

# Platform-specific build tags (after GOOS is resolved; may be overridden by
# the environment when cross-compiling: make build GOOS=darwin GOARCH=arm64).
ifeq ($(GOOS),darwin)
  GO_TAGS :=
  GO_BUILDFLAGS := -trimpath
else ifeq ($(GOOS),linux)
  GO_TAGS := netgo,osusergo
  GO_BUILDFLAGS := -trimpath -tags $(GO_TAGS)
else ifeq ($(GOOS),windows)
  # No netgo/osusergo (MADR 0116 D2). osusergo is inert on Windows — os/user
  # has always been cgo-free there. netgo is NOT inert: it forces the pure-Go
  # resolver, overriding net/conf.go's goosPrefersCgo(), which names windows
  # explicitly. The pure-Go path reads DNS servers only from up-and-gatewayed
  # adapters (net/dnsconfig_windows.go) and honours no search list or NRPT
  # policy, so a VPN or virtual adapter's resolver is silently dropped.
  GO_TAGS :=
  GO_BUILDFLAGS := -trimpath
else
  # Other targets: explicit pure-Go net/user when static-friendly.
  GO_TAGS := netgo,osusergo
  GO_BUILDFLAGS := -trimpath -tags $(GO_TAGS)
endif

ifeq ($(UNAME_M),x86_64)
  HOST_GOARCH := amd64
  GOARCH ?= amd64
else ifeq ($(UNAME_M),amd64)
  HOST_GOARCH := amd64
  GOARCH ?= amd64
else ifeq ($(UNAME_M),aarch64)
  HOST_GOARCH := arm64
  GOARCH ?= arm64
else ifeq ($(UNAME_M),arm64)
  HOST_GOARCH := arm64
  GOARCH ?= arm64
else ifeq ($(UNAME_M),armv7l)
  HOST_GOARCH := arm
  GOARCH ?= arm
else ifeq ($(UNAME_M),i386)
  HOST_GOARCH := 386
  GOARCH ?= 386
else ifeq ($(UNAME_M),i686)
  HOST_GOARCH := 386
  GOARCH ?= 386
else
  HOST_GOARCH := $(shell go env GOARCH 2>/dev/null || echo amd64)
  GOARCH ?= $(shell go env GOARCH 2>/dev/null || echo amd64)
endif

# Windows binaries need .exe; install name stays mcremote[.exe].
ifeq ($(GOOS),windows)
  BIN_EXT := .exe
else
  BIN_EXT :=
endif
BIN := bin/mcremote$(BIN_EXT)
BIN_RELAY := bin/mcrelay$(BIN_EXT)
INSTALL_NAME := mcremote$(BIN_EXT)
INSTALL_PATH := $(USER_BIN_DIR)/$(INSTALL_NAME)
# systemd user unit names (best-effort stop/restart around install)
SERVICE_NAME ?= mcremote
RELAY_SERVICE_NAME ?= mcrelay

# Android profile targets (see apps/mobile/docs/guides/mobile-profiling.md).
# DEVICE=  Flutter device id from `flutter devices` / `make profile-devices`.
DEVICE ?=
MOBILE_DIR := apps/mobile

.PHONY: build debug build-relay build-remote install install-relay codesign-maybe test live-opencode capture-opencode live-codex live-codex-contract live-codex-turn live-codex-review live-grok live-grok-discrimination live-grok-rest live-kilo live-gobble live-replacefirst live-supervisors race test-all preflight apk manifest-surface \
	verify-units verify-build-metadata profile profile-apk profile-devices run fmt lint staticcheck test-scripts vulncheck \
	pre-add-check vet vet-tags tidy clean check-host-target check-cgo-off check-records markdownlint-docs \
	markdownlint-records check-libs print-staticcheck-bin wiregen wiregen-check-go wiregen-check-dart

build: check-cgo-off
	@mkdir -p bin
	@set -e; \
	if [ -n "$(VERSION_FROM_CLI)" ]; then \
		VER="$(VERSION)"; \
	else \
		VER="$(LOCAL_VERSION)"; \
	fi; \
	echo "Building mcremote $$VER ($(GOOS)/$(GOARCH), cgo=$(CGO_ENABLED), tags=$(GO_TAGS))…"; \
	CGO_ENABLED=$(CGO_ENABLED) GOOS=$(GOOS) GOARCH=$(GOARCH) go build $(GO_BUILDFLAGS) \
		-ldflags "$(GO_LDFLAGS) -X $(BUILDINFO).version=$$VER -X $(BUILDINFO).kind=$(BUILD_KIND)" \
		-o $(BIN) ./cmd/mcremote; \
	echo "Building mcrelay $${VER}…"; \
	CGO_ENABLED=$(CGO_ENABLED) GOOS=$(GOOS) GOARCH=$(GOARCH) go build $(GO_BUILDFLAGS) \
		-ldflags "$(GO_LDFLAGS) -X $(BUILDINFO).version=$$VER -X $(BUILDINFO).kind=$(BUILD_KIND)" \
		-o $(BIN_RELAY) ./cmd/mcrelay; \
	$(MAKE) --no-print-directory codesign-maybe

# Debug-tier build (MADR 0068 P6): pprof endpoints + the Go 1.26
# goroutine-leak profile, enabled at runtime only via MC_DEBUG_ADDR
# (loopback-only). Never ship these binaries — the tag compiles in a
# profiling surface release builds deliberately do not have. Keeps -ldflags
# symbol stripping off so profiles resolve names (docs/guides/ops-mcrelay.md §6).
debug:
	@mkdir -p bin
	@echo "Building DEBUG mcremote + mcrelay (tags=debugpprof, GOEXPERIMENT=goroutineleakprofile)…"
	@GOEXPERIMENT=goroutineleakprofile CGO_ENABLED=$(CGO_ENABLED) go build -tags debugpprof \
		-ldflags "-X $(BUILDINFO).version=debug" \
		-o $(BIN) ./cmd/mcremote
	@GOEXPERIMENT=goroutineleakprofile CGO_ENABLED=$(CGO_ENABLED) go build -tags debugpprof \
		-ldflags "-X $(BUILDINFO).version=debug" \
		-o $(BIN_RELAY) ./cmd/mcrelay

# Optional macOS code signing (MADR 0069 D6). With MC_CODESIGN_IDENTITY set
# to a certificate identity (list: `security find-identity -v -p codesigning`;
# a free Apple Development cert suffices), binaries get a stable identifier
# and an anchor-based designated requirement, so TCC grants (Full Disk
# Access, firewall) survive rebuilds and updates. Unset: the Go linker's
# ad-hoc signature stands — identity churns with every real code change and
# grants must be re-added after upgrades (docs/guides/ops-macos-tcc.md).
MC_CODESIGN_IDENTITY ?=
codesign-maybe:
	@if [ -n "$(MC_CODESIGN_IDENTITY)" ] && [ "$(GOOS)" = "darwin" ]; then \
		echo "Signing with '$(MC_CODESIGN_IDENTITY)'…"; \
		codesign -f -s "$(MC_CODESIGN_IDENTITY)" -i com.magiccliremote.mcremote $(BIN); \
		codesign -f -s "$(MC_CODESIGN_IDENTITY)" -i com.magiccliremote.mcrelay $(BIN_RELAY); \
		codesign -d -r- $(BIN) 2>&1 | head -1; \
	fi

build-relay: check-cgo-off
	@mkdir -p bin
	@set -e; \
	if [ -n "$(VERSION_FROM_CLI)" ]; then \
		VER="$(VERSION)"; \
	else \
		VER="$(LOCAL_VERSION)"; \
	fi; \
	echo "Building mcrelay $$VER ($(GOOS)/$(GOARCH))…"; \
	CGO_ENABLED=$(CGO_ENABLED) GOOS=$(GOOS) GOARCH=$(GOARCH) go build $(GO_BUILDFLAGS) \
		-ldflags "$(GO_LDFLAGS) -X $(BUILDINFO).version=$$VER -X $(BUILDINFO).kind=$(BUILD_KIND)" \
		-o $(BIN_RELAY) ./cmd/mcrelay

# Build ONLY mcremote for one GOOS/GOARCH (mirror of build-relay). Lets the
# release job cross-compile each daemon over its own platform matrix, since
# mcremote and mcrelay ship different target sets. Pass VERSION= to reuse an
# already-allocated serial without touching the build/* ledger.
build-remote: check-cgo-off
	@mkdir -p bin
	@set -e; \
	if [ -n "$(VERSION_FROM_CLI)" ]; then \
		VER="$(VERSION)"; \
	else \
		VER="$(LOCAL_VERSION)"; \
	fi; \
	echo "Building mcremote $$VER ($(GOOS)/$(GOARCH))…"; \
	CGO_ENABLED=$(CGO_ENABLED) GOOS=$(GOOS) GOARCH=$(GOARCH) go build $(GO_BUILDFLAGS) \
		-ldflags "$(GO_LDFLAGS) -X $(BUILDINFO).version=$$VER -X $(BUILDINFO).kind=$(BUILD_KIND)" \
		-o $(BIN) ./cmd/mcremote

# Build for this host OS/arch and install BOTH mcremote and mcrelay into the
# user bin dir (Linux/macOS: ~/.local/bin). Override: make install USER_BIN_DIR=/some/path
#
# Both swaps go through scripts/install-binary.sh, which avoids ETXTBSY on a
# running binary (stage to a temp path, atomic rename) and — the part that
# matters — cannot strand a stopped daemon: it stages before it stops anything,
# and restores the service from a trap on every exit path including Ctrl-C. It
# also starts an enabled-but-stopped service, so a service left dead by an
# earlier failed install heals on the next `make install`.
#
# Service names passed to install-binary.sh are bare products (mcremote /
# mcrelay). On Linux that is the systemd --user unit; on macOS it maps to
# LaunchAgent labels com.magiccliremote.mcremote / com.magiccliremote.mcrelay
# (user domain only — no sudo).
# Refuse to install a binary this machine cannot execute. `install` honours
# GOOS/GOARCH through `build`, so `make install GOOS=linux` on a Mac would
# otherwise overwrite a working install with an unrunnable ELF (MADR 0060 D8).
#
# The guard is a prerequisite and the build is a recursive call, NOT a second
# prerequisite: make may run prerequisites concurrently under -j, so
# `install: check-host-target build` would let the compile start alongside the
# guard instead of after it.
# MADR 0116 D21. `CGO_ENABLED ?= 0` is a default the environment overrides:
#   $ CGO_ENABLED=1 make build   ->  make sees 1, and a cgo binary ships.
# Fail loudly rather than `override`-ing it silently — an operator who asked
# for cgo must be told they cannot have it here, not quietly ignored.
check-cgo-off:
	@if [ "$(CGO_ENABLED)" != "0" ]; then \
		echo "refusing to build a release binary with CGO_ENABLED=$(CGO_ENABLED)." >&2; \
		echo "Shipped binaries are pure-Go (MADR 0116 D21). For a cgo build," >&2; \
		echo "use 'make debug', which is never published." >&2; \
		exit 1; \
	fi

check-host-target:
	@if [ "$(GOOS)" != "$(HOST_GOOS)" ] || [ "$(GOARCH)" != "$(HOST_GOARCH)" ]; then \
		echo "refusing to install $(GOOS)/$(GOARCH) on $(HOST_GOOS)/$(HOST_GOARCH)." >&2; \
		echo "cross-compile without installing: make build GOOS=$(GOOS) GOARCH=$(GOARCH)" >&2; \
		exit 1; \
	fi

# Docs records gate (MADR 0175 / 0180): numbered records and unnumbered docs
# must have no broken relative markdown link. Placement is any docs/decisions
# or docs/reports tree. Errors fail the gate; pairing/placement warnings are
# advisory.
check-records:
	@echo "==> records and docs links"; python3 scripts/check_records.py --check-all

# Library compatibility (MADR 0186 D7 and Q6; 0207 D5). go-shared's check runs
# the committed HEAD, on a scratch clone, against each check_libs.json library's
# latest tag. It needs the network, so it is never part of preflight. The script
# comes from a sibling go-shared checkout (go-shared 0002-MADR D3).
GO_SHARED ?= ../go-shared

check-libs:
	@test -f "$(GO_SHARED)/scripts/check_libs.py" || { \
		echo "check-libs: $(GO_SHARED)/scripts/check_libs.py not found; clone go-shared beside this repository or set GO_SHARED" >&2; \
		exit 2; }
	python3 "$(GO_SHARED)/scripts/check_libs.py" --repo .

# User-facing markdownlint (MADR 0180 D6). --no-globs so the project
# .markdownlint-cli2.jsonc include set does not pull in the rest of the tree.
# D6: root README, CHANGELOG.md, docs README/architecture/guides/reports,
# mobile README, and after P4 the mobile docs README/architecture/guides/reports.
# Not AGENTS.md. Not MADR/PLAN.
MARKDOWNLINT_DOCS_ROOTS := README.md CHANGELOG.md docs/README.md docs/architecture.md \
	docs/guides docs/reports apps/mobile/README.md \
	apps/mobile/docs/README.md apps/mobile/docs/architecture.md \
	apps/mobile/docs/guides apps/mobile/docs/reports

markdownlint-docs:
	@echo "==> markdownlint (user-facing docs)"; \
	find $(MARKDOWNLINT_DOCS_ROOTS) -name '*.md' -type f -print0 \
		| xargs -0 npx --yes markdownlint-cli2@0.24.0 --no-globs

# Decision records under the same markdownlint (0251-MADR Amendment Z, AD87,
# row LG1). Only the records listed here: the rest of docs/decisions was never
# linted, and joins this list record by record as each is cleaned.
MARKDOWNLINT_RECORDS := $(wildcard docs/decisions/0251-*.md)

markdownlint-records:
	@echo "==> markdownlint (records)"; \
	npx --yes markdownlint-cli2@0.24.0 --no-globs $(MARKDOWNLINT_RECORDS)

install: check-host-target
	@$(MAKE) build
	@mkdir -p "$(USER_BIN_DIR)"
	@./scripts/install-binary.sh "$(BIN)" "$(INSTALL_PATH)" "$(SERVICE_NAME)"
	@"$(BIN)" version
	@./scripts/install-binary.sh "$(BIN_RELAY)" "$(USER_BIN_DIR)/mcrelay$(BIN_EXT)" \
		"$(RELAY_SERVICE_NAME)"
	@"$(BIN_RELAY)" version
	@case ":$$PATH:" in \
		*":$(USER_BIN_DIR):"*) ;; \
		*) echo "note: $(USER_BIN_DIR) is not on PATH; add it to run mcremote by name" ;; \
	esac

# Install mcrelay next to mcremote (does not stop/start a unit by default).
install-relay: check-host-target
	@$(MAKE) build-relay
	@mkdir -p "$(USER_BIN_DIR)"
	@./scripts/install-binary.sh "$(BIN_RELAY)" "$(USER_BIN_DIR)/mcrelay$(BIN_EXT)"
	@"$(BIN_RELAY)" version
	@case ":$$PATH:" in \
		*":$(USER_BIN_DIR):"*) ;; \
		*) echo "note: $(USER_BIN_DIR) is not on PATH; add it to run mcrelay by name" ;; \
	esac

test:
	go test ./...

# Live OpenCode HTTP suite (MADR 0020 Sprint 4 / A6). Requires `opencode` on
# PATH and network access to whatever model the engine uses (often free Zen).
# Not part of default `make test` / CI — best-effort; subagent/todo cases skip
# when the model does not cooperate. Timeout covers cold start + multi-turn.
live-opencode:
	go test -tags live_opencode ./internal/provider/opencode/ -count=1 -timeout 600s -v

# OpenCode release capture (0255 MADR AD1): five free-model turns through the
# provider with wirecap on, recording the release KnownGoodVersion names. The
# fixture is $(MCREMOTE_WIRE_CAPTURE_DIR)/opencode/frames.scrubbed.jsonl;
# frames.jsonl beside it is raw and is never committed. Runs only on the
# owner's word; never in CI. MCREMOTE_WIRE_CAPTURE_DIR must name an empty
# directory.
capture-opencode:
	@test -n "$(MCREMOTE_WIRE_CAPTURE_DIR)" || { \
		echo "capture-opencode: set MCREMOTE_WIRE_CAPTURE_DIR to an empty directory for the frames" >&2; exit 2; }
	go test -tags capture_opencode ./internal/provider/opencode/ -run '^TestCaptureOpencodeRelease$$' -count=1 -timeout 1800s -v

# Live codex app-server suite (MADR 0044). Requires `codex` on PATH. Pins the
# thread/start vs turn/start wire shapes in both directions — the wrong shape
# must be *rejected* — which is the guard a fake cannot provide.
live-codex:
	go test -tags live_codex ./internal/provider/codex/ -count=1 -timeout 600s -v

# Exact-binary Codex schema and no-model catalog drift gate (MADR 0109 P1).
live-codex-contract:
	go test -tags live_codex_contract ./internal/provider/codex/ -count=1 -timeout 180s -v

# Token-bearing Codex turn suite (MADR 0080 P9). Explicitly opt-in.
live-codex-turn:
	go test -tags live_codex_turn ./internal/provider/codex/ -count=1 -timeout 600s -v

# Token-bearing inline review (MADR 0080 D19). Explicitly opt-in.
live-codex-review:
	go test -tags live_codex_review ./internal/provider/codex/ -count=1 -timeout 180s -v

# Live grok auth suite (MADR 0074 D22/D29, 0107). Requires `grok` on PATH.
# Pins the effective GROK_HOME resolution and the sibling auth.json.lock that
# grok's own writer honours, and proves an isolated device flow leaves the
# operator's real credential byte-identical. It cancels rather than completing
# an authorization, so it spends no tokens and mutates no real credential.
#
# The whole suite needs more than one go test timeout, so it runs in two parts
# of 900 s each (0208 PLAN, P6b deviation 2): the discrimination tests, which
# drive several model turns each, and the rest. One regex selects the first
# part with -run and the second with -skip, so every test runs in exactly one.
LIVE_GROK_DISCRIMINATION := ^TestLiveGrok\w*Discrimination\w*$$

live-grok: live-grok-discrimination live-grok-rest

live-grok-discrimination:
	go test -tags live_grok ./internal/provider/grok/ -count=1 -timeout 900s -v -run '$(LIVE_GROK_DISCRIMINATION)'

live-grok-rest:
	go test -tags live_grok ./internal/provider/grok/ -count=1 -timeout 900s -v -skip '$(LIVE_GROK_DISCRIMINATION)'

# Live Kilo HTTP suite (MADR 0075/0088/0096/0108). Requires `kilo` on PATH.
# The aggregate catalog test requires a non-empty catalog; dedicated catalog
# cases may skip when their account/model prerequisites are absent. Prompt and
# tool checks are model-dependent. The 0108 surface/ACP/permission gates need
# no model. Set MCREMOTE_LIVE_KILO_MODEL to choose the turn model.
live-kilo:
	go test -tags live_kilo ./internal/provider/kilo/ -count=1 -timeout 600s -v

# Live gobble suite (MADR 0179 D12). Requires `gobble` on PATH (or
# MCREMOTE_LIVE_GOBBLE_BIN). Spends quota, so it runs on the owner's word, with
# MCREMOTE_LIVE_GOBBLE_MODEL=<upstream>/<model> and MCREMOTE_LIVE_GOBBLE_API_KEY
# for that upstream; without them it skips. Runs in a scratch HOME and
# GOBBLE_HOME, never the host's gobble store.
live-gobble:
	go test -tags live_gobble ./internal/provider/gobble/ -count=1 -timeout 600s -v

# Live replace-before-stop failure (MADR 0207 D36). Against a running scratch
# service (the 0210 PLAN's kit; on Windows the real task, by W1 to W4), an
# update whose release fails its probe once installed is rolled back while the
# daemon runs: no stop, no start, the same daemon process, the same bytes. Set
# MCREMOTE_REPLACEFIRST_UNIT (e.g. mcremote-d3probe) and
# MCREMOTE_REPLACEFIRST_BINARY (the absolute path the service runs).
live-replacefirst:
	MCREMOTE_REQUIRE_REPLACEFIRST=1 go test ./internal/updateclient/ -run '^TestLiveReplaceFirstProbeFailure$$' -count=1 -timeout 300s -v

# Live runit, s6 and OpenRC tests (MADR 0212 D13-A), each in a container built
# from test/supervisors: install, stop and start, update from a shell and from
# inside the service (the handoff), and remove. KINDS picks them (default all
# three); CI runs runit and s6. Needs podman, or CONTAINER_ENGINE=docker, and
# the network, for the images and the release the test updates to. Run it on a
# linux/amd64 host: an arm64 image, an Apple Silicon Mac's included, is refused
# once the container image is built, before any Go binary is cross-compiled or
# any test runs, because linux/arm64 is no release target and its build refuses
# every update
# (0253-MADR-remove-the-linux-arm64-and-windows-arm64-build-targets.md).
live-supervisors:
	python3 scripts/live_supervisors.py $(KINDS)

race:
	go test -race ./...

test-all:
	@echo "Running Go tests..."
	go test -race ./...
	@echo "Running Flutter tests..."
	@cd apps/mobile && flutter test

# Reproduce the GitHub CI checks locally before pushing. This mirrors the `go`
# and `flutter` jobs gate-for-gate — including the format, tidy, race, unit-file
# and allocator checks that CI enforces — so a green preflight means a green CI.
# The APK is built on GitHub only on a version tag; run `make apk` too if you
# touched the app.
#
# The release-binary build runs with the version ledger disabled: preflight
# proves the ldflags/cross-compile path still works without claiming a
# build/<BASE>.<N> serial or pushing a tag.
#
# Docs gates (MADR 0180 D1/D6): check-records and markdownlint-docs. CI
# wiring for the same pair is P7.
preflight:
	@echo "==> check-records"; $(MAKE) --no-print-directory check-records
	@echo "==> markdownlint-docs"; $(MAKE) --no-print-directory markdownlint-docs
	@echo "==> markdownlint-records"; $(MAKE) --no-print-directory markdownlint-records
	@set -e; \
	echo "==> gofmt"; \
	unformatted="$$(gofmt -l cmd internal)"; \
	if [ -n "$$unformatted" ]; then \
		echo "gofmt drift (run 'make fmt'):"; echo "$$unformatted"; exit 1; \
	fi
	@set -e; \
	echo "==> go mod tidy"; \
	cp go.mod .go.mod.pre && cp go.sum .go.sum.pre; \
	go mod tidy; \
	rc=0; \
	if ! diff -q go.mod .go.mod.pre >/dev/null || ! diff -q go.sum .go.sum.pre >/dev/null; then \
		echo "go.mod/go.sum not tidy — commit the result of 'make tidy'"; rc=1; \
	fi; \
	mv -f .go.mod.pre go.mod; mv -f .go.sum.pre go.sum; \
	exit $$rc
	@echo "==> go vet";        go vet ./...
	@echo "==> go vet, every build tag"; $(MAKE) --no-print-directory vet-tags
	@echo "==> staticcheck";   $(MAKE) --no-print-directory staticcheck
	@echo "==> python script tests"; $(MAKE) --no-print-directory test-scripts
	@echo "==> wire schema generator check"; $(MAKE) --no-print-directory wiregen-check-go
	@echo "==> wire schema generator check, Dart"; $(MAKE) --no-print-directory wiregen-check-dart
	@echo "==> golangci-lint"; $(MAKE) --no-print-directory lint
	@echo "==> go test -race"; go test -race ./...
	@echo "==> install/restart tests"; ./scripts/install-binary_test.sh
	@echo "==> systemd units"; \
	if command -v systemd-analyze >/dev/null 2>&1; then \
		$(MAKE) --no-print-directory verify-units; \
	else \
		echo "(skipped: systemd-analyze not installed)"; \
	fi
	@echo "==> release build (mcremote + mcrelay)"; \
	$(MAKE) --no-print-directory build >/dev/null
	@./bin/mcremote version
	@./bin/mcrelay version
	@echo "==> flutter pin"; ./scripts/assert-flutter-pin.sh
	@echo "==> pub advisories (OSV)"; \
	rc=0; python3 scripts/check-pub-advisories.py || rc=$$?; \
	if [ $$rc -eq 2 ]; then echo "(pub advisories not checked: see above)"; elif [ $$rc -ne 0 ]; then exit $$rc; fi
# CI's order (ci.yml "Pub get", then "Format"): on a copy that has never resolved
# its packages, dart format cannot read the project's settings (MADR 0249 Amendment C).
	@echo "==> flutter pub get"; cd apps/mobile && flutter pub get
	@echo "==> dart format";  cd apps/mobile && dart format --output=none --set-exit-if-changed .
	@echo "==> flutter analyze"; cd apps/mobile && flutter analyze
	@echo "==> flutter test";  cd apps/mobile && flutter test
	@echo "✅ preflight passed"

# Validate the shipped systemd units. systemd-analyze also insists ExecStart
# exists, so point the units at binaries that are actually installed here —
# we are checking directives, not this machine's layout.
verify-units:
	@if ! command -v systemd-analyze >/dev/null 2>&1; then \
		echo "verify-units: skipped (systemd-analyze not installed — Linux-only check)"; \
		exit 0; \
	fi; \
	set -e; \
	tmp="$$(mktemp -d)"; \
	trap 'rm -rf "$$tmp"' EXIT; \
	rc=0; \
	for unit in deploy/systemd/*.service; do \
		out="$$tmp/$$(basename $$unit)"; \
		sed -e "s#/usr/local/bin/#$$tmp/#g" -e "s#%h/.local/bin/#$$tmp/#g" "$$unit" > "$$out"; \
		printf '#!/bin/sh\nexit 0\n' > "$$tmp/mcremote"; \
		printf '#!/bin/sh\nexit 0\n' > "$$tmp/mcrelay"; \
		chmod +x "$$tmp/mcremote" "$$tmp/mcrelay"; \
		echo "  $$unit"; \
		systemd-analyze verify "$$out" || rc=1; \
	done; \
	exit $$rc

# Gradle's launcher loads native code, and the JDK prints "A restricted method
# in java.lang.System has been called" on every Gradle run unless that access is
# granted. GRADLE_OPTS reaches the launcher (org.gradle.jvmargs only reaches the
# daemon), so the Android targets add the grant to it (MADR 0222 D4).
manifest-surface apk profile-apk: export GRADLE_OPTS += --enable-native-access=ALL-UNNAMED

# Check the shipped Android permission / exported-component surface against
# apps/mobile/android/manifest-surface.allow (MADR 0126 D4). Nothing else in
# this repo reads the merged manifest, which is how a plugin injected WAKE_LOCK,
# RECEIVE_BOOT_COMPLETED, VIBRATE and an exported receiver unnoticed (0126 F3).
manifest-surface:
	cd $(MOBILE_DIR) && flutter build apk --config-only --release --target-platform android-arm64
	cd $(MOBILE_DIR)/android && ./gradlew :app:processReleaseManifest -q
	./scripts/assert-android-manifest-surface.sh

# Build the release Android APK locally (arm64) for on-device testing. Debug-
# signed unless apps/mobile/android/key.properties is present; the signed,
# published release APK is produced by CI on a version tag.
# Output: apps/mobile/build/app/outputs/flutter-apk/app-release.apk
# After build, scripts/assert-flutter-release-apk.sh verifies Flutter release mode.
# MADR 0126 F8: stamp the version. Without --build-name/--build-number the APK
# takes pubspec.yaml's placeholder (0.1.0 / 1), so AppUpdateService compares the
# release tag against "0.1.0" and reports an update for ever — breaking the one
# workflow that needs a local APK, namely testing the updater. CI already does
# this (ci.yml); this target simply never did.
#
# MCREMOTE_VERSION_PUSH=0 MCREMOTE_VERSION_TAG=0 is the same pair `preflight`
# uses: a developer's local build must not claim a serial from the shared ledger
# or push a build/* tag. Falls back to an unstamped build if the allocator
# cannot produce a well-formed version.
#
# BUILD_NAME is the FULL four-part version, matching CI (ci.yml passes
# needs.go.outputs.version) and the intent stated there — "versionName is the
# full Go build version so the APK and the binaries in the same release agree".
# The first version of this target split it to three parts, copying
# scripts/build-apk.sh; that made a local APK's versionName differ in shape from
# a CI one for no reason (MADR 0128 D2). --build-number stays the serial
# locally and github.run_number in CI: that difference IS deliberate, because a
# versionCode must increase monotonically forever while N restarts at 1 on each
# new release base.
apk:
	@set -e; \
	VER="$(LOCAL_VERSION)"; \
	BUILD_NAME="$$VER"; BUILD_NUMBER="$${BUILD_NUMBER:-1}"; \
	if [ -n "$(VERSION_FROM_CLI)" ]; then BUILD_NAME="$(VERSION)"; fi; \
	if echo "$$BUILD_NAME" | grep -qE '^[0-9]+\.[0-9]+\.[0-9]+(\.[0-9]+)?$$' && \
	   echo "$$BUILD_NUMBER" | grep -qE '^[0-9]+$$'; then \
		echo "==> apk $$BUILD_NAME ($$BUILD_NUMBER)"; \
		cd $(MOBILE_DIR) && flutter build apk --release --target-platform android-arm64 \
			--build-name="$$BUILD_NAME" --build-number="$$BUILD_NUMBER"; \
	else \
		echo "warning: no well-formed build version ($$VER); building unstamped" >&2; \
		cd $(MOBILE_DIR) && flutter build apk --release --target-platform android-arm64; \
	fi
	@GRADLE_METADATA="$(MOBILE_DIR)/build/app/outputs/apk/release/output-metadata.json"; \
	  if [ ! -f "$$GRADLE_METADATA" ]; then unset GRADLE_METADATA; fi; \
	  GRADLE_METADATA="$${GRADLE_METADATA:-}" ./scripts/assert-flutter-release-apk.sh \
	    $(MOBILE_DIR)/build/app/outputs/flutter-apk/app-release.apk

# ---------------------------------------------------------------------------
# Flutter profile mode (runtime performance; not binary size).
# Docs: apps/mobile/docs/guides/mobile-profiling.md
# ---------------------------------------------------------------------------

# List connected devices (pick an Android id for DEVICE=).
profile-devices:
	@flutter devices

# Run the phone app in profile mode (near-release AOT + DevTools attach).
# Requires a physical Android device or emulator. Optional: DEVICE=<id>
# Example: make profile DEVICE=R5CNxxxxxxxx
profile:
	@set -e; \
	cd $(MOBILE_DIR); \
	flutter pub get; \
	if [ -n "$(DEVICE)" ]; then \
		echo "Profile run → device $(DEVICE)"; \
		flutter run --profile -d "$(DEVICE)"; \
	else \
		echo "Profile run → default device (set DEVICE=… to pick one; make profile-devices)"; \
		flutter run --profile; \
	fi

# Build a profile-mode arm64 APK (sideload / cold-start checks). Prefer
# `make profile` when you need DevTools. Output: app-profile.apk
# apps/mobile/build/app/outputs/flutter-apk/app-profile.apk
profile-apk:
	cd $(MOBILE_DIR) && flutter build apk --profile --target-platform android-arm64
	@echo "Profile APK: $(MOBILE_DIR)/build/app/outputs/flutter-apk/app-profile.apk"
	@ls -lh $(MOBILE_DIR)/build/app/outputs/flutter-apk/app-profile.apk 2>/dev/null || true

run:
	@set -e; \
	if [ -n "$(VERSION_FROM_CLI)" ]; then \
		VER="$(VERSION)"; \
	else \
		VER="$(LOCAL_VERSION)"; \
	fi; \
	echo "Running mcremote $${VER}…"; \
	CGO_ENABLED=$(CGO_ENABLED) go run \
		-ldflags "-X $(BUILDINFO).version=$$VER -X $(BUILDINFO).kind=$(BUILD_KIND)" \
		./cmd/mcremote serve

fmt:
	gofmt -w cmd internal

# golangci-lint, pinned by scripts/lint.py (v2.15.0, the fleet's pin; MADR 0131), with this
# repository's .golangci.yml. scripts/lint.py runs it once per GOOS CI builds for (the host's,
# linux, darwin, windows) and once more with every opt-in build tag, because a host-only run
# misses _windows.go and tagged files. GOLANGCI_LINT=<path> names the binary when it is not on
# PATH or in $(go env GOPATH)/bin; install it with
#   go install github.com/golangci/golangci-lint/v2/cmd/golangci-lint@v2.15.0
GOLANGCI_LINT ?=

lint:
	@GOLANGCI_LINT="$(GOLANGCI_LINT)" python3 scripts/lint.py

# staticcheck is pinned by the repository, not taken from the host (MADR 0170
# D4): the version decides what preflight and CI report, and "whatever is on
# PATH" let every host disagree. It is built once for THIS machine into bin/
# (gitignored), then run for each GOOS, because some files build for one
# platform only — a constant used solely by launch_windows.go was reported
# unused on linux and darwin and never on windows. `go run pkg@v` cannot do the
# per-GOOS pass: GOOS would cross-compile the tool itself.
#
# v0.8.2, because v0.8.1 cannot decode the export data Go 1.27.2 writes (version 5),
# however it is rebuilt (MADR 0170, amendment of 2026-10-13, F14).
STATICCHECK_VERSION ?= v0.8.2
# The cached build is keyed on the Go that builds it too: a staticcheck built by an
# older Go cannot load code written for a newer one, so a toolchain upgrade must
# rebuild it (magic-cli-remote PLAN 0169, Deviation 13). A rebuild clears older builds.
# It is keyed on the platform it is built for as well, HOST_GOOS and HOST_GOARCH (on
# every fleet host, go env GOHOSTOS and GOHOSTARCH): a tree copied to another host
# builds its own instead of running one it cannot execute (MADR 0249 Amendment B).
STATICCHECK_GO := $(shell go env GOVERSION)
STATICCHECK_STEM := bin/tools/staticcheck-$(STATICCHECK_VERSION)-$(STATICCHECK_GO)-$(HOST_GOOS)-$(HOST_GOARCH)
STATICCHECK_BIN := $(STATICCHECK_STEM)$(if $(filter windows,$(HOST_GOOS)),.exe,)

$(STATICCHECK_BIN):
	rm -rf bin/tools/staticcheck-*
	GOOS=$(HOST_GOOS) GOARCH=$(HOST_GOARCH) GOBIN="$(CURDIR)/$(STATICCHECK_STEM).d" \
		go install honnef.co/go/tools/cmd/staticcheck@$(STATICCHECK_VERSION)
	mv -f "$(STATICCHECK_STEM).d/staticcheck$(if $(filter windows,$(HOST_GOOS)),.exe,)" "$@"
	rm -rf "$(STATICCHECK_STEM).d"

# The cached staticcheck's path, for internal/toolcache_test.go (MADR 0249 Amendment B).
print-staticcheck-bin:
	@echo $(STATICCHECK_BIN)

# Each GOOS pass is followed by the ignore-directive bound: the only ignore allowed
# is SA1019 on acp-go-sdk2's unstable-schema names (MADR 0207 amendment H, D45).
staticcheck: $(STATICCHECK_BIN)
	@set -e; rc=0; \
	for goos in linux darwin windows; do \
		echo "staticcheck $(STATICCHECK_VERSION) GOOS=$$goos"; \
		GOOS=$$goos CGO_ENABLED=0 ./$(STATICCHECK_BIN) ./... || rc=1; \
		GOOS=$$goos CGO_ENABLED=0 python3 scripts/check_staticcheck_ignored.py ./$(STATICCHECK_BIN) || rc=1; \
	done; \
	exit $$rc

# The tests of the Python scripts (0131-PLAN, P3 close-out): every scripts/<name>_test.py
# is a unittest file for scripts/<name>.py, standard library only. A new script's tests go
# beside it under that name and this target finds them; nothing is registered anywhere.
test-scripts:
	@PYTHONDONTWRITEBYTECODE=1 python3 -m unittest discover -s scripts -p '*_test.py'

# The wire schema's generator (0251-MADR-an-optional-schema-standard-for-the-phone-wire.md,
# AD3, AD31): `make wiregen` writes what scripts/wiregen.py generates from
# schema/mcremote-wire.schema.json; `make wiregen-check-go` compares the Go output with a
# fresh run and fails on a difference, on zero files compared, on a CR, or on a Go version
# other than go.mod's. Python 3.12 or later. `make wiregen-check-dart` does the same for
# apps/mobile/lib/data/protocol/wire_gen.dart, and fails on a Flutter other than ci.yml's
# FLUTTER_VERSION (P4, rows G6d and DV1).
wiregen:
	@PYTHONDONTWRITEBYTECODE=1 python3 scripts/wiregen.py

wiregen-check-go:
	@PYTHONDONTWRITEBYTECODE=1 python3 scripts/wiregen.py --check --go

wiregen-check-dart:
	@PYTHONDONTWRITEBYTECODE=1 python3 scripts/wiregen.py --check --dart

# govulncheck at every level, with scripts/vulncheck-allow.txt (MADR 0174 D3, D4), by
# scripts/vulncheck.py (0258-MADR-move-to-go-1-27-5-and-the-x-modules-it-needs.md, Amendment A).
vulncheck:
	@PYTHONDONTWRITEBYTECODE=1 python3 scripts/vulncheck.py

# The pre-add rule (AGENTS.md): gofmt, golangci-lint and govulncheck must be clean
# before Go files are staged. This script is the one implementation; the agent
# gate that blocks `git add` shells out to this very file, so the manual check
# and the enforced one cannot drift.
# Pass FILES=... to check specific files instead of every tracked Go file.
FILES ?=
pre-add-check:
	@./scripts/go-precheck.sh $(FILES)

# Dart production files created under MADR 0112 A13, which requires each to hold
# at least 90.0% line coverage. They are recorded here rather than only in a
# phase's own command so that 0113's `make coverage-check` target can consume
# one list instead of rediscovering it from the plans.
#
# Enforce with:
#   scripts/coverage-delta.sh floor --after DIR --minimum 80.0 \
#     --dart-root apps/mobile $(NEW_DART_FILES:%=--new-dart-file %)
NEW_DART_FILES := \
	lib/features/chat/workspace_sheet.dart \
	lib/features/chat/diagnostics_sheet.dart \
	lib/features/chat/skill_authoring_sheet.dart \
	lib/features/chat/session_share_sheet.dart \
	lib/features/chat/shell_command_sheet.dart \
	lib/features/chat/session_controls/session_control_card.dart \
	lib/features/chat/session_controls/session_control_cards.dart \
	lib/features/chat/session_controls/composer_actions_row.dart \
	lib/features/chat/session_controls/control_glyphs.dart \
	lib/features/chat/session_controls/ui_icons.dart

# Assert this Makefile's builds carry the expected build tags (MADR 0059 D9).
# Builds temporary Darwin (no tags) and Linux (netgo,osusergo) artifacts. The
# published release binaries come from go-selfupdate-lib's build workflow
# (MADR 0054 S4).
verify-build-metadata:
	@./scripts/verify-build-metadata.sh

vet:
	go vet ./...

# go vet once per opt-in build tag (live_*, debugpprof, ...), found in the tree's
# //go:build lines. Plain vet and test never compile those files (MADR 0225 D8).
vet-tags:
	python3 scripts/vet_build_tags.py

tidy:
	go mod tidy

clean:
	rm -rf bin
