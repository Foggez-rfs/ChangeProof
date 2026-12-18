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

	webassets "changeproof/web"
)

const (
	readHeaderTimeout = 5 * time.Second
	readTimeout       = 10 * time.Second
	writeTimeout      = 10 * time.Second
	idleTimeout       = 60 * time.Second
	shutdownTimeout   = 10 * time.Second
)

// NewHandler создает HTTP-маршруты веб-панели.
func NewHandler() (http.Handler, error) {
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
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			w.Header().Set("Allow", "GET, HEAD")
			http.Error(w, "Метод не поддерживается", http.StatusMethodNotAllowed)
			return
		}

		w.Header().Set("Content-Type", "text/html; charset=utf-8")

		if err := pageTemplate.ExecuteTemplate(w, "dashboard.html", nil); err != nil {
			http.Error(w, "Не удалось открыть страницу", http.StatusInternalServerError)
		}
	})

	return mux, nil
}

func methodHandler(next http.Handler, allowedMethods ...string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		for _, method := range allowedMethods {
			if r.Method == method {
				next.ServeHTTP(w, r)
				return
			}
		}

		w.Header().Set("Allow", strings.Join(allowedMethods, ", "))
		http.Error(w, "Метод не поддерживается", http.StatusMethodNotAllowed)
	})
}

func validateLoopbackAddress(address string) error {
	host, _, err := net.SplitHostPort(address)
	if err != nil {
		return fmt.Errorf("некорректный адрес веб-сервера: %w", err)
	}

	host = strings.Trim(host, "[]")
	host = strings.ToLower(host)
	if host == "localhost" || host == "127.0.0.1" || host == "::1" {
		return nil
	}

	return fmt.Errorf("веб-сервер разрешено запускать только на loopback-адресе")
}

func Start(address string) error {
	if err := validateLoopbackAddress(address); err != nil {
		return err
	}

	handler, err := NewHandler()
	if err != nil {
		return err
	}

	listener, err := net.Listen("tcp", address)
	if err != nil {
		return fmt.Errorf("не удалось открыть веб-сервер: %w", err)
	}

	fmt.Println("ChangeProof запущен.")
	fmt.Println("Веб-интерфейс: http://" + address)
	fmt.Println("Для остановки нажмите Ctrl+C.")

	server := &http.Server{
		Handler:           handler,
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
		serveError <- server.Serve(listener)
	}()

	select {
	case err := <-serveError:
		if err == http.ErrServerClosed {
			return nil
		}
		return fmt.Errorf("ошибка веб-сервера: %w", err)
	case <-ctx.Done():
		shutdownContext, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
		defer cancel()

		if err := server.Shutdown(shutdownContext); err != nil {
			_ = server.Close()
			return fmt.Errorf("ошибка graceful shutdown: %w", err)
		}

		err := <-serveError
		if err == nil || err == http.ErrServerClosed {
			return nil
		}
		return fmt.Errorf("ошибка веб-сервера: %w", err)
	}
}
