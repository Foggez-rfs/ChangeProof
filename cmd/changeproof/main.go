package main

import (
	"fmt"
	"os"
	"time"

	"changeproof/internal/checker"
	"changeproof/internal/integrity"
	"changeproof/internal/reporter"
	"changeproof/internal/scanner"
	"changeproof/internal/snapshot"
	"changeproof/internal/storage"
	webserver "changeproof/internal/web"
)

const (
	rootDirectory  = "testdata/server"
	snapshotPath   = "testdata/snapshots/baseline.json"
	signaturePath  = "testdata/snapshots/baseline.sig"
	privateKeyPath = "keys/baseline_private.key"
	publicKeyPath  = "keys/baseline_public.key"
)

func main() {
	if len(os.Args) < 2 {
		printUsage()
		return
	}

	switch os.Args[1] {
	case "init-key":
		createKeys()

	case "snapshot":
		createSnapshot()

	case "verify":
		verifySnapshot()

	case "web":
		if err := webserver.Start(); err != nil {
			fmt.Println("Ошибка запуска веб-интерфейса:", err)
			os.Exit(1)
		}

	default:
		fmt.Println("Неизвестная команда:", os.Args[1])
		printUsage()
	}
}

func printUsage() {
	fmt.Println("ChangeProof — система проверки изменений IT-инфраструктуры")
	fmt.Println()
	fmt.Println("Команды:")
	fmt.Println("  changeproof init-key  — создать пару ключей")
	fmt.Println("  changeproof snapshot  — создать и подписать Baseline")
	fmt.Println("  changeproof verify    — проверить подпись и изменения")
	fmt.Println("  changeproof web       — запустить веб-интерфейс")
}

func createKeys() {
	if err := integrity.GenerateKeyPair(privateKeyPath, publicKeyPath); err != nil {
		fmt.Println("Ошибка создания ключей:", err)
		return
	}

	fmt.Println("Пара ключей успешно создана.")
}

func createSnapshot() {
	baseline, err := buildBaseline(rootDirectory)
	if err != nil {
		fmt.Println("Ошибка создания снимка:", err)
		return
	}

	if err := storage.SaveSnapshot(baseline, snapshotPath); err != nil {
		fmt.Println("Ошибка сохранения Baseline:", err)
		return
	}

	if err := integrity.SignFile(snapshotPath, privateKeyPath, signaturePath); err != nil {
		fmt.Println("Ошибка подписания Baseline:", err)
		return
	}

	fmt.Println("Baseline успешно создан и подписан.")
	fmt.Printf("Файлов: %d\n", len(baseline.Files))
	fmt.Printf("Директорий: %d\n", len(baseline.Directories))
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

	return baseline, nil
}

func verifySnapshot() {
	if err := integrity.VerifyFile(snapshotPath, publicKeyPath, signaturePath); err != nil {
		fmt.Println("Проверка подписи не пройдена:", err)
		return
	}

	baseline, err := storage.LoadSnapshot(snapshotPath)
	if err != nil {
		fmt.Println("Ошибка загрузки Baseline:", err)
		return
	}

	results := checker.CheckSnapshot(baseline)

	fmt.Println("Проверка завершена.")
	reporter.PrintReport(results)
}
