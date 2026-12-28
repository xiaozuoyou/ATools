package appview

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/transfer"
	"github.com/egoist/mygo/ui"

	"atools/internal/async"
	"atools/internal/clipboard"
	"atools/internal/config"
	"atools/internal/feature"
	"atools/internal/theme"
	"atools/internal/toast"
)

const (
	PanelMinWidth  = 680
	PanelMinHeight = 400
	PanelWidth     = PanelMinWidth
	PanelHeight    = 460

	tileWidth      = theme.TileWidth
	tileIconSize   = theme.IconSizeTile
	headerIconSize = theme.IconSizeHeader

	thumbWidth  = theme.ThumbWidth
	thumbHeight = theme.ThumbHeight
	thumbMaxPx  = 144
	maxThumbs   = 256

	iconMaxPx = 256 // 512×512 源图按需降采样，42pt 磁贴 @2x 足够
)

// ClipboardSnapshot carries the latest system clipboard content read on launcher wake.
type ClipboardSnapshot = clipboard.Snapshot

// Options configures the uTools-style launcher Panel.
type Options struct {
	Registry           *feature.Registry
	TriggerHint        string
	InitialRecent      []string
	InitialEnabled     []string
	InitialAppearance  string
	OnReadClipboard    func() *ClipboardSnapshot
	OnRecordRecent     func(featureID string) []string
	OnRecordSuggestion func(key string)
	OnSetPluginEnabled func(featureID string, enabled bool) []string
	OnMoveWindowBy     func(dx, dy int)
	OnDetach           func(DetachRequest)
	OnHide             func()
	OnQuit             func()
}

// Panel holds reactive UI state for the uTools-style launcher and built-in Plugin Market.
// All signal mutations must occur on the main thread (or via App.WhenReady).
type Panel struct {
	registry    *feature.Registry
	triggerHint *ui.Signal[string]
	appearance  *ui.Signal[string]

	activeFeature  *ui.Signal[string]
	activeTab      *ui.Signal[string]
	enterSeq       *ui.Signal[uint64]
	query          *ui.Signal[string]
	attachedImage  *ui.Signal[*feature.InputPayload]
	clipContext    *ui.Signal[*feature.InputPayload]
	actionError    *ui.Signal[string]
	busyActionID   *ui.Signal[string]
	actionRunner   *async.Runner
	enteredPayload *feature.InputPayload
	revision       *ui.Signal[uint64]
	recentIDs      *ui.Signal[[]string]
	enabledIDs     *ui.Signal[[]string]

	homeTools    *ui.Memo[[]feature.Metadata]
	homeChosen   *ui.Signal[string]
	marketItems  *ui.Memo[[]feature.CatalogEntry]
	marketChosen *ui.Signal[string]
	results      *ui.Memo[[]feature.Result]
	chosen       *ui.Signal[string]

	list       *ui.ListElement[feature.Result, string]
	marketList *ui.ListElement[feature.CatalogEntry, string]
	input      ui.Element
	ctx        *ui.Context
	thumbs     map[string]*ui.Bitmap
	// iconBitmaps caches decoded tool icon PNGs, keyed by their raw bytes.
	iconBitmaps map[string]*ui.Bitmap

	consumeWake        func()
	onReadClipboard    func() *ClipboardSnapshot
	onRecordRecent     func(featureID string) []string
	onRecordSuggestion func(key string)
	onSetPluginEnabled func(featureID string, enabled bool) []string
	onMoveWindowBy     func(dx, dy int)
	onDetach           func(DetachRequest)
	onHide             func()
	onQuit             func()
}

func resultsEqual(a, b []feature.Result) bool {
	return slices.EqualFunc(a, b, feature.Result.Equal)
}

func metasEqual(a, b []feature.Metadata) bool {
	return slices.EqualFunc(a, b, feature.Metadata.Equal)
}

func catalogEqual(a, b []feature.CatalogEntry) bool {
	return slices.EqualFunc(a, b, feature.CatalogEntry.Equal)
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
		registry:           reg,
		triggerHint:        ui.NewSignal(hint),
		appearance:         ui.NewSignal(normalizeAppearance(opts.InitialAppearance)),
		activeFeature:      ui.NewSignal(""),
		activeTab:          ui.NewSignal(""),
		enterSeq:           ui.NewSignal[uint64](0),
		query:              ui.NewSignal(""),
		attachedImage:      ui.NewSignalFunc[*feature.InputPayload](nil, func(a, b *feature.InputPayload) bool { return a.Equal(b) }),
		clipContext:        ui.NewSignalFunc[*feature.InputPayload](nil, func(a, b *feature.InputPayload) bool { return a.Equal(b) }),
		actionError:        ui.NewSignal(""),
		busyActionID:       ui.NewSignal(""),
		actionRunner:       async.NewRunner(nil),
		revision:           ui.NewSignal[uint64](0),
		recentIDs:          ui.NewSignalFunc(slices.Clone(opts.InitialRecent), slices.Equal),
		enabledIDs:         ui.NewSignalFunc(slices.Clone(opts.InitialEnabled), slices.Equal),
		homeChosen:         ui.NewSignal(""),
		marketChosen:       ui.NewSignal(""),
		chosen:             ui.NewSignal(""),
		thumbs:             map[string]*ui.Bitmap{},
		iconBitmaps:        map[string]*ui.Bitmap{},
		onReadClipboard:    opts.OnReadClipboard,
		onRecordRecent:     opts.OnRecordRecent,
		onRecordSuggestion: opts.OnRecordSuggestion,
		onSetPluginEnabled: opts.OnSetPluginEnabled,
		onMoveWindowBy:     opts.OnMoveWindowBy,
		onDetach:           opts.OnDetach,
		onHide:             opts.OnHide,
		onQuit:             opts.OnQuit,
	}
}

func (p *Panel) bindSearchDrag(input *ui.TextInputElement) {
	if p.onMoveWindowBy == nil {
		return
	}
	const threshold = 5
	var origin ui.Point
	var pending, dragging bool
	var caret int
	input.OnPointer(func(ev ui.PointerEvent) {
		switch ev.Kind {
		case ui.PointerPress:
			origin = ev.Window
			caret = -1
			pending = ev.Pointer == ui.PointerMouse && ev.Button == 0 && ev.Clicks == 1 && ev.Mods == 0 && !input.Composing()
			dragging = false
		case ui.PointerMove:
			if !pending && !dragging {
				return
			}
			dx, dy := ev.Window.X-origin.X, ev.Window.Y-origin.Y
			if pending {
				if caret < 0 {
					caret, _ = input.TextSelection()
				}
				if dx*dx+dy*dy < threshold*threshold {
					return
				}
				pending = false
				if p.query.Peek() != "" && dx*dx >= dy*dy {
					return
				}
				dragging = true
			}
			p.onMoveWindowBy(int(math.Round(float64(dx))), int(math.Round(float64(dy))))
		case ui.PointerRelease, ui.PointerCancel:
			if dragging {
				input.SetTextSelection(caret, caret)
			}
			pending, dragging = false, false
		}
	})
}

// Refresh notifies the panel that underlying feature data (e.g. clipboard history) changed.
func (p *Panel) Refresh() {
	p.revision.Update(func(v uint64) uint64 { return v + 1 })
}

// OpenFeature enters a feature from outside the panel (the tray menu), the
// same way clicking its home tile does. System features such as settings are
// always reachable; plugins still have to be enabled.
func (p *Panel) OpenFeature(id string) {
	p.enterFeature(id)
}

// SetRecentOrder updates the MRU feature order displayed on the home screen.
func (p *Panel) SetRecentOrder(ids []string) {
	p.recentIDs.Set(slices.Clone(ids))
}

// SetEnabledPlugins updates the enabled plugin IDs displayed on the home screen and search.
func (p *Panel) SetEnabledPlugins(ids []string) {
	p.enabledIDs.Set(slices.Clone(ids))
}

// SetTriggerHint updates the wake-shortcut label shown in the panel footer.
func (p *Panel) SetTriggerHint(hint string) {
	if strings.TrimSpace(hint) == "" {
		hint = "双击 Ctrl"
	}
	p.triggerHint.Set(hint)
}

// normalizeAppearance maps any input to a supported appearance mode.
func normalizeAppearance(mode string) string {
	switch strings.ToLower(strings.TrimSpace(mode)) {
	case config.AppearanceLight:
		return config.AppearanceLight
	case config.AppearanceDark:
		return config.AppearanceDark
	default:
		return config.AppearanceAuto
	}
}

