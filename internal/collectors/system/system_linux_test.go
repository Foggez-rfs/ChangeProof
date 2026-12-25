//go:build linux

package system

import (
	"context"
	"strings"
	"testing"
)

func TestParseOSReleasePrefersPrettyName(t *testing.T) {
	content := strings.Join([]string{
		`NAME="Ubuntu"`,
		`VERSION_ID="24.04"`,
		`PRETTY_NAME="Ubuntu 24.04 LTS"`,
		`ID=ubuntu`,
		"",
	}, "\n")

	version, err := parseOSRelease(context.Background(), strings.NewReader(content))
	if err != nil {
		t.Fatalf("не удалось разобрать os-release: %v", err)
	}
	if version != "Ubuntu 24.04 LTS" {
		t.Fatalf("неожиданная версия: %s", version)
	}
}

func TestParseOSReleaseUnquotesEscapedValues(t *testing.T) {
	content := strings.Join([]string{
		`PRETTY_NAME="Debian GNU/Linux 12 \"bookworm\""`,
		"",
	}, "\n")

	version, err := parseOSRelease(context.Background(), strings.NewReader(content))
	if err != nil {
		t.Fatalf("не удалось разобрать os-release: %v", err)
	}
	if version != `Debian GNU/Linux 12 "bookworm"` {
		t.Fatalf("неожиданная версия: %s", version)
	}
}

func TestParseOSReleaseFallsBackToVersionID(t *testing.T) {
	content := strings.Join([]string{
		`NAME="Alpine Linux"`,
		`VERSION_ID=3.20.0`,
		`ID=alpine`,
		"",
	}, "\n")

	version, err := parseOSRelease(context.Background(), strings.NewReader(content))
	if err != nil {
		t.Fatalf("не удалось разобрать os-release: %v", err)
	}
	if version != "3.20.0" {
		t.Fatalf("неожиданная версия: %s", version)
	}
}

func TestParseOSReleaseReportsMissingVersion(t *testing.T) {
	content := strings.Join([]string{
		`NAME="Unknown"`,
		`ID=unknown`,
		"",
	}, "\n")

	if _, err := parseOSRelease(context.Background(), strings.NewReader(content)); err == nil {
		t.Fatal("ожидалась ошибка для os-release без версии")
	}
}

func TestParseOSReleaseContextCanceled(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	_, err := parseOSRelease(ctx, strings.NewReader("PRETTY_NAME=X\n"))
	if err == nil {
		t.Fatal("ожидалась ошибка отменённого контекста")
	}
}
