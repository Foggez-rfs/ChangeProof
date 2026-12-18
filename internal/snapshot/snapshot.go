package snapshot

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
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

// SymlinkSnapshot хранит символическую ссылку внутри контролируемой области.
type SymlinkSnapshot struct {
	LinkPath string `json:"link_path"`
	Target   string `json:"target"`
}

// Baseline представляет исходное состояние инфраструктуры.
type Baseline struct {
	CreatedAt   time.Time           `json:"created_at"`
	RootPath    string              `json:"root_path"`
	Files       []FileSnapshot      `json:"files"`
	Directories []DirectorySnapshot `json:"directories"`
	Symlinks    []SymlinkSnapshot   `json:"symlinks,omitempty"`
}

// CalculateHash вычисляет SHA-256 указанного файла.
func CalculateHash(filePath string) (FileSnapshot, error) {
	fileInfo, err := os.Lstat(filePath)
	if err != nil {
		return FileSnapshot{}, fmt.Errorf(
			"не удалось получить информацию о файле: %w", err,
		)
	}

	if fileInfo.Mode()&os.ModeSymlink != 0 {
		return FileSnapshot{}, fmt.Errorf(
			"путь является символической ссылкой: %s", filePath,
		)
	}

	if !fileInfo.Mode().IsRegular() {
		return FileSnapshot{}, fmt.Errorf(
			"поддерживаются только обычные файлы: %s", filePath,
		)
	}

	file, err := os.Open(filePath)
	if err != nil {
		return FileSnapshot{}, fmt.Errorf(
			"не удалось прочитать файл: %w", err,
		)
	}
	defer file.Close()

	openedInfo, err := file.Stat()
	if err != nil {
		return FileSnapshot{}, fmt.Errorf(
			"не удалось получить информацию о открытом файле: %w", err,
		)
	}
	if !openedInfo.Mode().IsRegular() {
		return FileSnapshot{}, fmt.Errorf(
			"поддерживаются только обычные файлы: %s", filePath,
		)
	}

	hash := sha256.New()
	size, err := io.Copy(hash, file)
	if err != nil {
		return FileSnapshot{}, fmt.Errorf(
			"не удалось прочитать файл для хеширования: %w", err,
		)
	}

	return FileSnapshot{
		FilePath: filePath,
		Hash:     hex.EncodeToString(hash.Sum(nil)),
		Size:     size,
	}, nil
}
