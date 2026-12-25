// Команда verify: проверка доверия к ключу (pin/fingerprint), подписи Baseline
// и состояния контролируемой области; коды выхода управляются флагом --fail-on.
package main

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"changeproof/internal/checker"
	"changeproof/internal/integrity"
	"changeproof/internal/reporter"
	"changeproof/internal/storage"
)

// exitCodeDeviations — код выхода verify при обнаружении отклонений.
// 0 — отклонений нет, 1 — ошибка выполнения, 2 — ошибка параметров.
const exitCodeDeviations = 3

const defaultFailOn = "changed,missing,unexpected,unexpected-directory,unexpected-symlink,symlink-changed,directory-missing"

var failOnTokens = map[string]checker.CheckStatus{
	"changed":              checker.StatusChanged,
	"missing":              checker.StatusMissing,
	"unexpected":           checker.StatusUnexpected,
	"unexpected-directory": checker.StatusUnexpectedDirectory,
	"directory-missing":    checker.StatusDirectoryMissing,
	"unexpected-symlink":   checker.StatusUnexpectedSymlink,
	"symlink-changed":      checker.StatusSymlinkChanged,
	"inconclusive":         checker.StatusInconclusive,
}

// parseFailOnSet разбирает значение флага --fail-on в множество статусов.
func parseFailOnSet(value string) (map[checker.CheckStatus]bool, error) {
	result := make(map[checker.CheckStatus]bool)

	for _, token := range strings.Split(value, ",") {
		token = strings.ToLower(strings.TrimSpace(token))
		if token == "" {
			continue
		}
		switch token {
		case "all":
			for _, status := range failOnTokens {
				result[status] = true
			}
		case "none":
			result = make(map[checker.CheckStatus]bool)
		default:
			status, ok := failOnTokens[token]
			if !ok {
				return nil, fmt.Errorf("неизвестный статус в --fail-on: %s (доступны: %s, all, none)", token, defaultFailOn)
			}
			result[status] = true
		}
	}

	return result, nil
}

// exitCodeForResults возвращает код выхода 3, если хотя бы один результат
// попадает в набор --fail-on.
func exitCodeForResults(results []checker.CheckResult, failOn map[checker.CheckStatus]bool) int {
	for _, result := range results {
		if failOn[result.Status] {
			return exitCodeDeviations
		}
	}
	return 0
}

func verifySnapshot(output io.Writer, paths cliPaths) (int, error) {
	var err error
	paths.SnapshotPath, err = filepath.Abs(paths.SnapshotPath)
	if err != nil {
		return 0, fmt.Errorf("не удалось нормализовать путь Baseline: %w", err)
	}
	paths.SignaturePath, err = filepath.Abs(paths.SignaturePath)
	if err != nil {
		return 0, fmt.Errorf("не удалось нормализовать путь подписи: %w", err)
	}

	// Сначала проверяется доверенный якорь: до подтверждения доверия к
	// открытому ключу локальные файлы не изменяются (восстановление
	// транзакции откладывается до проверки доверия).
	if paths.TrustedFingerprint != "" {
		if err := integrity.VerifyPublicKeyFingerprint(paths.PublicKeyPath, paths.TrustedFingerprint); err != nil {
			return 0, fmt.Errorf("отказ проверки закрепленного ключа: %w", err)
		}
	} else if paths.PinPath != "" {
		if err := integrity.VerifyPublicKeyPin(paths.PublicKeyPath, paths.PinPath); err != nil {
			return 0, fmt.Errorf("отказ проверки закрепленного ключа: %w", err)
		}
	} else {
		return 0, fmt.Errorf(
			"для проверки требуется --trusted-key-sha256 или отдельно защищенный --pin-file; " +
				"если pin потерялся — пересоздайте его для существующей пары: changeproof init-key --pin-only")
	}

	if err := recoverSnapshotPair(paths.SnapshotPath, paths.SignaturePath); err != nil {
		return 0, fmt.Errorf("не удалось восстановить транзакцию Baseline: %w", err)
	}

	if err := integrity.VerifyFile(paths.SnapshotPath, paths.PublicKeyPath, paths.SignaturePath); err != nil {
		return 0, fmt.Errorf("проверка подписи не пройдена: %w", err)
	}

	baseline, err := storage.LoadSnapshot(paths.SnapshotPath)
	if err != nil {
		return 0, fmt.Errorf("ошибка загрузки Baseline: %w", err)
	}

	results := checker.CheckSnapshot(baseline)

	fmt.Fprintln(output, "Проверка завершена.")
	reporter.PrintReportTo(output, results)

	if paths.ReportPath != "" {
		if err := writeJSONReport(paths.ReportPath, results); err != nil {
			return 0, err
		}
		fmt.Fprintf(output, "JSON-отчет: %s\n", paths.ReportPath)
	}

	failOn, err := parseFailOnSet(paths.FailOn)
	if err != nil {
		return 0, err
	}

	code := exitCodeForResults(results, failOn)
	if code != 0 {
		fmt.Fprintf(output, "Итог: обнаружены отклонения от Baseline (код выхода %d).\n", code)
	} else {
		fmt.Fprintln(output, "Итог: отклонений нет.")
	}
	return code, nil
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
