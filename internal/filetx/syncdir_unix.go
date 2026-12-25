//go:build !windows

package filetx

import (
	"fmt"
	"os"
)

// SyncDir сбрасывает метаданные каталога на диск. Без этого rename может
// «потеряться» при сбое питания: файл записан, но ссылка на него — нет.
func SyncDir(directory string) error {
	dir, err := os.Open(directory)
	if err != nil {
		return fmt.Errorf("не удалось открыть каталог %s: %w", directory, err)
	}
	defer dir.Close()

	if err := dir.Sync(); err != nil {
		return fmt.Errorf("не удалось синхронизировать каталог %s: %w", directory, err)
	}
	return nil
}
