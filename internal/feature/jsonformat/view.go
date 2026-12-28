package jsonformatfeature

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"atools/internal/async"
	"atools/internal/feature"
	"atools/internal/theme"
	"atools/internal/toast"
)

const (
	// syncInitialParseLimit parses smaller initial JSON synchronously so entering
	// from home renders the tree on the very first frame without loading flicker.
	syncInitialParseLimit = 64 * 1024

	maxVisualIndentDepth = 12

	// maxSideInspectorPreviewBytes caps multi-line Value previews in the side
	// inspector so selecting a massive root container never stalls the UI thread.
	maxSideInspectorPreviewBytes = 8 * 1024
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
	jfIconGroupStyle = s.Of(
		s.Direction(s.Horizontal),
		s.Align(s.Center),
		s.Gap(theme.SpaceXS),
		s.NoShrink(true),
	)
	jfToolbarDividerStyle = s.Of(
		s.Width(1),
		s.Height(theme.Space2XL),
		s.Background(theme.BorderDivider),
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
	jfSideInspectorCardStyle = s.Of(
		theme.CardStyle,
		s.Width(0),
		s.Grow(2),
		s.Height(s.Fill),
	)
	jfCardHeaderStyle = s.Of(
		s.Height(theme.BtnHeightCompact),
		s.Direction(s.Horizontal),
		s.Align(s.Center),
		s.Justify(s.SpaceBetween),
		s.Gap(theme.SpaceMD),
		s.Width(s.Fill),
		s.NoShrink(true),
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
	jfSearchBarStyle = s.Of(
		s.Width(s.Fill),
		s.Height(theme.BtnHeightCompact),
		s.Direction(s.Horizontal),
		s.Align(s.Center),
		s.Gap(theme.SpaceXS),
		s.Padding(0, theme.SpaceXS, 0, theme.SpaceMD),
		s.Radius(theme.RadiusSM),
		s.Background(theme.BgResultField),
		s.BorderWidth(1),
		s.BorderColor(theme.BorderSubtle),
		s.NoShrink(true),
	)
	jfSearchInputStyle = s.Of(
		s.Width(0),
		s.Grow(1),
		s.FontSize(theme.FontSizeMeta),
		s.Padding(0, theme.Space2XS),
		s.TextColor(theme.TextPrimary),
		s.Background(s.Transparent),
		s.BorderWidth(0),
		s.BorderColor(s.Transparent),
		s.PlaceholderColor(theme.TextMuted),
		s.Hover(s.BorderColor(s.Transparent)),
		s.Focused(s.BorderColor(s.Transparent)),
	)
	jfSearchCountStyle = s.Of(
		s.FontSize(theme.FontSizeMicro),
		s.FontFeatures("tnum"),
		s.TextColor(theme.TextMuted),
		s.SingleLine(true),
		s.NoShrink(true),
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
	jfTreeRowCommonStyle = s.Of(
		s.Width(s.Fill),
		s.Height(theme.BtnHeightCompact),
		s.Direction(s.Horizontal),
		s.Align(s.Center),
		s.Gap(theme.SpaceXS),
		s.Padding(0, theme.SpaceSM),
		s.Radius(theme.RadiusSM),
		s.BorderWidth(1),
		s.BorderColor(s.Transparent),
	)
	jfTreeRowBaseStyle = s.Of(
		jfTreeRowCommonStyle,
		s.Background(s.Transparent),
		s.Hover(s.Background(theme.BgHover)),
	)
	jfTreeRowSelectedStyle = s.Of(
		jfTreeRowCommonStyle,
		s.Background(theme.BgSelected),
	)
	jfTreeRowMatchStyle = s.Of(
		jfTreeRowCommonStyle,
		s.Background(theme.BgSearchMatch),
		s.Hover(s.BorderColor(theme.BorderControl)),
	)
	jfTreeRowMatchCurrentStyle = s.Of(
		jfTreeRowCommonStyle,
		s.Background(theme.BgSearchMatchCurrent),
		s.BorderColor(theme.BorderSearchMatchCurrent),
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
	jfSpanKeyStyle     = s.Of(s.TextColor(theme.SyntaxKey), s.FontWeight(s.Medium))
	jfSpanStringStyle  = s.Of(s.TextColor(theme.SyntaxString))
	jfSpanNumberStyle  = s.Of(s.TextColor(theme.SyntaxNumber))
	jfSpanBoolStyle    = s.Of(s.TextColor(theme.SyntaxBool), s.FontWeight(s.Medium))
	jfSpanNullStyle    = s.Of(s.TextColor(theme.SyntaxNull), s.Italic(true))
	jfSpanPunctStyle   = s.Of(s.TextColor(theme.TextMuted))
	jfSpanPreviewStyle = s.Of(s.TextColor(theme.TextMuted))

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

	// Compact bottom node inspector (shown alongside raw JSON editor).
	jfCompactInspectorStyle = s.Of(
		s.Width(s.Fill),
		s.Padding(theme.SpaceXS, theme.SpaceSM),
		s.Gap(theme.Space2XS),
		s.Radius(theme.RadiusSM),
		s.Background(theme.BgResultField),
		s.BorderWidth(1),
		s.BorderColor(theme.BorderSubtle),
		s.NoShrink(true),
	)
	jfInspectorRowStyle = s.Of(
		s.Width(s.Fill),
		s.Height(theme.IconBtnSizeMini),
		s.Direction(s.Horizontal),
		s.Align(s.Center),
		s.Gap(theme.SpaceSM),
	)
	jfInspectorLabelStyle = s.Of(
		s.FontSize(theme.FontSizeMicro),
		s.FontWeight(s.Medium),
		s.TextColor(theme.TextMuted),
		s.SingleLine(true),
		s.NoShrink(true),
	)
	jfInspectorCellStyle = s.Of(
		s.Width(0),
		s.Height(theme.IconBtnSizeMini),
		s.Direction(s.Horizontal),
		s.Align(s.Center),
		s.Gap(theme.SpaceXS),
	)
	jfInspectorKeyCellStyle   = s.Of(jfInspectorCellStyle, s.Grow(2))
	jfInspectorValueCellStyle = s.Of(jfInspectorCellStyle, s.Grow(3))
	jfInspectorDividerStyle   = s.Of(
		s.Width(1),
		s.Height(theme.SpaceXL),
		s.Background(theme.BorderDivider),
		s.NoShrink(true),
	)
	jfInspectorMonoBaseStyle = s.Of(
		s.Width(0),
		s.Grow(1),
		s.Font("monospace"),
		s.FontSize(theme.FontSizeMeta),
		s.FontFeatures("tnum"),
		s.SingleLine(true),
		s.MaxLines(1),
		s.Ellipsis("…"),
	)
	jfInspectorPathTextStyle  = s.Of(jfInspectorMonoBaseStyle, s.TextColor(theme.TextPrimary))
	jfInspectorKeyTextStyle   = s.Of(jfInspectorMonoBaseStyle, s.TextColor(theme.SyntaxKey), s.FontWeight(s.Medium))
	jfInspectorMutedTextStyle = s.Of(jfInspectorMonoBaseStyle, s.TextColor(theme.TextMuted))

	// Side inspector card styles (JSON-handle pure-tree mode when input is collapsed).
	jfSideFieldGroupStyle = s.Of(
		s.Width(s.Fill),
		s.Gap(theme.SpaceXS),
		s.NoShrink(true),
	)
	jfSideValueGroupStyle = s.Of(
		s.Width(s.Fill),
		s.Height(0),
		s.Grow(1),
		s.Gap(theme.SpaceXS),
	)
	jfSideFieldHeaderStyle = s.Of(
		s.Width(s.Fill),
		s.Height(theme.IconBtnSizeMini),
		s.Direction(s.Horizontal),
		s.Align(s.Center),
		s.Justify(s.SpaceBetween),
		s.Gap(theme.SpaceSM),
		s.NoShrink(true),
	)
	jfSideFieldLabelStyle = s.Of(
		s.FontSize(theme.FontSizeMicro),
		s.FontWeight(s.Semibold),
		s.TextColor(theme.TextMuted),
		s.NoShrink(true),
	)
	jfSideFieldBoxStyle = s.Of(
		s.Width(s.Fill),
		s.Padding(theme.SpaceSM, theme.SpaceMD),
		s.Radius(theme.RadiusSM),
		s.Background(theme.BgResultField),
		s.BorderWidth(1),
		s.BorderColor(theme.BorderSubtle),
	)
	jfSideFieldTextStyle = s.Of(
		s.Width(s.Fill),
		s.Font("monospace"),
		s.FontSize(theme.FontSizeMeta),
		s.FontFeatures("tnum"),
		s.TextColor(theme.TextPrimary),
	)
	jfSideFieldKeyStyle   = s.Of(jfSideFieldTextStyle, s.TextColor(theme.SyntaxKey), s.FontWeight(s.Medium))
	jfSideFieldMutedStyle = s.Of(jfSideFieldTextStyle, s.TextColor(theme.TextMuted))
	jfSideValueBoxStyle   = s.Of(
		s.Width(s.Fill),
		s.Height(0),
		s.Grow(1),
		s.Padding(theme.SpaceSM, theme.SpaceMD),
		s.Radius(theme.RadiusSM),
		s.Background(theme.BgResultField),
		s.BorderWidth(1),
		s.BorderColor(theme.BorderSubtle),
		s.Overflow(s.Scroll),
	)
	jfSideValueTextBaseStyle = s.Of(
		s.Width(s.Fill),
		s.Font("monospace"),
		s.FontSize(theme.FontSizeMeta),
		s.FontFeatures("tnum"),
	)
)

func sideValueKindColorStyle(kind NodeKind) s.Attr {
	switch kind {
	case KindString:
		return jfSpanStringStyle
	case KindNumber:
		return jfSpanNumberStyle
	case KindBool:
		return jfSpanBoolStyle
	case KindNull:
		return jfSpanNullStyle
	default:
		return s.TextColor(theme.TextPrimary)
	}
}

func valueKindColorStyle(kind NodeKind) s.Attr {
	switch kind {
	case KindString:
		return jfSpanStringStyle
	case KindNumber:
		return jfSpanNumberStyle
	case KindBool:
		return jfSpanBoolStyle
	case KindNull:
		return jfSpanNullStyle
	default:
		return s.TextColor(theme.TextSecondary)
	}
}

// BuildRowSpans constructs syntax-colored text spans for one TreeRow using theme tokens.
func BuildRowSpans(row TreeRow) []ui.Span {
	spans := make([]ui.Span, 0, 5)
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
		if row.Collapsed && row.CollapsedPreview != "" {
			spans = append(spans, ui.Span{
				Text:  "  " + row.CollapsedPreview,
				Style: jfSpanPreviewStyle,
			})
		}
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

func formatKeyDisplay(n *Node) string {
	if n == nil {
		return ""
	}
	if n.IsObjEntry {
		if n.Key == "" {
			return `""`
		}
		return n.Key
	}
	if n.IsArrElem {
		return fmt.Sprintf("[%d]", n.Index)
	}
	return "—"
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

func renderMiniIconButton(icon *ui.SVG, label string, tooltip any, disabled func() bool, onClick func()) {
	btn := ui.ButtonBase().
		Label(label).
		Style(theme.IconButtonMiniStyle).
		OnClick(onClick)
	if disabled != nil {
		btn.Disabled(disabled)
	}
	switch tip := tooltip.(type) {
	case string:
		btn.Tooltip(tip)
	case func() string:
		btn.Tooltip(tip)
	}
	btn.Children(func() {
		ui.Icon(icon).Style(theme.IconButtonMiniGlyphStyle)
	})
}

// RenderView renders the interactive JSON formatter & virtualized tree view panel.
func (f *Feature) RenderView(host feature.ViewHost) {
	c := ui.Current()

	initialText := ""
	if host.InitialInput != nil && host.InitialInput.Kind == feature.InputText {
		initialText = strings.TrimSpace(host.InitialInput.Text)
	}

	var (
		initDoc          *Document
		initCollapsed    map[int]bool
		initRows         []TreeRow
		initErrMsg       string
		initErrSnip      string
		initSelID        = -1
		initSelPath      string
		initSelHasKey   bool
		initSelKeyText  string
		initSelTypeMeta string
		initSelValPrev  string
		initSelKind     = KindNull
		initCanExpand   bool
		initCanCollapse bool
		initPending     bool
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
				root := out.doc.Root
				initSelID = root.ID
				initSelPath = root.Path
				initSelHasKey = root.IsObjEntry
				initSelKeyText = formatKeyDisplay(root)
				initSelTypeMeta = NodeTypeSummary(root)
				initSelValPrev = CompactValuePreview(root, 96)
				initSelKind = root.Kind
				if HasExpandableContainers(root) {
					initCanExpand = HasCollapsedContainers(root, initCollapsed)
					initCanCollapse = !IsAllCollapsed(root, initCollapsed)
				}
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
	selectedKeyText := ui.NewSignal(initSelKeyText)
	selectedTypeMeta := ui.NewSignal(initSelTypeMeta)
	selectedValuePreview := ui.NewSignal(initSelValPrev)
	selectedValueFull := ui.NewSignal("")
	selectedValueTruncated := ui.NewSignal(false)
	selectedKind := ui.NewSignal(initSelKind)
	canExpandAll := ui.NewSignal(initCanExpand)
	canCollapseAll := ui.NewSignal(initCanCollapse)
	copyCompact := ui.NewSignal(false)
	showInput := ui.NewSignal(true)

	searchOpen := ui.NewSignal(false)
	searchQuery := ui.NewSignal("")
	searchMatches := ui.NewSignalFunc([]int(nil), slices.Equal)
	searchMatchSet := ui.NewSignalFunc(map[int]bool(nil), nil)
	searchIdx := ui.NewSignal(-1)
	currentMatchID := ui.NewMemo(func() int {
		active := searchOpen.Get()
		matches := searchMatches.Get()
		idx := searchIdx.Get()
		if !active || idx < 0 || idx >= len(matches) {
			return -1
		}
		return matches[idx]
	})

	setSearchMatches := func(matches []int) {
		if slices.Equal(searchMatches.Peek(), matches) {
			return
		}
		searchMatches.Set(matches)
		if len(matches) == 0 {
			searchMatchSet.Set(nil)
			return
		}
		set := make(map[int]bool, len(matches))
		for _, id := range matches {
			set[id] = true
		}
		searchMatchSet.Set(set)
	}

	collapsed := initCollapsed
	var activeTreeList *ui.ListElement[TreeRow, int]

	runner := async.NewRunner(nil)
	var (
		cancelDebounce  func()
		cancelInitTimer func()
	)

	ui.OnCleanup(func() {
		runner.Close()
		if cancelDebounce != nil {
			cancelDebounce()
		}
		if cancelInitTimer != nil {
			cancelInitTimer()
		}
	})

	syncTreeActions := func(doc *Document) {
		if doc == nil || doc.Root == nil || !HasExpandableContainers(doc.Root) {
			canExpandAll.Set(false)
			canCollapseAll.Set(false)
			return
		}
		canExpandAll.Set(HasCollapsedContainers(doc.Root, collapsed))
		canCollapseAll.Set(!IsAllCollapsed(doc.Root, collapsed))
	}

	syncSideValue := func(n *Node) {
		if n == nil {
			selectedValueFull.Set("")
			selectedValueTruncated.Set(false)
			return
		}
		full, trunc := FormatNodeValuePreview(n, maxSideInspectorPreviewBytes)
		selectedValueFull.Set(full)
		selectedValueTruncated.Set(trunc)
	}

	syncSelectedNode := func(doc *Document, nodeID int) {
		var n *Node
		if doc != nil {
			n = doc.NodeByID(nodeID)
		}
		if n == nil {
			selectedPath.Set("")
			selectedHasKey.Set(false)
			selectedKeyText.Set("")
			selectedTypeMeta.Set("")
			selectedValuePreview.Set("")
			selectedValueFull.Set("")
			selectedValueTruncated.Set(false)
			selectedKind.Set(KindNull)
			return
		}
		selectedPath.Set(n.Path)
		selectedHasKey.Set(n.IsObjEntry)
		selectedKeyText.Set(formatKeyDisplay(n))
		selectedTypeMeta.Set(NodeTypeSummary(n))
		selectedValuePreview.Set(CompactValuePreview(n, 96))
		selectedKind.Set(n.Kind)
		if !showInput.Peek() {
			syncSideValue(n)
		}
	}

	scrollToNodeID := func(nodeID int) {
		if activeTreeList == nil {
			return
		}
		rows := visibleRows.Peek()
		for i, r := range rows {
			if r.NodeID == nodeID {
				activeTreeList.ScrollTo(i, s.Center)
				return
			}
		}
	}

	rebuildVisible := func() {
		doc := docSig.Peek()
		if doc == nil || doc.Root == nil {
			visibleRows.Set(nil)
			syncTreeActions(nil)
			return
		}
		rows := Flatten(doc.Root, collapsed)
		visibleRows.Set(rows)
		syncTreeActions(doc)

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
			syncSelectedNode(doc, rows[0].NodeID)
		}
	}

	selectNodeID := func(nodeID int, scroll bool) {
		doc := docSig.Peek()
		if doc == nil {
			return
		}
		selectedID.Set(nodeID)
		syncSelectedNode(doc, nodeID)
		if scroll {
			scrollToNodeID(nodeID)
		}
	}

	selectNode := func(row TreeRow) {
		selectNodeID(row.NodeID, false)
	}

	focusMatchAt := func(idx int) {
		matches := searchMatches.Peek()
		doc := docSig.Peek()
		if doc == nil || len(matches) == 0 {
			searchIdx.Set(-1)
			return
		}
		if idx < 0 {
			idx = len(matches) - 1
		} else if idx >= len(matches) {
			idx = 0
		}
		searchIdx.Set(idx)
		targetID := matches[idx]
		if ExpandAncestors(doc, targetID, collapsed) {
			rebuildVisible()
		}
		selectNodeID(targetID, true)
	}

	runSearch := func(q string, jump bool) {
		doc := docSig.Peek()
		if doc == nil || strings.TrimSpace(q) == "" {
			setSearchMatches(nil)
			searchIdx.Set(-1)
			return
		}
		matches := SearchNodes(doc, q, maxSearchMatches)
		setSearchMatches(matches)
		if len(matches) == 0 {
			searchIdx.Set(-1)
			return
		}
		if jump {
			focusMatchAt(0)
		} else {
			searchIdx.Set(0)
		}
	}

	applyParseOutput := func(out parseOutput) {
		parsing.Set(false)
		if out.err != nil {
			docSig.Set(nil)
			collapsed = nil
			visibleRows.Set(nil)
			selectedID.Set(-1)
			syncSelectedNode(nil, -1)
			syncTreeActions(nil)
			setSearchMatches(nil)
			searchIdx.Set(-1)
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
			syncSelectedNode(nil, -1)
			syncTreeActions(nil)
			setSearchMatches(nil)
			searchIdx.Set(-1)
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
			syncSelectedNode(nil, -1)
			syncTreeActions(nil)
			setSearchMatches(nil)
			searchIdx.Set(-1)
			return
		}
		docSig.Set(out.doc)
		collapsed = out.collapsed
		visibleRows.Set(out.rows)
		syncTreeActions(out.doc)
		selectedID.Set(out.doc.Root.ID)
		syncSelectedNode(out.doc, out.doc.Root.ID)
		if searchOpen.Peek() && strings.TrimSpace(searchQuery.Peek()) != "" {
			runSearch(searchQuery.Peek(), false)
		} else {
			setSearchMatches(nil)
			searchIdx.Set(-1)
		}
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

	toggleInputPane := func() {
		next := !showInput.Peek()
		showInput.Set(next)
		if !next {
			if doc := docSig.Peek(); doc != nil {
				syncSideValue(doc.NodeByID(selectedID.Peek()))
			}
		}
	}

	toggleSearch := func() {
		if docSig.Peek() == nil {
			return
		}
		next := !searchOpen.Peek()
		searchOpen.Set(next)
		if !next {
			searchQuery.Set("")
			setSearchMatches(nil)
			searchIdx.Set(-1)
		}
	}

	closeSearch := func() {
		searchOpen.Set(false)
		searchQuery.Set("")
		setSearchMatches(nil)
		searchIdx.Set(-1)
	}

	jumpSearch := func(delta int) {
		matches := searchMatches.Peek()
		if len(matches) == 0 {
			return
		}
		cur := searchIdx.Peek()
		if cur < 0 {
			focusMatchAt(0)
			return
		}
		focusMatchAt(cur + delta)
	}

	moveTreeSelection := func(delta int) {
		rows := visibleRows.Peek()
		if len(rows) == 0 {
			return
		}
		curID := selectedID.Peek()
		curIdx := -1
		for i, r := range rows {
			if r.NodeID == curID {
				curIdx = i
				break
			}
		}
		nextIdx := curIdx + delta
		if curIdx < 0 {
			nextIdx = 0
		} else if nextIdx < 0 {
			nextIdx = 0
		} else if nextIdx >= len(rows) {
			nextIdx = len(rows) - 1
		}
		selectNodeID(rows[nextIdx].NodeID, true)
	}

	handleTreeRight := func() {
		doc := docSig.Peek()
		if doc == nil {
			return
		}
		n := doc.NodeByID(selectedID.Peek())
		if n == nil || len(n.Children) == 0 {
			return
		}
		if collapsed != nil && collapsed[n.ID] {
			delete(collapsed, n.ID)
			rebuildVisible()
			return
		}
		selectNodeID(n.Children[0].ID, true)
	}

	handleTreeLeft := func() {
		doc := docSig.Peek()
		if doc == nil {
			return
		}
		n := doc.NodeByID(selectedID.Peek())
		if n == nil {
			return
		}
		if len(n.Children) > 0 && (collapsed == nil || !collapsed[n.ID]) {
			if collapsed == nil {
				collapsed = make(map[int]bool)
			}
			collapsed[n.ID] = true
			rebuildVisible()
			return
		}
		if n.ParentID >= 0 {
			selectNodeID(n.ParentID, true)
		}
	}

	openSearch := func() {
		if docSig.Peek() == nil {
			return
		}
		searchOpen.Set(true)
	}

	ui.Shortcut(0, ui.KeyDown, func() { moveTreeSelection(1) })
	ui.Shortcut(0, ui.KeyUp, func() { moveTreeSelection(-1) })
	ui.Shortcut(0, ui.KeyRight, handleTreeRight)
	ui.Shortcut(0, ui.KeyLeft, handleTreeLeft)
	ui.Shortcut(ui.Cmd, ui.KeyF, openSearch)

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
		toast.Show(c, "已复制")
	}

	copyNodeText := func(label, text string) {
		if f.copyText != nil {
			_ = f.copyText(text)
		}
		toast.Show(c, label)
	}

	copySelectedPath := func() {
		p := selectedPath.Peek()
		if p == "" {
			return
		}
		copyNodeText("已复制路径", p)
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
		copyNodeText("已复制 Key", key)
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
		copyNodeText("已复制 Value", val)
	}

	clearAll := func() {
		runner.Cancel()
		if cancelDebounce != nil {
			cancelDebounce()
			cancelDebounce = nil
		}
		lastRaw = ""
		copyCompact.Set(false)
		closeSearch()
		rawText.Set("")
		applyParseOutput(parseOutput{})
	}

	// Keep selected node inspector signals synchronized when list selection changes via keyboard or click.
	lastSelID := initSelID
	ui.Watch(selectedID.Get, func(next, _ int) {
		if next == lastSelID {
			return
		}
		lastSelID = next
		syncSelectedNode(docSig.Peek(), next)
	})

	// Watch rawText edits after initial mount.
	ui.Watch(rawText.Get, func(next, _ string) {
		if next == lastRaw {
			return
		}
		lastRaw = next
		copyCompact.Set(false)
		scheduleParse(next)
	})

	// Watch searchQuery edits after initial mount.
	lastSearchQuery := ""
	ui.Watch(searchQuery.Get, func(next, _ string) {
		if next == lastSearchQuery {
			return
		}
		lastSearchQuery = next
		runSearch(next, true)
	})

	// Bridge top search bar input or paste into rawText so pasting immediately after opening works.
	if host.SetPasteHandler != nil {
		host.SetPasteHandler(func() {
			pasted := c.Clipboard().Text()
			if strings.TrimSpace(pasted) == "" {
				return
			}
			copyCompact.Set(false)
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

	copyKeyTooltip := func() string {
		if selectedHasKey.Get() {
			return "复制 Key"
		}
		return "当前节点无 Key"
	}

	renderTreeRow := func(row TreeRow, r ui.ListRow) {
		ui.Row().
			Label(row.Path).
			Style(s.Dynamic(func() s.Attr {
				active := searchOpen.Get()
				curID := currentMatchID.Get()
				matchSet := searchMatchSet.Get()
				selected := r.Selected()
				if active && curID >= 0 && row.NodeID == curID {
					return jfTreeRowMatchCurrentStyle
				}
				if active && matchSet[row.NodeID] {
					return jfTreeRowMatchStyle
				}
				if selected {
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

	renderCompactInspector := func() {
		ui.Column().Label("节点详情").Style(jfCompactInspectorStyle).Children(func() {
			// Row 1: full-width Path + inline copy icon button
			ui.Row().Style(jfInspectorRowStyle).Children(func() {
				ui.Text("Path").Style(jfInspectorLabelStyle)
				ui.Text(selectedPath).Label("节点路径").Style(jfInspectorPathTextStyle)
				renderMiniIconButton(
					copyIcon,
					"复制路径",
					"复制路径",
					func() bool { return selectedPath.Get() == "" },
					copySelectedPath,
				)
			})
			// Row 2: Key cell + Value cell side-by-side, each with its inline copy icon button
			ui.Row().Style(jfInspectorRowStyle).Children(func() {
				ui.Row().Style(jfInspectorKeyCellStyle).Children(func() {
					ui.Text("Key").Style(jfInspectorLabelStyle)
					ui.Text(selectedKeyText).Label("节点 Key").Style(s.Dynamic(func() s.Attr {
						if selectedHasKey.Get() {
							return jfInspectorKeyTextStyle
						}
						return jfInspectorMutedTextStyle
					}))
					renderMiniIconButton(
						copyIcon,
						"复制 Key",
						copyKeyTooltip,
						func() bool { return !selectedHasKey.Get() },
						copySelectedKey,
					)
				})
				ui.Box().Style(jfInspectorDividerStyle)
				ui.Row().Style(jfInspectorValueCellStyle).Children(func() {
					ui.Text("Value").Tooltip(selectedTypeMeta).Style(jfInspectorLabelStyle)
					ui.Text(selectedValuePreview).
						Label("节点 Value").
						Tooltip(selectedTypeMeta).
						Style(jfInspectorMonoBaseStyle, s.Dynamic(func() s.Attr {
							return valueKindColorStyle(selectedKind.Get())
						}))
					renderMiniIconButton(
						copyIcon,
						"复制 Value",
						func() string {
							if meta := selectedTypeMeta.Get(); meta != "" {
								return "复制 Value（" + meta + "）"
							}
							return "复制 Value"
						},
						func() bool { return selectedPath.Get() == "" },
						copySelectedValue,
					)
				})
			})
		})
	}

	renderSideInspectorCard := func() {
		ui.Column().Label("节点详情面板").Style(jfSideInspectorCardStyle).Children(func() {
			ui.Row().Style(jfCardHeaderStyle).Children(func() {
				ui.Text("节点详情").Style(jfCardTitleStyle)
				ui.Text(selectedTypeMeta).Label("节点类型详情").Style(jfMetaHintStyle)
			})
			ui.Show(func() bool { return selectedPath.Get() != "" }, func() {
				// Path block
				ui.Column().Style(jfSideFieldGroupStyle).Children(func() {
					ui.Row().Style(jfSideFieldHeaderStyle).Children(func() {
						ui.Text("Path").Style(jfSideFieldLabelStyle)
						renderMiniIconButton(
							copyIcon,
							"复制路径",
							"复制路径",
							func() bool { return selectedPath.Get() == "" },
							copySelectedPath,
						)
					})
					ui.Box().Style(jfSideFieldBoxStyle).Children(func() {
						ui.Text(selectedPath).Label("节点路径").Style(jfSideFieldTextStyle).Selectable()
					})
				})

				// Key block
				ui.Column().Style(jfSideFieldGroupStyle).Children(func() {
					ui.Row().Style(jfSideFieldHeaderStyle).Children(func() {
						ui.Text("Key").Style(jfSideFieldLabelStyle)
						renderMiniIconButton(
							copyIcon,
							"复制 Key",
							copyKeyTooltip,
							func() bool { return !selectedHasKey.Get() },
							copySelectedKey,
						)
					})
					ui.Box().Style(jfSideFieldBoxStyle).Children(func() {
						ui.Text(selectedKeyText).Label("节点 Key").Style(s.Dynamic(func() s.Attr {
							if selectedHasKey.Get() {
								return jfSideFieldKeyStyle
							}
							return jfSideFieldMutedStyle
						})).Selectable()
					})
				})

				// Value block (scrollable multi-line)
				ui.Column().Style(jfSideValueGroupStyle).Children(func() {
					ui.Row().Style(jfSideFieldHeaderStyle).Children(func() {
						ui.Row().Style(jfIconGroupStyle).Children(func() {
							ui.Text("Value").Style(jfSideFieldLabelStyle)
							ui.Show(selectedValueTruncated.Get, func() {
								ui.Text("已截断预览").Style(jfMetaHintStyle)
							})
						})
						renderMiniIconButton(
							copyIcon,
							"复制 Value",
							"复制 Value",
							func() bool { return selectedPath.Get() == "" },
							copySelectedValue,
						)
					})
					ui.Box().Style(jfSideValueBoxStyle).Children(func() {
						ui.Text(selectedValueFull).Label("节点 Value").Style(jfSideValueTextBaseStyle, s.Dynamic(func() s.Attr {
							return sideValueKindColorStyle(selectedKind.Get())
						})).Selectable()
					})
				})
			}, func() {
				ui.Column().Style(jfPlaceholderBoxStyle).Children(func() {
					ui.Text("选中树形节点查看 Path / Key / Value").Style(jfPlaceholderTextStyle)
				})
			})
		})
	}

	ui.Column().Style(jfPanelStyle).Children(func() {
		// Top action toolbar: keep high-signal text buttons for Format/Minify/Primary Copy,
		// and use monochrome SVG icon buttons with tooltips for universal actions.
		ui.Row().Style(jfToolbarStyle).Children(func() {
			ui.Row().Style(jfBtnGroupStyle).Children(func() {
				ui.Button("格式化").
					Label("格式化 JSON").
					Tooltip("格式化 JSON（2 空格缩进）").
					Disabled(func() bool { return strings.TrimSpace(rawText.Get()) == "" }).
					Style(theme.ButtonSecondaryCompactStyle).
					OnClick(func() { applyFormat(false) })
				ui.Button("压缩").
					Label("压缩 JSON").
					Tooltip("压缩为单行 JSON").
					Disabled(func() bool { return strings.TrimSpace(rawText.Get()) == "" }).
					Style(theme.ButtonSecondaryCompactStyle).
					OnClick(func() { applyFormat(true) })

				ui.Box().Style(jfToolbarDividerStyle)

				ui.Row().Style(jfIconGroupStyle).Children(func() {
					ui.ButtonBase().
						Label("展开全部节点").
						Tooltip(func() string {
							if docSig.Get() == nil {
								return "展开全部节点"
							}
							if !canExpandAll.Get() {
								return "全部节点已展开"
							}
							return "展开全部节点"
						}).
						Disabled(func() bool { return !canExpandAll.Get() }).
						Style(theme.IconButtonCompactStyle).
						OnClick(expandAll).
						Children(func() {
							ui.Icon(expandAllIcon).Style(theme.IconButtonGlyphStyle)
						})

					ui.ButtonBase().
						Label("折叠全部节点").
						Tooltip(func() string {
							if docSig.Get() == nil {
								return "折叠全部节点"
							}
							if !canCollapseAll.Get() {
								return "全部节点已折叠"
							}
							return "折叠全部节点"
						}).
						Disabled(func() bool { return !canCollapseAll.Get() }).
						Style(theme.IconButtonCompactStyle).
						OnClick(collapseAll).
						Children(func() {
							ui.Icon(collapseAllIcon).Style(theme.IconButtonGlyphStyle)
						})

					ui.ButtonBase().
						Label("搜索节点").
						Tooltip(func() string {
							if searchOpen.Get() {
								return "关闭节点搜索"
							}
							return "搜索节点（Key / Value）"
						}).
						Disabled(func() bool { return docSig.Get() == nil }).
						Style(theme.IconButtonCompactStyle, s.Dynamic(func() s.Attr {
							if searchOpen.Get() {
								return theme.IconButtonCompactActiveStyle
							}
							return s.Attr{}
						})).
						OnClick(toggleSearch).
						Children(func() {
							ui.Icon(searchIcon).Style(theme.IconButtonGlyphStyle)
						})

					ui.ButtonBase().
						Label("切换输入区").
						Tooltip(func() string {
							if showInput.Get() {
								return "收起输入区（纯树形 + 侧边详情）"
							}
							return "显示输入区"
						}).
						Style(theme.IconButtonCompactStyle, s.Dynamic(func() s.Attr {
							if !showInput.Get() {
								return theme.IconButtonCompactActiveStyle
							}
							return s.Attr{}
						})).
						OnClick(toggleInputPane).
						Children(func() {
							ui.Icon(panelLeftIcon).Style(theme.IconButtonGlyphStyle)
						})
				})
			})

			ui.Row().Style(jfBtnGroupStyle).Children(func() {
				ui.ButtonBase().
					Label("清空输入").
					Tooltip("清空输入").
					Disabled(func() bool { return strings.TrimSpace(rawText.Get()) == "" }).
					Style(theme.IconButtonDangerCompactStyle).
					OnClick(clearAll).
					Children(func() {
						ui.Icon(trashIcon).Style(theme.IconButtonGlyphStyle)
					})
				ui.PrimaryButton(func() string {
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

		// Main split columns:
		//   - Default: [Input Card] | [Tree Card + Compact Path/Key/Value Inspector]
		//   - Pure-Tree (input collapsed): [Tree Card] | [JSON-handle Side Inspector Card]
		ui.Row().Style(jfColumnsStyle).Children(func() {
			ui.Show(showInput.Get, func() {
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
			})

			// Tree card stays mounted across input-pane toggles to preserve scroll position.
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

				ui.Show(searchOpen.Get, func() {
					ui.Row().Label("节点搜索栏").Style(jfSearchBarStyle).Children(func() {
						ui.TextInput(searchQuery).
							Placeholder("搜索 Key 或 Value…").
							OnSubmit(func() { jumpSearch(1) }).
							Label("搜索节点输入").
							Style(jfSearchInputStyle)
						ui.Text(func() string {
							q := strings.TrimSpace(searchQuery.Get())
							if q == "" {
								return ""
							}
							matches := searchMatches.Get()
							if len(matches) == 0 {
								return "无匹配"
							}
							idx := searchIdx.Get()
							if idx < 0 {
								idx = 0
							}
							return fmt.Sprintf("%d/%d", idx+1, len(matches))
						}).Label("搜索匹配计数").Style(jfSearchCountStyle)
						renderMiniIconButton(
							chevronUpIcon,
							"上一处匹配",
							"上一处匹配",
							func() bool { return len(searchMatches.Get()) == 0 },
							func() { jumpSearch(-1) },
						)
						renderMiniIconButton(
							chevronDownIcon,
							"下一处匹配",
							"下一处匹配",
							func() bool { return len(searchMatches.Get()) == 0 },
							func() { jumpSearch(1) },
						)
						renderMiniIconButton(
							closeIcon,
							"关闭搜索",
							"关闭搜索",
							nil,
							closeSearch,
						)
					})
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
							activeTreeList = treeList
							ui.OnCleanup(func() {
								if activeTreeList == treeList {
									activeTreeList = nil
								}
							})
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

				ui.Show(func() bool { return showInput.Get() && selectedPath.Get() != "" }, renderCompactInspector)
			})

			ui.Show(func() bool { return !showInput.Get() }, renderSideInspectorCard)
		})
	})
}
