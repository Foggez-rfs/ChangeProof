# ChangeProof

**ChangeProof** is a tool for detecting and verifying changes in files and IT infrastructure state.

Built with Go for system administrators and infrastructure specialists.

## Features

- Baseline snapshot creation.
- File, directory, and symlink scanning.
- Detection of added, modified, and deleted files.
- Integrity verification using SHA-256 and Ed25519.
- Trusted public key pinning.
- Key rotation with backup support.
- Text and JSON verification reports.
- Exit codes for automation (cron, CI, monitoring).
- Windows and Linux system information collection (`collect`).
- **Live web panel** with automatic checks and real-time data.
- Official Docker image and docker-compose setup.

## Supported Platforms

- Windows x64
- Linux x64

## Installation

Prebuilt binaries are published in the [Releases](https://github.com/Foggez-rfs/ChangeProof/releases) section for every `v*` tag, along with `SHA256SUMS.txt`.

After downloading, verify the checksum:

```bash
sha256sum -c SHA256SUMS.txt
```

Building from source requires Go 1.27 or newer:

```bash
go build -o changeproof ./cmd/changeproof
```

## Quick Start

```bash
./changeproof init-key --pin
./changeproof snapshot --root /etc/monitoring
./changeproof verify --trusted-key-sha256 "<trusted fingerprint>"
```

Store the trusted public key fingerprint separately and verify it through a trusted channel. Do not store it alongside the mutable Baseline and public key.

> **Note:** the scan root is required (`--root` or `--scope`) — there is no default test-data path.

## Commands

| Command | Description |
|---|---|
| `init-key` | Generate a key pair (and pin file) |
| `snapshot` | Create a Baseline |
| `verify` | Verify changes and integrity |
| `rotate-key` | Rotate keys |
| `collect` | System information as JSON |
| `web` | Live web panel |
| `version` | Show version |
| `help` | Show help |

## Exit codes (`verify`)

| Code | Meaning |
|---|---|
| `0` | No deviations |
| `1` | Runtime error (signature check failed, files unavailable) |
| `2` | Usage error |
| `3` | Deviations from the Baseline detected |

The set of statuses that produce code `3` is configured via `--fail-on`:

```bash
changeproof verify ... --fail-on changed,missing,unexpected
changeproof verify ... --fail-on all      # including inconclusive
changeproof verify ... --fail-on none     # always 0
```

## Scope file

A shared configuration file for `snapshot`, `verify`, and `web`:

```json
{
  "root": "/srv/monitoring",
  "baseline": "state/baseline.json",
  "signature": "state/baseline.sig",
  "private_key": "keys/baseline_private.key",
  "public_key": "keys/baseline_public.key",
  "pin_file": "keys/baseline_public.key.pin",
  "report": "state/report.json"
}
```

Relative paths are resolved against the **scope file directory**. Required fields: `root`, `baseline`, `signature`. Unknown fields are rejected.

## Live web panel

```bash
changeproof web --baseline state/baseline.json --signature state/baseline.sig --public-key keys/baseline_public.key --pin-file keys/baseline_public.key.pin
```

- Binds to **loopback only** by default (`127.0.0.1:8080`).
- Shows real data: Baseline counts, host information, uptime.
- Automatic verification every 60 seconds (`--check-interval`), plus a "Check now" button.
- The panel is **read-only** and unauthenticated — do not expose it to untrusted networks.
- Use `--allow-non-loopback` explicitly for remote access (e.g., in a container).

## Docker

```bash
docker build -t changeproof .
docker run --rm -p 127.0.0.1:8080:8080 -v "$PWD/data:/data" changeproof
# or
docker compose up
```

Inside the container the panel binds to `0.0.0.0:8080`; publish the port to `127.0.0.1` on the host. Do **not** mount the private key into the panel container.

## Security

ChangeProof uses SHA-256 for file integrity checking and Ed25519 for Baseline digital signatures. SHA-256 fingerprint pinning is supported for public key trust verification (constant-time comparison).

- Private key permissions are enforced (`0600` on Unix, per-account ACL via `icacls` on Windows).
- Baseline, signatures, and keys are read with size limits; writes are atomic and journaled.
- Baselines are portable only between machines of the same OS (native path separators).

See [SECURITY.md](SECURITY.md) for vulnerability reporting.

## Current Limitations

- Remote server state collection is not implemented (`internal/session`, `internal/comparison`, `internal/changes` are building blocks for future versions).
- Full server management is not implemented.
- Automated configuration changes are not implemented.
- The web panel works with a single local Baseline.

ChangeProof v0.1.0 is an experimental release. Features and interfaces may change in future versions.

## Development

```bash
gofmt -l .
go vet ./...
go test -race ./...
docker build -t changeproof .
```

See [ARCHITECTURE.md](ARCHITECTURE.md) for a code map, [CONTRIBUTING.md](CONTRIBUTING.md) and [CHANGELOG.md](CHANGELOG.md).

## License

Released under the [MIT](LICENSE) license.

## Author

**Foggez-rfs** · [GitHub](https://github.com/Foggez-rfs)
