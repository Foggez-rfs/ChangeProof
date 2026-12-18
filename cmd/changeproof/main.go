package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"changeproof/internal/checker"
	changeconfig "changeproof/internal/config"
	"changeproof/internal/integrity"
	"changeproof/internal/reporter"
	"changeproof/internal/scanner"
	"changeproof/internal/snapshot"
	"changeproof/internal/storage"
	webserver "changeproof/internal/web"
)

const (
	defaultRootDirectory  = "testdata/server"
	defaultSnapshotPath   = "testdata/snapshots/baseline.json"
	defaultSignaturePath  = "testdata/snapshots/baseline.sig"
	defaultPrivateKeyPath = "keys/baseline_private.key"
	defaultPublicKeyPath  = "keys/baseline_public.key"
)

type cliPaths struct {
	RootDirectory      string
	SnapshotPath       string
	SignaturePath      string
	PrivateKeyPath     string
	PublicKeyPath      string
	PinPath            string
	TrustedFingerprint string
	BackupDir          string
	Address            string
	ReportPath         string
	CreatePin          bool
	ScopePath          string
}

func defaultPaths() cliPaths {
	return cliPaths{
		RootDirectory:  defaultRootDirectory,
		SnapshotPath:   defaultSnapshotPath,
		SignaturePath:  defaultSignaturePath,
		PrivateKeyPath: defaultPrivateKeyPath,
		PublicKeyPath:  defaultPublicKeyPath,
		BackupDir:      "keys/backups",
		Address:        "127.0.0.1:8080",
	}
}

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(args []string, stdout, stderr io.Writer) int {
	if len(args) < 1 {
		printUsage(stdout)
		return 2
	}

	switch args[0] {
	case "init-key":
		paths, err := parseInitKeyArgs(args[1:], stderr)
		if err != nil {
			return 2
		}
		if err := createKeys(stdout, paths.PrivateKeyPath, paths.PublicKeyPath); err != nil {
			fmt.Fprintf(stderr, "Ошибка создания ключей: %v\n", err)
			return 1
		}
		if paths.CreatePin {
			if err := integrity.CreatePublicKeyPin(paths.PublicKeyPath, paths.PinPath); err != nil {
				fmt.Fprintf(stderr, "Ошибка закрепления открытого ключа: %v\n", err)
				return 1
			}
			fmt.Fprintf(stdout, "Открытый ключ закреплен: %s\n", paths.PinPath)
			fingerprint, err := integrity.PublicKeyFingerprint(paths.PublicKeyPath)
			if err != nil {
				fmt.Fprintf(stderr, "Ключ создан, но не удалось вычислить отпечаток: %v\n", err)
				return 1
			}
			fmt.Fprintf(stdout, "SHA-256 fingerprint (сохраните отдельно): %s\n", fingerprint)
		}

	case "rotate-key":
		paths, err := parseRotateKeyArgs(args[1:], stderr)
		if err != nil {
			return 2
		}
		privateBackup, publicBackup, err := integrity.RotateKeyPair(
			paths.PrivateKeyPath,
			paths.PublicKeyPath,
			paths.BackupDir,
		)
		if err != nil {
			fmt.Fprintf(stderr, "Ошибка ротации ключей: %v\n", err)
			if privateBackup != "" || publicBackup != "" {
				fmt.Fprintf(stderr, "Сохраненные резервные ключи: %s %s\n", privateBackup, publicBackup)
			}
			return 1
		}
		fmt.Fprintln(stdout, "Ключевой файл успешно ротирован.")
		fmt.Fprintf(stdout, "Резерв закрытого ключа: %s\n", privateBackup)
		fmt.Fprintf(stdout, "Резерв открытого ключа: %s\n", publicBackup)
		fingerprint, err := integrity.PublicKeyFingerprint(paths.PublicKeyPath)
		if err != nil {
			fmt.Fprintf(stderr, "Ключи ротированы, но не удалось вычислить новый fingerprint: %v\n", err)
			return 1
		}
		fmt.Fprintf(stdout, "Новый SHA-256 fingerprint: %s\n", fingerprint)
		fmt.Fprintln(stdout, "Обновляйте доверенный fingerprint только после проверки новой пары по независимому каналу.")

	case "snapshot":
		paths, err := parseSnapshotArgs(args[1:], stderr)
		if err != nil {
			return 2
		}
		if err := createSnapshot(stdout, paths); err != nil {
			fmt.Fprintf(stderr, "Ошибка создания снимка: %v\n", err)
			return 1
		}

	case "verify":
		paths, err := parseVerifyArgs(args[1:], stderr)
		if err != nil {
			return 2
		}
		if err := verifySnapshot(stdout, paths); err != nil {
			fmt.Fprintf(stderr, "Ошибка проверки: %v\n", err)
			return 1
		}

	case "web":
		paths, err := parseWebArgs(args[1:], stderr)
		if err != nil {
			return 2
		}
		if err := webserver.Start(paths.Address); err != nil {
			fmt.Fprintf(stderr, "Ошибка запуска веб-интерфейса: %v\n", err)
			return 1
		}

	default:
		fmt.Fprintln(stderr, "Неизвестная команда:", args[0])
		printUsage(stdout)
		return 2
	}

	return 0
}

