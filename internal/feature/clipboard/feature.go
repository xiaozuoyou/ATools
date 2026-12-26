package clipboardfeature

import (
	"fmt"
	"strings"
	"time"

	"atools/internal/feature"
	"atools/internal/history"
	"atools/internal/version"
)

const (
	FeatureID         = "clipboard"
	accentColor       = "#3B82F6"
	defaultRootSearch = 12
)

var clipboardIconSVG = []byte(
	`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><rect x="9" y="2" width="6" height="4" rx="1"/><path d="M8 4H6a2 2 0 0 0-2 2v14a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2V6a2 2 0 0 0-2-2h-2"/><path d="M9 12h6"/><path d="M9 16h4"/></svg>`,
)

var textItemIconSVG = []byte(
	`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M4 6h16"/><path d="M4 12h16"/><path d="M4 18h10"/></svg>`,
)

// Feature exposes clipboard history as a pluggable ATools mini-tool.
type Feature struct {
	store     *history.Store
	writeBack func(history.Item) error
	now       func() time.Time
}

// New creates the clipboard history feature backed by store.
func New(store *history.Store, writeBack func(history.Item) error) *Feature {
	return &Feature{
		store:     store,
		writeBack: writeBack,
		now:       time.Now,
	}
}

// Meta describes the clipboard history tool.
func (f *Feature) Meta() feature.Metadata {
	return feature.Metadata{
		ID:             FeatureID,
		Name:           "剪贴板",
		Description:    "记录并搜索纯文本与图片剪贴板历史，一键写回",
		Version:        version.Current,
		Keywords:       []string{"剪贴板", "剪贴板历史", "历史", "复制", "clipboard", "clip", "cb", "jqb"},
		Placeholder:    "搜索剪贴板历史…",
		IconSVG:        clipboardIconSVG,
		Color:          accentColor,
		DefaultEnabled: true,
	}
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
		out = append(out, f.itemResult(it, "剪贴板", 40))
	}
	return out
}

// MatchScoped returns all matching clipboard items inside the clipboard tool view.
func (f *Feature) MatchScoped(query string) []feature.Result {
	filtered := history.Filter(f.store.Items(), query)
	out := make([]feature.Result, 0, len(filtered))
	for _, it := range filtered {
		out = append(out, f.itemResult(it, "", 50))
	}
	return out
}

func (f *Feature) itemResult(item history.Item, subtitle string, score int) feature.Result {
	res := feature.Result{
		ID:        "clip:" + item.ID,
		FeatureID: FeatureID,
		Kind:      feature.ResultAction,
		Subtitle:  subtitle,
		Meta:      formatTime(item.UpdatedAt, f.now()),
		Score:     score,
		Execute: func() error {
			if f.writeBack == nil {
				return nil
			}
			return f.writeBack(item)
		},
	}

	if item.Kind == history.KindImage {
		res.Title = imageTitle(item)
		res.ImageKey = item.Hash
		if res.ImageKey == "" {
			res.ImageKey = item.ID
		}
		res.LoadImage = func() ([]byte, error) {
			return f.store.ReadImage(item)
		}
	} else {
		res.Title = textPreview(item.Text)
		res.IconSVG = textItemIconSVG
	}
	return res
}

func imageTitle(it history.Item) string {
	if it.Width > 0 && it.Height > 0 {
		return fmt.Sprintf("图片 · %d×%d", it.Width, it.Height)
	}
	return "图片"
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
