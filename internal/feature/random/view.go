package randomfeature

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"atools/internal/feature"
)

var _ feature.CustomViewFeature = (*Feature)(nil)

var (
	randCardBg     = s.LightDark(s.Hex("#F7F8FA"), s.Hex("#23262D"))
	randCardBorder = s.LightDark(s.Hex("#E5E8EE"), s.Hex("#343844"))

	panelStyle = s.Of(
		s.Width(s.Fill),
		s.Height(s.Fill),
		s.Padding(14, 18),
		s.Gap(10),
		s.Overflow(s.Scroll),
	)
	modeRowStyle = s.Of(
		s.Direction(s.Horizontal),
		s.Align(s.Center),
		s.Justify(s.Center),
		s.Width(s.Fill),
	)
	resultCardStyle = s.Of(
		s.Width(s.Fill),
		s.MinHeight(82),
		s.Padding(12, 16),
		s.Gap(8),
		s.Align(s.Center),
		s.Justify(s.Center),
		s.Radius(10),
		s.Background(randCardBg),
		s.BorderWidth(1),
		s.BorderColor(randCardBorder),
	)
	resultTextLarge = s.Of(
		s.FontSize(22),
		s.FontWeight(s.Semibold),
		s.FontFeatures("tnum"),
		s.TextColor(s.Palette.Text),
		s.TextAlign(s.Center),
		s.MaxLines(2),
		s.Width(s.Fill),
	)
	resultTextCompact = s.Of(
		s.FontSize(16),
		s.FontWeight(s.Semibold),
		s.FontFeatures("tnum"),
		s.TextColor(s.Palette.Text),
		s.TextAlign(s.Center),
		s.MaxLines(2),
		s.Width(s.Fill),
	)
	strengthRowStyle = s.Of(
		s.Direction(s.Horizontal),
		s.Align(s.Center),
		s.Gap(6),
	)
	strengthBarStyle = s.Of(
		s.Width(28),
		s.Height(4),
		s.Radius(2),
	)
	strengthTextStyle = s.Of(s.FontSize(11), s.FontWeight(s.Semibold))
	strengthBitsStyle = s.Of(s.FontSize(11), s.TextColor(s.Palette.TextMuted))

	formCardStyle = s.Of(
		s.Width(s.Fill),
		s.Padding(12, 14),
		s.Gap(10),
		s.Radius(10),
		s.Background(randCardBg),
		s.BorderWidth(1),
		s.BorderColor(randCardBorder),
	)
	formRowStyle = s.Of(
		s.Direction(s.Horizontal),
		s.Align(s.Center),
		s.Gap(10),
		s.Width(s.Fill),
	)
	checkRowStyle = s.Of(
		s.Direction(s.Horizontal),
		s.Wrap(true),
		s.Align(s.Center),
		s.Gap(14),
		s.Width(s.Fill),
	)
	fieldLabelStyle = s.Of(s.FontSize(12), s.TextColor(s.Palette.TextMuted), s.NoShrink(true))
	numInputStyle   = s.Of(s.Width(64), s.FontFeatures("tnum"))
	rangeInputStyle = s.Of(s.Width(104), s.FontFeatures("tnum"))
	sliderGrowStyle = s.Of(s.Grow(1))
	presetBtnStyle  = s.Of(s.Height(26), s.Padding(0, 10), s.Radius(6), s.FontSize(12))

	actionRowStyle = s.Of(
		s.Direction(s.Horizontal),
		s.Align(s.Center),
		s.Justify(s.Center),
		s.Gap(10),
		s.Width(s.Fill),
	)
	actionBtnStyle = s.Of(s.Height(30), s.MinWidth(112), s.Padding(0, 16), s.Radius(7), s.FontSize(13))
)

