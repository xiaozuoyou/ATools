package translatefeature

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"atools/internal/feature"
	"atools/internal/theme"
)

var (
	trPanelStyle = s.Of(
		s.Width(s.Fill),
		s.Height(s.Fill),
		s.Padding(theme.SpaceXL, theme.Space4XL),
		s.Gap(theme.SpaceLG),
		s.Overflow(s.Scroll),
	)
	trTopBarStyle = s.Of(
		s.Direction(s.Horizontal),
		s.Align(s.Center),
		s.Justify(s.SpaceBetween),
		s.Gap(theme.SpaceMD),
		s.Width(s.Fill),
	)
	trControlsGroupStyle = s.Of(
		s.Direction(s.Horizontal),
		s.Align(s.Center),
		s.Gap(theme.SpaceMD),
	)
	trTopActionsStyle = s.Of(
		s.Direction(s.Horizontal),
		s.Align(s.Center),
		s.Gap(theme.SpaceMD),
		s.NoShrink(true),
	)
	trCardHeaderStyle = s.Of(
		s.Direction(s.Horizontal),
		s.Align(s.Center),
		s.Justify(s.SpaceBetween),
		s.Gap(theme.SpaceMD),
		s.Width(s.Fill),
	)
	trCardTitleStyle = s.Of(
		s.FontSize(theme.FontSizeSub),
		s.FontWeight(s.Semibold),
		s.TextColor(theme.TextMuted),
	)
	trMetaHintStyle = s.Of(
		s.FontSize(theme.FontSizeMicro),
		s.FontFeatures("tnum"),
		s.TextColor(theme.TextMuted),
	)
	trSourceAreaStyle = s.Of(
		s.Width(s.Fill),
		s.MinHeight(78),
		s.MaxHeight(92),
		s.FontSize(theme.FontSizeControl),
		s.Background(theme.BgResultField),
		s.TextColor(theme.TextPrimary),
		s.BorderWidth(1),
		s.BorderColor(theme.BorderSubtle),
		s.Radius(theme.RadiusSM),
		s.Padding(theme.SpaceMD, theme.SpaceLG),
	)
	trResultBoxStyle = s.Of(
		s.Width(s.Fill),
		s.MinHeight(86),
		s.MaxHeight(104),
		s.Background(theme.BgResultField),
		s.BorderWidth(1),
		s.BorderColor(theme.BorderSubtle),
		s.Radius(theme.RadiusSM),
		s.Padding(theme.SpaceMD, theme.SpaceLG),
		s.Overflow(s.Scroll),
	)
	trResultTextStyle = s.Of(
		s.Width(s.Fill),
		s.FontSize(theme.FontSizeControl),
		s.TextColor(theme.TextPrimary),
	)
	trResultPlaceholderStyle = s.Of(
		s.Width(s.Fill),
		s.FontSize(theme.FontSizeControl),
		s.TextColor(theme.TextMuted),
	)
	trErrorBoxStyle = s.Of(
		s.Width(s.Fill),
		s.Padding(theme.SpaceMD, theme.SpaceLG),
		s.Radius(theme.RadiusSM),
		s.Background(theme.BgDangerHover),
		s.BorderWidth(1),
		s.BorderColor(theme.BorderDangerHover),
	)
	trErrorTextStyle = s.Of(
		s.FontSize(theme.FontSizeSub),
		s.TextColor(theme.DangerText),
	)
	trLoadingBadgeStyle = s.Of(
		s.FontSize(theme.FontSizeMicro),
		s.FontWeight(s.Medium),
		s.TextColor(theme.Accent),
	)
)

