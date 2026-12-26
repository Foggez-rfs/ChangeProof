package main

import (
	"flag"
	"fmt"
	"io"
	"strings"
	"time"

	"changeproof/internal/changes"
	"changeproof/internal/session"
)

func requestUsage(output io.Writer) {
	fmt.Fprintln(output, "Подкоманды request:")
	fmt.Fprintln(output, "  request create        — создать заявку на изменение конфигурации")
	fmt.Fprintln(output, "  request list          — список заявок")
	fmt.Fprintln(output, "  request show ID       — детали заявки")
	fmt.Fprintln(output, "  request approve ID    — одобрить заявку")
	fmt.Fprintln(output, "  request reject ID     — отклонить заявку (с причиной)")
	fmt.Fprintln(output, "  request apply ID      — пометить исполненной")
	fmt.Fprintln(output, "  request link ID       — связать заявку с сеансом настройки")
	fmt.Fprintln(output)
	fmt.Fprintln(output, "Параметры:")
	fmt.Fprintln(output, "  request create --server (обязателен), --description (обязательна),")
	fmt.Fprintln(output, "                 --change \"ключ=было=станет\" (один или несколько), --dir")
	fmt.Fprintln(output, "  request reject  --reason причина (обязательна)")
	fmt.Fprintln(output, "  request link    --session ID_сеанса (обязателен), --sessions-dir")
	fmt.Fprintln(output)
	fmt.Fprintln(output, "По умолчанию заявки хранятся в каталоге requests, сеансы — в sessions.")
}

// runRequest маршрутизирует подкоманды request.
func runRequest(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		requestUsage(stderr)
		return 2
	}

	switch args[0] {
	case "create":
		return runRequestCreate(args[1:], stdout, stderr)
	case "list":
		return runRequestList(args[1:], stdout, stderr)
	case "show":
		return runRequestShow(args[1:], stdout, stderr)
	case "approve":
		return runRequestTransition(args[1:], stdout, stderr, "approve")
	case "reject":
		return runRequestReject(args[1:], stdout, stderr)
	case "apply":
		return runRequestTransition(args[1:], stdout, stderr, "apply")
	case "link":
		return runRequestLink(args[1:], stdout, stderr)
	default:
		fmt.Fprintf(stderr, "неизвестная подкоманда request: %s\n", args[0])
		requestUsage(stderr)
		return 2
	}
}

// requestFlags — общий набор флагов подкоманд request.
type requestFlags struct {
	Directory string
	ID        string
}

func addRequestFlags(flags *flag.FlagSet, store *requestFlags) {
	flags.StringVar(&store.Directory, "dir", "requests", "Каталог хранения заявок")
}

// resolveID вытаскивает идентификатор заявки: допускается «ID --флаги»
// и «--флаги ID». Возвращает идентификатор, текст ошибки и код выхода.
func resolveID(flags *flag.FlagSet, store *requestFlags, positional string) (string, string, int) {
	remaining := flags.Args()
	switch {
	case positional != "" && len(remaining) != 0:
		return "", "идентификатор указан дважды: до флагов и после них", 2
	case positional != "":
		return positional, "", 0
	case len(remaining) == 1:
		return remaining[0], "", 0
	}
	return "", "укажите идентификатор заявки", 2
}

// takePositionalID откусывает идентификатор из начала аргументов,
// чтобы flag.Parse не остановился на нём.
func takePositionalID(args []string) (string, []string) {
	if len(args) > 0 && !strings.HasPrefix(args[0], "-") {
		return args[0], args[1:]
	}
	return "", args
}

