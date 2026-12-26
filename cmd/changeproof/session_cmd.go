package main

import (
	"flag"
	"fmt"
	"io"
	"runtime"
	"strings"
	"time"

	"changeproof/internal/comparison"
	"changeproof/internal/session"
)

// sessionUsage печатает справку по подкомандам session.
func sessionUsage(output io.Writer) {
	fmt.Fprintln(output, "Подкоманды session:")
	fmt.Fprintln(output, "  session start            — открыть сеанс настройки сервера")
	fmt.Fprintln(output, "  session status [ID]      — список сеансов или один сеанс")
	fmt.Fprintln(output, "  session capture ID       — снять настройки: before, expected, after")
	fmt.Fprintln(output, "  session compare ID       — сверить снимки с ожидаемым состоянием")
	fmt.Fprintln(output, "  session end ID           — завершить сеанс")
	fmt.Fprintln(output)
	fmt.Fprintln(output, "Параметры:")
	fmt.Fprintln(output, "  session start   --server (обязателен), --os, --dir")
	fmt.Fprintln(output, "  session status  --dir [ID]")
	fmt.Fprintln(output, "  session capture --phase before|expected|after (обязательна), --file (один или несколько), --dir")
	fmt.Fprintln(output, "  session compare --dir ID")
	fmt.Fprintln(output, "  session end     --dir ID")
	fmt.Fprintln(output)
	fmt.Fprintln(output, "Настройки читаются как плоский список «ключ=значение» (комментарии # и ; пропускаются).")
	fmt.Fprintln(output, "Коды выхода compare: 0 — фактическое состояние совпало с ожидаемым, 4 — есть отклонения.")
	fmt.Fprintln(output, "По умолчанию сеансы хранятся в каталоге sessions текущей директории.")
}

// runSession маршрутизирует подкоманды session start/status/capture/compare/end.
func runSession(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		sessionUsage(stderr)
		return 2
	}

	switch args[0] {
	case "start":
		return runSessionStart(args[1:], stdout, stderr)
	case "status":
		return runSessionStatus(args[1:], stdout, stderr)
	case "capture":
		return runSessionCapture(args[1:], stdout, stderr)
	case "compare":
		return runSessionCompare(args[1:], stdout, stderr)
	case "end":
		return runSessionEnd(args[1:], stdout, stderr)
	default:
		fmt.Fprintf(stderr, "неизвестная подкоманда session: %s\n", args[0])
		sessionUsage(stderr)
		return 2
	}
}

// sessionStoreFlags — общий флаг --dir для всех подкоманд session.
type sessionStoreFlags struct {
	Directory string
}

func addSessionStoreFlags(flags *flag.FlagSet, store *sessionStoreFlags) {
	flags.StringVar(&store.Directory, "dir", "sessions", "Каталог хранения сеансов")
}

// runSessionStart открывает новый сеанс настройки: запись с уникальным
// идентификатором сохраняется в каталог сеансов в статусе in_progress.
func runSessionStart(args []string, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("session start", flag.ContinueOnError)
	flags.SetOutput(stderr)

	var store sessionStoreFlags
	var targetServer, targetOS string
	addSessionStoreFlags(flags, &store)
	flags.StringVar(&targetServer, "server", "", "Имя сервера (обязательно)")
	flags.StringVar(&targetOS, "os", runtime.GOOS, "ОС сервера: linux или windows (по умолчанию — текущая)")
	if err := flags.Parse(args); err != nil {
		return 2
	}
	if strings.TrimSpace(targetServer) == "" {
		fmt.Fprintln(stderr, "укажите имя сервера: --server web-01")
		return 2
	}

	workSession := session.WorkSession{
		ID:        session.NewID(time.Now()),
		Server:    targetServer,
		OS:        targetOS,
		Status:    session.StatusInProgress,
		StartedAt: time.Now().UTC(),
	}
	if err := session.NewStore(store.Directory).Save(workSession); err != nil {
		fmt.Fprintf(stderr, "Ошибка создания сеанса: %v\n", err)
		return 1
	}

	fmt.Fprintln(stdout, "Сеанс настройки открыт.")
	fmt.Fprintf(stdout, "  ID:      %s\n", workSession.ID)
	fmt.Fprintf(stdout, "  Сервер:  %s\n", workSession.Server)
	fmt.Fprintf(stdout, "  ОС:      %s\n", workSession.OS)
	fmt.Fprintf(stdout, "  Каталог: %s\n", store.Directory)
	fmt.Fprintf(stdout, "Завершить: changeproof session end %s\n", workSession.ID)
	appendJournalAction(stderr, "session.start", workSession.ID+" на "+workSession.Server)
	return 0
}

