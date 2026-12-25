// Package filetx содержит примитивы атомарной записи и транзакционных журналов,
// общие для CLI-команд и пакета integrity: временные пути, устойчивые (fsync)
// копии, атомарную замену файлов через rename, резервные копии и чтение с лимитом.
package filetx

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// ReserveTempPath выделяет уникальное имя временного файла в directory.
// Файл создаётся и сразу удаляется — путь остаётся зарезервированным для
// последующей атомарной записи или rename.
func ReserveTempPath(directory, pattern string) (string, error) {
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

// CopyFileDurable копирует файл целиком: chmod, запись, fsync и закрытие.
// Содержимое читается в память целиком — функция предназначена для небольших
// файлов (ключи, подписи, журналы).
func CopyFileDurable(sourcePath, destinationPath string, mode os.FileMode) error {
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

// WriteDurableAtomic атомарно заменяет содержимое path: временный файл в том же
// каталоге, chmod 0600, fsync, затем rename.
func WriteDurableAtomic(path, pattern string, content []byte) error {
	file, err := os.CreateTemp(filepath.Dir(path), pattern)
	if err != nil {
		return err
	}
	tempPath := file.Name()
	defer os.Remove(tempPath)

	if err := file.Chmod(0600); err != nil {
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
	if err := file.Close(); err != nil {
		return err
	}
	if err := os.Rename(tempPath, path); err != nil {
		return err
	}
	// Каталог синхронизируем без возврата ошибки: на экзотических ФС
	// (сетевые шары и т.п.) dir-sync может падать, и это не повод
	// ронять запись, которая уже прошла.
	_ = SyncDir(filepath.Dir(path))
	return nil
}

// WriteJSONAtomic сериализует value в JSON и атомарно записывает его в path.
// Используется для журналов транзакций.
func WriteJSONAtomic(path, pattern string, value any) error {
	content, err := json.Marshal(value)
	if err != nil {
		return err
	}
	return WriteDurableAtomic(path, pattern, content)
}

// WriteCommitMarker атомарно записывает маркер фиксации транзакции.
func WriteCommitMarker(path string) error {
	return WriteDurableAtomic(path, ".commit-marker-*.tmp", []byte("committed\n"))
}

// CreateBackupCopy создаёт резервную копию существующего файла рядом с оригиналом
// (префикс ".<имя>.backup-"). Если файла нет, возвращает existed=false без ошибки.
func CreateBackupCopy(path string) (string, bool, error) {
	if _, err := os.Lstat(path); err != nil {
		if os.IsNotExist(err) {
			return "", false, nil
		}
		return "", false, fmt.Errorf("не удалось проверить существующий файл %s: %w", path, err)
	}

	backupPath, err := ReserveTempPath(filepath.Dir(path), "."+filepath.Base(path)+".backup-")
	if err != nil {
		return "", false, err
	}

	if err := CopyFileDurable(path, backupPath, 0600); err != nil {
		_ = os.Remove(backupPath)
		return "", false, fmt.Errorf("не удалось создать резервную копию %s: %w", path, err)
	}

	return backupPath, true, nil
}

// PathHasTempPrefix проверяет, что tempPath лежит в том же каталоге, что и
// destinationPath, и имеет заданный префикс имени. Используется для проверки
// путей из журналов транзакций перед откатом.
func PathHasTempPrefix(destinationPath, tempPath, prefix string) bool {
	if tempPath == "" || filepath.Dir(filepath.Clean(destinationPath)) != filepath.Dir(filepath.Clean(tempPath)) {
		return false
	}
	return strings.HasPrefix(filepath.Base(tempPath), prefix)
}

// RemoveIfExists удаляет файл, игнорируя отсутствие.
func RemoveIfExists(path string) error {
	if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("не удалось удалить временный файл %s: %w", path, err)
	}
	return nil
}

// ReadFileLimited читает файл целиком и отказывается читать файлы больше maxBytes.
// Защищает от исчерпания памяти повреждённым или подменённым файлом.
func ReadFileLimited(path string, maxBytes int64) ([]byte, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()

	info, err := file.Stat()
	if err != nil {
		return nil, err
	}
	if info.Size() > maxBytes {
		return nil, fmt.Errorf("файл %s больше допустимого размера (%d > %d байт)", path, info.Size(), maxBytes)
	}

	return io.ReadAll(file)
}
