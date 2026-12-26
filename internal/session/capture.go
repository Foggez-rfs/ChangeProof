package session

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"changeproof/internal/filetx"
)

// Фазы снимка сеанса: состояние до изменений, ожидаемое и после.
const (
	PhaseBefore   = "before"
	PhaseExpected = "expected"
	PhaseAfter    = "after"
)

// captureFileLimit ограничивает размер одного файла настроек,
// captureMaxFiles — число файлов в одном снимке.
const (
	captureFileLimit int64 = 4 << 20 // 4 МиБ
	captureMaxFiles        = 16
)

// validPhase проверяет имя фазы: оно попадает в имя файла.
func validPhase(phase string) bool {
	switch phase {
	case PhaseBefore, PhaseExpected, PhaseAfter:
		return true
	}
	return false
}

// ParseValues разбирает плоский файл «ключ=значение»: одна настройка на
// строку, комментарии # и ; пропускаются. Секции INI не поддерживаются
// сознательно — при встрече возвращается ошибка, чтобы настройки не
// терялись молча.
func ParseValues(data []byte) (map[string]string, error) {
	values := make(map[string]string)

	for lineNumber, raw := range strings.Split(string(data), "\n") {
		line := strings.TrimSpace(strings.TrimSuffix(raw, "\r"))
		if line == "" || strings.HasPrefix(line, "#") || strings.HasPrefix(line, ";") {
			continue
		}
		if strings.HasPrefix(line, "[") && strings.HasSuffix(line, "]") {
			return nil, fmt.Errorf("строка %d: секции [%s] не поддерживаются — переносите настройки плоским списком «ключ=значение»", lineNumber+1, strings.Trim(line, "[]"))
		}

		key, value, found := strings.Cut(line, "=")
		if !found {
			return nil, fmt.Errorf("строка %d: нет знака «=» в строке %q", lineNumber+1, line)
		}

		key = strings.TrimSpace(key)
		value = strings.TrimSpace(value)
		if key == "" {
			return nil, fmt.Errorf("строка %d: пустое имя настройки", lineNumber+1)
		}
		values[key] = value
	}
	return values, nil
}

// SaveSnapshot сохраняет снимок фазы. Сеанс должен быть открыт,
// повторное снятие той же фазы запрещено.
func (store *Store) SaveSnapshot(id, phase string, snapshot Snapshot) error {
	if err := ValidateID(id); err != nil {
		return err
	}
	if !validPhase(phase) {
		return fmt.Errorf("неизвестная фаза снимка %q (допустимо: %s, %s, %s)", phase, PhaseBefore, PhaseExpected, PhaseAfter)
	}

	workSession, err := store.Load(id)
	if err != nil {
		return err
	}
	if workSession.Status == StatusFinished {
		return fmt.Errorf("сеанс %s завершён — снимки не меняются", id)
	}

	path := store.snapshotPath(id, phase)
	if _, err := os.Stat(path); err == nil {
		return fmt.Errorf("снимок %s для сеанса %s уже снят — удалите файл, если он снят по ошибке: %s", phase, id, path)
	} else if !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("не удалось проверить снимок: %w", err)
	}

	snapshot.SessionID = id
	if snapshot.CreatedAt.IsZero() {
		snapshot.CreatedAt = time.Now().UTC()
	}
	if snapshot.Values == nil {
		snapshot.Values = map[string]string{}
	}

	if err := os.MkdirAll(store.directory, 0o700); err != nil {
		return fmt.Errorf("не удалось создать каталог сеансов: %w", err)
	}
	if err := filetx.WriteJSONAtomic(path, filepath.Base(path)+".tmp-*", snapshot); err != nil {
		return fmt.Errorf("не удалось сохранить снимок: %w", err)
	}
	return nil
}

// LoadSnapshot читает снимок фазы.
func (store *Store) LoadSnapshot(id, phase string) (Snapshot, error) {
	if err := ValidateID(id); err != nil {
		return Snapshot{}, err
	}
	if !validPhase(phase) {
		return Snapshot{}, fmt.Errorf("неизвестная фаза снимка %q", phase)
	}

	data, err := filetx.ReadFileLimited(store.snapshotPath(id, phase), sessionFileLimit)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return Snapshot{}, fmt.Errorf("снимок %s для сеанса %s ещё не снят", phase, id)
		}
		return Snapshot{}, fmt.Errorf("не удалось прочитать снимок: %w", err)
	}

	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()

	var snapshot Snapshot
	if err := decoder.Decode(&snapshot); err != nil {
		return Snapshot{}, fmt.Errorf("снимок %s повреждён: %w", phase, err)
	}
	if err := decoder.Decode(&struct{}{}); err != io.EOF {
		return Snapshot{}, fmt.Errorf("снимок %s повреждён: данные после JSON-объекта", phase)
	}
	if snapshot.SessionID != "" && snapshot.SessionID != id {
		return Snapshot{}, fmt.Errorf("снимок %s относится к сеансу %s, а не %s", phase, snapshot.SessionID, id)
	}
	return snapshot, nil
}

// CaptureValues снимает фазу из перечисленных файлов.
// Повтор ключа с разными значениями в разных файлах — ошибка.
func (store *Store) CaptureValues(id, phase string, files []string) (Snapshot, error) {
	if len(files) == 0 {
		return Snapshot{}, fmt.Errorf("укажите хотя бы один файл настроек: --file путь")
	}
	if len(files) > captureMaxFiles {
		return Snapshot{}, fmt.Errorf("слишком много файлов для одного снимка: %d (максимум %d)", len(files), captureMaxFiles)
	}

	values := make(map[string]string)
	for _, file := range files {
		data, err := filetx.ReadFileLimited(file, captureFileLimit)
		if err != nil {
			return Snapshot{}, fmt.Errorf("не удалось прочитать %s: %w", file, err)
		}

		parsed, err := ParseValues(data)
		if err != nil {
			return Snapshot{}, fmt.Errorf("%s: %w", file, err)
		}
		for key, value := range parsed {
			if previous, exists := values[key]; exists && previous != value {
				return Snapshot{}, fmt.Errorf("настройка %s встречается в нескольких файлах с разными значениями (%s и %s)", key, previous, value)
			}
			values[key] = value
		}
	}

	snapshot := Snapshot{Values: values}
	if err := store.SaveSnapshot(id, phase, snapshot); err != nil {
		return Snapshot{}, err
	}
	return store.LoadSnapshot(id, phase)
}

func (store *Store) snapshotPath(id, phase string) string {
	return filepath.Join(store.directory, id+"."+phase+".snapshot")
}
