package storage

import (
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"changeproof/internal/snapshot"
)

// SaveSnapshot сохраняет полный Baseline в JSON.
func SaveSnapshot(baseline snapshot.Baseline, savePath string) error {
	if strings.TrimSpace(baseline.RootPath) == "" {
		return fmt.Errorf("не указана корневая директория")
	}

	if len(baseline.Directories) == 0 {
		return fmt.Errorf("список директорий пуст")
	}

	jsonData, err := json.MarshalIndent(baseline, "", "  ")
	if err != nil {
		return fmt.Errorf("не удалось создать JSON: %w", err)
	}

	saveDirectory := filepath.Dir(savePath)

	if err := os.MkdirAll(saveDirectory, 0755); err != nil {
		return fmt.Errorf("не удалось создать директорию снимка: %w", err)
	}

	if err := os.WriteFile(savePath, jsonData, 0600); err != nil {
		return fmt.Errorf("не удалось сохранить снимок: %w", err)
	}

	return nil
}

// LoadSnapshot загружает Baseline и проверяет его структуру.
func LoadSnapshot(savePath string) (snapshot.Baseline, error) {
	jsonData, err := os.ReadFile(savePath)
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
