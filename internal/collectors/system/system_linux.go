//go:build linux

package system

import (
	"bufio"
	"context"
	"fmt"
	"os"
	"strconv"
	"strings"
)

func getOSVersion(ctx context.Context) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}

	file, err := os.Open("/etc/os-release")
	if err != nil {
		return "", fmt.Errorf("не удалось открыть /etc/os-release: %w", err)
	}
	defer file.Close()

	var prettyName string
	var versionID string

	scanner := bufio.NewScanner(file)

	for scanner.Scan() {
		if err := ctx.Err(); err != nil {
			return "", err
		}

		key, value, found := strings.Cut(scanner.Text(), "=")
		if !found {
			continue
		}

		value = strings.TrimSpace(value)

		if len(value) >= 2 {
			if value[0] == '"' && value[len(value)-1] == '"' {
				if decoded, err := strconv.Unquote(value); err == nil {
					value = decoded
				}
			} else if value[0] == '\'' && value[len(value)-1] == '\'' {
				value = value[1 : len(value)-1]
			}
		}

		switch key {
		case "PRETTY_NAME":
			prettyName = value
		case "VERSION_ID":
			versionID = value
		}
	}

	if err := scanner.Err(); err != nil {
		return "", fmt.Errorf("ошибка чтения /etc/os-release: %w", err)
	}

	if prettyName != "" {
		return prettyName, nil
	}

	if versionID != "" {
		return versionID, nil
	}

	return "", fmt.Errorf("версия Linux не найдена")
}
