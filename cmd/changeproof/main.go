// Точка входа ChangeProof: разбор команды и маршрутизация в обработчики.
// Логика команд живёт в соседних файлах: cli_flags.go (флаги),
// snapshot_cmd.go, verify_cmd.go, recovery.go (транзакция Baseline).
package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"time"

	"changeproof/internal/collectors/system"
	"changeproof/internal/integrity"
	"changeproof/internal/version"
	webserver "changeproof/internal/web"
)

const (
	defaultSnapshotPath   = "testdata/snapshots/baseline.json"
	defaultSignaturePath  = "testdata/snapshots/baseline.sig"
	defaultPrivateKeyPath = "keys/baseline_private.key"
	defaultPublicKeyPath  = "keys/baseline_public.key"
)

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(args []string, stdout, stderr io.Writer) int {
	if len(args) < 1 {
		printUsage(stdout)
		return 2
	}

	switch args[0] {
	case "help", "--help", "-h":
		printUsage(stdout)
		return 0

	case "version", "--version", "-v":
		fmt.Fprintf(stdout, "ChangeProof %s\n", version.Version)
		return 0

	case "init-key":
		paths, err := parseInitKeyArgs(args[1:], stderr)
		if err != nil {
			printParamsError(stderr, err)
			return 2
		}
		if paths.PinOnly {
			// Пересоздание pin для СУЩЕСТВУЮЩЕЙ пары: init-key без этого флага
			// отказал бы («ключ уже существует»), и pin было бы не восстановить.
			if err := integrity.CreatePublicKeyPin(paths.PublicKeyPath, paths.PinPath); err != nil {
				fmt.Fprintf(stderr, "Ошибка закрепления открытого ключа: %v\n", err)
				return 1
			}
			fmt.Fprintf(stdout, "Открытый ключ закреплен: %s\n", paths.PinPath)
			fingerprint, err := integrity.PublicKeyFingerprint(paths.PublicKeyPath)
			if err != nil {
				fmt.Fprintf(stderr, "Не удалось вычислить отпечаток: %v\n", err)
				return 1
			}
			fmt.Fprintf(stdout, "SHA-256 fingerprint (сохраните отдельно): %s\n", fingerprint)
			return 0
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
			printParamsError(stderr, err)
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
		warnStalePinAfterRotation(stdout, paths.PinPath)

	case "snapshot":
		paths, err := parseSnapshotArgs(args[1:], stderr)
		if err != nil {
			printParamsError(stderr, err)
			return 2
		}
		if err := createSnapshot(stdout, paths); err != nil {
			fmt.Fprintf(stderr, "Ошибка создания снимка: %v\n", err)
			return 1
		}

	case "verify":
		paths, err := parseVerifyArgs(args[1:], stderr)
		if err != nil {
			printParamsError(stderr, err)
			return 2
		}
		code, err := verifySnapshot(stdout, paths)
		if err != nil {
			fmt.Fprintf(stderr, "Ошибка проверки: %v\n", err)
			return 1
		}
		if code != 0 {
			return code
		}

	case "web":
		paths, err := parseWebArgs(args[1:], stderr)
		if err != nil {
			printParamsError(stderr, err)
			return 2
		}
		err = webserver.Start(webserver.Options{
			Address:          paths.Address,
			AllowNonLoopback: paths.AllowNonLoopback,
			BaselinePath:     paths.SnapshotPath,
			SignaturePath:    paths.SignaturePath,
			PublicKeyPath:    paths.PublicKeyPath,
			PinPath:          paths.PinPath,
			CheckInterval:    paths.CheckInterval,
			SessionsDir:      paths.SessionsDir,
			RequestsDir:      paths.RequestsDir,
			JournalPath:      paths.JournalPath,
		})
		if err != nil {
			fmt.Fprintf(stderr, "Ошибка запуска веб-интерфейса: %v\n", err)
			return 1
		}

	case "collect":
		paths, err := parseCollectArgs(args[1:], stderr)
		if err != nil {
			printParamsError(stderr, err)
			return 2
		}
		if err := runCollect(stdout, paths.CollectTimeout); err != nil {
			fmt.Fprintf(stderr, "Ошибка сбора информации: %v\n", err)
			return 1
		}

	case "session":
		return runSession(args[1:], stdout, stderr)

	case "request":
		return runRequest(args[1:], stdout, stderr)

	case "journal":
		return runJournal(args[1:], stdout, stderr)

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
	fmt.Fprintln(output, "  changeproof init-key   — создать пару ключей")
	fmt.Fprintln(output, "  changeproof snapshot   — создать и подписать Baseline")
	fmt.Fprintln(output, "  changeproof verify     — проверить подпись и изменения")
	fmt.Fprintln(output, "  changeproof rotate-key — ротировать пару ключей")
	fmt.Fprintln(output, "  changeproof collect    — собрать системную информацию (JSON)")
	fmt.Fprintln(output, "  changeproof session    — сеансы настройки серверов (start/status/capture/compare/end)")
	fmt.Fprintln(output, "  changeproof request    — заявки на изменения (create/list/show/approve/reject/apply/link)")
	fmt.Fprintln(output, "  changeproof journal    — журнал действий (list/verify)")
	fmt.Fprintln(output, "  changeproof web        — запустить живую веб-панель")
	fmt.Fprintln(output, "  changeproof version    — показать версию")
	fmt.Fprintln(output, "  changeproof help       — показать эту справку")
	fmt.Fprintln(output)
	fmt.Fprintln(output, "Параметры:")
	fmt.Fprintln(output, "  snapshot:   --root (обязателен), --baseline, --signature, --private-key, --scope")
	fmt.Fprintln(output, "  verify:     --baseline, --signature, --public-key, --pin-file | --trusted-key-sha256, --report, --scope, --fail-on")
	fmt.Fprintln(output, "  init-key:   --private-key, --public-key, --pin-file, --pin, --pin-only")
	fmt.Fprintln(output, "  rotate-key: --private-key, --public-key, --backup-dir, --pin-file")
	fmt.Fprintln(output, "  collect:    --timeout")
	fmt.Fprintln(output, "  session:    start --server (обязателен), --os, --dir | status [ID] --dir | capture ID --phase before|expected|after --file … --dir | compare ID --dir | end ID --dir")
	fmt.Fprintln(output, "  request:    create --server --description --change \"ключ=было=станет\" | list | show ID | approve ID | reject ID --reason | apply ID | link ID --session")
	fmt.Fprintln(output, "  journal:    list | verify [--file путь]")
	fmt.Fprintln(output, "  web:        --address, --baseline, --signature, --public-key, --pin-file, --check-interval, --sessions-dir, --requests-dir, --journal-file, --allow-non-loopback, --scope")
	fmt.Fprintln(output)
	fmt.Fprintln(output, "Коды выхода verify: 0 — отклонений нет, 3 — обнаружены отклонения (настраивается флагом --fail-on).")
}

// warnStalePinAfterRotation напоминает о существующем pin-файле, который
// продолжает относиться к старому ключу. Путь pin подсказывается флагом
// --pin-file (по умолчанию <открытый ключ>.pin). Файл намеренно не обновляется
// автоматически: пересоздание pin без проверки нового ключа по доверенному
// каналу разрушило бы модель доверия.
func warnStalePinAfterRotation(output io.Writer, pinPath string) {
	if pinPath == "" {
		return
	}
	if _, err := os.Lstat(pinPath); err != nil {
		return
	}
	fmt.Fprintf(output, "ПРЕДУПРЕЖДЕНИЕ: найден pin-файл %s — он относится к старому ключу.\n", pinPath)
	fmt.Fprintln(output, "Пересоздайте его (init-key --pin-only) только после проверки нового отпечатка по доверенному каналу.")
}

func createKeys(output io.Writer, privateKeyPath, publicKeyPath string) error {
	if err := integrity.GenerateKeyPair(privateKeyPath, publicKeyPath); err != nil {
		return err
	}

	fmt.Fprintln(output, "Пара ключей успешно создана.")
	return nil
}

// runCollect запускает системный сборщик и печатает результат в формате JSON.
func runCollect(output io.Writer, timeout time.Duration) error {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()

	data, err := system.NewCollector().Collect(ctx)
	if err != nil {
		return err
	}

	encoder := json.NewEncoder(output)
	encoder.SetIndent("", "  ")
	return encoder.Encode(data)
}
