package jsonformatfeature

import (
	"fmt"
	"strconv"
	"strings"
)

const (
	// AutoCollapseDepth2Threshold automatically collapses containers at depth >= 2
	// once a document exceeds this node count, keeping medium/large JSON snappy.
	AutoCollapseDepth2Threshold = 500
	// AutoCollapseDepth1Threshold automatically collapses containers at depth >= 1
	// once a document exceeds this node count so very large JSON renders instantly.
	AutoCollapseDepth1Threshold = 5000

	// maxValuePreviewRunes bounds single-row value text so extremely long strings
	// do not incur heavy text shaping in a single virtualized list row.
	maxValuePreviewRunes = 160

	// Collapsed inline preview bounds keep Flatten O(1) per collapsed container.
	maxCollapsedPreviewItems = 3
	maxCollapsedPreviewRunes = 64
	maxCollapsedScalarRunes  = 18
	maxSearchMatches         = 500
)

// TreeRow is a flattened, comparable representation of one visible node in the
// virtualized JSON tree view. Value equality lets ui.List reuse unchanged rows
// and remake only rows whose collapse state or content changed.
type TreeRow struct {
	NodeID           int
	Depth            int
	Kind             NodeKind
	Key              string
	Index            int
	IsObjEntry       bool
	IsArrElem        bool
	Path             string
	ValueText        string
	CollapsedPreview string
	ChildCount       int
	HasChildren      bool
	Collapsed        bool
}

// DefaultCollapsed computes the initial collapsed node set based on document size.
func DefaultCollapsed(doc *Document) map[int]bool {
	if doc == nil || doc.Root == nil || doc.TotalNodes <= AutoCollapseDepth2Threshold {
		return nil
	}
	minDepth := 2
	if doc.TotalNodes > AutoCollapseDepth1Threshold {
		minDepth = 1
	}
	collapsed := make(map[int]bool)
	markCollapsedFromDepth(doc.Root, minDepth, collapsed)
	if len(collapsed) == 0 {
		return nil
	}
	return collapsed
}

func markCollapsedFromDepth(n *Node, minDepth int, out map[int]bool) {
	if n == nil || len(n.Children) == 0 {
		return
	}
	if n.Depth >= minDepth {
		out[n.ID] = true
		return
	}
	for _, ch := range n.Children {
		markCollapsedFromDepth(ch, minDepth, out)
	}
}

// HasExpandableContainers reports whether root contains any non-empty object or array.
func HasExpandableContainers(root *Node) bool {
	return root != nil && len(root.Children) > 0
}

// HasCollapsedContainers reports whether any expandable container in root is currently collapsed.
func HasCollapsedContainers(root *Node, collapsed map[int]bool) bool {
	if root == nil || len(collapsed) == 0 {
		return false
	}
	var walk func(n *Node) bool
	walk = func(n *Node) bool {
		if len(n.Children) == 0 {
			return false
		}
		if collapsed[n.ID] {
			return true
		}
		for _, ch := range n.Children {
			if walk(ch) {
				return true
			}
		}
		return false
	}
	return walk(root)
}

// IsAllCollapsed reports whether every container that CollapseAll would fold is already collapsed.
func IsAllCollapsed(root *Node, collapsed map[int]bool) bool {
	if root == nil || len(root.Children) == 0 {
		return false
	}
	if len(collapsed) == 0 {
		return false
	}
	if collapsed[root.ID] {
		return true
	}
	hasNestedContainer := false
	allNestedCollapsed := true
	var walk func(n *Node)
	walk = func(n *Node) {
		for _, ch := range n.Children {
			if len(ch.Children) > 0 {
				hasNestedContainer = true
				if !collapsed[ch.ID] {
					allNestedCollapsed = false
					return
				}
			}
		}
	}
	walk(root)
	if !hasNestedContainer {
		return collapsed[root.ID]
	}
	return allNestedCollapsed
}

