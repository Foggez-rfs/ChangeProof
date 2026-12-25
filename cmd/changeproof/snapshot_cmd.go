// Команда snapshot: построение Baseline (scan → hash) и подготовка пары
// «baseline + подпись». Атомарная замена пары — в recovery.go.
package main

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"changeproof/internal/filetx"
	"changeproof/internal/integrity"
	"changeproof/internal/scanner"
	"changeproof/internal/snapshot"
	"changeproof/internal/storage"
)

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

	absoluteRoot, err := filepath.Abs(paths.RootDirectory)
	if err != nil {
		return fmt.Errorf("не удалось нормализовать корневую директорию: %w", err)
	}

	warnArtifactsInsideRoot(output, absoluteRoot, paths)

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

	nextBaseline, err := filetx.ReserveTempPath(baselineDirectory, ".baseline-next-")
	if err != nil {
		return err
	}
	defer os.Remove(nextBaseline)

	nextSignature, err := filetx.ReserveTempPath(signatureDirectory, ".signature-next-")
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

// warnArtifactsInsideRoot предупреждает о размещении артефактов ChangeProof
// внутри сканируемой директории: они попадут в Baseline и будут помечены
// как изменения при каждой проверке.
func warnArtifactsInsideRoot(output io.Writer, rootPath string, paths cliPaths) {
	artifacts := []struct {
		label string
		path  string
	}{
		{"Baseline", paths.SnapshotPath},
		{"Подпись Baseline", paths.SignaturePath},
		{"Закрытый ключ", paths.PrivateKeyPath},
		{"Открытый ключ", paths.PublicKeyPath},
	}
	if paths.PinPath != "" {
		artifacts = append(artifacts, struct {
			label string
			path  string
		}{"Pin-файл", paths.PinPath})
	}

	for _, artifact := range artifacts {
		if artifact.path == "" {
			continue
		}
		absoluteArtifact, err := filepath.Abs(artifact.path)
		if err != nil {
			continue
		}
		if pathInsideRoot(rootPath, absoluteArtifact) {
			fmt.Fprintf(
				output,
				"ПРЕДУПРЕЖДЕНИЕ: %s находится внутри сканируемой директории (%s): он попадёт в Baseline и будет помечен как изменение при проверке.\n",
				artifact.label,
				absoluteArtifact,
			)
		}
	}
}

func pathInsideRoot(rootPath, candidatePath string) bool {
	relative, err := filepath.Rel(rootPath, candidatePath)
	if err != nil {
		return false
	}
	if relative == ".." {
		return false
	}
	if strings.HasPrefix(relative, ".."+string(os.PathSeparator)) {
		return false
	}
	return true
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
