package filesearchfeature

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"atools/internal/feature"
	"atools/internal/theme"
	"atools/internal/toast"
)

const (
	fsIconDecodePx = 64
)

var (
	fsIconOnce sync.Once
	fsFolderBM *ui.Bitmap
	fsFileBM   *ui.Bitmap

	fsSearchIcon = ui.MustParseSVG([]byte(
		`<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 16 16" fill="none">` +
			`<circle cx="7" cy="7" r="4.5" stroke="currentColor" stroke-width="1.4"/>` +
			`<path d="M10.5 10.5L13.5 13.5" stroke="currentColor" stroke-width="1.4" stroke-linecap="round"/>` +
			`</svg>`,
	))
	fsClearIcon = ui.MustParseSVG([]byte(
		`<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 16 16" fill="none">` +
			`<path d="M4.5 4.5L11.5 11.5M11.5 4.5L4.5 11.5" stroke="currentColor" stroke-width="1.4" stroke-linecap="round"/>` +
			`</svg>`,
	))

	fsRootStyle = s.Of(
		s.Width(s.Fill),
		s.Height(s.Fill),
	)
	fsSearchBarWrap = s.Of(
		s.Width(s.Fill),
		s.Padding(theme.SpaceLG, theme.Space4XL, theme.SpaceSM, theme.Space4XL),
		s.NoShrink(true),
	)
	fsSearchIconStyle = s.Of(
		s.Width(theme.IconSizeButton),
		s.Height(theme.IconSizeButton),
		s.TextColor(theme.TextMuted),
		s.NoShrink(true),
	)
	fsErrBarStyle = s.Of(
		s.Direction(s.Horizontal),
		s.Align(s.Center),
		s.Justify(s.SpaceBetween),
		s.Padding(theme.SpaceMD, theme.Space2XL),
		s.Gap(theme.SpaceMD),
		s.Width(s.Fill),
		s.Background(theme.BgDangerHover),
	)
	fsErrTextStyle = s.Of(
		s.Grow(1),
		s.FontSize(theme.FontSizeSub),
		s.TextColor(theme.DangerText),
	)
	fsListAreaStyle = s.Of(
		s.Grow(1),
		s.Height(0),
		s.Width(s.Fill),
	)
	fsListStyle = s.Of(
		s.Grow(1),
		s.Padding(theme.SpaceSM, theme.SpaceXL),
		s.Background(s.Transparent),
	)
	fsEmptyStyle = s.Of(
		s.Position(s.Absolute),
		s.Top(theme.SpaceMD),
		s.Left(theme.SpaceXL),
		s.Padding(theme.Space3XL),
		s.FontSize(theme.FontSizeControl),
		s.TextColor(theme.TextMuted),
	)
	fsRowOuter = s.Of(
		s.Padding(2, 0),
		s.Background(s.Transparent),
	)
	fsRowBase = s.Of(
		s.Direction(s.Horizontal),
		s.Padding(theme.SpaceMD, theme.SpaceXL, theme.SpaceMD, theme.SpaceMD),
		s.Gap(theme.SpaceLG),
		s.Align(s.Center),
		s.Radius(theme.RadiusMD),
		s.Width(s.Fill),
		s.TextColor(theme.TextPrimary),
		s.Background(s.Transparent),
		s.Hover(s.Background(theme.BgHover)),
	)
	fsRowSelected = s.Of(
		s.Direction(s.Horizontal),
		s.Padding(theme.SpaceMD, theme.SpaceXL, theme.SpaceMD, theme.SpaceMD),
		s.Gap(theme.SpaceLG),
		s.Align(s.Center),
		s.Radius(theme.RadiusMD),
		s.Width(s.Fill),
		s.TextColor(theme.TextPrimary),
		s.Background(theme.BgSelected),
	)
	fsIconBoxStyle = s.Of(
		s.Width(theme.IconSizeRow),
		s.Height(theme.IconSizeRow),
		s.NoShrink(true),
		s.Radius(theme.RadiusMD),
		s.Align(s.Center),
		s.Justify(s.Center),
	)
	fsIconFillStyle = s.Of(
		s.Width(s.Fill),
		s.Height(s.Fill),
	)
	fsBodyColStyle = s.Of(
		s.Grow(1),
		s.MinWidth(0),
		s.Gap(2),
	)
	fsTitleStyle = s.Of(
		s.FontSize(theme.FontSizeBody),
		s.FontWeight(s.Medium),
		s.TextColor(theme.TextPrimary),
		s.SingleLine(true),
	)
	fsPathStyle = s.Of(
		s.FontSize(theme.FontSizeSub),
		s.TextColor(theme.TextMuted),
		s.SingleLine(true),
	)
	fsMetaStyle = s.Of(
		s.FontSize(theme.FontSizeMicro),
		s.TextColor(theme.TextMuted),
		s.NoShrink(true),
	)
	fsActionBarStyle = s.Of(
		s.Direction(s.Horizontal),
		s.Align(s.Center),
		s.Justify(s.SpaceBetween),
		s.Padding(theme.SpaceMD, theme.Space4XL),
		s.Gap(theme.SpaceMD),
		s.Width(s.Fill),
		s.Background(theme.BgSurface),
	)
	fsStatusTextStyle = s.Of(
		s.FontSize(theme.FontSizeMicro),
		s.FontFeatures("tnum"),
		s.TextColor(theme.TextMuted),
		s.NoShrink(true),
	)
	fsActionBtnsStyle = s.Of(
		s.Direction(s.Horizontal),
		s.Align(s.Center),
		s.Gap(theme.SpaceMD),
		s.NoShrink(true),
	)
	fsUnsupportedWrap = s.Of(
		s.Width(s.Fill),
		s.Height(s.Fill),
		s.Padding(theme.Space3XL, theme.Space4XL),
		s.Align(s.Center),
		s.Justify(s.Center),
	)
	fsUnsupportedCard = s.Of(
		theme.CardStyle,
		s.Align(s.Center),
		s.Padding(theme.Space3XL, theme.Space4XL),
		s.Gap(theme.SpaceMD),
	)
	fsUnsupportedTitle = s.Of(
		s.FontSize(theme.FontSizeBody),
		s.FontWeight(s.Semibold),
		s.TextColor(theme.TextPrimary),
	)
	fsUnsupportedDesc = s.Of(
		s.FontSize(theme.FontSizeSub),
		s.TextColor(theme.TextSecondary),
	)
)

