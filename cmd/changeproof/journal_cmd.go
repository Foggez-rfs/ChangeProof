package main

import (
	"flag"
	"fmt"
	"io"

	"changeproof/internal/journal"
)

// journalDefaultPath — имя файла журнала в рабочем каталоге;
// переменная пакета, чтобы тесты могли перенаправить запись.
var journalPath = journalDefaultPath

const journalDefaultPath = "journal.jsonl"

func journalUsage(output io.Writer) {
	fmt.Fprintln(output, "Подкоманды journal:")
	fmt.Fprintln(output, "  journal list    — показать записи журнала")
	fmt.Fprintln(output, "  journal verify  — проверить целостность цепочки")
	fmt.Fprintln(output)
	fmt.Fprintln(output, "Параметры:")
	fmt.Fprintln(output, "  --file  путь к журналу (по умолчанию journal.jsonl в текущей директории)")
	fmt.Fprintln(output)
	fmt.Fprintln(output, "Команды session и request дописывают в журнал сами; журнал защищён")
	fmt.Fprintln(output, "цепочкой SHA-256 и якорем хвоста (.head): правка, удаление")
	fmt.Fprintln(output, "или вставка записи обнаруживаются.")
}

// runJournal маршрутизирует подкоманды journal.
func runJournal(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		journalUsage(stderr)
		return 2
	}

	switch args[0] {
	case "list":
		return runJournalList(args[1:], stdout, stderr)
	case "verify":
		return runJournalVerify(args[1:], stdout, stderr)
	default:
		fmt.Fprintf(stderr, "неизвестная подкоманда journal: %s\n", args[0])
		journalUsage(stderr)
		return 2
	}
}

// runJournalList печатает записи журнала.
func runJournalList(args []string, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("journal list", flag.ContinueOnError)
	flags.SetOutput(stderr)
	file := flags.String("file", journalDefaultPath, "Путь к журналу")
	if err := flags.Parse(args); err != nil {
		return 2
	}

	entries, err := journal.Entries(*file)
	if err != nil {
		fmt.Fprintf(stderr, "Ошибка чтения журнала: %v\n", err)
		return 1
	}
	if len(entries) == 0 {
		fmt.Fprintln(stdout, "Журнал пуст — записи появятся после действий session и request.")
		return 0
	}

	fmt.Fprintf(stdout, "%-5s %-20s %-22s %s\n", "№", "ВРЕМЯ", "ДЕЙСТВИЕ", "ДЕТАЛИ")
	for _, entry := range entries {
		fmt.Fprintf(stdout, "%-5d %-20s %-22s %s\n",
			entry.Seq,
			entry.Time.Format("02.01.2006 15:04:05"),
			entry.Action,
			entry.Details,
		)
	}
	fmt.Fprintln(stdout)
	fmt.Fprintf(stdout, "Записей: %d. Проверка: changeproof journal verify\n", len(entries))
	return 0
}

// runJournalVerify проверяет цепочку хешей. Битый журнал даёт код 4.
func runJournalVerify(args []string, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("journal verify", flag.ContinueOnError)
	flags.SetOutput(stderr)
	file := flags.String("file", journalDefaultPath, "Путь к журналу")
	if err := flags.Parse(args); err != nil {
		return 2
	}

	entries, err := journal.Verify(*file)
	if err != nil {
		fmt.Fprintf(stderr, "Журнал повреждён: %v\n", err)
		return 4
	}

	if len(entries) == 0 {
		fmt.Fprintln(stdout, "Журнал пуст, цепочка не нарушена.")
		return 0
	}
	fmt.Fprintf(stdout, "Журнал цел: %d записей, цепочка хешей не нарушена.\n", len(entries))
	return 0
}

// appendJournalAction дописывает действие в журнал; ошибки журнала не
// ломают основную операцию, но показываются пользователю.
func appendJournalAction(stderr io.Writer, action, details string) {
	if _, err := journal.Append(journalPath, action, details); err != nil {
		fmt.Fprintf(stderr, "Предупреждение: не удалось дописать журнал: %v\n", err)
	}
}
