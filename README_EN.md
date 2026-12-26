# ChangeProof

**ChangeProof** is a file-integrity monitoring tool: take an initial snapshot (Baseline) of a folder, then verify at any time what exactly changed — which files appeared, changed, or disappeared. The Baseline is signed with Ed25519, so silently tampering with the history is not an option.

Built primarily for my own needs, but general enough to be useful. If you want eyes on server configs, working folders, or artifact directories — use it, keeping the [Limitations](#limitations) in mind.

---

## Table of Contents

1. [Why it exists](#why-it-exists)
2. [How it works](#how-it-works)
3. [Requirements and installation](#requirements-and-installation)
4. [Quick start](#quick-start)
5. [Commands in detail](#commands-in-detail)
6. [Exit codes](#exit-codes)
7. [Check statuses](#check-statuses)
8. [Scope file](#scope-file)
9. [JSON report](#json-report)
10. [Web panel](#web-panel)
11. [Folder watch](#folder-watch)
12. [Panel JSON API](#panel-json-api)
13. [Docker](#docker)
14. [Automation: cron and systemd](#automation-cron-and-systemd)
15. [Security model](#security-model)
16. [Troubleshooting](#troubleshooting)
17. [Limitations](#limitations)
18. [Project layout](#project-layout)
19. [Development](#development)
20. [License and author](#license-and-author)

---

## Why it exists

Typical scenarios the project was written for:

- **Config control.** Snapshot `/etc/monitoring` (or any config folder), put `verify` on cron. In the morning you see: someone edited `nginx.conf` on Friday night and forgot to mention it.
- **Working folders.** Artifact dirs, dumps, exports — see what appeared and what vanished between checks.
- **Incident investigation.** After suspicious activity, run `verify` against the signed Baseline. The signature guarantees the reference itself was not replaced along with the files.
- **Live observation.** Web panel + the "Watch" tab: point it at any folder and just look at what happens there right now — no keys, no signatures, pure monitoring.

What it is **not**:

- not a remote-server IDS — ChangeProof only looks at the local filesystem of the machine it runs on;
- not a configuration management system — it never changes or rolls back anything, only reports;
- not an antivirus or real-time file monitor (no inotify — checks and scans run on schedule or on demand).

---

## How it works

```
                    ┌──────────────────────────────────────────────┐
                    │              snapshot (once)                 │
   folder ─scan──►  │ scanner → snapshot(SHA-256) → storage(JSON)  │
                    │                       │                      │
                    │              integrity.SignFile (Ed25519)    │
                    └───────────────────────┬──────────────────────┘
                                            │
                          baseline.json  +  baseline.sig    ← the Baseline
                                            │
                    ┌───────────────────────▼──────────────────────┐
                    │               verify (scheduled)             │
                    │  pin/fingerprint → signature → disk vs       │
                    │  Baseline comparison → report → exit code    │
                    └──────────────────────────────────────────────┘

   The web panel reads the same artifacts and CLI stores read-only and
   shows results in the browser; its Requests, Sessions and Audit tabs
   support filters and JSON export. The "Watch" tab can monitor any
   folder with no Baseline and no keys at all.
```

Key concepts:

- **Baseline** (`baseline.json`) — the snapshot: files with SHA-256 and size, directories, symlinks, plus the root path and creation time.
- **Signature** (`baseline.sig`) — an Ed25519 signature over the Baseline content, produced with the private key and verified with the public one.
- **Pinning** — binding trust to the public key via its SHA-256 fingerprint, stored separately (a pin file or `--trusted-key-sha256`). Replacing the key together with the Baseline does not help the attacker: the fingerprint lives elsewhere.
- **Transaction journal** — Baseline/signature/key replacement goes through temp → rename → commit marker, with a rollback journal. If the process dies mid-way, the next run restores a consistent state.
- **Watch** — a lightweight panel-only mode: scans of a folder on a timer, diff between scans (ADDED/CHANGED/REMOVED). No signatures: it's observation, not proof.

---

## Requirements and installation

- **Platforms:** Windows x64, Linux x64 (amd64).
- **From source:** Go 1.27 or newer. Zero external dependencies — standard library only.

### Prebuilt binaries

Binaries are published in [Releases](https://github.com/Foggez-rfs/ChangeProof/releases) for every `v*` tag, next to `SHA256SUMS.txt`:

```bash
sha256sum -c SHA256SUMS.txt
chmod +x changeproof-linux-amd64 && mv changeproof-linux-amd64 /usr/local/bin/changeproof
```

### From source

```bash
git clone https://github.com/Foggez-rfs/ChangeProof.git
cd ChangeProof
go build -o changeproof ./cmd/changeproof        # Linux / macOS
# Windows - the .exe suffix is required: Windows cannot launch a file without an extension
go build -o changeproof.exe ./cmd/changeproof
```

Version can be baked in at build time (shown by `version` and the panel):

```bash
go build -ldflags "-X changeproof/internal/version.Version=v0.1.0" -o changeproof ./cmd/changeproof        # Linux / macOS
# Windows:
go build -ldflags "-X changeproof/internal/version.Version=v0.1.0" -o changeproof.exe ./cmd/changeproof
```

### Docker

```bash
docker build -t changeproof .
```

Details in the [Docker section](#docker).

---

## Quick start

Minimal cycle: snapshot, then verify. Run commands from the directory containing the binary; every path can be overridden with flags.

**Step 1 — keys and pin.**

```console
$ ./changeproof init-key --pin
Pair of keys created successfully.
Public key pinned: keys/baseline_public.key.pin
SHA-256 fingerprint (save it separately): 619960e2f7e26c2a257d8898c1cb35269c2055f13a4eb584c141cb9ab5812218
```

Created: `keys/baseline_private.key` (0600, keep it secret), `keys/baseline_public.key`, `keys/baseline_public.key.pin`.

Copy the fingerprint somewhere outside this machine — a password manager, another server. If it sits next to the Baseline and the keys, pinning loses its point.

**Step 2 — Baseline.**

```console
$ ./changeproof snapshot --root /srv/monitored
Baseline created and signed successfully.
Files: 142
Directories: 12
```

By default the Baseline goes to `testdata/snapshots/` — set your own location with `--baseline`/`--signature` (or use a scope file).

**Step 3 — verify.**

```console
$ ./changeproof verify --baseline /srv/state/baseline.json \
      --signature /srv/state/baseline.sig \
      --public-key keys/baseline_public.key \
      --pin-file keys/baseline_public.key.pin
...
--------------- SUMMARY ---------------
Without changes: 141
Changed:         1
...
Result: deviations from the Baseline detected (exit code 3).
```

Exit code `3` means "deviations found" — that is what automation hooks into.

**Step 4 — panel (optional).**

```bash
./changeproof web --baseline /srv/state/baseline.json --signature /srv/state/baseline.sig \
    --public-key keys/baseline_public.key --pin-file keys/baseline_public.key.pin
```

Open `http://127.0.0.1:8080`.

---

## Commands in detail

### `init-key` — key pair generation

| Flag | Default | Description |
|---|---|---|
| `--private-key` | `keys/baseline_private.key` | where to write the private key |
| `--public-key` | `keys/baseline_public.key` | where to write the public key |
| `--pin` | off | also create a pin file with the fingerprint |
| `--pin-file` | `<public key>.pin` | pin path; specifying it implicitly enables pin creation |
| `--pin-only` | off | **do not generate keys**, recreate the pin for an existing pair |

`init-key` refuses to overwrite existing keys (protection against losing a pair). To recreate a lost pin: `changeproof init-key --pin-only`.

### `snapshot` — Baseline creation

| Flag | Default | Description |
|---|---|---|
| `--root` | none, **required** | folder to snapshot |
| `--baseline` | `testdata/snapshots/baseline.json` | Baseline output path |
| `--signature` | `testdata/snapshots/baseline.sig` | signature output path |
| `--private-key` | `keys/baseline_private.key` | signing key |
| `--scope` | none | take paths from a scope file |

Under the hood: directory scan → hashing each file (protected against content changing mid-read) → JSON Baseline → signature → atomic replacement of the "Baseline + signature" pair via a transaction journal.

If the Baseline/signature/keys are inside `--root`, the tool warns: they will end up in the snapshot and be flagged as changes afterwards.

### `verify` — integrity check

| Flag | Default | Description |
|---|---|---|
| `--baseline` | `testdata/snapshots/baseline.json` | Baseline path |
| `--signature` | `testdata/snapshots/baseline.sig` | signature path |
| `--public-key` | `keys/baseline_public.key` | public key |
| `--pin-file` | none | file with the trusted fingerprint (mutually exclusive with the next flag) |
| `--trusted-key-sha256` | none | trusted fingerprint as an argument |
| `--report` | none | write a JSON report to a file |
| `--fail-on` | all definitive statuses | which statuses produce exit code 3 |
| `--scope` | none | paths from a scope file |

Order matters: **first** trust in the public key (pin/fingerprint), **then** the Baseline signature, **then** disk vs Baseline. Until trust is confirmed, local files are not touched at all (including transaction recovery).

### `rotate-key` — key rotation

| Flag | Default | Description |
|---|---|---|
| `--private-key` | `keys/baseline_private.key` | key to rotate |
| `--public-key` | `keys/baseline_public.key` | matching public key |
| `--backup-dir` | `keys/backups` | where the old pair goes |
| `--pin-file` | `<public key>.pin` | pin path — so the stale-pin warning is accurate |

Flow: validate the pair → generate a new one → back up the old pair into `keys/backups/rotation-<...>/` → print the new fingerprint → warn about an existing pin file belonging to the old key. The pin is **never updated automatically**: confirm the new fingerprint out-of-band first, then `init-key --pin-only`.

Note: after rotation, recreate the Baseline (`snapshot`) — the old signature no longer matches the new private key.

### `collect` — system information

```console
$ ./changeproof collect
{
  "category": "system",
  "status": "SUCCESS",
  "values": {
    "architecture": "amd64",
    "hostname": "srv-01",
    "os": "linux",
    "os_version": "Debian GNU/Linux 12 (bookworm)"
  },
  "collected_at": "2026-12-25T14:47:52.45397021Z"
}
```

`--timeout` (default `10s`) limits the collection. On Linux the OS version comes from `/etc/os-release`; on Windows from `cmd /D /C ver`.

### `web` — the panel

| Flag | Default | Description |
|---|---|---|
| `--address` | `127.0.0.1:8080` | bind address |
| `--baseline` | `testdata/snapshots/baseline.json` | Baseline to display |
| `--signature` | `testdata/snapshots/baseline.sig` | signature for in-panel verification |
| `--public-key` | `keys/baseline_public.key` | public key |
| `--pin-file` | none | pin file for trust verification |
| `--check-interval` | `60s` | auto-check/auto-watch interval; `0` disables |
| `--sessions-dir` | `sessions` | session directory for the panel and CLI |
| `--requests-dir` | `requests` | request directory for the panel and CLI |
| `--journal-file` | `journal.jsonl` | journal file for the panel and CLI |
| `--allow-non-loopback` | off | allow non-loopback binding (for containers) |
| `--scope` | none | take artifact paths from a scope file |

### `version` and `help`

```console
$ ./changeproof version
ChangeProof v0.1.0
$ ./changeproof help
```

---

## Exit codes

| Code | Meaning | When |
|---|---|---|
| `0` | success | `verify`: no deviations (or none in `--fail-on`); other commands — completed fine |
| `1` | runtime error | unreadable Baseline, bad signature, pin mismatch, missing key, etc. |
| `2` | usage error | unknown command, missing `--root`, invalid flags |
| `3` | **deviations detected** | `verify`: at least one result matched `--fail-on` |

Default set: `changed,missing,unexpected,unexpected-directory,unexpected-symlink,symlink-changed,directory-missing` (everything except `inconclusive`). Override with `--fail-on all`, `--fail-on none`, or an explicit list.

---

## Check statuses

| Status | Meaning |
|---|---|
| `MATCHED` | object unchanged |
| `CHANGED` | file content changed |
| `MISSING` | file/symlink from the Baseline disappeared |
| `UNEXPECTED` | new file appeared |
| `DIRECTORY_MISSING` | directory from the Baseline disappeared |
| `UNEXPECTED_DIRECTORY` | new directory appeared |
| `UNEXPECTED_SYMLINK` | new symlink appeared |
| `SYMLINK_CHANGED` | existing symlink target changed |
| `INCONCLUSIVE` | cannot determine reliably (file replaced by a symlink, read error, etc.) |

If a file/directory from the Baseline was replaced by a symlink, it is reported as `INCONCLUSIVE` (a dedicated row) rather than as a "new symlink" — no duplicates.

---

## Scope file

One JSON shared across commands:

```json
{
  "root": "/srv/monitored",
  "baseline": "state/baseline.json",
  "signature": "state/baseline.sig",
  "private_key": "keys/baseline_private.key",
  "public_key": "keys/baseline_public.key",
  "pin_file": "keys/baseline_public.key.pin",
  "report": "state/report.json"
}
```

- Relative paths are resolved against the **scope file's directory**.
- Unknown fields are rejected (typos become errors, not silent ignores).
- Attach with `--scope file.json` on `snapshot`/`verify`/`web`.
- CLI flags take precedence over scope values.

---

## JSON report

`verify --report state/report.json` writes atomically:

```json
{
  "checked_at": "2026-12-25T15:47:03.120Z",
  "results": [
    {"file_path": "/srv/monitored/nginx.conf", "status": "CHANGED", "old_hash": "...", "current_hash": "...", "message": "File changed"}
  ],
  "summary": {
    "matched": 141, "changed": 1, "missing": 0, "inconclusive": 0,
    "unexpected": 0, "unexpected_directory": 0, "directory_missing": 0,
    "unexpected_symlink": 0, "symlink_changed": 0
  }
}
```

---

## Web panel

- **Dashboard** — Baseline counters (files/directories/symlinks, total size), host info, panel uptime, last check state (signature, summary), results table.
- **Verification** — same results on a dedicated page + "Check now" button.
- **Watch** — monitor an arbitrary folder (below).
- "Servers", "Requests", "Sessions", "Audit log", "Settings" — placeholders for future versions.

Behavior: the browser polls `/api/status` every 3 seconds (paused in hidden tabs); auto-check runs on `--check-interval` (default 60s, first check immediately); the panel is **read-only**; loopback-only binding by default, network access requires explicit `--allow-non-loopback` (with a warning — there is no auth); security headers on every response (CSP `default-src 'self'`, nosniff, frame-deny, no-referrer); manual check/watch starts are rate-limited to 1 per second (HTTP 429 above that).

---

## Folder watch

Open the **Watch** tab → enter a path → "Start watching". The panel takes an initial snapshot (each file: SHA-256 + size; symlinks by target), then on every scan (button or the shared `--check-interval` timer) diffs against the previous snapshot and lists `ADDED` / `CHANGED` / `REMOVED` with sizes, counters, last scan time and per-file read errors.

Details: the path is resolved **on the server side**; directories are not tracked (files and symlinks only); default limits — 200 000 files and 2 GiB total (exceeding them fails the scan with an explicit error); files changed mid-scan produce errors, not broken hashes; deleting/moving the watched folder entirely is a fatal scan error with a clear message (watching stays on so you can restore or stop); the path is remembered in the browser (localStorage).

This is monitoring, not proof: nothing is signed here. For provable state use `snapshot` + `verify`.

---

## Panel JSON API

| Method & path | Purpose |
|---|---|
| `GET /api/status` | general poll: version, host, Baseline, last check summary |
| `POST /api/check` | start a check (202 / 429) |
| `GET /api/check/results` | full results of the last check, including the file list |
| `GET /api/watch` | watch state |
| `POST /api/watch` | enable watch: body `{"path": "..."}` |
| `POST /api/watch/scan` | scan the watched folder now (202 / 429) |
| `POST /api/watch/stop` | disable watch |
| `GET /api/sessions` | saved working sessions |
| `GET /api/requests` | change requests |
| `GET /api/journal` | journal entries and hash-chain verification result |

Codes: `200` ok, `202` accepted (running in background), `400` bad request (non-existent path, not a directory, malformed JSON), `405` wrong method, `429` too frequent.

```bash
curl -s http://127.0.0.1:8080/api/status | jq .
curl -s -X POST http://127.0.0.1:8080/api/check
curl -s http://127.0.0.1:8080/api/check/results | jq '.last_check.results'
curl -s -X POST http://127.0.0.1:8080/api/watch -H 'Content-Type: application/json' -d '{"path": "/srv/incoming"}'
```

---

## Docker

```bash
docker build -t changeproof .
docker run --rm -p 127.0.0.1:8080:8080 -v "$PWD/data:/data" changeproof
```

Image details: multi-stage build (`golang:1.27-alpine` → `alpine:3.20`), CGO off (static binary), version via `--build-arg CHANGEPROOF_VERSION`, non-root user `changeproof`, working volume `/data`, `HEALTHCHECK` hitting `/api/status` every 30s, `CMD` starts the panel on `0.0.0.0:8080` with artifacts from `/data`.

Inside the container the panel must bind `0.0.0.0` (otherwise the published port does not work); the security boundary is publishing the port to the host's loopback (`-p 127.0.0.1:8080:8080`).

Preparing artifacts in the container:

```bash
mkdir -p data monitored

docker run --rm -v "$PWD/data:/data" changeproof \
  init-key --pin \
  --private-key /data/baseline_private.key \
  --public-key  /data/baseline_public.key

docker run --rm -v "$PWD/data:/data" -v "$PWD/monitored:/monitored:ro" changeproof \
  snapshot --root /monitored \
  --baseline /data/baseline.json \
  --signature /data/baseline.sig

docker run --rm -v "$PWD/data:/data" changeproof \
  verify \
  --baseline /data/baseline.json \
  --signature /data/baseline.sig \
  --public-key /data/baseline_public.key \
  --pin-file /data/baseline_public.key.pin
```

`docker-compose.yml` in the repo root builds the image, publishes `127.0.0.1:8080` and mounts `./data` (`docker compose up`).

**Security rule:** never mount the private key into the panel container. The panel needs only the public key, the pin file, the Baseline and the signature. The private key belongs where you run `snapshot` or `rotate-key`.

---

## Automation: cron and systemd

Every 15 minutes, notify only on deviations:

```cron
*/15 * * * * /usr/local/bin/changeproof verify --scope /etc/cp/scope.json >> /var/log/changeproof/verify.log 2>&1 || \
  /usr/local/bin/changeproof-notify "ChangeProof: deviations on $(hostname)"
```

`verify` exits 3 only on deviations, so `||` fires exactly then. To distinguish runtime errors (exit 1) from deviations, check `$?` in a wrapper script.

systemd equivalent:

```ini
# /etc/systemd/system/changeproof-verify.service
[Unit]
Description=ChangeProof verify

[Service]
Type=oneshot
ExecStart=/usr/local/bin/changeproof verify --scope /etc/cp/scope.json
```

```ini
# /etc/systemd/system/changeproof-verify.timer
[Unit]
Description=Run ChangeProof verify every 15 minutes

[Timer]
OnCalendar=*:0/15
Persistent=true

[Install]
WantedBy=timers.target
```

For external systems: `verify ... --report /var/lib/changeproof/report.json` — the file is written atomically and can be parsed at any moment.

---

## Security model

What is protected and how:

**Baseline signature.** Ed25519 over `baseline.json`. Replacing the Baseline without re-signing is caught immediately.

**Public key pinning.** The public key is checked against its SHA-256 fingerprint from a pin file or `--trusted-key-sha256`; comparison is constant-time (`crypto/subtle`). Practical rule: **keep the pin/fingerprint outside the machine** (secrets manager, another server).

**Keys.** Private key is forced to `0600` on Unix and a per-account ACL via `icacls` on Windows; key bytes are zeroed in memory after use; `init-key` refuses to overwrite existing keys; `rotate-key` validates the pair, backs it up, and everything goes through a transaction journal with rollback.

**Disk writes.** All important files (Baseline, signature, pin, journals, reports) are written atomically: temp file in the same directory → fsync → rename → directory fsync. Replacing the "Baseline + signature" pair is a journaled transaction; a failure on any step is rolled back on the next run.

**Reads.** Baseline is limited to 64 MiB, keys/signatures to 64 KiB, signed files to 256 MiB — a huge corrupted file cannot exhaust memory. Baseline paths are validated against root escape (path traversal).

**Hashing.** The file's size and mtime are compared before and after reading — content modified mid-scan never enters the Baseline as a "torn" hash.

**Panel.** Read-only, no auth. Loopback by default; network access only via explicit `--allow-non-loopback`; security headers; manual operation throttling.

**What this model does NOT protect against:** a root-level attacker on the same machine can replace keys, pins, and ChangeProof itself — pinning only makes sense when the fingerprint lives outside the compromised machine. Watch mode is monitoring, not proof. The panel is not meant for the open internet.

---

## Troubleshooting

**"for verification, --trusted-key-sha256 or a separately protected --pin-file is required"** — no trust anchor given. Lost the pin? Recreate it for the existing pair: `changeproof init-key --pin-only`.

**"pinned key check failed: the public key does not match the trusted fingerprint"** — keys were rotated but the pin belongs to the old pair. Confirm the new fingerprint out-of-band, then `init-key --pin-only`.

**"transaction journal paths do not match the current paths"** — a journal left over from a different artifact location. The journal sits next to the Baseline (`<baseline>.transaction`); if the artifacts are fine and the leftovers are from experiments, remove `*.transaction` / `*.transaction.committed`.

**Panel: "Baseline not found"** — the `web` flags point at paths where no Baseline exists yet. Run `snapshot` with the same `--baseline/--signature`.

**Watch: "watched folder is unavailable"** — the folder was deleted/moved. Restore it and hit "Scan now", or stop watching and pick another path.

**Many `UNEXPECTED` after the first `verify`** — the Baseline/signature/keys probably sit inside `--root` and end up in the snapshot. Keep artifacts outside the monitored folder.

**Windows: "cannot determine the Windows account for the private key ACL"** — `SystemRoot`/`USERNAME` are not set (typical for service contexts). Run under an account with a normal environment or set the variables explicitly.

**Exit code 1 vs 3** — `1` means the check could not run; `3` means it ran and found deviations. In monitoring treat `1` as a separate problem.

---

## Limitations

- Remote server state collection and management are not implemented; local sessions and requests are available through the CLI and panel.
- The panel works with a local Baseline and local CLI stores; remote checks require running ChangeProof on the target machine.
- No inotify/FSEvents: changes are visible on the next scan/check, not instantly.
- Baselines are portable only between same-OS machines (native path separators).
- v0.1.0: the Baseline and report formats are a public contract, but CLI interfaces may still change.

---

## Project layout

```
cmd/changeproof/        CLI: main.go (command routing), cli_flags.go (flags),
                        snapshot_cmd.go, verify_cmd.go, recovery.go (Baseline transaction)
internal/snapshot/      Baseline structures + SHA-256 with race protection
internal/scanner/       directory traversal (files/dirs/symlinks)
internal/storage/       Baseline read/write, path traversal validation
internal/integrity/     Ed25519: keys, signing, pinning, rotation; key permissions
internal/checker/       disk vs Baseline comparison, statuses
internal/reporter/      text and JSON reports
internal/config/        scope file
internal/filetx/        atomic writes, journals, backups, read limits, fsync
internal/collectors/    system information (collect and the panel)
internal/web/           panel: server.go (routes), state.go (state),
                        workspace.go (read-only CLI stores),
                        check.go (verification), watch.go (watch mode)
internal/version/       version (baked via -ldflags)
web/                    panel templates, styles, JS (embedded into the binary)
```

The detailed "want to change X — go here" map: [ARCHITECTURE.md](ARCHITECTURE.md).

---

## Development

```bash
gofmt -w .
go vet ./...
go test -race ./...
docker build -t changeproof .
```

CI: a single workflow — gofmt, vet, race-enabled tests on Linux and Windows; pushing a `v*` tag publishes a Release with binaries for both platforms and `SHA256SUMS.txt`.

History — [CHANGELOG.md](CHANGELOG.md), vulnerability reporting — [SECURITY.md](SECURITY.md).

---

## License and author

[MIT](LICENSE). Author: **Foggez-rfs** · [GitHub](https://github.com/Foggez-rfs)
