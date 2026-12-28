package clipboardfeature

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"atools/internal/feature"
	"atools/internal/history"
	"atools/internal/icons"
	"atools/internal/version"
)

const (
	FeatureID         = "clipboard"
	defaultRootSearch = 12

	TabAll   = "all"
	TabText  = "text"
	TabImage = "image"
	TabFiles = "files"
)

var categoryTabs = []feature.ScopedTab{
	{ID: TabAll, Label: "全部"},
	{ID: TabText, Label: "文本"},
	{ID: TabImage, Label: "图片"},
	{ID: TabFiles, Label: "文件"},
}

// Feature exposes clipboard history as a pluggable ATools mini-tool.
type Feature struct {
	store     *history.Store
	writeBack func(history.Item) error
	now       func() time.Time
	homeDir   func() (string, error)
}

var _ feature.ScopedTabFeature = (*Feature)(nil)

// New creates the clipboard history feature backed by store.
func New(store *history.Store, writeBack func(history.Item) error) *Feature {
	return &Feature{
		store:     store,
		writeBack: writeBack,
		now:       time.Now,
		homeDir:   os.UserHomeDir,
	}
}

// Meta describes the clipboard history tool.
func (f *Feature) Meta() feature.Metadata {
	return feature.Metadata{
		ID:             FeatureID,
		Name:           "剪贴板",
		Description:    "记录并搜索文本、图片与文件剪贴板历史，一键写回",
		Version:        version.Current,
		Keywords:       []string{"剪贴板", "剪贴板历史", "历史", "复制", "clipboard", "clip", "cb", "jqb"},
		Placeholder:    "搜索剪贴板历史…",
		IconPNG:        icons.PNG("clipboard"),
		DefaultEnabled: true,
	}
}

// ScopedTabs returns the category filter tabs shown at the top of the clipboard view.
func (f *Feature) ScopedTabs() []feature.ScopedTab {
	return categoryTabs
}

// Match returns tool entry + matching clipboard records for non-empty root queries.
// Empty query returns nil so the home screen stays a clean tool-navigation grid.
func (f *Feature) Match(query string) []feature.Result {
	trimmed := strings.TrimSpace(query)
	if trimmed == "" {
		return nil
	}

	items := f.store.Items()
	meta := f.Meta()
	var out []feature.Result

	if score, ok := feature.MatchKeywords(meta, trimmed); ok {
		metaText := "暂无记录"
		if len(items) > 0 {
			metaText = fmt.Sprintf("%d 条", len(items))
		}
		out = append(out, feature.EnterResult(meta, metaText, score+60))
	}

	filtered := history.Filter(items, trimmed)
	limit := min(len(filtered), defaultRootSearch)
	for _, it := range filtered[:limit] {
		out = append(out, f.itemResult(it, true, 40))
	}
	return out
}

// MatchScoped returns all matching clipboard items inside the clipboard tool view.
func (f *Feature) MatchScoped(query string) []feature.Result {
	return f.MatchScopedTab(TabAll, query)
}

// MatchScopedTab returns clipboard items matching both the active category tab and query.
func (f *Feature) MatchScopedTab(tabID, query string) []feature.Result {
	kind := kindForTab(tabID)
	filtered := history.FilterByKind(f.store.Items(), kind, query)
	out := make([]feature.Result, 0, len(filtered))
	for _, it := range filtered {
		out = append(out, f.itemResult(it, false, 50))
	}
	return out
}

func kindForTab(tabID string) history.Kind {
	switch tabID {
	case TabText:
		return history.KindText
	case TabImage:
		return history.KindImage
	case TabFiles:
		return history.KindFiles
	default:
		return ""
	}
}

