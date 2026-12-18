package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoadScope(t *testing.T) {
	testDirectory := t.TempDir()
	rootDirectory := filepath.Join(testDirectory, "server")
	scopePath := filepath.Join(testDirectory, "scope.json")

	content := []byte(`{
  "root": "` + rootDirectory + `",
  "baseline": "` + filepath.Join(testDirectory, "baseline.json") + `",
  "signature": "` + filepath.Join(testDirectory, "baseline.sig") + `",
  "private_key": "` + filepath.Join(testDirectory, "private.key") + `"
}`)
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
