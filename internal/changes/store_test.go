package changes

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func sampleRequest(id string, createdAt time.Time) ChangeRequest {
	return ChangeRequest{
		ID:          id,
		Server:      "web-01",
		Description: "поднять порт",
		Changes: []ConfigChange{
			{Setting: "port", CurrentValue: "8080", DesiredValue: "9090"},
		},
		ApprovalRequired: true,
		Status:           StatusDraft,
		CreatedAt:        createdAt,
	}
}

func TestStoreSaveAndLoadRoundtrip(t *testing.T) {
	store := NewStore(t.TempDir())
	want := sampleRequest("20261226-120000-ab12cd", time.Date(2026, 12, 26, 12, 0, 0, 0, time.UTC))

	if err := store.Save(want); err != nil {
		t.Fatalf("Save: %v", err)
	}
	got, err := store.Load("20261226-120000-ab12cd")
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if got.ID != want.ID || got.Server != want.Server || got.Status != StatusDraft ||
		got.Changes[0].Setting != "port" || got.Changes[0].DesiredValue != "9090" {
		t.Fatalf("запись изменилась: %+v", got)
	}
}

func TestStoreSaveRejectsInvalid(t *testing.T) {
	store := NewStore(t.TempDir())

	broken := sampleRequest("r-1", time.Now())
	broken.Changes = nil
	if err := store.Save(broken); err == nil {
		t.Fatal("ожидалась ошибка для заявки без изменений")
	}

	unknown := sampleRequest("r-2", time.Now())
	unknown.Status = "flying"
	if err := store.Save(unknown); err == nil {
		t.Fatal("ожидалась ошибка для неизвестного статуса")
	}
}

func TestStoreValidateID(t *testing.T) {
	for _, id := range []string{"r-1", "20261226-120000-ab12cd"} {
		if err := ValidateID(id); err != nil {
			t.Fatalf("%q должен проходить: %v", id, err)
		}
	}
	for _, id := range []string{"", "../x", "a/b", strings.Repeat("x", 65)} {
		if err := ValidateID(id); err == nil {
			t.Fatalf("%q должен отклоняться", id)
		}
	}
}

func TestStoreLifecycleHappyPath(t *testing.T) {
	store := NewStore(t.TempDir())
	if err := store.Save(sampleRequest("r-1", time.Now())); err != nil {
		t.Fatal(err)
	}

	approved := time.Date(2026, 12, 26, 13, 0, 0, 0, time.UTC)
	if err := store.Approve("r-1", approved); err != nil {
		t.Fatalf("Approve: %v", err)
	}
	got, _ := store.Load("r-1")
	if got.Status != StatusApproved || !got.ApprovedAt.Equal(approved) {
		t.Fatalf("неожиданное состояние после одобрения: %+v", got)
	}

	applied := time.Date(2026, 12, 26, 14, 0, 0, 0, time.UTC)
	if err := store.Apply("r-1", applied); err != nil {
		t.Fatalf("Apply: %v", err)
	}
	got, _ = store.Load("r-1")
	if got.Status != StatusApplied || !got.AppliedAt.Equal(applied) {
		t.Fatalf("неожиданное состояние после исполнения: %+v", got)
	}
}

func TestStoreTerminalStatesAreFinal(t *testing.T) {
	store := NewStore(t.TempDir())
	if err := store.Save(sampleRequest("r-1", time.Now())); err != nil {
		t.Fatal(err)
	}
	if err := store.Reject("r-1", time.Now(), "неактуально"); err != nil {
		t.Fatalf("Reject: %v", err)
	}

	if err := store.Approve("r-1", time.Now()); err == nil {
		t.Fatal("отклонённая заявка не должна одобряться")
	}
	if err := store.Apply("r-1", time.Now()); err == nil {
		t.Fatal("отклонённая заявка не должна исполняться")
	}

	if err := store.Save(sampleRequest("r-2", time.Now())); err != nil {
		t.Fatal(err)
	}
	if err := store.Apply("r-2", time.Now()); err == nil {
		t.Fatal("исполнение без одобрения должно отклоняться")
	}
	if err := store.Approve("r-2", time.Now()); err != nil {
		t.Fatal(err)
	}
	if err := store.Apply("r-2", time.Now()); err != nil {
		t.Fatal(err)
	}
	if err := store.Reject("r-2", time.Now(), "поздно"); err == nil {
		t.Fatal("исполненная заявка не должна отклоняться")
	}
}

