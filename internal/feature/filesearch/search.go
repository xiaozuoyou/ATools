package filesearchfeature

import (
	"bytes"
	"cmp"
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

var (
	// ErrUnsupportedPlatform is returned when Spotlight file search is invoked outside macOS.
	ErrUnsupportedPlatform = errors.New("文件搜索目前仅支持 macOS（依赖系统 Spotlight）")
	// ErrSpotlightUnavailable is returned when mdfind cannot be located.
	ErrSpotlightUnavailable = errors.New("未找到系统 Spotlight 搜索命令（mdfind）")
	// ErrSearchTimeout is returned when mdfind exceeds the configured deadline.
	ErrSearchTimeout = errors.New("搜索超时，请尝试输入更具体的关键词")
)

const (
	maxQueryRunes      = 80
	maxQueryTerms      = 6
	maxRawCandidates   = 600
	maxStatCandidates  = 120
	homeResultLimit    = 6
	scopedResultLimit  = 50
	maxStdoutReadBytes = 2 << 20 // 2 MiB
)

// Searcher executes a filename search and returns candidate absolute paths.
type Searcher func(ctx context.Context, query string, maxCandidates int) ([]string, error)

// Entry represents one ranked file or folder match.
type Entry struct {
	Path        string
	Name        string
	Dir         string
	DisplayPath string
	IsDir       bool
	KindLabel   string
	Score       int
}

// Equal compares two entries by rendered identity and metadata.
func (e Entry) Equal(other Entry) bool {
	return e.Path == other.Path &&
		e.Name == other.Name &&
		e.DisplayPath == other.DisplayPath &&
		e.IsDir == other.IsDir &&
		e.KindLabel == other.KindLabel &&
		e.Score == other.Score
}

// ShouldAutoSearch reports whether text is suitable for automatic file search on the home launcher.
func ShouldAutoSearch(raw string) bool {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return false
	}
	if strings.ContainsAny(trimmed, "\r\n\x00") {
		return false
	}
	if utf8.RuneCountInString(trimmed) > maxQueryRunes {
		return false
	}
	lower := strings.ToLower(trimmed)
	if strings.HasPrefix(lower, "http://") ||
		strings.HasPrefix(lower, "https://") ||
		strings.HasPrefix(lower, "file://") ||
		strings.HasPrefix(trimmed, "/") ||
		strings.HasPrefix(trimmed, "~/") ||
		trimmed == "~" {
		return false
	}
	return true
}

// BuildSpotlightQuery converts user input into a safe Spotlight predicate matching filenames only.
// The returned expression is meant to be passed as a single exec.Command argument (never via a shell).
func BuildSpotlightQuery(raw string) (expr string, terms []string, ok bool) {
	cleaned := sanitizeQuery(raw)
	if cleaned == "" {
		return "", nil, false
	}
	fields := strings.Fields(cleaned)
	if len(fields) == 0 {
		return "", nil, false
	}
	if len(fields) > maxQueryTerms {
		fields = fields[:maxQueryTerms]
	}

	parts := make([]string, 0, len(fields))
	terms = make([]string, 0, len(fields))
	for _, field := range fields {
		escaped := escapeSpotlightTerm(field)
		if escaped == "" {
			continue
		}
		terms = append(terms, strings.ToLower(field))
		parts = append(parts, "kMDItemFSName == \"*"+escaped+"*\"cd")
	}
	if len(parts) == 0 {
		return "", nil, false
	}
	return strings.Join(parts, " && "), terms, true
}

func sanitizeQuery(raw string) string {
	var b strings.Builder
	count := 0
	for _, r := range strings.TrimSpace(raw) {
		if unicode.IsControl(r) {
			continue
		}
		b.WriteRune(r)
		count++
		if count >= maxQueryRunes {
			break
		}
	}
	return strings.TrimSpace(b.String())
}

// escapeSpotlightTerm escapes special characters inside a Spotlight double-quoted wildcard literal.
func escapeSpotlightTerm(term string) string {
	var b strings.Builder
	b.Grow(len(term) + 4)
	for _, r := range term {
		switch r {
		case '\\', '"', '*', '?':
			b.WriteByte('\\')
			b.WriteRune(r)
		default:
			b.WriteRune(r)
		}
	}
	return b.String()
}

// ParseNULOutput splits mdfind -0 output into deduplicated non-empty paths up to limit.
func ParseNULOutput(data []byte, limit int) []string {
	if len(data) == 0 {
		return nil
	}
	chunks := bytes.Split(data, []byte{0})
	if len(chunks) == 1 && bytes.Contains(data, []byte{'\n'}) {
		chunks = bytes.Split(data, []byte{'\n'})
	}
	out := make([]string, 0, min(len(chunks), max(limit, 16)))
	seen := make(map[string]struct{}, len(chunks))
	for _, chunk := range chunks {
		p := strings.TrimSpace(string(chunk))
		if p == "" {
			continue
		}
		p = filepath.Clean(p)
		if _, dup := seen[p]; dup {
			continue
		}
		seen[p] = struct{}{}
		out = append(out, p)
		if limit > 0 && len(out) >= limit {
			break
		}
	}
	return out
}

// CompactPath replaces the leading homeDir with "~" for concise display.
func CompactPath(path, homeDir string) string {
	if homeDir == "" {
		return path
	}
	cleanHome := filepath.Clean(homeDir)
	if path == cleanHome {
		return "~"
	}
	prefix := cleanHome + string(filepath.Separator)
	if strings.HasPrefix(path, prefix) {
		return "~" + string(filepath.Separator) + strings.TrimPrefix(path, prefix)
	}
	return path
}

