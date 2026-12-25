//go:build unix

package filetx

import (
	"path/filepath"
	"testing"
)

// На Unix SyncDir открывает каталог и вызывает fsync: несуществующий путь
// обязан давать ошибку. На Windows заглушка всегда возвращает nil (NTFS
// не поддерживает fsync каталогов), поэтому этот тест живёт только здесь.
func TestSyncDirErrorsOnMissingDirectory(t *testing.T) {
	if err := SyncDir(filepath.Join(t.TempDir(), "no-such-dir")); err == nil {
		t.Fatal("ожидалась ошибка для несуществующего каталога")
	}
}
