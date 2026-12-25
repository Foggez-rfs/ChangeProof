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
	StatusUnexpectedSymlink   CheckStatus = "UNEXPECTED_SYMLINK"
	StatusSymlinkChanged      CheckStatus = "SYMLINK_CHANGED"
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
	knownSymlinks := make(map[string]string)

	for _, file := range baseline.Files {
		knownFiles[filepath.Clean(file.FilePath)] = true
	}

	for _, directory := range baseline.Directories {
		knownDirectories[filepath.Clean(directory.DirectoryPath)] = true
	}

	for _, symlink := range baseline.Symlinks {
		knownSymlinks[filepath.Clean(symlink.LinkPath)] = symlink.Target
	}

	// Проверяем файлы, которые присутствовали в Baseline.
	for _, oldFile := range baseline.Files {
		result := CheckResult{
			FilePath: oldFile.FilePath,
			OldHash:  oldFile.Hash,
		}

		fileInfo, err := os.Lstat(oldFile.FilePath)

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

		if fileInfo.Mode()&os.ModeSymlink != 0 {
			result.Status = StatusInconclusive
			result.Message = "Путь стал символической ссылкой"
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

	// Проверяем символические ссылки, которые присутствовали в Baseline.
	for _, oldSymlink := range baseline.Symlinks {
		result := CheckResult{
			FilePath: oldSymlink.LinkPath,
		}

		linkInfo, err := os.Lstat(oldSymlink.LinkPath)
		if err != nil {
			if os.IsNotExist(err) {
				result.Status = StatusMissing
				result.Message = "Символическая ссылка отсутствует"
			} else {
				result.Status = StatusInconclusive
				result.Message = fmt.Sprintf("Не удалось проверить символическую ссылку: %v", err)
			}
			results = append(results, result)
			continue
		}

		if linkInfo.Mode()&os.ModeSymlink == 0 {
			result.Status = StatusInconclusive
			result.Message = "Объект больше не является символической ссылкой"
			results = append(results, result)
			continue
		}

		currentTarget, err := os.Readlink(oldSymlink.LinkPath)
		if err != nil {
			result.Status = StatusInconclusive
			result.Message = fmt.Sprintf("Не удалось прочитать символическую ссылку: %v", err)
		} else if currentTarget != oldSymlink.Target {
			result.Status = StatusSymlinkChanged
			result.Message = "Цель символической ссылки изменена"
		} else {
			result.Status = StatusMatched
			result.Message = "Символическая ссылка не изменилась"
		}
		results = append(results, result)
	}

	// Проверяем директории, которые присутствовали в Baseline.
	for _, oldDirectory := range baseline.Directories {
		result := CheckResult{
			FilePath: oldDirectory.DirectoryPath,
		}

		directoryInfo, err := os.Lstat(oldDirectory.DirectoryPath)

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

		if directoryInfo.Mode()&os.ModeSymlink != 0 || !directoryInfo.IsDir() {
			result.Status = StatusInconclusive
			result.Message = "Объект больше не является обычной директорией"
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

			if knownDirectories[cleanPath] {
				// Путь уже помечен в проверке директорий Baseline
				// (объект перестал быть директорией) — дублировать результат не нужно.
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

	// Ищем новые символические ссылки внутри контролируемой области.
	foundSymlinks, err := scanner.ScanSymlinks(baseline.RootPath)
	if err != nil {
		results = append(results, CheckResult{
			FilePath: baseline.RootPath,
			Status:   StatusInconclusive,
			Message:  fmt.Sprintf("Ошибка сканирования символических ссылок: %v", err),
		})
	} else {
		for _, symlink := range foundSymlinks {
			cleanPath := filepath.Clean(symlink.LinkPath)
			if _, known := knownSymlinks[cleanPath]; known {
				continue
			}
			if knownFiles[cleanPath] || knownDirectories[cleanPath] {
				// Замена известного файла или директории уже отражена
				// в соответствующих проверках Baseline.
				continue
			}

			results = append(results, CheckResult{
				FilePath: symlink.LinkPath,
				Status:   StatusUnexpectedSymlink,
				Message:  "Обнаружена новая символическая ссылка",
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
