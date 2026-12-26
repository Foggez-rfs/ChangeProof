// Package web реализует живую локальную веб-панель ChangeProof.
//
// Панель читает данные о контролируемой области (Baseline, результаты проверки)
// и работает только на чтение: она не создаёт и не изменяет артефакты.
//
// Файлы пакета:
//   - server.go — HTTP-маршруты, валидация адреса, старт/остановка сервера (этот файл);
//   - state.go  — общее состояние панели и обработчики /api/status, /api/check*;
//   - check.go  — логика проверки подписи и состояния для панели;
//   - watch.go  — наблюдение за произвольной папкой и обработчики /api/watch*.
package web

import (
	"context"
	"fmt"
	"html/template"
	"io/fs"
	"net"
	"net/http"
	"os/signal"
	"strings"
	"time"

	"changeproof/internal/version"
	webassets "changeproof/web"
)

const (
	readHeaderTimeout = 5 * time.Second
	readTimeout       = 10 * time.Second
	writeTimeout      = 15 * time.Second
	idleTimeout       = 60 * time.Second
	shutdownTimeout   = 10 * time.Second
)

// Options описывает конфигурацию веб-панели.
type Options struct {
	Address          string
	AllowNonLoopback bool
	BaselinePath     string
	SignaturePath    string
	PublicKeyPath    string
	PinPath          string
	CheckInterval    time.Duration // 0 — автопроверка отключена

	// Каталоги и файл журнала используются теми же хранилищами, что и CLI.
	SessionsDir string
	RequestsDir string
	JournalPath string
}

type dashboardData struct {
	Version string
}

// NewHandler создает HTTP-маршруты веб-панели.
func NewHandler(options Options) (http.Handler, error) {
	server, err := newWebServer(options)
	if err != nil {
		return nil, err
	}
	return server.handler, nil
}

type webServer struct {
	state   *serverState
	handler http.Handler
}

// securityHeaders навешивает базовые защитные заголовки на все ответы.
// Панель раздаёт только свои статику и JSON, поэтому строгий CSP безопасен.
func securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		header := w.Header()
		header.Set("X-Content-Type-Options", "nosniff")
		header.Set("X-Frame-Options", "DENY")
		header.Set("Referrer-Policy", "no-referrer")
		header.Set("Content-Security-Policy",
			"default-src 'self'; img-src 'self' data:; style-src 'self'; script-src 'self'; connect-src 'self'")
		next.ServeHTTP(w, r)
	})
}

// newWebServer собирает mux. Добавление нового API-эндпоинта:
// 1) обработчик — в state.go; 2) маршрут — сюда.
func newWebServer(options Options) (*webServer, error) {
	state := newServerState(options)

	pageTemplate, err := template.ParseFS(
		webassets.Files,
		"templates/dashboard.html",
	)
	if err != nil {
		return nil, fmt.Errorf("ошибка загрузки HTML-шаблона: %w", err)
	}

	staticFiles, err := fs.Sub(webassets.Files, "static")
	if err != nil {
		return nil, fmt.Errorf("ошибка загрузки статических файлов: %w", err)
	}

	mux := http.NewServeMux()

	staticHandler := http.StripPrefix(
		"/static/",
		http.FileServer(http.FS(staticFiles)),
	)
	mux.Handle("/static/", methodHandler(staticHandler, http.MethodGet, http.MethodHead))

	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" {
			http.NotFound(w, r)
			return
		}
		if !methodAllowed(w, r, http.MethodGet, http.MethodHead) {
			return
		}

		w.Header().Set("Content-Type", "text/html; charset=utf-8")

		if err := pageTemplate.ExecuteTemplate(w, "dashboard.html", dashboardData{
			Version: version.Version,
		}); err != nil {
			http.Error(w, "Не удалось открыть страницу", http.StatusInternalServerError)
		}
	})

	mux.Handle("/api/status", methodHandler(http.HandlerFunc(state.handleStatus), http.MethodGet))
	mux.Handle("/api/check", methodHandler(http.HandlerFunc(state.handleCheckStart), http.MethodPost))
	mux.Handle("/api/check/results", methodHandler(http.HandlerFunc(state.handleCheckResults), http.MethodGet))

	// Реальные данные CLI-хранилищ; панель только читает их.
	mux.Handle("/api/sessions", methodHandler(http.HandlerFunc(state.handleSessions), http.MethodGet))
	mux.Handle("/api/requests", methodHandler(http.HandlerFunc(state.handleRequests), http.MethodGet))
	mux.Handle("/api/journal", methodHandler(http.HandlerFunc(state.handleJournal), http.MethodGet))

	// Наблюдение за папкой — см. watch.go.
	mux.Handle("/api/watch", methodHandler(http.HandlerFunc(state.handleWatch), http.MethodGet, http.MethodPost))
	mux.Handle("/api/watch/scan", methodHandler(http.HandlerFunc(state.handleWatchScan), http.MethodPost))
	mux.Handle("/api/watch/stop", methodHandler(http.HandlerFunc(state.handleWatchStop), http.MethodPost))

	return &webServer{state: state, handler: securityHeaders(mux)}, nil
}

