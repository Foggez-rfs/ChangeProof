package scanner

import (
	"fmt"
	"os"
	"path/filepath"

	"changeproof/internal/snapshot"
)

// ScanFiles рекурсивно находит обычные файлы.
func ScanFiles(rootDirectory string) ([]string, error) {
	var foundFiles []string

	err := filepath.WalkDir(
		rootDirectory,
		func(filePath string, entry os.DirEntry, walkErr error) error {
			if walkErr != nil {
				return fmt.Errorf(
					"ошибка сканирования %s: %w", filePath, walkErr,
				)
			}

			if entry.Type()&os.ModeSymlink != 0 {
				return nil
			}

			if entry.IsDir() {
				return nil
			}

			if !entry.Type().IsRegular() {
				return nil
			}

			foundFiles = append(foundFiles, filepath.Clean(filePath))
			return nil
		},
	)

	if err != nil {
		return nil, err
	}

	return foundFiles, nil
}

// ScanDirectories рекурсивно находит контролируемые директории.
func ScanDirectories(rootDirectory string) ([]string, error) {
	var foundDirectories []string

	err := filepath.WalkDir(
		rootDirectory,
		func(filePath string, entry os.DirEntry, walkErr error) error {
			if walkErr != nil {
				return fmt.Errorf(
					"ошибка сканирования %s: %w", filePath, walkErr,
				)
			}

			if entry.Type()&os.ModeSymlink != 0 {
				return nil
			}

			if entry.IsDir() {
				foundDirectories = append(
					foundDirectories,
					filepath.Clean(filePath),
				)
			}

			return nil
		},
	)

	if err != nil {
		return nil, err
	}

	return foundDirectories, nil
}

// ScanSymlinks рекурсивно находит символические ссылки.
func ScanSymlinks(rootDirectory string) ([]snapshot.SymlinkSnapshot, error) {
	var foundSymlinks []snapshot.SymlinkSnapshot

	err := filepath.WalkDir(
		rootDirectory,
		func(filePath string, entry os.DirEntry, walkErr error) error {
			if walkErr != nil {
				return fmt.Errorf(
					"ошибка сканирования %s: %w", filePath, walkErr,
				)
			}

			if entry.Type()&os.ModeSymlink == 0 {
				return nil
			}

			target, err := os.Readlink(filePath)
			if err != nil {
				return fmt.Errorf(
					"не удалось прочитать символическую ссылку %s: %w",
					filePath,
					err,
				)
			}

			foundSymlinks = append(foundSymlinks, snapshot.SymlinkSnapshot{
				LinkPath: filepath.Clean(filePath),
				Target:   target,
			})
			return nil
		},
	)

	if err != nil {
		return nil, err
	}

	return foundSymlinks, nil
}
