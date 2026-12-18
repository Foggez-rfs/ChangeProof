package main

import (
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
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
	RootDirectory  string
	SnapshotPath   string
	SignaturePath  string
	PrivateKeyPath string
	PublicKeyPath  string
	PinPath        string
	BackupDir      string
	Address        string
	ReportPath     string
	CreatePin      bool
	ScopePath      string
}

func defaultPaths() cliPaths {
	return cliPaths{
		RootDirectory:  defaultRootDirectory,
		SnapshotPath:   defaultSnapshotPath,
		SignaturePath:  defaultSignaturePath,
		PrivateKeyPath: defaultPrivateKeyPath,
		PublicKeyPath:  defaultPublicKeyPath,
		PinPath:        defaultPublicKeyPath + ".pin",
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
			return 1
		}
		fmt.Fprintln(stdout, "Ключевой файл успешно ротирован.")
		fmt.Fprintf(stdout, "Резерв закрытого ключа: %s\n", privateBackup)
		fmt.Fprintf(stdout, "Резерв открытого ключа: %s\n", publicBackup)
		fmt.Fprintln(stdout, "Закрепленный отпечаток требует явного обновления после проверки новой пары.")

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
	fmt.Fprintln(output, "  verify:   --baseline, --signature, --public-key, --pin-file, --report, --scope")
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
	flags.StringVar(&paths.PinPath, "pin-file", paths.PinPath, "Путь к закрепленному отпечатку ключа")
	flags.BoolVar(&paths.CreatePin, "pin", false, "Создать отпечаток открытого ключа")
	if err := flags.Parse(args); err != nil {
		return cliPaths{}, err
	}
	if flags.NArg() != 0 {
		return cliPaths{}, fmt.Errorf("неожиданные параметры: %v", flags.Args())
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
	flags.StringVar(&paths.PinPath, "pin-file", paths.PinPath, "Путь к закрепленному отпечатку ключа")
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
	baseline, err := buildBaseline(paths.RootDirectory)
	if err != nil {
		return err
	}

	saveDirectory := filepath.Dir(paths.SnapshotPath)
	if err := os.MkdirAll(saveDirectory, 0755); err != nil {
		return fmt.Errorf("не удалось создать директорию снимка: %w", err)
	}

	nextBaseline, err := reserveTemporaryPath(saveDirectory, ".baseline-next-")
	if err != nil {
		return err
	}
	defer os.Remove(nextBaseline)

	nextSignature, err := reserveTemporaryPath(saveDirectory, ".signature-next-")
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
	baselineBackup, baselineExisted, err := backupExistingFile(snapshotPath)
	if err != nil {
		return err
	}

	signatureBackup, signatureExisted, err := backupExistingFile(signaturePath)
	if err != nil {
		if baselineExisted {
			_ = os.Rename(baselineBackup, snapshotPath)
		}
		return err
	}

	if err := os.Rename(nextBaseline, snapshotPath); err != nil {
		restoreBackup(snapshotPath, baselineBackup, baselineExisted)
		restoreBackup(signaturePath, signatureBackup, signatureExisted)
		return fmt.Errorf("не удалось установить новый Baseline: %w", err)
	}

	if err := os.Rename(nextSignature, signaturePath); err != nil {
		_ = os.Remove(snapshotPath)
		restoreBackup(snapshotPath, baselineBackup, baselineExisted)
		restoreBackup(signaturePath, signatureBackup, signatureExisted)
		return fmt.Errorf("не удалось установить новую подпись: %w", err)
	}

	if baselineExisted {
		_ = os.Remove(baselineBackup)
	}
	if signatureExisted {
		_ = os.Remove(signatureBackup)
	}

	return nil
}

func backupExistingFile(path string) (backupPath string, existed bool, err error) {
	if _, err := os.Lstat(path); err != nil {
		if os.IsNotExist(err) {
			return "", false, nil
		}
		return "", false, fmt.Errorf("не удалось проверить существующий файл %s: %w", path, err)
	}

	backupPath, err = reserveTemporaryPath(filepath.Dir(path), "."+filepath.Base(path)+".backup-")
	if err != nil {
		return "", false, err
	}

	if err := os.Rename(path, backupPath); err != nil {
		return "", false, fmt.Errorf("не удалось создать резервную копию %s: %w", path, err)
	}

	return backupPath, true, nil
}

func restoreBackup(path, backupPath string, existed bool) {
	if !existed {
		_ = os.Remove(path)
		return
	}

	_ = os.Remove(path)
	_ = os.Rename(backupPath, path)
}

func buildBaseline(rootPath string) (snapshot.Baseline, error) {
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
	if paths.PinPath != "" {
		if err := integrity.VerifyPublicKeyPin(paths.PublicKeyPath, paths.PinPath); err != nil {
			return fmt.Errorf("отказ проверки закрепленного ключа: %w", err)
		}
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
