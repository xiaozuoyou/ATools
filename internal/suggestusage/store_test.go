package suggestusage

import (
	"os"
	"path/filepath"
	"sync"
	"testing"
)

func TestStoreRecordAndPersistence(t *testing.T) {
	dir := t.TempDir()
	store, err := Open(dir)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	if got := store.Count("imgcompress"); got != 0 {
		t.Fatalf("initial count = %d, want 0", got)
	}

	// Blank keys are ignored and do not create entries.
	if err := store.Record("   "); err != nil {
		t.Fatalf("Record blank: %v", err)
	}
	if len(store.Counts()) != 0 {
		t.Fatalf("expected empty counts after blank Record, got %v", store.Counts())
	}

	if err := store.Record("quick:image:ocr"); err != nil {
		t.Fatalf("Record ocr #1: %v", err)
	}
	if err := store.Record("quick:image:ocr"); err != nil {
		t.Fatalf("Record ocr #2: %v", err)
	}
	if err := store.Record("removebg"); err != nil {
		t.Fatalf("Record removebg: %v", err)
	}

	if got := store.Count("quick:image:ocr"); got != 2 {
		t.Fatalf("ocr count = %d, want 2", got)
	}
	if got := store.Count("removebg"); got != 1 {
		t.Fatalf("removebg count = %d, want 1", got)
	}

	// Mutating returned Counts snapshot must not affect internal store state.
	snap := store.Counts()
	snap["removebg"] = 999
	if got := store.Count("removebg"); got != 1 {
		t.Fatalf("snapshot mutation leaked into store: got %d, want 1", got)
	}

	// Reopening from disk preserves counts.
	reopened, err := Open(dir)
	if err != nil {
		t.Fatalf("reopen: %v", err)
	}
	if got := reopened.Count("quick:image:ocr"); got != 2 {
		t.Fatalf("reopened ocr count = %d, want 2", got)
	}
	if got := reopened.Count("removebg"); got != 1 {
		t.Fatalf("reopened removebg count = %d, want 1", got)
	}
	if got := reopened.Count("imgcompress"); got != 0 {
		t.Fatalf("reopened imgcompress count = %d, want 0", got)
	}
}

func TestStoreOpenCorruptAndSanitize(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, fileName)

	// Corrupt JSON returns an empty usable store alongside an error.
	if err := os.WriteFile(path, []byte("{not-json"), 0o644); err != nil {
		t.Fatal(err)
	}
	store, err := Open(dir)
	if err == nil {
		t.Fatal("expected error for corrupt JSON")
	}
	if store == nil || len(store.Counts()) != 0 {
		t.Fatalf("expected empty usable store on corrupt JSON, got %+v", store)
	}

	// Invalid / non-positive entries are ignored on load.
	if err := os.WriteFile(path, []byte(`{"version":1,"counts":{"  ":3,"crop":-2,"zero":0," imgconvert ":4}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	store, err = Open(dir)
	if err != nil {
		t.Fatalf("Open sanitized: %v", err)
	}
	if got := store.Count("imgconvert"); got != 4 {
		t.Fatalf("imgconvert count = %d, want 4", got)
	}
	if len(store.Counts()) != 1 {
		t.Fatalf("expected only 1 valid key, got %v", store.Counts())
	}
}

func TestStoreConcurrentAccess(t *testing.T) {
	dir := t.TempDir()
	store, err := Open(dir)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}

	const goroutines = 8
	const perWorker = 10
	keys := []string{"quick:image:ocr", "removebg", "imgconvert", "crop"}

	var wg sync.WaitGroup
	for g := range goroutines {
		wg.Add(1)
		go func(id int) {
			defer wg.Done()
			for i := range perWorker {
				key := keys[(id+i)%len(keys)]
				if err := store.Record(key); err != nil {
					t.Errorf("Record(%s): %v", key, err)
				}
				_ = store.Count(key)
				_ = store.Counts()
			}
		}(g)
	}
	wg.Wait()

	total := 0
	for _, k := range keys {
		total += store.Count(k)
	}
	if total != goroutines*perWorker {
		t.Fatalf("total recorded = %d, want %d", total, goroutines*perWorker)
	}

	reopened, err := Open(dir)
	if err != nil {
		t.Fatalf("reopen after concurrent writes: %v", err)
	}
	reopenedTotal := 0
	for _, k := range keys {
		reopenedTotal += reopened.Count(k)
	}
	if reopenedTotal != goroutines*perWorker {
		t.Fatalf("reopened total = %d, want %d", reopenedTotal, goroutines*perWorker)
	}
}
