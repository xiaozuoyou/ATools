package version

import (
	"testing"
	"time"
)

func TestParseValidAndInvalid(t *testing.T) {
	valid := []struct {
		in    string
		short string
	}{
		{"v26.1225.1", "26.1225.1"},
		{"v26.0101.12", "26.0101.12"},
		{"v24.0229.1", "24.0229.1"}, // leap year
	}
	for _, tc := range valid {
		got, err := Parse(tc.in)
		if err != nil {
			t.Fatalf("Parse(%q) unexpected error: %v", tc.in, err)
		}
		if got.String() != tc.in || got.Short() != tc.short {
			t.Fatalf("Parse(%q) = (%q, %q)", tc.in, got.String(), got.Short())
		}
	}

	invalid := []string{
		"",
		"26.1225.1",
		"v2026.1225.1",
		"v26.125.1",
		"v26.1301.1",
		"v26.0229.1", // 2026 is not a leap year
		"v26.1225.0",
		"v26.1225.01",
		"v0.1.0",
	}
	for _, in := range invalid {
		if _, err := Parse(in); err == nil {
			t.Errorf("Parse(%q) expected error, got nil", in)
		}
	}
}

func TestNextSameDayAndNextDay(t *testing.T) {
	day1 := time.Date(2026, 12, 27, 10, 0, 0, 0, time.Local)
	day2 := time.Date(2026, 12, 28, 9, 0, 0, 0, time.Local)
	prevDay := time.Date(2026, 12, 26, 9, 0, 0, 0, time.Local)

	// Empty starts at 1.
	if got, err := Next("", day1); err != nil || got != "v26.1227.1" {
		t.Fatalf("Next('', day1) = (%q, %v), want v26.1227.1", got, err)
	}
	// Same day increments R.
	if got, err := Next("v26.1227.1", day1); err != nil || got != "v26.1227.2" {
		t.Fatalf("Next(same day) = (%q, %v), want v26.1227.2", got, err)
	}
	if got, err := Next("v26.1227.9", day1); err != nil || got != "v26.1227.10" {
		t.Fatalf("Next(same day 9->10) = (%q, %v), want v26.1227.10", got, err)
	}
	// Cross-day resets R to 1.
	if got, err := Next("v26.1227.3", day2); err != nil || got != "v26.1228.1" {
		t.Fatalf("Next(next day) = (%q, %v), want v26.1228.1", got, err)
	}
	// Target date earlier than current date fails safely.
	if _, err := Next("v26.1227.1", prevDay); err == nil {
		t.Fatal("expected error when current version date is ahead of target date")
	}
}
