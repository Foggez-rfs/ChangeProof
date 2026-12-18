package integrity

import (
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// PublicKeyFingerprint возвращает SHA-256 отпечаток PEM-подобного hex-представления ключа.
func PublicKeyFingerprint(publicKeyPath string) (string, error) {
	publicKeyText, err := os.ReadFile(publicKeyPath)
	if err != nil {
		return "", fmt.Errorf("не удалось прочитать открытый ключ: %w", err)
	}

	publicKeyBytes, err := hex.DecodeString(strings.TrimSpace(string(publicKeyText)))
	if err != nil || len(publicKeyBytes) != ed25519.PublicKeySize {
		return "", fmt.Errorf("открытый ключ имеет некорректный формат")
	}

	sum := sha256.Sum256(publicKeyBytes)
	return hex.EncodeToString(sum[:]), nil
}

// CreatePublicKeyPin атомарно сохраняет отпечаток открытого ключа.
func CreatePublicKeyPin(publicKeyPath, pinPath string) error {
	fingerprint, err := PublicKeyFingerprint(publicKeyPath)
	if err != nil {
		return err
	}

	saveDirectory := filepath.Dir(pinPath)
	if err := os.MkdirAll(saveDirectory, 0700); err != nil {
		return fmt.Errorf("не удалось создать каталог отпечатка ключа: %w", err)
	}

	tempFile, err := os.CreateTemp(saveDirectory, ".public-key-pin-*.tmp")
	if err != nil {
		return fmt.Errorf("не удалось создать временный отпечаток ключа: %w", err)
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
		return fmt.Errorf("не удалось установить права отпечатка ключа: %w", err)
	}
	if _, err := tempFile.WriteString(fingerprint + "\n"); err != nil {
		_ = tempFile.Close()
		return fmt.Errorf("не удалось записать отпечаток ключа: %w", err)
	}
	if err := tempFile.Sync(); err != nil {
		_ = tempFile.Close()
		return fmt.Errorf("не удалось синхронизировать отпечаток ключа: %w", err)
	}
	if err := tempFile.Close(); err != nil {
		return fmt.Errorf("не удалось закрыть отпечаток ключа: %w", err)
	}
	if err := os.Rename(tempPath, pinPath); err != nil {
		return fmt.Errorf("не удалось установить отпечаток ключа: %w", err)
	}

	cleanup = false
	return nil
}

// VerifyPublicKeyPin проверяет публичный ключ по закрепленному отпечатку.
func VerifyPublicKeyPin(publicKeyPath, pinPath string) error {
	fingerprint, err := PublicKeyFingerprint(publicKeyPath)
	if err != nil {
		return err
	}

	pinBytes, err := os.ReadFile(pinPath)
	if err != nil {
		return fmt.Errorf("не удалось прочитать закрепленный отпечаток ключа: %w", err)
	}
	pinned := strings.ToLower(strings.TrimSpace(string(pinBytes)))
	if len(pinned) != sha256.Size*2 {
		return fmt.Errorf("закрепленный отпечаток ключа имеет некорректный формат")
	}
	if _, err := hex.DecodeString(pinned); err != nil {
		return fmt.Errorf("закрепленный отпечаток ключа имеет некорректный формат")
	}
	if fingerprint != pinned {
		return fmt.Errorf("открытый ключ не соответствует закрепленному отпечатку")
	}

	return nil
}

// GenerateKeyPair создаёт пару ключей для цифровой подписи.
func GenerateKeyPair(privateKeyPath, publicKeyPath string) error {
	if _, err := os.Stat(privateKeyPath); err == nil {
		return fmt.Errorf("закрытый ключ уже существует: %s", privateKeyPath)
	} else if !os.IsNotExist(err) {
		return fmt.Errorf("не удалось проверить закрытый ключ: %w", err)
	}

	if _, err := os.Stat(publicKeyPath); err == nil {
		return fmt.Errorf("открытый ключ уже существует: %s", publicKeyPath)
	} else if !os.IsNotExist(err) {
		return fmt.Errorf("не удалось проверить открытый ключ: %w", err)
	}

	publicKey, privateKey, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return fmt.Errorf("не удалось создать ключи: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(privateKeyPath), 0700); err != nil {
		return fmt.Errorf("не удалось создать папку ключей: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(publicKeyPath), 0755); err != nil {
		return fmt.Errorf("не удалось создать папку открытого ключа: %w", err)
	}

	privateKeyText := hex.EncodeToString(privateKey)
	publicKeyText := hex.EncodeToString(publicKey)

	if err := os.WriteFile(privateKeyPath, []byte(privateKeyText+"\n"), 0600); err != nil {
		return fmt.Errorf("не удалось сохранить закрытый ключ: %w", err)
	}

	if err := os.WriteFile(publicKeyPath, []byte(publicKeyText+"\n"), 0644); err != nil {
		return fmt.Errorf("не удалось сохранить открытый ключ: %w", err)
	}

	return nil
}

// RotateKeyPair атомарно заменяет ключевую пару и сохраняет старые ключи в backupDir.
func RotateKeyPair(privateKeyPath, publicKeyPath, backupDir string) (string, string, error) {
	if _, err := os.Stat(privateKeyPath); err != nil {
		return "", "", fmt.Errorf("закрытый ключ для ротации недоступен: %w", err)
	}
	if _, err := os.Stat(publicKeyPath); err != nil {
		return "", "", fmt.Errorf("открытый ключ для ротации недоступен: %w", err)
	}

	if err := os.MkdirAll(backupDir, 0700); err != nil {
		return "", "", fmt.Errorf("не удалось создать каталог резервных ключей: %w", err)
	}

	privatePrivateDir := filepath.Dir(privateKeyPath)
	privatePublicDir := filepath.Dir(publicKeyPath)
	if err := os.MkdirAll(privatePrivateDir, 0700); err != nil {
		return "", "", fmt.Errorf("не удалось создать каталог закрытого ключа: %w", err)
	}
	if err := os.MkdirAll(privatePublicDir, 0755); err != nil {
		return "", "", fmt.Errorf("не удалось создать каталог открытого ключа: %w", err)
	}

	privateTemp, err := os.CreateTemp(privatePrivateDir, ".private-key-*.tmp")
	if err != nil {
		return "", "", fmt.Errorf("не удалось создать временный закрытый ключ: %w", err)
	}
	privateTempPath := privateTemp.Name()
	_ = privateTemp.Close()
	_ = os.Remove(privateTempPath)

	publicTemp, err := os.CreateTemp(privatePublicDir, ".public-key-*.tmp")
	if err != nil {
		_ = os.Remove(privateTempPath)
		return "", "", fmt.Errorf("не удалось создать временный открытый ключ: %w", err)
	}
	publicTempPath := publicTemp.Name()
	_ = publicTemp.Close()
	_ = os.Remove(publicTempPath)

	defer os.Remove(privateTempPath)
	defer os.Remove(publicTempPath)

	if err := GenerateKeyPair(privateTempPath, publicTempPath); err != nil {
		return "", "", fmt.Errorf("не удалось создать новую ключевую пару: %w", err)
	}

	privateBackup := filepath.Join(backupDir, filepath.Base(privateKeyPath)+".backup")
	publicBackup := filepath.Join(backupDir, filepath.Base(publicKeyPath)+".backup")

	if err := copyFileWithMode(privateKeyPath, privateBackup, 0600); err != nil {
		return "", "", err
	}
	if err := copyFileWithMode(publicKeyPath, publicBackup, 0644); err != nil {
		_ = os.Remove(privateBackup)
		return "", "", err
	}

	if err := os.Rename(privateTempPath, privateKeyPath); err != nil {
		_ = os.Remove(privateBackup)
		_ = os.Remove(publicBackup)
		return "", "", fmt.Errorf("не удалось установить новый закрытый ключ: %w", err)
	}
	if err := os.Rename(publicTempPath, publicKeyPath); err != nil {
		_ = os.Remove(privateKeyPath)
		_ = copyFileWithMode(privateBackup, privateKeyPath, 0600)
		_ = os.Remove(privateBackup)
		_ = os.Remove(publicBackup)
		return "", "", fmt.Errorf("не удалось установить новый открытый ключ: %w", err)
	}

	return privateBackup, publicBackup, nil
}

func copyFileWithMode(sourcePath, destinationPath string, mode os.FileMode) error {
	content, err := os.ReadFile(sourcePath)
	if err != nil {
		return fmt.Errorf("не удалось прочитать резервируемый ключ %s: %w", sourcePath, err)
	}
	if err := os.WriteFile(destinationPath, content, mode); err != nil {
		return fmt.Errorf("не удалось сохранить резервный ключ %s: %w", destinationPath, err)
	}
	return nil
}

// SignFile подписывает содержимое файла закрытым ключом.
func SignFile(filePath, privateKeyPath, signaturePath string) error {
	fileContent, err := os.ReadFile(filePath)
	if err != nil {
		return fmt.Errorf("не удалось прочитать файл для подписи: %w", err)
	}

	privateKeyText, err := os.ReadFile(privateKeyPath)
	if err != nil {
		return fmt.Errorf("не удалось прочитать закрытый ключ: %w", err)
	}

	privateKeyBytes, err := hex.DecodeString(strings.TrimSpace(string(privateKeyText)))
	if err != nil || len(privateKeyBytes) != ed25519.PrivateKeySize {
		return fmt.Errorf("закрытый ключ имеет некорректный формат")
	}

	signature := ed25519.Sign(ed25519.PrivateKey(privateKeyBytes), fileContent)
	signatureText := hex.EncodeToString(signature) + "\n"

	if err := os.MkdirAll(filepath.Dir(signaturePath), 0755); err != nil {
		return fmt.Errorf("не удалось создать папку подписи: %w", err)
	}

	saveDirectory := filepath.Dir(signaturePath)
	tempFile, err := os.CreateTemp(saveDirectory, ".signature-*.tmp")
	if err != nil {
		return fmt.Errorf("не удалось создать временную подпись: %w", err)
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
		return fmt.Errorf("не удалось установить права временной подписи: %w", err)
	}

	if _, err := tempFile.Write([]byte(signatureText)); err != nil {
		_ = tempFile.Close()
		return fmt.Errorf("не удалось записать временную подпись: %w", err)
	}

	if err := tempFile.Sync(); err != nil {
		_ = tempFile.Close()
		return fmt.Errorf("не удалось синхронизировать временную подпись: %w", err)
	}

	if err := tempFile.Close(); err != nil {
		return fmt.Errorf("не удалось закрыть временную подпись: %w", err)
	}

	if err := os.Rename(tempPath, signaturePath); err != nil {
		return fmt.Errorf("не удалось атомарно заменить подпись: %w", err)
	}

	cleanup = false

	return nil
}

// VerifyFile проверяет подпись файла открытым ключом.
func VerifyFile(filePath, publicKeyPath, signaturePath string) error {
	fileContent, err := os.ReadFile(filePath)
	if err != nil {
		return fmt.Errorf("не удалось прочитать Baseline: %w", err)
	}

	publicKeyText, err := os.ReadFile(publicKeyPath)
	if err != nil {
		return fmt.Errorf("не удалось прочитать открытый ключ: %w", err)
	}

	signatureText, err := os.ReadFile(signaturePath)
	if err != nil {
		return fmt.Errorf("не удалось прочитать подпись: %w", err)
	}

	publicKeyBytes, err := hex.DecodeString(strings.TrimSpace(string(publicKeyText)))
	if err != nil || len(publicKeyBytes) != ed25519.PublicKeySize {
		return fmt.Errorf("открытый ключ имеет некорректный формат")
	}

	signatureBytes, err := hex.DecodeString(strings.TrimSpace(string(signatureText)))
	if err != nil || len(signatureBytes) != ed25519.SignatureSize {
		return fmt.Errorf("подпись имеет некорректный формат")
	}

	if !ed25519.Verify(ed25519.PublicKey(publicKeyBytes), fileContent, signatureBytes) {
		return fmt.Errorf("ПОДПИСЬ НЕВЕРНА: содержимое Baseline изменено или подпись повреждена")
	}

	return nil
}