// RankEntries filters, scores, stats, and sorts candidate paths for query, returning at most limit items.
func RankEntries(paths []string, query, homeDir string, statFn func(string) (os.FileInfo, error), limit int) []Entry {
	if len(paths) == 0 || limit <= 0 {
		return nil
	}
	if statFn == nil {
		statFn = os.Stat
	}

	cleanedQuery := strings.ToLower(sanitizeQuery(query))
	terms := strings.Fields(cleanedQuery)
	if len(terms) > maxQueryTerms {
		terms = terms[:maxQueryTerms]
	}

	type candidate struct {
		path  string
		name  string
		score int
		depth int
	}

	seen := make(map[string]struct{}, len(paths))
	cands := make([]candidate, 0, len(paths))
	for _, raw := range paths {
		p := strings.TrimSpace(raw)
		if p == "" {
			continue
		}
		p = filepath.Clean(p)
		if _, dup := seen[p]; dup {
			continue
		}
		seen[p] = struct{}{}

		name := filepath.Base(p)
		if name == "" || name == "." || name == string(filepath.Separator) {
			continue
		}
		sc, matched := scoreCandidate(p, name, cleanedQuery, terms, homeDir)
		if !matched {
			continue
		}
		cands = append(cands, candidate{
			path:  p,
			name:  name,
			score: sc,
			depth: strings.Count(p, string(filepath.Separator)),
		})
	}

	slices.SortFunc(cands, func(a, b candidate) int {
		return cmp.Or(
			cmp.Compare(b.score, a.score),
			cmp.Compare(a.depth, b.depth),
			strings.Compare(strings.ToLower(a.name), strings.ToLower(b.name)),
			strings.Compare(a.path, b.path),
		)
	})

	probeLimit := min(len(cands), max(limit*3, maxStatCandidates))
	entries := make([]Entry, 0, min(limit, probeLimit))
	for _, cand := range cands[:probeLimit] {
		info, err := statFn(cand.path)
		if err != nil {
			continue
		}
		isDir := info.IsDir()
		display := CompactPath(cand.path, homeDir)
		entries = append(entries, Entry{
			Path:        cand.path,
			Name:        cand.name,
			Dir:         CompactPath(filepath.Dir(cand.path), homeDir),
			DisplayPath: display,
			IsDir:       isDir,
			KindLabel:   kindLabelFor(cand.name, isDir),
			Score:       cand.score,
		})
		if len(entries) >= limit {
			break
		}
	}
	return entries
}

func scoreCandidate(path, name, fullQuery string, terms []string, homeDir string) (int, bool) {
	lowerName := strings.ToLower(name)
	ext := filepath.Ext(lowerName)
	stem := strings.TrimSuffix(lowerName, ext)

	baseScore := 0
	switch {
	case fullQuery != "" && (lowerName == fullQuery || (stem != "" && stem == fullQuery)):
		baseScore = 100
	case fullQuery != "" && strings.HasPrefix(lowerName, fullQuery):
		baseScore = 84
	case fullQuery != "" && strings.Contains(lowerName, fullQuery):
		baseScore = 68
	case len(terms) > 0:
		allInName := true
		for _, term := range terms {
			if !strings.Contains(lowerName, term) {
				allInName = false
				break
			}
		}
		if !allInName {
			return 0, false
		}
		baseScore = 58
		if strings.HasPrefix(lowerName, terms[0]) {
			baseScore += 10
		}
	default:
		return 0, false
	}

	if homeDir != "" {
		cleanHome := filepath.Clean(homeDir)
		homePrefix := cleanHome + string(filepath.Separator)
		if strings.HasPrefix(path, homePrefix) {
			baseScore += 8
			rel := strings.TrimPrefix(path, homePrefix)
			top := rel
			if idx := strings.IndexRune(rel, filepath.Separator); idx >= 0 {
				top = rel[:idx]
			}
			switch top {
			case "Desktop", "Documents", "Downloads", "Pictures", "Movies", "Music":
				baseScore += 12
			}
		}
	}

	lowerPath := strings.ToLower(path)
	if isNoisyPath(lowerPath) {
		baseScore -= 30
	}
	if hasHiddenSegment(path, homeDir) {
		baseScore -= 25
	}

	return baseScore, true
}

func isNoisyPath(lowerPath string) bool {
	noisy := []string{
		"/library/",
		"/node_modules/",
		"/go/pkg/mod/",
		"/.git/",
		"/caches/",
		"/.cache/",
		"/.trash/",
		"/system/library/",
		"/usr/share/",
		"/.npm/",
		"/.venv/",
	}
	for _, seg := range noisy {
		if strings.Contains(lowerPath, seg) {
			return true
		}
	}
	return false
}

func hasHiddenSegment(path, homeDir string) bool {
	rel := path
	if homeDir != "" {
		rel = strings.TrimPrefix(path, filepath.Clean(homeDir))
	}
	for _, seg := range strings.Split(rel, string(filepath.Separator)) {
		if len(seg) > 1 && seg[0] == '.' {
			return true
		}
	}
	return false
}

func kindLabelFor(name string, isDir bool) string {
	if isDir {
		if strings.HasSuffix(strings.ToLower(name), ".app") {
			return "应用"
		}
		return "文件夹"
	}
	ext := strings.TrimPrefix(filepath.Ext(name), ".")
	if ext == "" || len(ext) > 8 {
		return "文件"
	}
	return strings.ToUpper(ext)
}
