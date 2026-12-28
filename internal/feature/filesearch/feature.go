package filesearchfeature

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"sync"
	"time"

	"atools/internal/feature"
	"atools/internal/icons"
	"atools/internal/version"
)

const (
	// FeatureID uniquely identifies the built-in File Search plugin.
	FeatureID = "filesearch"

	defaultDebounce = 150 * time.Millisecond
	defaultTimeout  = 5 * time.Second
	cacheTTL        = 20 * time.Second
	maxCacheEntries = 32
)

var (
	pluginIcon = icons.PNG("folder")
	folderIcon = icons.PNG("folder")
	fileIcon   = icons.PNG("file")
)

// Options configures the File Search plugin and allows injecting OS/search dependencies in tests.
type Options struct {
	OpenPath    func(path string) error
	RevealPath  func(path string) error
	CopyText    func(text string) error
	Notify      func()
	Searcher    Searcher
	Supported   *bool
	Stat        func(path string) (os.FileInfo, error)
	UserHomeDir func() (string, error)
	Debounce    time.Duration
	Timeout     time.Duration
}

type cachedSearch struct {
	entries   []Entry
	err       error
	updatedAt time.Time
}

// Feature implements the built-in Spotlight file search plugin.
type Feature struct {
	openPath    func(string) error
	revealPath  func(string) error
	copyText    func(string) error
	notify      func()
	searcher    Searcher
	supported   bool
	stat        func(string) (os.FileInfo, error)
	userHomeDir func() (string, error)
	debounce    time.Duration
	timeout     time.Duration

	mu           sync.Mutex
	closed       bool
	cache        map[string]cachedSearch
	pendingQuery string
	runningQuery string
	debounceTmr  *time.Timer
	cancelHome   context.CancelFunc
}

var (
	_ feature.Feature           = (*Feature)(nil)
	_ feature.CustomViewFeature = (*Feature)(nil)
)

// New creates a new File Search plugin with the given options.
func New(opts Options) *Feature {
	homeFn := opts.UserHomeDir
	if homeFn == nil {
		homeFn = os.UserHomeDir
	}
	statFn := opts.Stat
	if statFn == nil {
		statFn = os.Stat
	}
	supported := defaultSupported()
	if opts.Supported != nil {
		supported = *opts.Supported
	}
	debounce := opts.Debounce
	if debounce <= 0 {
		debounce = defaultDebounce
	}
	timeout := opts.Timeout
	if timeout <= 0 {
		timeout = defaultTimeout
	}
	homeDir, _ := homeFn()
	searcher := opts.Searcher
	if searcher == nil {
		searcher = defaultSearcher(homeDir)
	}

	return &Feature{
		openPath:    opts.OpenPath,
		revealPath:  opts.RevealPath,
		copyText:    opts.CopyText,
		notify:      opts.Notify,
		searcher:    searcher,
		supported:   supported,
		stat:        statFn,
		userHomeDir: homeFn,
		debounce:    debounce,
		timeout:     timeout,
		cache:       make(map[string]cachedSearch),
	}
}

// Meta returns plugin metadata for the home grid and Plugin Market.
func (f *Feature) Meta() feature.Metadata {
	return feature.Metadata{
		ID:          FeatureID,
		Name:        "文件搜索",
		Description: "通过 Spotlight 快速查找本地文件与文件夹",
		Version:     version.Current,
		Keywords:    []string{"文件搜索", "文件", "找文件", "搜文件", "file", "files", "filesearch", "fs", "spotlight", "mdfind"},
		Placeholder: "输入文件名关键词搜索…",
		IconPNG:     pluginIcon,
	}
}

// Supported reports whether the current platform supports Spotlight file search.
func (f *Feature) Supported() bool {
	return f.supported
}

// Close stops any pending debounce timer and cancels in-flight background searches.
func (f *Feature) Close() {
	f.mu.Lock()
	f.closed = true
	if f.debounceTmr != nil {
		f.debounceTmr.Stop()
		f.debounceTmr = nil
	}
	if f.cancelHome != nil {
		f.cancelHome()
		f.cancelHome = nil
	}
	f.pendingQuery = ""
	f.runningQuery = ""
	f.mu.Unlock()
}

