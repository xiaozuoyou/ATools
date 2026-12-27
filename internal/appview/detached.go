package appview

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"atools/internal/feature"
	"atools/internal/theme"
	"atools/internal/toast"
)

const (
	// DetachedWidth and DetachedHeight are the default dimensions for a
	// detached independent tool window (roomier than the main panel for data-heavy tools).
	DetachedWidth  = 820
	DetachedHeight = 560

	// DetachedTitleBarHeight is the minimum height (DIPs) of the custom title bar
	// on detached windows. Native window controls are vertically centered inside it.
	DetachedTitleBarHeight = int(theme.DetachedTitleBarHeight)
)

// DetachRequest carries the feature ID and optional initial context captured when
// detaching a tool from the main launcher panel into an independent window.
type DetachRequest struct {
	FeatureID    string
	InitialInput *feature.InputPayload
	InitialQuery string
}

// DetachedOptions configures an independent detached tool window view.
type DetachedOptions struct {
	Feature            feature.CustomViewFeature
	InitialInput       *feature.InputPayload
	InitialQuery       string
	InitialAppearance  string
	InitialPinned      bool
	OnSetPinned        func(pinned bool)
	OnToggleFullScreen func()
	OnClose            func()
	OnQuit             func()
}

// titleBarLayoutSpec centralizes platform-dependent title bar chrome geometry
// derived from mygo's ui.TitleBar insets so platform differences never leak
// into individual widgets:
//   - macOS windowed: traffic lights occupy Left > 0, Right == 0 -> brand clears
//     Left and the pin button sits flush against the right edge.
//   - Full screen: Left == 0, Right == 0 -> symmetric standard edge padding.
//   - Windows / right-side controls (future): Left == 0, Right > 0 -> brand
//     starts at standard left padding and the pin button clears Right so it
//     never collides with native minimize/maximize/close buttons.
type titleBarLayoutSpec struct {
	Height       float32
	PaddingLeft  float32
	PaddingRight float32
}

func resolveTitleBarLayout(bar ui.TitleBar) titleBarLayoutSpec {
	height := max(bar.Height, theme.DetachedTitleBarHeight)
	padLeft := theme.Space2XL
	if bar.Left > 0 {
		padLeft = bar.Left + theme.SpaceXL
	}
	padRight := theme.Space2XL
	if bar.Right > 0 {
		padRight = bar.Right + theme.SpaceMD
	}
	return titleBarLayoutSpec{
		Height:       height,
		PaddingLeft:  padLeft,
		PaddingRight: padRight,
	}
}

// DetachedView hosts a single CustomViewFeature inside an independent window
// with a custom uTools-style title bar, optional query bridge, and always-on-top pin toggle.
type DetachedView struct {
	feature      feature.CustomViewFeature
	meta         feature.Metadata
	initialInput *feature.InputPayload

	appearance   *ui.Signal[string]
	pinned       *ui.Signal[bool]
	query        *ui.Signal[string]
	submit       *ui.Signal[uint64]
	pasteHandler func()
	iconBitmap   *ui.Bitmap
	iconDecoded  bool

	onSetPinned        func(bool)
	onToggleFullScreen func()
	onClose            func()
	onQuit             func()
}