func printUsage(output io.Writer) {
	fmt.Fprintln(output, "ChangeProof — система проверки изменений IT-инфраструктуры")
	fmt.Fprintln(output)
	fmt.Fprintln(output, "Команды:")
	fmt.Fprintln(output, "  changeproof init-key  — создать пару ключей")
	fmt.Fprintln(output, "  changeproof snapshot  — создать и подписать Baseline")
	fmt.Fprintln(output, "  changeproof verify    — проверить подпись и изменения")
	fmt.Fprintln(output, "  changeproof web       — запустить веб-интерфейс")
	fmt.Fprintln(output, "  changeproof rotate-key — ротировать пару ключей")
	fmt.Fprintln(output)
	fmt.Fprintln(output, "Параметры:")
	fmt.Fprintln(output, "  snapshot: --root, --baseline, --signature, --private-key, --scope")
	fmt.Fprintln(output, "  verify:   --baseline, --signature, --public-key, --pin-file или --trusted-key-sha256, --report, --scope")
	fmt.Fprintln(output, "  init-key: --private-key, --public-key, --pin-file, --pin")
	fmt.Fprintln(output, "  rotate:   --private-key, --public-key, --backup-dir")
	fmt.Fprintln(output, "  web:      --address")
}

func parseInitKeyArgs(args []string, stderr io.Writer) (cliPaths, error) {
	paths := defaultPaths()
	flags := flag.NewFlagSet("init-key", flag.ContinueOnError)
	flags.SetOutput(stderr)
	flags.StringVar(&paths.PrivateKeyPath, "private-key", paths.PrivateKeyPath, "Путь к закрытому ключу")
	flags.StringVar(&paths.PublicKeyPath, "public-key", paths.PublicKeyPath, "Путь к открытому ключу")
	flags.StringVar(&paths.PinPath, "pin-file", "", "Путь к файлу отпечатка")
	flags.BoolVar(&paths.CreatePin, "pin", false, "Создать отпечаток открытого ключа")
	if err := flags.Parse(args); err != nil {
		return cliPaths{}, err
	}
	if flags.NArg() != 0 {
		return cliPaths{}, fmt.Errorf("неожиданные параметры: %v", flags.Args())
	}
	if paths.PinPath == "" {
		paths.PinPath = paths.PublicKeyPath + ".pin"
	}
	return paths, nil
}

func parseSnapshotArgs(args []string, stderr io.Writer) (cliPaths, error) {
	paths := defaultPaths()
	if scopePath := scopeArgValue(args); scopePath != "" {
		scope, err := changeconfig.LoadScope(scopePath)
		if err != nil {
			return cliPaths{}, err
		}
		paths.RootDirectory = scope.RootDirectory
		paths.SnapshotPath = scope.SnapshotPath
		paths.SignaturePath = scope.SignaturePath
		if scope.PrivateKeyPath != "" {
			paths.PrivateKeyPath = scope.PrivateKeyPath
		}
		paths.ScopePath = scopePath
	}
	flags := flag.NewFlagSet("snapshot", flag.ContinueOnError)
	flags.SetOutput(stderr)
	flags.StringVar(&paths.RootDirectory, "root", paths.RootDirectory, "Корневая директория сканирования")
	flags.StringVar(&paths.SnapshotPath, "baseline", paths.SnapshotPath, "Путь Baseline")
	flags.StringVar(&paths.SignaturePath, "signature", paths.SignaturePath, "Путь подписи Baseline")
	flags.StringVar(&paths.PrivateKeyPath, "private-key", paths.PrivateKeyPath, "Путь к закрытому ключу")
	flags.StringVar(&paths.ScopePath, "scope", paths.ScopePath, "Путь JSON scope-файла")
	if err := flags.Parse(args); err != nil {
		return cliPaths{}, err
	}
	if flags.NArg() != 0 {
		return cliPaths{}, fmt.Errorf("неожиданные параметры: %v", flags.Args())
	}
	return paths, nil
}

