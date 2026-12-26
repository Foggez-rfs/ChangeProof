package web

import (
	"net/http"

	"changeproof/internal/changes"
	"changeproof/internal/journal"
	"changeproof/internal/session"
)

// sessionsResponse — реальные сеансы из каталога CLI.
type sessionsResponse struct {
	Sessions []session.WorkSession `json:"sessions"`
	Count    int                   `json:"count"`
}

// requestsResponse — реальные заявки из каталога CLI.
type requestsResponse struct {
	Requests []changes.ChangeRequest `json:"requests"`
	Count    int                     `json:"count"`
}

// journalResponse — записи и результат проверки целостности.
// Повреждённый журнал возвращается с valid=false, чтобы панель могла
// показать проблему, а не маскировать её пустым списком.
type journalResponse struct {
	Entries []journal.Entry `json:"entries"`
	Count   int             `json:"count"`
	Valid   bool            `json:"valid"`
	Error   string          `json:"error,omitempty"`
}

func (state *serverState) handleSessions(w http.ResponseWriter, r *http.Request) {
	if state.options.SessionsDir == "" {
		writeJSON(w, http.StatusOK, sessionsResponse{Sessions: []session.WorkSession{}})
		return
	}

	sessions, err := session.NewStore(state.options.SessionsDir).List()
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	if sessions == nil {
		sessions = []session.WorkSession{}
	}
	writeJSON(w, http.StatusOK, sessionsResponse{Sessions: sessions, Count: len(sessions)})
}

func (state *serverState) handleRequests(w http.ResponseWriter, r *http.Request) {
	if state.options.RequestsDir == "" {
		writeJSON(w, http.StatusOK, requestsResponse{Requests: []changes.ChangeRequest{}})
		return
	}

	requests, err := changes.NewStore(state.options.RequestsDir).List()
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	if requests == nil {
		requests = []changes.ChangeRequest{}
	}
	writeJSON(w, http.StatusOK, requestsResponse{Requests: requests, Count: len(requests)})
}

func (state *serverState) handleJournal(w http.ResponseWriter, r *http.Request) {
	if state.options.JournalPath == "" {
		writeJSON(w, http.StatusOK, journalResponse{Entries: []journal.Entry{}, Valid: true})
		return
	}

	entries, err := journal.Verify(state.options.JournalPath)
	if err != nil {
		writeJSON(w, http.StatusOK, journalResponse{
			Entries: []journal.Entry{},
			Valid:   false,
			Error:   err.Error(),
		})
		return
	}
	if entries == nil {
		entries = []journal.Entry{}
	}
	writeJSON(w, http.StatusOK, journalResponse{
		Entries: entries,
		Count:   len(entries),
		Valid:   true,
	})
}