// runSessionStatus показывает список сеансов (новые сверху) или один сеанс.
func runSessionStatus(args []string, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("session status", flag.ContinueOnError)
	flags.SetOutput(stderr)

	var store sessionStoreFlags
	addSessionStoreFlags(flags, &store)
	if err := flags.Parse(args); err != nil {
		return 2
	}

	sessionStore := session.NewStore(store.Directory)
	remaining := flags.Args()
	if len(remaining) == 0 {
		sessions, err := sessionStore.List()
		if err != nil {
			fmt.Fprintf(stderr, "Ошибка чтения сеансов: %v\n", err)
			return 1
		}
		if len(sessions) == 0 {
			fmt.Fprintln(stdout, "Сеансов пока нет. Создать: changeproof session start --server web-01")
			return 0
		}
		fmt.Fprintf(stdout, "%-26s %-16s %-8s %-12s %s\n", "ID", "СЕРВЕР", "ОС", "СТАТУС", "СТАРТ")
		for _, workSession := range sessions {
			fmt.Fprintf(stdout, "%-26s %-16s %-8s %-12s %s\n",
				workSession.ID,
				workSession.Server,
				workSession.OS,
				sessionStatusLabel(workSession),
				workSession.StartedAt.Format("02.01.2006 15:04"),
			)
		}
		return 0
	}
	if len(remaining) > 1 {
		fmt.Fprintln(stderr, "status принимает один идентификатор: session status <ID>")
		return 2
	}

	workSession, err := sessionStore.Load(remaining[0])
	if err != nil {
		fmt.Fprintf(stderr, "Ошибка чтения сеанса: %v\n", err)
		return 1
	}

	fmt.Fprintln(stdout, "Сеанс настройки")
	fmt.Fprintf(stdout, "  ID:        %s\n", workSession.ID)
	fmt.Fprintf(stdout, "  Сервер:    %s\n", workSession.Server)
	fmt.Fprintf(stdout, "  ОС:        %s\n", workSession.OS)
	fmt.Fprintf(stdout, "  Статус:    %s\n", sessionStatusLabel(workSession))
	fmt.Fprintf(stdout, "  Старт:     %s\n", workSession.StartedAt.Format("02.01.2006 15:04:05"))
	if !workSession.FinishedAt.IsZero() {
		fmt.Fprintf(stdout, "  Завершён:  %s\n", workSession.FinishedAt.Format("02.01.2006 15:04:05"))
	}
	before, beforeErr := sessionStore.LoadSnapshot(workSession.ID, session.PhaseBefore)
	expected, expectedErr := sessionStore.LoadSnapshot(workSession.ID, session.PhaseExpected)
	after, afterErr := sessionStore.LoadSnapshot(workSession.ID, session.PhaseAfter)
	fmt.Fprintf(stdout, "  Снимок «до»:       %s\n", snapshotSummaryLine(before, beforeErr))
	fmt.Fprintf(stdout, "  Снимок «ожидалось»: %s\n", snapshotSummaryLine(expected, expectedErr))
	fmt.Fprintf(stdout, "  Снимок «после»:     %s\n", snapshotSummaryLine(after, afterErr))
	return 0
}

// snapshotSummaryLine описывает состояние снимка одной строкой.
func snapshotSummaryLine(snapshot session.Snapshot, err error) string {
	if err != nil {
		return "ещё не снят"
	}
	return fmt.Sprintf("%d настроек (снят %s)", len(snapshot.Values), snapshot.CreatedAt.Format("02.01.2006 15:04"))
}

