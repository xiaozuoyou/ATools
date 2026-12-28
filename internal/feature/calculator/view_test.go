package calculatorfeature

import (
	"testing"

	"github.com/egoist/mygo/ui"

	"atools/internal/feature"
)

func TestCalculatorSVGIconsSupportedByMyGo(t *testing.T) {
	if u := calcClearIcon.Unsupported(); len(u) != 0 {
		t.Fatalf("calcClearIcon unsupported SVG features: %v", u)
	}
}

func TestCalculatorRenderViewStandaloneInitialInput(t *testing.T) {
	f := New(t.TempDir(), func(string) error { return nil })
	tt := ui.NewTester(func() {
		f.RenderView(feature.ViewHost{
			InitialInput: &feature.InputPayload{Kind: feature.InputText, Text: "(12+8)*5"},
		})
	}, 680, 420)
	defer tt.Close()
	tt.Frame()

	if !tt.Focused("算式输入框") {
		t.Fatal("expected expression input auto-focused")
	}
	if !tt.HasText("= 100") {
		t.Fatalf("expected prefilled evaluation = 100: %v", tt.Texts())
	}
	if len(tt.Untracked()) != 0 || len(tt.StaticEffects()) != 0 {
		t.Fatalf("reactive issues: untracked=%v static=%v", tt.Untracked(), tt.StaticEffects())
	}
}
