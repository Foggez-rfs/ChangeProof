package snapshot

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"time"
)

// FileSnapshot хранит состояние одного файла.
type FileSnapshot struct {
	FilePath string `json:"file_path"`
	Hash     string `json:"hash"`
	Size     int64  `json:"size"`
}

// DirectorySnapshot хранит информацию о контролируемой директории.
type DirectorySnapshot struct {
	DirectoryPath string `json:"directory_path"`
}

// Baseline представляет исходное состояние инфраструктуры.
type Baseline struct {
	CreatedAt   time.Time           `json:"created_at"`
	RootPath    string              `json:"root_path"`
	Files       []FileSnapshot      `json:"files"`
	Directories []DirectorySnapshot `json:"directories"`
}

// CalculateHash вычисляет SHA-256 указанного файла.
func CalculateHash(filePath string) (FileSnapshot, error) {
	fileInfo, err := os.Stat(filePath)
	if err != nil {
		return FileSnapshot{}, fmt.Errorf(
			"не удалось получить информацию о файле: %w", err,
		)
	}

	if !fileInfo.Mode().IsRegular() {
		return FileSnapshot{}, fmt.Errorf(
			"поддерживаются только обычные файлы: %s", filePath,
		)
	}

	fileContent, err := os.ReadFile(filePath)
	if err != nil {
		return FileSnapshot{}, fmt.Errorf(
			"не удалось прочитать файл: %w", err,
		)
	}

	hashSum := sha256.Sum256(fileContent)

	return FileSnapshot{
		FilePath: filePath,
		Hash:     hex.EncodeToString(hashSum[:]),
		Size:     int64(len(fileContent)),
	}, nil
}
