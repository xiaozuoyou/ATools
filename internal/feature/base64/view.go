package base64feature

import (
	"fmt"
	"strings"
	"unicode/utf8"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"atools/internal/feature"
	"atools/internal/theme"
	"atools/internal/toast"
)

var (
	b64PanelStyle = s.Of(
		s.Width(s.Fill),
		s.Height(s.Fill),
		s.Padding(theme.SpaceXL, theme.Space4XL),
		s.Gap(theme.SpaceLG),
	)
	b64TopBarStyle = s.Of(
		s.Direction(s.Horizontal),
		s.Align(s.Center),
		s.Justify(s.SpaceBetween),
		s.Gap(theme.SpaceMD),
		s.Width(s.Fill),
		s.NoShrink(true),
	)
	b64TopActionsStyle = s.Of(
		s.Direction(s.Horizontal),
		s.Align(s.Center),
		s.Gap(theme.SpaceSM),
		s.NoShrink(true),
	)
	b64StackStyle = s.Of(
		s.Width(s.Fill),
		s.Height(0),
		s.Grow(1),
		s.Gap(theme.SpaceLG),
	)
	b64CardStyle = s.Of(
		theme.CardStyle,
		s.Width(s.Fill),
		s.Height(0),
		s.Grow(1),
	)
	b64CardHeaderStyle = s.Of(
		s.Height(theme.BtnHeightCompact),
		s.Direction(s.Horizontal),
		s.Align(s.Center),
		s.Justify(s.SpaceBetween),
		s.Gap(theme.SpaceMD),
		s.Width(s.Fill),
		s.NoShrink(true),
	)
	b64CardTitleStyle = s.Of(
		s.FontSize(theme.FontSizeSub),
		s.FontWeight(s.Semibold),
		s.TextColor(theme.TextMuted),
		s.NoShrink(true),
	)
	b64CardActionsStyle = s.Of(
		s.Direction(s.Horizontal),
		s.Align(s.Center),
		s.Gap(theme.SpaceSM),
		s.NoShrink(true),
	)
	b64MetaHintStyle = s.Of(
		s.FontSize(theme.FontSizeMicro),
		s.FontFeatures("tnum"),
		s.TextColor(theme.TextMuted),
		s.SingleLine(true),
	)
	b64InputAreaStyle = s.Of(
		s.Width(s.Fill),
		s.Height(0),
		s.Grow(1),
		s.FontSize(theme.FontSizeBody),
		s.Background(theme.BgResultField),
		s.TextColor(theme.TextPrimary),
		s.BorderWidth(1),
		s.BorderColor(theme.BorderSubtle),
		s.Radius(theme.RadiusSM),
		s.Padding(theme.SpaceMD, theme.SpaceLG),
	)
	b64ResultBoxStyle  = s.Of(b64InputAreaStyle, s.Overflow(s.Scroll))
	b64ResultTextStyle = s.Of(
		s.Width(s.Fill),
		s.FontSize(theme.FontSizeBody),
		s.TextColor(theme.TextPrimary),
	)
	b64PlaceholderStyle = s.Of(b64ResultTextStyle, s.TextColor(theme.TextMuted))
	b64ErrorBoxStyle    = s.Of(
		s.Width(s.Fill),
		s.Padding(theme.SpaceMD, theme.SpaceLG),
		s.Radius(theme.RadiusSM),
		s.Background(theme.BgDangerHover),
		s.BorderWidth(1),
		s.BorderColor(theme.BorderDangerHover),
	)
	b64ErrorTextStyle = s.Of(
		s.Width(s.Fill),
		s.FontSize(theme.FontSizeSub),
		s.TextColor(theme.DangerText),
	)
)

func computeResult(mode Mode, input string) (output, errMsg string) {
	switch mode {
	case ModeEncode:
		return Encode(input), ""
	default:
		out, err := Decode(input)
		if err != nil {
			return "", err.Error()
		}
		return out, ""
	}
}

func formatLengthHint(text string) string {
	if text == "" {
		return ""
	}
	runes := utf8.RuneCountInString(text)
	bytes := len(text)
	if runes == bytes {
		return fmt.Sprintf("%d 字符", runes)
	}
	return fmt.Sprintf("%d 字 · %d B", runes, bytes)
}

