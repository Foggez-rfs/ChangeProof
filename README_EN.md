# ChangeProof

**ChangeProof** is a tool for detecting and verifying changes in files and IT infrastructure state.

Built with Go for system administrators and infrastructure specialists.

## Features

- Baseline snapshot creation.
- File and directory scanning.
- Detection of added, modified, and deleted files.
- Integrity verification using SHA-256 and Ed25519.
- Trusted public key pinning.
- Key rotation with backup support.
- Verification report generation.
- Basic Windows and Linux system information collection.
- Local web interface.

## Supported Platforms

- Windows x64
- Linux x64

## Installation

Prebuilt binaries are available in the [Releases](https://github.com/Foggez-rfs/ChangeProof/releases) section.

After downloading, verify the executable's checksum using the corresponding `SHA256SUMS.txt` file.

Building from source requires Go 1.27 or newer:

```powershell
go build -o changeproof.exe ./cmd/changeproof
```

## Quick Start

Run the application from the project root when using default paths.

```powershell
.\changeproof.exe init-key --pin
.\changeproof.exe snapshot
.\changeproof.exe verify --trusted-key-sha256 "<trusted fingerprint>"
```

Store the trusted public key fingerprint separately and verify it through a trusted channel. Do not store it alongside the mutable Baseline and public key.

## Commands

| Command | Description |
|---|---|
| `init-key` | Generate a key pair |
| `snapshot` | Create a Baseline |
| `verify` | Verify changes and integrity |
| `rotate-key` | Rotate keys |
| `web` | Start the local web interface |

## Security

ChangeProof uses SHA-256 for file integrity checking and Ed25519 for Baseline digital signatures.

SHA-256 fingerprint pinning is supported for public key trust verification. Private keys and trusted fingerprints should be stored securely with restricted access.

## Current Limitations

- Remote server state collection is not implemented.
- Full server management is not implemented.
- The web interface is currently a demonstration.
- Automated configuration changes are not implemented.

ChangeProof v0.0.1 is an experimental release. Features and interfaces may change in future versions.

## Technologies

Go · HTML · CSS · JavaScript · SHA-256 · Ed25519

## Author

**Foggez-rfs** · [GitHub](https://github.com/Foggez-rfs)