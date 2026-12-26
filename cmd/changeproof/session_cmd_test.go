package main

import (
	"bytes"
	"runtime"
	"strings"
	"testing"
	"time"

	"changeproof/internal/session"
)

func seedSession(t *testing.T, directory, id, server string, startedAt time.Time) {
	t.Helper()

	store := session.NewStore(directory)
	workSession := session.WorkSession{
		ID:        id,
		Server:    server,
		OS:        "linux",
		Status:    session.StatusInProgress,
		StartedAt: startedAt,
	}
	if err := store.Save(workSession); err != nil {
		t.Fatalf("подготовка: сохранение сеанса: %v", err)
	}
}

func TestSessionStartCreatesRecord(t *testing.T) {
	directory := t.TempDir()
	var stdout, stderr bytes.Buffer

	code := runSession([]string{"start", "--dir", directory, "--server", "web-01"}, &stdout, &stderr)
	if code != 0 {
		t.Fatalf("start должен пройти: код %d, stderr: %s", code, stderr.String())
	}

	sessions, err := session.NewStore(directory).List()
	if err != nil {
		t.Fatal(err)
	}
	if len(sessions) != 1 {
		t.Fatalf("ожидался один сеанс, найдено %d", len(sessions))
	}
	created := sessions[0]
	if created.Server != "web-01" || created.OS != runtime.GOOS || created.Status != session.StatusInProgress {
		t.Fatalf("неожиданная запись сеанса: %+v", created)
	}
	if !strings.Contains(stdout.String(), created.ID) {
		t.Fatalf("вывод должен называть идентификатор: %s", stdout.String())
	}
}

func TestSessionStartRequiresServer(t *testing.T) {
	var stdout, stderr bytes.Buffer

	code := runSession([]string{"start", "--dir", t.TempDir()}, &stdout, &stderr)
	if code != 2 {
		t.Fatalf("start без --server должен давать код 2, получен %d", code)
	}
	if !strings.Contains(stderr.String(), "--server") {
		t.Fatalf("подсказка должна упоминать --server: %s", stderr.String())
	}
}

func TestSessionStartRejectsUnsupportedOS(t *testing.T) {
	var stdout, stderr bytes.Buffer

	code := runSession([]string{"start", "--dir", t.TempDir(), "--server", "web-01", "--os", "solaris"}, &stdout, &stderr)
	if code != 1 {
		t.Fatalf("start с неизвестной ОС должен давать код 1, получен %d", code)
	}
	if !strings.Contains(stderr.String(), "операционная система") {
		t.Fatalf("текст ошибки должен объяснять проблему: %s", stderr.String())
	}
}

func TestSessionStatusListAndDetail(t *testing.T) {
	directory := t.TempDir()
	base := time.Date(2026, 12, 26, 9, 0, 0, 0, time.UTC)
	seedSession(t, directory, "s-two", "web-02", base)
	seedSession(t, directory, "s-one", "web-01", base.Add(time.Hour))

	var stdout, stderr bytes.Buffer
	if code := runSession([]string{"status", "--dir", directory}, &stdout, &stderr); code != 0 {
		t.Fatalf("список должен пройти: код %d, stderr: %s", code, stderr.String())
	}
	list := stdout.String()
	if !strings.Contains(list, "s-two") || !strings.Contains(list, "s-one") {
		t.Fatalf("список должен называть оба сеанса: %s", list)
	}
	if strings.Index(list, "s-one") > strings.Index(list, "s-two") {
		t.Fatalf("новые сеансы должны идти сверху: %s", list)
	}

	stdout.Reset()
	if code := runSession([]string{"status", "--dir", directory, "s-one"}, &stdout, &stderr); code != 0 {
		t.Fatalf("детали должны пройти: код %d, stderr: %s", code, stderr.String())
	}
	detail := stdout.String()
	for _, want := range []string{"s-one", "web-01", "идёт", "26.12.2026"} {
		if !strings.Contains(detail, want) {
			t.Fatalf("в деталях должно быть %q: %s", want, detail)
		}
	}
}

func TestSessionStatusEmptyList(t *testing.T) {
	var stdout, stderr bytes.Buffer

	code := runSession([]string{"status", "--dir", t.TempDir()}, &stdout, &stderr)
	if code != 0 {
		t.Fatalf("пустой список не ошибка: код %d", code)
	}
	if !strings.Contains(stdout.String(), "Сеансов пока нет") {
		t.Fatalf("пустой список должен объясняться: %s", stdout.String())
	}
}

func TestSessionStatusUnknownID(t *testing.T) {
	var stdout, stderr bytes.Buffer

	code := runSession([]string{"status", "--dir", t.TempDir(), "no-such"}, &stdout, &stderr)
	if code != 1 {
		t.Fatalf("неизвестный идентификатор должен давать код 1, получен %d", code)
	}
}

func TestSessionEndFinishesSession(t *testing.T) {
	directory := t.TempDir()
	seedSession(t, directory, "s-one", "web-01", time.Now())

	var stdout, stderr bytes.Buffer
	if code := runSession([]string{"end", "--dir", directory, "s-one"}, &stdout, &stderr); code != 0 {
		t.Fatalf("end должен пройти: код %d, stderr: %s", code, stderr.String())
	}

	store := session.NewStore(directory)
	got, err := store.Load("s-one")
	if err != nil {
		t.Fatal(err)
	}
	if got.Status != session.StatusFinished || got.FinishedAt.IsZero() {
		t.Fatalf("сеанс должен быть завершён: %+v", got)
	}

	stderr.Reset()
	if code := runSession([]string{"end", "--dir", directory, "s-one"}, &stdout, &stderr); code != 1 {
		t.Fatalf("повторный end должен давать код 1, получен %d", code)
	}
	if !strings.Contains(stderr.String(), "уже завершён") {
		t.Fatalf("повторное завершение должно объясняться: %s", stderr.String())
	}
}

func TestSessionEndRequiresID(t *testing.T) {
	var stdout, stderr bytes.Buffer

	code := runSession([]string{"end", "--dir", t.TempDir()}, &stdout, &stderr)
	if code != 2 {
		t.Fatalf("end без идентификатора должен давать код 2, получен %d", code)
	}
}

func TestSessionRejectsUnknownSubcommand(t *testing.T) {
	var stdout, stderr bytes.Buffer

	code := runSession([]string{"fly", "--dir", t.TempDir()}, &stdout, &stderr)
	if code != 2 {
		t.Fatalf("неизвестная подкоманда должна давать код 2, получен %d", code)
	}
	if !strings.Contains(stderr.String(), "неизвестная подкоманда") {
		t.Fatalf("текст ошибки должен называть проблему: %s", stderr.String())
	}
}

func TestSessionHelpMentionedInUsage(t *testing.T) {
	var stdout bytes.Buffer
	run([]string{"help"}, &stdout, &stdout)

	if !strings.Contains(stdout.String(), "session") {
		t.Fatalf("справка должна упоминать session: %s", stdout.String())
	}
}