// runSessionCompare сверяет снимки сеанса: «до», ожидаемое, «после».
// Сравнение делает internal/comparison; отклонения (NOT_APPLIED,
// UNEXPECTED, INCONCLUSIVE) дают код выхода 4.
func runSessionCompare(args []string, stdout, stderr io.Writer) int {
	sessionID := ""
	if len(args) > 0 && !strings.HasPrefix(args[0], "-") {
		sessionID = args[0]
		args = args[1:]
	}

	flags := flag.NewFlagSet("session compare", flag.ContinueOnError)
	flags.SetOutput(stderr)

	var store sessionStoreFlags
	addSessionStoreFlags(flags, &store)
	if err := flags.Parse(args); err != nil {
		return 2
	}

	remaining := flags.Args()
	if sessionID != "" {
		if len(remaining) != 0 {
			fmt.Fprintln(stderr, "идентификатор указан дважды: до флагов и после них")
			return 2
		}
	} else {
		if len(remaining) != 1 {
			fmt.Fprintln(stderr, "укажите идентификатор: session compare <ID>")
			return 2
		}
		sessionID = remaining[0]
	}

	sessionStore := session.NewStore(store.Directory)
	if _, err := sessionStore.Load(sessionID); err != nil {
		fmt.Fprintf(stderr, "Ошибка чтения сеанса: %v\n", err)
		return 1
	}

	before, err := sessionStore.LoadSnapshot(sessionID, session.PhaseBefore)
	if err != nil {
		fmt.Fprintf(stderr, "Ошибка снимка: %v\n", err)
		return 1
	}
	expected, err := sessionStore.LoadSnapshot(sessionID, session.PhaseExpected)
	if err != nil {
		fmt.Fprintf(stderr, "Ошибка снимка: %v (снимите: session capture %s --phase expected --file …)\n", err, sessionID)
		return 1
	}
	after, err := sessionStore.LoadSnapshot(sessionID, session.PhaseAfter)
	if err != nil {
		fmt.Fprintf(stderr, "Ошибка снимка: %v\n", err)
		return 1
	}

	results := comparison.CompareStates(before,
		session.ExpectedState{SessionID: sessionID, Values: expected.Values}, after)

	fmt.Fprintf(stdout, "%-24s %-13s %-13s %-13s %s\n", "НАСТРОЙКА", "БЫЛО", "ОЖИДАЛОСЬ", "СТАЛО", "СТАТУС")
	counts := make(map[string]int)
	for _, result := range results {
		fmt.Fprintf(stdout, "%-24s %-13s %-13s %-13s %s\n",
			truncateColumn(result.Setting, 24),
			truncateColumn(result.Before, 13),
			truncateColumn(result.Expected, 13),
			truncateColumn(result.After, 13),
			result.Status,
		)
		counts[result.Status]++
	}

	fmt.Fprintln(stdout)
	for _, status := range []string{comparison.StatusMatched, comparison.StatusNotApplied, comparison.StatusUnexpected, comparison.StatusInconclusive} {
		if counts[status] > 0 {
			fmt.Fprintf(stdout, "%-14s %d\n", status, counts[status])
		}
	}

	if counts[comparison.StatusNotApplied]+counts[comparison.StatusUnexpected]+counts[comparison.StatusInconclusive] > 0 {
		appendJournalAction(stderr, "session.compare", sessionID+": отклонения "+fmt.Sprintf("%d", counts[comparison.StatusNotApplied]+counts[comparison.StatusUnexpected]+counts[comparison.StatusInconclusive]))
		return 4
	}
	appendJournalAction(stderr, "session.compare", sessionID+": без отклонений")
	return 0
}

// truncateColumn обрезает значение под ширину колонки таблицы.
func truncateColumn(value string, maxWidth int) string {
	runes := []rune(value)
	if len(runes) <= maxWidth {
		return value
	}
	if maxWidth > 1 {
		return string(runes[:maxWidth-1]) + "…"
	}
	return string(runes[:maxWidth])
}

// fileListFlags накапливает повторяющиеся значения --file.
type fileListFlags []string

func (files *fileListFlags) String() string { return strings.Join(*files, ", ") }

func (files *fileListFlags) Set(value string) error {
	*files = append(*files, value)
	return nil
}

