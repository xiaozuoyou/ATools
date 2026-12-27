//go:build darwin && !ios

package hotkey

import "testing"

func TestSystemFlagsReaderDarwin(t *testing.T) {
	read, err := systemFlagsReader()
	if err != nil {
		t.Fatalf("systemFlagsReader failed on darwin: %v", err)
	}
	if read == nil {
		t.Fatal("systemFlagsReader returned nil function")
	}
	// Invoking CGEventSourceFlagsState requires no Accessibility / Input Monitoring permission.
	_ = read()
}
