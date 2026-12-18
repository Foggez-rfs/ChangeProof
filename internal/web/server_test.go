package web

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestDashboardAcceptsGetAndRejectsPost(t *testing.T) {
	handler, err := NewHandler()
	if err != nil {
		t.Fatalf("не удалось создать handler: %v", err)
	}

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

func TestStaticResourceIsAvailable(t *testing.T) {
	handler, err := NewHandler()
	if err != nil {
		t.Fatalf("не удалось создать handler: %v", err)
	}

	request := httptest.NewRequest(http.MethodGet, "/static/css/style.css", nil)
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusOK {
		t.Fatalf("ожидался HTTP 200, получен %d", recorder.Code)
	}
}

func TestUnknownPathReturnsNotFound(t *testing.T) {
	handler, err := NewHandler()
	if err != nil {
		t.Fatalf("не удалось создать handler: %v", err)
	}

	request := httptest.NewRequest(http.MethodGet, "/unknown", nil)
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusNotFound {
		t.Fatalf("ожидался HTTP 404, получен %d", recorder.Code)
	}
}

func TestLoopbackAddressValidation(t *testing.T) {
	if err := validateLoopbackAddress("127.0.0.1:8080"); err != nil {
		t.Fatalf("loopback адрес отклонён: %v", err)
	}
	if err := validateLoopbackAddress("0.0.0.0:8080"); err == nil {
		t.Fatal("ожидался отказ для адреса вне loopback")
	}
}
