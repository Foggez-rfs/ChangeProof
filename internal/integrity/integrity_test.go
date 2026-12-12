package integrity

import (
	"os"
	"path/filepath"
	"testing"
)

func TestSignatureDetectsFileChanges(t *testing.T) {
	testDirectory := t.TempDir()

	privateKeyPath := filepath.Join(testDirectory, "private.key")
	publicKeyPath := filepath.Join(testDirectory, "public.key")
	filePath := filepath.Join(testDirectory, "baseline.json")
	signaturePath := filepath.Join(testDirectory, "baseline.sig")

	if err := GenerateKeyPair(privateKeyPath, publicKeyPath); err != nil {
		t.Fatalf("не удалось создать ключи: %v", err)
	}

	originalContent := []byte(`{"root_path":"testdata/server"}`)

	if err := os.WriteFile(filePath, originalContent, 0600); err != nil {
		t.Fatalf("не удалось создать тестовый файл: %v", err)
	}

	if err := SignFile(filePath, privateKeyPath, signaturePath); err != nil {
		t.Fatalf("не удалось подписать файл: %v", err)
	}

	if err := VerifyFile(filePath, publicKeyPath, signaturePath); err != nil {
		t.Fatalf("подпись не прошла проверку: %v", err)
	}

	changedContent := []byte(`{"root_path":"another/server"}`)

	if err := os.WriteFile(filePath, changedContent, 0600); err != nil {
		t.Fatalf("не удалось изменить тестовый файл: %v", err)
	}

	if err := VerifyFile(filePath, publicKeyPath, signaturePath); err == nil {
		t.Fatal("ожидалась ошибка: изменение файла не было обнаружено")
	}
}
