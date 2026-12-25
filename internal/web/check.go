// Логика проверки для панели: подпись Baseline + сравнение диска с Baseline.
//
// Отличие от команды verify (cmd/changeproof/verify_cmd.go): панель работает
// только на чтение и никогда не прерывается на первой ошибке — пользователю
// нужно видеть и частичные проблемы (например, подпись без pin-файла).
package web

import (
	"fmt"
	"os"
	"time"

	"changeproof/internal/checker"
	"changeproof/internal/integrity"
	"changeproof/internal/reporter"
	"changeproof/internal/storage"
)

// CheckOutcome — полный результат проверки (возвращается /api/check/results).
type CheckOutcome struct {
	CheckedAt         time.Time              `json:"checked_at"`
	SignatureVerified bool                   `json:"signature_verified"`
	SignatureNote     string                 `json:"signature_note,omitempty"`
	Summary           reporter.ReportSummary `json:"summary"`
	Results           []checker.CheckResult  `json:"results"`
	Error             string                 `json:"error,omitempty"`
}

// checkSummary — краткий результат проверки для /api/status (без списка файлов).
type checkSummary struct {
	CheckedAt         time.Time              `json:"checked_at"`
	SignatureVerified bool                   `json:"signature_verified"`
	SignatureNote     string                 `json:"signature_note,omitempty"`
	Summary           reporter.ReportSummary `json:"summary"`
	Error             string                 `json:"error,omitempty"`
}

// runCheck выполняет проверку и публикует результат в состоянии.
// Вызывается и из фоновой автопроверки (server.go), и по кнопке (startCheck).
func (state *serverState) runCheck() {
	outcome := state.performCheck()

	state.mu.Lock()
	state.lastCheck = &outcome
	state.checking = false
	state.mu.Unlock()
}

// performCheck выполняет проверку подписи и состояния контролируемой области.
// Панель работает только на чтение — изменение артефактов здесь не выполняется.
func (state *serverState) performCheck() CheckOutcome {
	outcome := CheckOutcome{CheckedAt: time.Now().UTC()}

	if state.options.BaselinePath == "" {
		outcome.Error = "путь Baseline не задан (флаг --baseline)"
		return outcome
	}
	if _, err := os.Stat(state.options.BaselinePath); err != nil {
		outcome.Error = "Baseline не найден: выполните команду snapshot"
		return outcome
	}

	state.verifySignature(&outcome)

	baseline, err := storage.LoadSnapshot(state.options.BaselinePath)
	if err != nil {
		outcome.Error = fmt.Sprintf("не удалось загрузить Baseline: %v", err)
		return outcome
	}

	results := checker.CheckSnapshot(baseline)
	outcome.Results = results
	outcome.Summary = reporter.Summarize(results)
	return outcome
}

// verifySignature проверяет подпись Baseline и доверие к открытому ключу.
// Результат записывается в outcome без прерывания: пользователь панели должен
// видеть и частичные проблемы (например, подпись без pin-файла).
func (state *serverState) verifySignature(outcome *CheckOutcome) {
	if state.options.SignaturePath == "" || state.options.PublicKeyPath == "" {
		outcome.SignatureNote = "подпись или открытый ключ не заданы — проверка подписи пропущена"
		return
	}

	if !fileExists(state.options.SignaturePath) || !fileExists(state.options.PublicKeyPath) {
		outcome.SignatureNote = "файл подписи или открытый ключ отсутствует — проверка подписи пропущена"
		return
	}

	pinAvailable := state.options.PinPath != "" && fileExists(state.options.PinPath)
	if pinAvailable {
		if err := integrity.VerifyPublicKeyPin(state.options.PublicKeyPath, state.options.PinPath); err != nil {
			outcome.SignatureNote = "ОТКАЗ проверки закрепленного ключа: " + err.Error()
			return
		}
	} else {
		outcome.SignatureNote = "pin-файл не найден: открытый ключ не проверен по доверенному отпечатку"
	}

	if err := integrity.VerifyFile(state.options.BaselinePath, state.options.PublicKeyPath, state.options.SignaturePath); err != nil {
		outcome.SignatureNote = "ПОДПИСЬ НЕВЕРНА: " + err.Error()
		return
	}

	if !pinAvailable {
		outcome.SignatureNote = "подпись корректна, но открытый ключ не проверен по доверенному отпечатку"
	}
	outcome.SignatureVerified = true
}

func fileExists(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.Mode().IsRegular()
}
