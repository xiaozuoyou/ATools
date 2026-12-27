package jsonformatfeature

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"atools/internal/async"
	"atools/internal/feature"
	"atools/internal/theme"
)

const (
	// syncInitialParseLimit parses smaller initial JSON synchronously so entering
	// from home renders the tree on the very first frame without loading flicker.
	syncInitialParseLimit = 64 * 1024

	maxVisualIndentDepth = 12
)

var (
	jfPanelStyle = s.Of(
		s.Width(s.Fill),
		s.Height(s.Fill),
		s.Padding(theme.SpaceXL, theme.Space4XL),
		s.Gap(theme.SpaceLG),
	)
	jfToolbarStyle = s.Of(
		s.Direction(s.Horizontal),
		s.Align(s.Center),
		s.Justify(s.SpaceBetween),
		s.Gap(theme.SpaceMD),
		s.Width(s.Fill),
	)
	jfBtnGroupStyle = s.Of(
		s.Direction(s.Horizontal),
		s.Align(s.Center),
		s.Gap(theme.SpaceSM),
		s.NoShrink(true),
	)
	jfColumnsStyle = s.Of(
		s.Width(s.Fill),
		s.Height(0),
		s.Grow(1),
		s.Gap(theme.SpaceLG),
	)
	jfInputCardStyle = s.Of(
		theme.CardStyle,
		s.Width(0),
		s.Grow(2),
		s.Height(s.Fill),
	)
	jfTreeCardStyle = s.Of(
		theme.CardStyle,
		s.Width(0),
		s.Grow(3),
		s.Height(s.Fill),
	)
	jfCardHeaderStyle = s.Of(
		s.Height(theme.BtnHeightCompact),
		s.Direction(s.Horizontal),
		s.Align(s.Center),
		s.Justify(s.SpaceBetween),
		s.Gap(theme.SpaceMD),
		s.Width(s.Fill),
	)
	jfCardTitleStyle = s.Of(
		s.FontSize(theme.FontSizeSub),
		s.FontWeight(s.Semibold),
		s.TextColor(theme.TextMuted),
		s.NoShrink(true),
	)
	jfMetaHintStyle = s.Of(
		s.FontSize(theme.FontSizeMicro),
		s.FontFeatures("tnum"),
		s.TextColor(theme.TextMuted),
		s.SingleLine(true),
	)
	jfTextAreaStyle = s.Of(
		s.Width(s.Fill),
		s.Height(0),
		s.Grow(1),
		s.Font("monospace"),
		s.FontSize(theme.FontSizeSub),
		s.FontFeatures("tnum"),
		s.Background(theme.BgResultField),
		s.TextColor(theme.TextPrimary),
		s.BorderWidth(1),
		s.BorderColor(theme.BorderSubtle),
		s.Radius(theme.RadiusSM),
		s.Padding(theme.SpaceMD, theme.SpaceLG),
	)
	jfTreeContainerStyle = s.Of(
		s.Width(s.Fill),
		s.Height(0),
		s.Grow(1),
		s.Background(theme.BgResultField),
		s.BorderWidth(1),
		s.BorderColor(theme.BorderSubtle),
		s.Radius(theme.RadiusSM),
		s.Padding(theme.SpaceXS, theme.SpaceXS),
		s.Overflow(s.Clip),
	)
	jfTreeListStyle = s.Of(
		s.Grow(1),
		s.Width(s.Fill),
		s.Background(s.Transparent),
	)
	jfTreeRowOuterStyle = s.Of(
		s.Width(s.Fill),
		s.Padding(0, theme.Space2XS),
	)
	jfTreeRowBaseStyle = s.Of(
		s.Width(s.Fill),
		s.Height(theme.BtnHeightCompact),
		s.Direction(s.Horizontal),
		s.Align(s.Center),
		s.Gap(theme.SpaceXS),
		s.Padding(0, theme.SpaceSM),
		s.Radius(theme.RadiusSM),
		s.Background(s.Transparent),
		s.Hover(s.Background(theme.BgHover)),
	)
	jfTreeRowSelectedStyle = s.Of(
		s.Width(s.Fill),
		s.Height(theme.BtnHeightCompact),
		s.Direction(s.Horizontal),
		s.Align(s.Center),
		s.Gap(theme.SpaceXS),
		s.Padding(0, theme.SpaceSM),
		s.Radius(theme.RadiusSM),
		s.Background(theme.BgSelected),
	)
	jfToggleBoxStyle = s.Of(
		s.Width(theme.Space4XL),
		s.Height(theme.Space5XL),
		s.Align(s.Center),
		s.Justify(s.Center),
		s.Radius(theme.RadiusXS),
		s.NoShrink(true),
		s.Hover(s.Background(theme.BgHoverStrong)),
	)
	jfToggleSpacerStyle = s.Of(
		s.Width(theme.Space4XL),
		s.Height(theme.Space5XL),
		s.NoShrink(true),
	)
	jfToggleArrowStyle = s.Of(
		s.FontSize(theme.FontSizeControl),
		s.TextColor(theme.TextSecondary),
	)
	jfTreeTextStyle = s.Of(
		s.Width(0),
		s.Grow(1),
		s.Font("monospace"),
		s.FontSize(theme.FontSizeSub),
		s.FontFeatures("tnum"),
		s.SingleLine(true),
		s.MaxLines(1),
		s.Ellipsis("…"),
	)
	jfSpanKeyStyle    = s.Of(s.TextColor(theme.SyntaxKey), s.FontWeight(s.Medium))
	jfSpanStringStyle = s.Of(s.TextColor(theme.SyntaxString))
	jfSpanNumberStyle = s.Of(s.TextColor(theme.SyntaxNumber))
	jfSpanBoolStyle   = s.Of(s.TextColor(theme.SyntaxBool), s.FontWeight(s.Medium))
	jfSpanNullStyle   = s.Of(s.TextColor(theme.SyntaxNull), s.Italic(true))
	jfSpanPunctStyle  = s.Of(s.TextColor(theme.TextMuted))

	jfPlaceholderBoxStyle = s.Of(
		s.Width(s.Fill),
		s.Height(s.Fill),
		s.Align(s.Center),
		s.Justify(s.Center),
		s.Padding(theme.SpaceLG),
	)
	jfPlaceholderTextStyle = s.Of(
		s.FontSize(theme.FontSizeSub),
		s.TextColor(theme.TextMuted),
		s.TextAlign(s.Center),
	)
	jfErrorBoxStyle = s.Of(
		s.Width(s.Fill),
		s.Padding(theme.SpaceMD, theme.SpaceLG),
		s.Gap(theme.SpaceXS),
		s.Radius(theme.RadiusSM),
		s.Background(theme.BgDangerHover),
		s.BorderWidth(1),
		s.BorderColor(theme.BorderDangerHover),
	)
	jfErrorTextStyle = s.Of(
		s.Width(s.Fill),
		s.FontSize(theme.FontSizeSub),
		s.TextColor(theme.DangerText),
	)
	jfErrorSnippetStyle = s.Of(
		s.Width(s.Fill),
		s.Font("monospace"),
		s.FontSize(theme.FontSizeMicro),
		s.TextColor(theme.TextSecondary),
		s.SingleLine(true),
		s.MaxLines(1),
		s.Ellipsis("…"),
	)
	jfPathBarStyle = s.Of(
		s.Width(s.Fill),
		s.Height(theme.BtnHeightCompact),
		s.Direction(s.Horizontal),
		s.Align(s.Center),
		s.Justify(s.SpaceBetween),
		s.Gap(theme.SpaceSM),
	)
	jfPathBtnGroupStyle = s.Of(
		s.Direction(s.Horizontal),
		s.Align(s.Center),
		s.Gap(theme.SpaceXS),
		s.NoShrink(true),
	)
	jfPathValueBoxStyle = s.Of(
		s.Width(0),
		s.Grow(1),
		s.Height(theme.BtnHeightCompact),
		s.Direction(s.Horizontal),
		s.Align(s.Center),
		s.Gap(theme.SpaceSM),
		s.Padding(0, theme.SpaceMD),
		s.Radius(theme.RadiusSM),
		s.Background(theme.BgResultField),
		s.BorderWidth(1),
		s.BorderColor(theme.BorderSubtle),
	)
	jfPathLabelStyle = s.Of(
		s.FontSize(theme.FontSizeMicro),
		s.TextColor(theme.TextMuted),
		s.NoShrink(true),
	)
	jfPathTextStyle = s.Of(
		s.Width(0),
		s.Grow(1),
		s.Font("monospace"),
		s.FontSize(theme.FontSizeMeta),
		s.TextColor(theme.TextPrimary),
		s.SingleLine(true),
		s.MaxLines(1),
		s.Ellipsis("…"),
	)
)

