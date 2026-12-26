// Живая панель ChangeProof: опрос /api/status и /api/check/results,
// запуск проверок через POST /api/check. Динамические значения вставляются
// только через textContent — innerHTML с данными API не используется.

const REFRESH_INTERVAL_MS = 3000;

const navigationItems = document.querySelectorAll(".nav-item");
const pageSections = document.querySelectorAll(".page-section");
const currentSection = document.getElementById("current-section");
let activePage = "dashboard";

const sectionNames = {
    dashboard: "Главная панель",
    servers: "Серверы",
    requests: "Запросы на изменения",
    sessions: "Рабочие сессии",
    verification: "Проверка изменений",
    watch: "Наблюдение",
    audit: "Журнал действий",
    settings: "Настройки"
};

navigationItems.forEach((item) => {
    item.addEventListener("click", () => {
        const pageName = item.dataset.page;

        navigationItems.forEach((navItem) => {
            navItem.classList.remove("active");
        });

        pageSections.forEach((section) => {
            section.classList.remove("active");
        });

        item.classList.add("active");

        const selectedPage = document.getElementById(`page-${pageName}`);

        if (selectedPage) {
            selectedPage.classList.add("active");
        }

        currentSection.textContent = sectionNames[pageName] || "Раздел";
        activePage = pageName;
        refreshWorkspacePage(pageName, true);
    });
});

const statusBadgeClasses = {
    MATCHED: "badge--ok",
    CHANGED: "badge--alert",
    MISSING: "badge--alert",
    UNEXPECTED: "badge--alert",
    UNEXPECTED_DIRECTORY: "badge--alert",
    DIRECTORY_MISSING: "badge--alert",
    UNEXPECTED_SYMLINK: "badge--alert",
    SYMLINK_CHANGED: "badge--alert",
    INCONCLUSIVE: "badge--warn"
};

const chipDefinitions = [
    { key: "matched", label: "Без изменений", tone: "ok" },
    { key: "changed", label: "Изменено", tone: "alert" },
    { key: "missing", label: "Отсутствует", tone: "alert" },
    { key: "unexpected", label: "Новые файлы", tone: "alert" },
    { key: "unexpected_directory", label: "Новые директории", tone: "alert" },
    { key: "unexpected_symlink", label: "Новые symlink", tone: "alert" },
    { key: "symlink_changed", label: "Symlink изменены", tone: "alert" },
    { key: "directory_missing", label: "Директории отсутствуют", tone: "alert" },
    { key: "inconclusive", label: "Не проверено", tone: "warn" }
];

let lastCheckedAt = null;
let checkButtonBusy = false;

function setText(elementId, value) {
    const element = document.getElementById(elementId);
    if (element) {
        element.textContent = value;
    }
}

function setElementClass(elementId, className) {
    const element = document.getElementById(elementId);
    if (element) {
        element.className = className;
    }
}

async function fetchJSON(url, options) {
    const response = await fetch(url, options);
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
    if (Number.isNaN(date.getTime())) {
        return isoString;
    }
    return date.toLocaleString();
}

// «12 с назад» — время последнего события глазами пользователя,
// а не только absolute-строкой.
function timeAgo(isoString) {
    if (!isoString) {
        return "";
    }
    const date = new Date(isoString);
    if (Number.isNaN(date.getTime())) {
        return "";
    }
    const seconds = Math.max(0, Math.floor((Date.now() - date.getTime()) / 1000));
    if (seconds < 10) {
        return "только что";
    }
    if (seconds < 60) {
        return `${seconds} с назад`;
    }
    if (seconds < 3600) {
        return `${Math.floor(seconds / 60)} мин назад`;
    }
    if (seconds < 86400) {
        return `${Math.floor(seconds / 3600)} ч назад`;
    }
    return `${Math.floor(seconds / 86400)} дн назад`;
}

function formatUptime(totalSeconds) {
    if (typeof totalSeconds !== "number" || Number.isNaN(totalSeconds)) {
        return "—";
    }
    const seconds = Math.max(0, Math.floor(totalSeconds));
    const hours = Math.floor(seconds / 3600);
    const minutes = Math.floor((seconds % 3600) / 60);
    const rest = seconds % 60;
    if (hours > 0) {
        return `${hours} ч ${minutes} мин`;
    }
    if (minutes > 0) {
        return `${minutes} мин ${rest} с`;
    }
    return `${rest} с`;
}

