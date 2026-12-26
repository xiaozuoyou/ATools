package recent

import (
	"slices"
	"testing"
)

func TestStoreRecordDeduplicatesAndPersists(t *testing.T) {
	dir := t.TempDir()
	s, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(s.Order()) != 0 {
		t.Fatalf("initial order = %v, want empty", s.Order())
	}

	for _, id := range []string{"clipboard", "timestamp", "urlencode", "clipboard"} {
		if err := s.Record(id); err != nil {
			t.Fatalf("Record(%q): %v", id, err)
		}
	}

	want := []string{"clipboard", "urlencode", "timestamp"}
	if got := s.Order(); !slices.Equal(got, want) {
		t.Fatalf("Order = %v, want %v", got, want)
	}

	reloaded, err := Open(dir)
	if err != nil {
		t.Fatalf("reopen: %v", err)
	}
	if got := reloaded.Order(); !slices.Equal(got, want) {
		t.Fatalf("reloaded Order = %v, want %v", got, want)
	}
}
