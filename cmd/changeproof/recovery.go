// Транзакция замены пары «Baseline + подпись»: журнал .transaction,
// резервные копии, коммит-маркер и восстановление после сбоя на любом шаге.
// Аналогичная логика для ключей — internal/integrity (recoverKeyPairTransaction),
// общие файловые примитивы — internal/filetx.
package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"

	"changeproof/internal/filetx"
)

func commitSnapshotPair(
	nextBaseline string,
	nextSignature string,
	snapshotPath string,
	signaturePath string,
) error {
	if filepath.Clean(snapshotPath) == filepath.Clean(signaturePath) {
		return fmt.Errorf("пути Baseline и подписи должны различаться")
	}

	baselineBackup, baselineExisted, err := filetx.CreateBackupCopy(snapshotPath)
	if err != nil {
		return err
	}

	signatureBackup, signatureExisted, err := filetx.CreateBackupCopy(signaturePath)
	if err != nil {
		_ = os.Remove(baselineBackup)
		return err
	}

	transaction := snapshotTransaction{
		SnapshotPath:     filepath.Clean(snapshotPath),
		SignaturePath:    filepath.Clean(signaturePath),
		BaselineBackup:   baselineBackup,
		SignatureBackup:  signatureBackup,
		BaselineExisted:  baselineExisted,
		SignatureExisted: signatureExisted,
	}

	journalPath := snapshotPath + ".transaction"
	if err := filetx.WriteJSONAtomic(journalPath, ".snapshot-transaction-*.tmp", transaction); err != nil {
		_ = os.Remove(baselineBackup)
		_ = os.Remove(signatureBackup)
		return fmt.Errorf("не удалось записать журнал транзакции: %w", err)
	}

	if err := os.Rename(nextBaseline, snapshotPath); err != nil {
		if recoveryErr := recoverSnapshotPair(snapshotPath, signaturePath); recoveryErr != nil {
			return fmt.Errorf("не удалось установить новый Baseline: %v; откат не завершен: %w", err, recoveryErr)
		}
		return fmt.Errorf("не удалось установить новый Baseline: %w", err)
	}
	_ = filetx.SyncDir(filepath.Dir(snapshotPath))
	if err := os.Rename(nextSignature, signaturePath); err != nil {
		if recoveryErr := recoverSnapshotPair(snapshotPath, signaturePath); recoveryErr != nil {
			return fmt.Errorf("не удалось установить новую подпись: %v; откат не завершен: %w", err, recoveryErr)
		}
		return fmt.Errorf("не удалось установить новую подпись: %w", err)
	}
	_ = filetx.SyncDir(filepath.Dir(signaturePath))

	if err := filetx.WriteCommitMarker(journalPath + ".committed"); err != nil {
		if recoveryErr := recoverSnapshotPair(snapshotPath, signaturePath); recoveryErr != nil {
			return fmt.Errorf("не удалось зафиксировать транзакцию Baseline: %v; откат не завершен: %w", err, recoveryErr)
		}
		return fmt.Errorf("не удалось зафиксировать транзакцию Baseline: %w", err)
	}

	if err := recoverSnapshotPair(snapshotPath, signaturePath); err != nil {
		return fmt.Errorf("Baseline создан, но не удалось очистить журнал транзакции: %w", err)
	}
	return nil
}

type snapshotTransaction struct {
	SnapshotPath     string `json:"snapshot_path"`
	SignaturePath    string `json:"signature_path"`
	BaselineBackup   string `json:"baseline_backup,omitempty"`
	SignatureBackup  string `json:"signature_backup,omitempty"`
	BaselineExisted  bool   `json:"baseline_existed"`
	SignatureExisted bool   `json:"signature_existed"`
}

func recoverSnapshotPair(snapshotPath, signaturePath string) error {
	journalPath := snapshotPath + ".transaction"
	content, err := os.ReadFile(journalPath)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return fmt.Errorf("не удалось прочитать журнал %s: %w", journalPath, err)
	}

	var transaction snapshotTransaction
	if err := json.Unmarshal(content, &transaction); err != nil {
		return fmt.Errorf("поврежден журнал транзакции %s: %w", journalPath, err)
	}
	if transaction.SnapshotPath != filepath.Clean(snapshotPath) ||
		transaction.SignaturePath != filepath.Clean(signaturePath) {
		return fmt.Errorf("пути в журнале транзакции не совпадают с текущими путями")
	}

	backupPrefix := func(targetPath string) string {
		return "." + filepath.Base(targetPath) + ".backup-"
	}

	// Наличие backup обязательно, если файл существовал, и запрещено, если нет.
	if transaction.BaselineExisted && !filetx.PathHasTempPrefix(snapshotPath, transaction.BaselineBackup, backupPrefix(snapshotPath)) {
		return fmt.Errorf("путь резервной копии baseline в журнале некорректен")
	}
	if transaction.BaselineBackup != "" && !transaction.BaselineExisted {
		return fmt.Errorf("журнал транзакции содержит лишний путь резервной копии baseline")
	}
	if transaction.SignatureExisted && !filetx.PathHasTempPrefix(signaturePath, transaction.SignatureBackup, backupPrefix(signaturePath)) {
		return fmt.Errorf("путь резервной копии подписи в журнале некорректен")
	}
	if transaction.SignatureBackup != "" && !transaction.SignatureExisted {
		return fmt.Errorf("журнал транзакции содержит лишний путь резервной копии подписи")
	}

	markerPath := journalPath + ".committed"
	markerContent, markerErr := os.ReadFile(markerPath)
	committed := markerErr == nil
	if markerErr != nil && !os.IsNotExist(markerErr) {
		return fmt.Errorf("не удалось прочитать маркер транзакции: %w", markerErr)
	}
	if committed && string(markerContent) != "committed\n" {
		return fmt.Errorf("маркер транзакции поврежден")
	}

	if !committed {
		if err := restoreTransactionFile(snapshotPath, transaction.BaselineBackup, transaction.BaselineExisted); err != nil {
			return err
		}
		if err := restoreTransactionFile(signaturePath, transaction.SignatureBackup, transaction.SignatureExisted); err != nil {
			return err
		}
	}

	if err := os.Remove(journalPath); err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("не удалось удалить журнал транзакции: %w", err)
	}
	if err := os.Remove(markerPath); err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("не удалось удалить маркер транзакции: %w", err)
	}
	if transaction.BaselineBackup != "" {
		if err := os.Remove(transaction.BaselineBackup); err != nil && !os.IsNotExist(err) {
			return fmt.Errorf("не удалось удалить backup baseline: %w", err)
		}
	}
	if transaction.SignatureBackup != "" {
		if err := os.Remove(transaction.SignatureBackup); err != nil && !os.IsNotExist(err) {
			return fmt.Errorf("не удалось удалить backup подписи: %w", err)
		}
	}
	return nil
}

func restoreTransactionFile(path, backupPath string, existed bool) error {
	if !existed {
		if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
			return fmt.Errorf("не удалось удалить новый артефакт %s: %w", path, err)
		}
		return nil
	}

	backupPrefix := "." + filepath.Base(path) + ".backup-"
	if !filetx.PathHasTempPrefix(path, backupPath, backupPrefix) {
		return fmt.Errorf("путь резервной копии не соответствует артефакту %s", path)
	}

	if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("не удалось удалить артефакт перед восстановлением %s: %w", path, err)
	}
	if err := filetx.CopyFileDurable(backupPath, path, 0600); err != nil {
		return fmt.Errorf("не удалось восстановить артефакт %s: %w", path, err)
	}
	return nil
}
