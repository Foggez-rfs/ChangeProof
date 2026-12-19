package config

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestLoadScope(t *testing.T) {
	testDirectory := t.TempDir()
	rootDirectory := filepath.Join(testDirectory, "server")
	scopePath := filepath.Join(testDirectory, "scope.json")

	content, err := json.Marshal(map[string]string{
		"root":        rootDirectory,
		"baseline":    filepath.Join(testDirectory, "baseline.json"),
		"signature":   filepath.Join(testDirectory, "baseline.sig"),
		"private_key": filepath.Join(testDirectory, "private.key"),
	})
	if err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(scopePath, content, 0600); err != nil {
		t.Fatal(err)
	}

	scope, err := LoadScope(scopePath)
	if err != nil {
		t.Fatal(err)
	}
	if scope.RootDirectory != rootDirectory {
		t.Fatalf("unexpected root: %s", scope.RootDirectory)
	}
	if scope.SnapshotPath == "" {
		t.Fatal("baseline not loaded")
	}
}

func TestLoadScopeRejectsMissingRequiredField(t *testing.T) {
	testDirectory := t.TempDir()
	scopePath := filepath.Join(testDirectory, "scope.json")
	if err := os.WriteFile(scopePath, []byte(`{"root":"C:/Server"}`), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadScope(scopePath); err == nil {
		t.Fatal("expected missing baseline error")
	}
}

func TestLoadScopeResolvesRelativePathsFromScopeFile(t *testing.T) {
	testDirectory := t.TempDir()
	scopeDirectory := filepath.Join(testDirectory, "config")
	if err := os.MkdirAll(scopeDirectory, 0700); err != nil {
		t.Fatal(err)
	}
	scopePath := filepath.Join(scopeDirectory, "scope.json")

	content := []byte(`{
  "root": "../server",
  "baseline": "../state/baseline.json",
  "signature": "../state/baseline.sig",
  "private_key": "../keys/private.key",
  "public_key": "../keys/public.key",
  "pin_file": "../keys/public.pin",
  "report": "../state/report.json"
}`)
	if err := os.WriteFile(scopePath, content, 0600); err != nil {
		t.Fatal(err)
	}

	scope, err := LoadScope(scopePath)
	if err != nil {
		t.Fatal(err)
	}
	if scope.RootDirectory != filepath.Join(testDirectory, "server") {
		t.Fatalf("unexpected root: %s", scope.RootDirectory)
	}
	if scope.SnapshotPath != filepath.Join(testDirectory, "state", "baseline.json") {
		t.Fatalf("unexpected baseline: %s", scope.SnapshotPath)
	}
	if scope.PrivateKeyPath != filepath.Join(testDirectory, "keys", "private.key") {
		t.Fatalf("unexpected private key: %s", scope.PrivateKeyPath)
	}
	if scope.PinPath != filepath.Join(testDirectory, "keys", "public.pin") {
		t.Fatalf("unexpected pin path: %s", scope.PinPath)
	}
}

func TestLoadScopeRejectsUnknownFields(t *testing.T) {
	testDirectory := t.TempDir()
	scopePath := filepath.Join(testDirectory, "scope.json")
	content := []byte(`{"root":"server","baseline":"b.json","signature":"b.sig","unexpected":true}`)
	if err := os.WriteFile(scopePath, content, 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadScope(scopePath); err == nil {
		t.Fatal("expected unknown field rejection")
	}
}
