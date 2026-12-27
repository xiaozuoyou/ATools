//go:build darwin

package filesearchfeature

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"strings"
)

func defaultSupported() bool { return true }

func defaultSearcher(homeDir string) Searcher {
	return func(ctx context.Context, query string, maxCandidates int) ([]string, error) {
		bin, err := exec.LookPath("mdfind")
		if err != nil {
			return nil, ErrSpotlightUnavailable
		}
		expr, _, ok := BuildSpotlightQuery(query)
		if !ok {
			return nil, nil
		}
		if maxCandidates <= 0 {
			maxCandidates = maxRawCandidates
		}

		if homeDir != "" {
			paths, err := runMdfind(ctx, bin, []string{"-onlyin", homeDir, "-0", expr}, maxCandidates, false)
			if err != nil {
				return nil, err
			}
			if len(paths) > 0 {
				return paths, nil
			}
		}

		return runMdfind(ctx, bin, []string{"-0", expr}, maxCandidates, true)
	}
}

func runMdfind(parent context.Context, bin string, args []string, maxCandidates int, skipSystem bool) ([]string, error) {
	ctx, cancel := context.WithCancel(parent)
	defer cancel()

	cmd := exec.CommandContext(ctx, bin, args...)
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, fmt.Errorf("启动 Spotlight 搜索失败：%w", err)
	}
	var stderr bytes.Buffer
	cmd.Stderr = &stderr

	if err := cmd.Start(); err != nil {
		return nil, fmt.Errorf("启动 Spotlight 搜索失败：%w", err)
	}

	limited := &io.LimitedReader{R: stdout, N: maxStdoutReadBytes}
	reader := bufio.NewReader(limited)

	paths := make([]string, 0, min(maxCandidates, 64))
	seen := make(map[string]struct{}, 64)
	reachedLimit := false

	for {
		chunk, readErr := reader.ReadBytes(0)
		if len(chunk) > 0 {
			p := strings.TrimSpace(string(bytes.TrimSuffix(chunk, []byte{0})))
			if p != "" {
				if skipSystem && isSystemNoiseRoot(p) {
					// Skip noisy system framework paths during global fallback.
				} else if _, dup := seen[p]; !dup {
					seen[p] = struct{}{}
					paths = append(paths, p)
					if len(paths) >= maxCandidates {
						reachedLimit = true
						cancel()
						break
					}
				}
			}
		}
		if readErr != nil {
			if errors.Is(readErr, io.EOF) && limited.N <= 0 {
				reachedLimit = true
				cancel()
			}
			break
		}
	}

	waitErr := cmd.Wait()
	if errors.Is(parent.Err(), context.DeadlineExceeded) {
		return nil, ErrSearchTimeout
	}
	if errors.Is(parent.Err(), context.Canceled) {
		return nil, parent.Err()
	}
	if waitErr != nil && !reachedLimit {
		msg := strings.TrimSpace(stderr.String())
		if msg != "" {
			return nil, fmt.Errorf("Spotlight 搜索失败：%s", msg)
		}
		return nil, fmt.Errorf("Spotlight 搜索失败：%w", waitErr)
	}
	return paths, nil
}

func isSystemNoiseRoot(path string) bool {
	return strings.HasPrefix(path, "/System/Library/") || strings.HasPrefix(path, "/usr/share/")
}
