package launcherfeature

import (
	"cmp"
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/mozillazg/go-pinyin"

	"atools/internal/feature"
	"atools/internal/icons"
	"atools/internal/version"
)

const FeatureID = "launcher"

var icon = icons.PNG("launcher")

type application struct {
	root, path, name string
	keys             []string
}

type Feature struct {
	roots       []string
	displayName func(string) string
	open        func(string) error
	notify      func()
	mu          sync.Mutex
	scanning    bool
	updated     time.Time
	apps        []application
}

func New(open func(string) error, notify func()) *Feature {
	return &Feature{roots: applicationRoots(), displayName: localizedName, open: open, notify: notify}
}

func (tool *Feature) Meta() feature.Metadata {
	return feature.Metadata{
		ID:          FeatureID,
		Name:        "应用启动器",
		Description: "搜索并打开 Mac 上的应用",
		Keywords:    []string{"应用", "打开应用", "app", "launcher"},
		Placeholder: "搜索应用，输入「刷新」更新列表",
		IconPNG:     icon,
		Version:     version.Current,
	}
}

func (tool *Feature) Refresh() {
	tool.mu.Lock()
	defer tool.mu.Unlock()
	if tool.scanning {
		return
	}
	tool.scanning = true
	go func() {
		apps := tool.scan()
		tool.mu.Lock()
		tool.apps = apps
		tool.updated = time.Now()
		tool.scanning = false
		tool.mu.Unlock()
		if tool.notify != nil {
			tool.notify()
		}
	}()
}

func normalize(value string) string { return strings.ToLower(strings.Join(strings.Fields(value), "")) }

func searchKeys(names ...string) []string {
	var keys []string
	for _, name := range names {
		key := normalize(name)
		if slices.Contains(keys, key) {
			continue
		}
		keys = append(keys, key)
		if !strings.ContainsFunc(key, func(char rune) bool { return unicode.Is(unicode.Han, char) }) {
			continue
		}
		args := pinyin.NewArgs()
		args.Fallback = func(char rune, _ pinyin.Args) []string { return []string{string(char)} }
		keys = append(keys, strings.Join(pinyin.LazyPinyin(key, args), ""))
		args.Style = pinyin.FirstLetter
		keys = append(keys, strings.Join(pinyin.LazyPinyin(key, args), ""))
	}
	return keys
}

func (app application) score(query string) int {
	best := 0
	for _, key := range app.keys {
		switch {
		case key == query:
			return 160
		case strings.HasPrefix(key, query):
			best = max(best, 149)
		case strings.Contains(key, query):
			best = max(best, 130)
		}
	}
	return best
}

func (tool *Feature) MatchInput(input feature.InputPayload) []feature.Result {
	if input.Kind != feature.InputText {
		return nil
	}
	return tool.Match(input.Text)
}

func (tool *Feature) Match(query string) []feature.Result {
	if strings.TrimSpace(query) == "" {
		return nil
	}
	rows := tool.search(query)
	return rows[:min(len(rows), 8)]
}

func (tool *Feature) MatchScoped(query string) []feature.Result {
	if strings.TrimSpace(query) == "刷新" {
		return []feature.Result{{
			ID: FeatureID + ":refresh", FeatureID: FeatureID, Kind: feature.ResultAction,
			Title: "刷新应用列表", IconPNG: icon,
			Execute: func() error { tool.Refresh(); return nil },
		}}
	}
	return tool.search(query)
}

func (tool *Feature) search(query string) []feature.Result {
	tool.mu.Lock()
	apps, updated := tool.apps, tool.updated
	tool.mu.Unlock()
	if time.Since(updated) > time.Minute {
		tool.Refresh()
	}
	query = normalize(query)
	var rows []feature.Result
	for _, app := range apps {
		score := app.score(query)
		if score == 0 {
			continue
		}
		rows = append(rows, feature.Result{
			ID:        FeatureID + ":" + app.path,
			FeatureID: FeatureID,
			Title:     app.name,
			Subtitle:  app.path,
			Meta:      "打开",
			Kind:      feature.ResultAction,
			IconPNG:   icon,
			Score:     score,
			Execute: func() error {
				if !validBundle(app.root, app.path) {
					return fmt.Errorf("无法打开「%s」：应用已移走或损坏，请刷新应用列表", app.name)
				}
				if tool.open == nil {
					return fmt.Errorf("无法打开「%s」：系统启动服务不可用", app.name)
				}
				if err := tool.open(app.path); err != nil {
					return fmt.Errorf("无法打开「%s」：%w", app.name, err)
				}
				return nil
			},
		})
	}
	slices.SortFunc(rows, func(left, right feature.Result) int {
		return cmp.Or(cmp.Compare(right.Score, left.Score), strings.Compare(left.Title, right.Title), strings.Compare(left.ID, right.ID))
	})
	return rows
}
