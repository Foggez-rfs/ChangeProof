//go:build linux

package system

import (
	"bufio"
	"context"
	"fmt"
	"io"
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

	return parseOSRelease(ctx, file)
}

// parseOSRelease извлекает версию ОС из содержимого os-release:
// сначала PRETTY_NAME, затем VERSION_ID. Выделено отдельно для тестируемости.
func parseOSRelease(ctx context.Context, reader io.Reader) (string, error) {
	var prettyName string
	var versionID string

	scanner := bufio.NewScanner(reader)

	for scanner.Scan() {
		if err := ctx.Err(); err != nil {
			return "", err
		}

		key, value, found := strings.Cut(scanner.Text(), "=")
		if !found {
			continue
		}

		key = strings.TrimSpace(key)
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
		return "", fmt.Errorf("ошибка чтения os-release: %w", err)
	}

	if prettyName != "" {
		return prettyName, nil
	}

	if versionID != "" {
		return versionID, nil
	}

	return "", fmt.Errorf("версия Linux не найдена")
}
