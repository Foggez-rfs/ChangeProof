package main

import (
	"flag"
	"fmt"
	"io"
	"runtime"
	"strings"
	"time"

	"changeproof/internal/session"
)

// sessionUsage печатает справку по подкомандам session.
func sessionUsage(output io.Writer) {
	fmt.Fprintln(output, "Подкоманды session:")
	fmt.Fprintln(output, "  session start            — открыть сеанс настройки сервера")
	fmt.Fprintln(output, "  session status [ID]      — список сеансов или один сеанс")
	fmt.Fprintln(output, "  session end ID           — завершить сеанс")
	fmt.Fprintln(output)
	fmt.Fprintln(output, "Параметры:")
	fmt.Fprintln(output, "  session start  --server (обязателен), --os, --dir")
	fmt.Fprintln(output, "  session status --dir [ID]")
	fmt.Fprintln(output, "  session end    --dir ID")
	fmt.Fprintln(output)
	fmt.Fprintln(output, "По умолчанию сеансы хранятся в каталоге sessions текущей директории.")
}

// runSession маршрутизирует подкоманды session start/status/end.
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
	return 0
}

// runSessionEnd завершает активный сеанс.
func runSessionEnd(args []string, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("session end", flag.ContinueOnError)
	flags.SetOutput(stderr)

	var store sessionStoreFlags
	addSessionStoreFlags(flags, &store)
	if err := flags.Parse(args); err != nil {
		return 2
	}
	remaining := flags.Args()
	if len(remaining) != 1 {
		fmt.Fprintln(stderr, "укажите идентификатор: session end <ID>")
		return 2
	}

	if err := session.NewStore(store.Directory).Finish(remaining[0], time.Now().UTC()); err != nil {
		fmt.Fprintf(stderr, "Ошибка завершения сеанса: %v\n", err)
		return 1
	}
	fmt.Fprintf(stdout, "Сеанс %s завершён.\n", remaining[0])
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
