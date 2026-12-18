//go:build !windows

package integrity

import (
	"fmt"
	"os"
)

func securePrivateKey(path string) error {
	info, err := os.Lstat(path)
	if err != nil {
		return fmt.Errorf("не удалось проверить закрытый ключ: %w", err)
	}
	if !info.Mode().IsRegular() {
		return fmt.Errorf("закрытый ключ должен быть обычным файлом")
	}
	if err := os.Chmod(path, 0600); err != nil {
		return fmt.Errorf("не удалось ограничить права закрытого ключа: %w", err)
	}

	info, err = os.Stat(path)
	if err != nil {
		return fmt.Errorf("не удалось проверить права закрытого ключа: %w", err)
	}
	if info.Mode().Perm() != 0600 {
		return fmt.Errorf("права закрытого ключа должны быть 0600, получены %o", info.Mode().Perm())
	}
	return nil
}
