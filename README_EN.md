# ChangeProof

**ChangeProof** is a tool for detecting and verifying changes in files and IT infrastructure state.

The project is written in Go and is designed to help system administrators monitor integrity and track changes.

> Current version: **v1.0.0 — First Official Release**

## Features

- **Baseline:** Create a baseline snapshot of a file structure.
- **File Scanning:** Scan files and directories.
- **Change Detection:** Detect modified, deleted, and newly created files.
- **Integrity Verification:** Verify Baseline integrity.
- **Digital Signatures:** Cryptographic signing using Ed25519.
- **Reporting:** Generate reports containing verification results.
- **System Collector:** Basic Windows and Linux system information collection.
- **Web Interface:** Local web dashboard.

## How It Works

The core workflow consists of three stages:

1. Create a Baseline representing the initial state.
2. Scan the current state and compare it with the Baseline.
3. Generate a report describing detected changes.

## Technologies

- Go
- HTML
- CSS
- JavaScript
- Ed25519
- SHA-256

## Supported Platforms

- Windows
- Linux

Version `v1.0.0` includes a ready-to-use Windows x64 executable. Linux support exists in selected components, but a separate Linux release binary is not provided yet.

## Installation

Download `changeproof-windows-amd64.exe` from the Releases section.

[Download ChangeProof v1.0.0](https://github.com/Foggez-rfs/ChangeProof/releases/tag/v1.0.0)

Open PowerShell in the download directory and run:

```powershell
.\changeproof-windows-amd64.exe
```

## Commands

```powershell
.\changeproof-windows-amd64.exe init-key
.\changeproof-windows-amd64.exe snapshot
.\changeproof-windows-amd64.exe verify
.\changeproof-windows-amd64.exe web
```

- `init-key` — Generate a cryptographic key pair.
- `snapshot` — Create and sign a Baseline.
- `verify` — Verify the signature and detect changes.
- `web` — Start the local web interface.

## Download Integrity

The release includes `SHA256SUMS.txt`.

To calculate the executable's SHA-256 hash in PowerShell:

```powershell
Get-FileHash .\changeproof-windows-amd64.exe -Algorithm SHA256
```

Compare the result with the value in `SHA256SUMS.txt`.

## Project Structure

```text
ChangeProof/
├── cmd/
│   └── changeproof/
├── internal/
│   ├── changes/
│   ├── checker/
│   ├── collectors/
│   ├── comparison/
│   ├── integrity/
│   ├── reporter/
│   ├── scanner/
│   ├── session/
│   ├── snapshot/
│   ├── storage/
│   └── web/
├── testdata/
└── web/
    ├── static/
    └── templates/
```

## Project Status

ChangeProof is in its early development stage.

Version 1.0.0 provides the foundational mechanisms for snapshot creation, change detection, and cryptographic Baseline verification.

The following features are not implemented yet:

- Remote server connections.
- Full server configuration management.
- Centralized data storage.
- Automated configuration changes.
- Full integration between the web dashboard and operational data.

## Development Principles

- Predictable behavior.
- Verifiable results.
- Minimal unnecessary dependencies.
- Modular architecture.
- Data integrity.

## License

The project license will be specified separately after it has been selected.

## Author

**Foggez-rfs**

GitHub: https://github.com/Foggez-rfs