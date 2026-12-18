package integrity

import (
	"bytes"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// PublicKeyFingerprint возвращает SHA-256 отпечаток байтов Ed25519-ключа.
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

// ValidateKeyPair checks that the public key corresponds to the private key.
func ValidateKeyPair(privateKeyPath, publicKeyPath string) error {
	privateKeyText, err := os.ReadFile(privateKeyPath)
	if err != nil {
		return fmt.Errorf("не удалось прочитать закрытый ключ: %w", err)
	}
	publicKeyText, err := os.ReadFile(publicKeyPath)
	if err != nil {
		return fmt.Errorf("не удалось прочитать открытый ключ: %w", err)
	}

	privateKey, err := decodePrivateKey(privateKeyText)
	if err != nil {
		return err
	}
	publicKey, err := hex.DecodeString(strings.TrimSpace(string(publicKeyText)))
	if err != nil || len(publicKey) != ed25519.PublicKeySize {
		return fmt.Errorf("открытый ключ имеет некорректный формат")
	}

	derivedPublic := privateKey.Public().(ed25519.PublicKey)
	if !bytes.Equal(derivedPublic, publicKey) {
		return fmt.Errorf("открытый ключ не соответствует закрытому")
	}
	return nil
}

func decodePrivateKey(privateKeyText []byte) (ed25519.PrivateKey, error) {
	privateKeyBytes, err := hex.DecodeString(strings.TrimSpace(string(privateKeyText)))
	if err != nil || len(privateKeyBytes) != ed25519.PrivateKeySize {
		return nil, fmt.Errorf("закрытый ключ имеет некорректный формат")
	}
	privateKey := ed25519.PrivateKey(privateKeyBytes)
	derivedPublic := privateKey.Public().(ed25519.PublicKey)
	if !bytes.Equal(derivedPublic, privateKey[ed25519.SeedSize:]) {
		return nil, fmt.Errorf("закрытый ключ содержит несовпадающий публичный компонент")
	}
	return privateKey, nil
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
	pinBytes, err := os.ReadFile(pinPath)
	if err != nil {
		return fmt.Errorf("не удалось прочитать закрепленный отпечаток ключа: %w", err)
	}
	return VerifyPublicKeyFingerprint(publicKeyPath, string(pinBytes))
}

// VerifyPublicKeyFingerprint сравнивает открытый ключ с отпечатком, полученным из доверенного источника.
func VerifyPublicKeyFingerprint(publicKeyPath, trustedFingerprint string) error {
	fingerprint, err := PublicKeyFingerprint(publicKeyPath)
	if err != nil {
		return err
	}

	pinned := strings.ToLower(strings.TrimSpace(trustedFingerprint))
	if len(pinned) != sha256.Size*2 {
		return fmt.Errorf("доверенный отпечаток ключа имеет некорректный формат")
	}
	if _, err := hex.DecodeString(pinned); err != nil {
		return fmt.Errorf("доверенный отпечаток ключа имеет некорректный формат")
	}
	if fingerprint != pinned {
		return fmt.Errorf("открытый ключ не соответствует доверенному отпечатку")
	}

	return nil
}

// GenerateKeyPair создаёт пару ключей для цифровой подписи.
func GenerateKeyPair(privateKeyPath, publicKeyPath string) error {
	var err error
	privateKeyPath, err = filepath.Abs(privateKeyPath)
	if err != nil {
		return fmt.Errorf("не удалось нормализовать путь закрытого ключа: %w", err)
	}
	publicKeyPath, err = filepath.Abs(publicKeyPath)
	if err != nil {
		return fmt.Errorf("не удалось нормализовать путь открытого ключа: %w", err)
	}

	if filepath.Clean(privateKeyPath) == filepath.Clean(publicKeyPath) {
		return fmt.Errorf("пути закрытого и открытого ключей должны различаться")
	}
	if err := recoverKeyPairTransaction(privateKeyPath, publicKeyPath); err != nil {
		return fmt.Errorf("не удалось восстановить предыдущую операцию с ключами: %w", err)
	}

	if _, err := os.Lstat(privateKeyPath); err == nil {
		return fmt.Errorf("закрытый ключ уже существует: %s", privateKeyPath)
	} else if !os.IsNotExist(err) {
		return fmt.Errorf("не удалось проверить закрытый ключ: %w", err)
	}

	if _, err := os.Lstat(publicKeyPath); err == nil {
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

	privateTemp, err := writeKeyTemp(filepath.Dir(privateKeyPath), ".private-key-*.tmp", []byte(privateKeyText+"\n"), 0600)
	if err != nil {
		return fmt.Errorf("не удалось подготовить закрытый ключ: %w", err)
	}
	defer os.Remove(privateTemp)

	publicTemp, err := writeKeyTemp(filepath.Dir(publicKeyPath), ".public-key-*.tmp", []byte(publicKeyText+"\n"), 0644)
	if err != nil {
		return fmt.Errorf("не удалось подготовить открытый ключ: %w", err)
	}
	defer os.Remove(publicTemp)

	transaction := keyPairTransaction{
		Operation:       "create",
		PrivatePath:     filepath.Clean(privateKeyPath),
		PublicPath:      filepath.Clean(publicKeyPath),
		PrivateTempPath: privateTemp,
		PublicTempPath:  publicTemp,
	}
	journalPath := privateKeyPath + ".transaction"
	if err := writeKeyPairJournal(journalPath, transaction); err != nil {
		return fmt.Errorf("не удалось записать журнал создания ключей: %w", err)
	}

	if err := os.Link(privateTemp, privateKeyPath); err != nil {
		if recoveryErr := recoverKeyPairTransaction(privateKeyPath, publicKeyPath); recoveryErr != nil {
			return fmt.Errorf("не удалось установить закрытый ключ: %v; откат не завершен: %w", err, recoveryErr)
		}
		return fmt.Errorf("не удалось установить закрытый ключ: %w", err)
	}
	if err := os.Link(publicTemp, publicKeyPath); err != nil {
		if recoveryErr := recoverKeyPairTransaction(privateKeyPath, publicKeyPath); recoveryErr != nil {
			return fmt.Errorf("не удалось установить открытый ключ: %v; откат не завершен: %w", err, recoveryErr)
		}
		return fmt.Errorf("не удалось установить открытый ключ: %w", err)
	}

	if err := writeKeyPairCommitMarker(journalPath + ".committed"); err != nil {
		if recoveryErr := recoverKeyPairTransaction(privateKeyPath, publicKeyPath); recoveryErr != nil {
			return fmt.Errorf("не удалось зафиксировать создание ключей: %v; откат не завершен: %w", err, recoveryErr)
		}
		return fmt.Errorf("не удалось зафиксировать создание ключей: %w", err)
	}
	if err := recoverKeyPairTransaction(privateKeyPath, publicKeyPath); err != nil {
		return fmt.Errorf("ключи созданы, но не удалось очистить журнал: %w", err)
	}
	return nil
}

// RotateKeyPair заменяет ключевую пару и сохраняет предыдущие ключи в уникальном каталоге.
func RotateKeyPair(privateKeyPath, publicKeyPath, backupDir string) (string, string, error) {
	var err error
	privateKeyPath, err = filepath.Abs(privateKeyPath)
	if err != nil {
		return "", "", fmt.Errorf("не удалось нормализовать путь закрытого ключа: %w", err)
	}
	publicKeyPath, err = filepath.Abs(publicKeyPath)
	if err != nil {
		return "", "", fmt.Errorf("не удалось нормализовать путь открытого ключа: %w", err)
	}
	backupDir, err = filepath.Abs(backupDir)
	if err != nil {
		return "", "", fmt.Errorf("не удалось нормализовать каталог backup: %w", err)
	}

	if err := recoverKeyPairTransaction(privateKeyPath, publicKeyPath); err != nil {
		return "", "", fmt.Errorf("не удалось восстановить предыдущую операцию с ключами: %w", err)
	}
	privateInfo, err := os.Lstat(privateKeyPath)
	if err != nil {
		return "", "", fmt.Errorf("закрытый ключ для ротации недоступен: %w", err)
	}
	if !privateInfo.Mode().IsRegular() {
		return "", "", fmt.Errorf("закрытый ключ для ротации не является обычным файлом")
	}
	if err := securePrivateKey(privateKeyPath); err != nil {
		return "", "", err
	}
	publicInfo, err := os.Lstat(publicKeyPath)
	if err != nil {
		return "", "", fmt.Errorf("открытый ключ для ротации недоступен: %w", err)
	}
	if !publicInfo.Mode().IsRegular() {
		return "", "", fmt.Errorf("открытый ключ для ротации не является обычным файлом")
	}
	if err := ValidateKeyPair(privateKeyPath, publicKeyPath); err != nil {
		return "", "", fmt.Errorf("исходная ключевая пара некорректна: %w", err)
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

	rotationBackupDir, err := os.MkdirTemp(backupDir, "rotation-")
	if err != nil {
		return "", "", fmt.Errorf("не удалось создать уникальный каталог резервных ключей: %w", err)
	}
	privateTempPath, err := reserveKeyPath(privatePrivateDir, ".private-key-next-")
	if err != nil {
		_ = os.RemoveAll(rotationBackupDir)
		return "", "", err
	}
	publicTempPath, err := reserveKeyPath(privatePublicDir, ".public-key-next-")
	if err != nil {
		_ = os.Remove(privateTempPath)
		_ = os.RemoveAll(rotationBackupDir)
		return "", "", err
	}
	if err := GenerateKeyPair(privateTempPath, publicTempPath); err != nil {
		_ = os.Remove(privateTempPath)
		_ = os.Remove(publicTempPath)
		_ = os.RemoveAll(rotationBackupDir)
		return "", "", fmt.Errorf("не удалось создать новую ключевую пару: %w", err)
	}
	defer os.Remove(privateTempPath)
	defer os.Remove(publicTempPath)

	privateBackup := filepath.Join(rotationBackupDir, "private.key")
	publicBackup := filepath.Join(rotationBackupDir, "public.key")

	if err := copyFileWithMode(privateKeyPath, privateBackup, 0600); err != nil {
		_ = os.RemoveAll(rotationBackupDir)
		return "", "", err
	}
	if err := copyFileWithMode(publicKeyPath, publicBackup, 0644); err != nil {
		_ = os.RemoveAll(rotationBackupDir)
		return "", "", err
	}

	transaction := keyPairTransaction{
		Operation:       "rotate",
		PrivatePath:     filepath.Clean(privateKeyPath),
		PublicPath:      filepath.Clean(publicKeyPath),
		PrivateTempPath: privateTempPath,
		PublicTempPath:  publicTempPath,
		PrivateBackup:   privateBackup,
		PublicBackup:    publicBackup,
		BackupDirectory: rotationBackupDir,
	}
	journalPath := privateKeyPath + ".transaction"
	if err := writeKeyPairJournal(journalPath, transaction); err != nil {
		return "", "", fmt.Errorf("не удалось записать журнал ротации ключей: %w", err)
	}

	if err := os.Rename(privateTempPath, privateKeyPath); err != nil {
		if recoveryErr := recoverKeyPairTransaction(privateKeyPath, publicKeyPath); recoveryErr != nil {
			return privateBackup, publicBackup, fmt.Errorf("не удалось установить новый закрытый ключ: %v; откат не завершен: %w", err, recoveryErr)
		}
		return "", "", fmt.Errorf("не удалось установить новый закрытый ключ: %w", err)
	}
	if err := os.Rename(publicTempPath, publicKeyPath); err != nil {
		if restoreErr := recoverKeyPairTransaction(privateKeyPath, publicKeyPath); restoreErr != nil {
			return privateBackup, publicBackup, fmt.Errorf("не удалось установить новый открытый ключ: %v; восстановление пары не удалось: %w", err, restoreErr)
		}
		return "", "", fmt.Errorf("не удалось установить новый открытый ключ: %w", err)
	}

	if err := writeKeyPairCommitMarker(journalPath + ".committed"); err != nil {
		if restoreErr := recoverKeyPairTransaction(privateKeyPath, publicKeyPath); restoreErr != nil {
			return privateBackup, publicBackup, fmt.Errorf("не удалось зафиксировать ротацию ключей: %v; восстановление пары не удалось: %w", err, restoreErr)
		}
		return "", "", fmt.Errorf("не удалось зафиксировать ротацию ключей: %w", err)
	}
	if err := recoverKeyPairTransaction(privateKeyPath, publicKeyPath); err != nil {
		return privateBackup, publicBackup, fmt.Errorf("ключи ротированы, но не удалось очистить журнал: %w", err)
	}

	return privateBackup, publicBackup, nil
}

type keyPairTransaction struct {
	Operation       string `json:"operation"`
	PrivatePath     string `json:"private_path"`
	PublicPath      string `json:"public_path"`
	PrivateTempPath string `json:"private_temp_path"`
	PublicTempPath  string `json:"public_temp_path"`
	PrivateBackup   string `json:"private_backup,omitempty"`
	PublicBackup    string `json:"public_backup,omitempty"`
	BackupDirectory string `json:"backup_directory,omitempty"`
}

func writeKeyPairJournal(path string, transaction keyPairTransaction) error {
	content, err := json.Marshal(transaction)
	if err != nil {
		return err
	}
	return writeDurableAtomic(path, ".key-pair-transaction-*.tmp", content)
}

func writeKeyPairCommitMarker(path string) error {
	return writeDurableAtomic(path, ".key-pair-commit-*.tmp", []byte("committed\n"))
}

func writeDurableAtomic(path, pattern string, content []byte) error {
	file, err := os.CreateTemp(filepath.Dir(path), pattern)
	if err != nil {
		return err
	}
	tempPath := file.Name()
	defer os.Remove(tempPath)
	if err := file.Chmod(0600); err != nil {
		_ = file.Close()
		return err
	}
	if _, err := file.Write(content); err != nil {
		_ = file.Close()
		return err
	}
	if err := file.Sync(); err != nil {
		_ = file.Close()
		return err
	}
	if err := file.Close(); err != nil {
		return err
	}
	return os.Rename(tempPath, path)
}

func recoverKeyPairTransaction(privatePath, publicPath string) error {
	if privatePath == "" {
		return nil
	}
	privatePath = filepath.Clean(privatePath)
	journalPath := privatePath + ".transaction"
	content, err := os.ReadFile(journalPath)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return fmt.Errorf("не удалось прочитать журнал ключевой пары: %w", err)
	}

	var transaction keyPairTransaction
	if err := json.Unmarshal(content, &transaction); err != nil {
		return fmt.Errorf("поврежден журнал ключевой пары: %w", err)
	}
	if filepath.Clean(transaction.PrivatePath) != privatePath {
		return fmt.Errorf("путь закрытого ключа в журнале не совпадает")
	}
	if publicPath != "" && filepath.Clean(transaction.PublicPath) != filepath.Clean(publicPath) {
		return fmt.Errorf("путь открытого ключа в журнале не совпадает")
	}
	if transaction.Operation != "create" && transaction.Operation != "rotate" {
		return fmt.Errorf("неизвестная операция в журнале ключей")
	}
	if !validKeyTempPath(transaction.PrivatePath, transaction.PrivateTempPath, ".private-key-") &&
		!validKeyTempPath(transaction.PrivatePath, transaction.PrivateTempPath, ".private-key-next-") {
		return fmt.Errorf("временный путь закрытого ключа в журнале некорректен")
	}
	if !validKeyTempPath(transaction.PublicPath, transaction.PublicTempPath, ".public-key-") &&
		!validKeyTempPath(transaction.PublicPath, transaction.PublicTempPath, ".public-key-next-") {
		return fmt.Errorf("временный путь открытого ключа в журнале некорректен")
	}
	if transaction.Operation == "rotate" {
		if filepath.Dir(transaction.PrivateBackup) != filepath.Clean(transaction.BackupDirectory) ||
			filepath.Dir(transaction.PublicBackup) != filepath.Clean(transaction.BackupDirectory) ||
			filepath.Base(transaction.PrivateBackup) != "private.key" ||
			filepath.Base(transaction.PublicBackup) != "public.key" {
			return fmt.Errorf("пути резервных ключей в журнале некорректны")
		}
	}

	markerPath := journalPath + ".committed"
	marker, markerErr := os.ReadFile(markerPath)
	committed := markerErr == nil
	if markerErr != nil && !os.IsNotExist(markerErr) {
		return fmt.Errorf("не удалось прочитать маркер ключевой пары: %w", markerErr)
	}
	if committed && string(marker) != "committed\n" {
		return fmt.Errorf("маркер ключевой пары поврежден")
	}

	if !committed {
		if transaction.Operation == "create" {
			if err := removeCreatedKey(transaction.PrivatePath, transaction.PrivateTempPath); err != nil {
				return err
			}
			if err := removeCreatedKey(transaction.PublicPath, transaction.PublicTempPath); err != nil {
				return err
			}
		} else {
			if err := copyFileWithMode(transaction.PrivateBackup, transaction.PrivatePath, 0600); err != nil {
				return fmt.Errorf("не удалось восстановить закрытый ключ: %w", err)
			}
			if err := copyFileWithMode(transaction.PublicBackup, transaction.PublicPath, 0644); err != nil {
				return fmt.Errorf("не удалось восстановить открытый ключ: %w", err)
			}
		}
	}

	for _, path := range []string{transaction.PrivateTempPath, transaction.PublicTempPath} {
		if err := removeIfExists(path); err != nil {
			return err
		}
	}
	if err := os.Remove(journalPath); err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("не удалось удалить журнал ключевой пары: %w", err)
	}
	if err := os.Remove(markerPath); err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("не удалось удалить маркер ключевой пары: %w", err)
	}
	if !committed && transaction.Operation == "rotate" {
		if err := os.RemoveAll(transaction.BackupDirectory); err != nil {
			return fmt.Errorf("не удалось удалить временный каталог резервных ключей: %w", err)
		}
	}
	return nil
}