// RenderView renders the vertical Base64 decode/encode workspace following DESIGN.md tokens.
func (f *Feature) RenderView(host feature.ViewHost) {
	c := ui.Current()

	initialMode := ModeDecode
	initialText := ""
	if host.InitialInput != nil && host.InitialInput.Kind == feature.InputText {
		initialText = host.InitialInput.Text
		if host.InitialInput.Action == "encode" {
			initialMode = ModeEncode
		}
	}

	initOut, initErr := computeResult(initialMode, initialText)

	modeIdx := ui.NewSignal(int(initialMode))
	inputText := ui.NewSignal(initialText)
	outputText := ui.NewSignal(initOut)
	errMsg := ui.NewSignal(initErr)

	recompute := func(mode Mode, raw string) {
		out, errText := computeResult(mode, raw)
		outputText.Set(out)
		errMsg.Set(errText)
	}

	lastInput := initialText
	ui.Watch(inputText.Get, func(next, _ string) {
		if next == lastInput {
			return
		}
		lastInput = next
		recompute(Mode(modeIdx.Peek()), next)
	})

	lastMode := int(initialMode)
	ui.Watch(modeIdx.Get, func(next, _ int) {
		if next == lastMode {
			return
		}
		lastMode = next
		recompute(Mode(next), inputText.Peek())
	})

	pasteInput := func() {
		pasted := c.Clipboard().Text()
		if pasted == "" {
			toast.Error(c, "剪贴板为空")
			return
		}
		inputText.Set(pasted)
	}

	clearInput := func() {
		inputText.Set("")
	}

	copyOutput := func() {
		val := outputText.Peek()
		if val == "" {
			return
		}
		if f.copyText != nil {
			if err := f.copyText(val); err != nil {
				toast.Error(c, "复制失败")
				return
			}
		}
		toast.Show(c, "已复制")
	}

	ui.Column().Style(b64PanelStyle).Children(func() {
		// Top bar: Decode / Encode switch + Paste & Clear actions.
		ui.Row().Style(b64TopBarStyle).Children(func() {
			ui.Segmented(modeIdx, "解码", "编码").Label("编解码模式")
			ui.Row().Style(b64TopActionsStyle).Children(func() {
				ui.Button("粘贴").
					Label("粘贴输入").
					Style(theme.ButtonSecondaryCompactStyle).
					OnClick(pasteInput)
				ui.Button("清空").
					Label("清空输入").
					Disabled(func() bool { return inputText.Get() == "" }).
					Style(theme.ButtonSecondaryCompactStyle).
					OnClick(clearInput)
			})
		})

		// Vertical stack: input card on top, result card below.
		ui.Column().Style(b64StackStyle).Children(func() {
			// Top card: Input area.
			ui.Column().Style(b64CardStyle).Children(func() {
				ui.Row().Style(b64CardHeaderStyle).Children(func() {
					ui.Text(func() string {
						if Mode(modeIdx.Get()) == ModeEncode {
							return "原文输入"
						}
						return "Base64 输入"
					}).Label("输入标题").Style(b64CardTitleStyle)
					ui.Text(func() string {
						raw := inputText.Get()
						if Mode(modeIdx.Get()) == ModeDecode {
							return formatLengthHint(strings.TrimSpace(raw))
						}
						return formatLengthHint(raw)
					}).Label("输入统计").Style(b64MetaHintStyle)
				})

				ui.TextArea(inputText).
					Placeholder(func() string {
						if Mode(modeIdx.Get()) == ModeEncode {
							return "输入或粘贴需要编码的原文…"
						}
						return "输入或粘贴 Base64 编码（兼容标准 / URL-safe / 无填充）…"
					}).
					Label("内容输入").
					Style(b64InputAreaStyle).
					AutoFocus()
			})

			// Bottom card: Result area.
			ui.Column().Style(b64CardStyle).Children(func() {
				ui.Row().Style(b64CardHeaderStyle).Children(func() {
					ui.Text(func() string {
						if Mode(modeIdx.Get()) == ModeEncode {
							return "Base64 结果"
						}
						return "解码结果"
					}).Label("结果标题").Style(b64CardTitleStyle)
					ui.Row().Style(b64CardActionsStyle).Children(func() {
						ui.Text(func() string {
							return formatLengthHint(outputText.Get())
						}).Label("结果统计").Style(b64MetaHintStyle)
						ui.PrimaryButton("复制").
							Label("复制结果").
							Disabled(func() bool { return outputText.Get() == "" }).
							Style(theme.ButtonPrimaryCompactStyle).
							OnClick(copyOutput)
					})
				})

				ui.Box().Label("结果区域").Style(b64ResultBoxStyle).Children(func() {
					ui.Show(func() bool { return errMsg.Get() != "" }, func() {
						ui.Box().Style(b64ErrorBoxStyle).Children(func() {
							ui.Text(errMsg).Label("错误提示").Style(b64ErrorTextStyle)
						})
					})
					ui.Show(func() bool { return errMsg.Get() == "" && outputText.Get() != "" }, func() {
						ui.Text(outputText).Label("输出结果").Style(b64ResultTextStyle).Selectable()
					})
					ui.Show(func() bool { return errMsg.Get() == "" && outputText.Get() == "" }, func() {
						ui.Text(func() string {
							if Mode(modeIdx.Get()) == ModeEncode {
								return "输入原文后自动生成标准 Base64 编码"
							}
							return "输入 Base64 编码后自动解码为可读文本"
						}).Label("结果占位").Style(b64PlaceholderStyle)
					})
				})
			})
		})
	})
}
