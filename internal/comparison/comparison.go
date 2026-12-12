package comparison

import (
	"sort"

	"changeproof/internal/session"
)

const (
	StatusMatched      = "MATCHED"
	StatusNotApplied   = "NOT_APPLIED"
	StatusUnexpected   = "UNEXPECTED"
	StatusInconclusive = "INCONCLUSIVE"
)

type Result struct {
	Setting  string `json:"setting"`
	Before   string `json:"before"`
	Expected string `json:"expected"`
	After    string `json:"after"`
	Status   string `json:"status"`
}

// CompareStates сравнивает исходное, ожидаемое и фактическое состояния.
func CompareStates(
	before session.Snapshot,
	expected session.ExpectedState,
	after session.Snapshot,
) []Result {
	var results []Result

	settings := make(map[string]bool)

	for setting := range before.Values {
		settings[setting] = true
	}

	for setting := range expected.Values {
		settings[setting] = true
	}

	for setting := range after.Values {
		settings[setting] = true
	}

	sortedSettings := make([]string, 0, len(settings))

	for setting := range settings {
		sortedSettings = append(sortedSettings, setting)
	}

	sort.Strings(sortedSettings)

	for _, setting := range sortedSettings {
		beforeValue, beforeExists := before.Values[setting]
		expectedValue, expectedExists := expected.Values[setting]
		afterValue, afterExists := after.Values[setting]

		result := Result{
			Setting:  setting,
			Before:   beforeValue,
			Expected: expectedValue,
			After:    afterValue,
		}

		switch {
		case !beforeExists || !expectedExists || !afterExists:
			result.Status = StatusInconclusive

		case afterValue == expectedValue:
			result.Status = StatusMatched

		case beforeValue == afterValue:
			result.Status = StatusNotApplied

		default:
			result.Status = StatusUnexpected
		}

		results = append(results, result)
	}

	return results
}
