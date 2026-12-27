//go:build darwin

package clipboard

import (
	"strconv"
	"strings"
	"testing"
)

func TestSystemRevisionDarwin(t *testing.T) {
	revFn := SystemRevision()
	if revFn == nil {
		t.Fatal("SystemRevision returned nil")
	}
	first := revFn()
	boot, countStr, ok := strings.Cut(first, ":")
	if !ok || boot == "" {
		t.Fatalf("unexpected revision format %q, want <boot-uuid>:<changeCount>", first)
	}
	if n, err := strconv.Atoi(countStr); err != nil || n < 0 {
		t.Fatalf("invalid changeCount in %q: err=%v", first, err)
	}
	if second := revFn(); second != first {
		// Unlikely unless clipboard changed concurrently; verify format still valid.
		if _, c2, ok := strings.Cut(second, ":"); !ok {
			t.Fatalf("unexpected second revision %q", second)
		} else if _, err := strconv.Atoi(c2); err != nil {
			t.Fatalf("invalid second changeCount in %q: %v", second, err)
		}
	}
}
