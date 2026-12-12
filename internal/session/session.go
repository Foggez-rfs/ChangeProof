package session

import (
	"fmt"
	"strings"
	"time"
)

// WorkSession описывает сеанс настройки сервера.
type WorkSession struct {
	ID         string    `json:"id"`
	Server     string    `json:"server"`
	OS         string    `json:"os"`
	Status     string    `json:"status"`
	StartedAt  time.Time `json:"started_at"`
	FinishedAt time.Time `json:"finished_at,omitempty"`
}

// Snapshot описывает состояние сервера в определённый момент.
type Snapshot struct {
	SessionID string            `json:"session_id"`
	CreatedAt time.Time         `json:"created_at"`
	Values    map[string]string `json:"values"`
}

// ExpectedState описывает желаемое состояние сервера.
type ExpectedState struct {
	SessionID string            `json:"session_id"`
	Values    map[string]string `json:"values"`
}

// Validate проверяет корректность сеанса.
func (workSession WorkSession) Validate() error {
	if strings.TrimSpace(workSession.ID) == "" {
		return fmt.Errorf("не указан ID сеанса")
	}

	if strings.TrimSpace(workSession.Server) == "" {
		return fmt.Errorf("не указан сервер")
	}

	if workSession.OS != "linux" && workSession.OS != "windows" {
		return fmt.Errorf("неподдерживаемая операционная система")
	}

	return nil
}
