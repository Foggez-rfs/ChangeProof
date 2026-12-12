package web

import (
	"fmt"
	"html/template"
	"io/fs"
	"net/http"

	webassets "changeproof/web"
)

func Start() error {
	pageTemplate, err := template.ParseFS(
		webassets.Files,
		"templates/dashboard.html",
	)
	if err != nil {
		return fmt.Errorf("ошибка загрузки HTML-шаблона: %w", err)
	}

	staticFiles, err := fs.Sub(webassets.Files, "static")
	if err != nil {
		return fmt.Errorf("ошибка загрузки статических файлов: %w", err)
	}

	mux := http.NewServeMux()

	mux.Handle("/static/", http.StripPrefix(
		"/static/",
		http.FileServer(http.FS(staticFiles)),
	))

	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" {
			http.NotFound(w, r)
			return
		}

		w.Header().Set("Content-Type", "text/html; charset=utf-8")

		if err := pageTemplate.ExecuteTemplate(w, "dashboard.html", nil); err != nil {
			http.Error(w, "Не удалось открыть страницу", http.StatusInternalServerError)
		}
	})

	address := "127.0.0.1:8080"

	fmt.Println("ChangeProof запущен.")
	fmt.Println("Веб-интерфейс: http://" + address)
	fmt.Println("Для остановки нажмите Ctrl+C.")

	return http.ListenAndServe(address, mux)
}
