package checker

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"changeproof/internal/snapshot"
)

func TestCheckSnapshot(t *testing.T) {
	testCases := []struct {
		name           string
		expectedStatus CheckStatus
		changeFile     bool
		removeFile     bool
		addFile        bool
	}{
		{
			name:           "Файл не изменился",
			expectedStatus: StatusMatched,
		},
		{
			name:           "Файл изменился",
			expectedStatus: StatusChanged,
			changeFile:     true,
		},
		{
			name:           "Файл удалён",
			expectedStatus: StatusMissing,
			removeFile:     true,
		},
		{
			name:           "Появился новый файл",
			expectedStatus: StatusUnexpected,
			addFile:        true,
		},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			testDirectory := t.TempDir()
			filePath := filepath.Join(testDirectory, "config.txt")

			originalContent := []byte("ssh_port = 22")

			if err := os.WriteFile(filePath, originalContent, 0600); err != nil {
				t.Fatalf("не удалось создать тестовый файл: %v", err)
			}

			oldFile, err := snapshot.CalculateHash(filePath)
			if err != nil {
				t.Fatalf("не удалось создать снимок файла: %v", err)
			}

			baseline := snapshot.Baseline{
				CreatedAt: time.Now(),
				RootPath:  testDirectory,
				Files: []snapshot.FileSnapshot{
					oldFile,
				},
				Directories: []snapshot.DirectorySnapshot{
					{DirectoryPath: testDirectory},
				},
			}

			if testCase.changeFile {
				changedContent := []byte("ssh_port = 2222")

				if err := os.WriteFile(filePath, changedContent, 0600); err != nil {
					t.Fatalf("не удалось изменить файл: %v", err)
				}
			}

			if testCase.removeFile {
				if err := os.Remove(filePath); err != nil {
					t.Fatalf("не удалось удалить файл: %v", err)
				}
			}

			if testCase.addFile {
				newFilePath := filepath.Join(testDirectory, "new.txt")

				if err := os.WriteFile(newFilePath, []byte("new file"), 0600); err != nil {
					t.Fatalf("не удалось создать новый файл: %v", err)
				}
			}

			results := CheckSnapshot(baseline)

			foundExpectedStatus := false

			for _, result := range results {
				if result.Status == testCase.expectedStatus {
					foundExpectedStatus = true
					break
				}
			}

			if !foundExpectedStatus {
				t.Fatalf(
					"ожидался статус %s, получены результаты: %+v",
					testCase.expectedStatus,
					results,
				)
			}
		})
	}
}

func TestCheckSnapshotFindsMissingDirectory(t *testing.T) {
	testDirectory := t.TempDir()
	logsDirectory := filepath.Join(testDirectory, "logs")

	if err := os.Mkdir(logsDirectory, 0755); err != nil {
		t.Fatalf("не удалось создать директорию: %v", err)
	}

	baseline := snapshot.Baseline{
		CreatedAt: time.Now(),
		RootPath:  testDirectory,
		Directories: []snapshot.DirectorySnapshot{
			{DirectoryPath: testDirectory},
			{DirectoryPath: logsDirectory},
		},
	}

	if err := os.Remove(logsDirectory); err != nil {
		t.Fatalf("не удалось удалить директорию: %v", err)
	}

	results := CheckSnapshot(baseline)

	for _, result := range results {
		if result.FilePath == logsDirectory && result.Status == StatusDirectoryMissing {
			return
		}
	}

	t.Fatalf("не обнаружено удаление директории: %+v", results)
}

func TestCheckSnapshotFindsUnexpectedEmptyDirectory(t *testing.T) {
	testDirectory := t.TempDir()
	newDirectory := filepath.Join(testDirectory, "new-folder")

	baseline := snapshot.Baseline{
		CreatedAt: time.Now(),
		RootPath:  testDirectory,
		Directories: []snapshot.DirectorySnapshot{
			{DirectoryPath: testDirectory},
		},
	}

	if err := os.Mkdir(newDirectory, 0755); err != nil {
		t.Fatalf("не удалось создать новую директорию: %v", err)
	}

	results := CheckSnapshot(baseline)

	for _, result := range results {
		if result.FilePath == newDirectory && result.Status == StatusUnexpectedDirectory {
			return
		}
	}

	t.Fatalf("не обнаружена новая директория: %+v", results)
}
