// Наблюдение за произвольной папкой (read-only) — «живой» режим панели.
//
// Как работает:
//  1. Пользователь указывает путь (POST /api/watch) — панель делает первичный
//     снимок папки (путь файла → хеш SHA-256 + размер).
//  2. Повторные сканы (POST /api/watch/scan, вручную или по таймеру вместе
//     с автопроверкой) сравнивают новое состояние с предыдущим:
//     ADDED / CHANGED / REMOVED.
//  3. GET /api/watch возвращает текущее состояние и последний diff,
//     POST /api/watch/stop останавливает наблюдение.
//
// Панель ничего не записывает в наблюдаемую папку и не требует Baseline/ключей:
// это режим «посмотреть поведение папки в реальном времени». Пути файлов в
// diff — относительные от корня наблюдения. Символические ссылки учитываются
// (цель ссылки входит в «хеш»), директории не отслеживаются.
package web

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"time"

	"changeproof/internal/snapshot"
)

// watchMaxChanges ограничивает размер списка изменений в JSON-ответе
// (полные счётчики возвращаются отдельно, чтобы ничего не терялось).
const watchMaxChanges = 1000

// Лимиты наблюдаемой папки. Переменные, а не константы — чтобы тесты могли
// подставить маленькие значения. Если папка больше — скан завершается
// фатальной ошибкой, а не «частично отработавшим» снимком.
var (
	watchMaxFiles      = 200000
	watchMaxTotalBytes = int64(2 << 30) // 2 ГиБ
)

// watchEntry — состояние одного файла в снимке наблюдения.
type watchEntry struct {
	Hash string // SHA-256 содержимого; для symlink — "link:<цель>"
	Size int64
}

// watchChange — одно изменение между двумя сканами.
type watchChange struct {
	Path   string `json:"path"`
	Status string `json:"status"` // ADDED | CHANGED | REMOVED
	Size   int64  `json:"size,omitempty"`
}

// watchReport — состояние наблюдения (ответ GET /api/watch).
type watchReport struct {
	Watching       bool          `json:"watching"`
	Path           string        `json:"path,omitempty"`
	Scanning       bool          `json:"scanning"`
	LastScanAt     *time.Time    `json:"last_scan_at,omitempty"`
	TotalFiles     int           `json:"total_files"`
	TotalSizeBytes int64         `json:"total_size_bytes"`
	ScanErrors     int           `json:"scan_errors"`
	AddedCount     int           `json:"added_count"`
	ChangedCount   int           `json:"changed_count"`
	RemovedCount   int           `json:"removed_count"`
	DiffAt         *time.Time    `json:"diff_at,omitempty"`
	Diff           []watchChange `json:"diff,omitempty"`
	Error          string        `json:"error,omitempty"`
}

// watchState — изменяемое состояние наблюдения. Защищено отдельным watchMu:
// скан может идти долго, и он не должен блокировать опрос /api/status.
// Оно хранится в serverState (см. state.go).
type watchState struct {
	path       string
	scanning   bool
	lastScanAt time.Time
	entries    map[string]watchEntry // последний полный снимок
	diff       []watchChange         // изменения последнего скана
	diffAt     time.Time
	scanErrors int
	fatal      string // фатальная ошибка последнего скана (например, папка исчезла)
}

// watchReport возвращает копию состояния для JSON-ответа.
func (state *serverState) watchReport() watchReport {
	state.watchMu.Lock()
	defer state.watchMu.Unlock()

	watch := state.watch
	report := watchReport{
		Watching:   watch.path != "",
		Path:       watch.path,
		Scanning:   watch.scanning,
		ScanErrors: watch.scanErrors,
		TotalFiles: len(watch.entries),
		Error:      watch.fatal,
	}
	for _, entry := range watch.entries {
		report.TotalSizeBytes += entry.Size
	}
	if !watch.lastScanAt.IsZero() {
		scanAt := watch.lastScanAt.UTC()
		report.LastScanAt = &scanAt
	}

	if watch.path != "" {
		for _, change := range watch.diff {
			switch change.Status {
			case "ADDED":
				report.AddedCount++
			case "CHANGED":
				report.ChangedCount++
			case "REMOVED":
				report.RemovedCount++
			}
		}
		if len(watch.diff) > 0 {
			diffAt := watch.diffAt.UTC()
			report.DiffAt = &diffAt
			cut := len(watch.diff)
			if cut > watchMaxChanges {
				cut = watchMaxChanges
			}
			report.Diff = watch.diff[:cut]
		}
	}

	return report
}

