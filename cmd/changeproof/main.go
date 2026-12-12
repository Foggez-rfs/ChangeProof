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
	default:
		fmt.Println("Неизвестная команда:", os.Args[1])
		printUsage()
	}
}

func createKeys() {
	err := integrity.GenerateKeyPair(privateKeyPath, publicKeyPath)
	if err != nil {
		fmt.Println("Ошибка создания ключей:", err)
		os.Exit(1)
	}

	fmt.Println("Пара ключей успешно создана.")
	fmt.Println("Открытый ключ:", publicKeyPath)
	fmt.Println("Закрытый ключ:", privateKeyPath)
	fmt.Println("Сохраните резервную копию закрытого ключа в безопасном месте.")
}

func createSnapshot() {
	foundFiles, err := scanner.ScanFiles(rootDirectory)
	if err != nil {
		fmt.Println("Ошибка поиска файлов:", err)
		os.Exit(1)
	}

	foundDirectories, err := scanner.ScanDirectories(rootDirectory)
	if err != nil {
		fmt.Println("Ошибка поиска директорий:", err)
		os.Exit(1)
	}

	baseline := snapshot.Baseline{
		CreatedAt:   time.Now(),
		RootPath:    rootDirectory,
		Files:       make([]snapshot.FileSnapshot, 0, len(foundFiles)),
		Directories: make([]snapshot.DirectorySnapshot, 0, len(foundDirectories)),
	}

	for _, filePath := range foundFiles {
		fileSnapshot, err := snapshot.CalculateHash(filePath)
		if err != nil {
			fmt.Println("Ошибка создания снимка файла:", err)
			os.Exit(1)
		}

		baseline.Files = append(baseline.Files, fileSnapshot)
		fmt.Println("Файл добавлен:", filePath)
	}

	for _, directoryPath := range foundDirectories {
		baseline.Directories = append(
			baseline.Directories,
			snapshot.DirectorySnapshot{
				DirectoryPath: directoryPath,
			},
		)

		fmt.Println("Директория добавлена:", directoryPath)
	}

	if err := storage.SaveSnapshot(baseline, snapshotPath); err != nil {
		fmt.Println("Ошибка сохранения Baseline:", err)
		os.Exit(1)
	}

	if err := integrity.SignFile(snapshotPath, privateKeyPath, signaturePath); err != nil {
		fmt.Println("Ошибка подписи Baseline:", err)
		os.Exit(1)
	}

	fmt.Println()
	fmt.Println("Baseline успешно создан и подписан.")
	fmt.Println("Файлов:", len(baseline.Files))
	fmt.Println("Директорий:", len(baseline.Directories))
	fmt.Println("Снимок:", snapshotPath)
	fmt.Println("Подпись:", signaturePath)
}

func verifySnapshot() {
	if err := integrity.VerifyFile(snapshotPath, publicKeyPath, signaturePath); err != nil {
		fmt.Println("Проверка подлинности Baseline не пройдена:")
		fmt.Println(err)
		os.Exit(1)
	}

	fmt.Println("Подпись Baseline действительна.")

	baseline, err := storage.LoadSnapshot(snapshotPath)
	if err != nil {
		fmt.Println("Ошибка загрузки Baseline:", err)
		os.Exit(1)
	}

	results := checker.CheckSnapshot(baseline)
	reporter.PrintReport(results)

	for _, result := range results {
		if result.Status != checker.StatusMatched {
			os.Exit(1)
		}
	}
}

func printUsage() {
	fmt.Println("ChangeProof — проверка изменений IT-инфраструктуры")
	fmt.Println()
	fmt.Println("Команды:")
	fmt.Println("  changeproof init-key  — создать пару ключей")
	fmt.Println("  changeproof snapshot  — создать и подписать Baseline")
	fmt.Println("  changeproof verify    — проверить подпись и изменения")
}