// ExpandAncestors clears collapsed state on all ancestors of nodeID so the node
// becomes visible in Flatten. Returns true if any ancestor was expanded.
func ExpandAncestors(doc *Document, nodeID int, collapsed map[int]bool) bool {
	if doc == nil || len(collapsed) == 0 {
		return false
	}
	cur := doc.NodeByID(nodeID)
	if cur == nil {
		return false
	}
	changed := false
	for cur.ParentID >= 0 {
		parent := doc.NodeByID(cur.ParentID)
		if parent == nil {
			break
		}
		if collapsed[parent.ID] {
			delete(collapsed, parent.ID)
			changed = true
		}
		cur = parent
	}
	return changed
}

// SearchNodes finds up to maxMatches node IDs in document order whose object key
// or scalar raw value matches query (case-insensitive substring).
func SearchNodes(doc *Document, query string, maxMatches int) []int {
	if doc == nil {
		return nil
	}
	needle := strings.ToLower(strings.TrimSpace(query))
	if needle == "" {
		return nil
	}
	if maxMatches <= 0 {
		maxMatches = maxSearchMatches
	}
	matches := make([]int, 0, 16)
	for _, n := range doc.Nodes {
		if n == nil {
			continue
		}
		matched := false
		if n.IsObjEntry && strings.Contains(strings.ToLower(n.Key), needle) {
			matched = true
		} else if n.Kind != KindObject && n.Kind != KindArray && strings.Contains(strings.ToLower(n.RawValue), needle) {
			matched = true
		}
		if matched {
			matches = append(matches, n.ID)
			if len(matches) >= maxMatches {
				break
			}
		}
	}
	return matches
}

// CollapseAll returns a collapsed set folding all expandable nested containers
// (keeping root open when nested containers exist, or folding root for flat containers).
func CollapseAll(root *Node) map[int]bool {
	if root == nil || len(root.Children) == 0 {
		return nil
	}
	out := make(map[int]bool)
	var walk func(n *Node)
	walk = func(n *Node) {
		for _, ch := range n.Children {
			if len(ch.Children) > 0 {
				out[ch.ID] = true
				walk(ch)
			}
		}
	}
	walk(root)
	if len(out) == 0 {
		out[root.ID] = true
	}
	return out
}

// Flatten converts the visible portion of root into a flat slice of TreeRows
// for virtualized rendering in ui.List.
func Flatten(root *Node, collapsed map[int]bool) []TreeRow {
	if root == nil {
		return nil
	}
	rows := make([]TreeRow, 0, 64)
	var walk func(n *Node)
	walk = func(n *Node) {
		hasChildren := len(n.Children) > 0
		isCollapsed := hasChildren && collapsed[n.ID]
		row := TreeRow{
			NodeID:      n.ID,
			Depth:       n.Depth,
			Kind:        n.Kind,
			Key:         n.Key,
			Index:       n.Index,
			IsObjEntry:  n.IsObjEntry,
			IsArrElem:   n.IsArrElem,
			Path:        n.Path,
			ChildCount:  len(n.Children),
			HasChildren: hasChildren,
			Collapsed:   isCollapsed,
		}
		if n.Kind != KindObject && n.Kind != KindArray {
			row.ValueText = formatScalarPreview(n.Kind, n.RawValue)
		} else if isCollapsed {
			row.CollapsedPreview = formatCollapsedPreview(n)
		}
		rows = append(rows, row)
		if hasChildren && !isCollapsed {
			for _, ch := range n.Children {
				walk(ch)
			}
		}
	}
	walk(root)
	return rows
}

func formatCollapsedPreview(n *Node) string {
	if n == nil || len(n.Children) == 0 {
		return ""
	}
	limit := min(len(n.Children), maxCollapsedPreviewItems)
	var b strings.Builder
	for i := range limit {
		if i > 0 {
			b.WriteString(", ")
		}
		ch := n.Children[i]
		if n.Kind == KindObject {
			b.WriteString(truncateRunes(ch.Key, maxCollapsedScalarRunes))
			b.WriteString(": ")
		}
		b.WriteString(collapsedChildToken(ch))
		if b.Len() > maxCollapsedPreviewRunes*4 {
			break
		}
	}
	if len(n.Children) > limit {
		b.WriteString(", …")
	}
	return truncateRunes(b.String(), maxCollapsedPreviewRunes)
}

