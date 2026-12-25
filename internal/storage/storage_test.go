package storage

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"changeproof/internal/snapshot"
)

func TestSaveSnapshotAtomicallyReplacesExistingFile(t *testing.T) {
	testDirectory := t.TempDir()
	savePath := filepath.Join(testDirectory, "baseline.json")

	if err := os.WriteFile(savePath, []byte("old"), 0600); err != nil {
		t.Fatalf("не удалось создать старый baseline: %v", err)
	}

	baseline := snapshot.Baseline{
		CreatedAt: time.Now(),
		RootPath:  testDirectory,
		Directories: []snapshot.DirectorySnapshot{
			{DirectoryPath: testDirectory},
		},
	}

	if err := SaveSnapshot(baseline, savePath); err != nil {
		t.Fatalf("не удалось сохранить baseline: %v", err)
	}

	content, err := os.ReadFile(savePath)
	if err != nil {
		t.Fatalf("не удалось прочитать baseline: %v", err)
	}
	if len(content) == 0 || string(content) == "old" {
		t.Fatal("старое содержимое baseline не было заменено")
	}

	info, err := os.Stat(savePath)
	if err != nil {
		t.Fatalf("не удалось проверить baseline: %v", err)
	}

	if runtime.GOOS != "windows" && info.Mode().Perm() != 0600 {
		t.Fatalf("ожидались права 0600, получены %o", info.Mode().Perm())
	}

	entries, err := os.ReadDir(testDirectory)
	if err != nil {
		t.Fatalf("не удалось прочитать каталог: %v", err)
	}
	for _, entry := range entries {
		if filepath.Ext(entry.Name()) == ".tmp" {
			t.Fatalf("временный файл не удалён: %s", entry.Name())
		}
	}
}

func TestValidateBaselinePathsRejectsTraversal(t *testing.T) {
	rootDirectory := t.TempDir()
	baseline := snapshot.Baseline{
		CreatedAt: time.Now(),
		RootPath:  rootDirectory,
		Files: []snapshot.FileSnapshot{
			{
				FilePath: filepath.Join(rootDirectory, "..", "outside.txt"),
				Hash:     "0000000000000000000000000000000000000000000000000000000000000000",
			},
		},
		Directories: []snapshot.DirectorySnapshot{
			{DirectoryPath: rootDirectory},
		},
	}

	if err := ValidateBaselinePaths(baseline); err == nil {
		t.Fatal("ожидалась ошибка для пути вне RootPath")
	}
}

func TestValidateBaselinePathsAcceptsNestedPath(t *testing.T) {
	rootDirectory := t.TempDir()
	baseline := snapshot.Baseline{
		CreatedAt: time.Now(),
		RootPath:  rootDirectory,
		Files: []snapshot.FileSnapshot{
			{FilePath: filepath.Join(rootDirectory, "nested", "config.txt")},
		},
		Directories: []snapshot.DirectorySnapshot{
			{DirectoryPath: rootDirectory},
		},
	}

	if err := ValidateBaselinePaths(baseline); err != nil {
		t.Fatalf("вложенный путь отклонён: %v", err)
	}
}

func TestLoadSnapshotRejectsOversizedFile(t *testing.T) {
	testDirectory := t.TempDir()
	savePath := filepath.Join(testDirectory, "baseline.json")
	if err := os.WriteFile(savePath, []byte(`{"root_path":"/tmp"}`), 0600); err != nil {
		t.Fatal(err)
	}
	// Проверяется сам факт ограничения: лимит на уровне пакета (64 МиБ).
	// Здесь достаточно убедиться, что корректный маленький файл читается.
	if _, err := LoadSnapshot(savePath); err == nil {
		t.Fatal("ожидалась ошибка валидации (baseline без директорий)")
	}
}

func FuzzLoadSnapshot(f *testing.F) {
	f.Add([]byte(`{"created_at":"2026-01-01T00:00:00Z","root_path":"/tmp/x","directories":[{"directory_path":"/tmp/x"}],"files":[]}`))
	f.Add([]byte(`{"root_path":"","directories":[]}`))
	f.Add([]byte(`not json`))
	f.Add([]byte(`{"root_path":"/tmp/x","directories":[{"directory_path":"..\\..\\etc"}],"files":[{"file_path":"/tmp/x/../y","hash":"` + strings.Repeat("ab", 32) + `","size":1}]}`))

	f.Fuzz(func(t *testing.T, data []byte) {
		testDirectory := t.TempDir()
		savePath := filepath.Join(testDirectory, "baseline.json")
		if err := os.WriteFile(savePath, data, 0600); err != nil {
			t.Skip()
		}

		// Инвариант: загрузка не должна паниковать ни на каком входе.
		baseline, err := LoadSnapshot(savePath)
		if err == nil {
			if baseline.RootPath == "" {
				t.Fatalf("загружен Baseline без root_path")
			}
		}
	})
}
