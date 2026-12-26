// Package journal — append-only журнал действий с проверкой целостности.
//
// Записи хранятся построчно (JSONL): одна запись — одна строка. Приложение
// только дописывает строки в конец; существующие никогда не перезаписываются
// и не удаляются. Каждая запись содержит хеш предыдущей, образуя цепочку:
// изменение, удаление или вставка строки ломает сверку. Рядом с JSONL создаётся
// sidecar-файл .head с якорем последней записи: он позволяет обнаружить и
// обрезку хвоста, которую одна хеш-цепочка не видит.
package journal

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"changeproof/internal/filetx"
)

// journalFileLimit ограничивает размер файла журнала при чтении.
const journalFileLimit int64 = 64 << 20 // 64 МиБ

// headFileLimit ограничивает размер sidecar-якоря при чтении.
const headFileLimit int64 = 4 << 10 // 4 КиБ

// Entry — запись журнала. Хеш вычисляется от предыдущего хеша и тела записи,
// поэтому порядок строк значим.
type Entry struct {
	Seq     int64     `json:"seq"`
	Time    time.Time `json:"time"`
	Action  string    `json:"action"`
	Details string    `json:"details,omitempty"`

	Prev string `json:"prev"`
	Hash string `json:"hash"`
}

// EmptyHash — хеш пустой цепочки, начало журнала.
const EmptyHash = "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"

// head — внешний якорь последней записи. Он не заменяет JSONL, а нужен для
// обнаружения обрезки хвоста: без независимого ожидания удалённая последняя
// строка оставила бы целый префикс цепочки.
type head struct {
	Seq  int64  `json:"seq"`
	Hash string `json:"hash"`
}

// hashEntry считает хеш записи: предыдущий хеш плюс тело без полей Prev и Hash.
func hashEntry(prev string, entry Entry) string {
	body, _ := json.Marshal(struct {
		Seq     int64     `json:"seq"`
		Time    time.Time `json:"time"`
		Action  string    `json:"action"`
		Details string    `json:"details,omitempty"`
	}{entry.Seq, entry.Time, entry.Action, entry.Details})

	sum := sha256.Sum256([]byte(prev + "\n" + string(body)))
	return hex.EncodeToString(sum[:])
}

func headPath(path string) string {
	return path + ".head"
}

func readHead(path string) (head, bool, error) {
	data, err := filetx.ReadFileLimited(headPath(path), headFileLimit)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return head{}, false, nil
		}
		return head{}, false, err
	}

	var value head
	if err := json.Unmarshal(data, &value); err != nil {
		return head{}, false, fmt.Errorf("якорь журнала повреждён: %w", err)
	}
	if value.Seq < 0 {
		return head{}, false, fmt.Errorf("якорь журнала содержит отрицательный номер")
	}
	return value, true, nil
}

// Append дописывает запись в конец файла и обновляет якорь хвоста. Номер и
// хеш вычисляются от уже проверенного состояния журнала. Параллельные записи
// в один файл запрещены блокировкой на уровне вызывающей стороны.
func Append(path, action, details string) (Entry, error) {
	entries, err := Verify(path)
	if err != nil {
		return Entry{}, fmt.Errorf("нельзя дописать повреждённый журнал: %w", err)
	}

	entry := Entry{
		Time:    time.Now().UTC(),
		Action:  action,
		Details: details,
	}
	if len(entries) > 0 {
		last := entries[len(entries)-1]
		entry.Seq = last.Seq + 1
		entry.Prev = last.Hash
	} else {
		entry.Seq = 1
		entry.Prev = EmptyHash
	}
	entry.Hash = hashEntry(entry.Prev, entry)

	line, err := json.Marshal(entry)
	if err != nil {
		return Entry{}, fmt.Errorf("запись не сериализуется: %w", err)
	}

	if err := ensureDir(path); err != nil {
		return Entry{}, fmt.Errorf("не удалось создать каталог журнала: %w", err)
	}

	file, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		return Entry{}, fmt.Errorf("не удалось открыть журнал: %w", err)
	}

	if _, err := file.Write(append(line, '\n')); err != nil {
		_ = file.Close()
		return Entry{}, fmt.Errorf("не удалось дописать в журнал: %w", err)
	}
	if err := file.Sync(); err != nil {
		_ = file.Close()
		return Entry{}, fmt.Errorf("не удалось сбросить журнал на диск: %w", err)
	}
	if err := file.Close(); err != nil {
		return Entry{}, fmt.Errorf("не удалось закрыть журнал: %w", err)
	}

	value := head{Seq: entry.Seq, Hash: entry.Hash}
	if err := filetx.WriteJSONAtomic(headPath(path), ".journal-head-*.tmp", value); err != nil {
		return entry, fmt.Errorf("запись добавлена, но якорь не обновлён: %w", err)
	}
	return entry, nil
}

