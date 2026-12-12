package checker

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"

	"changeproof/internal/scanner"
	"changeproof/internal/snapshot"
)

type CheckStatus string

const (
	StatusMatched             CheckStatus = "MATCHED"
	StatusChanged             CheckStatus = "CHANGED"
	StatusMissing             CheckStatus = "MISSING"
	StatusUnexpected          CheckStatus = "UNEXPECTED"
	StatusInconclusive        CheckStatus = "INCONCLUSIVE"
	StatusDirectoryMissing    CheckStatus = "DIRECTORY_MISSING"
	StatusUnexpectedDirectory CheckStatus = "UNEXPECTED_DIRECTORY"
)

type CheckResult struct {
	FilePath    string      `json:"file_path"`
	Status      CheckStatus `json:"status"`
	OldHash     string      `json:"old_hash,omitempty"`
	CurrentHash string      `json:"current_hash,omitempty"`
	Message     string      `json:"message"`
}

// CheckSnapshot проверяет файлы и директории относительно Baseline.
func CheckSnapshot(baseline snapshot.Baseline) []CheckResult {
	results := make([]CheckResult, 0)

	knownFiles := make(map[string]bool)
	knownDirectories := make(map[string]bool)

	for _, file := range baseline.Files {
		knownFiles[filepath.Clean(file.FilePath)] = true
	}

	for _, directory := range baseline.Directories {
		knownDirectories[filepath.Clean(directory.DirectoryPath)] = true
	}

	// Проверяем файлы, которые присутствовали в Baseline.
	for _, oldFile := range baseline.Files {
		result := CheckResult{
			FilePath: oldFile.FilePath,
			OldHash:  oldFile.Hash,
		}

		fileInfo, err := os.Stat(oldFile.FilePath)

		if err != nil {
			if os.IsNotExist(err) {
				result.Status = StatusMissing
				result.Message = "Файл отсутствует"
			} else {
				result.Status = StatusInconclusive
				result.Message = fmt.Sprintf("Не удалось проверить файл: %v", err)
			}

			results = append(results, result)
			continue
		}

		if !fileInfo.Mode().IsRegular() {
			result.Status = StatusInconclusive
			result.Message = "Объект больше не является обычным файлом"
			results = append(results, result)
			continue
		}

		currentFile, err := snapshot.CalculateHash(oldFile.FilePath)
		if err != nil {
			result.Status = StatusInconclusive
			result.Message = fmt.Sprintf("Не удалось вычислить хеш: %v", err)
			results = append(results, result)
			continue
		}

		result.CurrentHash = currentFile.Hash

		if currentFile.Hash == oldFile.Hash {
			result.Status = StatusMatched
			result.Message = "Файл не изменился"
		} else {
			result.Status = StatusChanged
			result.Message = "Обнаружено изменение файла"
		}

		results = append(results, result)
	}

	// Проверяем директории, которые присутствовали в Baseline.
	for _, oldDirectory := range baseline.Directories {
		result := CheckResult{
			FilePath: oldDirectory.DirectoryPath,
		}

		directoryInfo, err := os.Stat(oldDirectory.DirectoryPath)

		if err != nil {
			if os.IsNotExist(err) {
				result.Status = StatusDirectoryMissing
				result.Message = "Директория отсутствует"
			} else {
				result.Status = StatusInconclusive
				result.Message = fmt.Sprintf("Не удалось проверить директорию: %v", err)
			}

			results = append(results, result)
			continue
		}

		if !directoryInfo.IsDir() {
			result.Status = StatusInconclusive
			result.Message = "Объект больше не является директорией"
			results = append(results, result)
		}
	}

	// Ищем новые файлы внутри контролируемой директории.
	foundFiles, err := scanner.ScanFiles(baseline.RootPath)

	if err != nil {
		results = append(results, CheckResult{
			FilePath: baseline.RootPath,
			Status:   StatusInconclusive,
			Message:  fmt.Sprintf("Ошибка сканирования файлов: %v", err),
		})
	} else {
		for _, filePath := range foundFiles {
			cleanPath := filepath.Clean(filePath)

			if knownFiles[cleanPath] {
				continue
			}

			result := CheckResult{
				FilePath: filePath,
				Status:   StatusUnexpected,
				Message:  "Обнаружен новый файл",
			}

			currentFile, hashErr := snapshot.CalculateHash(filePath)
			if hashErr != nil {
				result.Status = StatusInconclusive
				result.Message = fmt.Sprintf("Не удалось вычислить хеш: %v", hashErr)
			} else {
				result.CurrentHash = currentFile.Hash
			}

			results = append(results, result)
		}
	}

	// Ищем новые директории внутри контролируемой области.
	foundDirectories, err := scanner.ScanDirectories(baseline.RootPath)

	if err != nil {
		results = append(results, CheckResult{
			FilePath: baseline.RootPath,
			Status:   StatusInconclusive,
			Message:  fmt.Sprintf("Ошибка сканирования директорий: %v", err),
		})
	} else {
		for _, directoryPath := range foundDirectories {
			cleanPath := filepath.Clean(directoryPath)

			if knownDirectories[cleanPath] {
				continue
			}

			results = append(results, CheckResult{
				FilePath: directoryPath,
				Status:   StatusUnexpectedDirectory,
				Message:  "Обнаружена новая директория",
			})
		}
	}

	// Сортируем результаты для стабильного отчёта.
	sort.Slice(results, func(i, j int) bool {
		if results[i].FilePath == results[j].FilePath {
			return results[i].Status < results[j].Status
		}

		return results[i].FilePath < results[j].FilePath
	})

	return results
}
