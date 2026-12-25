package session

import "testing"

func TestWorkSessionValidateAcceptsSupportedOS(t *testing.T) {
	testCases := []string{"linux", "windows"}

	for _, osName := range testCases {
		t.Run(osName, func(t *testing.T) {
			workSession := WorkSession{
				ID:     "session-1",
				Server: "srv-01",
				OS:     osName,
				Status: "in_progress",
			}
			if err := workSession.Validate(); err != nil {
				t.Fatalf("корректный сеанс отклонён: %v", err)
			}
		})
	}
}

func TestWorkSessionValidateRejectsIncompleteSession(t *testing.T) {
	testCases := []struct {
		name string
		edit func(*WorkSession)
	}{
		{
			name: "без ID",
			edit: func(workSession *WorkSession) { workSession.ID = "" },
		},
		{
			name: "ID из пробелов",
			edit: func(workSession *WorkSession) { workSession.ID = "   " },
		},
		{
			name: "без сервера",
			edit: func(workSession *WorkSession) { workSession.Server = "" },
		},
		{
			name: "неподдерживаемая ОС",
			edit: func(workSession *WorkSession) { workSession.OS = "macos" },
		},
		{
			name: "пустая ОС",
			edit: func(workSession *WorkSession) { workSession.OS = "" },
		},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			workSession := WorkSession{
				ID:     "session-1",
				Server: "srv-01",
				OS:     "linux",
			}
			testCase.edit(&workSession)

			if err := workSession.Validate(); err == nil {
				t.Fatalf("ожидалась ошибка валидации для случая %q", testCase.name)
			}
		})
	}
}
