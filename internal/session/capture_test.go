package session

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func openSessionForCapture(t *testing.T, store *Store, id string) {
	t.Helper()

	if err := store.Save(WorkSession{
		ID:        id,
		Server:    "web-01",
		OS:        "linux",
		Status:    StatusInProgress,
		StartedAt: time.Now().UTC(),
	}); err != nil {
		t.Fatalf("подготовка: сохранение сеанса: %v", err)
	}
}

func writeSettingsFile(t *testing.T, directory, name, content string) string {
	t.Helper()

	path := filepath.Join(directory, name)
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestParseValuesBasic(t *testing.T) {
	data := []byte("# комментарий\n; тоже комментарий\n\nport = 8080\nhost=127.0.0.1\r\nurl=https://x.y?a=b\n")

	values, err := ParseValues(data)
	if err != nil {
		t.Fatalf("разбор не должен ошибаться: %v", err)
	}
	if len(values) != 3 {
		t.Fatalf("ожидались 3 настройки, получено %d: %v", len(values), values)
	}
	if values["port"] != "8080" || values["host"] != "127.0.0.1" || values["url"] != "https://x.y?a=b" {
		t.Fatalf("неожиданные значения: %v", values)
	}
}

func TestParseValuesRejectsMissingEquals(t *testing.T) {
	if _, err := ParseValues([]byte("port 8080\n")); err == nil {
		t.Fatal("ожидалась ошибка для строки без «=»")
	}
}

func TestParseValuesRejectsEmptyKey(t *testing.T) {
	if _, err := ParseValues([]byte("=8080\n")); err == nil {
		t.Fatal("ожидалась ошибка для пустого имени настройки")
	}
}

func TestParseValuesRejectsSections(t *testing.T) {
	_, err := ParseValues([]byte("[main]\nport=8080\n"))
	if err == nil || !strings.Contains(err.Error(), "не поддерживаются") {
		t.Fatalf("секции должны отклоняться с объяснением, получено: %v", err)
	}
}

func TestParseValuesEmptyFile(t *testing.T) {
	values, err := ParseValues(nil)
	if err != nil {
		t.Fatalf("пустой файл — не ошибка: %v", err)
	}
	if len(values) != 0 {
		t.Fatalf("ожидался пустой набор: %v", values)
	}
}

func TestCaptureValuesRoundtrip(t *testing.T) {
	directory := t.TempDir()
	store := NewStore(directory)
	openSessionForCapture(t, store, "cap-1")

	first := writeSettingsFile(t, directory, "app.conf", "port=8080\nhost=127.0.0.1\n")
	second := writeSettingsFile(t, directory, "db.conf", "db_host=localhost\n")

	if _, err := store.CaptureValues("cap-1", PhaseBefore, []string{first, second}); err != nil {
		t.Fatalf("CaptureValues не должен ошибаться: %v", err)
	}

	snapshot, err := store.LoadSnapshot("cap-1", PhaseBefore)
	if err != nil {
		t.Fatal(err)
	}
	if snapshot.SessionID != "cap-1" {
		t.Fatalf("снимок должен ссылаться на сеанс: %+v", snapshot)
	}
	if len(snapshot.Values) != 3 || snapshot.Values["port"] != "8080" || snapshot.Values["db_host"] != "localhost" {
		t.Fatalf("неожиданные значения снимка: %v", snapshot.Values)
	}
	if snapshot.CreatedAt.IsZero() {
		t.Fatal("время снимка должно заполняться автоматически")
	}
}

func TestCaptureValuesRequiresOpenSession(t *testing.T) {
	store := NewStore(t.TempDir())
	file := writeSettingsFile(t, t.TempDir(), "app.conf", "port=8080\n")

	if _, err := store.CaptureValues("ghost", PhaseBefore, []string{file}); err == nil {
		t.Fatal("снимок для несуществующего сеанса должен отклоняться")
	}

	finished := "done"
	openSessionForCapture(t, store, finished)
	if err := store.Finish(finished, time.Now().UTC()); err != nil {
		t.Fatal(err)
	}
	if _, err := store.CaptureValues(finished, PhaseBefore, []string{file}); err == nil {
		t.Fatal("снимок для завершённого сеанса должен отклоняться")
	}
}

func TestCaptureValuesRejectsOverwrite(t *testing.T) {
	directory := t.TempDir()
	store := NewStore(directory)
	openSessionForCapture(t, store, "cap-1")

	file := writeSettingsFile(t, directory, "app.conf", "port=8080\n")
	if _, err := store.CaptureValues("cap-1", PhaseBefore, []string{file}); err != nil {
		t.Fatal(err)
	}

	altered := writeSettingsFile(t, directory, "app2.conf", "port=9090\n")
	if _, err := store.CaptureValues("cap-1", PhaseBefore, []string{altered}); err == nil {
		t.Fatal("повторный снимок той же фазы должен отклоняться")
	}
	// «до» не должно пострадать
	snapshot, err := store.LoadSnapshot("cap-1", PhaseBefore)
	if err != nil {
		t.Fatal(err)
	}
	if snapshot.Values["port"] != "8080" {
		t.Fatalf("исходный снимок должен сохраниться: %v", snapshot.Values)
	}
}

func TestCaptureValuesBothPhases(t *testing.T) {
	store := NewStore(t.TempDir())
	openSessionForCapture(t, store, "cap-2")

	before := writeSettingsFile(t, t.TempDir(), "a.conf", "port=8080\n")
	after := writeSettingsFile(t, t.TempDir(), "b.conf", "port=9090\n")

	if _, err := store.CaptureValues("cap-2", PhaseBefore, []string{before}); err != nil {
		t.Fatal(err)
	}
	if _, err := store.CaptureValues("cap-2", PhaseAfter, []string{after}); err != nil {
		t.Fatal(err)
	}

	gotBefore, err := store.LoadSnapshot("cap-2", PhaseBefore)
	if err != nil {
		t.Fatal(err)
	}
	gotAfter, err := store.LoadSnapshot("cap-2", PhaseAfter)
	if err != nil {
		t.Fatal(err)
	}
	if gotBefore.Values["port"] != "8080" || gotAfter.Values["port"] != "9090" {
		t.Fatalf("фазы не должны смешиваться: %v / %v", gotBefore.Values, gotAfter.Values)
	}
}

func TestCaptureValuesRejectsDuplicateKeyAcrossFiles(t *testing.T) {
	store := NewStore(t.TempDir())
	openSessionForCapture(t, store, "cap-3")

	first := writeSettingsFile(t, t.TempDir(), "a.conf", "port=8080\n")
	second := writeSettingsFile(t, t.TempDir(), "b.conf", "port=9090\n")

	_, err := store.CaptureValues("cap-3", PhaseBefore, []string{first, second})
	if err == nil || !strings.Contains(err.Error(), "нескольких файлах") {
		t.Fatalf("повтор ключа с разными значениями должен объясняться: %v", err)
	}
}

func TestCaptureValuesRequiresFiles(t *testing.T) {
	store := NewStore(t.TempDir())
	openSessionForCapture(t, store, "cap-4")

	if _, err := store.CaptureValues("cap-4", PhaseBefore, nil); err == nil {
		t.Fatal("снимок без файлов должен отклоняться")
	}
}

func TestCaptureValuesRejectsBadPhase(t *testing.T) {
	store := NewStore(t.TempDir())
	openSessionForCapture(t, store, "cap-5")
	file := writeSettingsFile(t, t.TempDir(), "a.conf", "port=8080\n")

	if _, err := store.CaptureValues("cap-5", "midway", []string{file}); err == nil {
		t.Fatal("неизвестная фаза должна отклоняться")
	}
}

func TestLoadSnapshotMissing(t *testing.T) {
	store := NewStore(t.TempDir())

	if _, err := store.LoadSnapshot("nope", PhaseBefore); err == nil || !strings.Contains(err.Error(), "ещё не снят") {
		t.Fatalf("отсутствующий снимок должен объясняться: %v", err)
	}
}

func TestLoadSnapshotRejectsForeignSessionID(t *testing.T) {
	directory := t.TempDir()
	store := NewStore(directory)

	content := `{"session_id":"other","created_at":"2026-12-26T10:00:00Z","values":{"port":"8080"}}`
	if err := os.WriteFile(filepath.Join(directory, "stolen.before.snapshot"), []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := store.LoadSnapshot("stolen", PhaseBefore); err == nil {
		t.Fatal("снимок чужого сеанса должен отклоняться")
	}
}