func parseVerifyArgs(args []string, stderr io.Writer) (cliPaths, error) {
	paths := defaultPaths()
	if scopePath := scopeArgValue(args); scopePath != "" {
		scope, err := changeconfig.LoadScope(scopePath)
		if err != nil {
			return cliPaths{}, err
		}
		paths.SnapshotPath = scope.SnapshotPath
		paths.SignaturePath = scope.SignaturePath
		if scope.PublicKeyPath != "" {
			paths.PublicKeyPath = scope.PublicKeyPath
		}
		if scope.PinPath != "" {
			paths.PinPath = scope.PinPath
		}
		if scope.ReportPath != "" {
			paths.ReportPath = scope.ReportPath
		}
		paths.ScopePath = scopePath
	}
	flags := flag.NewFlagSet("verify", flag.ContinueOnError)
	flags.SetOutput(stderr)
	flags.StringVar(&paths.SnapshotPath, "baseline", paths.SnapshotPath, "Путь Baseline")
	flags.StringVar(&paths.SignaturePath, "signature", paths.SignaturePath, "Путь подписи Baseline")
	flags.StringVar(&paths.PublicKeyPath, "public-key", paths.PublicKeyPath, "Путь к открытому ключу")
	flags.StringVar(&paths.PinPath, "pin-file", paths.PinPath, "Путь к отдельно защищенному файлу отпечатка")
	flags.StringVar(&paths.TrustedFingerprint, "trusted-key-sha256", "", "Доверенный SHA-256 отпечаток, полученный из внешнего источника")
	flags.StringVar(&paths.ReportPath, "report", paths.ReportPath, "Путь JSON-отчета")
	flags.StringVar(&paths.ScopePath, "scope", paths.ScopePath, "Путь JSON scope-файла")
	if err := flags.Parse(args); err != nil {
		return cliPaths{}, err
	}
	if flags.NArg() != 0 {
		return cliPaths{}, fmt.Errorf("неожиданные параметры: %v", flags.Args())
	}
	return paths, nil
}

func parseWebArgs(args []string, stderr io.Writer) (cliPaths, error) {
	paths := defaultPaths()
	flags := flag.NewFlagSet("web", flag.ContinueOnError)
	flags.SetOutput(stderr)
	flags.StringVar(&paths.Address, "address", paths.Address, "Адрес локального веб-сервера")
	if err := flags.Parse(args); err != nil {
		return cliPaths{}, err
	}
	if flags.NArg() != 0 {
		return cliPaths{}, fmt.Errorf("неожиданные параметры: %v", flags.Args())
	}
	return paths, nil
}

func parseRotateKeyArgs(args []string, stderr io.Writer) (cliPaths, error) {
	paths := defaultPaths()
	flags := flag.NewFlagSet("rotate-key", flag.ContinueOnError)
	flags.SetOutput(stderr)
	flags.StringVar(&paths.PrivateKeyPath, "private-key", paths.PrivateKeyPath, "Путь к закрытому ключу")
	flags.StringVar(&paths.PublicKeyPath, "public-key", paths.PublicKeyPath, "Путь к открытому ключу")
	flags.StringVar(&paths.BackupDir, "backup-dir", paths.BackupDir, "Каталог резервных ключей")
	if err := flags.Parse(args); err != nil {
		return cliPaths{}, err
	}
	if flags.NArg() != 0 {
		return cliPaths{}, fmt.Errorf("неожиданные параметры: %v", flags.Args())
	}
	return paths, nil
}

func scopeArgValue(args []string) string {
	for index, arg := range args {
		if arg == "--scope" && index+1 < len(args) {
			return args[index+1]
		}
		const prefix = "--scope="
		if len(arg) >= len(prefix) && arg[:len(prefix)] == prefix {
			return arg[len(prefix):]
		}
	}
	return ""
}