// setWatchPath валидирует путь, делает первичный снимок и включает наблюдение.
// При ошибке существующее наблюдение не трогается.
func (state *serverState) setWatchPath(rawPath string) (watchReport, error) {
	if rawPath == "" {
		return watchReport{Error: "путь не указан"}, fmt.Errorf("путь не указан")
	}

	// Относительный путь разрешается от рабочего каталога процесса панели.
	absolutePath, err := filepath.Abs(rawPath)
	if err != nil {
		return watchReport{Error: "некорректный путь"}, fmt.Errorf("некорректный путь %q: %w", rawPath, err)
	}

	info, err := os.Stat(absolutePath)
	if err != nil {
		if os.IsNotExist(err) {
			return watchReport{Error: fmt.Sprintf("путь не существует: %s", absolutePath)}, fmt.Errorf("путь не существует: %s", absolutePath)
		}
		return watchReport{Error: fmt.Sprintf("путь недоступен: %v", err)}, fmt.Errorf("не удалось проверить путь %s: %w", absolutePath, err)
	}
	if !info.IsDir() {
		return watchReport{Error: "путь должен быть директорией"}, fmt.Errorf("путь не является директорией: %s", absolutePath)
	}

	entries, scanErrors, err := scanWatchFolder(absolutePath)
	if err != nil {
		return watchReport{Error: fmt.Sprintf("скан не удался: %v", err)}, fmt.Errorf("скан %s не удался: %w", absolutePath, err)
	}

	now := time.Now()
	state.watchMu.Lock()
	state.watch = watchState{
		path:       absolutePath,
		lastScanAt: now,
		entries:    entries,
		scanErrors: len(scanErrors),
	}
	state.watchMu.Unlock()

	return state.watchReport(), nil
}

// stopWatch выключает наблюдение и сбрасывает накопленные данные.
func (state *serverState) stopWatch() watchReport {
	state.watchMu.Lock()
	state.watch = watchState{}
	state.watchMu.Unlock()

	return state.watchReport()
}

// startWatchScan запускает скан в фоне; no-op, если наблюдение выключено
// или скан уже идёт. Вызывается из таймера автопроверки и по кнопке.
func (state *serverState) startWatchScan() bool {
	state.watchMu.Lock()
	defer state.watchMu.Unlock()

	if state.watch.path == "" || state.watch.scanning {
		return false
	}
	state.watch.scanning = true
	go state.runWatchScan()
	return true
}

// runWatchScan выполняет скан и пересчитывает diff относительно прошлого снимка.
func (state *serverState) runWatchScan() {
	// Снимок пути и предыдущих записей читаем под мьютексом: пока идёт скан,
	// пользователь может сменить папку или остановить наблюдение.
	state.watchMu.Lock()
	watchPath := state.watch.path
	previousEntries := state.watch.entries
	state.watchMu.Unlock()

	if watchPath == "" {
		return
	}

	entries, scanErrors, err := scanWatchFolder(watchPath)
	if err != nil {
		// Фатальная ошибка (например, папка удалена целиком): снимаем флаг,
		// сохраняем сообщение — пользователь увидит его в панели.
		state.watchMu.Lock()
		state.watch.scanning = false
		state.watch.fatal = err.Error()
		state.watchMu.Unlock()
		return
	}

	diff := diffWatchEntries(previousEntries, entries)
	now := time.Now()

	state.watchMu.Lock()
	if state.watch.path == watchPath {
		state.watch.scanning = false
		state.watch.lastScanAt = now
		state.watch.entries = entries
		state.watch.diff = diff
		state.watch.diffAt = now
		state.watch.scanErrors = len(scanErrors)
		state.watch.fatal = ""
	} else {
		// Папку сменили, пока шёл скан: результат устарел, флаг только сбрасываем.
		state.watch.scanning = false
	}
	state.watchMu.Unlock()
}

