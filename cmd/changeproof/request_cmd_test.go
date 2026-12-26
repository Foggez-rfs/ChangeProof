package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"changeproof/internal/changes"
	"changeproof/internal/journal"
	"changeproof/internal/session"
)

func seedRequest(t *testing.T, directory, id string, status string) {
	t.Helper()

	request := changes.ChangeRequest{
		ID:          id,
		Server:      "web-01",
		Description: "поднять порт",
		Changes: []changes.ConfigChange{
			{Setting: "port", CurrentValue: "8080", DesiredValue: "9090"},
		},
		ApprovalRequired: true,
		Status:           status,
		CreatedAt:        time.Date(2026, 12, 26, 12, 0, 0, 0, time.UTC),
	}
	if err := changes.NewStore(directory).Save(request); err != nil {
		t.Fatalf("подготовка: сохранение заявки: %v", err)
	}
}

func TestRequestCreateAndShow(t *testing.T) {
	requestsDir := t.TempDir()
	var stdout, stderr bytes.Buffer

	code := runRequest([]string{"create", "--dir", requestsDir, "--server", "web-01",
		"--description", "поднять порт", "--change", "port=8080=9090",
		"--change", "host=127.0.0.1=0.0.0.0"}, &stdout, &stderr)
	if code != 0 {
		t.Fatalf("create должен пройти: код %d, stderr: %s", code, stderr.String())
	}

	requests, err := changes.NewStore(requestsDir).List()
	if err != nil || len(requests) != 1 {
		t.Fatalf("ожидалась одна заявка: %v", err)
	}
	created := requests[0]
	if created.Status != changes.StatusDraft || len(created.Changes) != 2 {
		t.Fatalf("неожиданная заявка: %+v", created)
	}
	if !strings.Contains(stdout.String(), created.ID) {
		t.Fatalf("вывод должен называть ID: %s", stdout.String())
	}

	stdout.Reset()
	if code := runRequest([]string{"show", created.ID, "--dir", requestsDir}, &stdout, &stderr); code != 0 {
		t.Fatalf("show должен пройти: код %d, stderr: %s", code, stderr.String())
	}
	detail := stdout.String()
	for _, want := range []string{"web-01", "черновик", "port: 8080 → 9090", "host: 127.0.0.1 → 0.0.0.0"} {
		if !strings.Contains(detail, want) {
			t.Fatalf("в деталях должно быть %q: %s", want, detail)
		}
	}
}

func TestRequestCreateRequiresFields(t *testing.T) {
	var stdout, stderr bytes.Buffer
	base := []string{"--dir", t.TempDir()}

	cases := [][]string{
		append(append([]string{}, base...), "--description", "x", "--change", "a=1=2"),
		append(append([]string{}, base...), "--server", "web-01", "--change", "a=1=2"),
		append(append([]string{}, base...), "--server", "web-01", "--description", "x"),
		append(append([]string{}, base...), "--server", "web-01", "--description", "x", "--change", "a=1"),
		append(append([]string{}, base...), "--server", "web-01", "--description", "x", "--change", "=1=2"),
	}

	for index, argv := range cases {
		stderr.Reset()
		if code := runRequest(append([]string{"create"}, argv...), &stdout, &stderr); code != 2 {
			t.Fatalf("вариант %d должен давать код 2, получен %d", index, code)
		}
	}
}

func TestRequestListEmptyAndFilled(t *testing.T) {
	requestsDir := t.TempDir()
	var stdout, stderr bytes.Buffer

	if code := runRequest([]string{"list", "--dir", requestsDir}, &stdout, &stderr); code != 0 {
		t.Fatalf("пустой список не ошибка: код %d", code)
	}
	if !strings.Contains(stdout.String(), "Заявок пока нет") {
		t.Fatalf("пустой список должен объясняться: %s", stdout.String())
	}

	seedRequest(t, requestsDir, "r-a", changes.StatusDraft)
	seedRequest(t, requestsDir, "r-b", changes.StatusApproved)

	stdout.Reset()
	if code := runRequest([]string{"list", "--dir", requestsDir}, &stdout, &stderr); code != 0 {
		t.Fatalf("список должен пройти: код %d", code)
	}
	out := stdout.String()
	if !strings.Contains(out, "r-a") || !strings.Contains(out, "r-b") ||
		!strings.Contains(out, "одобрена") {
		t.Fatalf("в списке должны быть заявки и статусы: %s", out)
	}
}

