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

func TestSignFileAtomicallyReplacesExistingSignature(t *testing.T) {
	testDirectory := t.TempDir()

	privateKeyPath := filepath.Join(testDirectory, "private.key")
	publicKeyPath := filepath.Join(testDirectory, "public.key")
	filePath := filepath.Join(testDirectory, "baseline.json")
	signaturePath := filepath.Join(testDirectory, "baseline.sig")

	if err := GenerateKeyPair(privateKeyPath, publicKeyPath); err != nil {
		t.Fatalf("не удалось создать ключи: %v", err)
	}
	if err := os.WriteFile(filePath, []byte("baseline"), 0600); err != nil {
		t.Fatalf("не удалось создать baseline: %v", err)
	}
	if err := os.WriteFile(signaturePath, []byte("old signature"), 0600); err != nil {
		t.Fatalf("не удалось создать старую подпись: %v", err)
	}

	if err := SignFile(filePath, privateKeyPath, signaturePath); err != nil {
		t.Fatalf("не удалось заменить подпись: %v", err)
	}

	if err := VerifyFile(filePath, publicKeyPath, signaturePath); err != nil {
		t.Fatalf("новая подпись не прошла проверку: %v", err)
	}

	info, err := os.Stat(signaturePath)
	if err != nil {
		t.Fatalf("не удалось проверить подпись: %v", err)
	}
	if info.Mode().Perm() != 0600 {
		t.Fatalf("ожидались права 0600, получены %o", info.Mode().Perm())
	}
}

func TestPublicKeyPinAcceptsMatchingKeyAndRejectsDifferentKey(t *testing.T) {
	testDirectory := t.TempDir()
	privateKeyPath := filepath.Join(testDirectory, "private.key")
	publicKeyPath := filepath.Join(testDirectory, "public.key")
	pinPath := filepath.Join(testDirectory, "public.key.pin")

	if err := GenerateKeyPair(privateKeyPath, publicKeyPath); err != nil {
		t.Fatal(err)
	}
	if err := CreatePublicKeyPin(publicKeyPath, pinPath); err != nil {
		t.Fatal(err)
	}
	if err := VerifyPublicKeyPin(publicKeyPath, pinPath); err != nil {
		t.Fatalf("закрепленный ключ отклонён: %v", err)
	}

	privateOther := filepath.Join(testDirectory, "other-private.key")
	publicOther := filepath.Join(testDirectory, "other-public.key")
	if err := GenerateKeyPair(privateOther, publicOther); err != nil {
		t.Fatal(err)
	}
	if err := VerifyPublicKeyPin(publicOther, pinPath); err == nil {
		t.Fatal("ожидалась ошибка для другого открытого ключа")
	}
}

func TestRotateKeyPairCreatesBackups(t *testing.T) {
	testDirectory := t.TempDir()
	privateKeyPath := filepath.Join(testDirectory, "private.key")
	publicKeyPath := filepath.Join(testDirectory, "public.key")
	backupDir := filepath.Join(testDirectory, "backups")

	if err := GenerateKeyPair(privateKeyPath, publicKeyPath); err != nil {
		t.Fatal(err)
	}
	oldPrivate, err := os.ReadFile(privateKeyPath)
	if err != nil {
		t.Fatal(err)
	}
	oldPublic, err := os.ReadFile(publicKeyPath)
	if err != nil {
		t.Fatal(err)
	}

	privateBackup, publicBackup, err := RotateKeyPair(privateKeyPath, publicKeyPath, backupDir)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(privateBackup); err != nil {
		t.Fatalf("резерв закрытого ключа отсутствует: %v", err)
	}
	if _, err := os.Stat(publicBackup); err != nil {
		t.Fatalf("резерв открытого ключа отсутствует: %v", err)
	}

	newPrivate, err := os.ReadFile(privateKeyPath)
	if err != nil {
		t.Fatal(err)
	}
	newPublic, err := os.ReadFile(publicKeyPath)
	if err != nil {
		t.Fatal(err)
	}
	if string(oldPrivate) == string(newPrivate) {
		t.Fatal("закрытый ключ не был ротирован")
	}
	if string(oldPublic) == string(newPublic) {
		t.Fatal("открытый ключ не был ротирован")
	}
}
