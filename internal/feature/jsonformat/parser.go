package jsonformatfeature

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

// MaxNestingDepth caps JSON container nesting to guard against stack exhaustion
// on pathological inputs while matching Go's encoding/json safety margin.
const MaxNestingDepth = 1000

// NodeKind classifies a parsed JSON value.
type NodeKind uint8

const (
	KindObject NodeKind = iota
	KindArray
	KindString
	KindNumber
	KindBool
	KindNull
)

// Node is one element in an order-preserving JSON AST.
type Node struct {
	ID         int
	ParentID   int
	Kind       NodeKind
	Key        string
	Index      int
	IsObjEntry bool
	IsArrElem  bool
	Depth      int
	Path       string
	RawValue   string
	Children   []*Node
}

// Document holds a parsed JSON tree and aggregate statistics.
type Document struct {
	Root       *Node
	Nodes      []*Node
	TotalNodes int
	MaxDepth   int
}

// NodeByID returns the node with the given ID, or nil if not found.
func (d *Document) NodeByID(id int) *Node {
	if d == nil || id < 0 {
		return nil
	}
	if id < len(d.Nodes) {
		if n := d.Nodes[id]; n != nil && n.ID == id {
			return n
		}
	}
	return findNodeByID(d.Root, id)
}

func findNodeByID(n *Node, id int) *Node {
	if n == nil {
		return nil
	}
	if n.ID == id {
		return n
	}
	for _, ch := range n.Children {
		if found := findNodeByID(ch, id); found != nil {
			return found
		}
	}
	return nil
}

// NodeKey returns the raw unquoted key of an object entry node.
// Array elements and the document root have no key and return ("", false).
func NodeKey(n *Node) (string, bool) {
	if n == nil || !n.IsObjEntry {
		return "", false
	}
	return n.Key, true
}

// NodeTypeBadge returns a concise type tag for inspector display.
func NodeTypeBadge(n *Node) string {
	if n == nil {
		return ""
	}
	switch n.Kind {
	case KindObject:
		return "Object"
	case KindArray:
		return "Array"
	case KindString:
		return "String"
	case KindNumber:
		return "Number"
	case KindBool:
		return "Bool"
	case KindNull:
		return "Null"
	default:
		return ""
	}
}

// NodeTypeSummary returns a concise type and size summary for the node inspector.
func NodeTypeSummary(n *Node) string {
	if n == nil {
		return ""
	}
	switch n.Kind {
	case KindObject:
		unit := "keys"
		if len(n.Children) == 1 {
			unit = "key"
		}
		return fmt.Sprintf("Object · %d %s", len(n.Children), unit)
	case KindArray:
		unit := "items"
		if len(n.Children) == 1 {
			unit = "item"
		}
		return fmt.Sprintf("Array · %d %s", len(n.Children), unit)
	case KindString:
		return fmt.Sprintf("String · %d 字符", utf8.RuneCountInString(n.RawValue))
	case KindNumber:
		return "Number"
	case KindBool:
		return "Boolean"
	case KindNull:
		return "Null"
	default:
		return ""
	}
}

// FormatNodeValuePreview formats a bounded preview of a node's value for UI display,
// capping container serialization at maxBytes so selecting huge nodes stays instant.
func FormatNodeValuePreview(n *Node, maxBytes int) (string, bool) {
	if n == nil {
		return "", false
	}
	if maxBytes <= 0 {
		maxBytes = 8 * 1024
	}
	switch n.Kind {
	case KindString:
		if len(n.RawValue) <= maxBytes {
			return n.RawValue, false
		}
		// Cut cleanly on a UTF-8 rune boundary.
		end := maxBytes
		for end > 0 && !utf8.RuneStart(n.RawValue[end]) {
			end--
		}
		return n.RawValue[:end] + "\n…", true
	case KindNumber, KindBool, KindNull:
		return n.RawValue, false
	case KindObject, KindArray:
		var buf bytes.Buffer
		enc := json.NewEncoder(&buf)
		enc.SetEscapeHTML(false)
		truncated := writeFormattedNodeBounded(&buf, enc, n, 0, maxBytes)
		if truncated {
			buf.WriteString("\n…")
		}
		return buf.String(), truncated
	default:
		return "", false
	}
}

