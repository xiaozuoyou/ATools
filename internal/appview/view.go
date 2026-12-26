package appview

import (
	"fmt"
	"runtime"
	"slices"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"atools/internal/history"
)

const (
	PanelWidth  = 680
	PanelHeight = 460

	thumbWidth  = 56
	thumbHeight = 36
	thumbMaxPx  = 144
)

var searchIcon = ui.MustParseSVG([]byte(
	`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><circle cx="11" cy="11" r="8"/><path d="m21 21-4.3-4.3"/></svg>`,
))

// Options configures a Panel instance.
type Options struct {
	Shortcut  string
	OnSelect  func(history.Item) error
	OnHide    func()
	OnQuit    func()
	LoadImage func(history.Item) ([]byte, error)
	Now       func() time.Time
}

// Panel holds reactive UI state for the clipboard history launcher window.
// All signal mutations must occur on the main thread (or via Window.Update).
type Panel struct {
	items        *ui.Signal[[]history.Item]
	query        *ui.Signal[string]
	results      *ui.Memo[[]history.Item]
	chosen       *ui.Signal[string]
	list         *ui.ListElement[history.Item, string]
	input        ui.Element
	thumbs       map[string]*ui.Bitmap
	shortcutText string

	onSelect  func(history.Item) error
	onHide    func()
	onQuit    func()
	loadImage func(history.Item) ([]byte, error)
	now       func() time.Time
}

func itemsEqual(a, b []history.Item) bool {
	return slices.EqualFunc(a, b, history.Item.Equal)
}

// NewPanel creates a new clipboard history panel state model.
func NewPanel(opts Options) *Panel {
	nowFn := opts.Now
	if nowFn == nil {
		nowFn = time.Now
	}
	return &Panel{
		items:        ui.NewSignalFunc[[]history.Item](nil, itemsEqual),
		query:        ui.NewSignal(""),
		chosen:       ui.NewSignal(""),
		thumbs:       map[string]*ui.Bitmap{},
		shortcutText: FormatShortcut(opts.Shortcut),
		onSelect:     opts.OnSelect,
		onHide:       opts.OnHide,
		onQuit:       opts.OnQuit,
		loadImage:    opts.LoadImage,
		now:          nowFn,
	}
}

// SetItems replaces the history items shown by the panel and prunes unused thumbnails.
func (p *Panel) SetItems(items []history.Item) {
	cloned := slices.Clone(items)
	p.pruneThumbnails(cloned)
	p.items.Set(cloned)
}

// PrepareShow resets the search query, selects the newest entry, and focuses the search box.
func (p *Panel) PrepareShow() {
	p.query.Set("")
	items := p.items.Peek()
	if len(items) > 0 {
		p.chosen.Set(items[0].ID)
		if p.list != nil && p.list.Valid() {
			p.list.ScrollTo(0, s.Start)
		}
	} else {
		p.chosen.Set("")
	}
	if p.input.Valid() {
		p.input.Focus()
	}
}

