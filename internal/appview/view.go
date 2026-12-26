package appview

import (
	"slices"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"atools/internal/feature"
)

const (
	PanelWidth  = 680
	PanelHeight = 460

	homeCols = 6

	thumbWidth  = 56
	thumbHeight = 36
	thumbMaxPx  = 144
	maxThumbs   = 256
)

var searchIcon = ui.MustParseSVG([]byte(
	`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><circle cx="11" cy="11" r="8"/><path d="m21 21-4.3-4.3"/></svg>`,
))

// Options configures the uTools-style launcher Panel.
type Options struct {
	Registry            *feature.Registry
	TriggerHint         string
	InitialRecent       []string
	OnRecordRecent      func(featureID string) []string
	OnHide              func()
	OnQuit              func()
	OnRequestPermission func()
	OnRecheckPermission func()
}

// Panel holds reactive UI state for the uTools-style launcher.
// All signal mutations must occur on the main thread (or via App.WhenReady).
type Panel struct {
	registry    *feature.Registry
	triggerHint string

	activeFeature    *ui.Signal[string]
	query            *ui.Signal[string]
	revision         *ui.Signal[uint64]
	permissionNeeded *ui.Signal[bool]
	recentIDs        *ui.Signal[[]string]
	homeTools        *ui.Memo[[]feature.Metadata]
	homeChosen       *ui.Signal[string]
	results          *ui.Memo[[]feature.Result]
	chosen           *ui.Signal[string]

	list   *ui.ListElement[feature.Result, string]
	input  ui.Element
	thumbs map[string]*ui.Bitmap
	svgs   map[string]*ui.SVG

	onRecordRecent      func(featureID string) []string
	onHide              func()
	onQuit              func()
	onRequestPermission func()
	onRecheckPermission func()
}

func resultsEqual(a, b []feature.Result) bool {
	return slices.EqualFunc(a, b, feature.Result.Equal)
}

func metasEqual(a, b []feature.Metadata) bool {
	return slices.EqualFunc(a, b, feature.Metadata.Equal)
}

// NewPanel creates a uTools-style launcher panel backed by a feature Registry.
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
		recentIDs:           ui.NewSignalFunc(slices.Clone(opts.InitialRecent), slices.Equal),
		homeChosen:          ui.NewSignal(""),
		chosen:              ui.NewSignal(""),
		thumbs:              map[string]*ui.Bitmap{},
		svgs:                map[string]*ui.SVG{},
		onRecordRecent:      opts.OnRecordRecent,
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

// SetRecentOrder updates the MRU feature order displayed on the home screen.
func (p *Panel) SetRecentOrder(ids []string) {
	p.recentIDs.Set(slices.Clone(ids))
}

// SetPermissionNeeded toggles the macOS Input Monitoring permission guidance banner.
func (p *Panel) SetPermissionNeeded(needed bool) {
	p.permissionNeeded.Set(needed)
}

