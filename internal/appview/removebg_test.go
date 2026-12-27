package appview

import (
	"testing"

	"atools/internal/feature"
	"atools/internal/feature/removebg"

	"github.com/egoist/mygo/transfer"
	"github.com/egoist/mygo/ui"
)

func TestRemoveBackgroundPaste(t *testing.T) {
	registry := feature.NewRegistry()
	registry.Register(removebg.New(removebg.Options{}))
	panel := NewPanel(Options{Registry: registry, InitialEnabled: []string{"removebg"}})
	tt := ui.NewTester(panel.View, PanelWidth, PanelHeight)
	panel.PrepareShow()
	tt.Frame()
	if err := tt.Click("去除背景"); err != nil {
		t.Fatal(err, tt.Texts())
	}
	tt.Frame()
	if err := tt.Focus("万能搜索框"); err != nil {
		t.Fatal(err)
	}
	tt.SetClipboardData(transfer.New(transfer.NewItem(transfer.Bytes(transfer.PNG, []byte("invalid")))))
	tt.Command("paste")
	tt.Frame()
	if !tt.HasText("正在去除背景…") && !tt.HasText("请选择 PNG 或 JPEG 图片") {
		t.Fatal(tt.Texts())
	}
	if len(tt.Untracked()) != 0 || len(tt.StaticEffects()) != 0 {
		t.Fatal(tt.Untracked(), tt.StaticEffects())
	}
}