func writeFormattedNodeBounded(buf *bytes.Buffer, enc *json.Encoder, n *Node, depth, maxBytes int) bool {
	if buf.Len() >= maxBytes {
		return true
	}
	switch n.Kind {
	case KindString:
		writeJSONString(buf, enc, n.RawValue)
	case KindNumber, KindBool, KindNull:
		buf.WriteString(n.RawValue)
	case KindObject:
		if len(n.Children) == 0 {
			buf.WriteString("{}")
			return false
		}
		buf.WriteString("{\n")
		for i, ch := range n.Children {
			if i > 0 {
				buf.WriteString(",\n")
			}
			if buf.Len() >= maxBytes {
				return true
			}
			writeJSONIndent(buf, depth+1)
			writeJSONString(buf, enc, ch.Key)
			buf.WriteString(": ")
			if writeFormattedNodeBounded(buf, enc, ch, depth+1, maxBytes) {
				return true
			}
		}
		buf.WriteByte('\n')
		writeJSONIndent(buf, depth)
		buf.WriteByte('}')
	case KindArray:
		if len(n.Children) == 0 {
			buf.WriteString("[]")
			return false
		}
		buf.WriteString("[\n")
		for i, ch := range n.Children {
			if i > 0 {
				buf.WriteString(",\n")
			}
			if buf.Len() >= maxBytes {
				return true
			}
			writeJSONIndent(buf, depth+1)
			if writeFormattedNodeBounded(buf, enc, ch, depth+1, maxBytes) {
				return true
			}
		}
		buf.WriteByte('\n')
		writeJSONIndent(buf, depth)
		buf.WriteByte(']')
	}
	return buf.Len() >= maxBytes
}

// FormatNodeValue formats a node's copyable value:
//   - string: raw unquoted, unescaped text
//   - number/bool/null: exact JSON literal
//   - object/array: 2-space indented JSON preserving key order and number precision
func FormatNodeValue(n *Node) (string, bool) {
	if n == nil {
		return "", false
	}
	switch n.Kind {
	case KindString, KindNumber, KindBool, KindNull:
		return n.RawValue, true
	case KindObject, KindArray:
		var buf bytes.Buffer
		enc := json.NewEncoder(&buf)
		enc.SetEscapeHTML(false)
		writeFormattedNode(&buf, enc, n, 0)
		return buf.String(), true
	default:
		return "", false
	}
}

func writeFormattedNode(buf *bytes.Buffer, enc *json.Encoder, n *Node, depth int) {
	switch n.Kind {
	case KindString:
		writeJSONString(buf, enc, n.RawValue)
	case KindNumber, KindBool, KindNull:
		buf.WriteString(n.RawValue)
	case KindObject:
		if len(n.Children) == 0 {
			buf.WriteString("{}")
			return
		}
		buf.WriteString("{\n")
		for i, ch := range n.Children {
			if i > 0 {
				buf.WriteString(",\n")
			}
			writeJSONIndent(buf, depth+1)
			writeJSONString(buf, enc, ch.Key)
			buf.WriteString(": ")
			writeFormattedNode(buf, enc, ch, depth+1)
		}
		buf.WriteByte('\n')
		writeJSONIndent(buf, depth)
		buf.WriteByte('}')
	case KindArray:
		if len(n.Children) == 0 {
			buf.WriteString("[]")
			return
		}
		buf.WriteString("[\n")
		for i, ch := range n.Children {
			if i > 0 {
				buf.WriteString(",\n")
			}
			writeJSONIndent(buf, depth+1)
			writeFormattedNode(buf, enc, ch, depth+1)
		}
		buf.WriteByte('\n')
		writeJSONIndent(buf, depth)
		buf.WriteByte(']')
	}
}

func writeJSONString(buf *bytes.Buffer, enc *json.Encoder, s string) {
	if err := enc.Encode(s); err != nil {
		buf.WriteString(strconv.Quote(s))
		return
	}
	b := buf.Bytes()
	if len(b) > 0 && b[len(b)-1] == '\n' {
		buf.Truncate(len(b) - 1)
	}
}

