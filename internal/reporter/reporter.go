package reporter

import (
	"fmt"
	"io"
	"os"
	"time"

	"changeproof/internal/checker"
)

// PrintReport выводит результаты проверки в терминал.
func PrintReport(results []checker.CheckResult) {
	PrintReportTo(os.Stdout, results)
}

// PrintReportTo позволяет выводить отчёт в выбранный поток.
func PrintReportTo(output io.Writer, results []checker.CheckResult) {
	fmt.Fprintln(output, "======================================")
	fmt.Fprintln(output, "          ChangeProof Report")
	fmt.Fprintln(output, "======================================")
	fmt.Printf("Время проверки: %s\n", time.Now().Format("02.01.2006 15:04:05"))
	fmt.Fprintln(output)

	if len(results) == 0 {
		fmt.Fprintln(output, "Нет данных для проверки.")
		return
	}

	matched := 0
	changed := 0
	missing := 0
	inconclusive := 0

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
		}
	}

	fmt.Fprintln(output)
	fmt.Fprintln(output, "--------------- ИТОГ ---------------")
	fmt.Fprintf(output, "Без изменений: %d\n", matched)
	fmt.Fprintf(output, "Изменено:       %d\n", changed)
	fmt.Fprintf(output, "Отсутствует:    %d\n", missing)
	fmt.Fprintf(output, "Не проверено:   %d\n", inconclusive)
	fmt.Fprintln(output, "======================================")
}