var (
	pageStyle    = s.Of(s.Width(s.Fill), s.Height(s.Fill))
	searchStyle  = s.Of(s.Direction(s.Horizontal), s.Padding(14, 18), s.Gap(10), s.Align(s.Center))
	glassStyle   = s.Of(s.FontSize(18), s.TextColor(s.Palette.TextMuted))
	inputStyle   = s.Of(s.Grow(1), s.FontSize(18), s.Background(s.Transparent), s.BorderColor(s.Transparent), s.Focused(s.BorderColor(s.Transparent)))
	resultsStyle = s.Of(s.Grow(1), s.Height(0))
	listStyle    = s.Of(s.Grow(1), s.Padding(6), s.Background(s.Transparent))
	emptyStyle   = s.Of(s.Position(s.Absolute), s.Top(6), s.Left(6), s.Padding(16), s.TextColor(s.Palette.TextMuted))
	footerStyle  = s.Of(s.Direction(s.Horizontal), s.Padding(8, 16), s.Gap(16), s.Align(s.Center))
	hintStyle    = s.Of(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
	rowOuter     = s.Of(s.Padding(0), s.Background(s.Transparent))
	rowBase      = s.Of(
		s.Direction(s.Horizontal),
		s.Padding(8, 12),
		s.Gap(12),
		s.Align(s.Center),
		s.Radius(8),
		s.Width(s.Fill),
		s.Hover(s.Background(s.Palette.SurfaceHover)),
	)
	rowSelected = s.Of(
		s.Direction(s.Horizontal),
		s.Padding(8, 12),
		s.Gap(12),
		s.Align(s.Center),
		s.Radius(8),
		s.Width(s.Fill),
		s.Background(s.Palette.Accent.Alpha(0.88)),
		s.TextColor(s.Palette.AccentText),
	)
	thumbFrame = s.Of(
		s.Width(thumbWidth),
		s.Height(thumbHeight),
		s.NoShrink(true),
		s.Radius(6),
		s.Overflow(s.Clip),
		s.Background(s.Palette.Surface),
	)
	thumbFill    = s.Of(s.Width(s.Fill), s.Height(s.Fill))
	bodyColStyle = s.Of(s.Grow(1), s.MinWidth(0), s.Gap(2))
	previewStyle = s.Of(s.FontSize(14), s.SingleLine(true))
	metaStyle    = s.Of(s.FontSize(11), s.Opacity(0.72), s.NoShrink(true))
)

// View builds the MyGo native UI tree for the panel.
func (p *Panel) View() {
	c := ui.Current()
	p.results = ui.NewMemoFunc(func() []history.Item {
		return history.Filter(p.items.Get(), p.query.Get())
	}, itemsEqual)

	ui.WatchFunc(p.results.Get, func(res, _ []history.Item) {
		if len(res) == 0 {
			p.chosen.Set("")
			return
		}
		cur := p.chosen.Peek()
		if cur != "" && slices.ContainsFunc(res, func(it history.Item) bool { return it.ID == cur }) {
			return
		}
		p.chosen.Set(res[0].ID)
	}, itemsEqual)

	vibrant := c.Vibrancy()
	c.Root().Style(s.Dynamic(func() s.Attr {
		if vibrant.Get() {
			return s.Background(s.Transparent)
		}
		return s.Attr{}
	}))

	ui.Shortcut(0, ui.KeyEscape, p.hide)
	ui.Shortcut(0, ui.KeyDown, func() { p.move(1) })
	ui.Shortcut(0, ui.KeyUp, func() { p.move(-1) })
	ui.Shortcut(0, ui.KeyEnter, p.confirmSelected)
	ui.Shortcut(ui.Cmd, ui.KeyQ, func() {
		if p.onQuit != nil {
			p.onQuit()
		}
	})

	ui.Column().Style(pageStyle).Children(func() {
		ui.Row().Style(searchStyle).Children(func() {
			ui.Icon(searchIcon).Style(glassStyle)
			p.input = ui.TextInput(p.query).
				Placeholder("搜索剪贴板历史…").
				OnSubmit(p.confirmSelected).
				Label("搜索剪贴板历史").
				Style(inputStyle)
		})
		ui.Divider()
		ui.Box().Style(resultsStyle).Children(func() {
			p.list = ui.List(p.results, func(it history.Item) string { return it.ID }, p.renderRow).
				Select(p.chosen).
				KeepOffset(true).
				RowLabel(rowLabel).
				RowStyle(rowOuter).
				Style(listStyle)
			ui.Show(func() bool { return len(p.results.Get()) == 0 }, func() {
				ui.Text(func() string {
					if len(p.items.Get()) == 0 {
						return "暂无剪贴板记录"
					}
					return "无匹配结果"
				}).Style(emptyStyle)
			})
		})
		ui.Divider()
		ui.Row().Style(footerStyle).Children(func() {
			ui.Text(func() string {
				n := len(p.results.Get())
				if p.shortcutText != "" {
					return fmt.Sprintf("%s · %d 条", p.shortcutText, n)
				}
				return fmt.Sprintf("%d 条", n)
			}).Style(hintStyle, s.Grow(1))
			ui.Text("↑↓ 选择   ↵ 写入   Esc 隐藏").Style(hintStyle)
		})
	})
}

func (p *Panel) renderRow(item history.Item, r ui.ListRow) {
	ui.Row().
		Style(s.Dynamic(func() s.Attr {
			if r.Selected() {
				return rowSelected
			}
			return rowBase
		})).
		OnClick(func() {
			p.chosen.Set(item.ID)
			p.pick(item)
		}).
		Children(func() {
			if item.Kind == history.KindImage {
				if bm := p.thumbnailOf(item); bm != nil {
					ui.Box().Style(thumbFrame).Children(func() {
						ui.Image(bm).Fit(ui.Cover).Style(thumbFill)
					})
				}
				ui.Column().Style(bodyColStyle).Children(func() {
					ui.Text(imageTitle(item)).Style(previewStyle)
				})
			} else {
				ui.Column().Style(bodyColStyle).Children(func() {
					ui.Text(textPreview(item.Text)).Style(previewStyle)
				})
			}
			ui.Text(formatTime(item.UpdatedAt, p.now())).Style(metaStyle)
		})
}

func (p *Panel) move(delta int) {
	res := p.results.Peek()
	if len(res) == 0 {
		return
	}
	idx := slices.IndexFunc(res, func(it history.Item) bool { return it.ID == p.chosen.Peek() })
	if idx < 0 {
		idx = 0
	} else {
		idx = max(0, min(idx+delta, len(res)-1))
	}
	p.chosen.Set(res[idx].ID)
	if p.list != nil && p.list.Valid() {
		p.list.ScrollTo(idx, 0)
	}
}

func (p *Panel) confirmSelected() {
	res := p.results.Peek()
	if len(res) == 0 {
		return
	}
	idx := slices.IndexFunc(res, func(it history.Item) bool { return it.ID == p.chosen.Peek() })
	if idx < 0 {
		idx = 0
	}
	p.pick(res[idx])
}

func (p *Panel) pick(item history.Item) {
	if p.onSelect != nil {
		_ = p.onSelect(item)
	}
	p.hide()
}

func (p *Panel) hide() {
	if p.onHide != nil {
		p.onHide()
	}
}

func (p *Panel) thumbnailOf(item history.Item) *ui.Bitmap {
	key := item.Hash
	if key == "" {
		key = item.ID
	}
	if bm, ok := p.thumbs[key]; ok {
		return bm
	}
	if p.loadImage == nil {
		return nil
	}
	data, err := p.loadImage(item)
	if err != nil || len(data) == 0 {
		p.thumbs[key] = nil
		return nil
	}
	bm, err := ui.DecodeBitmapScaled(data, thumbMaxPx)
	if err != nil {
		p.thumbs[key] = nil
		return nil
	}
	p.thumbs[key] = bm
	return bm
}

func (p *Panel) pruneThumbnails(items []history.Item) {
	if len(p.thumbs) == 0 {
		return
	}
	keep := make(map[string]struct{}, len(items))
	for _, it := range items {
		if it.Kind != history.KindImage {
			continue
		}
		key := it.Hash
		if key == "" {
			key = it.ID
		}
		keep[key] = struct{}{}
	}
	for k := range p.thumbs {
		if _, ok := keep[k]; !ok {
			delete(p.thumbs, k)
		}
	}
}

// FormatShortcut renders an accelerator in platform style (e.g. ⌥Space on macOS).
func FormatShortcut(shortcut string) string {
	if runtime.GOOS != "darwin" {
		return shortcut
	}
	return strings.NewReplacer(
		"CmdOrCtrl+", "⌘",
		"Cmd+", "⌘",
		"Ctrl+", "⌃",
		"Alt+", "⌥",
		"Shift+", "⇧",
	).Replace(shortcut)
}

func rowLabel(it history.Item) string {
	if it.Kind == history.KindImage {
		return imageTitle(it)
	}
	return textPreview(it.Text)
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
