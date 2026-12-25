//go:build windows

package integrity

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// forbiddenAccountChars — символы, недопустимые в имени учётной записи,
// передаваемой icacls: кавычки и управляющие символы могли бы исказить
// разбор аргументов при искажённом окружении.
const forbiddenAccountChars = "\"\x00\x01\x02\x03\x04\x05\x06\x07\x08\x09\x0a\x0b\x0c\x0d\x0e\x0f\x10\x11\x12\x13\x14\x15\x16\x17\x18\x19\x1a\x1b\x1c\x1d\x1e\x1f\x7f"

func securePrivateKey(path string) error {
	info, err := os.Lstat(path)
	if err != nil {
		return fmt.Errorf("не удалось проверить закрытый ключ: %w", err)
	}
	if !info.Mode().IsRegular() {
		return fmt.Errorf("закрытый ключ должен быть обычным файлом")
	}

	systemRoot := strings.TrimSpace(os.Getenv("SystemRoot"))
	username := strings.TrimSpace(os.Getenv("USERNAME"))
	if systemRoot == "" || username == "" {
		return fmt.Errorf("невозможно определить Windows-учетную запись для ACL закрытого ключа (пусты SystemRoot или USERNAME)")
	}
	if strings.ContainsAny(username, forbiddenAccountChars) || strings.ContainsAny(systemRoot, forbiddenAccountChars) {
		return fmt.Errorf("переменные окружения SystemRoot/USERNAME содержат недопустимые символы")
	}

	icacls := filepath.Join(systemRoot, "System32", "icacls.exe")
	if _, err := os.Stat(icacls); err != nil {
		return fmt.Errorf("не удалось найти icacls.exe: %w", err)
	}

	account := username
	if domain := strings.TrimSpace(os.Getenv("USERDOMAIN")); domain != "" {
		if strings.ContainsAny(domain, forbiddenAccountChars) {
			return fmt.Errorf("переменная окружения USERDOMAIN содержит недопустимые символы")
		}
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
