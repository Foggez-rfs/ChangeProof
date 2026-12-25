package web

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"runtime"
	"strings"
	"testing"
	"time"

	"changeproof/internal/version"
)

func newTestHandler(t *testing.T) http.Handler {
	t.Helper()

	handler, err := NewHandler(Options{})
	if err != nil {
		t.Fatalf("не удалось создать handler: %v", err)
	}
	return handler
}

func TestDashboardAcceptsGetAndRejectsPost(t *testing.T) {
	handler := newTestHandler(t)

	getRequest := httptest.NewRequest(http.MethodGet, "/", nil)
	getRecorder := httptest.NewRecorder()
	handler.ServeHTTP(getRecorder, getRequest)

	if getRecorder.Code != http.StatusOK {
		t.Fatalf("ожидался HTTP 200, получен %d", getRecorder.Code)
	}

	postRequest := httptest.NewRequest(http.MethodPost, "/", nil)
	postRecorder := httptest.NewRecorder()
	handler.ServeHTTP(postRecorder, postRequest)

	if postRecorder.Code != http.StatusMethodNotAllowed {
		t.Fatalf("ожидался HTTP 405, получен %d", postRecorder.Code)
	}
}

func TestDashboardShowsVersion(t *testing.T) {
	handler := newTestHandler(t)

	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/", nil))

	if !strings.Contains(recorder.Body.String(), version.Version) {
		t.Fatalf("версия не отображается на панели: %q", recorder.Body.String())
	}
}

func TestStaticResourceIsAvailable(t *testing.T) {
	handler := newTestHandler(t)

	request := httptest.NewRequest(http.MethodGet, "/static/css/style.css", nil)
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusOK {
		t.Fatalf("ожидался HTTP 200, получен %d", recorder.Code)
	}
}

func TestUnknownPathReturnsNotFound(t *testing.T) {
	handler := newTestHandler(t)

	request := httptest.NewRequest(http.MethodGet, "/unknown", nil)
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusNotFound {
		t.Fatalf("ожидался HTTP 404, получен %d", recorder.Code)
	}
}

func TestAPIStatusReturnsJSON(t *testing.T) {
	handler := newTestHandler(t)

	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/api/status", nil))

	if recorder.Code != http.StatusOK {
		t.Fatalf("ожидался HTTP 200, получен %d", recorder.Code)
	}
	if !strings.Contains(recorder.Header().Get("Content-Type"), "application/json") {
		t.Fatalf("ожидался JSON, получен Content-Type: %s", recorder.Header().Get("Content-Type"))
	}

	var status struct {
		Version string `json:"version"`
		Host    struct {
			OS string `json:"os"`
		} `json:"host"`
		Baseline struct {
			Exists bool `json:"exists"`
		} `json:"baseline"`
		LastCheck *struct{} `json:"last_check"`
	}
	if err := json.Unmarshal(recorder.Body.Bytes(), &status); err != nil {
		t.Fatalf("невалидный JSON статуса: %v", err)
	}
	if status.Version != version.Version {
		t.Fatalf("неожиданная версия: %s", status.Version)
	}
	if status.Host.OS != runtime.GOOS {
		t.Fatalf("неожиданная ОС: %s", status.Host.OS)
	}
	if status.Baseline.Exists {
		t.Fatal("Baseline не должен существовать без указания пути")
	}
	if status.LastCheck != nil {
		t.Fatal("последняя проверка не должна была выполниться")
	}
}

func TestAPIStatusRejectsNonGetMethods(t *testing.T) {
	handler := newTestHandler(t)

	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodPost, "/api/status", nil))

	if recorder.Code != http.StatusMethodNotAllowed {
		t.Fatalf("ожидался HTTP 405, получен %d", recorder.Code)
	}
}

func TestAPICheckStartsVerification(t *testing.T) {
	handler := newTestHandler(t)

	getRecorder := httptest.NewRecorder()
	handler.ServeHTTP(getRecorder, httptest.NewRequest(http.MethodGet, "/api/check", nil))
	if getRecorder.Code != http.StatusMethodNotAllowed {
		t.Fatalf("ожидался HTTP 405 для GET /api/check, получен %d", getRecorder.Code)
	}

	postRecorder := httptest.NewRecorder()
	handler.ServeHTTP(postRecorder, httptest.NewRequest(http.MethodPost, "/api/check", nil))
	if postRecorder.Code != http.StatusAccepted {
		t.Fatalf("ожидался HTTP 202, получен %d", postRecorder.Code)
	}
}

