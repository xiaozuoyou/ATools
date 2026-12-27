//go:build !darwin

package filesearchfeature

import "context"

func defaultSupported() bool { return false }

func defaultSearcher(_ string) Searcher {
	return func(_ context.Context, _ string, _ int) ([]string, error) {
		return nil, ErrUnsupportedPlatform
	}
}
