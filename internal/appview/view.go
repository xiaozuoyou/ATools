package appview

import (
	"slices"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"atools/internal/feature"
)

const (
	PanelWidth  = 680
	PanelHeight = 480

	thumbWidth  = 56
	thumbHeight = 36
	thumbMaxPx  = 144
	maxThumbs   = 256
)

var searchIcon = ui.MustParseSVG([]byte(
	`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><circle cx="11" cy="11" r="8"/><path d="m21 21-4.3-4.3"/></svg>`,
))

// Options configures the universal launcher Panel.
type Options struct {
	Registry            *feature.Registry
	TriggerHint         string
	OnHide              func()
	OnQuit              func()
	OnRequestPermission func()
	OnRecheckPermission func()
}

// Panel holds reactive UI state for the uTools-style universal launcher.
// All signal mutations must occur on the main thread (or via Window.Update).
type Panel struct {
	registry    *feature.Registry
	triggerHint string

	activeFeature    *ui.Signal[string]
	query            *ui.Signal[string]
	revision         *ui.Signal[uint64]
	permissionNeeded *ui.Signal[bool]
	results          *ui.Memo[[]feature.Result]
	chosen           *ui.Signal[string]

	list   *ui.ListElement[feature.Result, string]
	input  ui.Element
	thumbs map[string]*ui.Bitmap
	svgs   map[string]*ui.SVG

	onHide              func()
	onQuit              func()
	onRequestPermission func()
	onRecheckPermission func()
}

func resultsEqual(a, b []feature.Result) bool {
	return slices.EqualFunc(a, b, feature.Result.Equal)
}

// NewPanel creates a universal launcher panel backed by a feature Registry.
func NewPanel(opts Options) *Panel {
	reg := opts.Registry
	if reg == nil {
		reg = feature.NewRegistry()
	}
	hint := opts.TriggerHint
	if hint == "" {
		hint = "双击 Ctrl"
	}
	return &Panel{
		registry:            reg,
		triggerHint:         hint,
		activeFeature:       ui.NewSignal(""),
		query:               ui.NewSignal(""),
		revision:            ui.NewSignal[uint64](0),
		permissionNeeded:    ui.NewSignal(false),
		chosen:              ui.NewSignal(""),
		thumbs:              map[string]*ui.Bitmap{},
		svgs:                map[string]*ui.SVG{},
		onHide:              opts.OnHide,
		onQuit:              opts.OnQuit,
		onRequestPermission: opts.OnRequestPermission,
		onRecheckPermission: opts.OnRecheckPermission,
	}
}

// Refresh notifies the panel that underlying feature data (e.g. clipboard history) changed.
func (p *Panel) Refresh() {
	p.revision.Update(func(v uint64) uint64 { return v + 1 })
}

// SetPermissionNeeded toggles the macOS Input Monitoring permission guidance banner.
func (p *Panel) SetPermissionNeeded(needed bool) {
	p.permissionNeeded.Set(needed)
}

// PrepareShow resets the panel to root universal input mode and focuses the input box.
func (p *Panel) PrepareShow() {
	p.activeFeature.Set("")
	p.query.Set("")
	p.Refresh()
	if p.results != nil {
		res := p.results.Peek()
		if len(res) > 0 {
			p.chosen.Set(res[0].ID)
			if p.list != nil && p.list.Valid() {
				p.list.ScrollTo(0, s.Start)
			}
		} else {
			p.chosen.Set("")
		}
	}
	if p.input.Valid() {
		p.input.Focus()
	}
}