func TestAPICheckResultsEventuallyAvailable(t *testing.T) {
	handler := newTestHandler(t)

	resultsRecorder := httptest.NewRecorder()
	handler.ServeHTTP(resultsRecorder, httptest.NewRequest(http.MethodGet, "/api/check/results", nil))

	var initial struct {
		Running   bool `json:"running"`
		LastCheck *struct {
			Error string `json:"error"`
		} `json:"last_check"`
	}
	if err := json.Unmarshal(resultsRecorder.Body.Bytes(), &initial); err != nil {
		t.Fatalf("невалидный JSON результатов: %v", err)
	}
	if initial.LastCheck != nil {
		t.Fatal("до запуска проверки результатов быть не должно")
	}

	handler.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodPost, "/api/check", nil))

	deadline := time.Now().Add(3 * time.Second)
	for {
		recorder := httptest.NewRecorder()
		handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/api/check/results", nil))

		var results struct {
			Running   bool `json:"running"`
			LastCheck *struct {
				Error string `json:"error"`
			} `json:"last_check"`
		}
		if err := json.Unmarshal(recorder.Body.Bytes(), &results); err != nil {
			t.Fatalf("невалидный JSON результатов: %v", err)
		}

		if results.LastCheck != nil {
			if results.LastCheck.Error == "" {
				t.Fatal("ожидалась ошибка об отсутствии пути Baseline")
			}
			return
		}

		if time.Now().After(deadline) {
			t.Fatal("фоновая проверка не завершилась за отведенное время")
		}
		time.Sleep(20 * time.Millisecond)
	}
}

func TestValidateAddress(t *testing.T) {
	testCases := []struct {
		name             string
		address          string
		allowNonLoopback bool
		expectError      bool
	}{
		{"loopback IPv4", "127.0.0.1:8080", false, false},
		{"localhost", "localhost:8080", false, false},
		{"loopback IPv6", "[::1]:8080", false, false},
		{"все интерфейсы без разрешения", "0.0.0.0:8080", false, true},
		{"внешний адрес без разрешения", "example.com:80", false, true},
		{"все интерфейсы с разрешением", "0.0.0.0:8080", true, false},
		{"некорректный адрес", "not-an-address", false, true},
		{"без порта", "127.0.0.1", false, true},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			err := validateAddress(testCase.address, testCase.allowNonLoopback)
			if testCase.expectError && err == nil {
				t.Fatalf("ожидался отказ для адреса %q", testCase.address)
			}
			if !testCase.expectError && err != nil {
				t.Fatalf("адрес %q не принят: %v", testCase.address, err)
			}
		})
	}
}

func TestStartCheckGuardPreventsParallelChecks(t *testing.T) {
	state := newServerState(Options{})

	state.mu.Lock()
	state.checking = true
	state.mu.Unlock()

	if state.startCheck() {
		t.Fatal("startCheck должен вернуть false, пока идёт проверка")
	}

	state.mu.Lock()
	state.checking = false
	state.mu.Unlock()

	if !state.startCheck() {
		t.Fatal("startCheck должен вернуть false, когда проверка не идёт")
	}
	state.mu.Lock()
	state.checking = false
	state.mu.Unlock()
}

func TestSecurityHeadersPresent(t *testing.T) {
	handler := newTestHandler(t)

	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/", nil))

	if recorder.Header().Get("X-Content-Type-Options") != "nosniff" {
		t.Fatalf("X-Content-Type-Options не установлен")
	}
	if recorder.Header().Get("X-Frame-Options") != "DENY" {
		t.Fatalf("X-Frame-Options не установлен")
	}
	if recorder.Header().Get("Referrer-Policy") == "" {
		t.Fatalf("Referrer-Policy не установлен")
	}
	if recorder.Header().Get("Content-Security-Policy") == "" {
		t.Fatalf("Content-Security-Policy не установлен")
	}
}

func TestCheckStartIsRateLimited(t *testing.T) {
	handler := newTestHandler(t)

	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodPost, "/api/check", nil))
	if recorder.Code != http.StatusAccepted {
		t.Fatalf("первый запуск должен пройти: %d", recorder.Code)
	}

	recorder = httptest.NewRecorder()
	handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodPost, "/api/check", nil))
	if recorder.Code != http.StatusTooManyRequests {
		t.Fatalf("второй запуск подряд должен попасть в троттлинг: %d", recorder.Code)
	}
}

func TestDisplayURLRewritesWildcardHost(t *testing.T) {
	if got := displayURL("0.0.0.0:8080"); got != "http://127.0.0.1:8080" {
		t.Fatalf("неожиданный URL: %s", got)
	}
	if got := displayURL("[::]:9000"); got != "http://127.0.0.1:9000" {
		t.Fatalf("неожиданный URL: %s", got)
	}
	if got := displayURL("127.0.0.1:8080"); got != "http://127.0.0.1:8080" {
		t.Fatalf("неожиданный URL: %s", got)
	}
}
