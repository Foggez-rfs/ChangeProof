package system

import (
	"context"
	"runtime"
	"testing"
)

func TestSystemCollector(t *testing.T) {
	collector := NewCollector()

	if collector.Name() != "system" {
		t.Fatalf("неверное имя сборщика: %s", collector.Name())
	}

	result, err := collector.Collect(context.Background())
	if err != nil {
		t.Fatalf("ошибка сбора информации: %v", err)
	}

	if result.Category != "system" {
		t.Errorf("ожидалась категория system, получена %s", result.Category)
	}

	if result.Values["os"] != runtime.GOOS {
		t.Errorf("неверная ОС: %s", result.Values["os"])
	}

	if result.Values["architecture"] != runtime.GOARCH {
		t.Errorf("неверная архитектура: %s", result.Values["architecture"])
	}

	if result.Values["hostname"] == "" {
		t.Error("имя компьютера не получено")
	}

	if result.CollectedAt.IsZero() {
		t.Error("не указано время сбора")
	}

	if result.Status != "SUCCESS" && result.Status != "PARTIAL" {
		t.Errorf("неожиданный статус: %s", result.Status)
	}
}

func TestSystemCollectorContextCanceled(t *testing.T) {
	collector := NewCollector()

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	_, err := collector.Collect(ctx)
	if err == nil {
		t.Error("ожидалась ошибка отменённого контекста")
	}
}
