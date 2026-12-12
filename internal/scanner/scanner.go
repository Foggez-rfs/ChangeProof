package scanner

import (
	"fmt"
	"os"
	"path/filepath"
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
