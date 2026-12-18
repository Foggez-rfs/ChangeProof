//go:build windows

package integrity

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
)

func securePrivateKey(path string) error {
	info, err := os.Lstat(path)
	if err != nil {
		return fmt.Errorf("не удалось проверить закрытый ключ: %w", err)
	}
	if !info.Mode().IsRegular() {
		return fmt.Errorf("закрытый ключ должен быть обычным файлом")
	}

	systemRoot := os.Getenv("SystemRoot")
	username := os.Getenv("USERNAME")
	if systemRoot == "" || username == "" {
		return fmt.Errorf("невозможно определить Windows-учетную запись для ACL закрытого ключа")
	}

	icacls := filepath.Join(systemRoot, "System32", "icacls.exe")
	account := username
	if domain := os.Getenv("USERDOMAIN"); domain != "" {
		account = domain + `\` + username
	}

	command := exec.Command(
		icacls,
		path,
		"/inheritance:r",
		"/remove:g",
		"*S-1-1-0",
		"*S-1-5-11",
		"*S-1-5-32-545",
		"/grant:r",
		account+":F",
	)
	output, err := command.CombinedOutput()
	if err != nil {
		return fmt.Errorf("не удалось ограничить Windows ACL закрытого ключа: %w: %s", err, output)
	}
	return nil
}
