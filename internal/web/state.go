// Состояние панели и HTTP-обработчики /api/*.
//
// Здесь живёт всё, что читает браузер: сводка о хосте, Baseline и последней
// проверке. Данные собираются лениво и кэшируются, чтобы опрос раз в 3 секунды
// не перечитывал файлы с диска без необходимости.
package web

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"runtime"
	"sync"
	"time"

	"changeproof/internal/collectors/system"
	"changeproof/internal/storage"
	"changeproof/internal/version"
)

// hostInfo — статическая информация о машине, собирается один раз при старте.
type hostInfo struct {
	Hostname     string `json:"hostname"`
	OS           string `json:"os"`
	Architecture string `json:"architecture"`
	OSVersion    string `json:"os_version,omitempty"`
	CollectError string `json:"collect_error,omitempty"`
}

func collectHostInfo() hostInfo {
	info := hostInfo{
		OS:           runtime.GOOS,
		Architecture: runtime.GOARCH,
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	data, err := system.NewCollector().Collect(ctx)
	if err != nil {
		info.CollectError = err.Error()
		return info
	}

	info.Hostname = data.Values["hostname"]
	info.OSVersion = data.Values["os_version"]
	return info
}

// baselineInfo — сводка о текущем Baseline.
type baselineInfo struct {
	Exists         bool   `json:"exists"`
	Error          string `json:"error,omitempty"`
	RootPath       string `json:"root_path,omitempty"`
	CreatedAt      string `json:"created_at,omitempty"`
	Files          int    `json:"files"`
	Directories    int    `json:"directories"`
	Symlinks       int    `json:"symlinks"`
	TotalSizeBytes int64  `json:"total_size_bytes"`
}

// minManualStartInterval — минимальная пауза между ручными запусками
// проверки и скана. Чистая защита от долбёжки API: тяжёлую работу всё равно
// нельзя распараллелить, а лишние 429 дешевле, чем очередь из сканов.
const minManualStartInterval = time.Second

// serverState — общее состояние панели. Изменяемые поля защищены двумя мьютексами:
//   - mu — проверка Baseline (checking, lastCheck), кэш Baseline и lastManualCheck;
//   - watchMu — наблюдение за папкой (см. watch.go): скан может идти долго
//     и не должен блокировать опрос /api/status.
type serverState struct {
	options   Options
	startedAt time.Time
	host      hostInfo

	mu              sync.Mutex
	checking        bool
	lastCheck       *CheckOutcome
	baseline        *baselineInfo
	baselineMod     time.Time
	lastManualCheck time.Time

	watchMu        sync.Mutex
	watch          watchState
	lastManualScan time.Time
}

func newServerState(options Options) *serverState {
	return &serverState{
		options:   options,
		startedAt: time.Now(),
		host:      collectHostInfo(),
	}
}

// loadBaselineInfo возвращает сводку о Baseline, кэшируя результат по времени
// модификации файла, чтобы опрос из браузера не перечитывал весь файл.
func (state *serverState) loadBaselineInfo() baselineInfo {
	if state.options.BaselinePath == "" {
		return baselineInfo{Error: "путь Baseline не задан (флаг --baseline)"}
	}

	info, err := os.Stat(state.options.BaselinePath)
	if err != nil {
		if os.IsNotExist(err) {
			return baselineInfo{}
		}
		return baselineInfo{Exists: true, Error: fmt.Sprintf("не удалось получить информацию о Baseline: %v", err)}
	}

	state.mu.Lock()
	cached := state.baseline
	cachedMod := state.baselineMod
	state.mu.Unlock()

	if cached != nil && cachedMod.Equal(info.ModTime()) {
		return *cached
	}

	loaded := baselineInfo{Exists: true}
	baseline, err := storage.LoadSnapshot(state.options.BaselinePath)
	if err != nil {
		loaded.Error = fmt.Sprintf("Baseline поврежден или нечитаем: %v", err)
	} else {
		loaded.RootPath = baseline.RootPath
		loaded.CreatedAt = baseline.CreatedAt.UTC().Format(time.RFC3339)
		loaded.Files = len(baseline.Files)
		loaded.Directories = len(baseline.Directories)
		loaded.Symlinks = len(baseline.Symlinks)
		for _, file := range baseline.Files {
			loaded.TotalSizeBytes += file.Size
		}
	}

	state.mu.Lock()
	state.baseline = &loaded
	state.baselineMod = info.ModTime()
	state.mu.Unlock()

	return loaded
}

// startCheck запускает проверку в фоне; возвращает false, если проверка уже идёт.
func (state *serverState) startCheck() bool {
	state.mu.Lock()
	defer state.mu.Unlock()

	if state.checking {
		return false
	}
	state.checking = true
	go state.runCheck()
	return true
}

// handleStatus отвечает на GET /api/status — главный опрос панели.
func (state *serverState) handleStatus(w http.ResponseWriter, r *http.Request) {
	state.mu.Lock()
	last := state.lastCheck
	checking := state.checking
	state.mu.Unlock()

	var lastSummary *checkSummary
	if last != nil {
		lastSummary = &checkSummary{
			CheckedAt:         last.CheckedAt,
			SignatureVerified: last.SignatureVerified,
			SignatureNote:     last.SignatureNote,
			Summary:           last.Summary,
			Error:             last.Error,
		}
	}

	response := struct {
		Version       string        `json:"version"`
		Host          hostInfo      `json:"host"`
		StartedAt     time.Time     `json:"started_at"`
		UptimeSeconds int64         `json:"uptime_seconds"`
		Baseline      baselineInfo  `json:"baseline"`
		CheckRunning  bool          `json:"check_running"`
		LastCheck     *checkSummary `json:"last_check"`
	}{
		Version:       version.Version,
		Host:          state.host,
		StartedAt:     state.startedAt.UTC(),
		UptimeSeconds: int64(time.Since(state.startedAt).Seconds()),
		Baseline:      state.loadBaselineInfo(),
		CheckRunning:  checking,
		LastCheck:     lastSummary,
	}

	writeJSON(w, http.StatusOK, response)
}

// handleCheckStart отвечает на POST /api/check — запуск проверки по кнопке.
// Чаще раза в секунду вручную запускать бессмысленно: отвечаем 429.
func (state *serverState) handleCheckStart(w http.ResponseWriter, r *http.Request) {
	state.mu.Lock()
	now := time.Now()
	tooSoon := now.Sub(state.lastManualCheck) < minManualStartInterval
	if !tooSoon {
		state.lastManualCheck = now
	}
	state.mu.Unlock()

	if tooSoon {
		writeJSON(w, http.StatusTooManyRequests, map[string]string{"status": "slow_down"})
		return
	}

	started := state.startCheck()

	status := "started"
	if !started {
		status = "already_running"
	}
	writeJSON(w, http.StatusAccepted, map[string]string{"status": status})
}

// handleCheckResults отвечает на GET /api/check/results — полные результаты.
func (state *serverState) handleCheckResults(w http.ResponseWriter, r *http.Request) {
	state.mu.Lock()
	last := state.lastCheck
	checking := state.checking
	state.mu.Unlock()

	response := struct {
		Running   bool          `json:"running"`
		LastCheck *CheckOutcome `json:"last_check"`
	}{
		Running:   checking,
		LastCheck: last,
	}

	writeJSON(w, http.StatusOK, response)
}

func writeJSON(w http.ResponseWriter, statusCode int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(statusCode)
	_ = json.NewEncoder(w).Encode(value)
}
