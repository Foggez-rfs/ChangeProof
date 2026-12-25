package storage

import (
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"changeproof/internal/filetx"
	"changeproof/internal/snapshot"
)

// maxBaselineFileBytes ограничивает размер загружаемого Baseline
// (защита от исчерпания памяти повреждённым или подменённым файлом).
const maxBaselineFileBytes = 64 << 20

// SaveSnapshot сохраняет полный Baseline в JSON.
func SaveSnapshot(baseline snapshot.Baseline, savePath string) error {
	if strings.TrimSpace(baseline.RootPath) == "" {
		return fmt.Errorf("не указана корневая директория")
	}

	if len(baseline.Directories) == 0 {
		return fmt.Errorf("список директорий пуст")
	}

	if err := ValidateBaselinePaths(baseline); err != nil {
		return err
	}

	jsonData, err := json.MarshalIndent(baseline, "", "  ")
	if err != nil {
		return fmt.Errorf("не удалось создать JSON: %w", err)
	}

	saveDirectory := filepath.Dir(savePath)

	if err := os.MkdirAll(saveDirectory, 0755); err != nil {
		return fmt.Errorf("не удалось создать директорию снимка: %w", err)
	}

	tempFile, err := os.CreateTemp(saveDirectory, ".baseline-*.tmp")
	if err != nil {
		return fmt.Errorf("не удалось создать временный снимок: %w", err)
	}
	tempPath := tempFile.Name()

	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tempPath)
		}
	}()

	if err := tempFile.Chmod(0600); err != nil {
		_ = tempFile.Close()
		return fmt.Errorf("не удалось установить права временного снимка: %w", err)
	}

	if _, err := tempFile.Write(jsonData); err != nil {
		_ = tempFile.Close()
		return fmt.Errorf("не удалось записать временный снимок: %w", err)
	}

	if err := tempFile.Sync(); err != nil {
		_ = tempFile.Close()
		return fmt.Errorf("не удалось синхронизировать временный снимок: %w", err)
	}

	if err := tempFile.Close(); err != nil {
		return fmt.Errorf("не удалось закрыть временный снимок: %w", err)
	}

	if err := os.Rename(tempPath, savePath); err != nil {
		return fmt.Errorf("не удалось атомарно заменить снимок: %w", err)
	}
	// rename должен пережить сбой питания: сбрасываем каталог на диск.
	_ = filetx.SyncDir(saveDirectory)

	cleanup = false

	return nil
}

// LoadSnapshot загружает Baseline и проверяет его структуру.
func LoadSnapshot(savePath string) (snapshot.Baseline, error) {
	jsonData, err := filetx.ReadFileLimited(savePath, maxBaselineFileBytes)
	if err != nil {
		return snapshot.Baseline{}, fmt.Errorf(
			"не удалось прочитать снимок: %w", err,
		)
	}

	var baseline snapshot.Baseline

	if err := json.Unmarshal(jsonData, &baseline); err != nil {
		return snapshot.Baseline{}, fmt.Errorf(
			"не удалось разобрать снимок: %w", err,
		)
	}

	if strings.TrimSpace(baseline.RootPath) == "" {
		return snapshot.Baseline{}, fmt.Errorf(
			"в снимке отсутствует корневая директория",
		)
	}

	if len(baseline.Directories) == 0 {
		return snapshot.Baseline{}, fmt.Errorf(
			"в снимке отсутствуют контролируемые директории",
		)
	}

	if err := ValidateBaselinePaths(baseline); err != nil {
		return snapshot.Baseline{}, err
	}

	for _, file := range baseline.Files {
		if strings.TrimSpace(file.FilePath) == "" {
			return snapshot.Baseline{}, fmt.Errorf(
				"в снимке найден файл без пути",
			)
		}

		hashBytes, err := hex.DecodeString(file.Hash)
		if err != nil || len(hashBytes) != 32 {
			return snapshot.Baseline{}, fmt.Errorf(
				"некорректный SHA-256 файла: %s", file.FilePath,
			)
		}

		if file.Size < 0 {
			return snapshot.Baseline{}, fmt.Errorf(
				"некорректный размер файла: %s", file.FilePath,
			)
		}
	}

	for _, directory := range baseline.Directories {
		if strings.TrimSpace(directory.DirectoryPath) == "" {
			return snapshot.Baseline{}, fmt.Errorf(
				"в снимке найдена директория без пути",
			)
		}
	}

	return baseline, nil
}

// ValidateBaselinePaths запрещает выход файловых путей за пределы RootPath.
func ValidateBaselinePaths(baseline snapshot.Baseline) error {
	rootPath := strings.TrimSpace(baseline.RootPath)
	if rootPath == "" {
		return fmt.Errorf("не указана корневая директория")
	}

	rootAbsolute, err := filepath.Abs(filepath.Clean(rootPath))
	if err != nil {
		return fmt.Errorf("не удалось нормализовать корневую директорию: %w", err)
	}

	validatePath := func(label, path string) error {
		if strings.TrimSpace(path) == "" {
			return fmt.Errorf("в Baseline найден пустой путь (%s)", label)
		}

		candidate := filepath.Clean(path)
		candidateAbsolute, err := filepath.Abs(candidate)
		if err != nil {
			return fmt.Errorf("не удалось нормализовать путь %s: %w", candidate, err)
		}

		relative, err := filepath.Rel(rootAbsolute, candidateAbsolute)
		if err != nil {
			return fmt.Errorf("не удалось проверить принадлежность пути %s RootPath: %w", candidate, err)
		}

		if relative == ".." || strings.HasPrefix(relative, ".."+string(os.PathSeparator)) {
			return fmt.Errorf("путь выходит за пределы RootPath: %s", candidate)
		}

		return nil
	}

	for _, file := range baseline.Files {
		if err := validatePath("файл", file.FilePath); err != nil {
			return err
		}
	}
	for _, directory := range baseline.Directories {
		if err := validatePath("директория", directory.DirectoryPath); err != nil {
			return err
		}
	}
	for _, symlink := range baseline.Symlinks {
		if err := validatePath("symbolic link", symlink.LinkPath); err != nil {
			return err
		}
	}

	return nil
}
