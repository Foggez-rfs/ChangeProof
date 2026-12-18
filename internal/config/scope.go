package config

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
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

	decoder := json.NewDecoder(bytes.NewReader(content))
	decoder.DisallowUnknownFields()

	var scope Scope
	if err := decoder.Decode(&scope); err != nil {
		return Scope{}, fmt.Errorf("не удалось разобрать scope-файл: %w", err)
	}
	if err := decoder.Decode(new(any)); err != io.EOF {
		if err == nil {
			return Scope{}, fmt.Errorf("scope-файл содержит дополнительные JSON-значения")
		}
		return Scope{}, fmt.Errorf("не удалось разобрать конец scope-файла: %w", err)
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

	scopeDirectory, err := filepath.Abs(filepath.Dir(path))
	if err != nil {
		return Scope{}, fmt.Errorf("не удалось определить каталог scope-файла: %w", err)
	}

	resolvePath := func(name, value string, required bool) (string, error) {
		value = strings.TrimSpace(value)
		if value == "" {
			if required {
				return "", fmt.Errorf("scope-файл не содержит %s", name)
			}
			return "", nil
		}

		if !filepath.IsAbs(value) {
			value = filepath.Join(scopeDirectory, value)
		}
		absolute, err := filepath.Abs(filepath.Clean(value))
		if err != nil {
			return "", fmt.Errorf("не удалось нормализовать %s: %w", name, err)
		}
		return absolute, nil
	}

	if scope.RootDirectory, err = resolvePath("root", scope.RootDirectory, true); err != nil {
		return Scope{}, err
	}
	if scope.SnapshotPath, err = resolvePath("baseline", scope.SnapshotPath, true); err != nil {
		return Scope{}, err
	}
	if scope.SignaturePath, err = resolvePath("signature", scope.SignaturePath, true); err != nil {
		return Scope{}, err
	}
	if scope.PrivateKeyPath, err = resolvePath("private_key", scope.PrivateKeyPath, false); err != nil {
		return Scope{}, err
	}
	if scope.PublicKeyPath, err = resolvePath("public_key", scope.PublicKeyPath, false); err != nil {
		return Scope{}, err
	}
	if scope.PinPath, err = resolvePath("pin_file", scope.PinPath, false); err != nil {
		return Scope{}, err
	}
	if scope.ReportPath, err = resolvePath("report", scope.ReportPath, false); err != nil {
		return Scope{}, err
	}

	return scope, nil
}