func methodAllowed(w http.ResponseWriter, r *http.Request, allowedMethods ...string) bool {
	for _, method := range allowedMethods {
		if r.Method == method {
			return true
		}
	}

	w.Header().Set("Allow", strings.Join(allowedMethods, ", "))
	http.Error(w, "Метод не поддерживается", http.StatusMethodNotAllowed)
	return false
}

func methodHandler(next http.Handler, allowedMethods ...string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if methodAllowed(w, r, allowedMethods...) {
			next.ServeHTTP(w, r)
		}
	})
}

func validateAddress(address string, allowNonLoopback bool) error {
	host, _, err := net.SplitHostPort(address)
	if err != nil {
		return fmt.Errorf("некорректный адрес веб-сервера: %w", err)
	}

	if allowNonLoopback {
		return nil
	}

	host = strings.Trim(host, "[]")
	host = strings.ToLower(host)
	if host == "localhost" || host == "127.0.0.1" || host == "::1" {
		return nil
	}

	return fmt.Errorf("веб-сервер разрешено запускать только на loopback-адресе; для внешнего доступа используйте флаг --allow-non-loopback")
}

// displayURL превращает адрес привязки в ссылку, по которой панель реально
// откроется: при привязке к 0.0.0.0/:: браузеру нужен 127.0.0.1.
func displayURL(address string) string {
	host, port, err := net.SplitHostPort(address)
	if err != nil {
		return "http://" + address
	}

	switch strings.ToLower(strings.Trim(host, "[]")) {
	case "", "0.0.0.0", "::":
		return "http://127.0.0.1:" + port
	}
	return "http://" + address
}

// Start запускает локальную веб-панель и блокируется до остановки (Ctrl+C).
func Start(options Options) error {
	if options.Address == "" {
		return fmt.Errorf("не указан адрес веб-сервера")
	}
	if err := validateAddress(options.Address, options.AllowNonLoopback); err != nil {
		return err
	}

	server, err := newWebServer(options)
	if err != nil {
		return err
	}

	checkInterval := options.CheckInterval // 0 — автопроверка отключена

	listener, err := net.Listen("tcp", options.Address)
	if err != nil {
		return fmt.Errorf("не удалось открыть веб-сервер: %w", err)
	}

	fmt.Println("ChangeProof запущен.")
	fmt.Println("Веб-интерфейс: " + displayURL(options.Address))
	fmt.Println("Версия: " + version.Version)
	if options.AllowNonLoopback {
		fmt.Println("ПРЕДУПРЕЖДЕНИЕ: панель доступна по сети; аутентификации нет — используйте только в доверенном окружении.")
	}
	fmt.Println("Для остановки нажмите Ctrl+C.")

	httpServer := &http.Server{
		Handler:           server.handler,
		ReadHeaderTimeout: readHeaderTimeout,
		ReadTimeout:       readTimeout,
		WriteTimeout:      writeTimeout,
		IdleTimeout:       idleTimeout,
		MaxHeaderBytes:    1 << 20,
	}

	ctx, stop := signal.NotifyContext(context.Background(), shutdownSignals()...)
	defer stop()

	serveError := make(chan error, 1)
	go func() {
		serveError <- httpServer.Serve(listener)
	}()

	if checkInterval > 0 {
		go func() {
			server.state.runCheck()
			// Наблюдение за папкой (если включено) обновляется тем же таймером.
			server.state.startWatchScan()
			ticker := time.NewTicker(checkInterval)
			defer ticker.Stop()
			for {
				select {
				case <-ctx.Done():
					return
				case <-ticker.C:
					server.state.runCheck()
					server.state.startWatchScan()
				}
			}
		}()
	}

	select {
	case err := <-serveError:
		if err == http.ErrServerClosed {
			return nil
		}
		return fmt.Errorf("ошибка веб-сервера: %w", err)
	case <-ctx.Done():
		shutdownContext, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
		defer cancel()

		if err := httpServer.Shutdown(shutdownContext); err != nil {
			_ = httpServer.Close()
			return fmt.Errorf("ошибка graceful shutdown: %w", err)
		}

		err := <-serveError
		if err == nil || err == http.ErrServerClosed {
			return nil
		}
		return fmt.Errorf("ошибка веб-сервера: %w", err)
	}
}