var (
	detachIcon = ui.MustParseSVG([]byte(
		`<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 16 16" fill="none">` +
			`<path d="M9.5 2.5H13.5V6.5" stroke="currentColor" stroke-width="1.4" stroke-linecap="round" stroke-linejoin="round"/>` +
			`<path d="M8 8L13.5 2.5" stroke="currentColor" stroke-width="1.4" stroke-linecap="round"/>` +
			`<path d="M12.5 9.2V12.2C12.5 12.92 11.92 13.5 11.2 13.5H3.8C3.08 13.5 2.5 12.92 2.5 12.2V4.8C2.5 4.08 3.08 3.5 3.8 3.5H6.8" stroke="currentColor" stroke-width="1.4" stroke-linecap="round" stroke-linejoin="round"/>` +
			`</svg>`,
	))
	pinIdleIcon = ui.MustParseSVG([]byte(
		`<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 16 16" fill="none">` +
			`<path d="M9.8 2.4L13.6 6.2L12.4 7.4L11.4 6.9L8.7 9.6L9.1 11.2L7.9 12.4L5.5 10L2.5 13.5L6 10.5L3.6 8.1L4.8 6.9L6.4 7.3L9.1 4.6L8.6 3.6L9.8 2.4Z" stroke="currentColor" stroke-width="1.35" stroke-linecap="round" stroke-linejoin="round"/>` +
			`</svg>`,
	))
	pinActiveIcon = ui.MustParseSVG([]byte(
		`<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 16 16" fill="none">` +
			`<path d="M9.8 2.4L13.6 6.2L12.4 7.4L11.4 6.9L8.7 9.6L9.1 11.2L7.9 12.4L5.5 10L2.5 13.5L6 10.5L3.6 8.1L4.8 6.9L6.4 7.3L9.1 4.6L8.6 3.6L9.8 2.4Z" fill="currentColor" stroke="currentColor" stroke-width="1.2" stroke-linecap="round" stroke-linejoin="round"/>` +
			`</svg>`,
	))

	detachedTitleBarBaseStyle = s.Of(
		s.Direction(s.Horizontal),
		s.Align(s.Center),
		s.Width(s.Fill),
		s.Gap(theme.SpaceLG),
		s.Background(theme.BgWindow),
		s.NoShrink(true),
	)
	detachedBrandStyle = s.Of(
		s.Direction(s.Horizontal),
		s.Align(s.Center),
		s.Gap(theme.SpaceSM),
		s.NoShrink(true),
	)
	detachedIconBoxStyle = s.Of(
		s.Width(headerIconSize),
		s.Height(headerIconSize),
		s.Radius(theme.RadiusIconSM),
		s.Overflow(s.Clip),
		s.Align(s.Center),
		s.Justify(s.Center),
		s.NoShrink(true),
	)
	detachedTitleTextStyle = s.Of(
		s.FontSize(theme.FontSizeControl),
		s.FontWeight(s.Semibold),
		s.TextColor(theme.TextPrimary),
		s.SingleLine(true),
		s.NoShrink(true),
	)
	detachedInputPillStyle = s.Of(
		s.Direction(s.Horizontal),
		s.Align(s.Center),
		s.Grow(2),
		s.MinWidth(theme.TitleBarInputMinWidth),
		s.MaxWidth(theme.TitleBarInputMaxWidth),
		s.Height(theme.TitleBarInputHeight),
		s.Padding(0, theme.SpaceMD),
		s.Radius(theme.RadiusMD),
		s.Background(theme.BgSurfaceSubtle),
		s.BorderWidth(1),
		s.BorderColor(theme.BorderSubtle),
	)
	detachedInputStyle = s.Of(
		s.Grow(1),
		s.MinWidth(0),
		s.FontSize(theme.FontSizeSub),
		s.Padding(0, theme.Space2XS),
		s.TextColor(theme.TextPrimary),
		s.Background(s.Transparent),
		s.BorderColor(s.Transparent),
		s.PlaceholderColor(theme.TextMuted),
		s.Hover(s.BorderColor(s.Transparent)),
		s.Focused(s.BorderColor(s.Transparent)),
	)
	detachedDragSpacerStyle = s.Of(
		s.Grow(1),
		s.MinWidth(theme.TitleBarDragMinWidth),
		s.Height(s.Fill),
	)
	detachedPinBaseStyle = s.Of(
		s.Direction(s.Horizontal),
		s.Align(s.Center),
		s.Justify(s.Center),
		s.Width(theme.TitleBarBtnSize),
		s.Height(theme.TitleBarBtnSize),
		s.Padding(0),
		s.Radius(theme.RadiusSM),
		s.BorderWidth(0),
		s.NoShrink(true),
	)
	detachedPinIdleStyle = s.Of(
		s.Background(s.Transparent),
		s.TextColor(theme.TextSecondary),
		s.Hover(s.Background(theme.BgHoverStrong), s.TextColor(theme.TextPrimary)),
		s.Pressed(s.Background(theme.BgPressed), s.TextColor(theme.TextPrimary)),
	)
	detachedPinActiveStyle = s.Of(
		s.Background(theme.Accent),
		s.TextColor(theme.TextOnAccent),
		s.Hover(s.Background(theme.AccentHover), s.TextColor(theme.TextOnAccent)),
		s.Pressed(s.Background(theme.AccentPressed), s.TextColor(theme.TextOnAccent)),
	)
	detachedPinIconStyle = s.Of(
		s.Width(theme.TitleBarIconSize),
		s.Height(theme.TitleBarIconSize),
		s.NoShrink(true),
	)
)

// NewDetachedView creates an independent detached view controller for a CustomViewFeature.
func NewDetachedView(opts DetachedOptions) *DetachedView {
	var meta feature.Metadata
	if opts.Feature != nil {
		meta = opts.Feature.Meta()
	}
	return &DetachedView{
		feature:            opts.Feature,
		meta:               meta,
		initialInput:       opts.InitialInput.Clone(),
		appearance:         ui.NewSignal(normalizeAppearance(opts.InitialAppearance)),
		pinned:             ui.NewSignal(opts.InitialPinned),
		query:              ui.NewSignal(opts.InitialQuery),
		submit:             ui.NewSignal[uint64](0),
		onSetPinned:        opts.OnSetPinned,
		onToggleFullScreen: opts.OnToggleFullScreen,
		onClose:            opts.OnClose,
		onQuit:             opts.OnQuit,
	}
}

// SetAppearance updates the detached window's appearance mode live.
func (d *DetachedView) SetAppearance(mode string) {
	d.appearance.Set(normalizeAppearance(mode))
}

// Pinned reports whether the detached window is currently set to stay always on top.
func (d *DetachedView) Pinned() bool {
	return d.pinned.Peek()
}

