package reporter

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"time"

	"changeproof/internal/checker"
)

type ReportSummary struct {
	Matched             int `json:"matched"`
	Changed             int `json:"changed"`
	Missing             int `json:"missing"`
	Inconclusive        int `json:"inconclusive"`
	Unexpected          int `json:"unexpected"`
	UnexpectedDirectory int `json:"unexpected_directory"`
	DirectoryMissing    int `json:"directory_missing"`
}

type JSONReport struct {
	CheckedAt time.Time             `json:"checked_at"`
	Results   []checker.CheckResult `json:"results"`
	Summary   ReportSummary         `json:"summary"`
}

func summarize(results []checker.CheckResult) ReportSummary {
	summary := ReportSummary{}
	for _, result := range results {
		switch result.Status {
		case checker.StatusMatched:
			summary.Matched++
		case checker.StatusChanged:
			summary.Changed++
		case checker.StatusMissing:
			summary.Missing++
		case checker.StatusInconclusive:
			summary.Inconclusive++
		case checker.StatusUnexpected:
			summary.Unexpected++
		case checker.StatusUnexpectedDirectory:
			summary.UnexpectedDirectory++
		case checker.StatusDirectoryMissing:
			summary.DirectoryMissing++
		}
	}
	return summary
}

// WriteJSONReport сохраняет структурированный отчет и не смешивает его с текстовым выводом.
func WriteJSONReport(output io.Writer, results []checker.CheckResult) error {
	report := JSONReport{
		CheckedAt: time.Now().UTC(),
		Results:   results,
		Summary:   summarize(results),
	}
	if err := json.NewEncoder(output).Encode(report); err != nil {
		return fmt.Errorf("не удалось создать JSON-отчет: %w", err)
	}
	return nil
}

// PrintReport выводит результаты проверки в терминал.
func PrintReport(results []checker.CheckResult) {
	PrintReportTo(os.Stdout, results)
}

// PrintReportTo позволяет выводить отчёт в выбранный поток.
func PrintReportTo(output io.Writer, results []checker.CheckResult) {
	fmt.Fprintln(output, "======================================")
	fmt.Fprintln(output, "          ChangeProof Report")
	fmt.Fprintln(output, "======================================")
	fmt.Fprintf(output, "Время проверки: %s\n", time.Now().Format("02.01.2006 15:04:05"))
	fmt.Fprintln(output)

	if len(results) == 0 {
		fmt.Fprintln(output, "Нет данных для проверки.")
		return
	}

	matched := 0
	changed := 0
	missing := 0
	inconclusive := 0
	unexpected := 0
	unexpectedDirectory := 0
	directoryMissing := 0

	for _, result := range results {
		fmt.Fprintf(output, "[%s] %s\n", result.Status, result.FilePath)
		fmt.Fprintf(output, "  Результат: %s\n", result.Message)

		switch result.Status {
		case checker.StatusMatched:
			matched++
		case checker.StatusChanged:
			changed++
		case checker.StatusMissing:
			missing++
		case checker.StatusInconclusive:
			inconclusive++
		case checker.StatusUnexpected:
			unexpected++
		case checker.StatusUnexpectedDirectory:
			unexpectedDirectory++
		case checker.StatusDirectoryMissing:
			directoryMissing++
		}
	}

	fmt.Fprintln(output)
	fmt.Fprintln(output, "--------------- ИТОГ ---------------")
	fmt.Fprintf(output, "Без изменений: %d\n", matched)
	fmt.Fprintf(output, "Изменено:       %d\n", changed)
	fmt.Fprintf(output, "Отсутствует:    %d\n", missing)
	fmt.Fprintf(output, "Неожиданно:     %d\n", unexpected)
	fmt.Fprintf(output, "Новая директория: %d\n", unexpectedDirectory)
	fmt.Fprintf(output, "Директория отсутствует: %d\n", directoryMissing)
	fmt.Fprintf(output, "Не проверено:   %d\n", inconclusive)
	fmt.Fprintln(output, "======================================")
}
