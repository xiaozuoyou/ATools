//go:build !darwin || ios

package hotkey

func systemFlagsReader() (func() uint64, error) { return nil, ErrUnsupported }
