//go:build windows

package system

import (
	"context"
	"fmt"
	"os/exec"
	"strings"
)

// getOSVersion получает версию Windows.
func getOSVersion(ctx context.Context) (string, error) {
	command := exec.CommandContext(ctx, "cmd.exe", "/c", "ver")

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