// runRequestCreate создаёт заявку в статусе draft.
func runRequestCreate(args []string, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("request create", flag.ContinueOnError)
	flags.SetOutput(stderr)

	var store requestFlags
	var server, description string
	var changesList changeListFlags
	addRequestFlags(flags, &store)
	flags.StringVar(&server, "server", "", "Имя сервера (обязательно)")
	flags.StringVar(&description, "description", "", "Что и зачем меняется (обязательно)")
	flags.Var(&changesList, "change", "Изменение \"ключ=было=станет\" (можно указывать несколько раз)")
	if err := flags.Parse(args); err != nil {
		return 2
	}
	if strings.TrimSpace(server) == "" {
		fmt.Fprintln(stderr, "укажите имя сервера: --server web-01")
		return 2
	}
	if strings.TrimSpace(description) == "" {
		fmt.Fprintln(stderr, "укажите описание: --description \"поднять порт на web-01\"")
		return 2
	}
	if len(changesList) == 0 {
		fmt.Fprintln(stderr, "укажите изменения: --change \"port=8080=9090\" (можно несколько раз)")
		return 2
	}

	parsed, err := parseChangeList(changesList)
	if err != nil {
		fmt.Fprintf(stderr, "%v\n", err)
		return 2
	}

	request := changes.ChangeRequest{
		ID:               changes.NewID(time.Now()),
		Server:           server,
		Description:      description,
		Changes:          parsed,
		ApprovalRequired: true,
		Status:           changes.StatusDraft,
		CreatedAt:        time.Now().UTC(),
	}
	if err := changes.NewStore(store.Directory).Save(request); err != nil {
		fmt.Fprintf(stderr, "Ошибка создания заявки: %v\n", err)
		return 1
	}

	fmt.Fprintln(stdout, "Заявка создана (черновик).")
	fmt.Fprintf(stdout, "  ID:          %s\n", request.ID)
	fmt.Fprintf(stdout, "  Сервер:      %s\n", request.Server)
	fmt.Fprintf(stdout, "  Изменений:   %d\n", len(request.Changes))
	fmt.Fprintf(stdout, "Одобрить: changeproof request approve %s\n", request.ID)
	fmt.Fprintf(stdout, "Связать:  changeproof request link %s --session <ID_сеанса>\n", request.ID)
	appendJournalAction(stderr, "request.create", request.ID+" на "+request.Server)
	return 0
}

// changeListFlags накапливает повторяющиеся --change.
type changeListFlags []string

func (list *changeListFlags) String() string { return strings.Join(*list, ", ") }

func (list *changeListFlags) Set(value string) error {
	*list = append(*list, value)
	return nil
}

// parseChangeList разбирает строки «ключ=было=станет».
func parseChangeList(raw []string) ([]changes.ConfigChange, error) {
	parsed := make([]changes.ConfigChange, 0, len(raw))
	for _, item := range raw {
		setting, rest, found := strings.Cut(item, "=")
		if !found {
			return nil, fmt.Errorf("формат --change \"ключ=было=станет\", получено %q", item)
		}
		current, desired, found := strings.Cut(rest, "=")
		if !found {
			return nil, fmt.Errorf("формат --change \"ключ=было=станет\", получено %q", item)
		}
		setting = strings.TrimSpace(setting)
		current = strings.TrimSpace(current)
		desired = strings.TrimSpace(desired)
		if setting == "" {
			return nil, fmt.Errorf("пустое имя настройки в %q", item)
		}
		if current == desired {
			return nil, fmt.Errorf("значения совпадают в %q", item)
		}
		parsed = append(parsed, changes.ConfigChange{
			Setting:      setting,
			CurrentValue: current,
			DesiredValue: desired,
		})
	}
	return parsed, nil
}

// requestStatusLabel переводит статус в читаемое слово.
func requestStatusLabel(status string) string {
	switch status {
	case changes.StatusDraft:
		return "черновик"
	case changes.StatusApproved:
		return "одобрена"
	case changes.StatusApplied:
		return "исполнена"
	case changes.StatusRejected:
		return "отклонена"
	default:
		return status
	}
}

