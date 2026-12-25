package integrity

import (
	"bytes"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"changeproof/internal/filetx"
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

	if runtime.GOOS == "windows" {
		t.Skip("Windows ACL не отображается в os.FileMode; Unix-права 0600 здесь не проверяются")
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
		t.Fatalf("закреплённый ключ отклонён: %v", err)
	}

	privateOther := filepath.Join(testDirectory, "other-private.key")
	publicOther := filepath.Join(testDirectory, "other-public.key")
	if err := GenerateKeyPair(privateOther, publicOther); err != nil {
		t.Fatal(err)
	}
	if err := VerifyPublicKeyPin(publicOther, pinPath); err == nil {
		t.Fatal("ожидалась ошибка для другого открытого ключа")
	}

	fingerprint, err := PublicKeyFingerprint(publicKeyPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := VerifyPublicKeyFingerprint(publicKeyPath, fingerprint); err != nil {
		t.Fatalf("доверенный fingerprint отклонён: %v", err)
	}
	if err := VerifyPublicKeyFingerprint(publicKeyPath, strings.Repeat("0", 64)); err == nil {
		t.Fatal("ожидался отказ для неверного fingerprint")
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

	secondPrivateBackup, secondPublicBackup, err := RotateKeyPair(privateKeyPath, publicKeyPath, backupDir)
	if err != nil {
		t.Fatal(err)
	}
	if secondPrivateBackup == privateBackup || secondPublicBackup == publicBackup {
		t.Fatal("повторная ротация переиспользовала предыдущие backup-пути")
	}
	if _, err := os.Stat(privateBackup); err != nil {
		t.Fatalf("первый резерв закрытого ключа был потерян: %v", err)
	}
}

func TestGeneratePrivateKeyHasRestrictedPermissions(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows ACL не отображается в os.FileMode")
	}

	testDirectory := t.TempDir()
	privateKeyPath := filepath.Join(testDirectory, "private.key")
	publicKeyPath := filepath.Join(testDirectory, "public.key")
	if err := GenerateKeyPair(privateKeyPath, publicKeyPath); err != nil {
		t.Fatal(err)
	}

	info, err := os.Stat(privateKeyPath)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0600 {
		t.Fatalf("private key mode: expected 0600, got %o", info.Mode().Perm())
	}
}

func TestRecoverIncompleteKeyRotationRestoresPair(t *testing.T) {
	testDirectory := t.TempDir()
	privatePath := filepath.Join(testDirectory, "private.key")
	publicPath := filepath.Join(testDirectory, "public.key")
	if err := GenerateKeyPair(privatePath, publicPath); err != nil {
		t.Fatal(err)
	}
	oldPrivate, err := os.ReadFile(privatePath)
	if err != nil {
		t.Fatal(err)
	}
	oldPublic, err := os.ReadFile(publicPath)
	if err != nil {
		t.Fatal(err)
	}

	backupDir, err := os.MkdirTemp(testDirectory, "rotation-")
	if err != nil {
		t.Fatal(err)
	}
	privateBackup := filepath.Join(backupDir, "private.key")
	publicBackup := filepath.Join(backupDir, "public.key")
	if err := copyFileWithMode(privatePath, privateBackup, 0600); err != nil {
		t.Fatal(err)
	}
	if err := copyFileWithMode(publicPath, publicBackup, 0644); err != nil {
		t.Fatal(err)
	}

	privateTemp, err := filetx.ReserveTempPath(testDirectory, ".private-key-next-")
	if err != nil {
		t.Fatal(err)
	}
	publicTemp, err := filetx.ReserveTempPath(testDirectory, ".public-key-next-")
	if err != nil {
		t.Fatal(err)
	}
	if err := GenerateKeyPair(privateTemp, publicTemp); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(privateTemp, privatePath); err != nil {
		t.Fatal(err)
	}

	transaction := keyPairTransaction{
		Operation:       "rotate",
		PrivatePath:     filepath.Clean(privatePath),
		PublicPath:      filepath.Clean(publicPath),
		PrivateTempPath: privateTemp,
		PublicTempPath:  publicTemp,
		PrivateBackup:   privateBackup,
		PublicBackup:    publicBackup,
		BackupDirectory: backupDir,
	}
	if err := filetx.WriteJSONAtomic(privatePath+".transaction", ".key-pair-transaction-*.tmp", transaction); err != nil {
		t.Fatal(err)
	}
	if err := recoverKeyPairTransaction(privatePath, publicPath); err != nil {
		t.Fatal(err)
	}

	restoredPrivate, err := os.ReadFile(privatePath)
	if err != nil {
		t.Fatal(err)
	}
	restoredPublic, err := os.ReadFile(publicPath)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(oldPrivate, restoredPrivate) || !bytes.Equal(oldPublic, restoredPublic) {
		t.Fatal("incomplete key rotation did not restore the original pair")
	}
	if _, err := os.Stat(privatePath + ".transaction"); !os.IsNotExist(err) {
		t.Fatalf("key transaction journal remains: %v", err)
	}
}

func TestRotateKeyPairRejectsMismatchedPublicKey(t *testing.T) {
	testDirectory := t.TempDir()
	privatePath := filepath.Join(testDirectory, "private.key")
	publicPath := filepath.Join(testDirectory, "public.key")
	otherPrivatePath := filepath.Join(testDirectory, "other-private.key")
	otherPublicPath := filepath.Join(testDirectory, "other-public.key")
	if err := GenerateKeyPair(privatePath, publicPath); err != nil {
		t.Fatal(err)
	}
	if err := GenerateKeyPair(otherPrivatePath, otherPublicPath); err != nil {
		t.Fatal(err)
	}

	if _, _, err := RotateKeyPair(privatePath, otherPublicPath, filepath.Join(testDirectory, "backups")); err == nil {
		t.Fatal("expected mismatched key pair rejection")
	}
}

func TestGenerateKeyPairRejectsExistingKeys(t *testing.T) {
	testDirectory := t.TempDir()
	privateKeyPath := filepath.Join(testDirectory, "private.key")
	publicKeyPath := filepath.Join(testDirectory, "public.key")

	if err := GenerateKeyPair(privateKeyPath, publicKeyPath); err != nil {
		t.Fatalf("первое создание пары не удалось: %v", err)
	}
	if err := GenerateKeyPair(privateKeyPath, publicKeyPath); err == nil {
		t.Fatal("ожидался отказ повторного создания существующей пары")
	}

	privateContent, err := os.ReadFile(privateKeyPath)
	if err != nil {
		t.Fatal(err)
	}
	if len(privateContent) == 0 {
		t.Fatal("существующий ключ был перезаписан")
	}
}

func TestSignFileFailsWithoutPrivateKey(t *testing.T) {
	testDirectory := t.TempDir()
	filePath := filepath.Join(testDirectory, "baseline.json")
	if err := os.WriteFile(filePath, []byte("baseline"), 0600); err != nil {
		t.Fatal(err)
	}

	if err := SignFile(filePath, filepath.Join(testDirectory, "missing.key"), filepath.Join(testDirectory, "baseline.sig")); err == nil {
		t.Fatal("ожидалась ошибка подписания без закрытого ключа")
	}

	if _, err := os.Stat(filepath.Join(testDirectory, "baseline.sig")); !os.IsNotExist(err) {
		t.Fatalf("подпись не должна была быть создана: %v", err)
	}
}

func TestVerifyFileRejectsForeignSignature(t *testing.T) {
	testDirectory := t.TempDir()

	privateFirst := filepath.Join(testDirectory, "first-private.key")
	publicFirst := filepath.Join(testDirectory, "first-public.key")
	privateSecond := filepath.Join(testDirectory, "second-private.key")
	publicSecond := filepath.Join(testDirectory, "second-public.key")
	filePath := filepath.Join(testDirectory, "baseline.json")
	signaturePath := filepath.Join(testDirectory, "baseline.sig")

	if err := GenerateKeyPair(privateFirst, publicFirst); err != nil {
		t.Fatal(err)
	}
	if err := GenerateKeyPair(privateSecond, publicSecond); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filePath, []byte("baseline"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := SignFile(filePath, privateFirst, signaturePath); err != nil {
		t.Fatal(err)
	}

	if err := VerifyFile(filePath, publicFirst, signaturePath); err != nil {
		t.Fatalf("родная подпись не прошла проверку: %v", err)
	}
	if err := VerifyFile(filePath, publicSecond, signaturePath); err == nil {
		t.Fatal("подпись другого ключа прошла проверку")
	}
}

func TestRecoverCreateStopsOnKeyMismatch(t *testing.T) {
	testDirectory := t.TempDir()
	privatePath := filepath.Join(testDirectory, "private.key")
	publicPath := filepath.Join(testDirectory, "public.key")
	if err := GenerateKeyPair(privatePath, publicPath); err != nil {
		t.Fatal(err)
	}
	keyContent, err := os.ReadFile(privatePath)
	if err != nil {
		t.Fatal(err)
	}

	privateTemp, err := filetx.ReserveTempPath(testDirectory, ".private-key-")
	if err != nil {
		t.Fatal(err)
	}
	publicTemp, err := filetx.ReserveTempPath(testDirectory, ".public-key-")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(privateTemp, []byte("tampered"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(publicTemp, []byte("staged-public"), 0600); err != nil {
		t.Fatal(err)
	}

	transaction := keyPairTransaction{
		Operation:       "create",
		PrivatePath:     filepath.Clean(privatePath),
		PublicPath:      filepath.Clean(publicPath),
		PrivateTempPath: privateTemp,
		PublicTempPath:  publicTemp,
	}
	if err := filetx.WriteJSONAtomic(privatePath+".transaction", ".key-pair-transaction-*.tmp", transaction); err != nil {
		t.Fatal(err)
	}

	if err := recoverKeyPairTransaction(privatePath, publicPath); err == nil {
		t.Fatal("ожидалась остановка отката при изменении ключа")
	}

	currentContent, err := os.ReadFile(privatePath)
	if err != nil {
		t.Fatalf("ключ исчез после остановки отката: %v", err)
	}
	if !bytes.Equal(keyContent, currentContent) {
		t.Fatal("ключ был изменён остановленным откатом")
	}
}
