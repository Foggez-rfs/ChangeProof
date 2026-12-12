package integrity

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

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

	if err := os.WriteFile(signaturePath, []byte(signatureText), 0600); err != nil {
		return fmt.Errorf("не удалось сохранить подпись: %w", err)
	}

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
