package journal

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestAppendAndVerifyRoundtrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "logs", "journal.jsonl")

	first, err := Append(path, "session.start", "web-01")
	if err != nil {
		t.Fatalf("первая запись: %v", err)
	}
	if first.Seq != 1 || first.Prev != EmptyHash {
		t.Fatalf("первая запись должна начинать цепочку: %+v", first)
	}

	second, err := Append(path, "request.approve", "r-1")
	if err != nil {
		t.Fatalf("вторая запись: %v", err)
	}
	if second.Seq != 2 || second.Prev != first.Hash {
		t.Fatalf("вторая запись должна цепляться за первую: %+v", second)
	}

	entries, err := Verify(path)
	if err != nil {
		t.Fatalf("целостный журнал не должен давать ошибку: %v", err)
	}
	if len(entries) != 2 || entries[1].Action != "request.approve" {
		t.Fatalf("неожиданное содержимое: %+v", entries)
	}
}

func TestVerifyDetectsEditedLine(t *testing.T) {
	path := filepath.Join(t.TempDir(), "journal.jsonl")
	_, _ = Append(path, "session.start", "web-01")
	_, _ = Append(path, "request.approve", "r-1")

	data, _ := os.ReadFile(path)
	tampered := strings.Replace(string(data), "request.approve", "request.hacked", 1)
	if tampered == string(data) {
		t.Fatal("подготовка: замена не сработала")
	}
	if err := os.WriteFile(path, []byte(tampered), 0o600); err != nil {
		t.Fatal(err)
	}

	if _, err := Verify(path); err == nil {
		t.Fatal("правка строки должна обнаруживаться")
	}
}

