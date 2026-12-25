package reporter

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"

	"changeproof/internal/checker"
)

func TestWriteJSONReport(t *testing.T) {
	results := []checker.CheckResult{
		{FilePath: "config.txt", Status: checker.StatusChanged, Message: "changed"},
		{FilePath: "new.txt", Status: checker.StatusUnexpected, Message: "new"},
	}

	var output bytes.Buffer
	if err := WriteJSONReport(&output, results); err != nil {
		t.Fatal(err)
	}

	var report JSONReport
	if err := json.Unmarshal(output.Bytes(), &report); err != nil {
		t.Fatalf("невалидный JSON: %v", err)
	}
	if report.Summary.Changed != 1 {
		t.Fatalf("ожидался один CHANGED, получен %d", report.Summary.Changed)
	}
	if report.Summary.Unexpected != 1 {
		t.Fatalf("ожидался один UNEXPECTED, получен %d", report.Summary.Unexpected)
	}
	if len(report.Results) != 2 {
		t.Fatalf("ожидалось два результата, получено %d", len(report.Results))
	}
}

func TestPrintReportToWritesTimestampToProvidedWriter(t *testing.T) {
	var output bytes.Buffer
	PrintReportTo(&output, []checker.CheckResult{
		{FilePath: "config.txt", Status: checker.StatusMatched, Message: "matched"},
	})

	if !strings.Contains(output.String(), "Время проверки:") {
		t.Fatalf("время отсутствует в переданном writer: %q", output.String())
	}
}

func TestSummarizeCountsSymlinkStatuses(t *testing.T) {
	results := []checker.CheckResult{
		{FilePath: "link1", Status: checker.StatusUnexpectedSymlink, Message: "new"},
		{FilePath: "link2", Status: checker.StatusSymlinkChanged, Message: "changed"},
		{FilePath: "link3", Status: checker.StatusMatched, Message: "ok"},
	}

	summary := Summarize(results)

	if summary.UnexpectedSymlink != 1 {
		t.Fatalf("ожидался один UNEXPECTED_SYMLINK, получено %d", summary.UnexpectedSymlink)
	}
	if summary.SymlinkChanged != 1 {
		t.Fatalf("ожидался один SYMLINK_CHANGED, получено %d", summary.SymlinkChanged)
	}
	if summary.Matched != 1 {
		t.Fatalf("ожидался один MATCHED, получено %d", summary.Matched)
	}
}

func TestWriteJSONReportIncludesSymlinkSummary(t *testing.T) {
	var output bytes.Buffer
	results := []checker.CheckResult{
		{FilePath: "link", Status: checker.StatusUnexpectedSymlink, Message: "new"},
	}
	if err := WriteJSONReport(&output, results); err != nil {
		t.Fatal(err)
	}

	var report JSONReport
	if err := json.Unmarshal(output.Bytes(), &report); err != nil {
		t.Fatalf("невалидный JSON: %v", err)
	}
	if report.Summary.UnexpectedSymlink != 1 {
		t.Fatalf("ожидался unexpected_symlink=1, получено %d", report.Summary.UnexpectedSymlink)
	}
}