var (
	pageStyle   = s.Of(s.Width(s.Fill), s.Height(s.Fill))
	searchStyle = s.Of(s.Direction(s.Horizontal), s.Padding(14, 18), s.Gap(10), s.Align(s.Center))
	glassStyle  = s.Of(s.FontSize(18), s.TextColor(s.Palette.TextMuted), s.NoShrink(true))
	chipStyle   = s.Of(
		s.Direction(s.Horizontal),
		s.Align(s.Center),
		s.Gap(6),
		s.Padding(4, 10),
		s.Radius(8),
		s.NoShrink(true),
		s.Background(s.Palette.Accent.Alpha(0.16)),
		s.TextColor(s.Palette.Accent),
		s.Hover(s.Background(s.Palette.Accent.Alpha(0.24))),
	)
	chipTextStyle = s.Of(s.FontSize(13), s.FontWeight(s.Semibold))
	inputStyle    = s.Of(s.Grow(1), s.FontSize(20), s.Background(s.Transparent), s.BorderColor(s.Transparent), s.Focused(s.BorderColor(s.Transparent)))

	permBarStyle = s.Of(
		s.Direction(s.Horizontal),
		s.Align(s.Center),
		s.Padding(8, 16),
		s.Gap(8),
		s.Background(s.Palette.SurfaceHover),
	)
	permTextStyle = s.Of(s.Grow(1), s.FontSize(12), s.TextColor(s.Palette.Text))

	resultsStyle = s.Of(s.Grow(1), s.Height(0))
	listStyle    = s.Of(s.Grow(1), s.Padding(6), s.Background(s.Transparent))
	emptyStyle   = s.Of(s.Position(s.Absolute), s.Top(6), s.Left(6), s.Padding(16), s.TextColor(s.Palette.TextMuted))
	footerStyle  = s.Of(s.Direction(s.Horizontal), s.Padding(8, 16), s.Gap(16), s.Align(s.Center))
	hintStyle    = s.Of(s.FontSize(11), s.TextColor(s.Palette.TextMuted))

	rowOuter = s.Of(s.Padding(0), s.Background(s.Transparent))
	rowBase  = s.Of(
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

	featureIconBox = s.Of(
		s.Width(32),
		s.Height(32),
		s.NoShrink(true),
		s.Radius(8),
		s.Align(s.Center),
		s.Justify(s.Center),
		s.Background(s.Palette.Accent.Alpha(0.14)),
	)
	actionIconBox = s.Of(
		s.Width(32),
		s.Height(32),
		s.NoShrink(true),
		s.Radius(8),
		s.Align(s.Center),
		s.Justify(s.Center),
		s.Background(s.Palette.Surface),
	)
	iconGlyphStyle = s.Of(s.FontSize(16))

	thumbFrame = s.Of(
		s.Width(thumbWidth),
		s.Height(thumbHeight),
		s.NoShrink(true),
		s.Radius(6),
		s.Overflow(s.Clip),
		s.Background(s.Palette.Surface),
	)
	thumbFill     = s.Of(s.Width(s.Fill), s.Height(s.Fill))
	bodyColStyle  = s.Of(s.Grow(1), s.MinWidth(0), s.Gap(2))
	titleStyle    = s.Of(s.FontSize(14), s.SingleLine(true))
	subtitleStyle = s.Of(s.FontSize(11), s.SingleLine(true), s.Opacity(0.72))
	metaStyle     = s.Of(s.FontSize(11), s.Opacity(0.72), s.NoShrink(true))
)

// View constructs the MyGo native UI tree for the universal launcher.
func (p *Panel) View() {
	c := ui.Current()
	p.results = ui.NewMemoFunc(func() []feature.Result {
		_ = p.revision.Get()
		return p.registry.Search(p.activeFeature.Get(), p.query.Get())
	}, resultsEqual)

	ui.WatchFunc(p.results.Get, func(res, _ []feature.Result) {
		p.pruneThumbnails(res)
		if len(res) == 0 {
			p.chosen.Set("")
			return
		}
		cur := p.chosen.Peek()
		if cur != "" && slices.ContainsFunc(res, func(it feature.Result) bool { return it.ID == cur }) {
			return
		}
		p.chosen.Set(res[0].ID)
	}, resultsEqual)

	vibrant := c.Vibrancy()
	c.Root().Style(s.Dynamic(func() s.Attr {
		if vibrant.Get() {
			return s.Background(s.Transparent)
		}
		return s.Attr{}
	}))

	ui.Shortcut(0, ui.KeyEscape, p.hide)
	ui.Shortcut(ui.Cmd, ui.KeyW, p.hide)
	ui.Shortcut(0, ui.KeyDown, func() { p.move(1) })
	ui.Shortcut(0, ui.KeyUp, func() { p.move(-1) })
	ui.Shortcut(0, ui.KeyEnter, p.confirmSelected)
	ui.Shortcut(0, ui.KeyBackspace, func() {
		if p.activeFeature.Peek() != "" && p.query.Peek() == "" {
			p.exitFeature()
		}
	})
	ui.Shortcut(ui.Cmd, ui.KeyQ, func() {
		if p.onQuit != nil {
			p.onQuit()
		}
	})

	ui.Column().Style(pageStyle).Children(func() {
		ui.Row().Style(searchStyle).Children(func() {
			ui.Icon(searchIcon).Style(glassStyle)
			ui.Show(func() bool { return p.activeFeature.Get() != "" }, func() {
				ui.Row().
					Style(chipStyle).
					Label("退出当前功能").
					OnClick(p.exitFeature).
					Children(func() {
						ui.Text(func() string {
							if f, ok := p.registry.Get(p.activeFeature.Get()); ok {
								return f.Meta().Name + " ×"
							}
							return ""
						}).Style(chipTextStyle)
					})
			})
			p.input = ui.TextInput(p.query).
				Placeholder(func() string {
					if id := p.activeFeature.Get(); id != "" {
						if f, ok := p.registry.Get(id); ok && f.Meta().Placeholder != "" {
							return f.Meta().Placeholder
						}
					}
					return "输入关键词或功能名…"
				}).
				OnSubmit(p.confirmSelected).
				Label("万能搜索框").
				Style(inputStyle)
		})
		ui.Divider()

		ui.Show(func() bool { return p.permissionNeeded.Get() }, func() {
			ui.Row().Style(permBarStyle).Children(func() {
				ui.Text("未开启「输入监控」权限，双击 Ctrl 暂不可用").Style(permTextStyle)
				ui.PrimaryButton("前往授权").OnClick(func() {
					if p.onRequestPermission != nil {
						p.onRequestPermission()
					}
				})
				ui.Button("重新检查").OnClick(func() {
					if p.onRecheckPermission != nil {
						p.onRecheckPermission()
					}
				})
			})
			ui.Divider()
		})

		ui.Box().Style(resultsStyle).Children(func() {
			p.list = ui.List(p.results, func(r feature.Result) string { return r.ID }, p.renderRow).
				Select(p.chosen).
				KeepOffset(true).
				RowLabel(func(r feature.Result) string { return r.Title }).
				RowStyle(rowOuter).
				Style(listStyle)
			ui.Show(func() bool { return len(p.results.Get()) == 0 }, func() {
				ui.Text(func() string {
					if p.query.Get() == "" {
						return "暂无记录"
					}
					return "无匹配结果"
				}).Style(emptyStyle)
			})
		})
		ui.Divider()

		ui.Row().Style(footerStyle).Children(func() {
			ui.Text(func() string {
				status := p.triggerHint
				if p.permissionNeeded.Get() {
					status += " · 需授权"
				}
				if p.activeFeature.Get() != "" {
					return status + " · 点标签返回"
				}
				return status
			}).Style(hintStyle, s.Grow(1))
			ui.Text("↑↓ 选择   ↵ 执行   Esc 隐藏").Style(hintStyle)
		})
	})
}

func (p *Panel) renderRow(res feature.Result, r ui.ListRow) {
	ui.Row().
		Style(s.Dynamic(func() s.Attr {
			if r.Selected() {
				return rowSelected
			}
			return rowBase
		})).
		OnClick(func() {
			p.chosen.Set(res.ID)
			p.activate(res)
		}).
		Children(func() {
			if res.LoadImage != nil {
				if bm := p.thumbnailOf(res); bm != nil {
					ui.Box().Style(thumbFrame).Children(func() {
						ui.Image(bm).Fit(ui.Cover).Style(thumbFill)
					})
				}
			} else if svg := p.svgOf(res.IconSVG); svg != nil {
				boxStyle := actionIconBox
				if res.Kind == feature.ResultEnter {
					boxStyle = featureIconBox
				}
				ui.Box().Style(boxStyle).Children(func() {
					ui.Icon(svg).Style(iconGlyphStyle)
				})
			}

			ui.Column().Style(bodyColStyle).Children(func() {
				ui.Text(res.Title).Style(titleStyle)
				if res.Subtitle != "" {
					ui.Text(res.Subtitle).Style(subtitleStyle)
				}
			})

			if res.Meta != "" {
				ui.Text(res.Meta).Style(metaStyle)
			}
		})
}

func (p *Panel) move(delta int) {
	res := p.results.Peek()
	if len(res) == 0 {
		return
	}
	idx := slices.IndexFunc(res, func(it feature.Result) bool { return it.ID == p.chosen.Peek() })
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
	idx := slices.IndexFunc(res, func(it feature.Result) bool { return it.ID == p.chosen.Peek() })
	if idx < 0 {
		idx = 0
	}
	p.activate(res[idx])
}

func (p *Panel) activate(res feature.Result) {
	switch res.Kind {
	case feature.ResultEnter:
		p.activeFeature.Set(res.FeatureID)
		p.query.Set("")
		if p.list != nil && p.list.Valid() {
			p.list.ScrollTo(0, s.Start)
		}
		if p.input.Valid() {
			p.input.Focus()
		}
	case feature.ResultAction:
		if res.Execute != nil {
			_ = res.Execute()
		}
		p.hide()
	}
}

func (p *Panel) exitFeature() {
	p.activeFeature.Set("")
	p.query.Set("")
	if p.input.Valid() {
		p.input.Focus()
	}
}

func (p *Panel) hide() {
	if p.onHide != nil {
		p.onHide()
	}
}

func (p *Panel) svgOf(raw []byte) *ui.SVG {
	if len(raw) == 0 {
		return nil
	}
	key := string(raw)
	if svg, ok := p.svgs[key]; ok {
		return svg
	}
	svg, err := ui.ParseSVG(raw)
	if err != nil {
		p.svgs[key] = nil
		return nil
	}
	p.svgs[key] = svg
	return svg
}

func (p *Panel) thumbnailOf(res feature.Result) *ui.Bitmap {
	key := res.ImageKey
	if key == "" {
		key = res.ID
	}
	if bm, ok := p.thumbs[key]; ok {
		return bm
	}
	if res.LoadImage == nil {
		return nil
	}
	data, err := res.LoadImage()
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

func (p *Panel) pruneThumbnails(res []feature.Result) {
	if len(p.thumbs) <= maxThumbs {
		return
	}
	keep := make(map[string]struct{}, len(res))
	for _, it := range res {
		if it.LoadImage == nil {
			continue
		}
		key := it.ImageKey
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