// BuildRowSpans constructs syntax-colored text spans for one TreeRow using theme tokens.
func BuildRowSpans(row TreeRow) []ui.Span {
	spans := make([]ui.Span, 0, 4)
	if row.IsObjEntry {
		spans = append(spans,
			ui.Span{Text: strconv.Quote(row.Key), Style: jfSpanKeyStyle},
			ui.Span{Text: ": ", Style: jfSpanPunctStyle},
		)
	} else if row.IsArrElem {
		spans = append(spans,
			ui.Span{Text: fmt.Sprintf("[%d] ", row.Index), Style: jfSpanPunctStyle},
		)
	}

	switch row.Kind {
	case KindObject, KindArray:
		spans = append(spans, ui.Span{
			Text:  ContainerSummaryText(row.Kind, row.ChildCount, row.Collapsed),
			Style: jfSpanPunctStyle,
		})
	case KindString:
		spans = append(spans, ui.Span{Text: row.ValueText, Style: jfSpanStringStyle})
	case KindNumber:
		spans = append(spans, ui.Span{Text: row.ValueText, Style: jfSpanNumberStyle})
	case KindBool:
		spans = append(spans, ui.Span{Text: row.ValueText, Style: jfSpanBoolStyle})
	case KindNull:
		spans = append(spans, ui.Span{Text: row.ValueText, Style: jfSpanNullStyle})
	}
	return spans
}