// RenderView renders the interactive password / random number / UUID / Hex panel.
func (f *Feature) RenderView(host feature.ViewHost) {
	c := ui.Current()
	defaults := DefaultPasswordOptions()

	mode := ui.NewSignal(0) // 0=随机密码, 1=随机整数, 2=UUID, 3=Hex

	// Password mode signals
	pwdLen := ui.NewSignal(float64(defaults.Length))
	pwdLenText := ui.NewSignal(strconv.Itoa(defaults.Length))
	useLower := ui.NewSignal(defaults.Lower)
	useUpper := ui.NewSignal(defaults.Upper)
	useDigits := ui.NewSignal(defaults.Digits)
	useSymbols := ui.NewSignal(defaults.Symbols)
	excludeSimilar := ui.NewSignal(defaults.ExcludeSimilar)

	// Integer mode signals
	minText := ui.NewSignal("1")
	maxText := ui.NewSignal("100")
	intCountIdx := ui.NewSignal(0) // 0->1, 1->5, 2->10

	// UUID mode signals
	uuidUpper := ui.NewSignal(false)
	uuidNoDash := ui.NewSignal(false)

	// Hex mode signals
	hexLen := ui.NewSignal(32.0)
	hexUpper := ui.NewSignal(false)

	result := ui.NewSignal(GeneratePassword(defaults))
	copied := ui.NewSignal(false)
	var cancelCopyTimer func()
	ui.OnCleanup(func() {
		if cancelCopyTimer != nil {
			cancelCopyTimer()
		}
	})

	currentPwdOpts := func() PasswordOptions {
		n := int(math.Round(pwdLen.Peek()))
		return PasswordOptions{
			Length:         max(6, min(n, 64)),
			Lower:          useLower.Peek(),
			Upper:          useUpper.Peek(),
			Digits:         useDigits.Peek(),
			Symbols:        useSymbols.Peek(),
			ExcludeSimilar: excludeSimilar.Peek(),
		}
	}

	regenerate := func() {
		switch mode.Peek() {
		case 0:
			result.Set(GeneratePassword(currentPwdOpts()))
		case 1:
			lo, err1 := strconv.ParseInt(strings.TrimSpace(minText.Peek()), 10, 64)
			hi, err2 := strconv.ParseInt(strings.TrimSpace(maxText.Peek()), 10, 64)
			if err1 != nil || err2 != nil {
				result.Set("请输入有效整数范围")
				return
			}
			counts := []int{1, 5, 10}
			cnt := counts[max(0, min(intCountIdx.Peek(), len(counts)-1))]
			result.Set(GenerateIntList(lo, hi, cnt))
		case 2:
			result.Set(GenerateUUID(uuidUpper.Peek(), uuidNoDash.Peek()))
		case 3:
			result.Set(GenerateHex(int(math.Round(hexLen.Peek())), hexUpper.Peek()))
		}
	}

	copyCurrent := func() {
		val := result.Peek()
		if val == "" || val == "请输入有效整数范围" {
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
			copied.Set(false)
		})
	}

	// Ensure at least one character class stays enabled.
	guardCharSet := func(changed *ui.Signal[bool]) {
		if !useLower.Peek() && !useUpper.Peek() && !useDigits.Peek() && !useSymbols.Peek() {
			changed.Set(true)
		}
		regenerate()
	}

	// Sync slider -> length text input.
	ui.Watch(pwdLen.Get, func(v, _ float64) {
		n := max(6, min(int(math.Round(v)), 64))
		txt := strconv.Itoa(n)
		if pwdLenText.Peek() != txt {
			pwdLenText.Set(txt)
		}
		if mode.Peek() == 0 {
			regenerate()
		}
	})

	// Sync length text input -> slider when valid.
	ui.Watch(pwdLenText.Get, func(txt, _ string) {
		parsed, err := strconv.Atoi(strings.TrimSpace(txt))
		if err != nil {
			return
		}
		clamped := max(6, min(parsed, 64))
		if int(math.Round(pwdLen.Peek())) != clamped {
			pwdLen.Set(float64(clamped))
		}
	})

	// Regenerate when mode or other mode options change.
	ui.Watch(mode.Get, func(_, _ int) { regenerate() })
	ui.Watch(intCountIdx.Get, func(_, _ int) {
		if mode.Peek() == 1 {
			regenerate()
		}
	})
	ui.Watch(minText.Get, func(_, _ string) {
		if mode.Peek() == 1 {
			regenerate()
		}
	})
	ui.Watch(maxText.Get, func(_, _ string) {
		if mode.Peek() == 1 {
			regenerate()
		}
	})
	ui.Watch(hexLen.Get, func(v, _ float64) {
		even := max(8, min(int(math.Round(v/2))*2, 64))
		if int(math.Round(v)) != even {
			hexLen.Set(float64(even))
			return
		}
		if mode.Peek() == 3 {
			regenerate()
		}
	})

	// Allow quick commands typed in the top launcher bar (e.g. "1-100", "uuid", "pwd 24", "hex 16").
	if host.Query != nil {
		ui.Watch(host.Query.Get, func(q, _ string) {
			trimmed := strings.TrimSpace(q)
			if trimmed == "" {
				return
			}
			fields := strings.Fields(strings.ToLower(trimmed))
			switch fields[0] {
			case "uuid":
				mode.Set(2)
				regenerate()
			case "pwd", "password", "密码":
				if len(fields) > 1 {
					if n, err := strconv.Atoi(fields[1]); err == nil && n >= 6 && n <= 64 {
						pwdLen.Set(float64(n))
					}
				}
				mode.Set(0)
				regenerate()
			case "hex":
				if len(fields) > 1 {
					if n, err := strconv.Atoi(fields[1]); err == nil && n >= 8 && n <= 64 {
						hexLen.Set(float64(n))
					}
				}
				mode.Set(3)
				regenerate()
			default:
				if lo, hi, ok := parseRange(trimmed); ok {
					minText.Set(strconv.FormatInt(lo, 10))
					maxText.Set(strconv.FormatInt(hi, 10))
					mode.Set(1)
					regenerate()
				}
			}
		})
	}

	ui.Shortcut(ui.Cmd, ui.KeyR, regenerate)
	ui.Shortcut(ui.Cmd, ui.KeyEnter, copyCurrent)

	strength := ui.NewMemo(func() StrengthInfo {
		return EvaluateStrength(PasswordOptions{
			Length:         max(6, min(int(math.Round(pwdLen.Get())), 64)),
			Lower:          useLower.Get(),
			Upper:          useUpper.Get(),
			Digits:         useDigits.Get(),
			Symbols:        useSymbols.Get(),
			ExcludeSimilar: excludeSimilar.Get(),
		})
	})

	ui.Column().Style(panelStyle).Children(func() {
		ui.Row().Style(modeRowStyle).Children(func() {
			ui.Segmented(mode, "随机密码", "随机整数", "UUID", "Hex").Label("生成模式")
		})

		ui.Column().Style(resultCardStyle).Children(func() {
			ui.Text(result).
				Label("当前生成结果").
				Style(s.Dynamic(func() s.Attr {
					if len(result.Get()) > 28 {
						return resultTextCompact
					}
					return resultTextLarge
				}))

			ui.Show(func() bool { return mode.Get() == 0 }, func() {
				ui.Row().Style(strengthRowStyle).Children(func() {
					for i := 1; i <= 4; i++ {
						barIdx := i
						ui.Box().Style(strengthBarStyle, s.Dynamic(func() s.Attr {
							info := strength.Get()
							if barIdx > info.Level {
								return s.Background(s.Palette.Border)
							}
							return s.Background(strengthColor(info.Level))
						}))
					}
					ui.Text(func() string {
						return "强度：" + strength.Get().Label
					}).Style(strengthTextStyle, s.Dynamic(func() s.Attr {
						return s.TextColor(strengthColor(strength.Get().Level))
					}))
					ui.Text(func() string {
						return fmt.Sprintf("(%d bits)", strength.Get().Bits)
					}).Style(strengthBitsStyle)
				})
			})
		})

		ui.Column().Style(formCardStyle).Children(func() {
			ui.DynamicOn(mode.Get, func(m int) {
				switch m {
				case 0:
					ui.Row().Style(formRowStyle).Children(func() {
						ui.Text("长度").Style(fieldLabelStyle)
						ui.Slider(pwdLen, 6, 64).Label("密码长度").Style(sliderGrowStyle)
						ui.TextInput(pwdLenText).Label("密码长度输入").Style(numInputStyle)
					})
					ui.Row().Style(checkRowStyle).Children(func() {
						ui.Checkbox(useLower, "小写 abc").OnChange(func() { guardCharSet(useLower) })
						ui.Checkbox(useUpper, "大写 ABC").OnChange(func() { guardCharSet(useUpper) })
						ui.Checkbox(useDigits, "数字 123").OnChange(func() { guardCharSet(useDigits) })
						ui.Checkbox(useSymbols, "符号 !@#").OnChange(func() { guardCharSet(useSymbols) })
					})
					ui.Row().Style(checkRowStyle).Children(func() {
						ui.Checkbox(excludeSimilar, "排除相似字符 (0O1lI)").OnChange(regenerate)
					})

				case 1:
					ui.Row().Style(formRowStyle).Children(func() {
						ui.Text("范围").Style(fieldLabelStyle)
						ui.TextInput(minText).Label("最小值").Style(rangeInputStyle)
						ui.Text("~").Style(fieldLabelStyle)
						ui.TextInput(maxText).Label("最大值").Style(rangeInputStyle)
						ui.Button("1-100").Style(presetBtnStyle).OnClick(func() {
							minText.Set("1")
							maxText.Set("100")
							regenerate()
						})
						ui.Button("6位码").Style(presetBtnStyle).OnClick(func() {
							minText.Set("100000")
							maxText.Set("999999")
							regenerate()
						})
					})
					ui.Row().Style(formRowStyle).Children(func() {
						ui.Text("个数").Style(fieldLabelStyle)
						ui.Segmented(intCountIdx, "1 个", "5 个", "10 个").Label("生成个数")
					})

				case 2:
					ui.Row().Style(checkRowStyle).Children(func() {
						ui.Checkbox(uuidUpper, "大写字母").OnChange(regenerate)
						ui.Checkbox(uuidNoDash, "去掉连字符").OnChange(regenerate)
					})

				case 3:
					ui.Row().Style(formRowStyle).Children(func() {
						ui.Text("长度").Style(fieldLabelStyle)
						ui.Slider(hexLen, 8, 64).Label("Hex 长度").Style(sliderGrowStyle)
						ui.Text(func() string {
							return fmt.Sprintf("%d 位", int(math.Round(hexLen.Get())))
						}).Style(fieldLabelStyle)
					})
					ui.Row().Style(checkRowStyle).Children(func() {
						ui.Checkbox(hexUpper, "大写字母").OnChange(regenerate)
					})
				}
			})
		})

		ui.Row().Style(actionRowStyle).Children(func() {
			ui.Button("重新生成").Label("重新生成").Style(actionBtnStyle).OnClick(regenerate)
			ui.PrimaryButton(func() string {
				if copied.Get() {
					return "已复制"
				}
				return "复制"
			}).Label("复制结果").Style(actionBtnStyle).OnClick(copyCurrent)
		})
	})
}

func strengthColor(level int) s.Color {
	switch level {
	case 1:
		return s.Palette.Danger
	case 2:
		return s.Palette.Warning
	case 3:
		return s.Palette.Success
	default:
		return s.Palette.Accent
	}
}
