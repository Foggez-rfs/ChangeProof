package config

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// Scope описывает локальную область сканирования и артефакты ChangeProof.
type Scope struct {
	RootDirectory  string `json:"root"`
	SnapshotPath   string `json:"baseline"`
	SignaturePath  string `json:"signature"`
	PrivateKeyPath string `json:"private_key"`
	PublicKeyPath  string `json:"public_key"`
	PinPath        string `json:"pin_file"`
	ReportPath     string `json:"report"`
}

// LoadScope загружает JSON scope и проверяет обязательные локальные поля.
func LoadScope(path string) (Scope, error) {
	if strings.TrimSpace(path) == "" {
		return Scope{}, fmt.Errorf("путь scope-файла не указан")
	}

	content, err := os.ReadFile(path)
	if err != nil {
		return Scope{}, fmt.Errorf("не удалось прочитать scope-файл: %w", err)
	}

	var scope Scope
	if err := json.Unmarshal(content, &scope); err != nil {
		return Scope{}, fmt.Errorf("не удалось разобрать scope-файл: %w", err)
	}
	if strings.TrimSpace(scope.RootDirectory) == "" {
		return Scope{}, fmt.Errorf("scope-файл не содержит root")
	}
	if strings.TrimSpace(scope.SnapshotPath) == "" {
		return Scope{}, fmt.Errorf("scope-файл не содержит baseline")
	}
	if strings.TrimSpace(scope.SignaturePath) == "" {
		return Scope{}, fmt.Errorf("scope-файл не содержит signature")
	}

	if !filepath.IsAbs(scope.RootDirectory) {
		absoluteRoot, err := filepath.Abs(scope.RootDirectory)
		if err != nil {
			return Scope{}, fmt.Errorf("не удалось нормализовать root scope-файла: %w", err)
		}
		scope.RootDirectory = absoluteRoot
	}

	return scope, nil
}