// runRequestList печатает таблицу заявок.
func runRequestList(args []string, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("request list", flag.ContinueOnError)
	flags.SetOutput(stderr)

	var store requestFlags
	addRequestFlags(flags, &store)
	if err := flags.Parse(args); err != nil {
		return 2
	}

	requests, err := changes.NewStore(store.Directory).List()
	if err != nil {
		fmt.Fprintf(stderr, "Ошибка чтения заявок: %v\n", err)
		return 1
	}
	if len(requests) == 0 {
		fmt.Fprintln(stdout, "Заявок пока нет. Создать: changeproof request create --server web-01 --description \"…\" --change \"ключ=было=станет\"")
		return 0
	}

	fmt.Fprintf(stdout, "%-26s %-14s %-12s %-9s %s\n", "ID", "СЕРВЕР", "СТАТУС", "ИЗМЕНЕНИЙ", "СОЗДАНА")
	for _, request := range requests {
		fmt.Fprintf(stdout, "%-26s %-14s %-12s %-9d %s\n",
			request.ID,
			request.Server,
			requestStatusLabel(request.Status),
			len(request.Changes),
			request.CreatedAt.Format("02.01.2006 15:04"),
		)
	}
	return 0
}

// runRequestShow печатает детали заявки.
func runRequestShow(args []string, stdout, stderr io.Writer) int {
	id, args := takePositionalID(args)

	flags := flag.NewFlagSet("request show", flag.ContinueOnError)
	flags.SetOutput(stderr)

	var store requestFlags
	addRequestFlags(flags, &store)
	if err := flags.Parse(args); err != nil {
		return 2
	}

	id, message, code := resolveID(flags, &store, id)
	if code != 0 {
		fmt.Fprintln(stderr, message)
		return code
	}

	request, err := changes.NewStore(store.Directory).Load(id)
	if err != nil {
		fmt.Fprintf(stderr, "Ошибка чтения заявки: %v\n", err)
		return 1
	}

	fmt.Fprintln(stdout, "Заявка на изменение конфигурации")
	fmt.Fprintf(stdout, "  ID:         %s\n", request.ID)
	fmt.Fprintf(stdout, "  Сервер:     %s\n", request.Server)
	fmt.Fprintf(stdout, "  Описание:   %s\n", request.Description)
	fmt.Fprintf(stdout, "  Статус:     %s\n", requestStatusLabel(request.Status))
	fmt.Fprintf(stdout, "  Создана:    %s\n", request.CreatedAt.Format("02.01.2006 15:04:05"))
	if !request.ApprovedAt.IsZero() {
		fmt.Fprintf(stdout, "  Одобрена:   %s\n", request.ApprovedAt.Format("02.01.2006 15:04:05"))
	}
	if !request.AppliedAt.IsZero() {
		fmt.Fprintf(stdout, "  Исполнена:  %s\n", request.AppliedAt.Format("02.01.2006 15:04:05"))
	}
	if !request.RejectedAt.IsZero() {
		fmt.Fprintf(stdout, "  Отклонена:  %s (%s)\n", request.RejectedAt.Format("02.01.2006 15:04:05"), request.RejectedReason)
	}
	if request.SessionID != "" {
		fmt.Fprintf(stdout, "  Сеанс:      %s\n", request.SessionID)
	}

	fmt.Fprintln(stdout)
	for _, change := range request.Changes {
		fmt.Fprintf(stdout, "  %s: %s → %s\n", change.Setting, change.CurrentValue, change.DesiredValue)
	}
	return 0
}

// runRequestTransition обрабатывает approve и apply.
func runRequestTransition(args []string, stdout, stderr io.Writer, action string) int {
	id, args := takePositionalID(args)

	name := "request " + action
	flags := flag.NewFlagSet(name, flag.ContinueOnError)
	flags.SetOutput(stderr)

	var store requestFlags
	addRequestFlags(flags, &store)
	if err := flags.Parse(args); err != nil {
		return 2
	}

	id, message, code := resolveID(flags, &store, id)
	if code != 0 {
		fmt.Fprintln(stderr, message)
		return code
	}

	requestStore := changes.NewStore(store.Directory)
	var err error
	if action == "approve" {
		err = requestStore.Approve(id, time.Now().UTC())
	} else {
		err = requestStore.Apply(id, time.Now().UTC())
	}
	if err != nil {
		fmt.Fprintf(stderr, "Ошибка: %v\n", err)
		return 1
	}

	request, loadErr := requestStore.Load(id)
	if loadErr != nil {
		fmt.Fprintf(stderr, "Ошибка чтения заявки: %v\n", loadErr)
		return 1
	}
	fmt.Fprintf(stdout, "Заявка %s: %s.\n", id, requestStatusLabel(request.Status))
	appendJournalAction(stderr, "request."+action, id+" → "+request.Status)
	return 0
}