function formatBytes(totalBytes) {
    if (typeof totalBytes !== "number" || Number.isNaN(totalBytes)) {
        return "—";
    }
    if (totalBytes < 1024) {
        return `${totalBytes} Б`;
    }
    const units = ["КиБ", "МиБ", "ГиБ", "ТиБ"];
    let value = totalBytes;
    let unitIndex = -1;
    do {
        value /= 1024;
        unitIndex += 1;
    } while (value >= 1024 && unitIndex < units.length - 1);
    return `${value.toFixed(1)} ${units[unitIndex]}`;
}

function setConnection(online) {
    if (online) {
        setText("connection-label", "Локальная система");
        setElementClass("connection-dot", "status-dot");
    } else {
        setText("connection-label", "Нет связи с ядром");
        setElementClass("connection-dot", "status-dot status-dot--offline");
    }
}

function renderCheckState(running) {
    const stateText = running ? "Проверка выполняется…" : "Готово";
    setText("check-state", stateText);
    setText("check-state-page", stateText);

    const runButtons = ["run-check", "run-check-page"];
    runButtons.forEach((buttonId) => {
        const button = document.getElementById(buttonId);
        if (button) {
            button.disabled = checkButtonBusy || running;
        }
    });
}

function renderSignature(signatureVerified, signatureNote) {
    const note = signatureNote || (signatureVerified ? "Подпись корректна" : "Не проверена");
    const tone = signatureVerified ? "state-online" : "state-pending";

    setText("check-signature", note);
    setText("check-signature-page", note);
    setElementClass("check-signature", `state ${tone}`);
    setElementClass("check-signature-page", `state ${tone}`);
}

function renderChips(summary, suffix) {
    const container = document.getElementById(`check-chips${suffix}`);
    if (!container) {
        return;
    }
    container.textContent = "";

    chipDefinitions.forEach((definition) => {
        const count = summary && typeof summary[definition.key] === "number" ? summary[definition.key] : 0;
        const chip = document.createElement("span");
        chip.className = `chip chip--${definition.tone}`;
        chip.textContent = `${definition.label}: ${count}`;
        container.appendChild(chip);
    });
}

function renderResults(outcome, suffix) {
    const emptyState = document.getElementById(`results-empty${suffix}`);
    const resultsWrap = document.getElementById(`results-wrap${suffix}`);
    const tableBody = document.getElementById(`results-body${suffix}`);

    if (!emptyState || !resultsWrap || !tableBody) {
        return;
    }

    const hasResults = outcome && Array.isArray(outcome.results) && outcome.results.length > 0;

    if (!hasResults) {
        resultsWrap.hidden = true;
        emptyState.hidden = false;
        tableBody.textContent = "";
        return;
    }

    emptyState.hidden = true;
    resultsWrap.hidden = false;
    tableBody.textContent = "";

    outcome.results.forEach((result) => {
        const row = document.createElement("tr");

        const pathCell = document.createElement("td");
        pathCell.textContent = result.file_path || "";
        pathCell.className = "results-path";

        const statusCell = document.createElement("td");
        const badge = document.createElement("span");
        badge.className = `badge ${statusBadgeClasses[result.status] || "badge--warn"}`;
        badge.textContent = result.status || "";
        statusCell.appendChild(badge);

        const messageCell = document.createElement("td");
        messageCell.textContent = result.message || "";

        row.appendChild(pathCell);
        row.appendChild(statusCell);
        row.appendChild(messageCell);
        tableBody.appendChild(row);
    });
}

