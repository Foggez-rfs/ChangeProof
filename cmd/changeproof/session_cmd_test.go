package main

import (
	"bytes"
	"os"
	"path/filepath"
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

func writeCaptureFile(t *testing.T, directory, name, content string) string {
	t.Helper()

	path := filepath.Join(directory, name)
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestSessionCaptureSavesBeforeAndAfter(t *testing.T) {
	directory := t.TempDir()
	seedSession(t, directory, "cap-me", "web-01", time.Now())
	first := writeCaptureFile(t, directory, "app.conf", "port=8080\nhost=127.0.0.1\n")
	second := writeCaptureFile(t, directory, "app.conf.v2", "port=9090\nhost=127.0.0.1\n")

	var stdout, stderr bytes.Buffer
	if code := runSession([]string{"capture", "cap-me", "--dir", directory, "--phase", "before", "--file", first}, &stdout, &stderr); code != 0 {
		t.Fatalf("capture before должен пройти: код %d, stderr: %s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "2 настроек") {
		t.Fatalf("вывод должен называть число настроек: %s", stdout.String())
	}

	stdout.Reset()
	if code := runSession([]string{"capture", "cap-me", "--dir", directory, "--phase", "after", "--file", second}, &stdout, &stderr); code != 0 {
		t.Fatalf("capture after должен пройти: код %d, stderr: %s", code, stderr.String())
	}

	store := session.NewStore(directory)
	before, err := store.LoadSnapshot("cap-me", session.PhaseBefore)
	if err != nil {
		t.Fatal(err)
	}
	after, err := store.LoadSnapshot("cap-me", session.PhaseAfter)
	if err != nil {
		t.Fatal(err)
	}
	if before.Values["port"] != "8080" || after.Values["port"] != "9090" {
		t.Fatalf("фазы перепутались: %v / %v", before.Values, after.Values)
	}
}

func TestSessionCaptureMissingSession(t *testing.T) {
	directory := t.TempDir()
	file := writeCaptureFile(t, directory, "app.conf", "port=8080\n")
	var stdout, stderr bytes.Buffer

	code := runSession([]string{"capture", "ghost", "--dir", directory, "--phase", "before", "--file", file}, &stdout, &stderr)
	if code != 1 {
		t.Fatalf("снимок несуществующего сеанса должен давать код 1, получен %d", code)
	}
	if !strings.Contains(stderr.String(), "не найден") {
		t.Fatalf("ошибка должна объяснять проблему: %s", stderr.String())
	}
}

func TestSessionCaptureRequiresPhaseAndFiles(t *testing.T) {
	directory := t.TempDir()
	file := writeCaptureFile(t, directory, "app.conf", "port=8080\n")
	var stdout, stderr bytes.Buffer

	if code := runSession([]string{"capture", "x", "--dir", directory, "--file", file}, &stdout, &stderr); code != 2 {
		t.Fatalf("capture без фазы должен давать код 2, получен %d", code)
	}
	if !strings.Contains(stderr.String(), "--phase") {
		t.Fatalf("подсказка должна упоминать --phase: %s", stderr.String())
	}

	stderr.Reset()
	if code := runSession([]string{"capture", "x", "--dir", directory, "--phase", "before"}, &stdout, &stderr); code != 2 {
		t.Fatalf("capture без файлов должен давать код 2, получен %d", code)
	}
	if !strings.Contains(stderr.String(), "--file") {
		t.Fatalf("подсказка должна упоминать --file: %s", stderr.String())
	}
}

func TestSessionCaptureRejectsBadPhase(t *testing.T) {
	directory := t.TempDir()
	file := writeCaptureFile(t, directory, "app.conf", "port=8080\n")
	var stdout, stderr bytes.Buffer

	code := runSession([]string{"capture", "x", "--dir", directory, "--phase", "midway", "--file", file}, &stdout, &stderr)
	if code != 1 {
		t.Fatalf("неизвестная фаза должна давать код 1, получен %d", code)
	}
}

func TestSessionCaptureRejectsOverwrite(t *testing.T) {
	directory := t.TempDir()
	seedSession(t, directory, "cap-2", "web-01", time.Now())
	file := writeCaptureFile(t, directory, "app.conf", "port=8080\n")
	var stdout, stderr bytes.Buffer

	if code := runSession([]string{"capture", "cap-2", "--dir", directory, "--phase", "before", "--file", file}, &stdout, &stderr); code != 0 {
		t.Fatalf("первый снимок должен пройти: код %d", code)
	}
	if code := runSession([]string{"capture", "cap-2", "--dir", directory, "--phase", "before", "--file", file}, &stdout, &stderr); code != 1 {
		t.Fatalf("повторный снимок должен давать код 1, получен %d", code)
	}
	if !strings.Contains(stderr.String(), "уже снят") {
		t.Fatalf("ошибка должна объяснять повтор: %s", stderr.String())
	}
}

func TestSessionStatusShowsSnapshotSummary(t *testing.T) {
	directory := t.TempDir()
	seedSession(t, directory, "cap-3", "web-01", time.Now())
	file := writeCaptureFile(t, directory, "app.conf", "port=8080\n")
	var stdout, stderr bytes.Buffer

	if code := runSession([]string{"status", "--dir", directory, "cap-3"}, &stdout, &stderr); code != 0 {
		t.Fatalf("status должен пройти: код %d, stderr: %s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "ещё не снят") {
		t.Fatalf("без снимков status должен это говорить: %s", stdout.String())
	}

	if code := runSession([]string{"capture", "cap-3", "--dir", directory, "--phase", "before", "--file", file}, &stdout, &stderr); code != 0 {
		t.Fatalf("capture должен пройти: код %d, stderr: %s", code, stderr.String())
	}

	stdout.Reset()
	if code := runSession([]string{"status", "--dir", directory, "cap-3"}, &stdout, &stderr); code != 0 {
		t.Fatalf("status должен пройти: код %d, stderr: %s", code, stderr.String())
	}
	out := stdout.String()
	if !strings.Contains(out, "1 настроек") || !strings.Contains(out, "«до»") || !strings.Contains(out, "«после»") {
		t.Fatalf("status должен показывать обе фазы: %s", out)
	}
}

func TestSessionEndAndCaptureIDFirstOrder(t *testing.T) {
	directory := t.TempDir()
	seedSession(t, directory, "order-1", "web-01", time.Now())
	file := writeCaptureFile(t, directory, "app.conf", "port=8080\n")
	var stdout, stderr bytes.Buffer

	if code := runSession([]string{"capture", "order-1", "--dir", directory, "--phase", "before", "--file", file}, &stdout, &stderr); code != 0 {
		t.Fatalf("capture: ID до флагов должен работать: код %d, stderr: %s", code, stderr.String())
	}
	if code := runSession([]string{"end", "order-1", "--dir", directory}, &stdout, &stderr); code != 0 {
		t.Fatalf("end: ID до флагов должен работать: код %d, stderr: %s", code, stderr.String())
	}
	got, err := session.NewStore(directory).Load("order-1")
	if err != nil {
		t.Fatal(err)
	}
	if got.Status != session.StatusFinished {
		t.Fatalf("сеанс должен быть завершён: %+v", got)
	}

	stderr.Reset()
	if code := runSession([]string{"end", "order-1", "--dir", directory, "order-1"}, &stdout, &stderr); code != 2 {
		t.Fatalf("двойной идентификатор должен давать код 2, получен %d", code)
	}
	if !strings.Contains(stderr.String(), "дважды") {
		t.Fatalf("ошибка должна называть проблему: %s", stderr.String())
	}
}

func seedSnapshots(t *testing.T, directory, id string, before, expected, after map[string]string) {
	t.Helper()

	seedSession(t, directory, id, "web-01", time.Now())
	store := session.NewStore(directory)
	if err := store.SaveSnapshot(id, session.PhaseBefore, session.Snapshot{Values: before}); err != nil {
		t.Fatalf("before: %v", err)
	}
	if err := store.SaveSnapshot(id, session.PhaseExpected, session.Snapshot{Values: expected}); err != nil {
		t.Fatalf("expected: %v", err)
	}
	if err := store.SaveSnapshot(id, session.PhaseAfter, session.Snapshot{Values: after}); err != nil {
		t.Fatalf("after: %v", err)
	}
}

func TestSessionCompareAllMatched(t *testing.T) {
	directory := t.TempDir()
	seedSnapshots(t, directory, "cmp-1",
		map[string]string{"port": "8080", "host": "127.0.0.1"},
		map[string]string{"port": "9090", "host": "127.0.0.1"},
		map[string]string{"port": "9090", "host": "127.0.0.1"},
	)
	var stdout, stderr bytes.Buffer

	if code := runSession([]string{"compare", "cmp-1", "--dir", directory}, &stdout, &stderr); code != 0 {
		t.Fatalf("совпавший сеанс должен давать код 0, получен %d, stderr: %s", code, stderr.String())
	}
	out := stdout.String()
	if !strings.Contains(out, "MATCHED") || !strings.Contains(out, "9090") {
		t.Fatalf("в выводе должны быть статусы и значения: %s", out)
	}
}

func TestSessionCompareNotApplied(t *testing.T) {
	directory := t.TempDir()
	seedSnapshots(t, directory, "cmp-2",
		map[string]string{"port": "8080"},
		map[string]string{"port": "9090"},
		map[string]string{"port": "8080"},
	)
	var stdout, stderr bytes.Buffer

	code := runSession([]string{"compare", "cmp-2", "--dir", directory}, &stdout, &stderr)
	if code != 4 {
		t.Fatalf("NOT_APPLIED должен давать код 4, получен %d", code)
	}
	if !strings.Contains(stdout.String(), "NOT_APPLIED") {
		t.Fatalf("вывод должен называть статус: %s", stdout.String())
	}
}

func TestSessionCompareUnexpected(t *testing.T) {
	directory := t.TempDir()
	seedSnapshots(t, directory, "cmp-3",
		map[string]string{"port": "8080"},
		map[string]string{"port": "9090"},
		map[string]string{"port": "7070"},
	)
	var stdout, stderr bytes.Buffer

	code := runSession([]string{"compare", "cmp-3", "--dir", directory}, &stdout, &stderr)
	if code != 4 {
		t.Fatalf("UNEXPECTED должен давать код 4, получен %d", code)
	}
	if !strings.Contains(stdout.String(), "UNEXPECTED") {
		t.Fatalf("вывод должен называть статус: %s", stdout.String())
	}
}

func TestSessionCompareMissingSnapshot(t *testing.T) {
	directory := t.TempDir()
	seedSession(t, directory, "cmp-4", "web-01", time.Now())
	var stdout, stderr bytes.Buffer

	code := runSession([]string{"compare", "cmp-4", "--dir", directory}, &stdout, &stderr)
	if code != 1 {
		t.Fatalf("сравнение без снимков должно давать код 1, получен %d", code)
	}
	if !strings.Contains(stderr.String(), "ещё не снят") {
		t.Fatalf("ошибка должна объяснять, чего не хватает: %s", stderr.String())
	}
}

func TestSessionCompareUnknownSession(t *testing.T) {
	var stdout, stderr bytes.Buffer

	code := runSession([]string{"compare", "ghost", "--dir", t.TempDir()}, &stdout, &stderr)
	if code != 1 {
		t.Fatalf("сравнение без сеанса должно давать код 1, получен %d", code)
	}
}

func TestSessionCaptureExpectedPhase(t *testing.T) {
	directory := t.TempDir()
	seedSession(t, directory, "cmp-5", "web-01", time.Now())
	file := writeCaptureFile(t, directory, "plan.conf", "port=9090\n")
	var stdout, stderr bytes.Buffer

	if code := runSession([]string{"capture", "cmp-5", "--dir", directory, "--phase", "expected", "--file", file}, &stdout, &stderr); code != 0 {
		t.Fatalf("capture expected должен пройти: код %d, stderr: %s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "«ожидаемое»") {
		t.Fatalf("вывод должен называть фазу: %s", stdout.String())
	}
}
