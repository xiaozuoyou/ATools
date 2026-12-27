package translatefeature

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync/atomic"
	"time"
	"unicode/utf8"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"atools/internal/async"
	"atools/internal/feature"
	"atools/internal/theme"
)

var (
	trPanelStyle = s.Of(
		s.Width(s.Fill),
		s.Height(s.Fill),
		s.Padding(theme.SpaceXL, theme.Space4XL),
		s.Gap(theme.SpaceLG),
	)
	trColumnsStyle = s.Of(
		s.Width(s.Fill),
		s.Height(0),
		s.Grow(1),
		s.Gap(theme.SpaceLG),
	)
	trCardStyle = s.Of(
		theme.CardStyle,
		s.Width(0),
		s.Grow(1),
		s.Height(s.Fill),
	)
	trTopBarStyle = s.Of(
		s.Direction(s.Horizontal),
		s.Align(s.Center),
		s.Justify(s.SpaceBetween),
		s.Gap(theme.SpaceMD),
		s.Width(s.Fill),
	)
	trTopActionsStyle = s.Of(
		s.Direction(s.Horizontal),
		s.Align(s.Center),
		s.Gap(theme.SpaceMD),
		s.NoShrink(true),
	)
	trCardActionsStyle = s.Of(
		s.Direction(s.Horizontal),
		s.Align(s.Center),
		s.Gap(theme.SpaceSM),
		s.NoShrink(true),
	)
	trCardHeaderStyle = s.Of(
		s.Height(theme.BtnHeightCompact),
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
		s.NoShrink(true),
	)
	trMetaHintStyle = s.Of(
		s.FontSize(theme.FontSizeMicro),
		s.FontFeatures("tnum"),
		s.TextColor(theme.TextMuted),
		s.SingleLine(true),
	)
	trSourceAreaStyle = s.Of(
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
	trResultBoxStyle  = s.Of(trSourceAreaStyle, s.Overflow(s.Scroll))
	trResultTextStyle = s.Of(
		s.Width(s.Fill),
		s.FontSize(theme.FontSizeBody),
		s.TextColor(theme.TextPrimary),
	)
	trResultPlaceholderStyle = s.Of(trResultTextStyle, s.TextColor(theme.TextMuted))
	trErrorBoxStyle          = s.Of(
		s.Width(s.Fill),
		s.Padding(theme.SpaceMD, theme.SpaceLG),
		s.Radius(theme.RadiusSM),
		s.Background(theme.BgDangerHover),
		s.BorderWidth(1),
		s.BorderColor(theme.BorderDangerHover),
	)
	trErrorTextStyle = s.Of(
		s.Width(s.Fill),
		s.FontSize(theme.FontSizeSub),
		s.TextColor(theme.DangerText),
	)
)

type speechSide int

const (
	speechSideNone speechSide = iota
	speechSideSource
	speechSideTarget
)

type speechPhase int

const (
	speechIdle speechPhase = iota
	speechLoading
	speechPlaying
)

// RenderView renders the interactive Google translation panel following DESIGN.md tokens.
func (f *Feature) RenderView(host feature.ViewHost) {
	c := ui.Current()

	initialText := ""
	if host.InitialInput != nil && host.InitialInput.Kind == feature.InputText {
		initialText = strings.TrimSpace(host.InitialInput.Text)
	}

	modeIdx := ui.NewSignal(int(ModeAuto))
	sourceText := ui.NewSignal(initialText)
	translatedText := ui.NewSignal("")
	detectedLang := ui.NewSignal("")
	targetLang := ui.NewSignal("")
	loading := ui.NewSignal(false)
	errMsg := ui.NewSignal("")
	copied := ui.NewSignal(false)

	speechSideSig := ui.NewSignal(speechSideNone)
	speechPhaseSig := ui.NewSignal(speechIdle)
	speechErr := ui.NewSignal("")
	var speechGen atomic.Uint64

	runner := async.NewRunner(nil)
	speechRunner := async.NewRunner(nil)
	var (
		cancelDebounce  func()
		cancelCopyTimer func()
		cancelInitTimer func()
	)

	f.setSpeechController(speechRunner, func() {
		speechGen.Add(1)
		c.Post(func() {
			if !speechRunner.Closed() {
				speechSideSig.Set(speechSideNone)
				speechPhaseSig.Set(speechIdle)
			}
		})
	})

	ui.OnCleanup(func() {
		speechGen.Add(1)
		f.clearSpeechController(speechRunner)
		speechRunner.Close()
		runner.Close()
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

	stopSpeech := func() {
		speechGen.Add(1)
		speechRunner.Cancel()
		speechSideSig.Set(speechSideNone)
		speechPhaseSig.Set(speechIdle)
		speechErr.Set("")
	}

	toggleSpeech := func(side speechSide) {
		if speechRunner.Closed() {
			return
		}
		if speechSideSig.Peek() == side && speechPhaseSig.Peek() != speechIdle {
			stopSpeech()
			return
		}

		mode := DirectionMode(modeIdx.Peek())
		var text, lang string
		switch side {
		case speechSideSource:
			text = strings.TrimSpace(sourceText.Peek())
			lang = ResolveSourceSpeechLang(mode, text, detectedLang.Peek())
		case speechSideTarget:
			text = strings.TrimSpace(translatedText.Peek())
			lang = ResolveTargetSpeechLang(mode, sourceText.Peek(), targetLang.Peek())
		}
		if text == "" {
			stopSpeech()
			return
		}

		gen := speechGen.Add(1)
		speechErr.Set("")
		speechSideSig.Set(side)
		speechPhaseSig.Set(speechLoading)

		async.Run(speechRunner, func(ctx context.Context) error {
			return f.speakText(ctx, text, lang, func() {
				c.Post(func() {
					if !speechRunner.Closed() && speechGen.Load() == gen {
						speechPhaseSig.Set(speechPlaying)
					}
				})
			})
		}, c.Post, func(err error) {
			if speechGen.Load() != gen {
				return
			}
			speechSideSig.Set(speechSideNone)
			speechPhaseSig.Set(speechIdle)
			if err != nil && !errors.Is(err, context.Canceled) {
				speechErr.Set(err.Error())
			}
		})
	}

	speechButtonText := func(side speechSide) func() string {
		return func() string {
			curSide, curPhase := speechSideSig.Get(), speechPhaseSig.Get()
			if curSide == side {
				switch curPhase {
				case speechLoading:
					return "加载中…"
				case speechPlaying:
					return "停止"
				}
			}
			return "朗读"
		}
	}

	runTranslate := func() {
		if runner.Closed() {
			return
		}
		if cancelDebounce != nil {
			cancelDebounce()
			cancelDebounce = nil
		}
		text := strings.TrimSpace(sourceText.Peek())
		if text == "" {
			runner.Cancel()
			loading.Set(false)
			translatedText.Set("")
			detectedLang.Set("")
			targetLang.Set("")
			errMsg.Set("")
			stopSpeech()
			return
		}

		mode := DirectionMode(modeIdx.Peek())
		translatedText.Set("")
		targetLang.Set("")
		if speechSideSig.Peek() == speechSideTarget {
			stopSpeech()
		}
		copied.Set(false)
		loading.Set(true)
		errMsg.Set("")

		type translateResult struct {
			resp Response
			err  error
		}
		async.Run(runner, func(ctx context.Context) translateResult {
			resp, err := f.client.Translate(ctx, text, mode)
			return translateResult{resp: resp, err: err}
		}, c.Post, func(res translateResult) {
			loading.Set(false)
			if res.err != nil {
				if errors.Is(res.err, context.Canceled) {
					return
				}
				errMsg.Set(res.err.Error())
				return
			}
			errMsg.Set("")
			translatedText.Set(res.resp.Translated)
			detectedLang.Set(res.resp.DetectedLang)
			targetLang.Set(res.resp.TargetLang)
		})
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
			if !runner.Closed() {
				copied.Set(false)
			}
		})
	}

	clearAll := func() {
		stopSpeech()
		sourceText.Set("")
		copied.Set(false)
		runTranslate()
	}

	// Watch source edits after initial mount.
	lastSource := initialText
	ui.Watch(sourceText.Get, func(next, _ string) {
		if next == lastSource {
			return
		}
		lastSource = next
		detectedLang.Set("")
		if strings.TrimSpace(next) == "" || speechSideSig.Peek() == speechSideSource {
			stopSpeech()
		}
		scheduleTranslate()
	})

	// Watch language direction switches after initial mount.
	lastMode := int(ModeAuto)
	ui.Watch(modeIdx.Get, func(next, _ int) {
		if next == lastMode {
			return
		}
		lastMode = next
		stopSpeech()
		if strings.TrimSpace(sourceText.Peek()) != "" {
			runTranslate()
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
		// Top bar: direction switch + clear & translate actions
		ui.Row().Style(trTopBarStyle).Children(func() {
			ui.Segmented(modeIdx, "自动", "英 → 中", "中 → 英").Label("翻译方向")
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

		ui.Row().Style(trColumnsStyle).Children(func() {
			ui.Column().Style(trCardStyle).Children(func() {
				ui.Row().Style(trCardHeaderStyle).Children(func() {
					ui.Text("原文").Style(trCardTitleStyle)
					ui.Row().Style(trCardActionsStyle).Children(func() {
						ui.Text(func() string {
							txt := strings.TrimSpace(sourceText.Get())
							if txt == "" {
								return "⌘ + Enter 立即翻译"
							}
							chars := fmt.Sprintf("%d 字", utf8.RuneCountInString(txt))
							if det := LangDisplayName(detectedLang.Get()); det != "" && modeIdx.Get() == int(ModeAuto) {
								return fmt.Sprintf("检测：%s · %s", det, chars)
							}
							return DirectionLabel(DirectionMode(modeIdx.Get()), txt) + " · " + chars
						}).Label("原文状态").Style(trMetaHintStyle)
						ui.Button(speechButtonText(speechSideSource)).
							Label("朗读原文").
							Disabled(func() bool { return strings.TrimSpace(sourceText.Get()) == "" }).
							Style(theme.ButtonSecondaryCompactStyle).
							OnClick(func() { toggleSpeech(speechSideSource) })
					})
				})
				ui.TextArea(sourceText).
					Placeholder("输入或粘贴原文…").
					OnSubmit(runTranslate).
					Label("原文输入").
					Style(trSourceAreaStyle)
			})

			ui.Column().Style(trCardStyle).Children(func() {
				ui.Row().Style(trCardHeaderStyle).Children(func() {
					ui.Text("译文 · Google").Label("译文标题").Style(trCardTitleStyle)
					ui.Row().Style(trCardActionsStyle).Children(func() {
						ui.Show(func() bool { return errMsg.Get() != "" }, func() {
							ui.Button("重试").
								Label("重试翻译").
								Style(theme.ButtonSecondaryCompactStyle).
								OnClick(runTranslate)
						})
						ui.Button(speechButtonText(speechSideTarget)).
							Label("朗读译文").
							Disabled(func() bool { return strings.TrimSpace(translatedText.Get()) == "" }).
							Style(theme.ButtonSecondaryCompactStyle).
							OnClick(func() { toggleSpeech(speechSideTarget) })
						ui.Button(func() string {
							if copied.Get() {
								return "已复制"
							}
							return "复制"
						}).
							Label("复制译文").
							Disabled(func() bool { return strings.TrimSpace(translatedText.Get()) == "" }).
							Style(theme.ButtonSecondaryCompactStyle).
							OnClick(copyTranslated)
					})
				})

				ui.Box().Label("译文区域").Style(trResultBoxStyle).Children(func() {
					ui.Show(func() bool { return errMsg.Get() != "" }, func() {
						ui.Box().Style(trErrorBoxStyle).Children(func() {
							ui.Text(errMsg).Label("错误提示").Style(trErrorTextStyle)
						})
					})
					ui.Show(loading, func() {
						ui.Text("正在翻译…").Label("加载状态").Style(trResultPlaceholderStyle)
					})
					ui.Show(func() bool { return translatedText.Get() != "" }, func() {
						ui.Text(translatedText).Label("译文结果").Style(trResultTextStyle).Selectable()
					})
				})
			})
		})

		ui.Show(func() bool { return speechErr.Get() != "" }, func() {
			ui.Box().Style(trErrorBoxStyle).Children(func() {
				ui.Text(speechErr).Label("朗读错误提示").Style(trErrorTextStyle)
			})
		})
	})
}
