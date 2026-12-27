//go:build !darwin

package clipboard

func SystemRevision() func() string {
	return func() string { return "" }
}