func validKeyTempPath(destinationPath, tempPath, prefix string) bool {
	if tempPath == "" || filepath.Dir(filepath.Clean(destinationPath)) != filepath.Dir(filepath.Clean(tempPath)) {
		return false
	}
	return strings.HasPrefix(filepath.Base(tempPath), prefix)
}

func removeIfExists(path string) error {
	if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("не удалось удалить временный ключевой файл %s: %w", path, err)
	}
	return nil
}

func removeCreatedKey(path, tempPath string) error {
	content, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return fmt.Errorf("не удалось проверить ключ для отката %s: %w", path, err)
	}
	stagedContent, err := os.ReadFile(tempPath)
	if err != nil {
		return fmt.Errorf("невозможно безопасно откатить ключ %s: staged key недоступен: %w", path, err)
	}
	if !bytes.Equal(content, stagedContent) {
		return fmt.Errorf("ключ %s изменен после начала транзакции; откат остановлен", path)
	}
	return removeIfExists(path)
}

func reserveKeyPath(directory, pattern string) (string, error) {
	file, err := os.CreateTemp(directory, pattern)
	if err != nil {
		return "", fmt.Errorf("не удалось выделить временный путь ключа: %w", err)
	}
	path := file.Name()
	if err := file.Close(); err != nil {
		_ = os.Remove(path)
		return "", fmt.Errorf("не удалось закрыть временный файл ключа: %w", err)
	}
	if err := os.Remove(path); err != nil {
		return "", fmt.Errorf("не удалось подготовить временный путь ключа: %w", err)
	}
	return path, nil
}