// scanWatchFolder делает снимок папки: обычные файлы — по содержимому
// (snapshot.CalculateHash, с защитой от изменения файла во время чтения),
// symlink — по цели. Ошибки отдельных файлов не прерывают скан, но ошибка
// самого корня (папка исчезла, нет доступа) — фатальна для всего скана.
func scanWatchFolder(rootPath string) (map[string]watchEntry, []string, error) {
	entries := make(map[string]watchEntry)
	var scanErrors []string
	var totalBytes int64

	err := filepath.WalkDir(rootPath, func(path string, dirEntry os.DirEntry, walkErr error) error {
		if walkErr != nil {
			if path == rootPath {
				// Корень недоступен: результат скана недействителен целиком.
				return fmt.Errorf("папка наблюдения недоступна: %w", walkErr)
			}
			scanErrors = append(scanErrors, fmt.Sprintf("%s: %v", path, walkErr))
			return nil
		}

		relativePath, err := filepath.Rel(rootPath, path)
		if err != nil {
			relativePath = path
		}

		if dirEntry.Type()&os.ModeSymlink != 0 {
			target, readErr := os.Readlink(path)
			if readErr != nil {
				scanErrors = append(scanErrors, fmt.Sprintf("%s: %v", path, readErr))
				return nil
			}
			entries[relativePath] = watchEntry{Hash: "link:" + target}
			if len(entries) > watchMaxFiles {
				return fmt.Errorf("в папке больше %d файлов — наблюдение за ней не включить", watchMaxFiles)
			}
			return nil
		}

		if !dirEntry.Type().IsRegular() {
			return nil
		}

		file, hashErr := snapshot.CalculateHash(path)
		if hashErr != nil {
			scanErrors = append(scanErrors, fmt.Sprintf("%s: %v", path, hashErr))
			return nil
		}
		entries[relativePath] = watchEntry{Hash: file.Hash, Size: file.Size}
		totalBytes += file.Size

		if len(entries) > watchMaxFiles {
			return fmt.Errorf("в папке больше %d файлов — наблюдение за ней не включить", watchMaxFiles)
		}
		if totalBytes > watchMaxTotalBytes {
			return fmt.Errorf("папка больше %d байт — наблюдение за ней не включить", watchMaxTotalBytes)
		}
		return nil
	})

	if err != nil {
		return nil, scanErrors, err
	}
	return entries, scanErrors, nil
}

// diffWatchEntries сравнивает два снимка: ADDED (нет в прошлом),
// REMOVED (исчез), CHANGED (хеш или размер отличаются). Результат
// отсортирован по пути — список в панели стабильный.
func diffWatchEntries(previous, current map[string]watchEntry) []watchChange {
	var diff []watchChange

	for path, entry := range current {
		oldEntry, existed := previous[path]
		switch {
		case !existed:
			diff = append(diff, watchChange{Path: path, Status: "ADDED", Size: entry.Size})
		case oldEntry.Hash != entry.Hash:
			diff = append(diff, watchChange{Path: path, Status: "CHANGED", Size: entry.Size})
		}
	}
	for path, entry := range previous {
		if _, exists := current[path]; !exists {
			diff = append(diff, watchChange{Path: path, Status: "REMOVED", Size: entry.Size})
		}
	}

	sort.Slice(diff, func(i, j int) bool {
		if diff[i].Status == diff[j].Status {
			return diff[i].Path < diff[j].Path
		}
		return diff[i].Status < diff[j].Status
	})
	return diff
}

// ---- HTTP-обработчики /api/watch* -----------------------------------------

// maxWatchRequestBody ограничивает тело POST /api/watch (там только путь).
const maxWatchRequestBody = 4 << 10

// handleWatch: GET — состояние наблюдения; POST — включить наблюдение по пути.
func (state *serverState) handleWatch(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodGet {
		writeJSON(w, http.StatusOK, state.watchReport())
		return
	}

	body, err := io.ReadAll(io.LimitReader(r.Body, maxWatchRequestBody+1))
	if err != nil || len(body) > maxWatchRequestBody {
		writeJSON(w, http.StatusBadRequest, watchReport{Error: "некорректное тело запроса"})
		return
	}

	var request struct {
		Path string `json:"path"`
	}
	if err := json.Unmarshal(body, &request); err != nil {
		writeJSON(w, http.StatusBadRequest, watchReport{Error: "тело запроса должно быть JSON вида {\"path\": \"...\"}"})
		return
	}

	report, setErr := state.setWatchPath(request.Path)
	if setErr != nil {
		writeJSON(w, http.StatusBadRequest, report)
		return
	}
	writeJSON(w, http.StatusOK, report)
}

// handleWatchScan: POST — скан наблюдаемой папки прямо сейчас (не чаще
// раза в секунду — остальное 429).
func (state *serverState) handleWatchScan(w http.ResponseWriter, r *http.Request) {
	state.watchMu.Lock()
	now := time.Now()
	tooSoon := now.Sub(state.lastManualScan) < minManualStartInterval
	if !tooSoon {
		state.lastManualScan = now
	}
	state.watchMu.Unlock()

	if tooSoon {
		writeJSON(w, http.StatusTooManyRequests, map[string]string{"status": "slow_down"})
		return
	}

	started := state.startWatchScan()

	status := "started"
	if !started {
		status = "already_running_or_disabled"
	}
	writeJSON(w, http.StatusAccepted, map[string]string{"status": status})
}

// handleWatchStop: POST — выключить наблюдение.
func (state *serverState) handleWatchStop(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, state.stopWatch())
}