// Match returns cached Spotlight file results for manual home search without blocking the UI.
// File search deliberately does not implement ContextMatcher so copying ordinary text on
// clipboard wake never hijacks the home grid or floods clipboard suggestions.
// When results are not yet cached, an asynchronous debounced search is scheduled and a
// passive loading status row is returned until notify() refreshes the panel.
func (f *Feature) Match(query string) []feature.Result {
	if !f.supported || !ShouldAutoSearch(query) {
		return nil
	}
	trimmed := strings.TrimSpace(query)
	key := cacheKey(trimmed)

	entries, hit := f.lookupCache(key)
	if !hit {
		f.scheduleHomeSearch(trimmed, key)
		if f.isSearching(key) {
			return []feature.Result{{
				ID:        FeatureID + ":loading",
				FeatureID: FeatureID,
				Kind:      feature.ResultStatus,
				Title:     "正在搜索文件…",
				Subtitle:  "后台检索本地文件与文件夹",
				Meta:      "搜索中",
				IconPNG:   pluginIcon,
				Score:     10,
			}}
		}
		return nil
	}
	if len(entries) == 0 {
		return nil
	}
	return f.buildHomeResults(trimmed, entries)
}

// MatchScoped returns ranked results for scoped search queries.
func (f *Feature) MatchScoped(query string) []feature.Result {
	trimmed := strings.TrimSpace(query)
	if trimmed == "" || !f.supported {
		return nil
	}
	key := cacheKey(trimmed)
	entries, hit := f.lookupCache(key)
	if !hit {
		f.scheduleHomeSearch(trimmed, key)
		return nil
	}
	return f.entriesToResults(entries, scopedResultLimit, 100, 75)
}

// SearchSync executes a Spotlight search synchronously under ctx and returns ranked entries.
func (f *Feature) SearchSync(ctx context.Context, query string, limit int) ([]Entry, error) {
	if !f.supported {
		return nil, ErrUnsupportedPlatform
	}
	trimmed := strings.TrimSpace(query)
	if trimmed == "" {
		return nil, nil
	}
	if limit <= 0 {
		limit = scopedResultLimit
	}

	searchCtx, cancel := context.WithTimeout(ctx, f.timeout)
	defer cancel()

	rawPaths, err := f.searcher(searchCtx, trimmed, maxRawCandidates)
	if err != nil {
		if errors.Is(err, context.DeadlineExceeded) {
			return nil, ErrSearchTimeout
		}
		return nil, err
	}
	homeDir, _ := f.userHomeDir()
	entries := RankEntries(rawPaths, trimmed, homeDir, f.stat, limit)
	f.storeCache(cacheKey(trimmed), entries, nil)
	return entries, nil
}

func (f *Feature) openEntry(entry Entry) error {
	if f.openPath == nil {
		return fmt.Errorf("无法打开「%s」：系统打开服务不可用", entry.Name)
	}
	if _, err := f.stat(entry.Path); err != nil {
		return fmt.Errorf("无法打开「%s」：文件不存在或已被移动", entry.Name)
	}
	if err := f.openPath(entry.Path); err != nil {
		return fmt.Errorf("无法打开「%s」：%w", entry.Name, err)
	}
	return nil
}

func (f *Feature) revealEntry(entry Entry) error {
	if f.revealPath == nil {
		return fmt.Errorf("无法显示「%s」：系统文件管理器服务不可用", entry.Name)
	}
	if _, err := f.stat(entry.Path); err != nil {
		return fmt.Errorf("无法显示「%s」：文件不存在或已被移动", entry.Name)
	}
	if err := f.revealPath(entry.Path); err != nil {
		return fmt.Errorf("在文件夹中显示失败：%w", err)
	}
	return nil
}

func (f *Feature) copyEntryPath(entry Entry) error {
	if f.copyText == nil {
		return fmt.Errorf("复制路径失败：剪贴板服务不可用")
	}
	if err := f.copyText(entry.Path); err != nil {
		return fmt.Errorf("复制路径失败：%w", err)
	}
	return nil
}