// readAll читает и разбирает все записи журнала.
func readAll(path string) ([]Entry, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > journalFileLimit {
		return nil, fmt.Errorf("журнал %s превышает лимит чтения", path)
	}

	var entries []Entry
	lines := bytes.Split(data, []byte("\n"))
	for lineNumber, raw := range lines {
		if len(bytes.TrimSpace(raw)) == 0 {
			if lineNumber == len(lines)-1 && len(raw) == 0 {
				continue
			}
			return nil, fmt.Errorf("строка %d журнала пуста", lineNumber+1)
		}

		var entry Entry
		if err := json.Unmarshal(raw, &entry); err != nil {
			return nil, fmt.Errorf("строка %d журнала повреждена: %w", lineNumber+1, err)
		}
		canonical, err := json.Marshal(entry)
		if err != nil {
			return nil, fmt.Errorf("строка %d журнала не сериализуется: %w", lineNumber+1, err)
		}
		if !bytes.Equal(bytes.TrimSpace(raw), canonical) {
			return nil, fmt.Errorf("строка %d журнала не в каноническом JSON", lineNumber+1)
		}
		entries = append(entries, entry)
	}
	return entries, nil
}

// Verify проверяет цепочку: последовательные номера, связи хешей и
// пересчитанный хеш каждой записи. Если присутствует якорь, сверяет его с
// фактическим хвостом. Отсутствующий якорь поддерживает старые журналы;
// новые журналы создаются вместе с ним.
func Verify(path string) ([]Entry, error) {
	entries, readErr := readAll(path)
	journalMissing := errors.Is(readErr, os.ErrNotExist)
	if readErr != nil && !journalMissing {
		return nil, readErr
	}

	anchor, hasAnchor, err := readHead(path)
	if err != nil {
		return nil, err
	}
	if journalMissing {
		if hasAnchor {
			return nil, fmt.Errorf("журнал отсутствует, но якорь присутствует")
		}
		return nil, nil
	}

	for i, entry := range entries {
		wantPrev := EmptyHash
		wantSeq := int64(1)
		if i > 0 {
			wantPrev = entries[i-1].Hash
			wantSeq = entries[i-1].Seq + 1
		}

		if entry.Seq != wantSeq {
			return nil, fmt.Errorf("строка %d: ожидался номер %d, в записи %d", i+1, wantSeq, entry.Seq)
		}
		if entry.Prev != wantPrev {
			return nil, fmt.Errorf("строка %d: хеш предыдущей записи не совпадает (цепочка разорвана)", i+1)
		}
		if hashEntry(entry.Prev, entry) != entry.Hash {
			return nil, fmt.Errorf("строка %d: содержимое записи изменено", i+1)
		}
	}

	if hasAnchor {
		wantSeq := int64(0)
		wantHash := EmptyHash
		if len(entries) > 0 {
			last := entries[len(entries)-1]
			wantSeq = last.Seq
			wantHash = last.Hash
		}
		if anchor.Seq != wantSeq || anchor.Hash != wantHash {
			return nil, fmt.Errorf("хвост журнала изменён: якорь ожидает seq %d, фактически seq %d", anchor.Seq, wantSeq)
		}
	}
	return entries, nil
}

// Entries возвращает записи журнала без проверки целостности —
// для отображения. Для сверки используйте Verify.
func Entries(path string) ([]Entry, error) {
	entries, err := readAll(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return []Entry{}, nil
		}
		return nil, err
	}
	if entries == nil {
		entries = []Entry{}
	}
	return entries, nil
}

// Last возвращает последний хеш цепочки (или EmptyHash для пустого журнала).
func Last(path string) (string, error) {
	entries, err := Verify(path)
	if err != nil {
		return "", err
	}
	if len(entries) == 0 {
		return EmptyHash, nil
	}
	return entries[len(entries)-1].Hash, nil
}

// ensureDir создаёт каталог для файла журнала, если его нет.
func ensureDir(path string) error {
	if dir := filepath.Dir(path); dir != "." && dir != "" {
		return os.MkdirAll(dir, 0o700)
	}
	return nil
}
