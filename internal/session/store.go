package session

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"changeproof/internal/filetx"
)

// Статусы жизненного цикла сеанса.
const (
	// StatusInProgress — сеанс открыт: можно снимать снимки и сравнивать состояния.
	StatusInProgress = "in_progress"
	// StatusFinished — сеанс завершён: запись доступна только для чтения.
	StatusFinished = "finished"
)

// sessionFileLimit ограничивает размер JSON-файла сеанса при чтении.
const sessionFileLimit int64 = 4 << 20 // 4 МиБ

// sessionIDPattern — идентификатор превращается в имя файла, поэтому
// допускаются только безопасные символы. Новый идентификатор создаёт NewID,
// но Store допускает и заранее выбранные читаемые значения («web-01-fix»).
var sessionIDPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,63}$`)

// NewID возвращает уникальный идентификатор вида «20261226-101500-4f2a1b»:
// время старта плюс случайный суффикс, чтобы сеансы за одну секунду не слипались.
func NewID(now time.Time) string {
	random := make([]byte, 3)
	if _, err := rand.Read(random); err != nil {
		// crypto/rand падает только при неисправном источнике энтропии;
		// без случайного суффикса остаётся метка времени — она тоже уникальна
		// в пределах секунды.
		return now.UTC().Format("20060102-150405")
	}
	return now.UTC().Format("20060102-150405") + "-" + hex.EncodeToString(random)
}

// ValidateID проверяет, что идентификатор безопасно использовать в имени файла.
func ValidateID(id string) error {
	if !sessionIDPattern.MatchString(id) {
		return fmt.Errorf("недопустимый идентификатор сеанса %q: буквы, цифры, точка, дефис, подчёркивание; до 64 знаков", id)
	}
	if id == ".." {
		return fmt.Errorf("недопустимый идентификатор сеанса %q", id)
	}
	return nil
}

// Store хранит сеансы по одному JSON-файлу в каталоге.
// Запись идёт через internal/filetx — атомарно, как все артефакты проекта.
type Store struct {
	directory string
}

// NewStore возвращает хранилище для каталога directory.
func NewStore(directory string) *Store {
	return &Store{directory: directory}
}

// Save создаёт или перезаписывает запись сеанса атомарно.
func (store *Store) Save(workSession WorkSession) error {
	if err := workSession.Validate(); err != nil {
		return fmt.Errorf("запись сеанса некорректна: %w", err)
	}
	if err := ValidateID(workSession.ID); err != nil {
		return fmt.Errorf("запись сеанса не сохранена: %w", err)
	}
	if err := os.MkdirAll(store.directory, 0o700); err != nil {
		return fmt.Errorf("не удалось создать каталог сеансов: %w", err)
	}

	path := store.sessionPath(workSession.ID)
	pattern := filepath.Base(path) + ".tmp-*"
	if err := filetx.WriteJSONAtomic(path, pattern, workSession); err != nil {
		return fmt.Errorf("не удалось сохранить сеанс %s: %w", workSession.ID, err)
	}
	return nil
}

// Load читает сеанс по идентификатору. Разбор строгий: неизвестные поля и
// данные после объекта считаются ошибкой — файл сеанса не место для сюрпризов.
func (store *Store) Load(id string) (WorkSession, error) {
	if err := ValidateID(id); err != nil {
		return WorkSession{}, err
	}

	data, err := filetx.ReadFileLimited(store.sessionPath(id), sessionFileLimit)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return WorkSession{}, fmt.Errorf("сеанс %s не найден", id)
		}
		return WorkSession{}, fmt.Errorf("не удалось прочитать сеанс %s: %w", id, err)
	}

	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()

	var workSession WorkSession
	if err := decoder.Decode(&workSession); err != nil {
		return WorkSession{}, fmt.Errorf("сеанс %s повреждён: %w", id, err)
	}
	if err := decoder.Decode(&struct{}{}); err != io.EOF {
		return WorkSession{}, fmt.Errorf("сеанс %s повреждён: данные после JSON-объекта", id)
	}
	return workSession, nil
}

// List возвращает все сеансы каталога, новые сверху. Отсутствующий каталог
// означает «сеансов ещё не было», а неповреждённое имя файла с ошибкой внутри —
// ошибку: молча пропустить испорченный сеанс нельзя.
func (store *Store) List() ([]WorkSession, error) {
	entries, err := os.ReadDir(store.directory)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return []WorkSession{}, nil
		}
		return nil, fmt.Errorf("не удалось прочитать каталог сеансов: %w", err)
	}

	sessions := make([]WorkSession, 0, len(entries))
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".json") {
			continue
		}
		workSession, err := store.Load(strings.TrimSuffix(entry.Name(), ".json"))
		if err != nil {
			return nil, fmt.Errorf("каталог сеансов: %w", err)
		}
		sessions = append(sessions, workSession)
	}

	sort.Slice(sessions, func(i, j int) bool {
		return sessions[i].StartedAt.After(sessions[j].StartedAt)
	})
	return sessions, nil
}

// Finish завершает сеанс: in_progress → finished. Повторное завершение —
// ошибка: время конца сеанса не должно молча переписываться.
func (store *Store) Finish(id string, finishedAt time.Time) error {
	workSession, err := store.Load(id)
	if err != nil {
		return err
	}
	if workSession.Status == StatusFinished {
		return fmt.Errorf("сеанс %s уже завершён", id)
	}

	workSession.Status = StatusFinished
	if finishedAt.IsZero() {
		finishedAt = time.Now().UTC()
	}
	workSession.FinishedAt = finishedAt
	return store.Save(workSession)
}

func (store *Store) sessionPath(id string) string {
	return filepath.Join(store.directory, id+".json")
}