func writeKeyTemp(directory, pattern string, content []byte, mode os.FileMode) (string, error) {
	file, err := os.CreateTemp(directory, pattern)
	if err != nil {
		return "", err
	}
	path := file.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(path)
		}
	}()

	if err := file.Chmod(mode); err != nil {
		_ = file.Close()
		return "", err
	}
	if err := file.Close(); err != nil {
		return "", err
	}
	if mode == 0600 {
		if err := securePrivateKey(path); err != nil {
			return "", err
		}
	}

	file, err = os.OpenFile(path, os.O_WRONLY|os.O_TRUNC, mode)
	if err != nil {
		return "", err
	}
	if _, err := file.Write(content); err != nil {
		_ = file.Close()
		return "", err
	}
	if err := file.Sync(); err != nil {
		_ = file.Close()
		return "", err
	}
	if err := file.Close(); err != nil {
		return "", err
	}
	cleanup = false
	return path, nil
}

func copyFileWithMode(sourcePath, destinationPath string, mode os.FileMode) error {
	content, err := os.ReadFile(sourcePath)
	if err != nil {
		return fmt.Errorf("не удалось прочитать резервируемый ключ %s: %w", sourcePath, err)
	}
	tempPath, err := writeKeyTemp(filepath.Dir(destinationPath), ".key-copy-*.tmp", content, mode)
	if err != nil {
		return fmt.Errorf("не удалось подготовить резервный ключ %s: %w", destinationPath, err)
	}
	defer os.Remove(tempPath)
	if err := os.Rename(tempPath, destinationPath); err != nil {
		return fmt.Errorf("не удалось установить резервный ключ %s: %w", destinationPath, err)
	}
	return nil
}

// SignFile подписывает содержимое файла закрытым ключом.
func SignFile(filePath, privateKeyPath, signaturePath string) error {
	absolutePrivatePath, err := filepath.Abs(privateKeyPath)
	if err != nil {
		return fmt.Errorf("не удалось нормализовать путь закрытого ключа: %w", err)
	}
	privateKeyPath = absolutePrivatePath
	if err := recoverKeyPairTransaction(privateKeyPath, ""); err != nil {
		return fmt.Errorf("не удалось восстановить ключевую пару: %w", err)
	}

	fileContent, err := os.ReadFile(filePath)
	if err != nil {
		return fmt.Errorf("не удалось прочитать файл для подписи: %w", err)
	}

	if err := securePrivateKey(privateKeyPath); err != nil {
		return err
	}

	privateKeyText, err := os.ReadFile(privateKeyPath)
	if err != nil {
		return fmt.Errorf("не удалось прочитать закрытый ключ: %w", err)
	}

	privateKey, err := decodePrivateKey(privateKeyText)
	if err != nil {
		return err
	}

	signature := ed25519.Sign(privateKey, fileContent)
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
