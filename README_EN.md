# ChangeProof

**A tool for verifying configuration changes in IT infrastructure.**

ChangeProof is a Go-based project focused on tracking and verifying configuration changes on servers.

The idea is simple: before changing a system, we should know its current state. After the change, we should be able to check what actually changed and whether the result matches the original plan.

## Why ChangeProof?

Server administration often involves changes that may affect other parts of a system.

For example:
- SSH configuration updates;
- network configuration changes;
- service configuration updates;
- modifications to system files.

A command completing successfully does not necessarily mean that the system is in the expected state.

ChangeProof is being developed to make infrastructure changes easier to understand, compare, and verify.

## How is it supposed to work?

The core concept is based on three system states:

1. **BEFORE** — the system state before a change.
2. **EXPECTED** — the desired state defined in advance.
3. **AFTER** — the actual system state after the change.

The system is intended to compare these states, identify unexpected differences, and generate a clear report.

## Development Goals

The project currently focuses on the following areas:

- Collecting system information.
- Creating configuration snapshots.
- Comparing system states.
- Verifying expected results.
- Detecting unexpected changes.
- Generating reports.
- Checking the integrity of collected data.

In the future, ChangeProof is intended to evolve into a hybrid infrastructure management and verification system. The goal is to help administrators plan, apply, and verify server configuration changes.

## Current Status

ChangeProof is in an early stage of development.

The current implementation includes initial versions of:

- File scanning.
- Snapshot creation.
- State comparison.
- Change verification.
- Data integrity checks.
- Basic system information collection.
- Unit tests.

Many features are still under development. The current version is not intended for managing production corporate infrastructure.

## Technologies

- **Go** — primary programming language.
- **Git** — version control.
- **GitHub** — source code hosting.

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
│   └── storage/
├── testdata/
├── .gitignore
├── go.mod
└── README.md
```

## Getting Started

Make sure Go is installed on your system.

Build the project:

```powershell
go build -o changeproof.exe ./cmd/changeproof
```

Run the tests:

```powershell
go test ./...
```

## Development Principles

The project follows several development principles:

- Readable and maintainable code.
- Predictable system behavior.
- Verification of results, not just execution status.
- Security-conscious handling of configuration data.
- Gradual and controlled feature development.
- Testing before introducing new functionality.

## Author

**Foggez-rfs**

ChangeProof is an independent development project. It is being built step by step, starting with basic configuration verification and moving toward a more complete infrastructure administration and verification system.