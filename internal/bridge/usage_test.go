package bridge

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func TestUsageBar(t *testing.T) {
	if got := usageBar(0); got != strings.Repeat("░", 20) {
		t.Errorf("usageBar(0) = %q", got)
	}
	if got := usageBar(100); got != strings.Repeat("█", 20) {
		t.Errorf("usageBar(100) = %q", got)
	}
	if got := usageBar(50); got != strings.Repeat("█", 10)+strings.Repeat("░", 10) {
		t.Errorf("usageBar(50) = %q", got)
	}
}

func TestClampPercent(t *testing.T) {
	if clampPercent(-5) != 0 {
		t.Errorf("clampPercent(-5) = %d", clampPercent(-5))
	}
	if clampPercent(150) != 100 {
		t.Errorf("clampPercent(150) = %d", clampPercent(150))
	}
	if clampPercent(26.4) != 26 {
		t.Errorf("clampPercent(26.4) = %d", clampPercent(26.4))
	}
	if clampPercent(26.6) != 27 {
		t.Errorf("clampPercent(26.6) = %d", clampPercent(26.6))
	}
}

func TestFormatReset(t *testing.T) {
	now := time.Date(2026, 12, 27, 12, 0, 0, 0, time.UTC)
	cases := map[string]string{
		"2026-12-27T14:30:00Z": "em 2h30m",
		"2026-12-27T12:45:00Z": "em 45m",
		"2026-12-28T12:00:00Z": "em 1d",
		"2027-01-04T00:00:00Z": "em 7d 12h",
		"2026-12-27T11:00:00Z": "agora",
		"":                     "",
	}
	for in, want := range cases {
		if got := formatResetFrom(in, now); got != want {
			t.Errorf("formatResetFrom(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestGoUsageResponseParse(t *testing.T) {
	raw := `{"usage":{"rolling":{"status":"ok","percent":26,"resetsAt":"2026-12-28T03:08:09.000Z"},"weekly":{"status":"ok","percent":2,"resetsAt":"2027-01-04T00:00:00.000Z"},"monthly":{"status":"ok","percent":10,"resetsAt":"2027-01-24T09:56:42.000Z"}}}`
	var u goUsageResponse
	if err := json.Unmarshal([]byte(raw), &u); err != nil {
		t.Fatal(err)
	}
	if clampPercent(u.Usage.Rolling.Percent) != 26 ||
		clampPercent(u.Usage.Weekly.Percent) != 2 ||
		clampPercent(u.Usage.Monthly.Percent) != 10 {
		t.Errorf("percent parse wrong: %+v", u.Usage)
	}
	if u.Usage.Rolling.Status != "ok" || u.Usage.Rolling.ResetsAt != "2026-12-28T03:08:09.000Z" {
		t.Errorf("window parse wrong: %+v", u.Usage.Rolling)
	}
}

func TestBuildUsageMessage(t *testing.T) {
	now := time.Date(2026, 12, 27, 12, 0, 0, 0, time.UTC)
	u := &goUsageResponse{}
	u.Usage.Rolling = usageWindow{Status: "ok", Percent: 26, ResetsAt: "2026-12-27T14:00:00Z"}
	u.Usage.Weekly = usageWindow{Status: "ok", Percent: 2, ResetsAt: "2027-01-04T00:00:00Z"}
	u.Usage.Monthly = usageWindow{Status: "rate-limited", Percent: 100, ResetsAt: "2027-01-24T09:56:42Z"}

	msg := buildUsageMessageAt(u, now)
	for _, want := range []string{"5-hour", "Weekly", "Monthly", " 26%", "  2%", "100%", "em 2h", "⛔ rate-limited"} {
		if !strings.Contains(msg, want) {
			t.Errorf("message missing %q:\n%s", want, msg)
		}
	}
}