func loadEntryBitmaps() (*ui.Bitmap, *ui.Bitmap) {
	fsIconOnce.Do(func() {
		if len(folderIcon) > 0 {
			fsFolderBM, _ = ui.DecodeBitmapScaled(folderIcon, fsIconDecodePx)
		}
		if len(fileIcon) > 0 {
			fsFileBM, _ = ui.DecodeBitmapScaled(fileIcon, fsIconDecodePx)
		}
	})
	return fsFolderBM, fsFileBM
}

// RenderView renders the native File Search panel following DESIGN.md tokens.
func (f *Feature) RenderView(host feature.ViewHost) {
	if !f.supported {
		ui.Column().Style(fsUnsupportedWrap).Children(func() {
			ui.Column().Style(fsUnsupportedCard).Children(func() {
				ui.Text("当前系统不支持文件搜索").Style(fsUnsupportedTitle)
				ui.Text(ErrUnsupportedPlatform.Error()).Style(fsUnsupportedDesc)
			})
		})
		return
	}

	c := ui.Current()
	folderBM, fileBM := loadEntryBitmaps()

	// Prefill from InitialInput if provided (e.g. clicking "查看更多结果").
	initialQuery := ""
	if host.InitialInput != nil && host.InitialInput.Kind == feature.InputText {
		initialQuery = strings.TrimSpace(host.InitialInput.Text)
	}

	query := ui.NewSignal(initialQuery)
	inputFocused := ui.NewSignal(false)
	entries := ui.NewSignalFunc([]Entry(nil), func(a, b []Entry) bool {
		return slices.EqualFunc(a, b, Entry.Equal)
	})
	selectedPath := ui.NewSignal("")
	loading := ui.NewSignal(false)
	errMsg := ui.NewSignal("")

	var (
		listEl         *ui.ListElement[Entry, string]
		searchInput    *ui.TextInputElement
		cleaned        bool
		reqID          uint64
		cancelInFlight context.CancelFunc
		cancelDebounce func()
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
			cancelDebounce = nil
		}
	})

	selectedEntry := func() (Entry, bool) {
		cur := selectedPath.Peek()
		list := entries.Peek()
		if len(list) == 0 {
			return Entry{}, false
		}
		for _, item := range list {
			if item.Path == cur {
				return item, true
			}
		}
		return list[0], true
	}

	moveSelection := func(delta int) {
		list := entries.Peek()
		if len(list) == 0 {
			return
		}
		idx := slices.IndexFunc(list, func(e Entry) bool { return e.Path == selectedPath.Peek() })
		if idx < 0 {
			idx = 0
		} else {
			idx = max(0, min(idx+delta, len(list)-1))
		}
		selectedPath.Set(list[idx].Path)
		if listEl != nil && listEl.Valid() {
			listEl.ScrollTo(idx, 0)
		}
	}

	openSelected := func() {
		entry, ok := selectedEntry()
		if !ok {
			return
		}
		if err := f.openEntry(entry); err != nil {
			errMsg.Set(err.Error())
			return
		}
		errMsg.Set("")
		if host.Hide != nil {
			host.Hide()
		}
	}

	revealSelected := func() {
		entry, ok := selectedEntry()
		if !ok {
			return
		}
		if err := f.revealEntry(entry); err != nil {
			errMsg.Set(err.Error())
			return
		}
		errMsg.Set("")
		if host.Hide != nil {
			host.Hide()
		}
	}

	copySelectedPath := func() {
		entry, ok := selectedEntry()
		if !ok {
			return
		}
		if err := f.copyEntryPath(entry); err != nil {
			errMsg.Set(err.Error())
			return
		}
		errMsg.Set("")
		toast.Show(c, "已复制路径")
	}

	runSearch := func(raw string) {
		if cleaned {
			return
		}
		if cancelDebounce != nil {
			cancelDebounce()
			cancelDebounce = nil
		}
		trimmed := strings.TrimSpace(raw)
		if trimmed == "" {
			stopInFlight()
			reqID++
			loading.Set(false)
			errMsg.Set("")
			entries.Set(nil)
			selectedPath.Set("")
			return
		}

		if cached, hit := f.lookupCache(cacheKey(trimmed)); hit && len(cached) > 0 {
			entries.Set(cached)
			selectedPath.Set(cached[0].Path)
		}

		stopInFlight()
		reqID++
		curReq := reqID
		ctx, cancel := context.WithCancel(context.Background())
		cancelInFlight = cancel
		loading.Set(true)
		errMsg.Set("")

		go func() {
			found, err := f.SearchSync(ctx, trimmed, scopedResultLimit)
			c.Post(func() {
				if cleaned || curReq != reqID {
					return
				}
				loading.Set(false)
				if err != nil {
					if errors.Is(err, context.Canceled) {
						return
					}
					entries.Set(nil)
					selectedPath.Set("")
					errMsg.Set(err.Error())
					return
				}
				errMsg.Set("")
				entries.Set(found)
				if len(found) == 0 {
					selectedPath.Set("")
				} else {
					cur := selectedPath.Peek()
					if !slices.ContainsFunc(found, func(e Entry) bool { return e.Path == cur }) {
						selectedPath.Set(found[0].Path)
					}
				}
			})
		}()
	}

	scheduleSearch := func(raw string) {
		if cleaned {
			return
		}
		if cancelDebounce != nil {
			cancelDebounce()
			cancelDebounce = nil
		}
		if strings.TrimSpace(raw) == "" {
			runSearch("")
			return
		}
		timer := time.AfterFunc(f.debounce, func() {
			c.Post(func() {
				if !cleaned {
					runSearch(raw)
				}
			})
		})
		cancelDebounce = func() { timer.Stop() }
	}

	lastQuery := initialQuery
	ui.Watch(query.Get, func(q, _ string) {
		if q == lastQuery {
			return
		}
		lastQuery = q
		scheduleSearch(q)
	})

	clearQuery := func() {
		lastQuery = ""
		query.Set("")
		runSearch("")
		if searchInput != nil && searchInput.Valid() {
			searchInput.Focus()
		}
	}

	if initialQuery != "" {
		c.Post(func() {
			if !cleaned {
				runSearch(initialQuery)
			}
		})
	}

	ui.Shortcut(0, ui.KeyDown, func() { moveSelection(1) })
	ui.Shortcut(0, ui.KeyUp, func() { moveSelection(-1) })
	ui.Shortcut(ui.Cmd, ui.KeyEnter, revealSelected)
	ui.Shortcut(ui.Cmd|ui.Shift, ui.KeyC, copySelectedPath)

	renderEntryRow := func(entry Entry, r ui.ListRow) {
		ui.Row().
			Style(s.Dynamic(func() s.Attr {
				if r.Selected() {
					return fsRowSelected
				}
				return fsRowBase
			})).
			OnClick(func() {
				selectedPath.Set(entry.Path)
				openSelected()
			}).
			Children(func() {
				ui.Box().Style(s.Dynamic(func() s.Attr {
					if r.Selected() {
						return theme.RowIndicatorActive
					}
					return theme.RowIndicatorIdle
				}))

				bm := fileBM
				if entry.IsDir {
					bm = folderBM
				}
				if bm != nil {
					ui.Box().Style(fsIconBoxStyle).Children(func() {
						ui.Image(bm).Fit(ui.Cover).Style(fsIconFillStyle)
					})
				}

				ui.Column().Style(fsBodyColStyle).Children(func() {
					ui.Text(entry.Name).Style(fsTitleStyle)
					ui.Text(entry.DisplayPath).Style(fsPathStyle)
				})

				ui.Text(entry.KindLabel).Style(fsMetaStyle)
			})
	}

	ui.Column().Style(fsRootStyle).Children(func() {
		ui.Box().Style(fsSearchBarWrap).Children(func() {
			ui.Row().
				Label("文件搜索栏").
				Style(theme.ToolInputWrapStyle, s.Dynamic(func() s.Attr {
					if inputFocused.Get() {
						return theme.ToolInputFocusedStyle
					}
					return s.Attr{}
				})).
				Children(func() {
					ui.Icon(fsSearchIcon).
						Style(fsSearchIconStyle).
						OnClick(func() {
							if searchInput != nil && searchInput.Valid() {
								searchInput.Focus()
							}
						})
					searchInput = ui.TextInput(query).
						Placeholder("输入文件名关键词搜索…").
						OnSubmit(openSelected).
						OnTextKey(func(k ui.TextKey) bool {
							if k.Key == ui.KeyEscape && k.Mods == 0 && query.Peek() != "" {
								clearQuery()
								return true
							}
							return false
						})
					searchInput.
						Label("文件搜索输入框").
						Style(theme.ToolInputFieldStyle).
						OnFocus(func(in bool) { inputFocused.Set(in) }).
						FocusRing(false).
						AutoFocus()

					ui.Show(func() bool { return query.Get() != "" }, func() {
						ui.ButtonBase().
							Label("清空搜索").
							Tooltip("清空搜索").
							KeepFocus().
							FocusRing(false).
							Style(theme.IconButtonMiniStyle).
							OnClick(clearQuery).
							Children(func() {
								ui.Icon(fsClearIcon).Style(theme.IconButtonMiniGlyphStyle)
							})
					})
				})
		})

		ui.Show(func() bool { return errMsg.Get() != "" }, func() {
			ui.Row().Label("搜索错误提示").Style(fsErrBarStyle).Children(func() {
				ui.Text(errMsg).Style(fsErrTextStyle)
			})
			ui.Divider().Style(theme.DividerStyle)
		})

		ui.Box().Style(fsListAreaStyle).Children(func() {
			listEl = ui.List(entries, func(e Entry) string { return e.Path }, renderEntryRow).
				Select(selectedPath).
				SelectionColor(s.Transparent).
				SelectionTextColor(theme.TextPrimary).
				KeepFocus().
				KeepOffset(true).
				RowLabel(func(e Entry) string { return e.Name }).
				RowStyle(fsRowOuter).
				Style(fsListStyle)
			listEl.FocusRing(false)

			ui.Show(func() bool { return len(entries.Get()) == 0 }, func() {
				ui.Text(func() string {
					if loading.Get() {
						return "正在搜索…"
					}
					if errMsg.Get() != "" {
						return "搜索未完成"
					}
					if strings.TrimSpace(query.Get()) != "" {
						return "未找到匹配的文件或文件夹"
					}
					return "输入文件名关键词开始搜索"
				}).Style(fsEmptyStyle)
			})
		})

		ui.Show(func() bool { return len(entries.Get()) > 0 || loading.Get() }, func() {
			ui.Divider().Style(theme.DividerStyle)
			ui.Row().Style(fsActionBarStyle).Children(func() {
				ui.Text(func() string {
					if loading.Get() {
						return "正在搜索…"
					}
					return fmt.Sprintf("找到 %d 项", len(entries.Get()))
				}).Label("搜索结果状态").Style(fsStatusTextStyle)

				ui.Show(func() bool { return len(entries.Get()) > 0 }, func() {
					ui.Row().Style(fsActionBtnsStyle).Children(func() {
						ui.Button("复制路径").
							Label("复制路径").
							Style(theme.ButtonSecondaryCompactStyle).
							KeepFocus().
							FocusRing(false).
							OnClick(copySelectedPath)

						ui.Button("在文件夹中显示").
							Label("在文件夹中显示").
							Style(theme.ButtonSecondaryCompactStyle).
							KeepFocus().
							FocusRing(false).
							OnClick(revealSelected)

						ui.Button("打开").
							Label("打开选中项").
							Style(theme.ButtonPrimaryCompactStyle).
							KeepFocus().
							FocusRing(false).
							OnClick(openSelected)
					})
				})
			})
		})
	})
}