func collapsedChildToken(n *Node) string {
	if n == nil {
		return ""
	}
	switch n.Kind {
	case KindObject:
		if len(n.Children) == 0 {
			return "{}"
		}
		return "{…}"
	case KindArray:
		if len(n.Children) == 0 {
			return "[]"
		}
		return "[…]"
	case KindString:
		return truncateRunes(strconv.Quote(n.RawValue), maxCollapsedScalarRunes)
	case KindNumber, KindBool, KindNull:
		return truncateRunes(n.RawValue, maxCollapsedScalarRunes)
	default:
		return ""
	}
}

// CompactValuePreview formats a single-line summary of any node's value for the
// compact node detail bar.
func CompactValuePreview(n *Node, maxRunes int) string {
	if n == nil {
		return ""
	}
	if maxRunes <= 0 {
		maxRunes = 80
	}
	switch n.Kind {
	case KindObject, KindArray:
		summary := ContainerSummaryText(n.Kind, len(n.Children), len(n.Children) > 0)
		if preview := formatCollapsedPreview(n); preview != "" {
			return truncateRunes(summary+"  "+preview, maxRunes)
		}
		return summary
	case KindString:
		if n.RawValue == "" {
			return `""`
		}
		oneLine := strings.NewReplacer("\r\n", "↵", "\n", "↵", "\r", "↵", "\t", " ").Replace(n.RawValue)
		return truncateRunes(oneLine, maxRunes)
	case KindNumber, KindBool, KindNull:
		return truncateRunes(n.RawValue, maxRunes)
	default:
		return ""
	}
}

func formatScalarPreview(kind NodeKind, raw string) string {
	switch kind {
	case KindString:
		quoted := strconv.Quote(raw)
		return truncateRunes(quoted, maxValuePreviewRunes)
	case KindNumber, KindBool, KindNull:
		return raw
	default:
		return ""
	}
}

func truncateRunes(s string, maxRunes int) string {
	if maxRunes <= 0 || len(s) <= maxRunes {
		return s
	}
	count := 0
	for i := range s {
		if count == maxRunes {
			return s[:i] + "…"
		}
		count++
	}
	return s
}

// ContainerSummaryText formats the count badge/placeholder for an object or array row.
func ContainerSummaryText(kind NodeKind, count int, collapsed bool) string {
	switch kind {
	case KindObject:
		if count == 0 {
			return "{}"
		}
		unit := "keys"
		if count == 1 {
			unit = "key"
		}
		if collapsed {
			return fmt.Sprintf("{…} %d %s", count, unit)
		}
		return fmt.Sprintf("{ %d %s", count, unit)
	case KindArray:
		if count == 0 {
			return "[]"
		}
		unit := "items"
		if count == 1 {
			unit = "item"
		}
		if collapsed {
			return fmt.Sprintf("[…] %d %s", count, unit)
		}
		return fmt.Sprintf("[ %d %s", count, unit)
	default:
		return ""
	}
}

// DocumentSummary returns a concise Chinese status summary for the parsed JSON document.
func DocumentSummary(doc *Document) string {
	if doc == nil || doc.Root == nil {
		return ""
	}
	r := doc.Root
	switch r.Kind {
	case KindObject:
		return fmt.Sprintf("对象 · %d 键 · %d 节点", len(r.Children), doc.TotalNodes)
	case KindArray:
		return fmt.Sprintf("数组 · %d 项 · %d 节点", len(r.Children), doc.TotalNodes)
	case KindString:
		return "字符串"
	case KindNumber:
		return "数字"
	case KindBool:
		return "布尔值"
	case KindNull:
		return "null"
	default:
		return fmt.Sprintf("%d 节点", doc.TotalNodes)
	}
}

// InputStats formats a compact byte-size and line-count label for the raw input box.
func InputStats(raw string) string {
	if strings.TrimSpace(raw) == "" {
		return ""
	}
	lines := strings.Count(raw, "\n") + 1
	n := len(raw)
	switch {
	case n >= 1024*1024:
		return fmt.Sprintf("%.1f MB · %d 行", float64(n)/(1024*1024), lines)
	case n >= 1024:
		return fmt.Sprintf("%.1f KB · %d 行", float64(n)/1024, lines)
	default:
		return fmt.Sprintf("%d B · %d 行", n, lines)
	}
}
