package changes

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

// requestFileLimit ограничивает размер JSON-файла заявки при чтении.
const requestFileLimit int64 = 1 << 20 // 1 МиБ

// requestIDPattern — идентификатор попадает в имя файла.
var requestIDPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,63}$`)

// NewID — метка времени плюс случайный суффикс, чтобы заявки
// за одну секунду не слипались.
func NewID(now time.Time) string {
	random := make([]byte, 3)
	if _, err := rand.Read(random); err != nil {
		return now.UTC().Format("20060102-150405")
	}
	return now.UTC().Format("20060102-150405") + "-" + hex.EncodeToString(random)
}
func ValidateID(id string) error {
	if !requestIDPattern.MatchString(id) || id == ".." {
		return fmt.Errorf("недопустимый идентификатор заявки %q: буквы, цифры, точка, дефис, подчёркивание; до 64 знаков", id)
	}
	return nil
}

// Store хранит заявки по одному JSON-файлу в каталоге; запись через filetx.
type Store struct {
	directory string
}

// NewStore возвращает хранилище для каталога directory.
func NewStore(directory string) *Store {
	return &Store{directory: directory}
}

// Save создаёт или перезаписывает заявку атомарно.
func (store *Store) Save(request ChangeRequest) error {
	if err := request.Validate(); err != nil {
		return fmt.Errorf("заявка некорректна: %w", err)
	}
	if err := ValidateID(request.ID); err != nil {
		return err
	}
	if err := os.MkdirAll(store.directory, 0o700); err != nil {
		return fmt.Errorf("не удалось создать каталог заявок: %w", err)
	}

	path := store.requestPath(request.ID)
	if err := filetx.WriteJSONAtomic(path, filepath.Base(path)+".tmp-*", request); err != nil {
		return fmt.Errorf("не удалось сохранить заявку %s: %w", request.ID, err)
	}
	return nil
}

// Load читает заявку; разбор строгий.
func (store *Store) Load(id string) (ChangeRequest, error) {
	if err := ValidateID(id); err != nil {
		return ChangeRequest{}, err
	}

	data, err := filetx.ReadFileLimited(store.requestPath(id), requestFileLimit)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return ChangeRequest{}, fmt.Errorf("заявка %s не найдена", id)
		}
		return ChangeRequest{}, fmt.Errorf("не удалось прочитать заявку %s: %w", id, err)
	}

	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()

	var request ChangeRequest
	if err := decoder.Decode(&request); err != nil {
		return ChangeRequest{}, fmt.Errorf("заявка %s повреждена: %w", id, err)
	}
	if err := decoder.Decode(&struct{}{}); err != io.EOF {
		return ChangeRequest{}, fmt.Errorf("заявка %s повреждена: данные после JSON-объекта", id)
	}
	return request, nil
}

// List возвращает заявки каталога, новые сверху.
func (store *Store) List() ([]ChangeRequest, error) {
	entries, err := os.ReadDir(store.directory)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return []ChangeRequest{}, nil
		}
		return nil, fmt.Errorf("не удалось прочитать каталог заявок: %w", err)
	}

	requests := make([]ChangeRequest, 0, len(entries))
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".json") {
			continue
		}
		request, err := store.Load(strings.TrimSuffix(entry.Name(), ".json"))
		if err != nil {
			return nil, fmt.Errorf("каталог заявок: %w", err)
		}
		requests = append(requests, request)
	}

	sort.Slice(requests, func(i, j int) bool {
		return requests[i].CreatedAt.After(requests[j].CreatedAt)
	})
	return requests, nil
}

// Approve переводит заявку в approved.
func (store *Store) Approve(id string, approvedAt time.Time) error {
	return store.transition(id, StatusApproved, approvedAt, "", func(request *ChangeRequest) {
		request.ApprovedAt = approvedAt
	})
}

// Reject отклоняет заявку с причиной; допустимо из draft и approved.
func (store *Store) Reject(id string, rejectedAt time.Time, reason string) error {
	if strings.TrimSpace(reason) == "" {
		return fmt.Errorf("укажите причину отклонения")
	}
	return store.transition(id, StatusRejected, rejectedAt, reason, func(request *ChangeRequest) {
		request.RejectedAt = rejectedAt
		request.RejectedReason = reason
	})
}

// Apply фиксирует исполнение; только из approved — заявка проходит
// одобрение даже без формального согласования.
func (store *Store) Apply(id string, appliedAt time.Time) error {
	return store.transition(id, StatusApplied, appliedAt, "", func(request *ChangeRequest) {
		request.AppliedAt = appliedAt
	})
}

// SetSession связывает заявку с сеансом настройки; для исполненной
// и отклонённой заявки история не меняется.
func (store *Store) SetSession(id, sessionID string) error {
	if err := ValidateID(id); err != nil {
		return err
	}
	if strings.TrimSpace(sessionID) == "" {
		return fmt.Errorf("укажите идентификатор сеанса")
	}

	request, err := store.Load(id)
	if err != nil {
		return err
	}
	if request.Status == StatusApplied || request.Status == StatusRejected {
		return fmt.Errorf("заявка %s закрыта — связь с сеансом не меняется", id)
	}

	request.SessionID = sessionID
	return store.Save(request)
}

// transition выполняет переход статуса; терминальные статусы не меняются.
func (store *Store) transition(id, to string, at time.Time, reason string, mutate func(*ChangeRequest)) error {
	if err := ValidateID(id); err != nil {
		return err
	}

	request, err := store.Load(id)
	if err != nil {
		return err
	}
	if request.Status == StatusApplied {
		return fmt.Errorf("заявка %s уже исполнена — статус не меняется", id)
	}
	if request.Status == StatusRejected {
		return fmt.Errorf("заявка %s уже отклонена — статус не меняется", id)
	}

	allowed := map[string]bool{
		StatusDraft + "→" + StatusApproved:    true,
		StatusDraft + "→" + StatusRejected:    true,
		StatusApproved + "→" + StatusApplied:  true,
		StatusApproved + "→" + StatusRejected: true,
	}
	if !allowed[request.Status+"→"+to] {
		return fmt.Errorf("переход %s → %s не предусмотрен (заявка %s)", request.Status, to, id)
	}

	if at.IsZero() {
		at = time.Now().UTC()
	}
	mutate(&request)
	request.Status = to
	return store.Save(request)
}

func (store *Store) requestPath(id string) string {
	return filepath.Join(store.directory, id+".json")
}