func (f *Feature) buildHomeResults(query string, entries []Entry) []feature.Result {
	rows := f.entriesToResults(entries, homeResultLimit, 60, 40)
	if len(entries) > homeResultLimit {
		rows = append(rows, feature.Result{
			ID:        FeatureID + ":more:" + query,
			FeatureID: FeatureID,
			Kind:      feature.ResultEnter,
			Title:     "在「文件搜索」中查看更多结果",
			Subtitle:  fmt.Sprintf("已匹配 %d 项，按回车查看全部并操作", len(entries)),
			Meta:      "进入",
			IconPNG:   pluginIcon,
			Score:     35,
			Payload:   &feature.InputPayload{Kind: feature.InputText, Text: query},
		})
	}
	return rows
}

func (f *Feature) entriesToResults(entries []Entry, limit, maxScore, minScore int) []feature.Result {
	count := min(len(entries), limit)
	out := make([]feature.Result, 0, count)
	for i := 0; i < count; i++ {
		entry := entries[i]
		icon := fileIcon
		if entry.IsDir {
			icon = folderIcon
		}
		score := max(maxScore-i*3, minScore)
		out = append(out, feature.Result{
			ID:        FeatureID + ":" + entry.Path,
			FeatureID: FeatureID,
			Kind:      feature.ResultAction,
			Title:     entry.Name,
			Subtitle:  entry.DisplayPath,
			Meta:      entry.KindLabel,
			IconPNG:   icon,
			Score:     score,
			Execute: func() error {
				return f.openEntry(entry)
			},
		})
	}
	return out
}

func cacheKey(query string) string {
	return strings.ToLower(strings.TrimSpace(query))
}

func (f *Feature) lookupCache(key string) ([]Entry, bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	item, ok := f.cache[key]
	if !ok {
		return nil, false
	}
	if time.Since(item.updatedAt) > cacheTTL {
		delete(f.cache, key)
		return nil, false
	}
	if item.err != nil {
		return nil, true
	}
	cp := make([]Entry, len(item.entries))
	copy(cp, item.entries)
	return cp, true
}

func (f *Feature) storeCache(key string, entries []Entry, err error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.cache) >= maxCacheEntries {
		var oldestKey string
		var oldestTime time.Time
		for k, v := range f.cache {
			if oldestKey == "" || v.updatedAt.Before(oldestTime) {
				oldestKey = k
				oldestTime = v.updatedAt
			}
		}
		if oldestKey != "" {
			delete(f.cache, oldestKey)
		}
	}
	cp := make([]Entry, len(entries))
	copy(cp, entries)
	f.cache[key] = cachedSearch{
		entries:   cp,
		err:       err,
		updatedAt: time.Now(),
	}
}

func (f *Feature) isSearching(key string) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	return !f.closed && (f.pendingQuery == key || f.runningQuery == key)
}

func (f *Feature) scheduleHomeSearch(query, key string) {
	f.mu.Lock()
	if f.closed {
		f.mu.Unlock()
		return
	}
	if f.pendingQuery == key || f.runningQuery == key {
		f.mu.Unlock()
		return
	}
	if f.debounceTmr != nil {
		f.debounceTmr.Stop()
		f.debounceTmr = nil
	}
	if f.cancelHome != nil {
		f.cancelHome()
		f.cancelHome = nil
	}
	f.pendingQuery = key
	delay := f.debounce
	f.debounceTmr = time.AfterFunc(delay, func() {
		f.runHomeSearch(query, key)
	})
	f.mu.Unlock()
}

func (f *Feature) runHomeSearch(query, key string) {
	f.mu.Lock()
	if f.closed || f.pendingQuery != key {
		f.mu.Unlock()
		return
	}
	f.pendingQuery = ""
	f.runningQuery = key
	ctx, cancel := context.WithCancel(context.Background())
	f.cancelHome = cancel
	f.mu.Unlock()

	_, err := f.SearchSync(ctx, query, scopedResultLimit)

	f.mu.Lock()
	stale := f.closed || f.runningQuery != key
	if f.runningQuery == key {
		f.runningQuery = ""
		f.cancelHome = nil
	}
	f.mu.Unlock()
	cancel()

	if stale || errors.Is(err, context.Canceled) {
		return
	}
	if err != nil {
		f.storeCache(key, nil, err)
	}
	if f.notify != nil {
		f.notify()
	}
}
