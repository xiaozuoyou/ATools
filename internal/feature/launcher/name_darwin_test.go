//go:build darwin

package launcherfeature

import (
	"os"
	"slices"
	"testing"
)

func TestDarwinApplicationRootsAndFinderName(t *testing.T) {
	roots := applicationRoots()
	if !slices.Contains(roots, "/Applications") || !slices.Contains(roots, "/System/Applications") {
		t.Fatalf("unexpected darwin application roots: %v", roots)
	}
	const finderApp = "/System/Library/CoreServices/Finder.app"
	if _, err := os.Stat(finderApp); err == nil {
		if name := finderName(finderApp); name == "" {
			t.Fatalf("finderName(%q) returned empty string", finderApp)
		}
	}
	// Missing path must not panic.
	_ = finderName("/nonexistent/AToolsMissing.app")
}
