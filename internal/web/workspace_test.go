package web

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"changeproof/internal/changes"
	"changeproof/internal/journal"
	"changeproof/internal/session"
)

func getWorkspaceJSON(t *testing.T, handler http.Handler, path string, target any) {
	t.Helper()
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, path, nil))
	if recorder.Code != http.StatusOK {
		t.Fatalf("GET %s: ожидался HTTP 200, получен %d: %s", path, recorder.Code, recorder.Body.String())
	}
	if err := json.Unmarshal(recorder.Body.Bytes(), target); err != nil {
		t.Fatalf("GET %s: невалидный JSON: %v", path, err)
	}
}

func TestAPIWorkspaceEndpointsReadRealStores(t *testing.T) {
	root := t.TempDir()
	sessionsDir := filepath.Join(root, "sessions")
	requestsDir := filepath.Join(root, "requests")
	journalPath := filepath.Join(root, "journal.jsonl")
	now := time.Date(2026, 12, 26, 12, 0, 0, 0, time.UTC)

	if err := session.NewStore(sessionsDir).Save(session.WorkSession{
		ID: "session-1", Server: "web-01", OS: "linux",
		Status: session.StatusInProgress, StartedAt: now,
	}); err != nil {
		t.Fatalf("не удалось сохранить сеанс: %v", err)
	}
	if err := changes.NewStore(requestsDir).Save(changes.ChangeRequest{
		ID: "request-1", Server: "web-01", Description: "изменить порт",
		Changes: []changes.ConfigChange{{Setting: "port", CurrentValue: "8080", DesiredValue: "9090"}},
		Status:  changes.StatusDraft, CreatedAt: now,
	}); err != nil {
		t.Fatalf("не удалось сохранить заявку: %v", err)
	}
	if _, err := journal.Append(journalPath, "request.create", "request-1"); err != nil {
		t.Fatalf("не удалось записать журнал: %v", err)
	}

	handler, err := NewHandler(Options{
		SessionsDir: sessionsDir,
		RequestsDir: requestsDir,
		JournalPath: journalPath,
	})
	if err != nil {
		t.Fatalf("не удалось создать handler: %v", err)
	}

	var sessions sessionsResponse
	getWorkspaceJSON(t, handler, "/api/sessions", &sessions)
	if sessions.Count != 1 || len(sessions.Sessions) != 1 || sessions.Sessions[0].ID != "session-1" {
		t.Fatalf("неожиданный ответ sessions: %+v", sessions)
	}

	var requests requestsResponse
	getWorkspaceJSON(t, handler, "/api/requests", &requests)
	if requests.Count != 1 || len(requests.Requests) != 1 || requests.Requests[0].ID != "request-1" {
		t.Fatalf("неожиданный ответ requests: %+v", requests)
	}

	var entries journalResponse
	getWorkspaceJSON(t, handler, "/api/journal", &entries)
	if !entries.Valid || entries.Count != 1 || len(entries.Entries) != 1 || entries.Entries[0].Action != "request.create" {
		t.Fatalf("неожиданный ответ journal: %+v", entries)
	}
}

func TestAPIWorkspaceEndpointsAreEmptyWithoutPaths(t *testing.T) {
	handler, err := NewHandler(Options{})
	if err != nil {
		t.Fatalf("не удалось создать handler: %v", err)
	}

	var sessions sessionsResponse
	getWorkspaceJSON(t, handler, "/api/sessions", &sessions)
	if sessions.Count != 0 || sessions.Sessions == nil {
		t.Fatalf("ожидался пустой список сеансов: %+v", sessions)
	}

	var requests requestsResponse
	getWorkspaceJSON(t, handler, "/api/requests", &requests)
	if requests.Count != 0 || requests.Requests == nil {
		t.Fatalf("ожидался пустой список заявок: %+v", requests)
	}

	var entries journalResponse
	getWorkspaceJSON(t, handler, "/api/journal", &entries)
	if !entries.Valid || entries.Count != 0 || entries.Entries == nil {
		t.Fatalf("ожидался пустой целый журнал: %+v", entries)
	}
}

func TestAPIJournalReportsTampering(t *testing.T) {
	journalPath := filepath.Join(t.TempDir(), "journal.jsonl")
	if _, err := journal.Append(journalPath, "session.start", "web-01"); err != nil {
		t.Fatal(err)
	}
	if _, err := journal.Append(journalPath, "request.create", "request-1"); err != nil {
		t.Fatal(err)
	}

	data, err := os.ReadFile(journalPath)
	if err != nil {
		t.Fatal(err)
	}
	changed := strings.Replace(string(data), "request.create", "request.hacked", 1)
	if err := os.WriteFile(journalPath, []byte(changed), 0o600); err != nil {
		t.Fatal(err)
	}

	handler, err := NewHandler(Options{JournalPath: journalPath})
	if err != nil {
		t.Fatal(err)
	}
	var response journalResponse
	getWorkspaceJSON(t, handler, "/api/journal", &response)
	if response.Valid || response.Error == "" || len(response.Entries) != 0 {
		t.Fatalf("повреждение журнала должно быть видно: %+v", response)
	}
}

func TestAPIWorkspaceRejectsWriteMethods(t *testing.T) {
	handler, err := NewHandler(Options{})
	if err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{"/api/sessions", "/api/requests", "/api/journal"} {
		recorder := httptest.NewRecorder()
		handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodPost, path, nil))
		if recorder.Code != http.StatusMethodNotAllowed {
			t.Fatalf("POST %s: ожидался HTTP 405, получен %d", path, recorder.Code)
		}
	}
}

func TestDashboardIncludesWorkspaceModule(t *testing.T) {
	handler, err := NewHandler(Options{})
	if err != nil {
		t.Fatal(err)
	}
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/", nil))
	if recorder.Code != http.StatusOK {
		t.Fatalf("GET /: ожидался HTTP 200, получен %d", recorder.Code)
	}
	body := recorder.Body.String()
	for _, fragment := range []string{
		`src="/static/js/workspace.js"`,
		`id="summary-sessions"`,
		`id="requests-filter"`,
		`id="sessions-filter"`,
		`id="journal-filter"`,
		`id="requests-export"`,
	} {
		if !strings.Contains(body, fragment) {
			t.Errorf("панель не содержит %s", fragment)
		}
	}
}
