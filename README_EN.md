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

Download the Windows x64 build:

[**ChangeProof v1.0.0 — Download**](https://github.com/Foggez-rfs/ChangeProof/releases/tag/v1.0.0)

Run using PowerShell:

```powershell
.\changeproof-windows-amd64.exe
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

**v1.0.0 — First Official Release.**

The project is in early development. Remote server management and automated configuration changes are not implemented yet.

## Author

**Foggez-rfs** · [GitHub](https://github.com/Foggez-rfs)