func TestStoreRejectRequiresReason(t *testing.T) {
	store := NewStore(t.TempDir())
	if err := store.Save(sampleRequest("r-1", time.Now())); err != nil {
		t.Fatal(err)
	}

	if err := store.Reject("r-1", time.Now(), "   "); err == nil {
		t.Fatal("пустая причина должна отклоняться")
	}
	got, _ := store.Load("r-1")
	if got.Status != StatusDraft {
		t.Fatalf("без причины заявка должна остаться в draft: %+v", got)
	}

	if err := store.Reject("r-1", time.Now(), "дубликат"); err != nil {
		t.Fatalf("Reject с причиной: %v", err)
	}
	got, _ = store.Load("r-1")
	if got.Status != StatusRejected || got.RejectedReason != "дубликат" || got.RejectedAt.IsZero() {
		t.Fatalf("неожиданное состояние после отклонения: %+v", got)
	}
}

func TestStoreSetSession(t *testing.T) {
	store := NewStore(t.TempDir())
	if err := store.Save(sampleRequest("r-1", time.Now())); err != nil {
		t.Fatal(err)
	}

	if err := store.SetSession("r-1", ""); err == nil {
		t.Fatal("пустой сеанс должен отклоняться")
	}
	if err := store.SetSession("r-1", "20261226-120000-ab12cd"); err != nil {
		t.Fatalf("SetSession: %v", err)
	}
	got, _ := store.Load("r-1")
	if got.SessionID != "20261226-120000-ab12cd" {
		t.Fatalf("связь не сохранилась: %+v", got)
	}

	if err := store.Reject("r-1", time.Now(), "неактуально"); err != nil {
		t.Fatal(err)
	}
	if err := store.SetSession("r-1", "other"); err == nil {
		t.Fatal("закрытая заявка не должна менять связь")
	}
}

func TestStoreLoadMissing(t *testing.T) {
	if _, err := NewStore(t.TempDir()).Load("no-such"); err == nil {
		t.Fatal("ожидалась ошибка для отсутствующей заявки")
	}
}

func TestStoreLoadRejectsCorruptFile(t *testing.T) {
	directory := t.TempDir()
	if err := os.WriteFile(filepath.Join(directory, "bad.json"), []byte("{{"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := NewStore(directory).Load("bad"); err == nil {
		t.Fatal("ожидалась ошибка для повреждённого JSON")
	}
}

func TestStoreListSortedNewestFirst(t *testing.T) {
	store := NewStore(t.TempDir())
	base := time.Date(2026, 12, 26, 9, 0, 0, 0, time.UTC)
	for _, offset := range []time.Duration{time.Hour, 2 * time.Hour, 30 * time.Minute} {
		if err := store.Save(sampleRequest("r"+offset.String(), base.Add(offset))); err != nil {
			t.Fatal(err)
		}
	}

	requests, err := store.List()
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(requests) != 3 {
		t.Fatalf("ожидались 3 заявки, получено %d", len(requests))
	}
	if !requests[0].CreatedAt.After(requests[1].CreatedAt) {
		t.Fatalf("порядок должен быть «новые сверху»")
	}
}

func TestStoreListEmptyWhenDirectoryMissing(t *testing.T) {
	requests, err := NewStore(filepath.Join(t.TempDir(), "absent")).List()
	if err != nil {
		t.Fatalf("отсутствующий каталог — не ошибка: %v", err)
	}
	if len(requests) != 0 {
		t.Fatalf("ожидался пустой список: %v", requests)
	}
}

func TestNewIDFormat(t *testing.T) {
	now := time.Date(2026, 12, 26, 12, 0, 0, 0, time.UTC)
	id := NewID(now)

	if !strings.HasPrefix(id, "20261226-120000-") || len(id) != len("20261226-120000-abcdef") {
		t.Fatalf("неожиданный идентификатор: %q", id)
	}
	if ValidateID(id) != nil {
		t.Fatalf("собственный идентификатор должен быть валидным: %q", id)
	}
	if NewID(now) == NewID(now) {
		t.Fatal("случайный суффикс должен различать заявки одной секунды")
	}
}