func createKeys(output io.Writer, privateKeyPath, publicKeyPath string) error {
	if err := integrity.GenerateKeyPair(privateKeyPath, publicKeyPath); err != nil {
		return err
	}

	fmt.Fprintln(output, "Пара ключей успешно создана.")
	return nil
}

func createSnapshot(output io.Writer, paths cliPaths) error {
	var err error
	paths.SnapshotPath, err = filepath.Abs(paths.SnapshotPath)
	if err != nil {
		return fmt.Errorf("не удалось нормализовать путь Baseline: %w", err)
	}
	paths.SignaturePath, err = filepath.Abs(paths.SignaturePath)
	if err != nil {
		return fmt.Errorf("не удалось нормализовать путь подписи: %w", err)
	}

	baseline, err := buildBaseline(paths.RootDirectory)
	if err != nil {
		return err
	}

	if err := recoverSnapshotPair(paths.SnapshotPath, paths.SignaturePath); err != nil {
		return fmt.Errorf("не удалось восстановить транзакцию Baseline: %w", err)
	}

	baselineDirectory := filepath.Dir(paths.SnapshotPath)
	signatureDirectory := filepath.Dir(paths.SignaturePath)
	if err := os.MkdirAll(baselineDirectory, 0755); err != nil {
		return fmt.Errorf("не удалось создать директорию снимка: %w", err)
	}
	if err := os.MkdirAll(signatureDirectory, 0755); err != nil {
		return fmt.Errorf("не удалось создать директорию подписи: %w", err)
	}

	nextBaseline, err := reserveTemporaryPath(baselineDirectory, ".baseline-next-")
	if err != nil {
		return err
	}
	defer os.Remove(nextBaseline)

	nextSignature, err := reserveTemporaryPath(signatureDirectory, ".signature-next-")
	if err != nil {
		return err
	}
	defer os.Remove(nextSignature)

	if err := storage.SaveSnapshot(baseline, nextBaseline); err != nil {
		return err
	}

	if err := integrity.SignFile(nextBaseline, paths.PrivateKeyPath, nextSignature); err != nil {
		return err
	}

	if err := commitSnapshotPair(nextBaseline, nextSignature, paths.SnapshotPath, paths.SignaturePath); err != nil {
		return err
	}

	fmt.Fprintln(output, "Baseline успешно создан и подписан.")
	fmt.Fprintf(output, "Файлов: %d\n", len(baseline.Files))
	fmt.Fprintf(output, "Директорий: %d\n", len(baseline.Directories))
	return nil
}

func reserveTemporaryPath(directory, pattern string) (string, error) {
	file, err := os.CreateTemp(directory, pattern)
	if err != nil {
		return "", fmt.Errorf("не удалось создать временный файл: %w", err)
	}

	path := file.Name()
	if err := file.Close(); err != nil {
		_ = os.Remove(path)
		return "", fmt.Errorf("не удалось закрыть временный файл: %w", err)
	}
	if err := os.Remove(path); err != nil {
		return "", fmt.Errorf("не удалось подготовить временный файл: %w", err)
	}

	return path, nil
}

func writeJSONReport(reportPath string, results []checker.CheckResult) error {
	saveDirectory := filepath.Dir(reportPath)
	if err := os.MkdirAll(saveDirectory, 0755); err != nil {
		return fmt.Errorf("не удалось создать каталог JSON-отчета: %w", err)
	}

	tempFile, err := os.CreateTemp(saveDirectory, ".report-*.tmp")
	if err != nil {
		return fmt.Errorf("не удалось создать временный JSON-отчет: %w", err)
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
		return fmt.Errorf("не удалось установить права JSON-отчета: %w", err)
	}
	if err := reporter.WriteJSONReport(tempFile, results); err != nil {
		_ = tempFile.Close()
		return err
	}
	if err := tempFile.Sync(); err != nil {
		_ = tempFile.Close()
		return fmt.Errorf("не удалось синхронизировать JSON-отчет: %w", err)
	}
	if err := tempFile.Close(); err != nil {
		return fmt.Errorf("не удалось закрыть JSON-отчет: %w", err)
	}
	if err := os.Rename(tempPath, reportPath); err != nil {
		return fmt.Errorf("не удалось атомарно сохранить JSON-отчет: %w", err)
	}

	cleanup = false
	return nil
}

