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
)

// TreeRow is a flattened, comparable representation of one visible node in the
// virtualized JSON tree view. Value equality lets ui.List reuse unchanged rows
// and remake only rows whose collapse state or content changed.
type TreeRow struct {
	NodeID      int
	Depth       int
	Kind        NodeKind
	Key         string
	Index       int
	IsObjEntry  bool
	IsArrElem   bool
	Path        string
	ValueText   string
	ChildCount  int
	HasChildren bool
	Collapsed   bool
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
