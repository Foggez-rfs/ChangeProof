// Определение флагов всех CLI-команд. Каждой команде соответствует
// parse<Command>Args; общие пути — defaultPaths(). Новая команда:
// флаги здесь + ветка в run() (main.go).
package main

import (
	"flag"
	"fmt"
	"io"
	"time"

	changeconfig "changeproof/internal/config"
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
	PinOnly            bool
	ScopePath          string
	FailOn             string
	CheckInterval      time.Duration
	AllowNonLoopback   bool
	CollectTimeout     time.Duration
	SessionsDir        string
	RequestsDir        string
	JournalPath        string
}

func defaultPaths() cliPaths {
	return cliPaths{
		RootDirectory:  "", // корневая директория обязательна: --root или --scope
		SnapshotPath:   defaultSnapshotPath,
		SignaturePath:  defaultSignaturePath,
		PrivateKeyPath: defaultPrivateKeyPath,
		PublicKeyPath:  defaultPublicKeyPath,
		BackupDir:      "keys/backups",
		Address:        "127.0.0.1:8080",
		SessionsDir:    "sessions",
		RequestsDir:    "requests",
		JournalPath:    "journal.jsonl",
	}
}

// printParamsError печатает ошибки разбора аргументов. Ранее такие ошибки
// молча приводили к коду выхода 2 без объяснения причины.
func printParamsError(stderr io.Writer, err error) {
	if err == nil {
		return
	}
	fmt.Fprintf(stderr, "Ошибка параметров: %v\n", err)
}

func parseInitKeyArgs(args []string, stderr io.Writer) (cliPaths, error) {
	paths := defaultPaths()
	flags := flag.NewFlagSet("init-key", flag.ContinueOnError)
	flags.SetOutput(stderr)
	flags.StringVar(&paths.PrivateKeyPath, "private-key", paths.PrivateKeyPath, "Путь к закрытому ключу")
	flags.StringVar(&paths.PublicKeyPath, "public-key", paths.PublicKeyPath, "Путь к открытому ключу")
	flags.StringVar(&paths.PinPath, "pin-file", "", "Путь к файлу отпечатка")
	flags.BoolVar(&paths.CreatePin, "pin", false, "Создать отпечаток открытого ключа")
	flags.BoolVar(&paths.PinOnly, "pin-only", false, "Пересоздать pin-файл для СУЩЕСТВУЮЩЕГО открытого ключа (без генерации ключей)")
	if err := flags.Parse(args); err != nil {
		return cliPaths{}, err
	}
	if flags.NArg() != 0 {
		return cliPaths{}, fmt.Errorf("неожиданные параметры: %v", flags.Args())
	}
	// Явное указание --pin-file означает, что pin нужно создать:
	// раньше флаг молча игнорировался без --pin.
	flags.Visit(func(f *flag.Flag) {
		if f.Name == "pin-file" {
			paths.CreatePin = true
		}
	})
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
	if paths.RootDirectory == "" {
		return cliPaths{}, fmt.Errorf("не указана корневая директория: используйте --root или --scope")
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
	flags.StringVar(&paths.FailOn, "fail-on", defaultFailOn, "Статусы, дающие код выхода 3: changed, missing, unexpected, unexpected-directory, directory-missing, unexpected-symlink, symlink-changed, inconclusive, all, none")
	flags.StringVar(&paths.ScopePath, "scope", paths.ScopePath, "Путь JSON scope-файла")
	if err := flags.Parse(args); err != nil {
		return cliPaths{}, err
	}
	if flags.NArg() != 0 {
		return cliPaths{}, fmt.Errorf("неожиданные параметры: %v", flags.Args())
	}
	if _, err := parseFailOnSet(paths.FailOn); err != nil {
		return cliPaths{}, err
	}
	return paths, nil
}

func parseWebArgs(args []string, stderr io.Writer) (cliPaths, error) {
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
		paths.ScopePath = scopePath
	}
	flags := flag.NewFlagSet("web", flag.ContinueOnError)
	flags.SetOutput(stderr)
	flags.StringVar(&paths.Address, "address", paths.Address, "Адрес веб-сервера")
	flags.StringVar(&paths.SnapshotPath, "baseline", paths.SnapshotPath, "Путь Baseline для панели")
	flags.StringVar(&paths.SignaturePath, "signature", paths.SignaturePath, "Путь подписи Baseline")
	flags.StringVar(&paths.PublicKeyPath, "public-key", paths.PublicKeyPath, "Путь к открытому ключу")
	flags.StringVar(&paths.PinPath, "pin-file", paths.PinPath, "Путь к pin-файлу открытого ключа")
	flags.DurationVar(&paths.CheckInterval, "check-interval", 60*time.Second, "Интервал автопроверки в панели (0 — отключить)")
	flags.StringVar(&paths.SessionsDir, "sessions-dir", paths.SessionsDir, "Каталог сеансов для панели")
	flags.StringVar(&paths.RequestsDir, "requests-dir", paths.RequestsDir, "Каталог заявок для панели")
	flags.StringVar(&paths.JournalPath, "journal-file", paths.JournalPath, "Файл журнала для панели")
	flags.BoolVar(&paths.AllowNonLoopback, "allow-non-loopback", false, "Разрешить привязку к адресу вне loopback (например, 0.0.0.0 в Docker)")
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
	flags.StringVar(&paths.PinPath, "pin-file", "", "Путь к pin-файлу для предупреждения об устаревшем отпечатке (по умолчанию <открытый ключ>.pin)")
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

func parseCollectArgs(args []string, stderr io.Writer) (cliPaths, error) {
	paths := defaultPaths()
	flags := flag.NewFlagSet("collect", flag.ContinueOnError)
	flags.SetOutput(stderr)
	flags.DurationVar(&paths.CollectTimeout, "timeout", 10*time.Second, "Таймаут сбора информации")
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