// runRequestReject отклоняет заявку с обязательной причиной.
func runRequestReject(args []string, stdout, stderr io.Writer) int {
	id := ""
	if len(args) > 0 && !strings.HasPrefix(args[0], "-") {
		id = args[0]
		args = args[1:]
	}

	flags := flag.NewFlagSet("request reject", flag.ContinueOnError)
	flags.SetOutput(stderr)

	var store requestFlags
	var reason string
	addRequestFlags(flags, &store)
	flags.StringVar(&reason, "reason", "", "Причина отклонения (обязательна)")
	if err := flags.Parse(args); err != nil {
		return 2
	}

	remaining := flags.Args()
	switch {
	case id != "" && len(remaining) != 0:
		fmt.Fprintln(stderr, "идентификатор указан дважды: до флагов и после них")
		return 2
	case id == "" && len(remaining) == 1:
		id = remaining[0]
	case id == "":
		fmt.Fprintln(stderr, "укажите идентификатор: request reject <ID> --reason причина")
		return 2
	}
	if strings.TrimSpace(reason) == "" {
		fmt.Fprintln(stderr, "укажите причину: --reason \"дубликат заявки\"")
		return 2
	}

	if err := changes.NewStore(store.Directory).Reject(id, time.Now().UTC(), reason); err != nil {
		fmt.Fprintf(stderr, "Ошибка отклонения: %v\n", err)
		return 1
	}
	fmt.Fprintf(stdout, "Заявка %s отклонена: %s.\n", id, reason)
	appendJournalAction(stderr, "request.reject", id+" ("+reason+")")
	return 0
}

// runRequestLink связывает заявку с сеансом настройки; сеанс должен существовать.
func runRequestLink(args []string, stdout, stderr io.Writer) int {
	id := ""
	if len(args) > 0 && !strings.HasPrefix(args[0], "-") {
		id = args[0]
		args = args[1:]
	}

	flags := flag.NewFlagSet("request link", flag.ContinueOnError)
	flags.SetOutput(stderr)

	var store requestFlags
	var sessionID, sessionsDir string
	addRequestFlags(flags, &store)
	flags.StringVar(&sessionID, "session", "", "Идентификатор сеанса (обязателен)")
	flags.StringVar(&sessionsDir, "sessions-dir", "sessions", "Каталог хранения сеансов")
	if err := flags.Parse(args); err != nil {
		return 2
	}

	remaining := flags.Args()
	switch {
	case id != "" && len(remaining) != 0:
		fmt.Fprintln(stderr, "идентификатор указан дважды: до флагов и после них")
		return 2
	case id == "" && len(remaining) == 1:
		id = remaining[0]
	case id == "":
		fmt.Fprintln(stderr, "укажите идентификатор: request link <ID> --session <ID_сеанса>")
		return 2
	}
	if strings.TrimSpace(sessionID) == "" {
		fmt.Fprintln(stderr, "укажите сеанс: --session 20261226-120000-ab12cd")
		return 2
	}

	if _, err := session.NewStore(sessionsDir).Load(sessionID); err != nil {
		fmt.Fprintf(stderr, "Сеанс не найден: %v\n", err)
		return 1
	}
	if err := changes.NewStore(store.Directory).SetSession(id, sessionID); err != nil {
		fmt.Fprintf(stderr, "Ошибка связи: %v\n", err)
		return 1
	}
	fmt.Fprintf(stdout, "Заявка %s привязана к сеансу %s.\n", id, sessionID)
	appendJournalAction(stderr, "request.link", id+" → сеанс "+sessionID)
	return 0
}