func writeJSONIndent(buf *bytes.Buffer, depth int) {
	for range depth {
		buf.WriteString("  ")
	}
}

// ParseError reports a JSON syntax failure with 1-based line and column coordinates.
type ParseError struct {
	Offset  int64
	Line    int
	Column  int
	Message string
	Snippet string
}

// Error returns a concise user-facing Chinese error message with line/column info.
func (e *ParseError) Error() string {
	if e == nil {
		return ""
	}
	if e.Line > 0 && e.Column > 0 {
		return fmt.Sprintf("第 %d 行，第 %d 列：%s", e.Line, e.Column, e.Message)
	}
	return e.Message
}

// Parse decodes raw JSON text into an order-preserving Document using the standard
// library streaming json.Decoder (preserving object key order and raw number lexemes).
// Passing a canceled ctx aborts large parses promptly and returns ctx.Err().
func Parse(ctx context.Context, raw string) (*Document, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if strings.TrimSpace(raw) == "" {
		return nil, nil
	}

	p := &streamParser{
		ctx: ctx,
		src: raw,
		dec: json.NewDecoder(strings.NewReader(raw)),
	}
	p.dec.UseNumber()

	root, err := p.parseValue(-1, 0, "JSON", "", 0, false, false)
	if err != nil {
		return nil, err
	}

	// Ensure no trailing non-whitespace tokens remain after the root JSON value.
	afterOffset := p.dec.InputOffset()
	if _, err := p.dec.Token(); err != io.EOF {
		if err == nil {
			errOff := skipWhitespaceOffset(raw, afterOffset)
			return nil, newParseError(raw, errOff, "JSON 结尾存在多余内容")
		}
		return nil, convertDecodeError(raw, p.dec.InputOffset(), err, "", true)
	}

	return &Document{
		Root:       root,
		Nodes:      p.nodes,
		TotalNodes: p.nextID,
		MaxDepth:   p.maxDepth,
	}, nil
}

// FormatPretty formats valid JSON with 2-space indentation while preserving
// exact object key order and number formatting.
func FormatPretty(raw string) (string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "", nil
	}
	var buf bytes.Buffer
	if err := json.Indent(&buf, []byte(raw), "", "  "); err != nil {
		return "", convertDecodeError(raw, int64(len(raw)), err, "", false)
	}
	return buf.String(), nil
}

// FormatCompact minifies valid JSON to a single line while preserving
// exact object key order and number formatting.
func FormatCompact(raw string) (string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "", nil
	}
	var buf bytes.Buffer
	if err := json.Compact(&buf, []byte(raw)); err != nil {
		return "", convertDecodeError(raw, int64(len(raw)), err, "", false)
	}
	return buf.String(), nil
}

type streamParser struct {
	ctx      context.Context
	src      string
	dec      *json.Decoder
	nodes    []*Node
	nextID   int
	maxDepth int
	ops      int
}

func (p *streamParser) allocID() int {
	id := p.nextID
	p.nextID++
	return id
}

func (p *streamParser) checkCtx() error {
	p.ops++
	if p.ops&0x3ff == 0 {
		return p.ctx.Err()
	}
	return nil
}

