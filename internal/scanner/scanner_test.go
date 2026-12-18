package scanner

import (
	"os"
	"path/filepath"
	"testing"
)

func TestScanFilesFindsNestedFiles(t *testing.T) {
	rootDirectory := t.TempDir()

	nestedDirectory := filepath.Join(
		rootDirectory,
		"logs",
		"archive",
	)

	if err := os.MkdirAll(nestedDirectory, 0700); err != nil {
		t.Fatal(err)
	}

	expectedFile := filepath.Join(nestedDirectory, "new.log")

	if err := os.WriteFile(
		expectedFile,
		[]byte("test log"),
		0600,
	); err != nil {
		t.Fatal(err)
	}

	files, err := ScanFiles(rootDirectory)

	if err != nil {
		t.Fatal(err)
	}

	if len(files) != 1 {
		t.Fatalf(
			"Ожидался один файл, получено: %d",
			len(files),
		)
	}

	if filepath.Clean(files[0]) != filepath.Clean(expectedFile) {
		t.Fatalf(
			"Ожидался файл %s, получен %s",
			expectedFile,
			files[0],
		)
	}
}

func TestScanSymlinksFindsLink(t *testing.T) {
	rootDirectory := t.TempDir()
	targetPath := filepath.Join(rootDirectory, "target.txt")
	linkPath := filepath.Join(rootDirectory, "config.txt")

	if err := os.WriteFile(targetPath, []byte("test"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(targetPath, linkPath); err != nil {
		t.Skipf("символические ссылки недоступны: %v", err)
	}

	symlinks, err := ScanSymlinks(rootDirectory)
	if err != nil {
		t.Fatal(err)
	}
	if len(symlinks) != 1 {
		t.Fatalf("ожидалась одна символическая ссылка, получено: %d", len(symlinks))
	}
	if filepath.Clean(symlinks[0].LinkPath) != filepath.Clean(linkPath) {
		t.Fatalf("ожидалась ссылка %s, получена %s", linkPath, symlinks[0].LinkPath)
	}
}