// SetAppearance switches the panel between following the system appearance
// and a forced light or dark theme. It takes effect on the next frame.
func (p *Panel) SetAppearance(mode string) {
	p.appearance.Set(normalizeAppearance(mode))
}

// applyAppearance makes the window follow the configured appearance: the
// system's, or a forced light or dark theme.
func (p *Panel) applyAppearance(c *ui.Context) {
	applyAppearanceMode(c, p.appearance.Peek())
}

func applyAppearanceMode(c *ui.Context, mode string) {
	switch mode {
	case config.AppearanceLight:
		c.SetTheme(theme.LightTheme())
	case config.AppearanceDark:
		c.SetTheme(theme.DarkTheme())
	default:
		c.SetThemes(theme.LightTheme(), theme.DarkTheme())
	}
}

// PrepareShow resets the panel, inspects the latest system clipboard snapshot for
// smart suggestions (image or recognized text), and focuses the search box.
func (p *Panel) PrepareShow() {
	p.cancelPendingAction()
	p.activeFeature.Set("")
	p.activeTab.Set("")
	p.query.Set("")
	p.attachedImage.Set(nil)
	p.clipContext.Set(nil)
	p.actionError.Set("")
	p.enteredPayload = nil
	p.consumeWake = nil
	toast.Dismiss(p.ctx)
	p.applyClipboardOnWake()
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

func (p *Panel) applyClipboardOnWake() {
	if p.onReadClipboard == nil {
		return
	}
	snap := p.onReadClipboard()
	if snap == nil {
		return
	}

	p.applySnapshot(snap)
	if p.clipContext.Peek() != nil || p.attachedImage.Peek() != nil {
		p.consumeWake = snap.Consume
	}
}

func (p *Panel) applySnapshot(snap *ClipboardSnapshot) {
	// 1. Copied files: prefer image attachments when image files are present;
	// otherwise treat the first file/folder path as a text path context.
	if len(snap.Files) > 0 {
		if p.attachImageFromFiles(snap.Files) {
			return
		}
		if path := strings.TrimSpace(snap.Files[0]); path != "" {
			payload := feature.InputPayload{Kind: feature.InputText, Text: path}
			if len(p.registry.SearchContext(payload, p.enabledIDs.Peek())) > 0 {
				p.clipContext.Set(&payload)
				return
			}
		}
	}

	// 2. Raw clipboard image bytes (e.g. screenshot).
	if len(snap.Image) > 0 {
		if p.attachImageBytes(snap.Image, "剪贴板图片.png") {
			return
		}
	}

	// 3. Clipboard text: only surface suggestions when at least one contextual matcher hits.
	if text := strings.TrimSpace(snap.Text); text != "" {
		payload := feature.InputPayload{Kind: feature.InputText, Text: text}
		if len(p.registry.SearchContext(payload, p.enabledIDs.Peek())) > 0 {
			p.clipContext.Set(&payload)
		}
	}
}

var (
	pageStyle          = s.Of(s.Width(s.Fill), s.Height(s.Fill))
	searchStyle        = s.Of(s.Direction(s.Horizontal), s.Padding(theme.SpaceLG+1, theme.Space4XL), s.Gap(theme.SpaceMD), s.Align(s.Center), s.Width(s.Fill))
	headerBarHomeStyle = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Grow(1), s.MinWidth(0), s.Padding(theme.Space2XS))
	headerCustomBarStyle = s.Of(
		s.Direction(s.Horizontal),
		s.Align(s.Center),
		s.Grow(1),
		s.MinWidth(0),
		s.Height(theme.ToolInputHeight),
		s.Gap(theme.SpaceSM),
	)
	headerCustomTagStyle = s.Of(
		s.Direction(s.Horizontal),
		s.Align(s.Center),
		s.Gap(theme.SpaceSM),
		s.Padding(theme.SpaceXS, theme.SpaceLG, theme.SpaceXS, theme.SpaceSM),
		s.Radius(theme.RadiusMD),
		s.Background(theme.BgSurfaceSubtle),
		s.BorderWidth(1),
		s.BorderColor(theme.BorderSubtle),
		s.NoShrink(true),
	)
	headerDragSpacerStyle = s.Of(
		s.Grow(1),
		s.MinWidth(0),
		s.Height(s.Fill),
	)
	headerActionsStyle = s.Of(
		s.Direction(s.Horizontal),
		s.Align(s.Center),
		s.Gap(theme.SpaceXS),
		s.NoShrink(true),
	)
	headerPillFull     = s.Of(
		s.Direction(s.Horizontal),
		s.Align(s.Center),
		s.Grow(1),
		s.MinWidth(0),
		s.Gap(theme.SpaceSM),
		s.Padding(theme.SpaceXS, theme.SpaceSM, theme.SpaceXS, theme.SpaceXS),
		s.Radius(theme.RadiusXL),
		s.Background(theme.BgSurfaceSubtle),
		s.BorderWidth(1),
		s.BorderColor(theme.BorderSubtle),
	)
	headerToolMetaStyle = s.Of(
		s.Direction(s.Horizontal),
		s.Align(s.Center),
		s.Gap(theme.SpaceXS),
		s.NoShrink(true),
	)
	headerToolBadgeStyle = s.Of(
		s.Direction(s.Horizontal),
		s.Align(s.Center),
		s.Gap(theme.SpaceSM),
		s.Padding(3, theme.SpaceMD, 3, 5),
		s.Radius(theme.RadiusBadge),
		s.Background(theme.BgSurfaceStrong),
		s.NoShrink(true),
	)
	headerIconBoxStyle = s.Of(
		s.Width(headerIconSize),
		s.Height(headerIconSize),
		s.Align(s.Center),
		s.Justify(s.Center),
		s.NoShrink(true),
	)
	headerNameStyle  = s.Of(s.FontSize(theme.FontSizeControl), s.FontWeight(s.Semibold), s.TextColor(theme.TextPrimary), s.NoShrink(true))
	headerSlashStyle = s.Of(s.FontSize(theme.FontSizeControl), s.TextColor(theme.TextMuted), s.Padding(0, 2), s.NoShrink(true))
	headerCloseStyle = s.Of(
		s.Width(24),
		s.Height(24),
		s.Radius(theme.RadiusSM),
		s.Align(s.Center),
		s.Justify(s.Center),
		s.NoShrink(true),
		s.Background(s.Transparent),
		s.Hover(s.Background(theme.BgHoverStrong)),
	)
	headerCloseTextStyle = s.Of(s.FontSize(14), s.TextColor(theme.TextSecondary))
	headerActionBtnStyle = s.Of(
		s.Width(24),
		s.Height(24),
		s.Padding(0),
		s.Radius(theme.RadiusSM),
		s.Align(s.Center),
		s.Justify(s.Center),
		s.NoShrink(true),
		s.BorderWidth(0),
		s.Background(s.Transparent),
		s.TextColor(theme.TextSecondary),
		s.Hover(s.Background(theme.BgHoverStrong), s.TextColor(theme.TextPrimary)),
		s.Pressed(s.Background(theme.BgPressed), s.TextColor(theme.TextPrimary)),
	)
	headerActionIconStyle = s.Of(s.Width(14), s.Height(14))

	inputHomeStyle = s.Of(
		s.Grow(1),
		s.MinWidth(0),
		s.FontSize(theme.FontSizeDisplay),
		s.Padding(theme.SpaceXS, 2),
		s.TextColor(theme.TextPrimary),
		s.Background(s.Transparent),
		s.BorderColor(s.Transparent),
		s.PlaceholderColor(theme.TextMuted),
		s.Hover(s.BorderColor(s.Transparent)),
		s.Focused(s.BorderColor(s.Transparent)),
	)
	inputScopedStyle = s.Of(
		s.Grow(1),
		s.MinWidth(60),
		s.FontSize(theme.FontSizeControl),
		s.Padding(2, theme.SpaceXS),
		s.TextColor(theme.TextPrimary),
		s.Background(s.Transparent),
		s.BorderColor(s.Transparent),
		s.PlaceholderColor(theme.TextMuted),
		s.Hover(s.BorderColor(s.Transparent)),
		s.Focused(s.BorderColor(s.Transparent)),
	)

	attachPillStyle = s.Of(
		s.Direction(s.Horizontal),
		s.Align(s.Center),
		s.Gap(theme.SpaceXS),
		s.Padding(theme.Space2XS, theme.Space2XS, theme.Space2XS, theme.SpaceXS),
		s.Radius(theme.RadiusMD),
		s.NoShrink(true),
		s.Background(theme.BgSurfaceStrong),
		s.BorderWidth(1),
		s.BorderColor(theme.BorderSubtle),
	)
	attachThumbStyle = s.Of(
		s.Width(24),
		s.Height(24),
		s.Radius(theme.RadiusIconSM),
		s.Overflow(s.Clip),
		s.NoShrink(true),
		s.Background(theme.BgSurface),
	)
	attachLabelStyle = s.Of(s.FontSize(theme.FontSizeSub), s.FontWeight(s.Medium), s.TextColor(theme.TextPrimary), s.SingleLine(true), s.MaxWidth(210))

	errBarStyle = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Padding(theme.SpaceMD, theme.Space4XL), s.Gap(theme.SpaceMD), s.Background(theme.BgDangerHover))
	errBarText  = s.Of(s.Grow(1), s.FontSize(theme.FontSizeSub), s.TextColor(theme.DangerText))

	bodyAreaStyle = s.Of(s.Grow(1), s.Height(0), s.Width(s.Fill))

	// Home tool-navigation grid styles (compact uTools proportions: 42pt icon, 7 tiles at default width)
	homeSectionStyle = s.Of(s.Width(s.Fill), s.Height(s.Fill), s.Padding(theme.Space2XL, theme.Space5XL), s.Gap(theme.SpaceLG))
	sectionTitle     = s.Of(s.FontSize(theme.FontSizeSub), s.FontWeight(s.Medium), s.TextColor(theme.TextMuted), s.Padding(0, theme.SpaceXS))
	gridRowStyle     = s.Of(s.Direction(s.Horizontal), s.Wrap(true), s.Gap(theme.Space2XL), s.Width(s.Fill))
	tileBaseStyle    = s.Of(
		s.Width(tileWidth),
		s.Padding(9, theme.Space2XS),
		s.Gap(7),
		s.Align(s.Center),
		s.Radius(theme.RadiusXL),
		s.BorderWidth(1),
		s.BorderColor(s.Transparent),
		s.Background(s.Transparent),
		s.Hover(s.Background(theme.BgHover)),
	)
	tileSelectedStyle = s.Of(
		s.Width(tileWidth),
		s.Padding(9, theme.Space2XS),
		s.Gap(7),
		s.Align(s.Center),
		s.Radius(theme.RadiusXL),
		s.BorderWidth(1),
		s.BorderColor(theme.BorderSelected),
		s.Background(theme.BgSelected),
	)
	tileIconBase = s.Of(
		s.Width(tileIconSize),
		s.Height(tileIconSize),
		s.Align(s.Center),
		s.Justify(s.Center),
		s.NoShrink(true),
	)
	tileNameStyle = s.Of(
		s.FontSize(theme.FontSizeMeta),
		s.TextColor(theme.TextPrimary),
		s.MaxLines(theme.TileNameMaxLines),
		s.FixedLineHeight(theme.TileNameLineHeight),
		s.Height(theme.TileNameHeight),
		s.TextAlign(s.Center),
		s.Width(s.Fill),
	)

	// Plugin Market styles (unified 42pt icon sizing, restrained selection, uniform action buttons)
	marketRowBase = s.Of(
		s.Direction(s.Horizontal),
		s.Padding(9, theme.SpaceXL, 9, theme.SpaceMD),
		s.Gap(theme.SpaceLG),
		s.Align(s.Center),
		s.Radius(theme.RadiusLG),
		s.Width(s.Fill),
		s.TextColor(theme.TextPrimary),
		s.Background(s.Transparent),
		s.Hover(s.Background(theme.BgHover)),
	)
	marketRowSelected = s.Of(
		s.Direction(s.Horizontal),
		s.Padding(9, theme.SpaceXL, 9, theme.SpaceMD),
		s.Gap(theme.SpaceLG),
		s.Align(s.Center),
		s.Radius(theme.RadiusLG),
		s.Width(s.Fill),
		s.TextColor(theme.TextPrimary),
		s.Background(theme.BgSelected),
	)
	marketIconBox = s.Of(
		s.Width(tileIconSize),
		s.Height(tileIconSize),
		s.NoShrink(true),
		s.Align(s.Center),
		s.Justify(s.Center),
	)
	marketHeaderRow    = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(theme.SpaceMD))
	marketTitleStyle   = s.Of(s.FontSize(theme.FontSizeBody), s.FontWeight(s.Semibold), s.TextColor(theme.TextPrimary), s.SingleLine(true))
	marketVersionStyle = s.Of(s.FontSize(theme.FontSizeMicro), s.TextColor(theme.TextMuted), s.NoShrink(true))
	marketDescStyle    = s.Of(s.FontSize(theme.FontSizeSub), s.TextColor(theme.TextSecondary), s.SingleLine(true))
	marketActionRow    = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(theme.SpaceMD), s.NoShrink(true))
	marketStatusBadge  = s.Of(
		s.Padding(3, theme.SpaceMD),
		s.Radius(theme.RadiusSM),
		s.Background(theme.SuccessBg),
		s.NoShrink(true),
	)
	marketStatusAdded = s.Of(s.FontSize(theme.FontSizeMicro), s.FontWeight(s.Medium), s.TextColor(theme.SuccessText))

	// Search & tool list styles
	scopedTabBarStyle = s.Of(
		s.Direction(s.Horizontal),
		s.Align(s.Center),
		s.Justify(s.SpaceBetween),
		s.Padding(theme.SpaceMD, theme.Space4XL, theme.SpaceSM, theme.Space4XL),
		s.Gap(theme.SpaceMD),
		s.Width(s.Fill),
	)
	scopedTabGroupStyle = s.Of(
		s.Direction(s.Horizontal),
		s.Align(s.Center),
		s.Gap(2),
		s.Padding(2),
		s.Radius(theme.RadiusMD),
		s.Background(theme.BgSurfaceSubtle),
		s.BorderWidth(1),
		s.BorderColor(theme.BorderSubtle),
	)
	scopedTabItemStyle = s.Of(
		s.Padding(theme.SpaceXS, theme.SpaceLG),
		s.Radius(theme.RadiusSM),
		s.FontSize(theme.FontSizeMeta),
		s.FontWeight(s.Medium),
		s.TextColor(theme.TextSecondary),
		s.Background(s.Transparent),
		s.BorderWidth(1),
		s.BorderColor(s.Transparent),
		s.Hover(s.Background(theme.BgHover), s.TextColor(theme.TextPrimary)),
	)
	scopedTabItemActiveStyle = s.Of(
		s.Padding(theme.SpaceXS, theme.SpaceLG),
		s.Radius(theme.RadiusSM),
		s.FontSize(theme.FontSizeMeta),
		s.FontWeight(s.Semibold),
		s.TextColor(theme.TextPrimary),
		s.Background(theme.BgSurface),
		s.BorderWidth(1),
		s.BorderColor(theme.BorderSubtle),
	)
	scopedTabCountStyle = s.Of(
		s.FontSize(theme.FontSizeMicro),
		s.FontFeatures("tnum"),
		s.TextColor(theme.TextMuted),
		s.NoShrink(true),
	)
	resultsColStyle = s.Of(s.Grow(1), s.Height(0), s.Width(s.Fill))
	resultsStyle    = s.Of(s.Grow(1), s.Height(0), s.Width(s.Fill))
	listStyle       = s.Of(s.Grow(1), s.Padding(theme.SpaceSM, theme.SpaceXL), s.Background(s.Transparent))
	emptyStyle      = s.Of(s.Position(s.Absolute), s.Top(theme.SpaceMD), s.Left(theme.SpaceXL), s.Padding(theme.Space3XL), s.FontSize(theme.FontSizeControl), s.TextColor(theme.TextMuted))
	footerStyle     = s.Of(s.Direction(s.Horizontal), s.Padding(theme.SpaceMD, theme.Space4XL), s.Gap(theme.SpaceXL), s.Align(s.Center), s.Background(theme.BgFooter))
	hintStyle       = s.Of(s.FontSize(theme.FontSizeMicro), s.TextColor(theme.TextMuted))

	rowOuter = s.Of(s.Padding(2, 0), s.Background(s.Transparent))
	rowBase  = s.Of(
		s.Direction(s.Horizontal),
		s.Padding(theme.SpaceMD, theme.SpaceXL, theme.SpaceMD, theme.SpaceMD),
		s.Gap(theme.SpaceLG),
		s.Align(s.Center),
		s.Radius(theme.RadiusMD),
		s.Width(s.Fill),
		s.TextColor(theme.TextPrimary),
		s.Background(s.Transparent),
		s.Hover(s.Background(theme.BgHover)),
	)
	rowSelected = s.Of(
		s.Direction(s.Horizontal),
		s.Padding(theme.SpaceMD, theme.SpaceXL, theme.SpaceMD, theme.SpaceMD),
		s.Gap(theme.SpaceLG),
		s.Align(s.Center),
		s.Radius(theme.RadiusMD),
		s.Width(s.Fill),
		s.TextColor(theme.TextPrimary),
		s.Background(theme.BgSelected),
	)
	rowStatus = s.Of(
		s.Direction(s.Horizontal),
		s.Padding(theme.SpaceMD, theme.SpaceXL, theme.SpaceMD, theme.SpaceMD),
		s.Gap(theme.SpaceLG),
		s.Align(s.Center),
		s.Radius(theme.RadiusMD),
		s.Width(s.Fill),
		s.TextColor(theme.TextMuted),
		s.Background(s.Transparent),
	)

	coloredRowIconBox = s.Of(
		s.Width(theme.IconSizeRow),
		s.Height(theme.IconSizeRow),
		s.NoShrink(true),
		s.Radius(theme.RadiusMD),
		s.Align(s.Center),
		s.Justify(s.Center),
	)

	thumbFrame = s.Of(
		s.Width(thumbWidth),
		s.Height(thumbHeight),
		s.NoShrink(true),
		s.Radius(theme.RadiusSM),
		s.Overflow(s.Clip),
		s.Background(theme.BgSurface),
	)
	thumbFill     = s.Of(s.Width(s.Fill), s.Height(s.Fill))
	bodyColStyle     = s.Of(s.Grow(1), s.MinWidth(0), s.Gap(2))
	titleStyle       = s.Of(s.FontSize(theme.FontSizeBody), s.FontWeight(s.Medium), s.TextColor(theme.TextPrimary), s.SingleLine(true))
	statusTitleStyle = s.Of(s.FontSize(theme.FontSizeBody), s.FontWeight(s.Regular), s.TextColor(theme.TextMuted), s.SingleLine(true))
	subtitleStyle    = s.Of(s.FontSize(theme.FontSizeMeta), s.TextColor(theme.TextSecondary), s.SingleLine(true))
	statusSubStyle   = s.Of(s.FontSize(theme.FontSizeMeta), s.TextColor(theme.TextMuted), s.SingleLine(true))
	metaStyle        = s.Of(s.FontSize(theme.FontSizeMicro), s.TextColor(theme.TextMuted), s.NoShrink(true))
)