// RenderView renders the interactive multi-provider translation panel following DESIGN.md tokens.
func (f *Feature) RenderView(host feature.ViewHost) {
	c := ui.Current()

	providers := f.Providers()
	providerNames := make([]string, len(providers))
	initialProvIdx := 0
	activeID := f.ActiveProviderID()
	for i, p := range providers {
		providerNames[i] = p.Name()
		if p.ID() == activeID {
			initialProvIdx = i
		}
	}

	initialText := ""
	if host.InitialInput != nil && host.InitialInput.Kind == feature.InputText {
		initialText = strings.TrimSpace(host.InitialInput.Text)
	}

	modeIdx := ui.NewSignal(int(ModeAuto))
	providerIdx := ui.NewSignal(initialProvIdx)
	sourceText := ui.NewSignal(initialText)
	translatedText := ui.NewSignal("")
	detectedLang := ui.NewSignal("")
	loading := ui.NewSignal(false)
	errMsg := ui.NewSignal("")
	copied := ui.NewSignal(false)

	var (
		cleaned         bool
		reqID           uint64
		cancelInFlight  context.CancelFunc
		cancelDebounce  func()
		cancelCopyTimer func()
		cancelInitTimer func()
	)

	stopInFlight := func() {
		if cancelInFlight != nil {
			cancelInFlight()
			cancelInFlight = nil
		}
	}

	ui.OnCleanup(func() {
		cleaned = true
		stopInFlight()
		if cancelDebounce != nil {
			cancelDebounce()
		}
		if cancelCopyTimer != nil {
			cancelCopyTimer()
		}
		if cancelInitTimer != nil {
			cancelInitTimer()
		}
	})

	selectedProvider := func(idx int) Provider {
		if len(providers) == 0 {
			return nil
		}
		if idx < 0 || idx >= len(providers) {
			idx = 0
		}
		return providers[idx]
	}

	runTranslate := func() {
		if cleaned {
			return
		}
		if cancelDebounce != nil {
			cancelDebounce()
			cancelDebounce = nil
		}
		text := strings.TrimSpace(sourceText.Peek())
		if text == "" {
			stopInFlight()
			reqID++
			loading.Set(false)
			translatedText.Set("")
			detectedLang.Set("")
			errMsg.Set("")
			return
		}

		p := selectedProvider(providerIdx.Peek())
		if p == nil {
			errMsg.Set("未配置可用翻译源")
			return
		}

		stopInFlight()
		reqID++
		myID := reqID
		mode := DirectionMode(modeIdx.Peek())

		ctx, cancel := context.WithCancel(context.Background())
		cancelInFlight = cancel
		loading.Set(true)
		errMsg.Set("")

		go func() {
			resp, err := p.Translate(ctx, text, mode)
			cancel()
			c.Post(func() {
				if cleaned || myID != reqID {
					return
				}
				loading.Set(false)
				if err != nil {
					if errors.Is(err, context.Canceled) {
						return
					}
					errMsg.Set(err.Error())
					return
				}
				errMsg.Set("")
				translatedText.Set(resp.Translated)
				detectedLang.Set(resp.DetectedLang)
			})
		}()
	}

	scheduleTranslate := func() {
		if cancelDebounce != nil {
			cancelDebounce()
			cancelDebounce = nil
		}
		if strings.TrimSpace(sourceText.Peek()) == "" {
			runTranslate()
			return
		}
		delay := f.debounceDelay
		if delay <= 0 {
			runTranslate()
			return
		}
		cancelDebounce = c.After(delay, func() {
			cancelDebounce = nil
			runTranslate()
		})
	}

	copyTranslated := func() {
		val := strings.TrimSpace(translatedText.Peek())
		if val == "" {
			return
		}
		if f.copyText != nil {
			_ = f.copyText(val)
		}
		copied.Set(true)
		if cancelCopyTimer != nil {
			cancelCopyTimer()
		}
		cancelCopyTimer = c.After(1500*time.Millisecond, func() {
			if !cleaned {
				copied.Set(false)
			}
		})
	}

	clearAll := func() {
		sourceText.Set("")
		runTranslate()
	}

	// Watch source edits after initial mount.
	lastSource := initialText
	ui.Watch(sourceText.Get, func(next, _ string) {
		if next == lastSource {
			return
		}
		lastSource = next
		scheduleTranslate()
	})

	// Watch language direction switches after initial mount.
	lastMode := int(ModeAuto)
	ui.Watch(modeIdx.Get, func(next, _ int) {
		if next == lastMode {
			return
		}
		lastMode = next
		if strings.TrimSpace(sourceText.Peek()) != "" {
			runTranslate()
		}
	})

	// Watch translation provider switches: persist default and re-translate immediately.
	lastProvIdx := initialProvIdx
	ui.Watch(providerIdx.Get, func(next, _ int) {
		if next == lastProvIdx {
			return
		}
		lastProvIdx = next
		if p := selectedProvider(next); p != nil {
			f.SetProvider(p.ID())
		}
		if strings.TrimSpace(sourceText.Peek()) != "" {
			runTranslate()
		} else {
			errMsg.Set("")
		}
	})

	// Bridge text typed into the top launcher bar into sourceText.
	if host.Query != nil {
		ui.Watch(host.Query.Get, func(q, _ string) {
			trimmed := strings.TrimSpace(q)
			if trimmed == "" || trimmed == strings.TrimSpace(sourceText.Peek()) {
				return
			}
			sourceText.Set(trimmed)
		})
	}

	// Auto-translate immediately when entered with prefilled context text.
	if initialText != "" {
		cancelInitTimer = c.After(0, func() {
			cancelInitTimer = nil
			runTranslate()
		})
	}

	ui.Column().Style(trPanelStyle).Children(func() {
		// Top bar: direction switch + provider switch + clear & translate actions
		ui.Row().Style(trTopBarStyle).Children(func() {
			ui.Row().Style(trControlsGroupStyle).Children(func() {
				ui.Segmented(modeIdx, "自动", "英 → 中", "中 → 英").Label("翻译方向")
				if len(providerNames) > 1 {
					ui.Segmented(providerIdx, providerNames...).Label("翻译源")
				}
			})
			ui.Row().Style(trTopActionsStyle).Children(func() {
				ui.Button("清空").
					Label("清空原文").
					Disabled(func() bool { return strings.TrimSpace(sourceText.Get()) == "" }).
					Style(theme.ButtonSecondaryCompactStyle).
					OnClick(clearAll)
				ui.PrimaryButton(func() string {
					if loading.Get() {
						return "翻译中…"
					}
					return "翻译"
				}).
					Label("立即翻译").
					Disabled(func() bool { return loading.Get() || strings.TrimSpace(sourceText.Get()) == "" }).
					Style(theme.ButtonPrimaryCompactStyle).
					OnClick(runTranslate)
			})
		})

		// Source text card
		ui.Column().Style(theme.CardStyle).Children(func() {
			ui.Row().Style(trCardHeaderStyle).Children(func() {
				ui.Text("原文").Style(trCardTitleStyle)
				ui.Text(func() string {
					txt := strings.TrimSpace(sourceText.Get())
					if txt == "" {
						return ""
					}
					chars := fmt.Sprintf("%d 字", utf8.RuneCountInString(txt))
					if det := LangDisplayName(detectedLang.Get()); det != "" && modeIdx.Get() == int(ModeAuto) {
						return fmt.Sprintf("检测：%s · %s", det, chars)
					}
					return DirectionLabel(DirectionMode(modeIdx.Get()), txt) + " · " + chars
				}).Label("原文状态").Style(trMetaHintStyle)
			})
			ui.TextArea(sourceText).
				Placeholder("输入或粘贴要翻译的文本（Cmd+Enter 立即翻译）…").
				OnSubmit(runTranslate).
				Label("原文输入").
				Style(trSourceAreaStyle)
		})

		// Result card
		ui.Column().Style(theme.CardStyle).Children(func() {
			ui.Row().Style(trCardHeaderStyle).Children(func() {
				ui.Row().Style(trTopActionsStyle).Children(func() {
					ui.Text(func() string {
						if p := selectedProvider(providerIdx.Get()); p != nil {
							return "译文 · " + p.Name()
						}
						return "译文"
					}).Label("译文标题").Style(trCardTitleStyle)
					ui.Show(loading, func() {
						ui.Text("正在翻译…").Label("加载状态").Style(trLoadingBadgeStyle)
					})
				})
				ui.Row().Style(trTopActionsStyle).Children(func() {
					ui.Show(func() bool { return errMsg.Get() != "" }, func() {
						ui.Button("重试").
							Label("重试翻译").
							Style(theme.ButtonSecondaryCompactStyle).
							OnClick(runTranslate)
					})
					ui.PrimaryButton(func() string {
						if copied.Get() {
							return "已复制"
						}
						return "复制"
					}).
						Label("复制译文").
						Disabled(func() bool { return strings.TrimSpace(translatedText.Get()) == "" }).
						Style(theme.ButtonPrimaryCompactStyle).
						OnClick(copyTranslated)
				})
			})

			ui.Show(func() bool { return errMsg.Get() != "" }, func() {
				ui.Box().Style(trErrorBoxStyle).Children(func() {
					ui.Text(errMsg).Label("错误提示").Style(trErrorTextStyle)
				})
			})

			ui.Box().Style(trResultBoxStyle).Children(func() {
				ui.Show(func() bool { return strings.TrimSpace(translatedText.Get()) != "" }, func() {
					ui.Text(translatedText).
						Label("译文结果").
						Style(trResultTextStyle).
						Selectable()
				}, func() {
					ui.Text(func() string {
						if loading.Get() {
							return "正在翻译…"
						}
						return "译文将显示在这里"
					}).Style(trResultPlaceholderStyle)
				})
			})
		})
	})
}