func TestVerifyDetectsDeletedLine(t *testing.T) {
	path := filepath.Join(t.TempDir(), "journal.jsonl")
	_, _ = Append(path, "session.start", "web-01")
	_, _ = Append(path, "request.approve", "r-1")
	_, _ = Append(path, "session.end", "web-01")

	data, _ := os.ReadFile(path)
	lines := strings.Split(strings.TrimSpace(string(data)), "\n")
	deleted := append(lines[:1], lines[2:]...) // убираем вторую строку
	if err := os.WriteFile(path, []byte(strings.Join(deleted, "\n")+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	if _, err := Verify(path); err == nil {
		t.Fatal("удаление строки должно обнаруживаться")
	}
}

func TestVerifyDetectsDeletedLastLine(t *testing.T) {
	path := filepath.Join(t.TempDir(), "journal.jsonl")
	_, _ = Append(path, "session.start", "web-01")
	_, _ = Append(path, "session.end", "web-01")

	data, _ := os.ReadFile(path)
	lines := strings.Split(strings.TrimSpace(string(data)), "\n")
	if err := os.WriteFile(path, []byte(lines[0]+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	if _, err := Verify(path); err == nil || !strings.Contains(err.Error(), "хвост") {
		t.Fatalf("удаление последней строки должно обнаруживаться через якорь: %v", err)
	}
}

func TestVerifyDetectsDeletedAllLines(t *testing.T) {
	path := filepath.Join(t.TempDir(), "journal.jsonl")
	_, _ = Append(path, "session.start", "web-01")

	if err := os.WriteFile(path, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Verify(path); err == nil {
		t.Fatal("удаление всех записей должно обнаруживаться через якорь")
	}
}

func TestVerifyDetectsMissingJournalWithAnchor(t *testing.T) {
	path := filepath.Join(t.TempDir(), "journal.jsonl")
	_, _ = Append(path, "session.start", "web-01")
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if _, err := Verify(path); err == nil {
		t.Fatal("отсутствие журнала при наличии якоря должно обнаруживаться")
	}
}

func TestVerifyLegacyJournalWithoutAnchor(t *testing.T) {
	path := filepath.Join(t.TempDir(), "journal.jsonl")
	_, _ = Append(path, "session.start", "web-01")
	if err := os.Remove(headPath(path)); err != nil {
		t.Fatal(err)
	}
	if _, err := Verify(path); err != nil {
		t.Fatalf("старый журнал без якоря должен оставаться читаемым: %v", err)
	}
}

func TestVerifyRejectsUnknownField(t *testing.T) {
	path := filepath.Join(t.TempDir(), "journal.jsonl")
	_, _ = Append(path, "session.start", "web-01")

	data, _ := os.ReadFile(path)
	changed := strings.Replace(string(data), `"action":"session.start"`, `"action":"session.start","extra":true`, 1)
	if changed == string(data) {
		t.Fatal("подготовка: замена не сработала")
	}
	if err := os.WriteFile(path, []byte(changed), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Verify(path); err == nil {
		t.Fatal("неизвестное поле должно обнаруживаться")
	}
}

func TestVerifyRejectsBlankLine(t *testing.T) {
	path := filepath.Join(t.TempDir(), "journal.jsonl")
	_, _ = Append(path, "session.start", "web-01")

	data, _ := os.ReadFile(path)
	changed := string(data) + "\n"
	if err := os.WriteFile(path, []byte(changed), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Verify(path); err == nil {
		t.Fatal("пустая строка должна обнаруживаться")
	}
}

func TestVerifyDetectsInsertedLine(t *testing.T) {
	path := filepath.Join(t.TempDir(), "journal.jsonl")
	_, _ = Append(path, "session.start", "web-01")
	_, _ = Append(path, "session.end", "web-01")

	data, _ := os.ReadFile(path)
	lines := strings.Split(strings.TrimSpace(string(data)), "\n")
	forged := `{"seq":2,"time":"2026-12-26T12:00:00Z","action":"request.approve","prev":"` + EmptyHash + `","hash":"0000"}`
	inserted := append([]string{lines[0], forged}, lines[1:]...)
	if err := os.WriteFile(path, []byte(strings.Join(inserted, "\n")+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	if _, err := Verify(path); err == nil {
		t.Fatal("вставленная строка должна обнаруживаться")
	}
}

func TestVerifyDetectsCorruptJSON(t *testing.T) {
	path := filepath.Join(t.TempDir(), "journal.jsonl")
	_, _ = Append(path, "session.start", "web-01")

	if err := os.WriteFile(path, []byte("{broken\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Verify(path); err == nil || !strings.Contains(err.Error(), "повреждена") {
		t.Fatalf("битый JSON должен обнаруживаться: %v", err)
	}
}

func TestVerifyEmptyAndMissing(t *testing.T) {
	empty := filepath.Join(t.TempDir(), "journal.jsonl")
	file, err := os.Create(empty)
	if err != nil {
		t.Fatal(err)
	}
	// Дескриптор закрываем сразу: открытый файл блокирует удаление
	// каталога t.TempDir() на Windows.
	file.Close()
	entries, err := Verify(empty)
	if err != nil || len(entries) != 0 {
		t.Fatalf("пустой журнал — не ошибка: %v %v", entries, err)
	}

	entries, err = Verify(filepath.Join(t.TempDir(), "absent.jsonl"))
	if err != nil || len(entries) != 0 {
		t.Fatalf("отсутствующий журнал — не ошибка: %v %v", entries, err)
	}
}

func TestAppendChainGrowsAcrossRuns(t *testing.T) {
	path := filepath.Join(t.TempDir(), "journal.jsonl")

	last, err := Append(path, "a", "")
	if err != nil {
		t.Fatal(err)
	}
	for i := 2; i <= 5; i++ {
		last, err = Append(path, "a", "")
		if err != nil {
			t.Fatal(err)
		}
		if int(last.Seq) != i {
			t.Fatalf("номер должен расти: ожидался %d, получен %d", i, last.Seq)
		}
	}

	entries, err := Verify(path)
	if err != nil || len(entries) != 5 {
		t.Fatalf("ожидались 5 целых записей: %v %v", entries, err)
	}
}

func TestLast(t *testing.T) {
	path := filepath.Join(t.TempDir(), "journal.jsonl")

	hash, err := Last(path)
	if err != nil || hash != EmptyHash {
		t.Fatalf("пустой журнал должен давать EmptyHash: %q %v", hash, err)
	}

	_, _ = Append(path, "a", "")
	_, _ = Append(path, "b", "")
	hash, err = Last(path)
	if err != nil || hash == EmptyHash {
		t.Fatalf("ожидался хеш последней записи: %q %v", hash, err)
	}
}

func TestEntriesWithoutVerify(t *testing.T) {
	path := filepath.Join(t.TempDir(), "journal.jsonl")
	_, _ = Append(path, "a", "детали")

	entries, err := Entries(path)
	if err != nil || len(entries) != 1 || entries[0].Details != "детали" {
		t.Fatalf("неожиданные записи: %+v %v", entries, err)
	}
}
