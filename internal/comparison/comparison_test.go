package comparison

import (
	"testing"

	"changeproof/internal/session"
)

func TestCompareStates(t *testing.T) {
	before := session.Snapshot{
		Values: map[string]string{
			"ssh.port":         "22",
			"firewall.enabled": "true",
			"network.dns":      "automatic",
		},
	}

	expected := session.ExpectedState{
		Values: map[string]string{
			"ssh.port":         "2222",
			"firewall.enabled": "true",
			"network.dns":      "manual",
		},
	}

	after := session.Snapshot{
		Values: map[string]string{
			"ssh.port":         "2222",
			"firewall.enabled": "true",
			"network.dns":      "automatic",
		},
	}

	results := CompareStates(before, expected, after)

	statuses := make(map[string]string)

	for _, result := range results {
		statuses[result.Setting] = result.Status
	}

	tests := []struct {
		setting string
		want    string
	}{
		{"ssh.port", StatusMatched},
		{"firewall.enabled", StatusMatched},
		{"network.dns", StatusNotApplied},
	}

	for _, test := range tests {
		if statuses[test.setting] != test.want {
			t.Errorf(
				"%s: ожидался %s, получен %s",
				test.setting,
				test.want,
				statuses[test.setting],
			)
		}
	}
}

func TestCompareStatesFindsUnexpectedChange(t *testing.T) {
	before := session.Snapshot{
		Values: map[string]string{"ssh.port": "22"},
	}

	expected := session.ExpectedState{
		Values: map[string]string{"ssh.port": "2222"},
	}

	after := session.Snapshot{
		Values: map[string]string{"ssh.port": "2200"},
	}

	results := CompareStates(before, expected, after)

	if len(results) != 1 {
		t.Fatalf("ожидался один результат, получено %d", len(results))
	}

	if results[0].Status != StatusUnexpected {
		t.Errorf("ожидался UNEXPECTED, получен %s", results[0].Status)
	}
}