function renderStatus(status) {
    const baseline = status.baseline || {};
    const host = status.host || {};

    setText("stat-files", baseline.exists ? String(baseline.files) : "—");
    setText("stat-directories", baseline.exists ? String(baseline.directories) : "—");
    setText("stat-symlinks", baseline.exists ? String(baseline.symlinks) : "—");

    if (baseline.error) {
        setText("stat-last-note", baseline.error);
    } else if (!baseline.exists) {
        setText("stat-last-note", "Baseline не найден — выполните snapshot");
    }

    setText("baseline-root", baseline.root_path || "—");
    setText("baseline-created", baseline.created_at ? formatTime(baseline.created_at) : "—");
    setText("baseline-size", baseline.exists ? formatBytes(baseline.total_size_bytes) : "—");

    setText("row-hostname", host.hostname || "—");
    setText("row-hostname-top", host.hostname || "Локальный пользователь");
    setText("row-os", host.os || "—");
    setText("row-osversion", host.os_version || "—");
    setText("row-arch", host.architecture || "—");
    setText("row-version", status.version || "—");
    setText("settings-version", status.version || "—");
    setText("row-uptime", formatUptime(status.uptime_seconds));

    const lastCheck = status.last_check;
    if (lastCheck) {
        setText("stat-last-check", formatTime(lastCheck.checked_at));
        document.getElementById("stat-last-check").title = "Проверка выполнялась " + timeAgo(lastCheck.checked_at);
        const deviationCount =
            (lastCheck.summary.changed || 0) +
            (lastCheck.summary.missing || 0) +
            (lastCheck.summary.unexpected || 0) +
            (lastCheck.summary.unexpected_directory || 0) +
            (lastCheck.summary.unexpected_symlink || 0) +
            (lastCheck.summary.symlink_changed || 0) +
            (lastCheck.summary.directory_missing || 0);
        if (!lastCheck.error && deviationCount === 0) {
            setText("stat-last-note", "Отклонений не обнаружено");
        } else if (!lastCheck.error) {
            setText("stat-last-note", `Отклонений: ${deviationCount}`);
        } else {
            setText("stat-last-note", lastCheck.error);
        }
        renderSignature(lastCheck.signature_verified, lastCheck.signature_note);
        renderChips(lastCheck.summary, "");
        renderChips(lastCheck.summary, "-page");
        renderCheckState(status.check_running);
    } else {
        setText("stat-last-check", "—");
        setText("check-signature", "Не проверена");
        setText("check-signature-page", "Не проверена");
        renderCheckState(status.check_running);
    }
}

async function refresh() {
    let status;
    try {
        status = await fetchJSON("/api/status");
        setConnection(true);
    } catch (error) {
        setConnection(false);
        return;
    }

    renderStatus(status);
    await refreshWorkspacePage(activePage, false);

    const checkedAt = status.last_check ? status.last_check.checked_at : null;
    if (checkedAt === lastCheckedAt) {
        return;
    }
    lastCheckedAt = checkedAt;

    try {
        const results = await fetchJSON("/api/check/results");
        if (results.last_check) {
            renderResults(results.last_check, "");
            renderResults(results.last_check, "-page");
            renderCheckState(results.running);
        } else {
            renderResults(null, "");
            renderResults(null, "-page");
        }
    } catch (error) {
        // результаты подтянутся на следующем опросе
    }

    await refreshWatch();
}

async function runCheck() {
    if (checkButtonBusy) {
        return;
    }
    checkButtonBusy = true;
    renderCheckState(true);

    try {
        await fetchJSON("/api/check", { method: "POST" });
    } catch (error) {
        // даже при ошибке обновим состояние по опросу
    }

    checkButtonBusy = false;
    await refresh();
}

// ===== Наблюдение за папкой (backend — internal/web/watch.go) =====

const watchBadgeClasses = {
    ADDED: "badge--added",
    CHANGED: "badge--changed",
    REMOVED: "badge--removed"
};

function showWatchError(message) {
    const errorBox = document.getElementById("watch-error");
    if (!errorBox) {
        return;
    }
    errorBox.textContent = message;
    errorBox.hidden = false;
}

function hideWatchError() {
    const errorBox = document.getElementById("watch-error");
    if (errorBox) {
        errorBox.hidden = true;
    }
}

function renderWatch(report) {
    const emptyState = document.getElementById("watch-empty");
    const statusBox = document.getElementById("watch-status");
    const diffWrap = document.getElementById("watch-diff-wrap");
    const diffBody = document.getElementById("watch-diff-body");
    const chips = document.getElementById("watch-chips");
    const scanButton = document.getElementById("watch-scan");
    const stopButton = document.getElementById("watch-stop");

    if (!emptyState || !statusBox || !diffWrap || !diffBody || !chips) {
        return;
    }

    if (scanButton && stopButton) {
        scanButton.disabled = !report.watching || report.scanning;
        stopButton.disabled = !report.watching;
    }

    if (!report.watching) {
        emptyState.hidden = false;
        statusBox.hidden = true;
        diffWrap.hidden = true;
        chips.textContent = "";
        diffBody.textContent = "";
        if (report.error) {
            showWatchError(report.error);
        }
        return;
    }

    emptyState.hidden = true;
    statusBox.hidden = false;

    setText("watch-current-path", report.path || "—");
    setText("watch-last-scan", report.last_scan_at ? formatTime(report.last_scan_at) : "—");
    if (report.last_scan_at) {
        document.getElementById("watch-last-scan").title = "Скан выполнялся " + timeAgo(report.last_scan_at);
    }
    setText("watch-total-files", String(report.total_files));
    setText("watch-total-size", formatBytes(report.total_size_bytes));
    setText("watch-errors", String(report.scan_errors));

    chips.textContent = "";
    [
        { count: report.added_count, label: "Добавлено", tone: "ok" },
        { count: report.changed_count, label: "Изменено", tone: "warn" },
        { count: report.removed_count, label: "Удалено", tone: "alert" }
    ].forEach((definition) => {
        const chip = document.createElement("span");
        chip.className = `chip chip--${definition.tone}`;
        chip.textContent = `${definition.label}: ${definition.count}`;
        chips.appendChild(chip);
    });

    diffBody.textContent = "";
    const hasDiff = Array.isArray(report.diff) && report.diff.length > 0;
    diffWrap.hidden = !hasDiff;

    if (hasDiff) {
        report.diff.forEach((change) => {
            const row = document.createElement("tr");

            const pathCell = document.createElement("td");
            pathCell.textContent = change.path || "";
            pathCell.className = "results-path";

            const statusCell = document.createElement("td");
            const badge = document.createElement("span");
            badge.className = `badge ${watchBadgeClasses[change.status] || "badge--warn"}`;
            badge.textContent = change.status || "";
            statusCell.appendChild(badge);

            const sizeCell = document.createElement("td");
            sizeCell.textContent = formatBytes(change.size || 0);

            row.appendChild(pathCell);
            row.appendChild(statusCell);
            row.appendChild(sizeCell);
            diffBody.appendChild(row);
        });
    }
}

