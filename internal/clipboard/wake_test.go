package clipboard

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"atools/internal/history"
)

func TestWakeRevisionAndAge(t *testing.T) {
	dir := t.TempDir()
	now := time.Unix(1700000000, 0)
	revision := "boot:1"
	reads := 0
	read := func() *Snapshot { reads++; return &Snapshot{Text: "https://example.com"} }
	start := func() *WakeTracker {
		return NewWakeTracker(dir, 10*time.Minute, func() time.Time { return now }, func() string { return revision }, nil)
	}
	tracker := start()
	first := tracker.Read(read)
	first.Consume()
	if tracker.Read(read) != nil || start().Read(read) != nil || reads != 1 {
		t.Fatal("consumed revision reread")
	}
	revision = "boot:2"
	second := tracker.Read(read)
	if second == nil {
		t.Fatal("identical new copy missing before notification")
	}
	tracker.Changed()
	second.Consume()
	if tracker.Read(read) != nil {
		t.Fatal("late notification reset consumption")
	}
	revision = "boot:3"
	tracker.Changed()
	second.Consume()
	now = now.Add(10 * time.Minute)
	if tracker.Read(read) == nil {
		t.Fatal("copy should still be available at limit")
	}
	now = now.Add(time.Nanosecond)
	if tracker.Read(read) != nil || start().Read(read) != nil || reads != 3 {
		t.Fatal("expired revision reread")
	}
}

func TestWakeInitialHistory(t *testing.T) {
	store, err := history.Open(t.TempDir(), 10)
	if err != nil {
		t.Fatal(err)
	}
	item, _, err := store.AddText("123")
	if err != nil {
		t.Fatal(err)
	}
	now := item.UpdatedAt.Add(11 * time.Minute)
	tracker := NewWakeTracker(store.Dir(), 10*time.Minute, func() time.Time { return now }, func() string { return "boot:1" }, store)
	reads := 0
	read := func() *Snapshot { reads++; return &Snapshot{Text: "123"} }
	if tracker.Read(read) != nil || tracker.Read(read) != nil || reads != 1 {
		t.Fatal("old history was not filtered")
	}
}

func TestWakeEmptyRevisionFallbackAndCorruptState(t *testing.T) {
	dir := t.TempDir()
	now := time.Unix(1700000000, 0)
	reads := 0
	read := func() *Snapshot { reads++; return &Snapshot{Text: "hello"} }

	// Empty revision (non-darwin fallback path): does not persist state file, tracks via Changed().
	tracker := NewWakeTracker(dir, 10*time.Minute, func() time.Time { return now }, func() string { return "" }, nil)
	if _, err := os.Stat(filepath.Join(dir, "clipboard-context.json")); !os.IsNotExist(err) {
		t.Fatalf("empty revision should not write state file, err=%v", err)
	}
	snap := tracker.Read(read)
	if snap == nil {
		t.Fatal("expected initial snapshot on empty-revision platform")
	}
	snap.Consume()
	if tracker.Read(read) != nil || reads != 1 {
		t.Fatalf("consumed snapshot reread: reads=%d", reads)
	}
	now = now.Add(15 * time.Minute)
	tracker.Changed()
	if tracker.Read(read) == nil {
		t.Fatal("Changed() should reset observed time on empty-revision platform")
	}
	now = now.Add(10*time.Minute + time.Second)
	if tracker.Read(read) != nil {
		t.Fatal("expired copy should be skipped on empty-revision platform")
	}

	// Corrupt state file recovers cleanly; mid-read revision change drops snapshot.
	if err := os.WriteFile(filepath.Join(dir, "clipboard-context.json"), []byte("{corrupt"), 0600); err != nil {
		t.Fatal(err)
	}
	rev := "boot:10"
	tracker2 := NewWakeTracker(dir, 10*time.Minute, func() time.Time { return now }, func() string { return rev }, nil)
	if got := tracker2.Read(func() *Snapshot {
		rev = "boot:11"
		return &Snapshot{Text: "raced"}
	}); got != nil {
		t.Fatalf("mid-read revision change should return nil, got %+v", got)
	}
}
