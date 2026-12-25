package web

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// postWatch выполняет POST с JSON-телом и возвращает раскодированный ответ.
func postWatch(t *testing.T, handler http.Handler, path string, body string) (int, watchReport) {
	t.Helper()

	request := httptest.NewRequest(http.MethodPost, path, bytes.NewBufferString(body))
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)

	var report watchReport
	if err := json.Unmarshal(recorder.Body.Bytes(), &report); err != nil {
		t.Fatalf("ответ %s не является JSON: %v", path, recorder.Body.String())
	}
	return recorder.Code, report
}

func getWatch(t *testing.T, handler http.Handler) watchReport {
	t.Helper()

	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/api/watch", nil))

	var report watchReport
	if err := json.Unmarshal(recorder.Body.Bytes(), &report); err != nil {
		t.Fatalf("ответ /api/watch не является JSON: %v", recorder.Body.String())
	}
	return report
}

func TestWatchTracksFolderChanges(t *testing.T) {
	folder := t.TempDir()
	handler := newTestHandler(t)

	write := func(name, content string) {
		if err := os.WriteFile(filepath.Join(folder, name), []byte(content), 0600); err != nil {
			t.Fatal(err)
		}
	}
	write("a.txt", "alpha")
	write("b.txt", "beta")

	code, report := postWatch(t, handler, "/api/watch", fmt.Sprintf(`{"path":%q}`, folder))
	if code != http.StatusOK {
		t.Fatalf("ожидался HTTP 200 при включении наблюдения, получен %d: %s", code, report.Error)
	}
	if !report.Watching || report.TotalFiles != 2 {
		t.Fatalf("неожиданный отчет после включения: %+v", report)
	}
	if report.AddedCount != 0 || report.ChangedCount != 0 || report.RemovedCount != 0 {
		t.Fatalf("первичный снимок не должен содержать изменений: %+v", report)
	}

	// Изменяем поведение папки: правка, добавление, удаление.
	write("a.txt", "alpha-v2")
	write("c.txt", "gamma")
	if err := os.Remove(filepath.Join(folder, "b.txt")); err != nil {
		t.Fatal(err)
	}

	code, _ = postWatch(t, handler, "/api/watch/scan", `{}`)
	if code != http.StatusAccepted {
		t.Fatalf("ожидался HTTP 202 для /api/watch/scan, получен %d", code)
	}

	// Скан выполняется в фоне — ждём появления diff.
	deadline := time.Now().Add(3 * time.Second)
	var finalReport watchReport
	for {
		finalReport = getWatch(t, handler)
		if !finalReport.Scanning && finalReport.ChangedCount+finalReport.AddedCount+finalReport.RemovedCount == 3 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("скан не завершился за отведенное время: %+v", finalReport)
		}
		time.Sleep(20 * time.Millisecond)
	}

	if finalReport.AddedCount != 1 || finalReport.ChangedCount != 1 || finalReport.RemovedCount != 1 {
		t.Fatalf("неожиданные счётчики: %+v", finalReport)
	}

	statuses := map[string]string{}
	for _, change := range finalReport.Diff {
		statuses[change.Path] = change.Status
	}
	if statuses["a.txt"] != "CHANGED" || statuses["c.txt"] != "ADDED" || statuses["b.txt"] != "REMOVED" {
		t.Fatalf("неожиданный diff: %+v", finalReport.Diff)
	}

	code, report = postWatch(t, handler, "/api/watch/stop", `{}`)
	if code != http.StatusOK || report.Watching {
		t.Fatalf("наблюдение не остановлено: %d %+v", code, report)
	}
}