func indentWidth(depth int) float32 {
	if depth <= 0 {
		return 0
	}
	if depth > maxVisualIndentDepth {
		depth = maxVisualIndentDepth
	}
	return float32(depth) * theme.SpaceXL
}

func toggleLabel(row TreeRow) string {
	if row.Collapsed {
		return "展开 " + row.Path
	}
	return "折叠 " + row.Path
}

type parseOutput struct {
	doc       *Document
	collapsed map[int]bool
	rows      []TreeRow
	err       *ParseError
	rawErr    error
}

func runParseWork(ctx context.Context, raw string) parseOutput {
	doc, err := Parse(ctx, raw)
	if err != nil {
		var pe *ParseError
		if errors.As(err, &pe) {
			return parseOutput{err: pe}
		}
		return parseOutput{rawErr: err}
	}
	if doc == nil || doc.Root == nil {
		return parseOutput{}
	}
	collapsed := DefaultCollapsed(doc)
	rows := Flatten(doc.Root, collapsed)
	return parseOutput{
		doc:       doc,
		collapsed: collapsed,
		rows:      rows,
	}
}

// RenderView renders the interactive JSON formatter & virtualized tree view panel.
func (f *Feature) RenderView(host feature.ViewHost) {
	c := ui.Current()

	initialText := ""
	if host.InitialInput != nil && host.InitialInput.Kind == feature.InputText {
		initialText = strings.TrimSpace(host.InitialInput.Text)
	}

	var (
		initDoc       *Document
		initCollapsed map[int]bool
		initRows      []TreeRow
		initErrMsg    string
		initErrSnip   string
		initSelID     = -1
		initSelPath   string
		initSelHasKey bool
		initPending   bool
	)
	if initialText != "" {
		if len(initialText) <= syncInitialParseLimit {
			out := runParseWork(context.Background(), initialText)
			if out.err != nil {
				initErrMsg = out.err.Error()
				initErrSnip = out.err.Snippet
			} else if out.rawErr != nil {
				initErrMsg = out.rawErr.Error()
			} else if out.doc != nil && out.doc.Root != nil {
				initDoc = out.doc
				initCollapsed = out.collapsed
				initRows = out.rows
				initSelID = out.doc.Root.ID
				initSelPath = out.doc.Root.Path
				initSelHasKey = out.doc.Root.IsObjEntry
			}
		} else {
			initPending = true
		}
	}

	rawText := ui.NewSignal(initialText)
	docSig := ui.NewSignal(initDoc)
	visibleRows := ui.NewSignalFunc(initRows, slices.Equal)
	parseErrMsg := ui.NewSignal(initErrMsg)
	parseErrSnippet := ui.NewSignal(initErrSnip)
	parsing := ui.NewSignal(initPending)
	selectedID := ui.NewSignal(initSelID)
	selectedPath := ui.NewSignal(initSelPath)
	selectedHasKey := ui.NewSignal(initSelHasKey)
	copyCompact := ui.NewSignal(false)
	copiedResult := ui.NewSignal(false)
	copiedNodeTag := ui.NewSignal("")

	collapsed := initCollapsed

	runner := async.NewRunner(nil)
	var (
		cancelDebounce   func()
		cancelCopyResult func()
		cancelCopyNode   func()
		cancelInitTimer  func()
	)

	ui.OnCleanup(func() {
		runner.Close()
		if cancelDebounce != nil {
			cancelDebounce()
		}
		if cancelCopyResult != nil {
			cancelCopyResult()
		}
		if cancelCopyNode != nil {
			cancelCopyNode()
		}
		if cancelInitTimer != nil {
			cancelInitTimer()
		}
	})

	applyParseOutput := func(out parseOutput) {
		parsing.Set(false)
		copiedResult.Set(false)
		copiedNodeTag.Set("")
		if cancelCopyNode != nil {
			cancelCopyNode()
			cancelCopyNode = nil
		}
		if out.err != nil {
			docSig.Set(nil)
			collapsed = nil
			visibleRows.Set(nil)
			selectedID.Set(-1)
			selectedPath.Set("")
			selectedHasKey.Set(false)
			parseErrMsg.Set(out.err.Error())
			parseErrSnippet.Set(out.err.Snippet)
			return
		}
		if out.rawErr != nil {
			if errors.Is(out.rawErr, context.Canceled) {
				return
			}
			docSig.Set(nil)
			collapsed = nil
			visibleRows.Set(nil)
			selectedID.Set(-1)
			selectedPath.Set("")
			selectedHasKey.Set(false)
			parseErrMsg.Set(out.rawErr.Error())
			parseErrSnippet.Set("")
			return
		}
		parseErrMsg.Set("")
		parseErrSnippet.Set("")
		if out.doc == nil || out.doc.Root == nil {
			docSig.Set(nil)
			collapsed = nil
			visibleRows.Set(nil)
			selectedID.Set(-1)
			selectedPath.Set("")
			selectedHasKey.Set(false)
			return
		}
		docSig.Set(out.doc)
		collapsed = out.collapsed
		visibleRows.Set(out.rows)
		selectedID.Set(out.doc.Root.ID)
		selectedPath.Set(out.doc.Root.Path)
		selectedHasKey.Set(out.doc.Root.IsObjEntry)
	}

	triggerParse := func(text string) {
		if runner.Closed() {
			return
		}
		if cancelDebounce != nil {
			cancelDebounce()
			cancelDebounce = nil
		}
		if strings.TrimSpace(text) == "" {
			runner.Cancel()
			applyParseOutput(parseOutput{})
			return
		}
		parsing.Set(true)
		async.Run(runner, func(ctx context.Context) parseOutput {
			return runParseWork(ctx, text)
		}, c.Post, applyParseOutput)
	}

	scheduleParse := func(text string) {
		if cancelDebounce != nil {
			cancelDebounce()
			cancelDebounce = nil
		}
		if strings.TrimSpace(text) == "" {
			triggerParse("")
			return
		}
		delay := f.debounceDelay
		if delay <= 0 {
			triggerParse(text)
			return
		}
		cancelDebounce = c.After(delay, func() {
			cancelDebounce = nil
			triggerParse(rawText.Peek())
		})
	}

	rebuildVisible := func() {
		doc := docSig.Peek()
		if doc == nil || doc.Root == nil {
			visibleRows.Set(nil)
			return
		}
		rows := Flatten(doc.Root, collapsed)
		visibleRows.Set(rows)

		curID := selectedID.Peek()
		found := false
		for _, r := range rows {
			if r.NodeID == curID {
				found = true
				break
			}
		}
		if !found && len(rows) > 0 {
			selectedID.Set(rows[0].NodeID)
			selectedPath.Set(rows[0].Path)
			selectedHasKey.Set(rows[0].IsObjEntry)
			copiedNodeTag.Set("")
		}
	}

	selectNode := func(row TreeRow) {
		selectedID.Set(row.NodeID)
		selectedPath.Set(row.Path)
		selectedHasKey.Set(row.IsObjEntry)
		copiedNodeTag.Set("")
	}

	toggleNode := func(row TreeRow) {
		if !row.HasChildren {
			return
		}
		if collapsed == nil {
			collapsed = make(map[int]bool)
		}
		if collapsed[row.NodeID] {
			delete(collapsed, row.NodeID)
		} else {
			collapsed[row.NodeID] = true
		}
		selectNode(row)
		rebuildVisible()
	}

	expandAll := func() {
		doc := docSig.Peek()
		if doc == nil || doc.Root == nil {
			return
		}
		collapsed = nil
		rebuildVisible()
	}

	collapseAll := func() {
		doc := docSig.Peek()
		if doc == nil || doc.Root == nil {
			return
		}
		collapsed = CollapseAll(doc.Root)
		rebuildVisible()
	}

	// lastRaw tracks text updates made programmatically so Watch only triggers on user edits.
	lastRaw := initialText

	applyFormat := func(compact bool) {
		src := rawText.Peek()
		if strings.TrimSpace(src) == "" {
			return
		}
		var (
			formatted string
			err       error
		)
		if compact {
			formatted, err = FormatCompact(src)
		} else {
			formatted, err = FormatPretty(src)
		}
		if err != nil {
			var pe *ParseError
			if errors.As(err, &pe) {
				applyParseOutput(parseOutput{err: pe})
			} else {
				applyParseOutput(parseOutput{rawErr: err})
			}
			return
		}
		copyCompact.Set(compact)
		copiedResult.Set(false)
		lastRaw = formatted
		rawText.Set(formatted)
		if docSig.Peek() == nil {
			triggerParse(formatted)
		}
	}

	copyResult := func() {
		src := rawText.Peek()
		if strings.TrimSpace(src) == "" || docSig.Peek() == nil {
			return
		}
		var (
			out string
			err error
		)
		if copyCompact.Peek() {
			out, err = FormatCompact(src)
		} else {
			out, err = FormatPretty(src)
		}
		if err != nil || out == "" {
			return
		}
		if f.copyText != nil {
			_ = f.copyText(out)
		}
		copiedResult.Set(true)
		if cancelCopyResult != nil {
			cancelCopyResult()
		}
		cancelCopyResult = c.After(1500*time.Millisecond, func() {
			if !runner.Closed() {
				copiedResult.Set(false)
			}
		})
	}

	copyNodeText := func(tag, text string) {
		if f.copyText != nil {
			_ = f.copyText(text)
		}
		copiedNodeTag.Set(tag)
		if cancelCopyNode != nil {
			cancelCopyNode()
		}
		cancelCopyNode = c.After(1500*time.Millisecond, func() {
			if !runner.Closed() {
				copiedNodeTag.Set("")
			}
		})
	}

	copySelectedPath := func() {
		p := selectedPath.Peek()
		if p == "" {
			return
		}
		copyNodeText("path", p)
	}

	copySelectedKey := func() {
		doc := docSig.Peek()
		if doc == nil {
			return
		}
		key, ok := NodeKey(doc.NodeByID(selectedID.Peek()))
		if !ok {
			return
		}
		copyNodeText("key", key)
	}

	copySelectedValue := func() {
		doc := docSig.Peek()
		if doc == nil {
			return
		}
		val, ok := FormatNodeValue(doc.NodeByID(selectedID.Peek()))
		if !ok {
			return
		}
		copyNodeText("value", val)
	}

	clearAll := func() {
		runner.Cancel()
		if cancelDebounce != nil {
			cancelDebounce()
			cancelDebounce = nil
		}
		if cancelCopyResult != nil {
			cancelCopyResult()
			cancelCopyResult = nil
		}
		if cancelCopyNode != nil {
			cancelCopyNode()
			cancelCopyNode = nil
		}
		lastRaw = ""
		copyCompact.Set(false)
		copiedResult.Set(false)
		copiedNodeTag.Set("")
		rawText.Set("")
		applyParseOutput(parseOutput{})
	}

	// Keep selectedPath and selectedHasKey synchronized when list selection changes via keyboard or click.
	lastSelID := initSelID
	ui.Watch(selectedID.Get, func(next, _ int) {
		if next == lastSelID {
			return
		}
		lastSelID = next
		for _, row := range visibleRows.Peek() {
			if row.NodeID == next {
				selectedPath.Set(row.Path)
				selectedHasKey.Set(row.IsObjEntry)
				copiedNodeTag.Set("")
				return
			}
		}
	})

	// Watch rawText edits after initial mount.
	ui.Watch(rawText.Get, func(next, _ string) {
		if next == lastRaw {
			return
		}
		lastRaw = next
		copyCompact.Set(false)
		copiedResult.Set(false)
		scheduleParse(next)
	})

	// Bridge top search bar input or paste into rawText so pasting immediately after opening works.
	if host.SetPasteHandler != nil {
		host.SetPasteHandler(func() {
			pasted := c.Clipboard().Text()
			if strings.TrimSpace(pasted) == "" {
				return
			}
			copyCompact.Set(false)
			copiedResult.Set(false)
			lastRaw = pasted
			rawText.Set(pasted)
			triggerParse(pasted)
		})
		ui.OnCleanup(func() { host.SetPasteHandler(nil) })
	}

	if host.Query != nil {
		lastQuery := host.Query.Peek()
		ui.Watch(host.Query.Get, func(q, _ string) {
			if q == lastQuery {
				return
			}
			lastQuery = q
			trimmed := strings.TrimSpace(q)
			if trimmed == "" || trimmed == strings.TrimSpace(rawText.Peek()) {
				return
			}
			copyCompact.Set(false)
			lastRaw = trimmed
			rawText.Set(trimmed)
			triggerParse(trimmed)
		})
	}

	if initPending {
		cancelInitTimer = c.After(0, func() {
			cancelInitTimer = nil
			triggerParse(initialText)
		})
	}

	renderTreeRow := func(row TreeRow, r ui.ListRow) {
		ui.Row().
			Label(row.Path).
			Style(s.Dynamic(func() s.Attr {
				if r.Selected() {
					return jfTreeRowSelectedStyle
				}
				return jfTreeRowBaseStyle
			})).
			OnClick(func() { selectNode(row) }).
			Children(func() {
				ui.Box().Style(s.Dynamic(func() s.Attr {
					if r.Selected() {
						return theme.RowIndicatorActive
					}
					return theme.RowIndicatorIdle
				}))

				if w := indentWidth(row.Depth); w > 0 {
					ui.Box().Style(s.Width(w), s.Height(1), s.NoShrink(true))
				}

				if row.HasChildren {
					arrow := "▾"
					if row.Collapsed {
						arrow = "▸"
					}
					ui.Box().
						Label(toggleLabel(row)).
						Style(jfToggleBoxStyle).
						OnClick(func() { toggleNode(row) }).
						Children(func() {
							ui.Text(arrow).Style(jfToggleArrowStyle)
						})
				} else {
					ui.Box().Style(jfToggleSpacerStyle)
				}

				ui.Spans(BuildRowSpans(row)).Style(jfTreeTextStyle)
			})
	}

	ui.Column().Style(jfPanelStyle).Children(func() {
		// Top action toolbar
		ui.Row().Style(jfToolbarStyle).Children(func() {
			ui.Row().Style(jfBtnGroupStyle).Children(func() {
				ui.Button("格式化").
					Label("格式化 JSON").
					Disabled(func() bool { return strings.TrimSpace(rawText.Get()) == "" }).
					Style(theme.ButtonSecondaryCompactStyle).
					OnClick(func() { applyFormat(false) })
				ui.Button("压缩").
					Label("压缩 JSON").
					Disabled(func() bool { return strings.TrimSpace(rawText.Get()) == "" }).
					Style(theme.ButtonSecondaryCompactStyle).
					OnClick(func() { applyFormat(true) })
				ui.Button("展开").
					Label("展开全部节点").
					Disabled(func() bool { return docSig.Get() == nil }).
					Style(theme.ButtonSecondaryCompactStyle).
					OnClick(expandAll)
				ui.Button("折叠").
					Label("折叠全部节点").
					Disabled(func() bool { return docSig.Get() == nil }).
					Style(theme.ButtonSecondaryCompactStyle).
					OnClick(collapseAll)
			})

			ui.Row().Style(jfBtnGroupStyle).Children(func() {
				ui.Button("清空").
					Label("清空输入").
					Disabled(func() bool { return strings.TrimSpace(rawText.Get()) == "" }).
					Style(theme.ButtonSecondaryCompactStyle).
					OnClick(clearAll)
				ui.PrimaryButton(func() string {
					if copiedResult.Get() {
						return "已复制"
					}
					if copyCompact.Get() {
						return "复制压缩"
					}
					return "复制格式化"
				}).
					Label("复制格式化结果").
					Disabled(func() bool { return docSig.Get() == nil }).
					Style(theme.ButtonPrimaryCompactStyle).
					OnClick(copyResult)
			})
		})

		// Main split columns: left input card + right tree view card
		ui.Row().Style(jfColumnsStyle).Children(func() {
			// Left card: raw JSON editor
			ui.Column().Style(jfInputCardStyle).Children(func() {
				ui.Row().Style(jfCardHeaderStyle).Children(func() {
					ui.Text("输入").Style(jfCardTitleStyle)
					ui.Text(func() string {
						return InputStats(rawText.Get())
					}).Label("输入统计").Style(jfMetaHintStyle)
				})
				ui.TextArea(rawText).
					Placeholder("输入或粘贴 JSON…").
					OnSubmit(func() { applyFormat(false) }).
					Label("JSON 输入").
					Style(jfTextAreaStyle)
			})

			// Right card: virtualized interactive tree + node path bar
			ui.Column().Style(jfTreeCardStyle).Children(func() {
				ui.Row().Style(jfCardHeaderStyle).Children(func() {
					ui.Text("树形视图").Style(jfCardTitleStyle)
					ui.Text(func() string {
						if parsing.Get() {
							return "解析中…"
						}
						if doc := docSig.Get(); doc != nil {
							return DocumentSummary(doc)
						}
						return ""
					}).Label("树形摘要").Style(jfMetaHintStyle)
				})

				ui.Box().Label("JSON 树形区域").Style(jfTreeContainerStyle).Children(func() {
					ui.Show(func() bool { return parseErrMsg.Get() != "" }, func() {
						ui.Column().Style(jfErrorBoxStyle).Children(func() {
							ui.Text(parseErrMsg).Label("JSON 错误提示").Style(jfErrorTextStyle)
							ui.Show(func() bool { return parseErrSnippet.Get() != "" }, func() {
								ui.Text(parseErrSnippet).Label("JSON 错误片段").Style(jfErrorSnippetStyle)
							})
						})
					}, func() {
						ui.Show(func() bool { return len(visibleRows.Get()) > 0 }, func() {
							treeList := ui.List(visibleRows, func(row TreeRow) int { return row.NodeID }, renderTreeRow).
								Select(selectedID).
								SelectionColor(s.Transparent).
								SelectionTextColor(theme.TextPrimary).
								KeepFocus().
								KeepOffset(true).
								RowHeight(theme.BtnHeightCompact).
								RowLabel(func(row TreeRow) string { return row.Path }).
								RowStyle(jfTreeRowOuterStyle).
								OnActivate(func(row TreeRow) {
									if row.HasChildren {
										toggleNode(row)
									}
								}).
								Style(jfTreeListStyle)
							treeList.FocusRing(false)
						}, func() {
							ui.Column().Style(jfPlaceholderBoxStyle).Children(func() {
								ui.Text(func() string {
									if parsing.Get() {
										return "正在解析 JSON…"
									}
									return "粘贴 JSON 后自动渲染树形视图"
								}).Style(jfPlaceholderTextStyle)
							})
						})
					})
				})

				ui.Show(func() bool { return selectedPath.Get() != "" }, func() {
					ui.Row().Style(jfPathBarStyle).Children(func() {
						ui.Row().Style(jfPathValueBoxStyle).Children(func() {
							ui.Text("路径").Style(jfPathLabelStyle)
							ui.Text(selectedPath).Label("节点路径").Style(jfPathTextStyle)
						})
						ui.Row().Style(jfPathBtnGroupStyle).Children(func() {
							ui.Button(func() string {
								if copiedNodeTag.Get() == "path" {
									return "已复制"
								}
								return "复制路径"
							}).
								Label("复制路径").
								Disabled(func() bool { return selectedPath.Get() == "" }).
								Style(theme.ButtonSecondaryCompactStyle).
								OnClick(copySelectedPath)
							ui.Button(func() string {
								if copiedNodeTag.Get() == "key" {
									return "已复制"
								}
								return "复制 Key"
							}).
								Label("复制 Key").
								Disabled(func() bool { return !selectedHasKey.Get() }).
								Style(theme.ButtonSecondaryCompactStyle).
								OnClick(copySelectedKey)
							ui.Button(func() string {
								if copiedNodeTag.Get() == "value" {
									return "已复制"
								}
								return "复制 Value"
							}).
								Label("复制 Value").
								Disabled(func() bool { return selectedPath.Get() == "" }).
								Style(theme.ButtonSecondaryCompactStyle).
								OnClick(copySelectedValue)
						})
					})
				})
			})
		})
	})
}
