package changes

import (
	"fmt"
	"strings"
	"time"
)

// Статусы жизненного цикла заявки.
const (
	StatusDraft    = "draft"
	StatusApproved = "approved"
	StatusApplied  = "applied"
	StatusRejected = "rejected"
)

// ChangeRequest описывает задачу на изменение конфигурации сервера.
type ChangeRequest struct {
	ID               string         `json:"id"`
	Server           string         `json:"server"`
	Description      string         `json:"description"`
	Changes          []ConfigChange `json:"changes"`
	ApprovalRequired bool           `json:"approval_required"`
	Status           string         `json:"status"`
	CreatedAt        time.Time      `json:"created_at"`
	SessionID        string         `json:"session_id,omitempty"`
	ApprovedAt       time.Time      `json:"approved_at,omitempty"`
	RejectedAt       time.Time      `json:"rejected_at,omitempty"`
	RejectedReason   string         `json:"rejected_reason,omitempty"`
	AppliedAt        time.Time      `json:"applied_at,omitempty"`
}

// ConfigChange описывает одно изменение настройки.
type ConfigChange struct {
	Setting      string `json:"setting"`
	CurrentValue string `json:"current_value"`
	DesiredValue string `json:"desired_value"`
}

// Validate проверяет корректность задачи.
func (request ChangeRequest) Validate() error {
	if strings.TrimSpace(request.ID) == "" {
		return fmt.Errorf("не указан ID задачи")
	}

	if strings.TrimSpace(request.Server) == "" {
		return fmt.Errorf("не указан сервер")
	}

	if strings.TrimSpace(request.Description) == "" {
		return fmt.Errorf("не указано описание задачи")
	}

	if len(request.Changes) == 0 {
		return fmt.Errorf("список изменений пуст")
	}

	for index, change := range request.Changes {
		if strings.TrimSpace(change.Setting) == "" {
			return fmt.Errorf("не указано имя настройки в изменении %d", index+1)
		}

		if change.CurrentValue == change.DesiredValue {
			return fmt.Errorf(
				"изменение %d не имеет смысла: значения совпадают",
				index+1,
			)
		}
	}

	switch request.Status {
	case "":
		request.Status = StatusDraft
	case StatusDraft, StatusApproved, StatusApplied, StatusRejected:
	default:
		return fmt.Errorf("неизвестный статус заявки %q", request.Status)
	}

	return nil
}