// View constructs the MyGo native UI tree for the uTools-style launcher.
func (p *Panel) View() {
	c := ui.Current()
	p.ctx = c
	if p.actionRunner == nil || p.actionRunner.Closed() {
		p.actionRunner = async.NewRunner(nil)
	}
	runner := p.actionRunner
	ui.OnCleanup(func() {
		runner.Close()
		p.busyActionID.Set("")
		if p.ctx == c {
			p.ctx = nil
		}
	})
	p.applyAppearance(c)
	ui.Watch(p.appearance.Get, func(_, _ string) {
		p.applyAppearance(c)
	})
	toast.Mount(theme.ToastTopOffsetPanel)
	p.homeTools = ui.NewMemoFunc(func() []feature.Metadata {
		return p.registry.HomeTools(p.recentIDs.Get(), p.enabledIDs.Get())
	}, metasEqual)

	p.marketItems = ui.NewMemoFunc(func() []feature.CatalogEntry {
		return p.registry.Catalog(p.enabledIDs.Get(), p.query.Get())
	}, catalogEqual)

	p.results = ui.NewMemoFunc(func() []feature.Result {
		_ = p.revision.Get()
		active := p.activeFeature.Get()
		q := p.query.Get()
		if active == "" {
			if img := p.attachedImage.Get(); img != nil {
				return p.registry.SearchInput("", *img, q, p.enabledIDs.Get())
			}
			if strings.TrimSpace(q) != "" {
				return p.registry.SearchInput("", feature.InputPayload{Kind: feature.InputText, Text: q}, q, p.enabledIDs.Get())
			}
			if clip := p.clipContext.Get(); clip != nil {
				return p.registry.SearchContext(*clip, p.enabledIDs.Get())
			}
			return nil
		}
		return p.registry.SearchScopedTab(active, p.activeTab.Get(), q, p.enabledIDs.Get())
	}, resultsEqual)

	ui.Watch(p.query.Get, func(next, prev string) {
		if next != prev && p.actionError.Peek() != "" {
			p.actionError.Set("")
		}
	})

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

	ui.WatchFunc(p.marketItems.Get, func(entries, _ []feature.CatalogEntry) {
		if len(entries) == 0 {
			p.marketChosen.Set("")
			return
		}
		cur := p.marketChosen.Peek()
		if cur != "" && slices.ContainsFunc(entries, func(e feature.CatalogEntry) bool { return e.Meta.ID == cur }) {
			return
		}
		p.marketChosen.Set(entries[0].Meta.ID)
	}, catalogEqual)

	ui.WatchFunc(p.results.Get, func(res, _ []feature.Result) {
		p.pruneThumbnails(res)
		cur := p.chosen.Peek()
		if cur != "" && slices.ContainsFunc(res, func(it feature.Result) bool {
			return it.ID == cur && it.Kind != feature.ResultStatus
		}) {
			return
		}
		if idx := slices.IndexFunc(res, func(it feature.Result) bool {
			return it.Kind != feature.ResultStatus
		}); idx >= 0 {
			p.chosen.Set(res[idx].ID)
			return
		}
		p.chosen.Set("")
	}, resultsEqual)

	vibrant := c.Vibrancy()
	c.Root().Style(s.Dynamic(func() s.Attr {
		if vibrant.Get() {
			return s.Background(s.Transparent)
		}
		return s.Attr{}
	}))

	var homeGrid ui.Element
	homeColumns := func() int {
		return max(1, int((homeGrid.Bounds().W+theme.Space2XL)/(tileWidth+theme.Space2XL)))
	}
	ui.Shortcut(0, ui.KeyEscape, p.goBack)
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
		if p.isCustomViewPeek() {
			return
		}
		switch {
		case p.isHomeGridPeek():
			p.moveHome(homeColumns())
		case p.isMarketPeek():
			p.moveMarket(1)
		default:
			p.moveList(1)
		}
	})
	ui.Shortcut(0, ui.KeyUp, func() {
		if p.isCustomViewPeek() {
			return
		}
		switch {
		case p.isHomeGridPeek():
			p.moveHome(-homeColumns())
		case p.isMarketPeek():
			p.moveMarket(-1)
		default:
			p.moveList(-1)
		}
	})
	ui.Shortcut(0, ui.KeyTab, func() {
		if !p.isCustomViewPeek() && len(p.scopedTabsPeek()) > 0 {
			p.cycleScopedTab(1)
		}
	})
	ui.Shortcut(ui.Shift, ui.KeyTab, func() {
		if !p.isCustomViewPeek() && len(p.scopedTabsPeek()) > 0 {
			p.cycleScopedTab(-1)
		}
	})
	submitInput := func() {
		if p.isCustomViewPeek() {
			return
		}
		p.confirmSelected()
	}
	ui.Shortcut(0, ui.KeyEnter, submitInput)
	ui.Shortcut(0, ui.KeyBackspace, func() {
		if p.isCustomViewPeek() {
			return
		}
		if p.activeFeature.Peek() != "" && p.query.Peek() == "" {
			p.exitFeature()
		}
	})
	ui.Shortcut(ui.Cmd, ui.KeyQ, func() {
		if p.onQuit != nil {
			p.onQuit()
		}
	})

	ui.Column().
		Style(pageStyle).
		DragWindow().
		OnWindowDoubleClick(func() {}).
		OnFileDrop(func(files []string) {
			if p.activeFeature.Peek() == "" {
				p.attachImageFromFiles(files)
			}
		}).
		Children(func() {
			ui.Row().Style(searchStyle, p.previewStyle(s.Padding(theme.SpaceSM, theme.SpaceLG))).Children(func() {
				ui.Row().
					Label("顶部输入栏").
					Style(s.Dynamic(func() s.Attr {
						switch {
						case p.activeFeature.Get() == "":
							return headerBarHomeStyle
						case p.isCustomView():
							return headerCustomBarStyle
						default:
							return headerPillFull
						}
					})).
					Children(func() {
						ui.Show(p.isCustomView, func() {
							ui.DynamicOn(p.activeFeature.Get, func(id string) {
								meta, ok := p.registry.MetaByID(id)
								if !ok {
									return
								}
								ui.Row().Label("工具顶栏标签").Style(headerCustomTagStyle).Children(func() {
									p.toolIcon("工具顶栏图标", meta.IconPNG, headerIconBoxStyle)
									ui.Text(meta.Name).Style(headerNameStyle)
								})
							})

							ui.Box().Label("顶栏拖拽区").Style(headerDragSpacerStyle)

							ui.Row().Style(headerActionsStyle).Children(func() {
								ui.Show(func() bool { return p.onDetach != nil }, func() {
									ui.ButtonBase().
										Label("分离到独立窗口").
										Tooltip("分离到独立窗口").
										KeepFocus().
										FocusRing(false).
										Style(headerActionBtnStyle).
										OnClick(p.detachActive).
										Children(func() {
											ui.Icon(detachIcon).Style(headerActionIconStyle)
										})
								})

								ui.Box().
									Label("返回首页").
									Style(headerCloseStyle).
									OnClick(p.exitFeature).
									Children(func() {
										ui.Text("×").Style(headerCloseTextStyle)
									})
							})
						}, func() {
							ui.Show(func() bool { return p.activeFeature.Get() != "" }, func() {
								ui.DynamicOn(p.activeFeature.Get, func(id string) {
									meta, ok := p.registry.MetaByID(id)
									if !ok {
										return
									}
									ui.Row().Style(headerToolMetaStyle).Children(func() {
										ui.Row().Style(headerToolBadgeStyle).Children(func() {
											p.toolIcon("工具顶栏图标", meta.IconPNG, headerIconBoxStyle)
											ui.Text(meta.Name).Style(headerNameStyle)
										})
										ui.Text("/").Style(headerSlashStyle)
									})
								})
							})

							ui.Show(func() bool { return p.activeFeature.Get() == "" && p.attachedImage.Get() != nil }, func() {
								ui.DynamicOn(func() string {
									if img := p.attachedImage.Get(); img != nil {
										return img.ImageKey
									}
									return ""
								}, func(_ string) {
									img := p.attachedImage.Peek()
									if img == nil {
										return
									}
									ui.Row().Label("已粘贴图片").Style(attachPillStyle).Children(func() {
										if bm := p.bitmapFromBytes(img.ImageKey, img.ImageData); bm != nil {
											ui.Box().Style(attachThumbStyle).Children(func() {
												ui.Image(bm).Fit(ui.Cover).Style(thumbFill)
											})
										}
										atts := img.Attachments()
										label := img.ImageName
										if label == "" {
											label = "剪贴板图片.png"
										}
										if len(atts) > 1 {
											label = fmt.Sprintf("%s 等 %d 张图片", label, len(atts))
										} else if img.ImageW > 0 && img.ImageH > 0 {
											label = fmt.Sprintf("%s · %d×%d", label, img.ImageW, img.ImageH)
										}
										ui.Text(label).Style(attachLabelStyle)
										ui.Box().
											Label("清除图片").
											Style(headerCloseStyle).
											OnClick(p.dismissClipboard).
											Children(func() {
												ui.Text("×").Style(headerCloseTextStyle)
											})
									})
								})
							})

							ui.Show(func() bool {
								return p.activeFeature.Get() == "" && p.attachedImage.Get() == nil && p.clipContext.Get() != nil && strings.TrimSpace(p.query.Get()) == ""
							}, func() {
								ui.Row().Label("剪贴板上下文").Style(attachPillStyle).Children(func() {
									ui.Text(func() string {
										if clip := p.clipContext.Get(); clip != nil {
											return clipPreviewText(clip.Text, 24)
										}
										return ""
									}).Style(attachLabelStyle)
									ui.Box().
										Label("清除剪贴板建议").
										Style(headerCloseStyle).
										OnClick(p.dismissClipboard).
										Children(func() {
											ui.Text("×").Style(headerCloseTextStyle)
										})
								})
							})

							input := ui.TextInput(p.query)
							p.bindSearchDrag(input)
							p.input = input.
								Placeholder(func() string {
									if id := p.activeFeature.Get(); id != "" {
										if m, ok := p.registry.MetaByID(id); ok && m.Placeholder != "" {
											return m.Placeholder
										}
										return ""
									}
									if p.attachedImage.Get() != nil {
										return "筛选图片工具或按回车处理…"
									}
									if p.clipContext.Get() != nil {
										return "回车执行建议，或输入搜索…"
									}
									return "搜索功能 / 粘贴文本或图片…"
								}).
								OnPaste(func(text string) bool {
									if p.activeFeature.Peek() != "" {
										return false
									}
									return p.tryPasteImage(c, text)
								}).
								OnSubmit(submitInput).
								Label("万能搜索框").
								OnKey(func(ev ui.KeyEvent) bool {
									if ev.Key == ui.KeyTab && !p.isCustomViewPeek() && len(p.scopedTabsPeek()) > 0 {
										if ev.Mods&ui.Shift != 0 {
											p.cycleScopedTab(-1)
										} else {
											p.cycleScopedTab(1)
										}
										return true
									}
									if ev.Key == ui.KeyBackspace && p.query.Peek() == "" {
										if p.activeFeature.Peek() != "" {
											p.exitFeature()
											return true
										}
										if p.attachedImage.Peek() != nil || p.clipContext.Peek() != nil {
											p.dismissClipboard()
											return true
										}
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
								Style(s.Dynamic(func() s.Attr {
									if p.activeFeature.Get() == "" {
										if p.hasPreview() {
											return inputScopedStyle
										}
										return inputHomeStyle
									}
									return inputScopedStyle
								})).
								FocusRing(false).
								AutoFocus()
							ui.OnCleanup(func() { p.input = ui.Element{} })

							ui.Show(func() bool { return p.activeFeature.Get() != "" }, func() {
								ui.Box().
									Label("返回首页").
									Style(headerCloseStyle).
									OnClick(p.exitFeature).
									Children(func() {
										ui.Text("×").Style(headerCloseTextStyle)
									})
							})
						})
					})
			})
			ui.Divider().Style(theme.DividerStyle)

			ui.Show(func() bool { return p.actionError.Get() != "" }, func() {
				ui.Row().Label("动作错误提示").Style(errBarStyle).Children(func() {
					ui.Text(p.actionError).Style(errBarText)
					ui.Box().
						Label("关闭错误提示").
						Style(headerCloseStyle).
						OnClick(func() { p.actionError.Set("") }).
						Children(func() {
							ui.Text("×").Style(headerCloseTextStyle)
						})
				})
				ui.Divider().Style(theme.DividerStyle)
			})

			ui.Box().Style(bodyAreaStyle).Children(func() {
				ui.Show(p.isHomeGrid, func() {
					ui.Column().Style(homeSectionStyle).Children(func() {
						ui.Text("最近使用").Style(sectionTitle)
						homeGrid = ui.Row().Style(gridRowStyle).Children(func() {
							ui.For(p.homeTools, func(m feature.Metadata) string { return m.ID }, p.renderToolTile)
						})
					})
				}, func() {
					ui.Show(p.isMarket, func() {
						ui.Box().Style(resultsStyle).Children(func() {
							p.marketList = ui.List(p.marketItems, func(e feature.CatalogEntry) string { return e.Meta.ID }, p.renderMarketRow).
								Select(p.marketChosen).
								SelectionColor(s.Transparent).
								SelectionTextColor(theme.TextPrimary).
								KeepFocus().
								KeepOffset(true).
								RowLabel(func(e feature.CatalogEntry) string { return e.Meta.Name }).
								RowStyle(rowOuter).
								Style(listStyle)
							p.marketList.FocusRing(false)
							ui.Show(func() bool { return len(p.marketItems.Get()) == 0 }, func() {
								ui.Text("无匹配插件").Style(emptyStyle)
							})
						})
					}, func() {
						ui.Show(p.isCustomView, func() {
							ui.DynamicOn(func() string {
								return fmt.Sprintf("%s#%d", p.activeFeature.Get(), p.enterSeq.Get())
							}, func(_ string) {
								cf, ok := p.customFeatureByID(p.activeFeature.Peek())
								if !ok {
									return
								}
								cf.RenderView(feature.ViewHost{
									InitialInput: p.enteredPayload,
									Hide:         p.hide,
								})
							})
						}, func() {
							ui.Column().Style(resultsColStyle).Children(func() {
								ui.Show(func() bool { return len(p.scopedTabs()) > 0 }, func() {
									ui.DynamicOn(p.activeFeature.Get, func(_ string) {
										tabs := p.scopedTabsPeek()
										if len(tabs) == 0 {
											return
										}
										ui.Row().Label("分类筛选栏").Style(scopedTabBarStyle).Children(func() {
											ui.Row().Style(scopedTabGroupStyle).Children(func() {
												for _, tab := range tabs {
													tabID := tab.ID
													ui.Button(tab.Label).
														Label("分类 " + tab.Label).
														KeepFocus().
														FocusRing(false).
														Style(s.Dynamic(func() s.Attr {
															if p.activeTab.Get() == tabID {
																return scopedTabItemActiveStyle
															}
															return scopedTabItemStyle
														})).
														OnClick(func() { p.selectScopedTab(tabID) })
												}
											})
											ui.Text(func() string {
												return fmt.Sprintf("%d 条", len(p.results.Get()))
											}).Label("当前分类条数").Style(scopedTabCountStyle)
										})
									})
								})
								ui.Box().Style(resultsStyle).Children(func() {
									p.list = ui.List(p.results, func(r feature.Result) string { return r.ID }, p.renderRow).
										Select(p.chosen).
										SelectionColor(s.Transparent).
										SelectionTextColor(theme.TextPrimary).
										KeepFocus().
										KeepOffset(true).
										RowLabel(func(r feature.Result) string { return r.Title }).
										RowStyle(rowOuter).
										Style(listStyle, p.previewStyle(s.Padding(theme.SpaceXS, theme.SpaceMD)))
									p.list.FocusRing(false)
									ui.Show(func() bool { return len(p.results.Get()) == 0 }, func() {
										ui.Text(func() string {
											if p.activeFeature.Get() == "" && p.attachedImage.Get() != nil {
												return "暂无已启用的图片工具，可在插件市场添加「图片压缩」"
											}
											if p.query.Get() == "" {
												switch p.activeFeature.Get() {
												case "clipboard":
													switch p.activeTab.Get() {
													case "text":
														return "暂无文本记录"
													case "image":
														return "暂无图片记录"
													case "files":
														return "暂无文件记录"
													default:
														return "暂无剪贴板记录"
													}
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
					})
				})
			})
			ui.Divider().Style(theme.DividerStyle)

			ui.Row().Style(footerStyle).Children(func() {
				ui.Text(func() string {
					status := p.triggerHint.Get()
					if p.activeFeature.Get() != "" {
						return status + " · 点 × 返回"
					}
					return status
				}).Style(hintStyle, s.Grow(1))
				ui.Text(func() string {
					switch {
					case p.isHomeGrid():
						if p.query.Get() != "" || p.actionError.Get() != "" {
							return "←→ 选择 · ↵ 进入 · Esc 返回"
						}
						return "←→ 选择 · ↵ 进入 · Esc 隐藏"
					case p.isMarket():
						return "↑↓ 选择 · ↵ 切换 · Esc 返回"
					case p.isCustomView():
						return "Esc 返回"
					case len(p.scopedTabs()) > 0:
						return "Tab 切换分类 · ↑↓ 选择 · ↵ 执行 · Esc 返回"
					default:
						return "↑↓ 选择 · ↵ 执行 · Esc 返回"
					}
				}).Style(hintStyle)
			})
		})
}

func (p *Panel) hasPreview() bool {
	return p.activeFeature.Get() == "" && (p.attachedImage.Get() != nil ||
		(p.clipContext.Get() != nil && strings.TrimSpace(p.query.Get()) == ""))
}

func (p *Panel) previewStyle(attrs ...s.Attr) s.Attr {
	compact := s.Of(attrs...)
	return s.Dynamic(func() s.Attr {
		if p.hasPreview() {
			return compact
		}
		return s.Attr{}
	})
}

func (p *Panel) isHomeGrid() bool {
	return p.activeFeature.Get() == "" &&
		strings.TrimSpace(p.query.Get()) == "" &&
		p.attachedImage.Get() == nil &&
		p.clipContext.Get() == nil
}

func (p *Panel) isHomeGridPeek() bool {
	return p.activeFeature.Peek() == "" &&
		strings.TrimSpace(p.query.Peek()) == "" &&
		p.attachedImage.Peek() == nil &&
		p.clipContext.Peek() == nil
}

func (p *Panel) isMarket() bool {
	return p.activeFeature.Get() == feature.MarketID
}

func (p *Panel) isMarketPeek() bool {
	return p.activeFeature.Peek() == feature.MarketID
}

func (p *Panel) customFeatureByID(id string) (feature.CustomViewFeature, bool) {
	if id == "" || id == feature.MarketID {
		return nil, false
	}
	f, ok := p.registry.Get(id)
	if !ok {
		return nil, false
	}
	cf, ok := f.(feature.CustomViewFeature)
	return cf, ok
}

func (p *Panel) isCustomView() bool {
	_, ok := p.customFeatureByID(p.activeFeature.Get())
	return ok
}

func (p *Panel) isCustomViewPeek() bool {
	_, ok := p.customFeatureByID(p.activeFeature.Peek())
	return ok
}

func (p *Panel) scopedTabsFor(id string) []feature.ScopedTab {
	if id == "" || id == feature.MarketID {
		return nil
	}
	f, ok := p.registry.Get(id)
	if !ok {
		return nil
	}
	tf, ok := f.(feature.ScopedTabFeature)
	if !ok {
		return nil
	}
	return tf.ScopedTabs()
}

func (p *Panel) scopedTabs() []feature.ScopedTab {
	return p.scopedTabsFor(p.activeFeature.Get())
}

func (p *Panel) scopedTabsPeek() []feature.ScopedTab {
	return p.scopedTabsFor(p.activeFeature.Peek())
}

func (p *Panel) selectScopedTab(tabID string) {
	p.activeTab.Set(tabID)
	if p.list != nil && p.list.Valid() {
		p.list.ScrollTo(0, s.Start)
	}
	if p.input.Valid() {
		p.input.Focus()
	}
}

func (p *Panel) cycleScopedTab(delta int) {
	tabs := p.scopedTabsPeek()
	if len(tabs) == 0 {
		return
	}
	idx := slices.IndexFunc(tabs, func(t feature.ScopedTab) bool { return t.ID == p.activeTab.Peek() })
	if idx < 0 {
		idx = 0
	}
	next := (idx + delta) % len(tabs)
	if next < 0 {
		next += len(tabs)
	}
	p.selectScopedTab(tabs[next].ID)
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
			p.toolIcon(meta.Name+"图标", meta.IconPNG, tileIconBase)
			ui.Text(meta.Name).Style(tileNameStyle)
		})
}

func (p *Panel) renderMarketRow(entry feature.CatalogEntry, r ui.ListRow) {
	ui.Row().
		Style(s.Dynamic(func() s.Attr {
			if r.Selected() {
				return marketRowSelected
			}
			return marketRowBase
		})).
		Children(func() {
			ui.Box().Style(s.Dynamic(func() s.Attr {
				if r.Selected() {
					return theme.RowIndicatorActive
				}
				return theme.RowIndicatorIdle
			}))

			p.toolIcon(entry.Meta.Name+"市场图标", entry.Meta.IconPNG, marketIconBox)

			ui.Column().Style(bodyColStyle).Children(func() {
				ui.Row().Style(marketHeaderRow).Children(func() {
					ui.Text(entry.Meta.Name).Style(marketTitleStyle)
					if entry.Meta.Version != "" {
						ui.Text(entry.Meta.Version).Style(marketVersionStyle)
					}
				})
				if entry.Meta.Description != "" {
					ui.Text(entry.Meta.Description).Style(marketDescStyle)
				}
			})

			ui.Row().Style(marketActionRow).Children(func() {
				if entry.Enabled {
					ui.Box().Style(marketStatusBadge).Children(func() {
						ui.Text("已添加").Style(marketStatusAdded)
					})
					ui.Button("移除").
						Label("移除 " + entry.Meta.Name).
						Style(theme.ButtonDangerCompactStyle).
						KeepFocus().
						FocusRing(false).
						OnClick(func() { p.togglePlugin(entry.Meta.ID, false) })
				} else {
					ui.Button("添加").
						Label("添加 " + entry.Meta.Name).
						Style(theme.ButtonPrimaryCompactStyle).
						KeepFocus().
						FocusRing(false).
						OnClick(func() { p.togglePlugin(entry.Meta.ID, true) })
				}
			})
		})
}

func (p *Panel) renderRow(res feature.Result, r ui.ListRow) {
	if res.Kind == feature.ResultStatus {
		ui.Row().
			Style(rowStatus, p.previewStyle(s.Padding(theme.SpaceSM, theme.SpaceMD), s.Gap(theme.SpaceMD))).
			Children(func() {
				ui.Box().Style(theme.RowIndicatorIdle)
				if bm := p.iconBitmapOf(res.IconPNG); bm != nil {
					ui.Box().Style(coloredRowIconBox).Children(func() {
						ui.Image(bm).Fit(ui.Cover).Style(s.Of(s.Width(s.Fill), s.Height(s.Fill)))
					})
				}
				ui.Column().Style(bodyColStyle).Children(func() {
					ui.Text(res.Title).Style(statusTitleStyle)
					if res.Subtitle != "" {
						ui.Text(res.Subtitle).Style(statusSubStyle)
					}
				})
				if res.Meta != "" {
					ui.Text(res.Meta).Style(metaStyle)
				}
			})
		return
	}

	ui.Row().
		Style(s.Dynamic(func() s.Attr {
			if r.Selected() {
				return rowSelected
			}
			return rowBase
		}), p.previewStyle(s.Padding(theme.SpaceSM, theme.SpaceMD), s.Gap(theme.SpaceMD))).
		OnClick(func() {
			p.chosen.Set(res.ID)
			p.activate(res)
		}).
		Children(func() {
			ui.Box().Style(s.Dynamic(func() s.Attr {
				if r.Selected() {
					return theme.RowIndicatorActive
				}
				return theme.RowIndicatorIdle
			}))

			if res.LoadImage != nil {
				if bm := p.thumbnailOf(res); bm != nil {
					ui.Box().Style(thumbFrame).Children(func() {
						ui.Image(bm).Fit(ui.Cover).Style(thumbFill)
					})
				}
			} else if bm := p.iconBitmapOf(res.IconPNG); bm != nil {
				ui.Box().Style(coloredRowIconBox).Children(func() {
					ui.Image(bm).Fit(ui.Cover).Style(s.Of(s.Width(s.Fill), s.Height(s.Fill)))
				})
			}

			ui.Column().Style(bodyColStyle).Children(func() {
				ui.Text(res.Title).Style(titleStyle)
				if res.Subtitle != "" {
					ui.Text(res.Subtitle).Style(subtitleStyle)
				}
			})

			if res.Async != nil {
				busyMeta := res.Async.BusyMeta
				if busyMeta == "" {
					busyMeta = "处理中…"
				}
				ui.Text(func() string {
					if p.busyActionID.Get() == res.ID {
						return busyMeta
					}
					return res.Meta
				}).Style(metaStyle)
			} else if res.Meta != "" {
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

func (p *Panel) moveMarket(delta int) {
	entries := p.marketItems.Peek()
	if len(entries) == 0 {
		return
	}
	idx := slices.IndexFunc(entries, func(e feature.CatalogEntry) bool { return e.Meta.ID == p.marketChosen.Peek() })
	if idx < 0 {
		idx = 0
	} else {
		idx = max(0, min(idx+delta, len(entries)-1))
	}
	p.marketChosen.Set(entries[idx].Meta.ID)
	if p.marketList != nil && p.marketList.Valid() {
		p.marketList.ScrollTo(idx, 0)
	}
}

func (p *Panel) moveList(delta int) {
	res := p.results.Peek()
	if len(res) == 0 {
		return
	}
	step := 1
	if delta < 0 {
		step = -1
	}
	idx := slices.IndexFunc(res, func(it feature.Result) bool { return it.ID == p.chosen.Peek() && it.Kind != feature.ResultStatus })
	if idx < 0 {
		if first := slices.IndexFunc(res, func(it feature.Result) bool { return it.Kind != feature.ResultStatus }); first >= 0 {
			p.chosen.Set(res[first].ID)
			if p.list != nil && p.list.Valid() {
				p.list.ScrollTo(first, 0)
			}
		}
		return
	}
	for next := idx + step; next >= 0 && next < len(res); next += step {
		if res[next].Kind == feature.ResultStatus {
			continue
		}
		p.chosen.Set(res[next].ID)
		if p.list != nil && p.list.Valid() {
			p.list.ScrollTo(next, 0)
		}
		return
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

	if p.isMarketPeek() {
		entries := p.marketItems.Peek()
		if len(entries) == 0 {
			return
		}
		idx := slices.IndexFunc(entries, func(e feature.CatalogEntry) bool { return e.Meta.ID == p.marketChosen.Peek() })
		if idx < 0 {
			idx = 0
		}
		p.togglePlugin(entries[idx].Meta.ID, !entries[idx].Enabled)
		return
	}

	res := p.results.Peek()
	if len(res) == 0 {
		return
	}
	idx := slices.IndexFunc(res, func(it feature.Result) bool {
		return it.ID == p.chosen.Peek() && it.Kind != feature.ResultStatus
	})
	if idx < 0 {
		idx = slices.IndexFunc(res, func(it feature.Result) bool {
			return it.Kind != feature.ResultStatus
		})
	}
	if idx < 0 {
		return
	}
	p.activate(res[idx])
}

func (p *Panel) enterFeature(featureID string) {
	p.enterFeatureWithPayload(featureID, nil)
}

func (p *Panel) enterFeatureWithPayload(featureID string, payload *feature.InputPayload) bool {
	p.cancelPendingAction()
	p.consumeWake = nil
	p.attachedImage.Set(nil)
	p.clipContext.Set(nil)
	p.actionError.Set("")
	if featureID == feature.MarketID {
		p.enteredPayload = nil
		p.activeFeature.Set(feature.MarketID)
		p.activeTab.Set("")
		p.query.Set("")
		if p.marketList != nil && p.marketList.Valid() {
			p.marketList.ScrollTo(0, s.Start)
		}
		if p.input.Valid() {
			p.input.Focus()
		}
		return true
	}

	feat, ok := p.registry.Get(featureID)
	if !ok {
		return false
	}
	isSystem := feat.Meta().BuiltInSystem
	if !isSystem && !slices.Contains(p.enabledIDs.Peek(), featureID) {
		return false
	}
	if !isSystem {
		p.recordRecent(featureID)
	}
	p.enteredPayload = payload
	_, isCustom := p.customFeatureByID(featureID)
	tabs := p.scopedTabsFor(featureID)
	if len(tabs) > 0 {
		p.activeTab.Set(tabs[0].ID)
	} else {
		p.activeTab.Set("")
	}
	p.activeFeature.Set(featureID)
	p.enterSeq.Update(func(v uint64) uint64 { return v + 1 })
	if !isCustom && payload != nil && payload.Kind == feature.InputText {
		p.query.Set(payload.Text)
	} else {
		p.query.Set("")
	}
	p.Refresh()
	if p.list != nil && p.list.Valid() {
		p.list.ScrollTo(0, s.Start)
	}
	if !isCustom && p.input.Valid() {
		p.input.Focus()
	}
	return true
}

func (p *Panel) togglePlugin(featureID string, enabled bool) {
	if p.onSetPluginEnabled != nil {
		if updated := p.onSetPluginEnabled(featureID, enabled); updated != nil {
			p.enabledIDs.Set(slices.Clone(updated))
			return
		}
	}
	cur := slices.Clone(p.enabledIDs.Peek())
	if enabled {
		if !slices.Contains(cur, featureID) {
			cur = append(cur, featureID)
		}
	} else {
		cur = slices.DeleteFunc(cur, func(id string) bool { return id == featureID })
	}
	p.enabledIDs.Set(cur)
}

func (p *Panel) consumeClipboard() {
	if p.consumeWake != nil {
		p.consumeWake()
		p.consumeWake = nil
	}
}

func (p *Panel) cancelPendingAction() {
	if p.actionRunner != nil {
		p.actionRunner.Cancel()
	}
	p.busyActionID.Set("")
}

func (p *Panel) dismissClipboard() {
	p.cancelPendingAction()
	p.consumeClipboard()
	p.attachedImage.Set(nil)
	p.clipContext.Set(nil)
	p.actionError.Set("")
}

func (p *Panel) activate(res feature.Result) {
	if res.Kind == feature.ResultStatus {
		return
	}
	p.actionError.Set("")
	fromClipboard := p.attachedImage.Peek() != nil || (p.clipContext.Peek() != nil && strings.TrimSpace(p.query.Peek()) == "")
	isContextSuggestion := p.activeFeature.Peek() == "" && fromClipboard
	switch res.Kind {
	case feature.ResultEnter:
		if res.Payload != nil && fromClipboard {
			p.consumeClipboard()
		}
		if p.enterFeatureWithPayload(res.FeatureID, res.Payload) && isContextSuggestion {
			p.recordSuggestion(res)
		}
	case feature.ResultAction:
		if res.FeatureID != "" && res.FeatureID != feature.MarketID {
			p.recordRecent(res.FeatureID)
		}
		if res.Async != nil && res.Async.Run != nil {
			p.runAsyncAction(res, fromClipboard, isContextSuggestion)
			return
		}
		if res.Execute != nil {
			if err := res.Execute(); err != nil {
				p.actionError.Set(err.Error())
				return
			}
		}
		if isContextSuggestion {
			p.recordSuggestion(res)
		}
		if fromClipboard {
			p.consumeClipboard()
		}
		p.hide()
	}
}

func (p *Panel) runAsyncAction(res feature.Result, fromClipboard, recordSuggestion bool) {
	if p.busyActionID.Peek() == res.ID {
		return
	}
	if recordSuggestion {
		p.recordSuggestion(res)
	}
	if p.actionRunner == nil || p.actionRunner.Closed() {
		p.actionRunner = async.NewRunner(nil)
	}
	p.busyActionID.Set(res.ID)

	c := p.ctx
	var post func(func())
	if c != nil {
		post = c.Post
	}

	type asyncOutcome struct {
		onMain func() (string, error)
		err    error
	}
	runFn := res.Async.Run
	async.Run(p.actionRunner, func(ctx context.Context) asyncOutcome {
		onMain, err := runFn(ctx)
		return asyncOutcome{onMain: onMain, err: err}
	}, post, func(out asyncOutcome) {
		p.busyActionID.Set("")
		if out.err != nil {
			if errors.Is(out.err, context.Canceled) {
				return
			}
			p.actionError.Set(out.err.Error())
			return
		}
		var toastMsg string
		if out.onMain != nil {
			msg, err := out.onMain()
			if err != nil {
				p.actionError.Set(err.Error())
				return
			}
			toastMsg = msg
		}
		if fromClipboard {
			p.consumeClipboard()
		}
		if toastMsg != "" && c != nil {
			toast.Show(c, toastMsg)
		}
	})
}

func (p *Panel) tryPasteImage(c *ui.Context, text string) bool {
	data := c.Clipboard().Data(transfer.FileList, transfer.PNG)
	if files, err := data.Files(); err == nil && len(files) > 0 {
		if p.attachImageFromFiles(files) {
			return true
		}
	}
	if strings.TrimSpace(text) == "" {
		if pngBytes, err := data.Read(transfer.PNG); err == nil && len(pngBytes) > 0 {
			return p.attachImageBytes(pngBytes, "剪贴板图片.png")
		}
	}
	return false
}

func (p *Panel) attachImageFromFiles(files []string) bool {
	var attachments []feature.ImageAttachment
	for _, path := range files {
		switch strings.ToLower(filepath.Ext(path)) {
		case ".png", ".jpg", ".jpeg", ".gif", ".webp":
		default:
			continue
		}
		raw, err := os.ReadFile(path)
		if err != nil || len(raw) == 0 {
			continue
		}
		cfg, _, err := image.DecodeConfig(bytes.NewReader(raw))
		if err != nil || cfg.Width <= 0 || cfg.Height <= 0 {
			continue
		}
		sum := sha256.Sum256(raw)
		attachments = append(attachments, feature.ImageAttachment{
			Data:       bytes.Clone(raw),
			Name:       filepath.Base(path),
			SourcePath: path,
			Width:      cfg.Width,
			Height:     cfg.Height,
			Key:        "attach:" + hex.EncodeToString(sum[:8]),
		})
	}
	if len(attachments) == 0 {
		return false
	}
	first := attachments[0]
	key := first.Key
	if len(attachments) > 1 {
		key = fmt.Sprintf("%s+%d", first.Key, len(attachments))
	}
	p.cancelPendingAction()
	p.consumeWake = nil
	p.clipContext.Set(nil)
	p.attachedImage.Set(&feature.InputPayload{
		Kind:      feature.InputImage,
		ImageData: first.Data,
		ImageName: first.Name,
		ImagePath: first.SourcePath,
		ImageW:    first.Width,
		ImageH:    first.Height,
		ImageKey:  key,
		Images:    attachments,
	})
	p.query.Set("")
	return true
}

func (p *Panel) attachImageBytes(raw []byte, name string) bool {
	cfg, _, err := image.DecodeConfig(bytes.NewReader(raw))
	if err != nil || cfg.Width <= 0 || cfg.Height <= 0 {
		return false
	}
	sum := sha256.Sum256(raw)
	key := "attach:" + hex.EncodeToString(sum[:8])
	att := feature.ImageAttachment{
		Data:   bytes.Clone(raw),
		Name:   name,
		Width:  cfg.Width,
		Height: cfg.Height,
		Key:    key,
	}
	p.cancelPendingAction()
	p.consumeWake = nil
	p.clipContext.Set(nil)
	p.attachedImage.Set(&feature.InputPayload{
		Kind:      feature.InputImage,
		ImageData: att.Data,
		ImageName: att.Name,
		ImageW:    att.Width,
		ImageH:    att.Height,
		ImageKey:  key,
		Images:    []feature.ImageAttachment{att},
	})
	p.query.Set("")
	return true
}

func (p *Panel) bitmapFromBytes(key string, raw []byte) *ui.Bitmap {
	if len(raw) == 0 {
		return nil
	}
	if bm, ok := p.thumbs[key]; ok {
		return bm
	}
	bm, err := ui.DecodeBitmapScaled(raw, thumbMaxPx)
	if err != nil {
		return nil
	}
	p.thumbs[key] = bm
	return bm
}

func (p *Panel) recordRecent(featureID string) {
	if featureID == "" || featureID == feature.MarketID || p.onRecordRecent == nil {
		return
	}
	if updated := p.onRecordRecent(featureID); updated != nil {
		p.recentIDs.Set(slices.Clone(updated))
	}
}

func (p *Panel) recordSuggestion(res feature.Result) {
	if p.onRecordSuggestion == nil {
		return
	}
	if key := feature.SuggestionKey(res); key != "" && key != feature.MarketID {
		p.onRecordSuggestion(key)
	}
}

func (p *Panel) goBack() {
	switch {
	case p.busyActionID.Peek() != "":
		p.cancelPendingAction()
	case p.actionError.Peek() != "":
		p.actionError.Set("")
	case p.query.Peek() != "":
		p.query.Set("")
	case p.activeFeature.Peek() != "" || p.attachedImage.Peek() != nil || p.clipContext.Peek() != nil:
		p.exitFeature()
	default:
		p.hide()
	}
}

func (p *Panel) exitFeature() {
	p.cancelPendingAction()
	// 后退退出等同于点 × 关闭：用户退回说明这次读取的剪贴板内容用不上，
	// 消费掉避免下次唤醒重复识别；真要用可重新复制或用粘贴键粘进来。
	p.consumeClipboard()
	p.activeFeature.Set("")
	p.activeTab.Set("")
	p.enteredPayload = nil
	p.attachedImage.Set(nil)
	p.clipContext.Set(nil)
	p.actionError.Set("")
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

func clipPreviewText(raw string, maxRunes int) string {
	single := strings.Join(strings.Fields(raw), " ")
	runes := []rune(single)
	if len(runes) <= maxRunes {
		return single
	}
	return string(runes[:maxRunes]) + "…"
}

func (p *Panel) hide() {
	if p.onHide != nil {
		p.onHide()
	}
}

func (p *Panel) detachActive() {
	if p.onDetach == nil {
		return
	}
	id := p.activeFeature.Peek()
	if _, ok := p.customFeatureByID(id); !ok {
		return
	}
	p.onDetach(DetachRequest{
		FeatureID:    id,
		InitialInput: p.enteredPayload.Clone(),
	})
}

// iconBitmapOf decodes and caches a tool icon PNG (see internal/icons).
func (p *Panel) iconBitmapOf(raw []byte) *ui.Bitmap {
	if len(raw) == 0 {
		return nil
	}
	key := string(raw)
	if bm, ok := p.iconBitmaps[key]; ok {
		return bm
	}
	bm, err := ui.DecodeBitmapScaled(raw, iconMaxPx)
	if err != nil {
		p.iconBitmaps[key] = nil
		return nil
	}
	p.iconBitmaps[key] = bm
	return bm
}

// toolIcon renders a tool icon box from its PNG image icon (see internal/icons).
// Call it inside a Children closure.
func (p *Panel) toolIcon(label string, png []byte, box s.Attr) {
	ui.Box().Label(label).Style(box).Children(func() {
		if bm := p.iconBitmapOf(png); bm != nil {
			ui.Image(bm).Fit(ui.Cover).Style(s.Of(s.Width(s.Fill), s.Height(s.Fill)))
		}
	})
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
