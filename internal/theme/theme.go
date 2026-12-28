// Package theme defines ATools' single source of truth design tokens and reusable
// UI style primitives for both Light and Dark appearances. See DESIGN.md.
package theme

import (
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// PaletteSpec holds concrete hex colors for one appearance (Light or Dark).
// Exported for contrast verification tests and documentation parity.
//
// The palette is opaque and neutral ("Quiet Ink"): a soft gray canvas with
// white cards, ink text, a restrained indigo accent and warm warning tones.
// No token relies on translucency or a blurred window material.
type PaletteSpec struct {
	BgWindow        string
	BgSurface       string
	BgSurfaceSubtle string
	BgSurfaceStrong string
	BgResultField   string
	BgFooter        string
	BgBannerWarn    string

	BgHover                  string
	BgHoverStrong            string
	BgSelected               string
	BgPressed                string
	BgDangerHover            string
	BgSearchMatch            string
	BgSearchMatchCurrent     string
	BorderSearchMatchCurrent string

	BorderDivider     string
	BorderSubtle      string
	BorderControl     string
	BorderSelected    string
	BorderDangerHover string

	TextPrimary   string
	TextSecondary string
	TextMuted     string
	TextDisabled  string
	TextOnAccent  string

	Accent        string
	AccentHover   string
	AccentPressed string

	Success     string
	SuccessBg   string
	SuccessText string
	Warning     string
	WarningText string
	Danger      string
	DangerText  string

	SyntaxKey    string
	SyntaxString string
	SyntaxNumber string
	SyntaxBool   string
	SyntaxNull   string

	BgToast          string
	BorderToast      string
	TextToast        string
	ToastIconSuccess string
	ToastIconError   string
}

// LightColors defines the Light theme color palette.
var LightColors = PaletteSpec{
	BgWindow:        "#F2F2F3",
	BgSurface:       "#FFFFFF",
	BgSurfaceSubtle: "#E8E8EB",
	BgSurfaceStrong: "#DCDCE0",
	BgResultField:   "#F4F4F6",
	BgFooter:        "#EDEDF0",
	BgBannerWarn:    "#FDF6E3",

	BgHover:                  "#E9E9EC",
	BgHoverStrong:            "#D9D9DE",
	BgSelected:               "#E4E4E8",
	BgPressed:                "#DCDCE1",
	BgDangerHover:            "#FCEDED",
	BgSearchMatch:            "#FCF3D6",
	BgSearchMatchCurrent:     "#FBE7AC",
	BorderSearchMatchCurrent: "#D49B1A",

	BorderDivider:     "#E2E2E6",
	BorderSubtle:      "#E4E4E8",
	BorderControl:     "#D2D2D8",
	BorderSelected:    "#D8D8DE",
	BorderDangerHover: "#F2B8B8",

	TextPrimary:   "#1C1C1E",
	TextSecondary: "#55555C",
	TextMuted:     "#66666E",
	TextDisabled:  "#85858D",
	TextOnAccent:  "#FFFFFF",

	Accent:        "#4C51D9",
	AccentHover:   "#4348C4",
	AccentPressed: "#3A3FAE",

	Success:     "#2F9E5E",
	SuccessBg:   "#E9F7EF",
	SuccessText: "#0F6B3C",
	Warning:     "#D08700",
	WarningText: "#8A5A00",
	Danger:      "#D64545",
	DangerText:  "#A62B2B",

	SyntaxKey:    "#3B42B0",
	SyntaxString: "#136F40",
	SyntaxNumber: "#A24B08",
	SyntaxBool:   "#8B2D7B",
	SyntaxNull:   "#585E6B",

	BgToast:          "#1F1F23",
	BorderToast:      "#2E2E34",
	TextToast:        "#F5F5F7",
	ToastIconSuccess: "#4ADE80",
	ToastIconError:   "#F87171",
}

// DarkColors defines the Dark theme color palette.
var DarkColors = PaletteSpec{
	BgWindow:        "#1B1B1D",
	BgSurface:       "#242427",
	BgSurfaceSubtle: "#2B2B2F",
	BgSurfaceStrong: "#34343A",
	BgResultField:   "#1F1F22",
	BgFooter:        "#1F1F22",
	BgBannerWarn:    "#2A2413",

	BgHover:                  "#2E2E33",
	BgHoverStrong:            "#3C3C43",
	BgSelected:               "#35353B",
	BgPressed:                "#3A3A41",
	BgDangerHover:            "#3A1F22",
	BgSearchMatch:            "#2C2616",
	BgSearchMatchCurrent:     "#3C3218",
	BorderSearchMatchCurrent: "#C99220",

	BorderDivider:     "#2E2E33",
	BorderSubtle:      "#333338",
	BorderControl:     "#44444C",
	BorderSelected:    "#3E3E45",
	BorderDangerHover: "#7A2B2B",

	TextPrimary:   "#F3F3F4",
	TextSecondary: "#B4B4BC",
	TextMuted:     "#9A9AA3",
	TextDisabled:  "#7A7A83",
	TextOnAccent:  "#FFFFFF",

	Accent:        "#5A60E0",
	AccentHover:   "#6B70EA",
	AccentPressed: "#4E54CF",

	Success:     "#3FBF74",
	SuccessBg:   "#16301F",
	SuccessText: "#5FD28F",
	Warning:     "#E0A021",
	WarningText: "#E8B84A",
	Danger:      "#E5484D",
	DangerText:  "#F5A3A3",

	SyntaxKey:    "#9BA3FA",
	SyntaxString: "#6AD496",
	SyntaxNumber: "#F0A95C",
	SyntaxBool:   "#DE9CEB",
	SyntaxNull:   "#A1A8B5",

	BgToast:          "#34343B",
	BorderToast:      "#4B4B55",
	TextToast:        "#F5F5F7",
	ToastIconSuccess: "#5FD28F",
	ToastIconError:   "#F5A3A3",
}

func ld(lightHex, darkHex string) s.Color {
	return s.LightDark(s.Hex(lightHex), s.Hex(darkHex))
}

// Adaptive semantic color tokens (Light + Dark).
var (
	BgWindow        = ld(LightColors.BgWindow, DarkColors.BgWindow)
	BgSurface       = ld(LightColors.BgSurface, DarkColors.BgSurface)
	BgSurfaceSubtle = ld(LightColors.BgSurfaceSubtle, DarkColors.BgSurfaceSubtle)
	BgSurfaceStrong = ld(LightColors.BgSurfaceStrong, DarkColors.BgSurfaceStrong)
	BgResultField   = ld(LightColors.BgResultField, DarkColors.BgResultField)
	BgFooter        = ld(LightColors.BgFooter, DarkColors.BgFooter)
	BgBannerWarn    = ld(LightColors.BgBannerWarn, DarkColors.BgBannerWarn)

	BgHover                  = ld(LightColors.BgHover, DarkColors.BgHover)
	BgHoverStrong            = ld(LightColors.BgHoverStrong, DarkColors.BgHoverStrong)
	BgSelected               = ld(LightColors.BgSelected, DarkColors.BgSelected)
	BgPressed                = ld(LightColors.BgPressed, DarkColors.BgPressed)
	BgDangerHover            = ld(LightColors.BgDangerHover, DarkColors.BgDangerHover)
	BgSearchMatch            = ld(LightColors.BgSearchMatch, DarkColors.BgSearchMatch)
	BgSearchMatchCurrent     = ld(LightColors.BgSearchMatchCurrent, DarkColors.BgSearchMatchCurrent)
	BorderSearchMatchCurrent = ld(LightColors.BorderSearchMatchCurrent, DarkColors.BorderSearchMatchCurrent)

	BorderDivider     = ld(LightColors.BorderDivider, DarkColors.BorderDivider)
	BorderSubtle      = ld(LightColors.BorderSubtle, DarkColors.BorderSubtle)
	BorderControl     = ld(LightColors.BorderControl, DarkColors.BorderControl)
	BorderSelected    = ld(LightColors.BorderSelected, DarkColors.BorderSelected)
	BorderDangerHover = ld(LightColors.BorderDangerHover, DarkColors.BorderDangerHover)

	TextPrimary   = ld(LightColors.TextPrimary, DarkColors.TextPrimary)
	TextSecondary = ld(LightColors.TextSecondary, DarkColors.TextSecondary)
	TextMuted     = ld(LightColors.TextMuted, DarkColors.TextMuted)
	TextDisabled  = ld(LightColors.TextDisabled, DarkColors.TextDisabled)
	TextOnAccent  = s.Hex(LightColors.TextOnAccent)

	Accent        = ld(LightColors.Accent, DarkColors.Accent)
	AccentHover   = ld(LightColors.AccentHover, DarkColors.AccentHover)
	AccentPressed = ld(LightColors.AccentPressed, DarkColors.AccentPressed)

	Success     = ld(LightColors.Success, DarkColors.Success)
	SuccessBg   = ld(LightColors.SuccessBg, DarkColors.SuccessBg)
	SuccessText = ld(LightColors.SuccessText, DarkColors.SuccessText)
	Warning     = ld(LightColors.Warning, DarkColors.Warning)
	WarningText = ld(LightColors.WarningText, DarkColors.WarningText)
	Danger      = ld(LightColors.Danger, DarkColors.Danger)
	DangerText  = ld(LightColors.DangerText, DarkColors.DangerText)

	SyntaxKey    = ld(LightColors.SyntaxKey, DarkColors.SyntaxKey)
	SyntaxString = ld(LightColors.SyntaxString, DarkColors.SyntaxString)
	SyntaxNumber = ld(LightColors.SyntaxNumber, DarkColors.SyntaxNumber)
	SyntaxBool   = ld(LightColors.SyntaxBool, DarkColors.SyntaxBool)
	SyntaxNull   = ld(LightColors.SyntaxNull, DarkColors.SyntaxNull)

	BgToast          = ld(LightColors.BgToast, DarkColors.BgToast)
	BorderToast      = ld(LightColors.BorderToast, DarkColors.BorderToast)
	TextToast        = ld(LightColors.TextToast, DarkColors.TextToast)
	ToastIconSuccess = ld(LightColors.ToastIconSuccess, DarkColors.ToastIconSuccess)
	ToastIconError   = ld(LightColors.ToastIconError, DarkColors.ToastIconError)
	ShadowToast      = s.LightDark(s.RGBA(0, 0, 0, 0.18), s.RGBA(0, 0, 0, 0.42))
)

// Spacing scale (4pt base).
const (
	Space2XS float32 = 2
	SpaceXS  float32 = 4
	SpaceSM  float32 = 6
	SpaceMD  float32 = 8
	SpaceLG  float32 = 10
	SpaceXL  float32 = 12
	Space2XL float32 = 14
	Space3XL float32 = 16
	Space4XL float32 = 18
	Space5XL float32 = 20
)

// Corner radius scale.
const (
	RadiusXS     float32 = 2
	RadiusIconSM float32 = 5
	RadiusSM     float32 = 6
	RadiusBadge  float32 = 7
	RadiusMD     float32 = 8
	RadiusLG     float32 = 9
	RadiusXL     float32 = 10
	RadiusToast  float32 = 16
	RadiusWindow         = 16
)

// Typography scale.
const (
	FontSizeDisplay float32 = 20
	FontSizeTitle   float32 = 16
	FontSizeBody    float32 = 13.5
	FontSizeControl float32 = 13
	FontSizeSub     float32 = 12
	FontSizeMeta    float32 = 11.5
	FontSizeMicro   float32 = 11
)

// Component & icon sizing tokens.
const (
	IconSizeHeader     float32 = 20
	IconSizeRow        float32 = 32
	IconSizeTile       float32 = 42
	TileWidth          float32 = 76
	ThumbWidth         float32 = 56
	ThumbHeight        float32 = 36
	SizeInputWidth     float32 = 80
	ResizeSidebarWidth float32 = 192
	ResizeCardWidth    float32 = 148
	ResizeThumbSize    float32 = 124
	BtnHeightCompact   float32 = 26
	BtnHeightRegular   float32 = 28
	BtnHeightAction    float32 = 30
	BtnMinWidthList        float32 = 60
	BtnMinWidthTool        float32 = 64
	BtnMinWidthAct         float32 = 112
	IconBtnSizeCompact     float32 = BtnHeightCompact
	IconBtnSizeMini        float32 = 22
	IconSizeButton         float32 = 14
	IconSizeMini           float32 = 13
	DetachedTitleBarHeight float32 = 40
	TitleBarBtnSize        float32 = 28
	TitleBarIconSize       float32 = 14
	TitleBarDragMinWidth   float32 = 48
	ToolInputHeight        float32 = 36

	ToastIconSize          float32 = 14
	ToastMaxWidth          float32 = 360
	ToastTopOffsetPanel    float32 = 64
	ToastTopOffsetDetached float32 = 50
	ToastTopOffsetDefault  float32 = 16
	ToastMotionOffsetY     float32 = -6
	ToastDuration                  = 1500 * time.Millisecond
	ToastEnterDuration             = 150 * time.Millisecond
	ToastExitDuration              = 100 * time.Millisecond
)

// Home tile name tokens: names wrap to at most two lines, and the name area always
// reserves two lines so tiles in the same row keep the same height.
const (
	TileNameMaxLines   int     = 2
	TileNameLineHeight float32 = 15
	TileNameHeight     float32 = TileNameLineHeight * float32(TileNameMaxLines)
)

// LightTheme builds the MyGo Light *ui.Theme aligned with ATools' palette.
func LightTheme() *ui.Theme {
	t := ui.LightTheme()
	applySpec(t, LightColors)
	return t
}

// DarkTheme builds the MyGo Dark *ui.Theme aligned with ATools' palette.
func DarkTheme() *ui.Theme {
	t := ui.DarkTheme()
	applySpec(t, DarkColors)
	return t
}

func applySpec(t *ui.Theme, c PaletteSpec) {
	t.Background = s.Hex(c.BgWindow)
	t.Surface = s.Hex(c.BgSurface)
	t.SurfaceHover = s.Hex(c.BgHover)
	t.SurfacePressed = s.Hex(c.BgPressed)
	t.Border = s.Hex(c.BorderControl)
	t.BorderStrong = s.Hex(c.BorderControl)
	t.Text = s.Hex(c.TextPrimary)
	t.TextMuted = s.Hex(c.TextMuted)
	t.Accent = s.Hex(c.Accent)
	t.AccentHover = s.Hex(c.AccentHover)
	t.AccentPressed = s.Hex(c.AccentPressed)
	t.AccentText = s.Hex(c.TextOnAccent)
	t.Danger = s.Hex(c.Danger)
	t.Warning = s.Hex(c.Warning)
	t.Success = s.Hex(c.Success)
}

// Shared reusable style primitives.
var (
	DividerStyle = s.Of(s.Background(BorderDivider))

	CardStyle = s.Of(
		s.Width(s.Fill),
		s.Padding(SpaceLG, Space2XL),
		s.Gap(SpaceMD),
		s.Radius(RadiusXL),
		s.Background(BgSurface),
		s.BorderWidth(1),
		s.BorderColor(BorderSubtle),
	)

	CardFormStyle = s.Of(
		s.Width(s.Fill),
		s.Padding(SpaceXL, Space2XL),
		s.Gap(SpaceLG),
		s.Radius(RadiusXL),
		s.Background(BgSurface),
		s.BorderWidth(1),
		s.BorderColor(BorderSubtle),
	)

	ResultFieldStyle = s.Of(
		s.Grow(1),
		s.MinWidth(0),
		s.Padding(SpaceSM, SpaceLG),
		s.Radius(RadiusSM),
		s.Background(BgResultField),
		s.BorderWidth(1),
		s.BorderColor(BorderSubtle),
	)

	// Tool-internal primary input bar styles (e.g. File Search query bar, Calculator expression bar).
	ToolInputWrapStyle = s.Of(
		s.Direction(s.Horizontal),
		s.Align(s.Center),
		s.Width(s.Fill),
		s.Height(ToolInputHeight),
		s.Padding(0, SpaceSM, 0, SpaceLG),
		s.Gap(SpaceSM),
		s.Radius(RadiusMD),
		s.Background(BgSurface),
		s.BorderWidth(1),
		s.BorderColor(BorderControl),
	)

	ToolInputFocusedStyle = s.Of(
		s.BorderColor(Accent),
	)

	ToolInputFieldStyle = s.Of(
		s.Grow(1),
		s.MinWidth(0),
		s.FontSize(FontSizeBody),
		s.Padding(SpaceXS, 0),
		s.TextColor(TextPrimary),
		s.Background(s.Transparent),
		s.BorderWidth(0),
		s.BorderColor(s.Transparent),
		s.PlaceholderColor(TextMuted),
		s.Hover(s.BorderColor(s.Transparent)),
		s.Focused(s.BorderColor(s.Transparent)),
	)

	RowIndicatorIdle = s.Of(
		s.Width(3),
		s.Height(18),
		s.Radius(RadiusXS),
		s.NoShrink(true),
		s.Background(s.Transparent),
	)

	RowIndicatorActive = s.Of(
		s.Width(3),
		s.Height(18),
		s.Radius(RadiusXS),
		s.NoShrink(true),
		s.Background(Accent),
	)

	// Button hierarchy styles (Primary / Secondary / Danger, with crisp Disabled contrast).
	ButtonPrimaryCompactStyle = s.Of(
		s.Height(BtnHeightCompact),
		s.MinWidth(BtnMinWidthList),
		s.Padding(0, SpaceXL),
		s.Radius(RadiusSM),
		s.FontSize(FontSizeSub),
		s.FontWeight(s.Medium),
		s.BorderWidth(0),
		s.Background(Accent),
		s.TextColor(TextOnAccent),
		s.Hover(s.Background(AccentHover)),
		s.Pressed(s.Background(AccentPressed)),
		s.Disabled(
			s.Background(BgSurfaceSubtle),
			s.TextColor(TextDisabled),
			s.BorderWidth(1),
			s.BorderColor(BorderSubtle),
			s.Opacity(1),
		),
	)

	ButtonPrimaryRegularStyle = s.Of(
		s.Height(BtnHeightRegular),
		s.MinWidth(BtnMinWidthTool),
		s.Padding(0, SpaceXL),
		s.Radius(RadiusSM),
		s.FontSize(12.5),
		s.FontWeight(s.Medium),
		s.BorderWidth(0),
		s.Background(Accent),
		s.TextColor(TextOnAccent),
		s.Hover(s.Background(AccentHover)),
		s.Pressed(s.Background(AccentPressed)),
		s.Disabled(
			s.Background(BgSurfaceSubtle),
			s.TextColor(TextDisabled),
			s.BorderWidth(1),
			s.BorderColor(BorderSubtle),
			s.Opacity(1),
		),
	)

	ButtonPrimaryActionStyle = s.Of(
		s.Height(BtnHeightAction),
		s.MinWidth(BtnMinWidthAct),
		s.Padding(0, Space3XL),
		s.Radius(RadiusBadge),
		s.FontSize(FontSizeControl),
		s.FontWeight(s.Medium),
		s.BorderWidth(0),
		s.Background(Accent),
		s.TextColor(TextOnAccent),
		s.Hover(s.Background(AccentHover)),
		s.Pressed(s.Background(AccentPressed)),
		s.Disabled(
			s.Background(BgSurfaceSubtle),
			s.TextColor(TextDisabled),
			s.BorderWidth(1),
			s.BorderColor(BorderSubtle),
			s.Opacity(1),
		),
	)

	ButtonSecondaryCompactStyle = s.Of(
		s.Height(BtnHeightCompact),
		s.Padding(0, SpaceLG),
		s.Radius(RadiusSM),
		s.FontSize(FontSizeSub),
		s.FontWeight(s.Medium),
		s.BorderWidth(1),
		s.BorderColor(BorderControl),
		s.Background(BgSurface),
		s.TextColor(TextPrimary),
		s.Hover(s.Background(BgHover), s.BorderColor(BorderControl)),
		s.Pressed(s.Background(BgPressed)),
		s.Disabled(
			s.Background(BgSurfaceSubtle),
			s.TextColor(TextDisabled),
			s.BorderColor(BorderSubtle),
			s.Opacity(1),
		),
	)

	ButtonSecondaryRegularStyle = s.Of(
		s.Height(BtnHeightRegular),
		s.MinWidth(BtnMinWidthTool),
		s.Padding(0, SpaceXL),
		s.Radius(RadiusSM),
		s.FontSize(12.5),
		s.FontWeight(s.Medium),
		s.BorderWidth(1),
		s.BorderColor(BorderControl),
		s.Background(BgSurface),
		s.TextColor(TextPrimary),
		s.Hover(s.Background(BgHover), s.BorderColor(BorderControl)),
		s.Pressed(s.Background(BgPressed)),
		s.Disabled(
			s.Background(BgSurfaceSubtle),
			s.TextColor(TextDisabled),
			s.BorderColor(BorderSubtle),
			s.Opacity(1),
		),
	)

	ButtonSecondaryActionStyle = s.Of(
		s.Height(BtnHeightAction),
		s.MinWidth(BtnMinWidthAct),
		s.Padding(0, Space3XL),
		s.Radius(RadiusBadge),
		s.FontSize(FontSizeControl),
		s.FontWeight(s.Medium),
		s.BorderWidth(1),
		s.BorderColor(BorderControl),
		s.Background(BgSurface),
		s.TextColor(TextPrimary),
		s.Hover(s.Background(BgHover), s.BorderColor(BorderControl)),
		s.Pressed(s.Background(BgPressed)),
		s.Disabled(
			s.Background(BgSurfaceSubtle),
			s.TextColor(TextDisabled),
			s.BorderColor(BorderSubtle),
			s.Opacity(1),
		),
	)

	ButtonDangerCompactStyle = s.Of(
		s.Height(BtnHeightCompact),
		s.MinWidth(BtnMinWidthList),
		s.Padding(0, SpaceXL),
		s.Radius(RadiusSM),
		s.FontSize(FontSizeSub),
		s.FontWeight(s.Medium),
		s.BorderWidth(1),
		s.BorderColor(BorderControl),
		s.Background(BgSurface),
		s.TextColor(TextSecondary),
		s.Hover(s.Background(BgDangerHover), s.TextColor(DangerText), s.BorderColor(BorderDangerHover)),
		s.Pressed(s.Background(BgDangerHover), s.TextColor(Danger)),
		s.Disabled(
			s.Background(BgSurfaceSubtle),
			s.TextColor(TextDisabled),
			s.BorderColor(BorderSubtle),
			s.Opacity(1),
		),
	)

	// Icon-only button styles (transparent resting surface, hover/pressed tint, muted disabled state).
	IconButtonCompactStyle = s.Of(
		s.Width(IconBtnSizeCompact),
		s.Height(IconBtnSizeCompact),
		s.Padding(0),
		s.Radius(RadiusSM),
		s.BorderWidth(0),
		s.NoShrink(true),
		s.Background(s.Transparent),
		s.TextColor(TextSecondary),
		s.Hover(s.Background(BgHover), s.TextColor(TextPrimary)),
		s.Pressed(s.Background(BgPressed), s.TextColor(TextPrimary)),
		s.Disabled(
			s.Background(s.Transparent),
			s.TextColor(TextDisabled),
			s.Opacity(0.42),
		),
	)

	IconButtonCompactActiveStyle = s.Of(
		s.Background(BgSelected),
		s.TextColor(TextPrimary),
		s.BorderWidth(1),
		s.BorderColor(BorderSelected),
		s.Hover(s.Background(BgHoverStrong), s.TextColor(TextPrimary), s.BorderColor(BorderControl)),
		s.Pressed(s.Background(BgPressed), s.TextColor(TextPrimary)),
	)

	IconButtonDangerCompactStyle = s.Of(
		s.Width(IconBtnSizeCompact),
		s.Height(IconBtnSizeCompact),
		s.Padding(0),
		s.Radius(RadiusSM),
		s.BorderWidth(0),
		s.NoShrink(true),
		s.Background(s.Transparent),
		s.TextColor(TextSecondary),
		s.Hover(s.Background(BgDangerHover), s.TextColor(DangerText)),
		s.Pressed(s.Background(BgDangerHover), s.TextColor(Danger)),
		s.Disabled(
			s.Background(s.Transparent),
			s.TextColor(TextDisabled),
			s.Opacity(0.42),
		),
	)

	IconButtonMiniStyle = s.Of(
		s.Width(IconBtnSizeMini),
		s.Height(IconBtnSizeMini),
		s.Padding(0),
		s.Radius(RadiusSM),
		s.BorderWidth(0),
		s.NoShrink(true),
		s.Background(s.Transparent),
		s.TextColor(TextSecondary),
		s.Hover(s.Background(BgHover), s.TextColor(TextPrimary)),
		s.Pressed(s.Background(BgPressed), s.TextColor(TextPrimary)),
		s.Disabled(
			s.Background(s.Transparent),
			s.TextColor(TextDisabled),
			s.Opacity(0.42),
		),
	)

	IconButtonGlyphStyle = s.Of(
		s.Width(IconSizeButton),
		s.Height(IconSizeButton),
		s.NoShrink(true),
	)

	IconButtonMiniGlyphStyle = s.Of(
		s.Width(IconSizeMini),
		s.Height(IconSizeMini),
		s.NoShrink(true),
	)

	ToastStyle = s.Of(
		s.Direction(s.Horizontal),
		s.Align(s.Center),
		s.Gap(SpaceSM),
		s.Padding(SpaceSM, Space2XL),
		s.MaxWidth(ToastMaxWidth),
		s.Radius(RadiusToast),
		s.Background(BgToast),
		s.BorderWidth(1),
		s.BorderColor(BorderToast),
		s.Shadow(s.BoxShadow{Y: 4, Blur: 14, Color: ShadowToast}),
	)

	ToastTextStyle = s.Of(
		s.FontSize(FontSizeSub),
		s.FontWeight(s.Medium),
		s.TextColor(TextToast),
		s.SingleLine(true),
	)

	ToastIconStyle = s.Of(
		s.Width(ToastIconSize),
		s.Height(ToastIconSize),
		s.NoShrink(true),
	)
)
