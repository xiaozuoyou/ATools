package settingsfeature

import (
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"atools/internal/config"
	"atools/internal/feature"
	"atools/internal/theme"
)

var (
	stPanelStyle = s.Of(
		s.Width(s.Fill),
		s.Height(s.Fill),
		s.Padding(theme.SpaceXL, theme.Space4XL),
		s.Gap(theme.SpaceLG),
		s.Overflow(s.Scroll),
	)
	stCardHeaderStyle = s.Of(
		s.Direction(s.Horizontal),
		s.Align(s.Center),
		s.Justify(s.SpaceBetween),
		s.Gap(theme.SpaceMD),
		s.Width(s.Fill),
	)
	stTitleGroupStyle = s.Of(
		s.Direction(s.Horizontal),
		s.Align(s.Center),
		s.Gap(theme.SpaceMD),
	)
	stCardTitleStyle = s.Of(
		s.FontSize(theme.FontSizeBody),
		s.FontWeight(s.Semibold),
		s.TextColor(theme.TextPrimary),
	)
	stActiveBadgeStyle = s.Of(
		s.Padding(theme.SpaceXS/2, theme.SpaceMD),
		s.Radius(theme.RadiusSM),
		s.Background(theme.BgSurfaceSubtle),
		s.BorderWidth(1),
		s.BorderColor(theme.BorderSubtle),
		s.NoShrink(true),
	)
	stActiveBadgeTextStyle = s.Of(
		s.FontSize(theme.FontSizeMicro),
		s.FontWeight(s.Medium),
		s.TextColor(theme.TextSecondary),
	)
	stRowStyle = s.Of(
		s.Direction(s.Horizontal),
		s.Align(s.Center),
		s.Gap(theme.SpaceMD),
		s.Width(s.Fill),
	)
	stSpaceBetweenRow = s.Of(
		s.Direction(s.Horizontal),
		s.Align(s.Center),
		s.Justify(s.SpaceBetween),
		s.Gap(theme.SpaceMD),
		s.Width(s.Fill),
	)
	stLabelStyle = s.Of(
		s.FontSize(theme.FontSizeSub),
		s.TextColor(theme.TextMuted),
		s.NoShrink(true),
	)
	stFieldTitleStyle = s.Of(
		s.FontSize(theme.FontSizeControl),
		s.FontWeight(s.Medium),
		s.TextColor(theme.TextPrimary),
	)
	stVersionValueStyle = s.Of(
		s.FontSize(theme.FontSizeControl),
		s.FontWeight(s.Medium),
		s.FontFeatures("tnum"),
		s.TextColor(theme.TextSecondary),
	)
	stInputGrowStyle = s.Of(
		s.Grow(1),
		s.MinWidth(0),
		s.FontSize(theme.FontSizeControl),
		s.FontFeatures("tnum"),
	)
	stRecorderStyle = s.Of(
		s.Width(176),
		s.FontSize(theme.FontSizeControl),
	)
	stFeedbackOKStyle = s.Of(
		s.FontSize(theme.FontSizeMicro),
		s.TextColor(theme.SuccessText),
	)
	stFeedbackErrStyle = s.Of(
		s.FontSize(theme.FontSizeMicro),
		s.TextColor(theme.DangerText),
	)
)

var doubleTapModes = []string{
	config.TriggerDoubleCtrl,
	config.TriggerDoubleOption,
	config.TriggerDoubleShift,
	config.TriggerDoubleCmd,
}

func doubleTapIndexOf(mode string) int {
	for i, m := range doubleTapModes {
		if m == mode {
			return i
		}
	}
	return 0
}

func proxyModeIndexOf(mode string) int {
	switch mode {
	case config.ProxyModeManual:
		return 1
	case config.ProxyModeDirect:
		return 2
	default:
		return 0
	}
}

func proxyModeFromIndex(idx int) string {
	switch idx {
	case 1:
		return config.ProxyModeManual
	case 2:
		return config.ProxyModeDirect
	default:
		return config.ProxyModeSystem
	}
}