func (f *Feature) itemResult(item history.Item, inRoot bool, score int) feature.Result {
	timeLabel := formatTime(item.UpdatedAt, f.now())
	res := feature.Result{
		ID:        "clip:" + item.ID,
		FeatureID: FeatureID,
		Kind:      feature.ResultAction,
		Meta:      timeLabel,
		Score:     score,
		Execute: func() error {
			if f.writeBack == nil {
				return nil
			}
			return f.writeBack(item)
		},
	}

	switch item.Kind {
	case history.KindImage:
		res.Title = imageTitle(item)
		if inRoot {
			res.Subtitle = "剪贴板"
		}
		res.ImageKey = item.Hash
		if res.ImageKey == "" {
			res.ImageKey = item.ID
		}
		res.LoadImage = func() ([]byte, error) {
			return f.store.ReadImage(item)
		}

	case history.KindFiles:
		res.Title = filesTitle(item.Files)
		sub := f.filesSubtitle(item.Files)
		if inRoot && sub != "" {
			res.Subtitle = "剪贴板 · " + sub
		} else if inRoot {
			res.Subtitle = "剪贴板"
		} else {
			res.Subtitle = sub
		}
		res.Meta = joinMeta(filesTag(item.Files), timeLabel)
		if inRoot {
			res.IconPNG = icons.PNG("clipboard")
		}

	default:
		// In root search, show the clipboard tool icon so rows align with other search results;
		// inside the clipboard tool view, keep text items clean without a redundant leading icon.
		res.Title = textPreview(item.Text)
		if inRoot {
			res.Subtitle = "剪贴板"
			res.IconPNG = icons.PNG("clipboard")
		}
	}
	return res
}

func imageTitle(it history.Item) string {
	if it.Width > 0 && it.Height > 0 {
		return fmt.Sprintf("图片 · %d×%d", it.Width, it.Height)
	}
	return "图片"
}

func filesTitle(paths []string) string {
	if len(paths) == 0 {
		return "文件"
	}
	first := filepath.Base(paths[0])
	if len(paths) == 1 {
		return first
	}
	return fmt.Sprintf("%s 等 %d 个文件", first, len(paths))
}

func filesTag(paths []string) string {
	if len(paths) > 1 {
		return fmt.Sprintf("%d 个文件", len(paths))
	}
	return "文件"
}

func (f *Feature) filesSubtitle(paths []string) string {
	if len(paths) == 0 {
		return ""
	}
	if len(paths) == 1 {
		return f.compactPath(paths[0])
	}
	dir := f.compactPath(filepath.Dir(paths[0]))
	names := make([]string, 0, min(len(paths), 3))
	for i := 0; i < len(paths) && i < 3; i++ {
		names = append(names, filepath.Base(paths[i]))
	}
	summary := strings.Join(names, ", ")
	if len(paths) > 3 {
		summary += "…"
	}
	if dir != "" && dir != "." {
		return dir + " · " + summary
	}
	return summary
}

func (f *Feature) compactPath(p string) string {
	if f.homeDir != nil {
		if home, err := f.homeDir(); err == nil && home != "" {
			if p == home {
				return "~"
			}
			if strings.HasPrefix(p, home+string(filepath.Separator)) {
				return "~" + p[len(home):]
			}
		}
	}
	return p
}

func joinMeta(parts ...string) string {
	var nonEmpty []string
	for _, p := range parts {
		if strings.TrimSpace(p) != "" {
			nonEmpty = append(nonEmpty, p)
		}
	}
	return strings.Join(nonEmpty, " · ")
}

func textPreview(raw string) string {
	collapsed := strings.Join(strings.Fields(raw), " ")
	runes := []rune(collapsed)
	if len(runes) > 120 {
		return string(runes[:120]) + "…"
	}
	return collapsed
}

func formatTime(ts, now time.Time) string {
	if ts.IsZero() {
		return ""
	}
	local := ts.Local()
	nowLocal := now.Local()
	if local.Year() == nowLocal.Year() && local.YearDay() == nowLocal.YearDay() {
		return local.Format("15:04")
	}
	return local.Format("01-02 15:04")
}
