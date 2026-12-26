package session

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func sampleSession(id string, startedAt time.Time) WorkSession {
	return WorkSession{
		ID:        id,
		Server:    "web-01",
		OS:        "linux",
		Status:    StatusInProgress,
		StartedAt: startedAt,
	}
}

func TestStoreSaveAndLoadRoundtrip(t *testing.T) {
	store := NewStore(filepath.Join(t.TempDir(), "sessions"))
	started := time.Date(2026, 12, 26, 10, 0, 0, 0, time.UTC)
	want := sampleSession("20261226-100000-abc123", started)

	if err := store.Save(want); err != nil {
		t.Fatalf("Save не должен ошибаться: %v", err)
	}
	got, err := store.Load("20261226-100000-abc123")
	if err != nil {
		t.Fatalf("Load не должен ошибаться: %v", err)
	}
	if got.ID != want.ID || got.Server != want.Server || got.OS != want.OS ||
		got.Status != want.Status || !got.StartedAt.Equal(started) {
		t.Fatalf("запись изменилась при сохранении: %+v", got)
	}
}

func TestStoreSaveRejectsInvalidSession(t *testing.T) {
	store := NewStore(t.TempDir())

	broken := sampleSession("web-01-fix", time.Now())
	broken.Server = ""
	if err := store.Save(broken); err == nil {
		t.Fatal("ожидалась ошибка для сеанса без сервера")
	}
}

func TestStoreSaveRejectsBadID(t *testing.T) {
	store := NewStore(t.TempDir())

	for _, id := range []string{"", "../escape", "a/b", "..", ".hidden", strings.Repeat("x", 65)} {
		workSession := sampleSession(id, time.Now())
		if err := store.Save(workSession); err == nil {
			t.Fatalf("ожидалась ошибка для идентификатора %q", id)
		}
	}
}

func TestStoreValidateID(t *testing.T) {
	for _, id := range []string{"web-01-fix", "20261226-100000-abc123", "x"} {
		if err := ValidateID(id); err != nil {
			t.Fatalf("идентификатор %q должен проходить: %v", id, err)
		}
	}
	for _, id := range []string{"", "..", "/etc/passwd", "a b", "идентификатор", strings.Repeat("x", 65)} {
		if err := ValidateID(id); err == nil {
			t.Fatalf("идентификатор %q должен отклоняться", id)
		}
	}
}

func TestStoreLoadMissing(t *testing.T) {
	store := NewStore(t.TempDir())

	if _, err := store.Load("no-such-session"); err == nil {
		t.Fatal("ожидалась ошибка для отсутствующего сеанса")
	}
}

func TestStoreLoadRejectsCorruptFile(t *testing.T) {
	directory := t.TempDir()
	store := NewStore(directory)

	if err := os.WriteFile(filepath.Join(directory, "broken.json"), []byte("{{{"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Load("broken"); err == nil {
		t.Fatal("ожидалась ошибка для повреждённого JSON")
	}
}

func TestStoreLoadRejectsUnknownField(t *testing.T) {
	directory := t.TempDir()
	store := NewStore(directory)

	content := `{"id":"extra","server":"web-01","os":"linux","status":"in_progress","started_at":"2026-12-26T10:00:00Z","hacker_field":1}`
	if err := os.WriteFile(filepath.Join(directory, "extra.json"), []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Load("extra"); err == nil {
		t.Fatal("ожидалась ошибка для неизвестного поля JSON")
	}
}

func TestStoreLoadRejectsTrailingData(t *testing.T) {
	directory := t.TempDir()
	store := NewStore(directory)

	content := `{"id":"t","server":"web-01","os":"linux","status":"in_progress","started_at":"2026-12-26T10:00:00Z"}{"id":"t2"}`
	if err := os.WriteFile(filepath.Join(directory, "t.json"), []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Load("t"); err == nil {
		t.Fatal("ожидалась ошибка для данных после JSON-объекта")
	}
}

func TestStoreListSortedNewestFirst(t *testing.T) {
	store := NewStore(t.TempDir())

	base := time.Date(2026, 12, 26, 9, 0, 0, 0, time.UTC)
	for _, offset := range []time.Duration{2 * time.Hour, time.Hour, 30 * time.Minute} {
		if err := store.Save(sampleSession("s"+offset.String(), base.Add(offset))); err != nil {
			t.Fatal(err)
		}
	}

	sessions, err := store.List()
	if err != nil {
		t.Fatalf("List не должен ошибаться: %v", err)
	}
	if len(sessions) != 3 {
		t.Fatalf("ожидались 3 сеанса, получено %d", len(sessions))
	}
	if !sessions[0].StartedAt.After(sessions[1].StartedAt) ||
		!sessions[1].StartedAt.After(sessions[2].StartedAt) {
		t.Fatalf("порядок должен быть «новые сверху»: %v", sessions)
	}
}

func TestStoreListEmptyWhenDirectoryMissing(t *testing.T) {
	store := NewStore(filepath.Join(t.TempDir(), "absent"))

	sessions, err := store.List()
	if err != nil {
		t.Fatalf("отсутствующий каталог — это «нет сеансов», а не ошибка: %v", err)
	}
	if len(sessions) != 0 {
		t.Fatalf("ожидался пустой список, получено %d", len(sessions))
	}
}

func TestStoreFinishTransitionsStatus(t *testing.T) {
	store := NewStore(t.TempDir())
	id := "finish-me"

	finished := time.Date(2026, 12, 26, 18, 0, 0, 0, time.UTC)
	if err := store.Finish(id, finished); err == nil {
		t.Fatal("нельзя завершить несуществующий сеанс")
	}

	if err := store.Save(sampleSession(id, time.Date(2026, 12, 26, 9, 0, 0, 0, time.UTC))); err != nil {
		t.Fatal(err)
	}
	if err := store.Finish(id, finished); err != nil {
		t.Fatalf("Finish не должен ошибаться: %v", err)
	}

	got, err := store.Load(id)
	if err != nil {
		t.Fatal(err)
	}
	if got.Status != StatusFinished || !got.FinishedAt.Equal(finished) {
		t.Fatalf("неожиданное состояние после завершения: %+v", got)
	}

	if err := store.Finish(id, time.Now()); err == nil {
		t.Fatal("повторное завершение должно отклоняться")
	}
}

func TestNewIDFormat(t *testing.T) {
	now := time.Date(2026, 12, 26, 10, 15, 30, 0, time.UTC)
	id := NewID(now)

	if !strings.HasPrefix(id, "20261226-101530-") {
		t.Fatalf("идентификатор должен начинаться с метки времени: %q", id)
	}
	if len(id) != len("20261226-101530-abcdef") {
		t.Fatalf("неожиданная длина идентификатора: %q", id)
	}
	if ValidateID(id) != nil {
		t.Fatalf("собственный идентификатор должен быть валидным: %q", id)
	}
	if NewID(now) == NewID(now) {
		t.Fatal("случайный суффикс должен различать сеансы одной секунды")
	}
}