// PrepareShow resets the panel to the home tool-navigation screen and focuses the search box.
func (p *Panel) PrepareShow() {
	p.activeFeature.Set("")
	p.query.Set("")
	p.Refresh()
	if p.homeTools != nil {
		tools := p.homeTools.Peek()
		if len(tools) > 0 {
			p.homeChosen.Set(tools[0].ID)
		} else {
			p.homeChosen.Set("")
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

	bodyAreaStyle = s.Of(s.Grow(1), s.Height(0), s.Width(s.Fill))

	// Home tool-navigation grid styles (uTools style)
	homeSectionStyle = s.Of(s.Width(s.Fill), s.Height(s.Fill), s.Padding(12, 16), s.Gap(10))
	sectionTitle     = s.Of(s.FontSize(12), s.FontWeight(s.Semibold), s.TextColor(s.Palette.TextMuted), s.Padding(0, 4))
	gridRowStyle     = s.Of(s.Direction(s.Horizontal), s.Wrap(true), s.Gap(12), s.Width(s.Fill))
	tileBaseStyle    = s.Of(
		s.Width(96),
		s.Padding(12, 8),
		s.Gap(8),
		s.Align(s.Center),
		s.Justify(s.Center),
		s.Radius(12),
		s.BorderWidth(1.5),
		s.BorderColor(s.Transparent),
		s.Background(s.Transparent),
		s.Hover(s.Background(s.Palette.SurfaceHover)),
	)
	tileSelectedStyle = s.Of(
		s.Width(96),
		s.Padding(12, 8),
		s.Gap(8),
		s.Align(s.Center),
		s.Justify(s.Center),
		s.Radius(12),
		s.BorderWidth(1.5),
		s.BorderColor(s.Palette.Accent.Alpha(0.55)),
		s.Background(s.Palette.Accent.Alpha(0.14)),
	)
	tileIconBase = s.Of(
		s.Width(52),
		s.Height(52),
		s.Radius(14),
		s.Align(s.Center),
		s.Justify(s.Center),
		s.NoShrink(true),
	)
	tileGlyphStyle = s.Of(s.FontSize(26), s.TextColor(s.RGB(255, 255, 255)))
	tileNameStyle  = s.Of(s.FontSize(12), s.SingleLine(true), s.TextAlign(s.Center), s.Width(s.Fill))

	// Search & tool list styles
	resultsStyle = s.Of(s.Grow(1), s.Height(0), s.Width(s.Fill))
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

	coloredRowIconBox = s.Of(
		s.Width(32),
		s.Height(32),
		s.NoShrink(true),
		s.Radius(8),
		s.Align(s.Center),
		s.Justify(s.Center),
	)
	neutralRowIconBox = s.Of(
		s.Width(32),
		s.Height(32),
		s.NoShrink(true),
		s.Radius(8),
		s.Align(s.Center),
		s.Justify(s.Center),
		s.Background(s.Palette.Surface),
	)
	whiteRowGlyphStyle   = s.Of(s.FontSize(16), s.TextColor(s.RGB(255, 255, 255)))
	neutralRowGlyphStyle = s.Of(s.FontSize(16))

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

// View constructs the MyGo native UI tree for the uTools-style launcher.
func (p *Panel) View() {
	c := ui.Current()
	p.homeTools = ui.NewMemoFunc(func() []feature.Metadata {
		return p.registry.HomeTools(p.recentIDs.Get())
	}, metasEqual)

	p.results = ui.NewMemoFunc(func() []feature.Result {
		_ = p.revision.Get()
		return p.registry.Search(p.activeFeature.Get(), p.query.Get())
	}, resultsEqual)

	ui.WatchFunc(p.homeTools.Get, func(tools, _ []feature.Metadata) {
		if len(tools) == 0 {
			p.homeChosen.Set("")
			return
		}
		cur := p.homeChosen.Peek()
		if cur != "" && slices.ContainsFunc(tools, func(m feature.Metadata) bool { return m.ID == cur }) {
			return
		}
		p.homeChosen.Set(tools[0].ID)
	}, metasEqual)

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
	ui.Shortcut(0, ui.KeyLeft, func() {
		if p.isHomeGridPeek() {
			p.moveHome(-1)
		}
	})
	ui.Shortcut(0, ui.KeyRight, func() {
		if p.isHomeGridPeek() {
			p.moveHome(1)
		}
	})
	ui.Shortcut(0, ui.KeyDown, func() {
		if p.isHomeGridPeek() {
			p.moveHome(homeCols)
		} else {
			p.moveList(1)
		}
	})
	ui.Shortcut(0, ui.KeyUp, func() {
		if p.isHomeGridPeek() {
			p.moveHome(-homeCols)
		} else {
			p.moveList(-1)
		}
	})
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
					Label("返回首页").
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
					return "搜索功能 / 输入时间戳或 URL…"
				}).
				OnSubmit(p.confirmSelected).
				Label("万能搜索框").
				OnKey(func(ev ui.KeyEvent) bool {
					if ev.Key == ui.KeyBackspace && p.activeFeature.Peek() != "" && p.query.Peek() == "" {
						p.exitFeature()
						return true
					}
					if !p.isHomeGridPeek() {
						return false
					}
					switch ev.Key {
					case ui.KeyLeft:
						p.moveHome(-1)
						return true
					case ui.KeyRight:
						p.moveHome(1)
						return true
					}
					return false
				}).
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

		ui.Box().Style(bodyAreaStyle).Children(func() {
			ui.Show(p.isHomeGrid, func() {
				ui.Column().Style(homeSectionStyle).Children(func() {
					ui.Text("最近使用").Style(sectionTitle)
					ui.Row().Style(gridRowStyle).Children(func() {
						ui.For(p.homeTools, func(m feature.Metadata) string { return m.ID }, p.renderToolTile)
					})
				})
			}, func() {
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
								switch p.activeFeature.Get() {
								case "clipboard":
									return "暂无剪贴板记录"
								case "urlencode":
									return "输入或粘贴文本开始编解码"
								}
								return "暂无内容"
							}
							return "无匹配结果"
						}).Style(emptyStyle)
					})
				})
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
			ui.Text(func() string {
				if p.isHomeGrid() {
					return "←→ 选择   ↵ 进入   Esc 隐藏"
				}
				return "↑↓ 选择   ↵ 执行   Esc 隐藏"
			}).Style(hintStyle)
		})
	})
}