func commitSnapshotPair(
	nextBaseline string,
	nextSignature string,
	snapshotPath string,
	signaturePath string,
) error {
	if filepath.Clean(snapshotPath) == filepath.Clean(signaturePath) {
		return fmt.Errorf("пути Baseline и подписи должны различаться")
	}

	baselineBackup, baselineExisted, err := createBackupCopy(snapshotPath)
	if err != nil {
		return err
	}

	signatureBackup, signatureExisted, err := createBackupCopy(signaturePath)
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
	if err := writeTransaction(journalPath, transaction); err != nil {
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
	if err := os.Rename(nextSignature, signaturePath); err != nil {
		if recoveryErr := recoverSnapshotPair(snapshotPath, signaturePath); recoveryErr != nil {
			return fmt.Errorf("не удалось установить новую подпись: %v; откат не завершен: %w", err, recoveryErr)
		}
		return fmt.Errorf("не удалось установить новую подпись: %w", err)
	}

	if err := writeCommitMarker(journalPath + ".committed"); err != nil {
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

func createBackupCopy(path string) (string, bool, error) {
	if _, err := os.Lstat(path); err != nil {
		if os.IsNotExist(err) {
			return "", false, nil
		}
		return "", false, fmt.Errorf("не удалось проверить существующий файл %s: %w", path, err)
	}

	backupPath, err := reserveTemporaryPath(filepath.Dir(path), "."+filepath.Base(path)+".backup-")
	if err != nil {
		return "", false, err
	}

	if err := copyFileDurable(path, backupPath, 0600); err != nil {
		_ = os.Remove(backupPath)
		return "", false, fmt.Errorf("не удалось создать резервную копию %s: %w", path, err)
	}

	return backupPath, true, nil
}

func copyFileDurable(sourcePath, destinationPath string, mode os.FileMode) error {
	content, err := os.ReadFile(sourcePath)
	if err != nil {
		return err
	}

	file, err := os.OpenFile(destinationPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, mode)
	if err != nil {
		return err
	}
	if err := file.Chmod(mode); err != nil {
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
	return file.Close()
}

func writeTransaction(journalPath string, transaction snapshotTransaction) error {
	content, err := json.Marshal(transaction)
	if err != nil {
		return err
	}
	directory := filepath.Dir(journalPath)
	tempFile, err := os.CreateTemp(directory, ".snapshot-transaction-*.tmp")
	if err != nil {
		return err
	}
	tempPath := tempFile.Name()
	defer os.Remove(tempPath)

	if err := tempFile.Chmod(0600); err != nil {
		_ = tempFile.Close()
		return err
	}
	if _, err := tempFile.Write(content); err != nil {
		_ = tempFile.Close()
		return err
	}
	if err := tempFile.Sync(); err != nil {
		_ = tempFile.Close()
		return err
	}
	if err := tempFile.Close(); err != nil {
		return err
	}
	return os.Rename(tempPath, journalPath)
}

func writeCommitMarker(markerPath string) error {
	file, err := os.CreateTemp(filepath.Dir(markerPath), ".snapshot-commit-*.tmp")
	if err != nil {
		return err
	}
	tempPath := file.Name()
	defer os.Remove(tempPath)
	if _, err := file.WriteString("committed\n"); err != nil {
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
	return os.Rename(tempPath, markerPath)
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
	if transaction.BaselineExisted && !validTransactionBackup(snapshotPath, transaction.BaselineBackup) {
		return fmt.Errorf("путь резервной копии baseline в журнале некорректен")
	}
	if transaction.SignatureExisted && !validTransactionBackup(signaturePath, transaction.SignatureBackup) {
		return fmt.Errorf("путь резервной копии подписи в журнале некорректен")
	}
	if transaction.BaselineBackup != "" && !validTransactionBackup(snapshotPath, transaction.BaselineBackup) {
		return fmt.Errorf("путь backup baseline в журнале некорректен")
	}
	if transaction.SignatureBackup != "" && !validTransactionBackup(signaturePath, transaction.SignatureBackup) {
		return fmt.Errorf("путь backup подписи в журнале некорректен")
	}
	if !transaction.BaselineExisted && transaction.BaselineBackup != "" ||
		!transaction.SignatureExisted && transaction.SignatureBackup != "" {
		return fmt.Errorf("журнал транзакции содержит лишний путь резервной копии")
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
	if !validTransactionBackup(path, backupPath) {
		return fmt.Errorf("путь резервной копии не соответствует артефакту %s", path)
	}

	if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("не удалось удалить артефакт перед восстановлением %s: %w", path, err)
	}
	if err := copyFileDurable(backupPath, path, 0600); err != nil {
		return fmt.Errorf("не удалось восстановить артефакт %s: %w", path, err)
	}
	return nil
}

func validTransactionBackup(path, backupPath string) bool {
	if backupPath == "" || filepath.Dir(filepath.Clean(path)) != filepath.Dir(filepath.Clean(backupPath)) {
		return false
	}
	prefix := "." + filepath.Base(path) + ".backup-"
	return strings.HasPrefix(filepath.Base(backupPath), prefix)
}

func buildBaseline(rootPath string) (snapshot.Baseline, error) {
	absoluteRoot, err := filepath.Abs(rootPath)
	if err != nil {
		return snapshot.Baseline{}, fmt.Errorf("не удалось нормализовать корневую директорию: %w", err)
	}
	rootPath = absoluteRoot

	baseline := snapshot.Baseline{
		CreatedAt: time.Now(),
		RootPath:  rootPath,
	}

	foundFiles, err := scanner.ScanFiles(rootPath)
	if err != nil {
		return snapshot.Baseline{}, fmt.Errorf("ошибка сканирования файлов: %w", err)
	}

	for _, filePath := range foundFiles {
		file, err := snapshot.CalculateHash(filePath)
		if err != nil {
			return snapshot.Baseline{}, fmt.Errorf(
				"ошибка обработки файла %s: %w",
				filePath,
				err,
			)
		}

		baseline.Files = append(baseline.Files, file)
	}

	foundDirectories, err := scanner.ScanDirectories(rootPath)
	if err != nil {
		return snapshot.Baseline{}, fmt.Errorf("ошибка сканирования директорий: %w", err)
	}

	for _, directoryPath := range foundDirectories {
		baseline.Directories = append(
			baseline.Directories,
			snapshot.DirectorySnapshot{
				DirectoryPath: directoryPath,
			},
		)
	}

	foundSymlinks, err := scanner.ScanSymlinks(rootPath)
	if err != nil {
		return snapshot.Baseline{}, fmt.Errorf("ошибка сканирования символических ссылок: %w", err)
	}
	baseline.Symlinks = foundSymlinks

	return baseline, nil
}

func verifySnapshot(output io.Writer, paths cliPaths) error {
	var err error
	paths.SnapshotPath, err = filepath.Abs(paths.SnapshotPath)
	if err != nil {
		return fmt.Errorf("не удалось нормализовать путь Baseline: %w", err)
	}
	paths.SignaturePath, err = filepath.Abs(paths.SignaturePath)
	if err != nil {
		return fmt.Errorf("не удалось нормализовать путь подписи: %w", err)
	}

	if err := recoverSnapshotPair(paths.SnapshotPath, paths.SignaturePath); err != nil {
		return fmt.Errorf("не удалось восстановить транзакцию Baseline: %w", err)
	}

	if paths.TrustedFingerprint != "" {
		if err := integrity.VerifyPublicKeyFingerprint(paths.PublicKeyPath, paths.TrustedFingerprint); err != nil {
			return fmt.Errorf("отказ проверки закрепленного ключа: %w", err)
		}
	} else if paths.PinPath != "" {
		if err := integrity.VerifyPublicKeyPin(paths.PublicKeyPath, paths.PinPath); err != nil {
			return fmt.Errorf("отказ проверки закрепленного ключа: %w", err)
		}
	} else {
		return fmt.Errorf("для проверки требуется --trusted-key-sha256 или отдельно защищенный --pin-file")
	}

	if err := integrity.VerifyFile(paths.SnapshotPath, paths.PublicKeyPath, paths.SignaturePath); err != nil {
		return fmt.Errorf("проверка подписи не пройдена: %w", err)
	}

	baseline, err := storage.LoadSnapshot(paths.SnapshotPath)
	if err != nil {
		return fmt.Errorf("ошибка загрузки Baseline: %w", err)
	}

	results := checker.CheckSnapshot(baseline)

	fmt.Fprintln(output, "Проверка завершена.")
	reporter.PrintReportTo(output, results)

	if paths.ReportPath != "" {
		if err := writeJSONReport(paths.ReportPath, results); err != nil {
			return err
		}
		fmt.Fprintf(output, "JSON-отчет: %s\n", paths.ReportPath)
	}
	return nil
}
