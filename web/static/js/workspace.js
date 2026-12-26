// Рабочие данные панели: сеансы, заявки и журнал CLI-хранилищ.
// Все значения попадают в DOM только через textContent.
(() => {
    "use strict";

    const endpoints = {
        requests: "/api/requests",
        sessions: "/api/sessions",
        audit: "/api/journal"
    };
    const errorIds = {
        requests: "requests-error",
        sessions: "sessions-error",
        audit: "journal-error"
    };
    const requestStatuses = {
        draft: "черновик",
        approved: "одобрена",
        applied: "исполнена",
        rejected: "отклонена"
    };
    const sessionStatuses = {
        in_progress: "идёт",
        finished: "завершён"
    };

    const state = {
        requests: [],
        sessions: [],
        journal: { valid: true, entries: [], error: "" }
    };
    let activePage = "dashboard";
    let pageSerial = 0;
    let dashboardSerial = 0;
    let lastPageLoad = 0;
    let lastDashboardLoad = 0;

    function byId(id) {
        return document.getElementById(id);
    }

    function setText(id, value) {
        const element = byId(id);
        if (element) {
            element.textContent = value;
        }
    }

    function setClass(id, className) {
        const element = byId(id);
        if (element) {
            element.className = className;
        }
    }

    function value(id) {
        const element = byId(id);
        return element ? element.value.trim() : "";
    }

    async function fetchJSON(url) {
        const response = await fetch(url);
        if (!response.ok) {
            throw new Error(`HTTP ${response.status}`);
        }
        return response.json();
    }

    function formatTime(isoString) {
        if (!isoString || String(isoString).startsWith("0001-01-01")) {
            return "—";
        }
        const date = new Date(isoString);
        return Number.isNaN(date.getTime()) ? isoString : date.toLocaleString();
    }

    function clearError(page) {
        const box = byId(errorIds[page]);
        if (box) {
            box.hidden = true;
            box.textContent = "";
        }
    }

    function showError(page, message) {
        const box = byId(errorIds[page]);
        if (box) {
            box.textContent = message;
            box.hidden = false;
        }
        const prefix = page === "audit" ? "journal" : page;
        const empty = byId(`${prefix}-empty`);
        const wrap = byId(`${prefix}-wrap`);
        const body = byId(`${prefix}-body`);
        if (empty) empty.hidden = true;
        if (wrap) wrap.hidden = true;
        if (body) body.textContent = "";
    }

    function renderTable(prefix, rows, emptyTitle, emptyText) {
        const empty = byId(`${prefix}-empty`);
        const wrap = byId(`${prefix}-wrap`);
        const body = byId(`${prefix}-body`);
        if (!empty || !wrap || !body) {
            return;
        }

        const hasRows = rows.length > 0;
        empty.hidden = hasRows;
        wrap.hidden = !hasRows;
        body.textContent = "";
        if (!hasRows) {
            const title = empty.querySelector("strong");
            const description = empty.querySelector("span");
            if (title) title.textContent = emptyTitle;
            if (description) description.textContent = emptyText;
        }

        rows.forEach((values) => {
            const row = document.createElement("tr");
            values.forEach((value, index) => {
                const cell = document.createElement("td");
                cell.textContent = value === null || value === undefined || value === "" ? "—" : String(value);
                if (index === 0) cell.className = "results-path";
                row.appendChild(cell);
            });
            body.appendChild(row);
        });
    }

    function matches(item, query) {
        return !query || JSON.stringify(item).toLowerCase().includes(query);
    }

    function renderRequests() {
        const query = value("requests-filter").toLowerCase();
        const status = value("requests-status");
        const items = state.requests.filter((request) =>
            matches(request, query) && (!status || request.status === status)
        );
        const rows = items.map((request) => [
            request.id,
            request.server,
            requestStatuses[request.status] || request.status,
            Array.isArray(request.changes) ? request.changes.length : 0,
            formatTime(request.created_at),
            request.description
        ]);
        renderTable(
            "requests",
            rows,
            state.requests.length ? "Ничего не найдено" : "Заявок пока нет",
            state.requests.length ? "Измените фильтр." : "Создайте заявку через CLI: changeproof request create …"
        );
        setText("requests-count", `${items.length} из ${state.requests.length}`);
    }

    function renderSessions() {
        const query = value("sessions-filter").toLowerCase();
        const status = value("sessions-status");
        const items = state.sessions.filter((workSession) =>
            matches(workSession, query) && (!status || workSession.status === status)
        );
        const rows = items.map((workSession) => [
            workSession.id,
            workSession.server,
            sessionStatuses[workSession.status] || workSession.status,
            formatTime(workSession.started_at),
            formatTime(workSession.finished_at)
        ]);
        renderTable(
            "sessions",
            rows,
            state.sessions.length ? "Ничего не найдено" : "Сессий пока нет",
            state.sessions.length ? "Измените фильтр." : "Начните сеанс через CLI: changeproof session start …"
        );
        setText("sessions-count", `${items.length} из ${state.sessions.length}`);
    }

    function renderJournal() {
        const journal = state.journal;
        const valid = journal.valid !== false;
        setText("journal-validity", valid ? "Цепочка цела" : "Цепочка нарушена");
        setClass("journal-validity", `state ${valid ? "state-online" : "state-error"}`);
        if (!valid) {
            showError("audit", journal.error || "Журнал повреждён");
            setText("journal-count", "данные недоступны");
            return;
        }

        clearError("audit");
        const query = value("journal-filter").toLowerCase();
        const entries = journal.entries.filter((entry) => matches(entry, query));
        const rows = entries.map((entry) => [
            entry.seq,
            formatTime(entry.time),
            entry.action,
            entry.details,
            entry.hash ? `${entry.hash.substring(0, 12)}…` : ""
        ]);
        renderTable(
            "journal",
            rows,
            journal.entries.length ? "Ничего не найдено" : "Журнал пока пуст",
            journal.entries.length ? "Измените фильтр." : "Действия session и request появятся здесь автоматически."
        );
        setText("journal-count", `${entries.length} из ${journal.entries.length}`);
    }

    function renderPage(page) {
        if (page === "requests") renderRequests();
        if (page === "sessions") renderSessions();
        if (page === "audit") renderJournal();
    }

    function updateSummary() {
        setText("summary-sessions", String(state.sessions.length));
        setText("summary-requests", String(state.requests.length));
        const valid = state.journal.valid !== false;
        setText("summary-journal", valid ? String(state.journal.entries.length) : "!");
        setText("summary-journal-note", valid ? "цепочка цела" : (state.journal.error || "журнал повреждён"));
    }

    async function loadPage(page, force) {
        const endpoint = endpoints[page];
        if (!endpoint) return;
        const now = Date.now();
        if (!force && now - lastPageLoad < 5000) return;
        lastPageLoad = now;
        const serial = ++pageSerial;
        try {
            const data = await fetchJSON(endpoint);
            if (serial !== pageSerial || activePage !== page) return;
            if (page === "requests") state.requests = Array.isArray(data.requests) ? data.requests : [];
            if (page === "sessions") state.sessions = Array.isArray(data.sessions) ? data.sessions : [];
            if (page === "audit") {
                state.journal = {
                    valid: data.valid !== false,
                    entries: Array.isArray(data.entries) ? data.entries : [],
                    error: data.error || ""
                };
            }
            clearError(page);
            renderPage(page);
            updateSummary();
        } catch (error) {
            if (serial === pageSerial && activePage === page) {
                showError(page, `Не удалось загрузить данные: ${error.message}`);
            }
        }
    }

    async function loadDashboard(force) {
        const now = Date.now();
        if (!force && now - lastDashboardLoad < 10000) return;
        lastDashboardLoad = now;
        const serial = ++dashboardSerial;
        try {
            const [requests, sessions, journal] = await Promise.all([
                fetchJSON(endpoints.requests),
                fetchJSON(endpoints.sessions),
                fetchJSON(endpoints.audit)
            ]);
            if (serial !== dashboardSerial) return;
            state.requests = Array.isArray(requests.requests) ? requests.requests : [];
            state.sessions = Array.isArray(sessions.sessions) ? sessions.sessions : [];
            state.journal = {
                valid: journal.valid !== false,
                entries: Array.isArray(journal.entries) ? journal.entries : [],
                error: journal.error || ""
            };
            updateSummary();
        } catch (error) {
            setText("summary-journal-note", `Ошибка загрузки: ${error.message}`);
        }
    }

    function showPage(page) {
        // Отменяем ответы, начатые для другой вкладки: они могут быть
        // устаревшими и перезаписать более свежие данные текущего раздела.
        dashboardSerial += 1;
        pageSerial += 1;
        activePage = page;
        if (endpoints[page]) {
            loadPage(page, true);
        } else if (page === "dashboard") {
            loadDashboard(true);
        }
    }

    async function refreshActive() {
        if (endpoints[activePage]) {
            await loadPage(activePage, false);
        } else if (activePage === "dashboard") {
            await loadDashboard(false);
        }
    }

    function exportJSON(page) {
        let payload;
        if (page === "requests") payload = { requests: state.requests };
        if (page === "sessions") payload = { sessions: state.sessions };
        if (page === "audit") payload = state.journal;
        if (!payload) return;

        const blob = new Blob([JSON.stringify(payload, null, 2)], { type: "application/json" });
        const url = URL.createObjectURL(blob);
        const link = document.createElement("a");
        link.href = url;
        link.download = `changeproof-${page}.json`;
        document.body.appendChild(link);
        link.click();
        link.remove();
        setTimeout(() => URL.revokeObjectURL(url), 0);
    }

    function bindControls() {
        ["requests", "sessions", "audit"].forEach((page) => {
            const filter = byId(`${page === "audit" ? "journal" : page}-filter`);
            if (filter) filter.addEventListener("input", () => renderPage(page));
            const status = byId(`${page}-status`);
            if (status) status.addEventListener("change", () => renderPage(page));
            const refresh = byId(`${page}-refresh`);
            if (refresh) refresh.addEventListener("click", () => loadPage(page, true));
            const exportButton = byId(`${page}-export`);
            if (exportButton) exportButton.addEventListener("click", () => exportJSON(page));
        });
        const dashboardRefresh = byId("dashboard-refresh");
        if (dashboardRefresh) dashboardRefresh.addEventListener("click", () => loadDashboard(true));
    }

    window.ChangeProofWorkspace = { showPage, refreshActive, loadDashboard };
    if (document.readyState === "loading") {
        document.addEventListener("DOMContentLoaded", bindControls);
    } else {
        bindControls();
    }
    loadDashboard(true);
})();