func TestWatchRejectsInvalidPaths(t *testing.T) {
	handler := newTestHandler(t)

	code, report := postWatch(t, handler, "/api/watch", `{"path": ""}`)
	if code != http.StatusBadRequest || report.Error == "" {
		t.Fatalf("ожидался отказ для пустого пути: %d %+v", code, report)
	}

	code, report = postWatch(t, handler, "/api/watch", `{"path": "no-such-folder-should-exist-here"}`)
	_ = report
	// Относительный путь разрешается от рабочей директории теста; такого каталога нет.
	if code != http.StatusBadRequest {
		t.Fatalf("ожидался отказ для несуществующего пути, получен %d", code)
	}

	// Файл вместо директории.
	file := filepath.Join(t.TempDir(), "file.txt")
	if err := os.WriteFile(file, []byte("x"), 0600); err != nil {
		t.Fatal(err)
	}
	code, report = postWatch(t, handler, "/api/watch", fmt.Sprintf(`{"path":%q}`, file))
	if code != http.StatusBadRequest || report.Error == "" {
		t.Fatalf("ожидался отказ для файла вместо директории: %d %+v", code, report)
	}
}

func TestWatchRejectsWrongMethods(t *testing.T) {
	handler := newTestHandler(t)

	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodDelete, "/api/watch", nil))
	if recorder.Code != http.StatusMethodNotAllowed {
		t.Fatalf("ожидался HTTP 405 для DELETE /api/watch, получен %d", recorder.Code)
	}

	recorder = httptest.NewRecorder()
	handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/api/watch/scan", nil))
	if recorder.Code != http.StatusMethodNotAllowed {
		t.Fatalf("ожидался HTTP 405 для GET /api/watch/scan, получен %d", recorder.Code)
	}
}

func TestWatchReportWithoutWatchIsEmpty(t *testing.T) {
	handler := newTestHandler(t)

	report := getWatch(t, handler)
	if report.Watching {
		t.Fatalf("наблюдение не должно быть активно по умолчанию: %+v", report)
	}
	if report.Diff != nil {
		t.Fatalf("diff не должен быть задан без наблюдения: %+v", report.Diff)
	}
}

func TestWatchReportsFatalErrorWhenFolderDisappears(t *testing.T) {
	folder := t.TempDir()
	handler := newTestHandler(t)

	if err := os.WriteFile(filepath.Join(folder, "a.txt"), []byte("x"), 0600); err != nil {
		t.Fatal(err)
	}

	code, report := postWatch(t, handler, "/api/watch", fmt.Sprintf(`{"path":%q}`, folder))
	if code != http.StatusOK || !report.Watching {
		t.Fatalf("наблюдение не включилось: %d %+v", code, report)
	}

	// Папка исчезает целиком; следующий скан должен сообщить фатальную ошибку.
	if err := os.RemoveAll(folder); err != nil {
		t.Fatal(err)
	}

	postWatch(t, handler, "/api/watch/scan", `{}`)

	deadline := time.Now().Add(3 * time.Second)
	var finalReport watchReport
	for {
		finalReport = getWatch(t, handler)
		if !finalReport.Scanning {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("скан не завершился за отведенное время")
		}
		time.Sleep(20 * time.Millisecond)
	}

	if finalReport.Error == "" {
		t.Fatalf("ожидалась фатальная ошибка о недоступности папки: %+v", finalReport)
	}
	if finalReport.Watching {
		t.Log("наблюдение сохранено: пользователь видит ошибку и может остановить или сменить путь")
	}
}

func TestWatchRejectsOversizedFolder(t *testing.T) {
	previousLimit := watchMaxFiles
	watchMaxFiles = 2
	t.Cleanup(func() { watchMaxFiles = previousLimit })

	folder := t.TempDir()
	for _, name := range []string{"a.txt", "b.txt", "c.txt"} {
		if err := os.WriteFile(filepath.Join(folder, name), []byte("x"), 0600); err != nil {
			t.Fatal(err)
		}
	}

	code, report := postWatch(t, newTestHandler(t), "/api/watch", fmt.Sprintf(`{"path":%q}`, folder))
	if code != http.StatusBadRequest || report.Error == "" {
		t.Fatalf("ожидался отказ для папки сверх лимита: %d %+v", code, report)
	}
}
