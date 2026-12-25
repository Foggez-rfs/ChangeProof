package snapshot

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"testing"
)

func TestCalculateHashReturnsStableHash(t *testing.T) {
	testDirectory := t.TempDir()
	filePath := filepath.Join(testDirectory, "config.txt")

	content := []byte("ssh_port = 22")
	if err := os.WriteFile(filePath, content, 0600); err != nil {
		t.Fatal(err)
	}

	file, err := CalculateHash(filePath)
	if err != nil {
		t.Fatalf("не удалось вычислить хеш: %v", err)
	}

	expected := sha256.Sum256(content)
	if file.Hash != hex.EncodeToString(expected[:]) {
		t.Fatalf("неожиданный хеш: %s", file.Hash)
	}
	if file.Size != int64(len(content)) {
		t.Fatalf("неожиданный размер: %d", file.Size)
	}
	if file.FilePath != filePath {
		t.Fatalf("неожиданный путь: %s", file.FilePath)
	}
}

func TestCalculateHashIsDeterministic(t *testing.T) {
	testDirectory := t.TempDir()
	filePath := filepath.Join(testDirectory, "config.txt")
	if err := os.WriteFile(filePath, []byte("same content"), 0600); err != nil {
		t.Fatal(err)
	}

	first, err := CalculateHash(filePath)
	if err != nil {
		t.Fatal(err)
	}
	second, err := CalculateHash(filePath)
	if err != nil {
		t.Fatal(err)
	}

	if first.Hash != second.Hash {
		t.Fatalf("хеш нестабилен: %s != %s", first.Hash, second.Hash)
	}
}

func TestCalculateHashRejectsSymlink(t *testing.T) {
	testDirectory := t.TempDir()
	targetPath := filepath.Join(testDirectory, "target.txt")
	if err := os.WriteFile(targetPath, []byte("target"), 0600); err != nil {
		t.Fatal(err)
	}

	linkPath := filepath.Join(testDirectory, "link.txt")
	if err := os.Symlink(targetPath, linkPath); err != nil {
		t.Skipf("символические ссылки недоступны: %v", err)
	}

	if _, err := CalculateHash(linkPath); err == nil {
		t.Fatal("ожидался отказ для символической ссылки")
	}
}

func TestCalculateHashRejectsDirectory(t *testing.T) {
	testDirectory := t.TempDir()
	if _, err := CalculateHash(testDirectory); err == nil {
		t.Fatal("ожидался отказ для директории")
	}
}

func TestCalculateHashRejectsMissingFile(t *testing.T) {
	testDirectory := t.TempDir()
	missingPath := filepath.Join(testDirectory, "missing.txt")

	if _, err := CalculateHash(missingPath); err == nil {
		t.Fatal("ожидался отказ для отсутствующего файла")
	}
}