func TestRequestApproveApplyPath(t *testing.T) {
	requestsDir := t.TempDir()
	seedRequest(t, requestsDir, "r-1", changes.StatusDraft)
	var stdout, stderr bytes.Buffer

	if code := runRequest([]string{"approve", "r-1", "--dir", requestsDir}, &stdout, &stderr); code != 0 {
		t.Fatalf("approve должен пройти: код %d, stderr: %s", code, stderr.String())
	}
	if code := runRequest([]string{"apply", "r-1", "--dir", requestsDir}, &stdout, &stderr); code != 0 {
		t.Fatalf("apply должен пройти: код %d, stderr: %s", code, stderr.String())
	}
	got, _ := changes.NewStore(requestsDir).Load("r-1")
	if got.Status != changes.StatusApplied {
		t.Fatalf("заявка должна быть исполнена: %+v", got)
	}

	if code := runRequest([]string{"approve", "r-1", "--dir", requestsDir}, &stdout, &stderr); code != 1 {
		t.Fatalf("повторное approve должно дать код 1, получен %d", code)
	}
}

func TestRequestApplyRequiresApproval(t *testing.T) {
	requestsDir := t.TempDir()
	seedRequest(t, requestsDir, "r-1", changes.StatusDraft)
	var stdout, stderr bytes.Buffer

	if code := runRequest([]string{"apply", "r-1", "--dir", requestsDir}, &stdout, &stderr); code != 1 {
		t.Fatalf("apply из draft должен давать код 1, получен %d", code)
	}
	if !strings.Contains(stderr.String(), "не предусмотрен") {
		t.Fatalf("ошибка должна объяснять переход: %s", stderr.String())
	}
}

func TestRequestRejectWithReason(t *testing.T) {
	requestsDir := t.TempDir()
	seedRequest(t, requestsDir, "r-1", changes.StatusDraft)
	var stdout, stderr bytes.Buffer

	if code := runRequest([]string{"reject", "r-1", "--dir", requestsDir}, &stdout, &stderr); code != 2 {
		t.Fatalf("reject без причины должен давать код 2, получен %d", code)
	}
	if code := runRequest([]string{"reject", "r-1", "--dir", requestsDir, "--reason", "дубликат"}, &stdout, &stderr); code != 0 {
		t.Fatalf("reject должен пройти: код %d, stderr: %s", code, stderr.String())
	}
	got, _ := changes.NewStore(requestsDir).Load("r-1")
	if got.Status != changes.StatusRejected || got.RejectedReason != "дубликат" {
		t.Fatalf("неожиданное состояние: %+v", got)
	}
}

func TestRequestLinkValidatesSession(t *testing.T) {
	requestsDir := t.TempDir()
	sessionsDir := t.TempDir()
	seedRequest(t, requestsDir, "r-1", changes.StatusDraft)
	if err := session.NewStore(sessionsDir).Save(session.WorkSession{
		ID:        "20261226-120000-ab12cd",
		Server:    "web-01",
		OS:        "linux",
		Status:    session.StatusInProgress,
		StartedAt: time.Now().UTC(),
	}); err != nil {
		t.Fatal(err)
	}
	var stdout, stderr bytes.Buffer

	if code := runRequest([]string{"link", "r-1", "--dir", requestsDir, "--session", "ghost", "--sessions-dir", sessionsDir}, &stdout, &stderr); code != 1 {
		t.Fatalf("link к несуществующему сеансу должен давать код 1, получен %d", code)
	}
	if code := runRequest([]string{"link", "r-1", "--dir", requestsDir, "--session", "20261226-120000-ab12cd", "--sessions-dir", sessionsDir}, &stdout, &stderr); code != 0 {
		t.Fatalf("link должен пройти: код %d, stderr: %s", code, stderr.String())
	}

	got, _ := changes.NewStore(requestsDir).Load("r-1")
	if got.SessionID != "20261226-120000-ab12cd" {
		t.Fatalf("связь не сохранилась: %+v", got)
	}
	stdout.Reset()
	if code := runRequest([]string{"show", "r-1", "--dir", requestsDir}, &stdout, &stderr); code != 0 {
		t.Fatal("show должен пройти")
	}
	if !strings.Contains(stdout.String(), "20261226-120000-ab12cd") {
		t.Fatalf("show должен показывать сеанс: %s", stdout.String())
	}
}