// runSessionCapture снимает настройки сеанса в фазу «до»/«после».
// Снимок хранится рядом с сеансом и позже сравнивается командой
// session compare. Идентификатор можно писать до или после флагов.
func runSessionCapture(args []string, stdout, stderr io.Writer) int {
	sessionID := ""
	if len(args) > 0 && !strings.HasPrefix(args[0], "-") {
		sessionID = args[0]
		args = args[1:]
	}

	flags := flag.NewFlagSet("session capture", flag.ContinueOnError)
	flags.SetOutput(stderr)

	var store sessionStoreFlags
	var phase string
	var files fileListFlags
	addSessionStoreFlags(flags, &store)
	flags.StringVar(&phase, "phase", "", "Фаза снимка: before или after (обязательна)")
	flags.Var(&files, "file", "Файл настроек «ключ=значение» (можно указывать несколько раз)")
	if err := flags.Parse(args); err != nil {
		return 2
	}

	remaining := flags.Args()
	if sessionID != "" {
		if len(remaining) != 0 {
			fmt.Fprintln(stderr, "идентификатор указан дважды: до флагов и после них")
			return 2
		}
	} else {
		if len(remaining) != 1 {
			fmt.Fprintln(stderr, "укажите идентификатор: session capture <ID> --phase before|after --file путь")
			return 2
		}
		sessionID = remaining[0]
	}
	if phase == "" {
		fmt.Fprintln(stderr, "укажите фазу снимка: --phase before или --phase after")
		return 2
	}
	if len(files) == 0 {
		fmt.Fprintln(stderr, "укажите файлы настроек: --file путь (можно несколько раз)")
		return 2
	}

	snapshot, err := session.NewStore(store.Directory).CaptureValues(sessionID, phase, files)
	if err != nil {
		fmt.Fprintf(stderr, "Ошибка снимка: %v\n", err)
		return 1
	}

	phaseLabel := "«до»"
	switch phase {
	case session.PhaseExpected:
		phaseLabel = "«ожидаемое»"
	case session.PhaseAfter:
		phaseLabel = "«после»"
	}
	fmt.Fprintf(stdout, "Снимок %s сохранён: %d настроек из %d файлов.\n", phaseLabel, len(snapshot.Values), len(files))
	if phase == session.PhaseBefore {
		fmt.Fprintln(stdout, "Снимите ожидаемое состояние: changeproof session capture <ID> --phase expected --file …")
	} else if phase == session.PhaseAfter {
		fmt.Fprintln(stdout, "Сравнить: changeproof session compare <ID>")
	}
	appendJournalAction(stderr, "session.capture", sessionID+" фаза "+phase+" ("+fmt.Sprintf("%d настроек", len(snapshot.Values))+")")
	return 0
}

// runSessionEnd завершает активный сеанс. Идентификатор можно писать
// до или после флагов.
func runSessionEnd(args []string, stdout, stderr io.Writer) int {
	sessionID := ""
	if len(args) > 0 && !strings.HasPrefix(args[0], "-") {
		sessionID = args[0]
		args = args[1:]
	}

	flags := flag.NewFlagSet("session end", flag.ContinueOnError)
	flags.SetOutput(stderr)

	var store sessionStoreFlags
	addSessionStoreFlags(flags, &store)
	if err := flags.Parse(args); err != nil {
		return 2
	}

	remaining := flags.Args()
	if sessionID != "" {
		if len(remaining) != 0 {
			fmt.Fprintln(stderr, "идентификатор указан дважды: до флагов и после них")
			return 2
		}
	} else {
		if len(remaining) != 1 {
			fmt.Fprintln(stderr, "укажите идентификатор: session end <ID>")
			return 2
		}
		sessionID = remaining[0]
	}

	if err := session.NewStore(store.Directory).Finish(sessionID, time.Now().UTC()); err != nil {
		fmt.Fprintf(stderr, "Ошибка завершения сеанса: %v\n", err)
		return 1
	}
	fmt.Fprintf(stdout, "Сеанс %s завершён.\n", sessionID)
	appendJournalAction(stderr, "session.end", sessionID)
	return 0
}

// sessionStatusLabel переводит машинный статус в читаемый.
func sessionStatusLabel(workSession session.WorkSession) string {
	switch workSession.Status {
	case session.StatusInProgress:
		return "идёт"
	case session.StatusFinished:
		return "завершён"
	default:
		return workSession.Status
	}
}
