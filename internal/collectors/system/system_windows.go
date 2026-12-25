//go:build windows

package system

import (
	"context"
	"fmt"
	"os/exec"
	"strings"
)

// getOSVersion получает версию Windows.
//
// Примечание: идеальный вариант — чтение реестра или системный API, но это
// требует внешней зависимости (golang.org/x/sys/windows), которую проект
// сознательно не подключает. Используется `cmd /D /C ver`: флаг /D отключает
// исполнение AutoRun-скриптов реестра, а CommandContext прерывает зависший
// процесс по таймауту контекста.
func getOSVersion(ctx context.Context) (string, error) {
	command := exec.CommandContext(ctx, "cmd.exe", "/D", "/C", "ver")

	output, err := command.Output()
	if err != nil {
		return "", fmt.Errorf("не удалось получить версию Windows: %w", err)
	}

	version := strings.TrimSpace(string(output))
	if version == "" {
		return "", fmt.Errorf("команда не вернула версию Windows")
	}

	return version, nil
}
