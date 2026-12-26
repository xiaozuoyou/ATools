// Package theme defines ATools' single source of truth design tokens and reusable
// UI style primitives for both Light and Dark appearances. See DESIGN.md.
package theme

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// PaletteSpec holds concrete hex colors for one appearance (Light or Dark).
// Exported for contrast verification tests and documentation parity.
type PaletteSpec struct {
	BgWindow        string
	BgSurface       string
	BgSurfaceSubtle string
	BgSurfaceStrong string
	BgResultField   string
	BgBannerWarn    string

	BgHover       string
	BgHoverStrong string
	BgSelected    string
	BgPressed     string
	BgDangerHover string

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
}

// LightColors defines the Light theme color palette.
var LightColors = PaletteSpec{
	BgWindow:        "#FFFFFF",
	BgSurface:       "#F7F8FA",
	BgSurfaceSubtle: "#F3F4F6",
	BgSurfaceStrong: "#E7EAEF",
	BgResultField:   "#FFFFFF",
	BgBannerWarn:    "#FFFBEB",

	BgHover:       "#F3F4F7",
	BgHoverStrong: "#DCE0E8",
	BgSelected:    "#EAEFF6",
	BgPressed:     "#E2E7F0",
	BgDangerHover: "#FEF2F2",

	BorderDivider:     "#EAECF0",
	BorderSubtle:      "#E5E8EE",
	BorderControl:     "#D5D9E2",
	BorderSelected:    "#DCE2EC",
	BorderDangerHover: "#FCA5A5",

	TextPrimary:   "#18181B",
	TextSecondary: "#525866",
	TextMuted:     "#6B7280",
	TextDisabled:  "#9CA3AF",
	TextOnAccent:  "#FFFFFF",

	Accent:        "#2563EB",
	AccentHover:   "#1D4ED8",
	AccentPressed: "#1E40AF",

	Success:     "#16A34A",
	SuccessBg:   "#ECFDF3",
	SuccessText: "#047857",
	Warning:     "#D97706",
	WarningText: "#B45309",
	Danger:      "#DC2626",
	DangerText:  "#B91C1C",
}

// DarkColors defines the Dark theme color palette.
var DarkColors = PaletteSpec{
	BgWindow:        "#18181B",
	BgSurface:       "#22252C",
	BgSurfaceSubtle: "#262931",
	BgSurfaceStrong: "#323742",
	BgResultField:   "#1B1E24",
	BgBannerWarn:    "#2B2312",

	BgHover:       "#282C35",
	BgHoverStrong: "#3E4451",
	BgSelected:    "#2E3440",
	BgPressed:     "#343A47",
	BgDangerHover: "#3A1D21",

	BorderDivider:     "#2F333D",
	BorderSubtle:      "#343844",
	BorderControl:     "#434957",
	BorderSelected:    "#3B414E",
	BorderDangerHover: "#7F1D1D",

	TextPrimary:   "#F4F4F5",
	TextSecondary: "#A8B0C0",
	TextMuted:     "#8E96A4",
	TextDisabled:  "#6E7685",
	TextOnAccent:  "#FFFFFF",

	Accent:        "#2563EB",
	AccentHover:   "#3B82F6",
	AccentPressed: "#1D4ED8",

	Success:     "#22C55E",
	SuccessBg:   "#132D21",
	SuccessText: "#34D399",
	Warning:     "#F59E0B",
	WarningText: "#FBBF24",
	Danger:      "#EF4444",
	DangerText:  "#FCA5A5",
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
	BgFooter        = s.LightDark(s.RGBA(0, 0, 0, 0.022), s.RGBA(255, 255, 255, 0.025))
	BgBannerWarn    = ld(LightColors.BgBannerWarn, DarkColors.BgBannerWarn)

	BgHover       = ld(LightColors.BgHover, DarkColors.BgHover)
	BgHoverStrong = ld(LightColors.BgHoverStrong, DarkColors.BgHoverStrong)
	BgSelected    = ld(LightColors.BgSelected, DarkColors.BgSelected)
	BgPressed     = ld(LightColors.BgPressed, DarkColors.BgPressed)
	BgDangerHover = ld(LightColors.BgDangerHover, DarkColors.BgDangerHover)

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
)

// Spacing scale (4pt base).
const (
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
	RadiusIconLG float32 = 11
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
	IconSizeHeader   float32 = 20
	IconSizeRow      float32 = 32
	IconSizeTile     float32 = 42
	GlyphSizeHeader  float32 = 11
	GlyphSizeRow     float32 = 16
	GlyphSizeTile    float32 = 20
	TileWidth        float32 = 76
	ThumbWidth       float32 = 56
	ThumbHeight      float32 = 36
	BtnHeightCompact float32 = 26
	BtnHeightRegular float32 = 28
	BtnHeightAction  float32 = 30
	BtnMinWidthList  float32 = 60
	BtnMinWidthTool  float32 = 64
	BtnMinWidthAct   float32 = 112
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
		s.Background(BgWindow),
		s.TextColor(TextPrimary),
		s.Hover(s.Background(BgHover), s.BorderColor(BorderControl)),
		s.Pressed(s.Background(BgPressed)),
		s.Disabled(
			s.Background(BgSurface),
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
		s.Background(BgWindow),
		s.TextColor(TextPrimary),
		s.Hover(s.Background(BgHover), s.BorderColor(BorderControl)),
		s.Pressed(s.Background(BgPressed)),
		s.Disabled(
			s.Background(BgSurface),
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
		s.Background(BgWindow),
		s.TextColor(TextPrimary),
		s.Hover(s.Background(BgHover), s.BorderColor(BorderControl)),
		s.Pressed(s.Background(BgPressed)),
		s.Disabled(
			s.Background(BgSurface),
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
		s.Background(BgWindow),
		s.TextColor(TextSecondary),
		s.Hover(s.Background(BgDangerHover), s.TextColor(DangerText), s.BorderColor(BorderDangerHover)),
		s.Pressed(s.Background(BgDangerHover), s.TextColor(Danger)),
		s.Disabled(
			s.Background(BgSurface),
			s.TextColor(TextDisabled),
			s.BorderColor(BorderSubtle),
			s.Opacity(1),
		),
	)
)