func appearanceIndexOf(mode string) int {
	switch mode {
	case config.AppearanceLight:
		return 1
	case config.AppearanceDark:
		return 2
	default:
		return 0
	}
}

func appearanceModeFromIndex(idx int) string {
	switch idx {
	case 1:
		return config.AppearanceLight
	case 2:
		return config.AppearanceDark
	default:
		return config.AppearanceAuto
	}
}

func appearanceLabel(mode string) string {
	switch mode {
	case config.AppearanceLight:
		return "浅色"
	case config.AppearanceDark:
		return "深色"
	default:
		return "自动"
	}
}

// RenderView renders the native Settings page following DESIGN.md tokens.
func (f *Feature) RenderView(_ feature.ViewHost) {
	initState := f.currentState()

	initKind := 0
	if initState.TriggerMode == config.TriggerShortcut {
		initKind = 1
	}
	initModIdx := doubleTapIndexOf(initState.TriggerMode)
	initShortcut, _ := ui.ParseKeyShortcut(initState.TriggerShortcut)

	triggerKindIdx := ui.NewSignal(initKind) // 0=双击修饰键, 1=组合快捷键
	doubleModIdx := ui.NewSignal(initModIdx) // 0=Ctrl, 1=Option, 2=Shift, 3=Cmd
	shortcutSig := ui.NewSignal(initShortcut)
	activeTriggerLabel := ui.NewSignal(config.TriggerDisplayLabel(initState.TriggerMode, initState.TriggerShortcut))
	triggerFeedback := ui.NewSignal("")
	triggerIsErr := ui.NewSignal(false)

	proxyModeIdx := ui.NewSignal(proxyModeIndexOf(initState.ProxyMode))
	proxyAddrSig := ui.NewSignal(initState.ProxyAddr)
	proxyFeedback := ui.NewSignal("")
	proxyIsErr := ui.NewSignal(false)

	openAtLoginSig := ui.NewSignal(initState.OpenAtLogin)
	loginFeedback := ui.NewSignal("")
	loginIsErr := ui.NewSignal(false)

	appearanceIdx := ui.NewSignal(appearanceIndexOf(initState.Appearance))
	appearanceFeedback := ui.NewSignal("")
	appearanceIsErr := ui.NewSignal(false)

	versionText := initState.Version

	syncTriggerFromState := func() {
		st := f.currentState()
		activeTriggerLabel.Set(config.TriggerDisplayLabel(st.TriggerMode, st.TriggerShortcut))
		if ks, err := ui.ParseKeyShortcut(st.TriggerShortcut); err == nil && !ks.IsZero() {
			shortcutSig.Set(ks)
		} else {
			shortcutSig.Set(ui.KeyShortcut{})
		}
	}

	commitTrigger := func(mode, shortcut string) {
		if err := f.applyTrigger(mode, shortcut); err != nil {
			triggerIsErr.Set(true)
			triggerFeedback.Set(err.Error())
			syncTriggerFromState()
			return
		}
		label := config.TriggerDisplayLabel(mode, shortcut)
		activeTriggerLabel.Set(label)
		triggerIsErr.Set(false)
		triggerFeedback.Set("已生效：" + label)
	}

	var lastKindIdx, lastModIdx int

	restoreDefaultTrigger := func() {
		lastKindIdx = 0
		lastModIdx = 0
		triggerKindIdx.Set(0)
		doubleModIdx.Set(0)
		commitTrigger(config.TriggerDoubleCtrl, "")
	}

	applyPresetShortcut := func(acc string) {
		ks, err := ui.ParseKeyShortcut(acc)
		if err != nil || ks.IsZero() {
			triggerIsErr.Set(true)
			triggerFeedback.Set("无效的快捷键格式：" + acc)
			return
		}
		lastKindIdx = 1
		shortcutSig.Set(ks)
		triggerKindIdx.Set(1)
		commitTrigger(config.TriggerShortcut, ks.Accelerator())
	}

	saveManualProxy := func() {
		normalized, err := f.applyProxy(config.ProxyModeManual, proxyAddrSig.Peek())
		if err != nil {
			proxyIsErr.Set(true)
			proxyFeedback.Set(err.Error())
			return
		}
		proxyAddrSig.Set(normalized)
		proxyIsErr.Set(false)
		proxyFeedback.Set("已启用手动代理：" + normalized)
	}

	// Ensure shortcut recording pause is always cleared if the Settings view unmounts mid-recording.
	if f.opts.SetRecordingShortcut != nil {
		ui.OnCleanup(func() {
			f.opts.SetRecordingShortcut(false)
		})
	}

	// Watch double-tap modifier changes (ignore initial mount).
	lastModIdx = initModIdx
	ui.Watch(doubleModIdx.Get, func(next, _ int) {
		if next == lastModIdx {
			return
		}
		lastModIdx = next
		if next >= 0 && next < len(doubleTapModes) && triggerKindIdx.Peek() == 0 {
			commitTrigger(doubleTapModes[next], "")
		}
	})

	// Switching back to double-tap mode activates the selected modifier immediately.
	lastKindIdx = initKind
	ui.Watch(triggerKindIdx.Get, func(next, _ int) {
		if next == lastKindIdx {
			return
		}
		lastKindIdx = next
		if next == 0 {
			idx := doubleModIdx.Peek()
			if idx < 0 || idx >= len(doubleTapModes) {
				idx = 0
			}
			commitTrigger(doubleTapModes[idx], "")
		} else {
			if ks := shortcutSig.Peek(); !ks.IsZero() {
				commitTrigger(config.TriggerShortcut, ks.Accelerator())
			} else {
				triggerIsErr.Set(false)
				triggerFeedback.Set("请点击录制或选择下方常用组合快捷键")
			}
		}
	})

	// Watch proxy mode switches: "system" and "direct" apply immediately; "manual" waits for valid address.
	lastProxyIdx := proxyModeIndexOf(initState.ProxyMode)
	ui.Watch(proxyModeIdx.Get, func(next, _ int) {
		if next == lastProxyIdx {
			return
		}
		lastProxyIdx = next
		mode := proxyModeFromIndex(next)
		switch mode {
		case config.ProxyModeSystem:
			if _, err := f.applyProxy(config.ProxyModeSystem, ""); err != nil {
				proxyIsErr.Set(true)
				proxyFeedback.Set(err.Error())
				return
			}
			proxyIsErr.Set(false)
			proxyFeedback.Set("已切换为跟随系统 / 环境变量代理")
		case config.ProxyModeDirect:
			if _, err := f.applyProxy(config.ProxyModeDirect, ""); err != nil {
				proxyIsErr.Set(true)
				proxyFeedback.Set(err.Error())
				return
			}
			proxyIsErr.Set(false)
			proxyFeedback.Set("已切换为不使用代理（直连）")
		case config.ProxyModeManual:
			if strings.TrimSpace(proxyAddrSig.Peek()) != "" {
				saveManualProxy()
			} else {
				proxyIsErr.Set(false)
				proxyFeedback.Set("请输入代理地址后点击保存")
			}
		}
	})

	// Watch open-at-login switch toggles with rollback on error.
	lastLogin := initState.OpenAtLogin
	revertingLogin := false
	ui.Watch(openAtLoginSig.Get, func(next, _ bool) {
		if revertingLogin {
			revertingLogin = false
			return
		}
		if next == lastLogin {
			return
		}
		if err := f.setOpenAtLogin(next); err != nil {
			loginIsErr.Set(true)
			loginFeedback.Set("设置开机启动失败：" + err.Error())
			revertingLogin = true
			openAtLoginSig.Set(lastLogin)
			return
		}
		lastLogin = next
		loginIsErr.Set(false)
		if next {
			loginFeedback.Set("已开启登录时自动启动")
		} else {
			loginFeedback.Set("已关闭登录时自动启动")
		}
	})

	// Watch appearance switches: apply immediately, roll back on failure.
	lastAppearanceIdx := appearanceIndexOf(initState.Appearance)
	ui.Watch(appearanceIdx.Get, func(next, _ int) {
		if next == lastAppearanceIdx {
			return
		}
		lastAppearanceIdx = next
		mode := appearanceModeFromIndex(next)
		if err := f.applyAppearance(mode); err != nil {
			appearanceIsErr.Set(true)
			appearanceFeedback.Set("切换外观失败：" + err.Error())
			lastAppearanceIdx = appearanceIndexOf(f.currentState().Appearance)
			appearanceIdx.Set(lastAppearanceIdx)
			return
		}
		appearanceIsErr.Set(false)
		appearanceFeedback.Set("已切换为" + appearanceLabel(mode))
	})

	ui.Column().Style(stPanelStyle).Children(func() {
		// Card 0: Appearance
		ui.Column().Style(theme.CardStyle).Children(func() {
			ui.Row().Style(stCardHeaderStyle).Children(func() {
				ui.Text("外观").Style(stCardTitleStyle)
				ui.Segmented(appearanceIdx, "自动", "浅色", "深色").Label("外观模式")
			})

			ui.Show(func() bool { return appearanceFeedback.Get() != "" }, func() {
				ui.Text(appearanceFeedback).Label("外观反馈").Style(s.Dynamic(func() s.Attr {
					if appearanceIsErr.Get() {
						return stFeedbackErrStyle
					}
					return stFeedbackOKStyle
				}))
			})
		})

		// Card 1: Global wake shortcut
		ui.Column().Style(theme.CardStyle).Children(func() {
			ui.Row().Style(stCardHeaderStyle).Children(func() {
				ui.Row().Style(stTitleGroupStyle).Children(func() {
					ui.Text("全局唤醒快捷键").Style(stCardTitleStyle)
					ui.Box().Style(stActiveBadgeStyle).Children(func() {
						ui.Text(func() string {
							return "当前：" + activeTriggerLabel.Get()
						}).Label("当前生效快捷键").Style(stActiveBadgeTextStyle)
					})
				})
				ui.Button("恢复默认").
					Label("恢复默认快捷键").
					Style(theme.ButtonSecondaryCompactStyle).
					OnClick(restoreDefaultTrigger)
			})

			ui.Row().Style(stRowStyle).Children(func() {
				ui.Text("方式").Style(stLabelStyle)
				ui.Segmented(triggerKindIdx, "双击修饰键", "组合快捷键").Label("唤醒方式")
			})

			ui.Show(func() bool { return triggerKindIdx.Get() == 0 }, func() {
				ui.Row().Style(stRowStyle).Children(func() {
					ui.Text("按键").Style(stLabelStyle)
					ui.Segmented(doubleModIdx, "Ctrl", "Option", "Shift", "Cmd").Label("双击修饰键")
				})
			}, func() {
				ui.Row().Style(stRowStyle).Children(func() {
					rec := ui.ShortcutRecorder(shortcutSig).
						Placeholder("点击录制快捷键…").
						Label("录制唤醒快捷键")
					rec.Style(stRecorderStyle)
					rec.OnRecording(func(on bool) {
						if f.opts.SetRecordingShortcut != nil {
							f.opts.SetRecordingShortcut(on)
						}
					})
					rec.OnChange(func() {
						ks := shortcutSig.Peek()
						if ks.IsZero() {
							restoreDefaultTrigger()
							return
						}
						commitTrigger(config.TriggerShortcut, ks.Accelerator())
					})
					ui.Button("⌥Space").Label("预设 Option+Space").Style(theme.ButtonSecondaryCompactStyle).OnClick(func() {
						applyPresetShortcut("Alt+Space")
					})
					ui.Button("⌃⇧Space").Label("预设 Ctrl+Shift+Space").Style(theme.ButtonSecondaryCompactStyle).OnClick(func() {
						applyPresetShortcut("Ctrl+Shift+Space")
					})
					ui.Button("⌘⇧Space").Label("预设 Cmd+Shift+Space").Style(theme.ButtonSecondaryCompactStyle).OnClick(func() {
						applyPresetShortcut("Super+Shift+Space")
					})
				})
			})

			ui.Show(func() bool { return triggerFeedback.Get() != "" }, func() {
				ui.Text(triggerFeedback).Label("快捷键反馈").Style(s.Dynamic(func() s.Attr {
					if triggerIsErr.Get() {
						return stFeedbackErrStyle
					}
					return stFeedbackOKStyle
				}))
			})
		})

		// Card 2: Network proxy
		ui.Column().Style(theme.CardStyle).Children(func() {
			ui.Row().Style(stCardHeaderStyle).Children(func() {
				ui.Text("网络代理").Style(stCardTitleStyle)
				ui.Segmented(proxyModeIdx, "跟随系统", "手动代理", "不使用").Label("代理模式")
			})

			ui.Show(func() bool { return proxyModeIdx.Get() == 1 }, func() {
				ui.Row().Style(stRowStyle).Children(func() {
					ui.TextInput(proxyAddrSig).
						Placeholder("127.0.0.1:7890 或 socks5://127.0.0.1:7891").
						OnSubmit(saveManualProxy).
						Label("代理地址").
						Style(stInputGrowStyle)
					ui.PrimaryButton("保存").
						Label("保存代理").
						Style(theme.ButtonPrimaryCompactStyle).
						OnClick(saveManualProxy)
				})
			})

			ui.Show(func() bool { return proxyFeedback.Get() != "" }, func() {
				ui.Text(proxyFeedback).Label("代理反馈").Style(s.Dynamic(func() s.Attr {
					if proxyIsErr.Get() {
						return stFeedbackErrStyle
					}
					return stFeedbackOKStyle
				}))
			})
		})

		// Card 3: General
		ui.Column().Style(theme.CardStyle).Children(func() {
			ui.Row().Style(stSpaceBetweenRow).Children(func() {
				ui.Row().Style(stTitleGroupStyle).Children(func() {
					ui.Text("登录时自动启动").Style(stFieldTitleStyle)
					ui.Show(func() bool { return loginFeedback.Get() != "" }, func() {
						ui.Text(loginFeedback).Label("开机启动反馈").Style(s.Dynamic(func() s.Attr {
							if loginIsErr.Get() {
								return stFeedbackErrStyle
							}
							return stFeedbackOKStyle
						}))
					})
				})
				ui.Switch(openAtLoginSig, "").Label("开机启动开关")
			})
			ui.Divider().Style(theme.DividerStyle)
			ui.Row().Style(stSpaceBetweenRow).Children(func() {
				ui.Row().Style(stTitleGroupStyle).Children(func() {
					ui.Text("当前版本").Style(stFieldTitleStyle)
					ui.Text(versionText).Label("应用版本号").Style(stVersionValueStyle)
				})
				if updates := f.opts.Updates; updates != nil {
					ui.Button("检查更新").Style(theme.ButtonSecondaryCompactStyle).OnClick(updates.Check)
				}
			})
			if updates := f.opts.Updates; updates != nil {
				last := updates.Automatic()
				automatic := ui.NewSignal(last)
				status := ui.NewSignal(updates.Status())
				ui.OnCleanup(updates.OnChange(func() { status.Set(updates.Status()) }))
				ui.Watch(automatic.Get, func(next, _ bool) {
					if next != last {
						last = next
						updates.SetAutomatic(next)
					}
				})
				ui.Row().Style(stSpaceBetweenRow).Children(func() {
					ui.Row().Style(stTitleGroupStyle).Children(func() {
						ui.Text("自动检查更新").Style(stFieldTitleStyle)
						ui.Text(status).Label("更新状态").Style(stLabelStyle)
					})
					ui.Switch(automatic, "").Label("自动检查更新开关")
				})
			}
		})
	})
}