async function refreshWatch() {
    let report;
    try {
        report = await fetchJSON("/api/watch");
    } catch (error) {
        return; // ядро недоступно — индикатор связи обновит refresh()
    }
    renderWatch(report);
}

async function startWatch() {
    hideWatchError();

    const pathInput = document.getElementById("watch-path");
    const path = pathInput ? pathInput.value.trim() : "";
    if (!path) {
        showWatchError("Укажите путь к папке");
        return;
    }

    try {
        const response = await fetch("/api/watch", {
            method: "POST",
            headers: { "Content-Type": "application/json" },
            body: JSON.stringify({ path: path })
        });
        const report = await response.json();
        renderWatch(report);
        if (!response.ok) {
            showWatchError(report.error || "Не удалось включить наблюдение");
        } else {
            // Путь запоминаем: при следующем открытии панели не надо вводить заново.
            try {
                localStorage.setItem("changeproof-watch-path", path);
            } catch (storageError) {
                // приватный режим и т.п. — просто продолжаем без запоминания
            }
        }
    } catch (error) {
        showWatchError("Нет связи с ядром ChangeProof");
    }
}

async function scanWatchNow() {
    try {
        await fetchJSON("/api/watch/scan", { method: "POST" });
    } catch (error) {
        // результат появится при следующем опросе
    }
    await refreshWatch();
}

async function stopWatch() {
    try {
        await fetchJSON("/api/watch/stop", { method: "POST" });
    } catch (error) {
        // состояние обновится при следующем опросе
    }
    hideWatchError();
    await refreshWatch();
}

["watch-start"].forEach((buttonId) => {
    const button = document.getElementById(buttonId);
    if (button) {
        button.addEventListener("click", startWatch);
    }
});

["watch-scan"].forEach((buttonId) => {
    const button = document.getElementById(buttonId);
    if (button) {
        button.addEventListener("click", scanWatchNow);
    }
});

["watch-stop"].forEach((buttonId) => {
    const button = document.getElementById(buttonId);
    if (button) {
        button.addEventListener("click", stopWatch);
    }
});

// Путь, который пользователь вводил в прошлый раз, подставляем сразу.
try {
    const savedPath = localStorage.getItem("changeproof-watch-path");
    const pathInput = document.getElementById("watch-path");
    if (savedPath && pathInput && !pathInput.value) {
        pathInput.value = savedPath;
    }
} catch (storageError) {
    // нет доступа к localStorage — вводим вручную
}

// ===== Реальные данные CLI-хранилищ =====

const workspaceEndpoints = {
    requests: "/api/requests",
    sessions: "/api/sessions",
    audit: "/api/journal"
};
const workspaceErrorIds = {
    requests: "requests-error",
    sessions: "sessions-error",
    audit: "journal-error"
};
const requestStatusLabels = {
    draft: "черновик",
    approved: "одобрена",
    applied: "исполнена",
    rejected: "отклонена"
};
const sessionStatusLabels = {
    in_progress: "идёт",
    finished: "завершён"
};
let lastWorkspaceRefresh = 0;
let workspaceRequestSerial = 0;

function clearWorkspaceError(pageName) {
    const errorBox = document.getElementById(workspaceErrorIds[pageName]);
    if (errorBox) {
        errorBox.hidden = true;
        errorBox.textContent = "";
    }
}

