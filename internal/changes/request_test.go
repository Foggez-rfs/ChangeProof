package changes

import (
	"testing"
)

func TestChangeRequestValidate(t *testing.T) {
	tests := []struct {
		name      string
		request   ChangeRequest
		wantError bool
	}{
		{
			name: "Valid request",
			request: ChangeRequest{
				ID:          "CHG-001",
				Server:      "test-server",
				Description: "Изменение конфигурации SSH",
				Changes: []ConfigChange{
					{
						Setting:      "ssh_port",
						CurrentValue: "22",
						DesiredValue: "2222",
					},
				},
			},
			wantError: false,
		},
		{
			name: "Missing server",
			request: ChangeRequest{
				ID:          "CHG-002",
				Description: "Изменение SSH",
				Changes: []ConfigChange{
					{
						Setting:      "ssh_port",
						CurrentValue: "22",
						DesiredValue: "2222",
					},
				},
			},
			wantError: true,
		},
		{
			name: "Empty changes",
			request: ChangeRequest{
				ID:          "CHG-003",
				Server:      "test-server",
				Description: "Изменение SSH",
			},
			wantError: true,
		},
		{
			name: "Same values",
			request: ChangeRequest{
				ID:          "CHG-004",
				Server:      "test-server",
				Description: "Изменение SSH",
				Changes: []ConfigChange{
					{
						Setting:      "ssh_port",
						CurrentValue: "22",
						DesiredValue: "22",
					},
				},
			},
			wantError: true,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			err := test.request.Validate()

			if (err != nil) != test.wantError {
				t.Fatalf(
					"ожидалась ошибка: %v, получена: %v",
					test.wantError,
					err,
				)
			}
		})
	}
}
