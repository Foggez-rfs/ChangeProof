package system

import (
	"context"
	"fmt"
	"os"
	"runtime"
	"strings"
	"time"

	"changeproof/internal/collectors/common"
)

// Collector собирает сведения об операционной системе.
type Collector struct{}

// NewCollector создаёт системный сборщик.
func NewCollector() *Collector {
	return &Collector{}
}

// Name возвращает название сборщика.
func (collector *Collector) Name() string {
	return "system"
}

// Collect получает системную информацию.
func (collector *Collector) Collect(
	ctx context.Context,
) (common.CollectedData, error) {
	if err := ctx.Err(); err != nil {
		return common.CollectedData{}, err
	}

	result := common.CollectedData{
		Category:    "system",
		Status:      common.StatusSuccess,
		Values:      make(map[string]string),
		CollectedAt: time.Now().UTC(),
	}

	hostname, err := os.Hostname()
	if err != nil {
		result.Errors = append(
			result.Errors,
			fmt.Sprintf("Не удалось получить имя компьютера: %v", err),
		)
	} else {
		result.Values["hostname"] = hostname
	}

	result.Values["os"] = runtime.GOOS
	result.Values["architecture"] = runtime.GOARCH

	osVersion, err := getOSVersion(ctx)
	if err != nil {
		result.Errors = append(
			result.Errors,
			fmt.Sprintf("Не удалось определить версию ОС: %v", err),
		)
		if err := ctx.Err(); err != nil {
			return common.CollectedData{}, err
		}
	} else if strings.TrimSpace(osVersion) != "" {
		result.Values["os_version"] = osVersion
	}

	if len(result.Errors) > 0 {
		result.Status = common.StatusPartial
	}

	if len(result.Values) == 0 {
		result.Status = common.StatusFailed
	}

	return result, nil
}
