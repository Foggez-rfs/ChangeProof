package filetx

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestWriteJSONAtomicRoundTrip(t *testing.T) {
	testDirectory := t.TempDir()
	path := filepath.Join(testDirectory, "journal.json")

	transaction := struct {
		SnapshotPath string `json:"snapshot_path"`
		Existed      bool   `json:"existed"`
	}{
		SnapshotPath: "/tmp/baseline.json",
		Existed:      true,
	}

	if err := WriteJSONAtomic(path, ".test-*.tmp", transaction); err != nil {
		t.Fatalf("не удалось записать JSON: %v", err)
	}

	content, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("не удалось прочитать записанный файл: %v", err)
	}

	var restored struct {
		SnapshotPath string `json:"snapshot_path"`
		Existed      bool   `json:"existed"`
	}
	if err := json.Unmarshal(content, &restored); err != nil {
		t.Fatalf("записанный файл не является корректным JSON: %v", err)
	}
	if restored.SnapshotPath != transaction.SnapshotPath || restored.Existed != transaction.Existed {
		t.Fatalf("данные не совпали после записи: %+v", restored)
	}
}

func TestWriteDurableAtomicReplacesExistingFile(t *testing.T) {
	testDirectory := t.TempDir()
	path := filepath.Join(testDirectory, "marker")

	if err := os.WriteFile(path, []byte("old"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := WriteDurableAtomic(path, ".test-*.tmp", []byte("new")); err != nil {
		t.Fatalf("не удалось записать файл: %v", err)
	}

	content, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(content) != "new" {
		t.Fatalf("ожидалось \"new\", получено %q", content)
	}

	entries, err := os.ReadDir(testDirectory)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 {
		t.Fatalf("временные файлы остались в каталоге: %d записей", len(entries))
	}
}

func TestWriteCommitMarker(t *testing.T) {
	testDirectory := t.TempDir()
	path := filepath.Join(testDirectory, "committed")

	if err := WriteCommitMarker(path); err != nil {
		t.Fatalf("не удалось записать маркер: %v", err)
	}

	content, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(content) != "committed\n" {
		t.Fatalf("неожиданное содержимое маркера: %q", content)
	}
}

func TestCreateBackupCopy(t *testing.T) {
	testDirectory := t.TempDir()
	path := filepath.Join(testDirectory, "baseline.json")

	backupPath, existed, err := CreateBackupCopy(path)
	if err != nil {
		t.Fatalf("отсутствующий файл не должен вызывать ошибку: %v", err)
	}
	if existed || backupPath != "" {
		t.Fatalf("для отсутствующего файла backup не ожидался: %s %v", backupPath, existed)
	}

	if err := os.WriteFile(path, []byte("baseline"), 0600); err != nil {
		t.Fatal(err)
	}

	backupPath, existed, err = CreateBackupCopy(path)
	if err != nil {
		t.Fatalf("не удалось создать backup: %v", err)
	}
	if !existed {
		t.Fatal("backup для существующего файла не создан")
	}
	if !strings.HasPrefix(filepath.Base(backupPath), ".baseline.json.backup-") {
		t.Fatalf("неожиданное имя backup: %s", backupPath)
	}

	content, err := os.ReadFile(backupPath)
	if err != nil {
		t.Fatal(err)
	}
	if string(content) != "baseline" {
		t.Fatalf("содержимое backup не совпало: %q", content)
	}
}

func TestPathHasTempPrefix(t *testing.T) {
	destination := filepath.Join("state", "baseline.json")

	if !PathHasTempPrefix(destination, filepath.Join("state", ".baseline.json.backup-123"), ".baseline.json.backup-") {
		t.Fatal("корректный backup-путь не принят")
	}
	if PathHasTempPrefix(destination, filepath.Join("other", ".baseline.json.backup-123"), ".baseline.json.backup-") {
		t.Fatal("путь из чужого каталога принят")
	}
	if PathHasTempPrefix(destination, filepath.Join("state", ".signature.backup-123"), ".baseline.json.backup-") {
		t.Fatal("путь с неверным префиксом принят")
	}
	if PathHasTempPrefix(destination, "", ".baseline.json.backup-") {
		t.Fatal("пустой путь принят")
	}
}

func TestReadFileLimited(t *testing.T) {
	testDirectory := t.TempDir()
	path := filepath.Join(testDirectory, "small.txt")
	if err := os.WriteFile(path, []byte("data"), 0600); err != nil {
		t.Fatal(err)
	}

	content, err := ReadFileLimited(path, 1<<20)
	if err != nil {
		t.Fatalf("маленький файл не прочитан: %v", err)
	}
	if string(content) != "data" {
		t.Fatalf("неожиданное содержимое: %q", content)
	}

	if _, err := ReadFileLimited(path, 1); err == nil {
		t.Fatal("ожидался отказ для файла больше лимита")
	}
}

func TestReserveTempPathReturnsUniquePaths(t *testing.T) {
	testDirectory := t.TempDir()

	first, err := ReserveTempPath(testDirectory, ".temp-")
	if err != nil {
		t.Fatal(err)
	}
	second, err := ReserveTempPath(testDirectory, ".temp-")
	if err != nil {
		t.Fatal(err)
	}

	if first == second {
		t.Fatal("пути не уникальны")
	}
	if filepath.Dir(first) != testDirectory {
		t.Fatalf("файл создан не в запрошенном каталоге: %s", first)
	}
	if _, err := os.Stat(first); !os.IsNotExist(err) {
		t.Fatalf("резервный путь не должен существовать сразу после выделения: %v", err)
	}
}

func TestSyncDirOnExistingDirectory(t *testing.T) {
	if err := SyncDir(t.TempDir()); err != nil {
		t.Fatalf("SyncDir на обычном каталоге не должен падать: %v", err)
	}
	if err := SyncDir(filepath.Join(t.TempDir(), "no-such-dir")); err == nil {
		t.Fatal("ожидалась ошибка для несуществующего каталога")
	}
}