// SetPinned updates the pinned state and notifies the native window callback.
func (d *DetachedView) SetPinned(pinned bool) {
	if d.pinned.Peek() == pinned {
		return
	}
	d.pinned.Set(pinned)
	if d.onSetPinned != nil {
		d.onSetPinned(pinned)
	}
}

// TogglePinned flips the always-on-top state and returns the new value.
func (d *DetachedView) TogglePinned() bool {
	next := !d.pinned.Peek()
	d.SetPinned(next)
	return next
}

func (d *DetachedView) iconBitmapOf() *ui.Bitmap {
	if d.iconDecoded {
		return d.iconBitmap
	}
	d.iconDecoded = true
	if len(d.meta.IconPNG) == 0 {
		return nil
	}
	bm, err := ui.DecodeBitmapScaled(d.meta.IconPNG, iconMaxPx)
	if err != nil {
		return nil
	}
	d.iconBitmap = bm
	return bm
}

// View constructs the MyGo native UI tree for the independent detached tool window.
func (d *DetachedView) View() {
	c := ui.Current()
	applyAppearanceMode(c, d.appearance.Peek())
	ui.Watch(d.appearance.Get, func(mode, _ string) {
		applyAppearanceMode(c, mode)
	})
	toast.Mount(theme.ToastTopOffsetDetached)

	bar := c.TitleBar()
	submitInput := func() {
		d.submit.Update(func(seq uint64) uint64 { return seq + 1 })
	}

	// Esc clears top toolbar query if non-empty, and never hides or closes the detached window.
	ui.Shortcut(0, ui.KeyEscape, func() {
		if d.query.Peek() != "" {
			d.query.Set("")
		}
	})
	ui.Shortcut(ui.Cmd, ui.KeyW, func() {
		if d.onClose != nil {
			d.onClose()
		}
	})
	ui.Shortcut(ui.Cmd, ui.KeyQ, func() {
		if d.onQuit != nil {
			d.onQuit()
		}
	})
	ui.Shortcut(ui.Ctrl|ui.Cmd, ui.KeyF, func() {
		if d.onToggleFullScreen != nil {
			d.onToggleFullScreen()
		}
	})
	ui.Shortcut(0, ui.KeyEnter, submitInput)

	ui.Column().Style(pageStyle).Children(func() {
		ui.Row().
			Label("独立窗口标题栏").
			DragWindow().
			Style(detachedTitleBarBaseStyle, s.Dynamic(func() s.Attr {
				spec := resolveTitleBarLayout(bar.Get())
				return s.Of(
					s.Height(spec.Height),
					s.Padding(0, spec.PaddingRight, 0, spec.PaddingLeft),
				)
			})).
			Children(func() {
				ui.Row().Label("工具标题区").Style(detachedBrandStyle).Children(func() {
					if bm := d.iconBitmapOf(); bm != nil {
						ui.Box().Label("工具图标").Style(detachedIconBoxStyle).Children(func() {
							ui.Image(bm).Fit(ui.Cover).Style(s.Of(s.Width(s.Fill), s.Height(s.Fill)))
						})
					}
					ui.Text(d.meta.Name).Label("工具标题").Style(detachedTitleTextStyle)
				})

				if d.meta.Placeholder != "" {
					ui.Row().Label("工具输入胶囊").Style(detachedInputPillStyle).Children(func() {
						ui.TextInput(d.query).
							Placeholder(d.meta.Placeholder).
							OnSubmit(submitInput).
							OnPaste(func(string) bool {
								if d.pasteHandler != nil {
									d.pasteHandler()
									return true
								}
								return false
							}).
							Label("工具输入框").
							Style(detachedInputStyle).
							FocusRing(false)
					})
				}

				ui.Box().Label("标题栏拖拽区").Style(detachedDragSpacerStyle)

				ui.ButtonBase().
					Label("窗口置顶").
					Tooltip(func() string {
						if d.pinned.Get() {
							return "取消置顶"
						}
						return "置顶窗口"
					}).
					KeepFocus().
					FocusRing(false).
					Style(detachedPinBaseStyle, s.Dynamic(func() s.Attr {
						if d.pinned.Get() {
							return detachedPinActiveStyle
						}
						return detachedPinIdleStyle
					})).
					OnClick(func() { d.TogglePinned() }).
					Children(func() {
						ui.Icon(func() *ui.SVG {
							if d.pinned.Get() {
								return pinActiveIcon
							}
							return pinIdleIcon
						}).Style(detachedPinIconStyle)
					})
			})
		ui.Divider().Style(theme.DividerStyle)

		ui.Box().Style(bodyAreaStyle).Children(func() {
			if d.feature == nil {
				return
			}
			d.feature.RenderView(feature.ViewHost{
				SetPasteHandler: func(handler func()) { d.pasteHandler = handler },
				Query:           d.query,
				Submit:          d.submit,
				InitialInput:    d.initialInput,
				Hide:            nil,
				Detached:        true,
			})
		})
	})
}
