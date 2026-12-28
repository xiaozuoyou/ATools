package theme

import (
	"math"
	"testing"

	s "github.com/egoist/mygo/style"
)

func linearize(channel uint8) float64 {
	c := float64(channel) / 255.0
	if c <= 0.03928 {
		return c / 12.92
	}
	return math.Pow((c+0.055)/1.055, 2.4)
}

func relativeLuminance(hex string) float64 {
	c := s.Hex(hex)
	return 0.2126*linearize(c.R) + 0.7152*linearize(c.G) + 0.0722*linearize(c.B)
}

func contrastRatio(fgHex, bgHex string) float64 {
	l1 := relativeLuminance(fgHex)
	l2 := relativeLuminance(bgHex)
	if l1 < l2 {
		l1, l2 = l2, l1
	}
	return (l1 + 0.05) / (l2 + 0.05)
}

func TestPaletteContrastWCAG(t *testing.T) {
	specs := []struct {
		name string
		spec PaletteSpec
	}{
		{"Light", LightColors},
		{"Dark", DarkColors},
	}

	for _, tc := range specs {
		t.Run(tc.name, func(t *testing.T) {
			p := tc.spec
			checks := []struct {
				label string
				fg    string
				bg    string
				minCR float64
			}{
				// Primary text must stay crisp on window, card, hover, and selected rows.
				{"TextPrimary on BgWindow", p.TextPrimary, p.BgWindow, 7.0},
				{"TextPrimary on BgSurface", p.TextPrimary, p.BgSurface, 7.0},
				{"TextPrimary on BgHover", p.TextPrimary, p.BgHover, 7.0},
				{"TextPrimary on BgSelected", p.TextPrimary, p.BgSelected, 7.0},
				{"TextPrimary on BgSurfaceStrong", p.TextPrimary, p.BgSurfaceStrong, 7.0},

				// Secondary & muted text must remain AA readable on window, surface, hover, and selected.
				{"TextSecondary on BgWindow", p.TextSecondary, p.BgWindow, 4.5},
				{"TextSecondary on BgSurface", p.TextSecondary, p.BgSurface, 4.5},
				{"TextSecondary on BgSelected", p.TextSecondary, p.BgSelected, 4.5},
				{"TextMuted on BgWindow", p.TextMuted, p.BgWindow, 4.5},
				{"TextMuted on BgSelected", p.TextMuted, p.BgSelected, 4.0},

				// Button & delta feedback states.
				{"TextOnAccent on Accent", p.TextOnAccent, p.Accent, 4.5},
				{"SuccessText on SuccessBg", p.SuccessText, p.SuccessBg, 4.5},
				{"SuccessText on BgSurface", p.SuccessText, p.BgSurface, 4.5},
				{"WarningText on BgSurface", p.WarningText, p.BgSurface, 4.5},
				{"DangerText on BgDangerHover", p.DangerText, p.BgDangerHover, 4.5},

				// Syntax tokens must stay AA readable on result field, card surface, and selected rows.
				{"SyntaxKey on BgResultField", p.SyntaxKey, p.BgResultField, 4.5},
				{"SyntaxKey on BgSelected", p.SyntaxKey, p.BgSelected, 4.5},
				{"SyntaxString on BgResultField", p.SyntaxString, p.BgResultField, 4.5},
				{"SyntaxString on BgSelected", p.SyntaxString, p.BgSelected, 4.5},
				{"SyntaxNumber on BgResultField", p.SyntaxNumber, p.BgResultField, 4.5},
				{"SyntaxNumber on BgSelected", p.SyntaxNumber, p.BgSelected, 4.5},
				{"SyntaxBool on BgResultField", p.SyntaxBool, p.BgResultField, 4.5},
				{"SyntaxBool on BgSelected", p.SyntaxBool, p.BgSelected, 4.5},
				{"SyntaxNull on BgResultField", p.SyntaxNull, p.BgResultField, 4.5},
				{"SyntaxNull on BgSelected", p.SyntaxNull, p.BgSelected, 4.5},

				// Search highlight backgrounds must keep all text and syntax tokens AA readable.
				{"TextPrimary on BgSearchMatch", p.TextPrimary, p.BgSearchMatch, 7.0},
				{"TextPrimary on BgSearchMatchCurrent", p.TextPrimary, p.BgSearchMatchCurrent, 7.0},
				{"TextSecondary on BgSearchMatch", p.TextSecondary, p.BgSearchMatch, 4.5},
				{"TextSecondary on BgSearchMatchCurrent", p.TextSecondary, p.BgSearchMatchCurrent, 4.5},
				{"TextMuted on BgSearchMatch", p.TextMuted, p.BgSearchMatch, 4.5},
				{"TextMuted on BgSearchMatchCurrent", p.TextMuted, p.BgSearchMatchCurrent, 4.5},
				{"SyntaxKey on BgSearchMatch", p.SyntaxKey, p.BgSearchMatch, 4.5},
				{"SyntaxKey on BgSearchMatchCurrent", p.SyntaxKey, p.BgSearchMatchCurrent, 4.5},
				{"SyntaxString on BgSearchMatch", p.SyntaxString, p.BgSearchMatch, 4.5},
				{"SyntaxString on BgSearchMatchCurrent", p.SyntaxString, p.BgSearchMatchCurrent, 4.5},
				{"SyntaxNumber on BgSearchMatch", p.SyntaxNumber, p.BgSearchMatch, 4.5},
				{"SyntaxNumber on BgSearchMatchCurrent", p.SyntaxNumber, p.BgSearchMatchCurrent, 4.5},
				{"SyntaxBool on BgSearchMatch", p.SyntaxBool, p.BgSearchMatch, 4.5},
				{"SyntaxBool on BgSearchMatchCurrent", p.SyntaxBool, p.BgSearchMatchCurrent, 4.5},
				{"SyntaxNull on BgSearchMatch", p.SyntaxNull, p.BgSearchMatch, 4.5},
				{"SyntaxNull on BgSearchMatchCurrent", p.SyntaxNull, p.BgSearchMatchCurrent, 4.5},

				// Toast pill text and status icons must stay crisp on BgToast in both appearances.
				{"TextToast on BgToast", p.TextToast, p.BgToast, 7.0},
				{"ToastIconSuccess on BgToast", p.ToastIconSuccess, p.BgToast, 4.5},
				{"ToastIconError on BgToast", p.ToastIconError, p.BgToast, 4.5},

				// Icon button resting & hover states must stay readable on result fields and hover surfaces.
				{"TextSecondary on BgResultField", p.TextSecondary, p.BgResultField, 4.5},
				{"TextPrimary on BgHoverStrong", p.TextPrimary, p.BgHoverStrong, 7.0},
			}

			for _, ch := range checks {
				cr := contrastRatio(ch.fg, ch.bg)
				if cr < ch.minCR {
					t.Errorf("%s (%s on %s): contrast=%.2f, want >= %.2f", ch.label, ch.fg, ch.bg, cr, ch.minCR)
				}
			}
		})
	}
}

func TestMyGoThemeBuilders(t *testing.T) {
	light := LightTheme()
	dark := DarkTheme()
	if light.Dark || !dark.Dark {
		t.Fatalf("unexpected theme polarity: light.Dark=%v dark.Dark=%v", light.Dark, dark.Dark)
	}
	if light.Text == dark.Text || light.Background == dark.Background {
		t.Fatal("light and dark themes must have distinct Text and Background colors")
	}
}