func (p *streamParser) parseValue(parentID, depth int, path, key string, index int, isObjEntry, isArrElem bool) (*Node, error) {
	if err := p.checkCtx(); err != nil {
		return nil, err
	}
	if depth > MaxNestingDepth {
		return nil, newParseError(p.src, p.dec.InputOffset(), fmt.Sprintf("嵌套层级超过上限（%d 层）", MaxNestingDepth))
	}
	if depth > p.maxDepth {
		p.maxDepth = depth
	}

	tok, err := p.dec.Token()
	if err != nil {
		return nil, convertDecodeError(p.src, p.dec.InputOffset(), err, "期望 JSON 值", true)
	}

	node := &Node{
		ID:         p.allocID(),
		ParentID:   parentID,
		Key:        key,
		Index:      index,
		IsObjEntry: isObjEntry,
		IsArrElem:  isArrElem,
		Depth:      depth,
		Path:       path,
	}
	p.nodes = append(p.nodes, node)

	switch v := tok.(type) {
	case json.Delim:
		switch v {
		case '{':
			node.Kind = KindObject
			for p.dec.More() {
				if err := p.checkCtx(); err != nil {
					return nil, err
				}
				keyTok, err := p.dec.Token()
				if err != nil {
					return nil, convertDecodeError(p.src, p.dec.InputOffset(), err, "期望对象键名", true)
				}
				k, ok := keyTok.(string)
				if !ok {
					return nil, newParseError(p.src, p.dec.InputOffset(), "对象键名必须是字符串")
				}
				childPath := joinObjectPath(path, k)
				child, err := p.parseValue(node.ID, depth+1, childPath, k, 0, true, false)
				if err != nil {
					return nil, err
				}
				node.Children = append(node.Children, child)
			}
			endTok, err := p.dec.Token()
			if err != nil {
				return nil, convertDecodeError(p.src, p.dec.InputOffset(), err, "缺少闭合 '}'", true)
			}
			if d, ok := endTok.(json.Delim); !ok || d != '}' {
				return nil, newParseError(p.src, p.dec.InputOffset(), "期望闭合 '}'")
			}
		case '[':
			node.Kind = KindArray
			idx := 0
			for p.dec.More() {
				if err := p.checkCtx(); err != nil {
					return nil, err
				}
				childPath := joinArrayPath(path, idx)
				child, err := p.parseValue(node.ID, depth+1, childPath, "", idx, false, true)
				if err != nil {
					return nil, err
				}
				node.Children = append(node.Children, child)
				idx++
			}
			endTok, err := p.dec.Token()
			if err != nil {
				return nil, convertDecodeError(p.src, p.dec.InputOffset(), err, "缺少闭合 ']'", true)
			}
			if d, ok := endTok.(json.Delim); !ok || d != ']' {
				return nil, newParseError(p.src, p.dec.InputOffset(), "期望闭合 ']'")
			}
		default:
			return nil, newParseError(p.src, p.dec.InputOffset(), fmt.Sprintf("意外分隔符 %q", string(v)))
		}
	case string:
		node.Kind = KindString
		node.RawValue = v
	case json.Number:
		node.Kind = KindNumber
		node.RawValue = v.String()
	case bool:
		node.Kind = KindBool
		if v {
			node.RawValue = "true"
		} else {
			node.RawValue = "false"
		}
	case nil:
		node.Kind = KindNull
		node.RawValue = "null"
	default:
		return nil, newParseError(p.src, p.dec.InputOffset(), fmt.Sprintf("不支持的 JSON 标记类型 %T", tok))
	}

	return node, nil
}

// joinObjectPath builds a JSON-handle style path segment (e.g. "JSON.icons.16"),
// quoting keys that contain dots, brackets, quotes, or whitespace.
func joinObjectPath(parent, key string) string {
	if isSimplePathKey(key) {
		return parent + "." + key
	}
	return parent + "[" + strconv.Quote(key) + "]"
}

func joinArrayPath(parent string, idx int) string {
	return parent + "[" + strconv.Itoa(idx) + "]"
}

func isSimplePathKey(key string) bool {
	if key == "" {
		return false
	}
	for _, r := range key {
		if r == '.' || r == '[' || r == ']' || r == '"' || r == '\'' || r == '\\' || unicode.IsSpace(r) || unicode.IsControl(r) {
			return false
		}
	}
	return true
}

// LineCol converts a 0-based byte offset in src into 1-based (line, runeColumn).
func LineCol(src string, offset int64) (line, col int) {
	if offset < 0 {
		offset = 0
	}
	n := int64(len(src))
	if offset > n {
		offset = n
	}

	line = 1
	col = 1
	i := int64(0)
	for i < offset {
		r, size := utf8.DecodeRuneInString(src[i:])
		if size <= 0 {
			break
		}
		if r == '\n' {
			line++
			col = 1
		} else if r != '\r' {
			col++
		}
		i += int64(size)
	}
	return line, col
}

func skipWhitespaceOffset(src string, offset int64) int64 {
	if offset < 0 {
		offset = 0
	}
	n := int64(len(src))
	for offset < n {
		switch src[offset] {
		case ' ', '\t', '\r', '\n':
			offset++
		default:
			return offset
		}
	}
	return offset
}

