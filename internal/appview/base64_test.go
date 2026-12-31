package appview

import (
	"testing"

	"github.com/egoist/mygo/ui"

	"atools/internal/feature"
	base64feature "atools/internal/feature/base64"
	"atools/internal/quickaction"
)

func TestBase64EnablementContextSearchAndVerticalView(t *testing.T) {
	var copied []string
	reg := feature.NewRegistry()
	reg.SetMarketVersion("v26.1228.3")
	reg.AddContextActionProvider(quickaction.New(quickaction.Options{
		CopyText: func(s string) error {
			copied = append(copied, s)
			return nil
		},
	}))
	reg.Register(base64feature.New(func(s string) error {
		copied = append(copied, s)
		return nil
	}))

	// 1. Disabled plugin must not propose Base64 suggestions or keyword entries on home screen.
	panel := NewPanel(Options{Registry: reg, InitialEnabled: []string{}})
	tt := ui.NewTester(panel.View, PanelWidth, PanelHeight)
	defer tt.Close()

	if err := tt.Focus("万能搜索框"); err != nil {
		t.Fatal(err)
	}
	tt.Type("SGVsbG8gQVRvb2xzIQ==")
	tt.Frame()
	if tt.HasText("Base64 解码") || tt.HasText("Base64 编解码") {
		t.Fatalf("disabled base64 plugin must not suggest on home screen: %q", tt.Texts())
	}

	for _, kw := range []string{"base64", "b64", "编码", "加密"} {
		panel.PrepareShow()
		tt.Frame()
		if err := tt.Focus("万能搜索框"); err != nil {
			t.Fatal(err)
		}
		tt.Type(kw)
		tt.Frame()
		if tt.HasText("Base64 编解码") {
			t.Fatalf("disabled base64 plugin must not match keyword %q: %q", kw, tt.Texts())
		}
	}

	// 2. Enable via Plugin Market and return home.
	panel.PrepareShow()
	tt.Frame()
	if err := tt.Click("插件市场"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.Click("添加 Base64 编解码"); err != nil {
		t.Fatalf("enable Base64 编解码 in market: %v", err)
	}
	tt.Frame()
	if err := tt.Click("返回首页"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()

	// 3. Keywords surface the tool entry, while plain text never auto-suggests Base64 encoding.
	for _, kw := range []string{"base64", "b64", "编码", "加密"} {
		panel.PrepareShow()
		tt.Frame()
		if err := tt.Focus("万能搜索框"); err != nil {
			t.Fatal(err)
		}
		tt.Type(kw)
		tt.Frame()
		if !tt.HasText("Base64 编解码") {
			t.Fatalf("keyword %q should surface Base64 编解码: %q", kw, tt.Texts())
		}
	}

	panel.PrepareShow()
	tt.Frame()
	if err := tt.Focus("万能搜索框"); err != nil {
		t.Fatal(err)
	}
	tt.Type("Hello ATools!")
	tt.Frame()
	if tt.HasText("Base64 解码") || tt.HasText("Base64 编码") || tt.HasText("Base64 编解码") {
		t.Fatalf("plain text must not auto-suggest Base64 encoding/decoding: %q", tt.Texts())
	}

	// 4. Typing/pasting Base64 on home shows a single 'Base64 解码' suggestion with decoded preview;
	// pressing Enter opens the tool prefilled and auto-decoded.
	panel.PrepareShow()
	tt.Frame()
	if err := tt.Focus("万能搜索框"); err != nil {
		t.Fatal(err)
	}
	tt.Type("5L2g5aW977yMQVRvb2xz")
	tt.Frame()
	if !tt.HasText("Base64 解码") || !tt.HasText("你好，ATools") {
		t.Fatalf("expected Base64 解码 suggestion with decoded preview: %q", tt.Texts())
	}
	if got := reg.SearchInput("", feature.InputPayload{Kind: feature.InputText, Text: "5L2g5aW977yMQVRvb2xz"}, "5L2g5aW977yMQVRvb2xz", []string{base64feature.FeatureID}); len(got) != 1 {
		t.Fatalf("expected single unified Base64 suggestion (no quickaction duplicate), got %+v", got)
	}

	tt.Key(0, ui.KeyEnter)
	tt.Frame()

	if !tt.HasText("Base64 输入") || !tt.HasText("解码结果") || !tt.HasText("你好，ATools") {
		t.Fatalf("expected prefilled auto-decoded view after Enter: %q", tt.Texts())
	}

	// 5. Copy shows toast and keeps output intact.
	if err := tt.Click("复制结果"); err != nil {
		t.Fatalf("click 复制结果: %v", err)
	}
	tt.Frame()
	if len(copied) != 1 || copied[0] != "你好，ATools" {
		t.Fatalf("copied = %v, want [你好，ATools]", copied)
	}
	if !tt.HasText("已复制") || !tt.HasText("你好，ATools") {
		t.Fatalf("expected toast and preserved result after copy: %q", tt.Texts())
	}

	// 6. Responsive vertical layout check inside main panel.
	for _, size := range []ui.Size{
		{Width: PanelMinWidth, Height: PanelMinHeight},
		{Width: PanelWidth, Height: PanelHeight},
		{Width: 1040, Height: 680},
	} {
		tt.Resize(size.Width, size.Height)
		tt.Frame()
		inRect, inOK := tt.Find("内容输入")
		outRect, outOK := tt.Find("结果区域")
		if !inOK || !outOK ||
			inRect.Y+inRect.H >= outRect.Y ||
			inRect.X != outRect.X || inRect.W != outRect.W ||
			outRect.Y+outRect.H > size.Height {
			t.Fatalf("panel %v vertical layout invalid: in=%+v out=%+v", size, inRect, outRect)
		}
	}

	if u := tt.Untracked(); len(u) > 0 {
		t.Errorf("tt untracked reads: %v", u)
	}
	if st := tt.StaticEffects(); len(st) > 0 {
		t.Errorf("tt static effects: %v", st)
	}
}

func TestBase64DetachedWindowRendersAndDecodes(t *testing.T) {
	var copied string
	bf := base64feature.New(func(s string) error {
		copied = s
		return nil
	})
	dv := NewDetachedView(DetachedOptions{
		Feature: bf,
		InitialInput: &feature.InputPayload{
			Kind:   feature.InputText,
			Text:   "SGVsbG8gQVRvb2xzIQ==",
			Action: "decode",
		},
	})
	tt := ui.NewTester(dv.View, DetachedWidth, DetachedHeight)
	defer tt.Close()

	if !tt.HasText("Base64 编解码") || !tt.HasText("Hello ATools!") {
		t.Fatalf("detached base64 view missing title or decoded text: %q", tt.Texts())
	}
	if err := tt.Click("复制结果"); err != nil {
		t.Fatalf("detached click 复制结果: %v", err)
	}
	tt.Frame()
	if copied != "Hello ATools!" || !tt.HasText("已复制") {
		t.Fatalf("detached copy failed: copied=%q texts=%q", copied, tt.Texts())
	}

	if u := tt.Untracked(); len(u) > 0 {
		t.Errorf("detached untracked reads: %v", u)
	}
	if st := tt.StaticEffects(); len(st) > 0 {
		t.Errorf("detached static effects: %v", st)
	}
}
