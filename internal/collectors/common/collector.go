package common

import (
	"context"
	"time"
)

const (
	StatusSuccess      = "SUCCESS"
	StatusPartial      = "PARTIAL"
	StatusFailed       = "FAILED"
	StatusInaccessible = "INACCESSIBLE"
)

type Collector interface {
	Name() string
	Collect(ctx context.Context) (CollectedData, error)
}

type CollectedData struct {
	Category    string            `json:"category"`
	Status      string            `json:"status"`
	Values      map[string]string `json:"values"`
	Errors      []string          `json:"errors,omitempty"`
	CollectedAt time.Time         `json:"collected_at"`
}