func newParseError(src string, offset int64, msg string) *ParseError {
	line, col := LineCol(src, offset)
	return &ParseError{
		Offset:  offset,
		Line:    line,
		Column:  col,
		Message: msg,
		Snippet: errorLineSnippet(src, line, col),
	}
}

func convertDecodeError(src string, fallbackOffset int64, err error, eofHint string, canonicalize bool) *ParseError {
	if canonicalize {
		var tmp bytes.Buffer
		if scanErr := json.Compact(&tmp, []byte(src)); scanErr != nil {
			err = scanErr
		}
	}
	var syn *json.SyntaxError
	if errors.As(err, &syn) {
		off := syn.Offset
		// For unexpected EOF, encoding/json sets Offset == len(src); for invalid
		// characters it sets Offset to the index right after the offending byte.
		if !strings.Contains(syn.Error(), "unexpected end of JSON input") && off > 0 {
			off--
		}
		return newParseError(src, off, localizeSyntaxError(syn.Error()))
	}
	if errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) {
		msg := "JSON 意外结束"
		if eofHint != "" {
			msg = "JSON 意外结束，" + eofHint
		}
		return newParseError(src, int64(len(src)), msg)
	}
	return newParseError(src, fallbackOffset, localizeSyntaxError(err.Error()))
}

func localizeSyntaxError(raw string) string {
	switch {
	case strings.Contains(raw, "unexpected end of JSON input"):
		return "JSON 意外结束，缺少闭合符号"
	case strings.Contains(raw, "looking for beginning of object key string"):
		return localizeCharPrefix(raw, "期望对象键名字符串（请检查是否有多余逗号或缺少引号）")
	case strings.Contains(raw, "looking for beginning of value"):
		return localizeCharPrefix(raw, "期望 JSON 值")
	case strings.Contains(raw, "after object key:value pair"):
		return localizeCharPrefix(raw, "键值对后期望 ',' 或 '}'")
	case strings.Contains(raw, "after object key"):
		return localizeCharPrefix(raw, "对象键名后期望 ':'")
	case strings.Contains(raw, "after array element"):
		return localizeCharPrefix(raw, "数组元素后期望 ',' 或 ']'")
	case strings.Contains(raw, "after top-level value"):
		return localizeCharPrefix(raw, "JSON 结尾存在多余内容")
	case strings.Contains(raw, "in string escape code"):
		return localizeCharPrefix(raw, "字符串转义序列非法")
	case strings.Contains(raw, "in string literal"):
		return localizeCharPrefix(raw, "字符串字面量中存在非法字符")
	case strings.Contains(raw, "in numeric literal"), strings.Contains(raw, "in exponent of numeric literal"):
		return localizeCharPrefix(raw, "数字字面量格式非法")
	case strings.Contains(raw, "in literal true"), strings.Contains(raw, "in literal false"), strings.Contains(raw, "in literal null"):
		return localizeCharPrefix(raw, "布尔或 null 字面量拼写错误")
	default:
		return raw
	}
}

func localizeCharPrefix(raw, detail string) string {
	const prefix = "invalid character "
	if strings.HasPrefix(raw, prefix) {
		rest := raw[len(prefix):]
		if idx := strings.IndexByte(rest, ' '); idx > 0 {
			ch := rest[:idx]
			return fmt.Sprintf("非法字符 %s，%s", ch, detail)
		}
	}
	return detail
}

func errorLineSnippet(src string, targetLine, col int) string {
	if targetLine <= 0 || src == "" {
		return ""
	}
	lines := strings.Split(src, "\n")
	if targetLine > len(lines) {
		return ""
	}
	lineText := strings.TrimRight(lines[targetLine-1], "\r")
	runes := []rune(lineText)
	if len(runes) == 0 {
		return ""
	}
	const maxLen = 60
	start := 0
	if len(runes) > maxLen {
		center := max(0, col-1)
		start = max(0, center-maxLen/2)
		if start+maxLen > len(runes) {
			start = len(runes) - maxLen
		}
		runes = runes[start : start+maxLen]
	}
	prefix := ""
	if start > 0 {
		prefix = "…"
	}
	return prefix + string(runes)
}
