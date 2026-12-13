# ChangeProof

**ChangeProof** is a Go-based tool for detecting and verifying changes in files and IT infrastructure state.

Designed for system administrators.

## Features

- Baseline snapshot creation.
- File and directory scanning.
- Detection of added, modified, and deleted files.
- Integrity verification using Ed25519.
- Report generation.
- Basic Windows and Linux system information collection.
- Local web interface.

## Installation

There is no stable public build yet: the `v1.0.0` GitHub release is still a draft.

To build from source, Go 1.27 or newer is required:

```powershell
go build -o changeproof.exe ./cmd/changeproof
```

Commands use relative paths for data and keys, so run the program from the repository root:

```powershell
.\changeproof.exe init-key
.\changeproof.exe snapshot
.\changeproof.exe verify
```

## Commands

| Command | Description |
|---|---|
| `init-key` | Generate keys |
| `snapshot` | Create a Baseline |
| `verify` | Verify changes |
| `web` | Start the web interface |

## Technologies

Go · HTML · CSS · JavaScript · Ed25519 · SHA-256

## Status

**Early development.** `v1.0.0` is still a draft, not a published stable release.

The web interface is currently a demo. Remote state collection and server management are not implemented; automated configuration changes are not planned in the current roadmap.

## Roadmap

Indicative roadmap through April 1, 2027; dates and scope may change based on validation results.

- **December 2026 – January 2027:** configurable paths and a more reliable CLI; safer key, baseline, and error handling; expanded tests.
- **February 2027:** integrate Linux and Windows system collection, improve state comparison, and connect the web interface to real data.
- **March 2027:** limited, secure remote collection from explicitly registered nodes; CI, verifiable builds, and documentation.
- **By April 1, 2027:** stabilization, cross-platform validation, and a public release if quality and security criteria are met.

The roadmap does not include AI features, automated configuration changes, or arbitrary command execution on remote servers.

## Author

**Foggez-rfs** · [GitHub](https://github.com/Foggez-rfs)