func TestRequestUnknownIDAndSubcommand(t *testing.T) {
	var stdout, stderr bytes.Buffer

	if code := runRequest([]string{"show", "ghost", "--dir", t.TempDir()}, &stdout, &stderr); code != 1 {
		t.Fatalf("неизвестная заявка должна давать код 1, получен %d", code)
	}
	if code := runRequest([]string{"fly", "--dir", t.TempDir()}, &stdout, &stderr); code != 2 {
		t.Fatalf("неизвестная подкоманда должна давать код 2, получен %d", code)
	}
}

func TestRequestMentionedInUsage(t *testing.T) {
	var stdout bytes.Buffer
	run([]string{"help"}, &stdout, &stdout)

	if !strings.Contains(stdout.String(), "request") {
		t.Fatalf("справка должна упоминать request: %s", stdout.String())
	}
}

func TestJournalCommandLifecycle(t *testing.T) {
	file := filepath.Join(t.TempDir(), "journal.jsonl")
	var stdout, stderr bytes.Buffer

	if code := runJournal([]string{"list", "--file", file}, &stdout, &stderr); code != 0 {
		t.Fatalf("пустой журнал не ошибка: код %d", code)
	}
	if !strings.Contains(stdout.String(), "Журнал пуст") {
		t.Fatalf("пустой журнал должен объясняться: %s", stdout.String())
	}

	if _, err := journal.Append(file, "session.start", "web-01"); err != nil {
		t.Fatal(err)
	}
	if _, err := journal.Append(file, "request.create", "r-1"); err != nil {
		t.Fatal(err)
	}

	stdout.Reset()
	if code := runJournal([]string{"list", "--file", file}, &stdout, &stderr); code != 0 {
		t.Fatalf("список должен пройти: код %d", code)
	}
	out := stdout.String()
	if !strings.Contains(out, "session.start") || !strings.Contains(out, "request.create") || !strings.Contains(out, "Записей: 2") {
		t.Fatalf("в списке должны быть записи: %s", out)
	}

	stdout.Reset()
	if code := runJournal([]string{"verify", "--file", file}, &stdout, &stderr); code != 0 {
		t.Fatalf("verify целого журнала должен пройти: код %d, stderr: %s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "Журнал цел") {
		t.Fatalf("verify должен отчитываться: %s", stdout.String())
	}
}

func TestJournalVerifyDetectsTampering(t *testing.T) {
	file := filepath.Join(t.TempDir(), "journal.jsonl")
	_, _ = journal.Append(file, "a", "")
	_, _ = journal.Append(file, "b", "")

	data, _ := os.ReadFile(file)
	if err := os.WriteFile(file, []byte(strings.Replace(string(data), "b", "hacked", 1)), 0o600); err != nil {
		t.Fatal(err)
	}
	var stdout, stderr bytes.Buffer

	if code := runJournal([]string{"verify", "--file", file}, &stdout, &stderr); code != 4 {
		t.Fatalf("подделанный журнал должен давать код 4, получен %d", code)
	}
	if !strings.Contains(stderr.String(), "повреждён") {
		t.Fatalf("ошибка должна объяснять проблему: %s", stderr.String())
	}
}

func TestSessionAndRequestWriteJournal(t *testing.T) {
	file := filepath.Join(t.TempDir(), "journal.jsonl")
	previous := journalPath
	journalPath = file
	t.Cleanup(func() { journalPath = previous })

	directory := t.TempDir()
	var stdout, stderr bytes.Buffer

	if code := runSession([]string{"start", "--dir", directory, "--server", "web-01"}, &stdout, &stderr); code != 0 {
		t.Fatalf("session start должен пройти: код %d", code)
	}
	if code := runRequest([]string{"create", "--dir", directory, "--server", "db-01",
		"--description", "тест", "--change", "a=1=2"}, &stdout, &stderr); code != 0 {
		t.Fatalf("request create должен пройти: код %d", code)
	}

	entries, err := journal.Verify(file)
	if err != nil {
		t.Fatalf("журнал должен быть целым: %v", err)
	}
	if len(entries) != 2 {
		t.Fatalf("ожидались 2 записи, получено %d", len(entries))
	}
	if entries[0].Action != "session.start" || entries[1].Action != "request.create" {
		t.Fatalf("неожиданные действия: %+v", entries)
	}
	if !strings.Contains(entries[0].Details, "web-01") {
		t.Fatalf("детали должны называть сервер: %q", entries[0].Details)
	}
}