func (p *Panel) isHomeGrid() bool {
	return p.activeFeature.Get() == "" && strings.TrimSpace(p.query.Get()) == ""
}

func (p *Panel) isHomeGridPeek() bool {
	return p.activeFeature.Peek() == "" && strings.TrimSpace(p.query.Peek()) == ""
}

func (p *Panel) renderToolTile(meta feature.Metadata) {
	ui.Column().
		Style(s.Dynamic(func() s.Attr {
			if p.homeChosen.Get() == meta.ID {
				return tileSelectedStyle
			}
			return tileBaseStyle
		})).
		Label(meta.Name).
		OnClick(func() {
			p.homeChosen.Set(meta.ID)
			p.enterFeature(meta.ID)
		}).
		Children(func() {
			ui.Box().
				Style(tileIconBase, s.Background(badgeColor(meta.Color))).
				Children(func() {
					if svg := p.svgOf(meta.IconSVG); svg != nil {
						ui.Icon(svg).Style(tileGlyphStyle)
					}
				})
			ui.Text(meta.Name).Style(tileNameStyle)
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
				if res.IconColor != "" {
					ui.Box().Style(coloredRowIconBox, s.Background(badgeColor(res.IconColor))).Children(func() {
						ui.Icon(svg).Style(whiteRowGlyphStyle)
					})
				} else {
					ui.Box().Style(neutralRowIconBox).Children(func() {
						ui.Icon(svg).Style(neutralRowGlyphStyle)
					})
				}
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

func (p *Panel) moveHome(delta int) {
	tools := p.homeTools.Peek()
	if len(tools) == 0 {
		return
	}
	idx := slices.IndexFunc(tools, func(m feature.Metadata) bool { return m.ID == p.homeChosen.Peek() })
	if idx < 0 {
		idx = 0
	} else {
		next := idx + delta
		if next < 0 {
			next = 0
		} else if next >= len(tools) {
			next = len(tools) - 1
		}
		idx = next
	}
	p.homeChosen.Set(tools[idx].ID)
}

func (p *Panel) moveList(delta int) {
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
	if p.isHomeGridPeek() {
		id := p.homeChosen.Peek()
		if id == "" {
			if tools := p.homeTools.Peek(); len(tools) > 0 {
				id = tools[0].ID
			}
		}
		if id != "" {
			p.enterFeature(id)
		}
		return
	}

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

func (p *Panel) enterFeature(featureID string) {
	if _, ok := p.registry.Get(featureID); !ok {
		return
	}
	p.recordRecent(featureID)
	p.activeFeature.Set(featureID)
	p.query.Set("")
	p.Refresh()
	if p.list != nil && p.list.Valid() {
		p.list.ScrollTo(0, s.Start)
	}
	if p.input.Valid() {
		p.input.Focus()
	}
}

func (p *Panel) activate(res feature.Result) {
	switch res.Kind {
	case feature.ResultEnter:
		p.enterFeature(res.FeatureID)
	case feature.ResultAction:
		if res.FeatureID != "" {
			p.recordRecent(res.FeatureID)
		}
		if res.Execute != nil {
			_ = res.Execute()
		}
		p.hide()
	}
}

func (p *Panel) recordRecent(featureID string) {
	if featureID == "" || p.onRecordRecent == nil {
		return
	}
	if updated := p.onRecordRecent(featureID); updated != nil {
		p.recentIDs.Set(slices.Clone(updated))
	}
}

func (p *Panel) exitFeature() {
	p.activeFeature.Set("")
	p.query.Set("")
	if p.homeTools != nil {
		if tools := p.homeTools.Peek(); len(tools) > 0 {
			p.homeChosen.Set(tools[0].ID)
		}
	}
	if p.input.Valid() {
		p.input.Focus()
	}
}

func (p *Panel) hide() {
	if p.onHide != nil {
		p.onHide()
	}
}

func badgeColor(hexStr string) s.Color {
	if strings.HasPrefix(hexStr, "#") {
		return s.Hex(hexStr)
	}
	return s.Palette.Accent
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