function showWorkspaceError(pageName, message) {
    const errorBox = document.getElementById(workspaceErrorIds[pageName]);
    if (errorBox) {
        errorBox.textContent = message;
        errorBox.hidden = false;
    }

    const prefix = pageName === "audit" ? "journal" : pageName;
    const emptyState = document.getElementById(`${prefix}-empty`);
    const resultsWrap = document.getElementById(`${prefix}-wrap`);
    const tableBody = document.getElementById(`${prefix}-body`);
    if (emptyState) {
        emptyState.hidden = true;
    }
    if (resultsWrap) {
        resultsWrap.hidden = true;
    }
    if (tableBody) {
        tableBody.textContent = "";
    }
}

function renderWorkspaceTable(prefix, rows) {
    const emptyState = document.getElementById(`${prefix}-empty`);
    const resultsWrap = document.getElementById(`${prefix}-wrap`);
    const tableBody = document.getElementById(`${prefix}-body`);
    if (!emptyState || !resultsWrap || !tableBody) {
        return;
    }

    const hasRows = rows.length > 0;
    emptyState.hidden = hasRows;
    resultsWrap.hidden = !hasRows;
    tableBody.textContent = "";

    rows.forEach((values) => {
        const row = document.createElement("tr");
        values.forEach((value, index) => {
            const cell = document.createElement("td");
            cell.textContent = value === null || value === undefined || value === "" ? "—" : String(value);
            if (index === 0) {
                cell.className = "results-path";
            }
            row.appendChild(cell);
        });
        tableBody.appendChild(row);
    });
}

function renderRequests(data) {
    clearWorkspaceError("requests");
    const requests = Array.isArray(data.requests) ? data.requests : [];
    const rows = requests.map((request) => [
        request.id,
        request.server,
        requestStatusLabels[request.status] || request.status,
        Array.isArray(request.changes) ? request.changes.length : 0,
        formatTime(request.created_at),
        request.description
    ]);
    renderWorkspaceTable("requests", rows);
}

function renderSessions(data) {
    clearWorkspaceError("sessions");
    const sessions = Array.isArray(data.sessions) ? data.sessions : [];
    const rows = sessions.map((workSession) => [
        workSession.id,
        workSession.server,
        sessionStatusLabels[workSession.status] || workSession.status,
        formatTime(workSession.started_at),
        formatTime(workSession.finished_at)
    ]);
    renderWorkspaceTable("sessions", rows);
}

function renderJournal(data) {
    const valid = data.valid !== false;
    setText("journal-validity", valid ? "Цепочка цела" : "Цепочка нарушена");
    setElementClass("journal-validity", `state ${valid ? "state-online" : "state-pending"}`);

    if (!valid) {
        showWorkspaceError("audit", data.error || "Журнал повреждён");
        return;
    }

    clearWorkspaceError("audit");
    const entries = Array.isArray(data.entries) ? data.entries : [];
    const rows = entries.map((entry) => [
        entry.seq,
        formatTime(entry.time),
        entry.action,
        entry.details,
        entry.hash ? entry.hash.substring(0, 12) + "…" : ""
    ]);
    renderWorkspaceTable("journal", rows);
}

async function refreshWorkspacePage(pageName, force) {
    const endpoint = workspaceEndpoints[pageName];
    if (!endpoint) {
        return;
    }

    const now = Date.now();
    if (!force && now - lastWorkspaceRefresh < 5000) {
        return;
    }
    lastWorkspaceRefresh = now;
    const serial = ++workspaceRequestSerial;

    try {
        const data = await fetchJSON(endpoint);
        if (serial !== workspaceRequestSerial || activePage !== pageName) {
            return;
        }
        if (pageName === "requests") {
            renderRequests(data);
        } else if (pageName === "sessions") {
            renderSessions(data);
        } else if (pageName === "audit") {
            renderJournal(data);
        }
    } catch (error) {
        if (serial === workspaceRequestSerial && activePage === pageName) {
            showWorkspaceError(pageName, `Не удалось загрузить данные: ${error.message}`);
        }
    }
}

refresh();

// Пока вкладка спрятана, дёргать API незачем — при возврате обновляемся сразу.
let pollTimer = setInterval(refresh, REFRESH_INTERVAL_MS);

document.addEventListener("visibilitychange", () => {
    if (document.hidden) {
        clearInterval(pollTimer);
    } else {
        refresh();
        pollTimer = setInterval(refresh, REFRESH_INTERVAL_MS);
    }
});
