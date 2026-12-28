package jsonformatfeature

import (
	"context"
	"errors"
	"fmt"
	"image/color"
	"strings"
	"testing"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"atools/internal/feature"
	"atools/internal/theme"
)

func TestParsePreservesKeyOrderAndNumberPrecision(t *testing.T) {
	raw := `{
		"z": 9007199254740993,
		"a": "hello",
		"16": true,
		"m": null,
		"pi": 3.1400,
		"nested": {"second": 2, "first": 1}
	}`

	doc, err := Parse(context.Background(), raw)
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}
	if doc == nil || doc.Root == nil {
		t.Fatal("expected non-nil Document")
	}
	if doc.Root.Kind != KindObject {
		t.Fatalf("root kind = %v, want KindObject", doc.Root.Kind)
	}

	gotKeys := make([]string, 0, len(doc.Root.Children))
	for _, ch := range doc.Root.Children {
		gotKeys = append(gotKeys, ch.Key)
	}
	wantKeys := []string{"z", "a", "16", "m", "pi", "nested"}
	if strings.Join(gotKeys, ",") != strings.Join(wantKeys, ",") {
		t.Fatalf("key order = %v, want %v", gotKeys, wantKeys)
	}

	if doc.Root.Children[0].RawValue != "9007199254740993" {
		t.Fatalf("large integer lost precision: got %q", doc.Root.Children[0].RawValue)
	}
	if doc.Root.Children[4].RawValue != "3.1400" {
		t.Fatalf("decimal formatting changed: got %q", doc.Root.Children[4].RawValue)
	}

	nested := doc.Root.Children[5]
	if len(nested.Children) != 2 || nested.Children[0].Key != "second" || nested.Children[1].Key != "first" {
		t.Fatalf("nested key order not preserved: %+v", nested.Children)
	}
}

func TestParseNodePaths(t *testing.T) {
	raw := `{
		"icons": {"16": "icon16.png", "48": "icon48.png"},
		"items": [{"name": "first"}, "second"],
		"a.b": 1,
		"has space": false,
		"": null
	}`

	doc, err := Parse(context.Background(), raw)
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}

	rows := Flatten(doc.Root, nil)
	paths := make(map[string]NodeKind, len(rows))
	for _, r := range rows {
		paths[r.Path] = r.Kind
	}

	expected := map[string]NodeKind{
		"JSON":                 KindObject,
		"JSON.icons":           KindObject,
		"JSON.icons.16":        KindString,
		"JSON.icons.48":        KindString,
		"JSON.items":           KindArray,
		"JSON.items[0]":        KindObject,
		"JSON.items[0].name":   KindString,
		"JSON.items[1]":        KindString,
		`JSON["a.b"]`:          KindNumber,
		`JSON["has space"]`:    KindBool,
		`JSON[""]`:             KindNull,
	}
	for wantPath, wantKind := range expected {
		gotKind, ok := paths[wantPath]
		if !ok {
			t.Errorf("missing expected path %q (got keys: %v)", wantPath, paths)
			continue
		}
		if gotKind != wantKind {
			t.Errorf("path %q kind = %v, want %v", wantPath, gotKind, wantKind)
		}
	}
}

func TestFormatPrettyAndCompactPreserveOrder(t *testing.T) {
	raw := `{"z":1,"a":[true,null,"hi"],"m":{"b":2,"a":3}}`

	pretty, err := FormatPretty(raw)
	if err != nil {
		t.Fatalf("FormatPretty failed: %v", err)
	}
	zIdx := strings.Index(pretty, `"z"`)
	aIdx := strings.Index(pretty, `"a"`)
	mIdx := strings.Index(pretty, `"m"`)
	if !(zIdx >= 0 && zIdx < aIdx && aIdx < mIdx) {
		t.Fatalf("FormatPretty did not preserve key order:\n%s", pretty)
	}
	if !strings.Contains(pretty, "\n  \"z\": 1,") {
		t.Fatalf("FormatPretty missing 2-space indent:\n%s", pretty)
	}

	compact, err := FormatCompact(pretty)
	if err != nil {
		t.Fatalf("FormatCompact failed: %v", err)
	}
	if compact != raw {
		t.Fatalf("FormatCompact = %q, want %q", compact, raw)
	}
}

func TestParseInvalidJSONReportsLineAndColumn(t *testing.T) {
	cases := []struct {
		name     string
		input    string
		wantLine int
		wantCol  int
	}{
		{
			name:     "trailing comma",
			input:    "{\n  \"a\": 1,\n}",
			wantLine: 3,
			wantCol:  1,
		},
		{
			name:     "missing colon",
			input:    "{\"a\" 1}",
			wantLine: 1,
			wantCol:  6,
		},
		{
			name:     "unclosed object",
			input:    "{\n  \"a\": 1",
			wantLine: 2,
			wantCol:  9,
		},
		{
			name:     "unclosed array",
			input:    "[1, 2",
			wantLine: 1,
			wantCol:  6,
		},
		{
			name:     "trailing garbage",
			input:    "{\"a\": 1}\n{\"b\": 2}",
			wantLine: 2,
			wantCol:  1,
		},
		{
			name:     "utf8 column calculation",
			input:    "{\"中文\": @}",
			wantLine: 1,
			wantCol:  8,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := Parse(context.Background(), tc.input)
			if err == nil {
				t.Fatalf("expected error for %q", tc.input)
			}
			var pe *ParseError
			if !errors.As(err, &pe) {
				t.Fatalf("expected *ParseError, got %T: %v", err, err)
			}
			if pe.Line != tc.wantLine || pe.Column != tc.wantCol {
				t.Errorf("line:col = %d:%d, want %d:%d (msg=%q)", pe.Line, pe.Column, tc.wantLine, tc.wantCol, pe.Error())
			}
			if !strings.Contains(pe.Error(), fmt.Sprintf("第 %d 行", tc.wantLine)) {
				t.Errorf("error string missing line info: %q", pe.Error())
			}
		})
	}
}

func TestParseHonorsCanceledContext(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err := Parse(ctx, `{"a": 1}`)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("expected context.Canceled, got %v", err)
	}
}

func TestTreeAutoCollapseAndFlattenForLargeJSON(t *testing.T) {
	// Build a JSON array of 200 objects with 3 fields each = 801 nodes (> AutoCollapseDepth2Threshold).
	var b strings.Builder
	b.WriteString(`{"items":[`)
	for i := 0; i < 200; i++ {
		if i > 0 {
			b.WriteByte(',')
		}
		fmt.Fprintf(&b, `{"id":%d,"name":"item-%d","ok":true}`, i, i)
	}
	b.WriteString(`]}`)

	doc, err := Parse(context.Background(), b.String())
	if err != nil {
		t.Fatalf("Parse large JSON failed: %v", err)
	}
	if doc.TotalNodes <= AutoCollapseDepth2Threshold {
		t.Fatalf("expected > %d nodes, got %d", AutoCollapseDepth2Threshold, doc.TotalNodes)
	}

	collapsed := DefaultCollapsed(doc)
	if len(collapsed) == 0 {
		t.Fatal("expected auto-collapse for >500 nodes")
	}
	rows := Flatten(doc.Root, collapsed)
	// Root (depth 0) + "items" (depth 1) + 200 collapsed item objects (depth 2) = 202 visible rows
	// instead of all 802 rows.
	if len(rows) != 202 {
		t.Fatalf("auto-collapsed visible rows = %d, want 202", len(rows))
	}

	// Expanding everything flattens all nodes.
	allRows := Flatten(doc.Root, nil)
	if len(allRows) != doc.TotalNodes {
		t.Fatalf("expanded rows = %d, want %d", len(allRows), doc.TotalNodes)
	}

	// CollapseAll folds nested containers while keeping root open.
	folded := CollapseAll(doc.Root)
	foldedRows := Flatten(doc.Root, folded)
	if len(foldedRows) != 2 {
		t.Fatalf("CollapseAll visible rows = %d, want 2 (root + collapsed items)", len(foldedRows))
	}
}

func TestBuildRowSpansSyntaxColors(t *testing.T) {
	doc, err := Parse(context.Background(), `{"s":"hi","n":42,"b":true,"nil":null,"obj":{"k":1},"arr":[1,2],"empty":{}}`)
	if err != nil {
		t.Fatal(err)
	}
	rows := Flatten(doc.Root, map[int]bool{
		doc.Root.Children[4].ID: true, // collapse obj
		doc.Root.Children[5].ID: true, // collapse arr
	})

	byPath := map[string]TreeRow{}
	for _, r := range rows {
		byPath[r.Path] = r
	}

	check := func(path string, wantSpanCount int, wantSpanIdx int, wantText string) {
		t.Helper()
		row, ok := byPath[path]
		if !ok {
			t.Fatalf("missing row %q", path)
		}
		spans := BuildRowSpans(row)
		if len(spans) != wantSpanCount {
			t.Fatalf("%s: got %d spans, want %d (%+v)", path, len(spans), wantSpanCount, spans)
		}
		if spans[wantSpanIdx].Text != wantText {
			t.Fatalf("%s: span[%d] text = %q, want %q", path, wantSpanIdx, spans[wantSpanIdx].Text, wantText)
		}
	}

	check("JSON.s", 3, 2, `"hi"`)
	check("JSON.n", 3, 2, "42")
	check("JSON.b", 3, 2, "true")
	check("JSON.nil", 3, 2, "null")
	check("JSON.obj", 4, 2, "{…} 1 key")
	check("JSON.obj", 4, 3, "  k: 1")
	check("JSON.arr", 4, 2, "[…] 2 items")
	check("JSON.arr", 4, 3, "  1, 2")
	check("JSON.empty", 3, 2, "{}")

	// Verify distinct syntax styles across value types (non-zero style attributes).
	strSpans := BuildRowSpans(byPath["JSON.s"])
	numSpans := BuildRowSpans(byPath["JSON.n"])
	boolSpans := BuildRowSpans(byPath["JSON.b"])
	nullSpans := BuildRowSpans(byPath["JSON.nil"])
	if strSpans[0].Style == strSpans[2].Style {
		t.Fatal("key style and string style must differ")
	}
	if strSpans[2].Style == numSpans[2].Style || numSpans[2].Style == boolSpans[2].Style || boolSpans[2].Style == nullSpans[2].Style {
		t.Fatal("string, number, bool, and null spans must use distinct syntax styles")
	}
}

func TestContextMatcherAndPluginEnablement(t *testing.T) {
	f := New(nil)
	reg := feature.NewRegistry()
	reg.Register(f)

	// 1. Valid JSON object -> high-priority suggestion when enabled.
	input := feature.InputPayload{Kind: feature.InputText, Text: `{"icons":{"16":"a.png"}}`}
	res := reg.SearchInput("", input, input.Text, []string{FeatureID})
	if len(res) != 1 || res[0].FeatureID != FeatureID || res[0].Kind != feature.ResultEnter {
		t.Fatalf("valid JSON SearchInput = %+v, want single jsonformat enter result", res)
	}
	if res[0].Payload == nil || res[0].Payload.Text != input.Text {
		t.Fatalf("missing payload text on suggestion: %+v", res[0])
	}
	if !strings.Contains(res[0].Subtitle, "1 键") {
		t.Fatalf("unexpected subtitle: %q", res[0].Subtitle)
	}

	// 2. JSON-like text starting with '{' or '[' (even invalid) still suggests jsonformat.
	for _, sample := range []string{`{"broken": 1,`, `[1, 2,`} {
		got := f.MatchInput(feature.InputPayload{Kind: feature.InputText, Text: sample})
		if len(got) != 1 || got[0].FeatureID != FeatureID {
			t.Fatalf("expected suggestion for %q, got %+v", sample, got)
		}
	}

	// 3. Plain text / numbers / single brace must NOT match.
	for _, plain := range []string{"hello world", "12345", "{", "[", "https://example.com"} {
		if got := f.MatchInput(feature.InputPayload{Kind: feature.InputText, Text: plain}); len(got) != 0 {
			t.Fatalf("unexpected match for %q: %+v", plain, got)
		}
	}

	// 4. Disabled plugin produces NO suggestion in SearchInput or SearchContext.
	if got := reg.SearchInput("", input, input.Text, nil); len(got) != 0 {
		t.Fatalf("disabled jsonformat must not suggest in SearchInput: %+v", got)
	}
	if got := reg.SearchContext(input, nil); len(got) != 0 {
		t.Fatalf("disabled jsonformat must not suggest in SearchContext: %+v", got)
	}

	// 5. Keyword search works when enabled and is hidden when disabled.
	for _, kw := range []string{"json", "JSON", "格式化"} {
		enabledRes := reg.Search("", kw, []string{FeatureID})
		if len(enabledRes) == 0 || enabledRes[0].FeatureID != FeatureID {
			t.Fatalf("keyword %q should match jsonformat when enabled: %+v", kw, enabledRes)
		}
		disabledRes := reg.Search("", kw, nil)
		for _, r := range disabledRes {
			if r.FeatureID == FeatureID {
				t.Fatalf("keyword %q must not match jsonformat when disabled", kw)
			}
		}
	}
}

func TestNodeKeyAndFormatNodeValueRules(t *testing.T) {
	raw := `{
		"z": 9007199254740993,
		"pi": 3.1400,
		"text": "line1\n\"quoted\" & <tag>",
		"emptyStr": "",
		"": null,
		"flag": true,
		"emptyObj": {},
		"emptyArr": [],
		"nested": {"b": 1, "a": ["x", false, {"k": "v"}]}
	}`

	doc, err := Parse(context.Background(), raw)
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}

	byPath := map[string]*Node{}
	for _, n := range doc.Nodes {
		byPath[n.Path] = n
		if got := doc.NodeByID(n.ID); got != n {
			t.Fatalf("NodeByID(%d) mismatch", n.ID)
		}
	}
	if doc.NodeByID(-1) != nil || doc.NodeByID(len(doc.Nodes)+10) != nil {
		t.Fatal("NodeByID out-of-range must return nil")
	}

	// Fallback lookup without Nodes slice.
	noIndexDoc := &Document{Root: doc.Root}
	if got := noIndexDoc.NodeByID(byPath["JSON.nested.a[2].k"].ID); got == nil || got.RawValue != "v" {
		t.Fatalf("fallback NodeByID failed: %+v", got)
	}

	// Root & array elements have no key.
	if k, ok := NodeKey(doc.Root); ok || k != "" {
		t.Fatalf("root NodeKey = (%q, %v), want ('', false)", k, ok)
	}
	if k, ok := NodeKey(byPath["JSON.nested.a[0]"]); ok || k != "" {
		t.Fatalf("array element NodeKey = (%q, %v), want ('', false)", k, ok)
	}

	// Object entries return raw unquoted keys (including empty string key).
	if k, ok := NodeKey(byPath["JSON.text"]); !ok || k != "text" {
		t.Fatalf("NodeKey(text) = (%q, %v)", k, ok)
	}
	if k, ok := NodeKey(byPath[`JSON[""]`]); !ok || k != "" {
		t.Fatalf("NodeKey(empty key) = (%q, %v), want ('', true)", k, ok)
	}

	// Scalar values: unquoted unescaped string, exact number lexemes, bool, null.
	scalarCases := []struct {
		path string
		want string
	}{
		{"JSON.z", "9007199254740993"},
		{"JSON.pi", "3.1400"},
		{"JSON.text", "line1\n\"quoted\" & <tag>"},
		{"JSON.emptyStr", ""},
		{`JSON[""]`, "null"},
		{"JSON.flag", "true"},
		{"JSON.emptyObj", "{}"},
		{"JSON.emptyArr", "[]"},
		{"JSON.nested.a[0]", "x"},
		{"JSON.nested.a[1]", "false"},
	}
	for _, tc := range scalarCases {
		got, ok := FormatNodeValue(byPath[tc.path])
		if !ok || got != tc.want {
			t.Errorf("FormatNodeValue(%s) = (%q, %v), want (%q, true)", tc.path, got, ok, tc.want)
		}
	}

	// Object container value: 2-space pretty JSON preserving key order, number lexemes, and no HTML escaping.
	wantNested := "{\n  \"b\": 1,\n  \"a\": [\n    \"x\",\n    false,\n    {\n      \"k\": \"v\"\n    }\n  ]\n}"
	if got, ok := FormatNodeValue(byPath["JSON.nested"]); !ok || got != wantNested {
		t.Fatalf("FormatNodeValue(nested) =\n%s\nwant:\n%s", got, wantNested)
	}
}

func TestViewCopyKeyValueFeedbackAndArrayElemDisabled(t *testing.T) {
	var copied []string
	f := New(func(s string) error {
		copied = append(copied, s)
		return nil
	})
	longStr := strings.Repeat("a", 200)
	initial := fmt.Sprintf(`{"user":{"name":"Alice & Bob","age":42,"ok":true,"nil":null,"long":%q,"empty":"","":1},"tags":["go","ui"]}`, longStr)

	tt := ui.NewTester(func() {
		f.RenderView(feature.ViewHost{
			InitialInput: &feature.InputPayload{Kind: feature.InputText, Text: initial},
		})
	}, 680, 520)
	defer tt.Close()

	// Root is selected initially: 复制 Key is disabled, 复制 Value copies whole formatted root.
	if err := tt.Click("复制 Key"); err != nil {
		t.Fatalf("click disabled 复制 Key on root: %v", err)
	}
	tt.Frame()
	if len(copied) != 0 {
		t.Fatalf("disabled 复制 Key on root must not invoke copyText; got %v", copied)
	}
	if err := tt.Click("复制 Value"); err != nil {
		t.Fatalf("click 复制 Value on root: %v", err)
	}
	tt.Frame()
	if len(copied) != 1 || !strings.HasPrefix(copied[0], "{\n  \"user\": {") {
		t.Fatalf("copied root value = %v", copied)
	}
	if !tt.HasText("已复制 Value") {
		t.Fatalf("expected 已复制 Value toast after 复制 Value: %q", tt.Texts())
	}
	if !tt.HasExactText("复制 Value") {
		t.Fatalf("button label 复制 Value must stay unchanged: %q", tt.Texts())
	}

	// Switch to object string entry and copy Key: toast replaces previous one without stacking
	// and button labels remain stable.
	if err := tt.Click("JSON.user.name"); err != nil {
		t.Fatalf("click JSON.user.name: %v", err)
	}
	tt.Frame()
	if err := tt.Click("复制 Key"); err != nil {
		t.Fatalf("click 复制 Key: %v", err)
	}
	tt.Frame()
	if len(copied) != 2 || copied[1] != "name" {
		t.Fatalf("copied key = %v, want 'name'", copied)
	}
	if !tt.HasText("已复制 Key") || tt.HasText("已复制 Value") {
		t.Fatalf("expected 已复制 Key toast replacing previous toast: %q", tt.Texts())
	}
	if !tt.HasExactText("复制 Key") {
		t.Fatalf("button label 复制 Key must stay unchanged: %q", tt.Texts())
	}
	tt.Advance(1600 * time.Millisecond)
	if tt.HasText("已复制") {
		t.Fatalf("expected 已复制 toast to dismiss after 1500ms: %q", tt.Texts())
	}

	if err := tt.Click("复制 Value"); err != nil {
		t.Fatalf("click 复制 Value: %v", err)
	}
	tt.Frame()
	if len(copied) != 3 || copied[2] != "Alice & Bob" {
		t.Fatalf("copied string value = %v, want 'Alice & Bob'", copied)
	}

	// Long string (>160 runes truncated in row preview) still copies full text.
	if err := tt.Click("JSON.user.long"); err != nil {
		t.Fatalf("click JSON.user.long: %v", err)
	}
	tt.Frame()
	if err := tt.Click("复制 Value"); err != nil {
		t.Fatalf("click 复制 Value on long string: %v", err)
	}
	tt.Frame()
	if len(copied) != 4 || copied[3] != longStr {
		t.Fatalf("copied long string len=%d, want %d", len(copied[3]), len(longStr))
	}

	// Empty key and empty string value both work when IsObjEntry is true.
	if err := tt.Click("JSON.user.empty"); err != nil {
		t.Fatalf("click JSON.user.empty: %v", err)
	}
	tt.Frame()
	if err := tt.Click("复制 Value"); err != nil {
		t.Fatalf("click 复制 Value on empty string: %v", err)
	}
	tt.Frame()
	if len(copied) != 5 || copied[4] != "" {
		t.Fatalf("copied empty string = %q, want ''", copied)
	}
	if err := tt.Click(`JSON.user[""]`); err != nil {
		t.Fatalf("click empty key node: %v", err)
	}
	tt.Frame()
	if err := tt.Click("复制 Key"); err != nil {
		t.Fatalf("click 复制 Key on empty key: %v", err)
	}
	tt.Frame()
	if len(copied) != 6 || copied[5] != "" {
		t.Fatalf("copied empty key = %q, want ''", copied)
	}

	// Array element: 复制 Key is disabled, 复制 Value & 复制路径 remain active.
	if err := tt.Click("JSON.tags[1]"); err != nil {
		t.Fatalf("click JSON.tags[1]: %v", err)
	}
	tt.Frame()
	before := len(copied)
	if err := tt.Click("复制 Key"); err != nil {
		t.Fatalf("click disabled 复制 Key on array element: %v", err)
	}
	tt.Frame()
	if len(copied) != before {
		t.Fatalf("disabled 复制 Key on array element must not copy; got %v", copied[before:])
	}
	if err := tt.Click("复制 Value"); err != nil {
		t.Fatalf("click 复制 Value on array element: %v", err)
	}
	tt.Frame()
	if len(copied) != before+1 || copied[before] != "ui" {
		t.Fatalf("copied array element value = %v, want 'ui'", copied[before:])
	}

	if u := tt.Untracked(); len(u) > 0 {
		t.Errorf("tt untracked reads: %v", u)
	}
	if st := tt.StaticEffects(); len(st) > 0 {
		t.Errorf("tt static effects: %v", st)
	}
}

func TestCollapsedPreviewSearchAndInspectorHelpers(t *testing.T) {
	raw := `{
		"users": [
			{"id": 1, "name": "Alice", "role": "admin", "extra": true, "meta": {"region": "us"}},
			{"id": 2, "name": "Bob", "tags": ["go", "native"]}
		],
		"greeting": "你好世界",
		"empty": {}
	}`
	doc, err := Parse(context.Background(), raw)
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}

	// ParentID links must be populated accurately.
	if doc.Root.ParentID != -1 {
		t.Fatalf("root ParentID = %d, want -1", doc.Root.ParentID)
	}
	usersNode := doc.Root.Children[0]
	if usersNode.ParentID != doc.Root.ID {
		t.Fatalf("users ParentID = %d, want %d", usersNode.ParentID, doc.Root.ID)
	}
	firstUser := usersNode.Children[0]
	if firstUser.ParentID != usersNode.ID {
		t.Fatalf("firstUser ParentID = %d, want %d", firstUser.ParentID, usersNode.ID)
	}

	// Expand/collapse state predicates.
	if !HasExpandableContainers(doc.Root) {
		t.Fatal("expected HasExpandableContainers = true")
	}
	if HasCollapsedContainers(doc.Root, nil) {
		t.Fatal("nil collapsed map must report HasCollapsedContainers = false")
	}
	if IsAllCollapsed(doc.Root, nil) {
		t.Fatal("nil collapsed map must report IsAllCollapsed = false")
	}
	folded := CollapseAll(doc.Root)
	if !HasCollapsedContainers(doc.Root, folded) || !IsAllCollapsed(doc.Root, folded) {
		t.Fatal("CollapseAll must satisfy HasCollapsedContainers and IsAllCollapsed")
	}

	// Collapsed inline preview shows bounded first 3 items with ellipsis.
	rows := Flatten(doc.Root, map[int]bool{firstUser.ID: true})
	var preview string
	for _, r := range rows {
		if r.NodeID == firstUser.ID {
			preview = r.CollapsedPreview
		}
	}
	if !strings.Contains(preview, `id: 1`) || !strings.Contains(preview, `name: "Alice"`) || !strings.HasSuffix(preview, "…") {
		t.Fatalf("unexpected collapsed preview: %q", preview)
	}

	// SearchNodes matches keys and scalar values case-insensitively.
	matches := SearchNodes(doc, "ALICE", 50)
	if len(matches) != 1 || doc.NodeByID(matches[0]).Path != "JSON.users[0].name" {
		t.Fatalf("SearchNodes(ALICE) = %v", matches)
	}
	regionMatches := SearchNodes(doc, "region", 50)
	if len(regionMatches) != 1 || doc.NodeByID(regionMatches[0]).Path != "JSON.users[0].meta.region" {
		t.Fatalf("SearchNodes(region) = %v", regionMatches)
	}

	// ExpandAncestors unfolds only ancestors of the matched node.
	if !ExpandAncestors(doc, regionMatches[0], folded) {
		t.Fatal("expected ExpandAncestors to unfold collapsed ancestors")
	}
	if folded[usersNode.ID] || folded[firstUser.ID] || folded[firstUser.Children[4].ID] {
		t.Fatalf("ancestors of region should be unfolded: %v", folded)
	}

	// Type badges, summaries, and bounded UTF-8 safe value previews.
	greetNode := doc.Root.Children[1]
	if got := NodeTypeBadge(greetNode); got != "String" {
		t.Fatalf("NodeTypeBadge = %q, want String", got)
	}
	if got := NodeTypeSummary(greetNode); got != "String · 4 字符" {
		t.Fatalf("NodeTypeSummary = %q, want 'String · 4 字符'", got)
	}
	truncText, truncated := FormatNodeValuePreview(greetNode, 5)
	if !truncated || !strings.HasPrefix(truncText, "你") || !strings.HasSuffix(truncText, "…") {
		t.Fatalf("FormatNodeValuePreview UTF-8 truncation = (%q, %v)", truncText, truncated)
	}
	_, containerTrunc := FormatNodeValuePreview(doc.Root, 32)
	if !containerTrunc {
		t.Fatal("expected container preview to truncate at 32 bytes")
	}
}

func TestViewIconButtonsSearchPureTreeAndKeyboardNav(t *testing.T) {
	var copied []string
	f := New(func(s string) error {
		copied = append(copied, s)
		return nil
	})
	sample := `{"service":{"name":"ATools","port":8080,"nested":{"token":"secret-xyz"}},"tags":["go","ui"]}`

	tt := ui.NewTester(func() {
		f.RenderView(feature.ViewHost{
			InitialInput: &feature.InputPayload{Kind: feature.InputText, Text: sample},
		})
	}, 720, 480)
	defer tt.Close()

	// 1. Expand-all is disabled when already fully expanded; collapse-all works and enables expand-all.
	if err := tt.Click("折叠全部节点"); err != nil {
		t.Fatalf("click 折叠全部节点: %v", err)
	}
	tt.Frame()
	if _, ok := tt.Find("JSON.service.nested.token"); ok {
		t.Fatal("nested token row should be hidden after collapse all")
	}

	// 2. Search opens inline search bar, finds collapsed node, auto-expands ancestors, and selects it.
	if err := tt.Click("搜索节点"); err != nil {
		t.Fatalf("click 搜索节点: %v", err)
	}
	tt.Frame()
	if err := tt.Focus("搜索节点输入"); err != nil {
		t.Fatalf("focus 搜索节点输入: %v", err)
	}
	tt.Type("secret")
	tt.Frame()
	if !tt.HasText("1/1") {
		t.Fatalf("expected match count 1/1; texts=%q", tt.Texts())
	}
	if _, ok := tt.Find("JSON.service.nested.token"); !ok {
		t.Fatal("search match should auto-expand ancestors to reveal JSON.service.nested.token")
	}
	if !tt.HasText("JSON.service.nested.token") {
		t.Fatalf("expected selected path to update to matched node; texts=%q", tt.Texts())
	}
	if err := tt.Click("关闭搜索"); err != nil {
		t.Fatalf("click 关闭搜索: %v", err)
	}
	tt.Frame()

	// 3. Toggle input pane switches to JSON-handle pure-tree + side inspector layout.
	if err := tt.Click("切换输入区"); err != nil {
		t.Fatalf("click 切换输入区: %v", err)
	}
	tt.Frame()
	if _, ok := tt.Find("JSON 输入"); ok {
		t.Fatal("JSON 输入 should be hidden in pure-tree mode")
	}
	treeRect, treeOK := tt.Find("JSON 树形区域")
	sideRect, sideOK := tt.Find("节点详情面板")
	if !treeOK || !sideOK || treeRect.X+treeRect.W >= sideRect.X {
		t.Fatalf("expected tree left of side inspector: tree=%+v side=%+v", treeRect, sideRect)
	}
	if !tt.HasText("String · 10 字符") || !tt.HasText("secret-xyz") {
		t.Fatalf("expected side inspector to show node type summary and full value; texts=%q", tt.Texts())
	}

	// Copy buttons inside side inspector still work cleanly.
	if err := tt.Click("复制 Value"); err != nil {
		t.Fatalf("click 复制 Value in side inspector: %v", err)
	}
	tt.Frame()
	if len(copied) != 1 || copied[0] != "secret-xyz" {
		t.Fatalf("copied from side inspector = %v, want [secret-xyz]", copied)
	}

	// Toggle input pane back restores editor.
	if err := tt.Click("切换输入区"); err != nil {
		t.Fatalf("restore input pane: %v", err)
	}
	tt.Frame()
	if _, ok := tt.Find("JSON 输入"); !ok {
		t.Fatal("JSON 输入 should reappear after toggling back")
	}

	// 4. Keyboard Left/Right navigation on the tree list.
	if err := tt.Click("JSON.service"); err != nil {
		t.Fatalf("click JSON.service: %v", err)
	}
	tt.Frame()
	// JSON.service is expanded -> KeyLeft collapses it.
	tt.Key(0, ui.KeyLeft)
	tt.Frame()
	if _, ok := tt.Find("JSON.service.name"); ok {
		t.Fatal("KeyLeft on expanded JSON.service should collapse it")
	}
	// KeyRight expands it again; second KeyRight moves selection to first child (JSON.service.name).
	tt.Key(0, ui.KeyRight)
	tt.Frame()
	if _, ok := tt.Find("JSON.service.name"); !ok {
		t.Fatal("KeyRight on collapsed JSON.service should expand it")
	}
	tt.Key(0, ui.KeyRight)
	tt.Frame()
	if !tt.HasText("JSON.service.name") {
		t.Fatalf("second KeyRight should select first child; texts=%q", tt.Texts())
	}
	// KeyLeft on leaf moves back to parent (JSON.service).
	tt.Key(0, ui.KeyLeft)
	tt.Frame()
	if err := tt.Click("复制路径"); err != nil {
		t.Fatalf("click 复制路径: %v", err)
	}
	tt.Frame()
	if len(copied) != 2 || copied[1] != "JSON.service" {
		t.Fatalf("KeyLeft from leaf should select parent JSON.service; copied=%v", copied)
	}

	if u := tt.Untracked(); len(u) > 0 {
		t.Errorf("tt untracked reads: %v", u)
	}
	if st := tt.StaticEffects(); len(st) > 0 {
		t.Errorf("tt static effects: %v", st)
	}
}

func TestViewSearchHighlightOffscreenLightAndDark(t *testing.T) {
	f := New(nil)
	sample := `{"alpha":"normal","targetA":"hit-1","beta":123,"targetB":"hit-2","gamma":true,"targetC":"hit-3"}`

	var uiCtx *ui.Context
	tt := ui.NewTester(func() {
		uiCtx = ui.Current()
		uiCtx.SetTheme(theme.LightTheme())
		f.RenderView(feature.ViewHost{
			InitialInput: &feature.InputPayload{Kind: feature.InputText, Text: sample},
		})
	}, 720, 480)
	defer tt.Close()
	tt.SetScale(2)
	tt.Frame()

	rowRect := func(label string) ui.Rect {
		r, ok := tt.Find(label)
		if !ok {
			t.Fatalf("row %q not found", label)
		}
		return r
	}
	sampleBG := func(label string) color.RGBA {
		r := rowRect(label)
		img := tt.Image()
		// Sample right-side interior background where no text glyphs appear.
		px := int((r.X + r.W - 8) * 2)
		py := int((r.Y + r.H/2) * 2)
		return img.RGBAAt(px, py)
	}
	sampleBorderTop := func(label string) color.RGBA {
		r := rowRect(label)
		img := tt.Image()
		px := int((r.X + r.W - 12) * 2)
		py := int(r.Y*2) + 1
		return img.RGBAAt(px, py)
	}
	wantHex := func(got color.RGBA, hex string, desc string) {
		t.Helper()
		want := s.Hex(hex)
		diff := func(a, b uint8) int {
			if a > b {
				return int(a - b)
			}
			return int(b - a)
		}
		if diff(got.R, want.R) > 3 || diff(got.G, want.G) > 3 || diff(got.B, want.B) > 3 {
			t.Fatalf("%s: got RGBA(%d,%d,%d,%d), want ~%s (%d,%d,%d)",
				desc, got.R, got.G, got.B, got.A, hex, want.R, want.G, want.B)
		}
	}

	// Baseline before search: all target rows share normal result field background.
	baseAlpha := sampleBG("JSON.alpha")
	wantHex(baseAlpha, theme.LightColors.BgResultField, "light baseline alpha")
	wantHex(sampleBG("JSON.targetA"), theme.LightColors.BgResultField, "light baseline targetA")

	// Open search and match 3 rows ("target").
	if err := tt.Click("搜索节点"); err != nil {
		t.Fatalf("click 搜索节点: %v", err)
	}
	tt.Frame()
	if err := tt.Focus("搜索节点输入"); err != nil {
		t.Fatalf("focus 搜索节点输入: %v", err)
	}
	tt.Type("target")
	tt.Frame()
	if !tt.HasText("1/3") {
		t.Fatalf("expected 1/3 match counter; texts=%q", tt.Texts())
	}

	// Light mode: 1/3 (targetA) gets current match fill + border; 2/3 & 3/3 get soft match fill; alpha unchanged.
	wantHex(sampleBG("JSON.alpha"), theme.LightColors.BgResultField, "light non-match alpha")
	wantHex(sampleBG("JSON.targetA"), theme.LightColors.BgSearchMatchCurrent, "light current match targetA bg")
	wantHex(sampleBorderTop("JSON.targetA"), theme.LightColors.BorderSearchMatchCurrent, "light current match targetA border")
	wantHex(sampleBG("JSON.targetB"), theme.LightColors.BgSearchMatch, "light other match targetB bg")
	wantHex(sampleBG("JSON.targetC"), theme.LightColors.BgSearchMatch, "light other match targetC bg")

	// Jump to 2/3 (targetB): targetA degrades to other-match, targetB becomes current-match.
	if err := tt.Click("下一处匹配"); err != nil {
		t.Fatalf("click 下一处匹配: %v", err)
	}
	tt.Frame()
	if !tt.HasText("2/3") {
		t.Fatalf("expected 2/3 match counter; texts=%q", tt.Texts())
	}
	wantHex(sampleBG("JSON.targetA"), theme.LightColors.BgSearchMatch, "light after jump targetA bg")
	wantHex(sampleBG("JSON.targetB"), theme.LightColors.BgSearchMatchCurrent, "light after jump targetB bg")
	wantHex(sampleBorderTop("JSON.targetB"), theme.LightColors.BorderSearchMatchCurrent, "light after jump targetB border")

	// Switch to Dark mode at 2x scale: verify dark match & current-match tokens.
	uiCtx.SetTheme(theme.DarkTheme())
	tt.SetDark(true)
	tt.Frame()
	wantHex(sampleBG("JSON.alpha"), theme.DarkColors.BgResultField, "dark non-match alpha")
	wantHex(sampleBG("JSON.targetA"), theme.DarkColors.BgSearchMatch, "dark other match targetA bg")
	wantHex(sampleBG("JSON.targetB"), theme.DarkColors.BgSearchMatchCurrent, "dark current match targetB bg")
	wantHex(sampleBorderTop("JSON.targetB"), theme.DarkColors.BorderSearchMatchCurrent, "dark current match targetB border")
	wantHex(sampleBG("JSON.targetC"), theme.DarkColors.BgSearchMatch, "dark other match targetC bg")

	// Close search bar: all match highlights disappear; targetB remains selected with BgSelected.
	if err := tt.Click("关闭搜索"); err != nil {
		t.Fatalf("click 关闭搜索: %v", err)
	}
	tt.Frame()
	wantHex(sampleBG("JSON.alpha"), theme.DarkColors.BgResultField, "dark closed alpha")
	wantHex(sampleBG("JSON.targetA"), theme.DarkColors.BgResultField, "dark closed targetA")
	wantHex(sampleBG("JSON.targetB"), theme.DarkColors.BgSelected, "dark closed selected targetB")
	wantHex(sampleBG("JSON.targetC"), theme.DarkColors.BgResultField, "dark closed targetC")

	if u := tt.Untracked(); len(u) > 0 {
		t.Errorf("tt untracked reads: %v", u)
	}
	if st := tt.StaticEffects(); len(st) > 0 {
		t.Errorf("tt static effects: %v", st)
	}
}

func TestViewSearchHighlightLargeMatchCap500(t *testing.T) {
	var b strings.Builder
	b.WriteByte('{')
	for i := 0; i < 600; i++ {
		if i > 0 {
			b.WriteByte(',')
		}
		fmt.Fprintf(&b, `"hit_%03d":%d`, i, i)
	}
	b.WriteByte('}')

	f := New(nil)
	tt := ui.NewTester(func() {
		ui.Current().SetTheme(theme.LightTheme())
		f.RenderView(feature.ViewHost{
			InitialInput: &feature.InputPayload{Kind: feature.InputText, Text: b.String()},
		})
	}, 720, 480)
	defer tt.Close()
	tt.Frame()

	if err := tt.Click("搜索节点"); err != nil {
		t.Fatalf("click 搜索节点: %v", err)
	}
	tt.Frame()
	if err := tt.Focus("搜索节点输入"); err != nil {
		t.Fatalf("focus 搜索节点输入: %v", err)
	}
	tt.Type("hit_")
	tt.Frame()
	if !tt.HasText("1/500") {
		t.Fatalf("expected 500 capped matches (1/500); texts=%q", tt.Texts())
	}

	// Scroll down through the virtualized list with 500 active matches and verify jumping works.
	treeRect, ok := tt.Find("JSON 树形区域")
	if !ok {
		t.Fatal("JSON 树形区域 not found")
	}
	tt.Wheel(ui.Point{X: treeRect.X + 40, Y: treeRect.Y + 40}, 0, -240, false, 0)
	tt.Frame()

	if err := tt.Click("上一处匹配"); err != nil {
		t.Fatalf("click 上一处匹配: %v", err)
	}
	tt.Frame()
	if !tt.HasText("500/500") {
		t.Fatalf("expected wrap to 500/500; texts=%q", tt.Texts())
	}

	if err := tt.Click("关闭搜索"); err != nil {
		t.Fatalf("click 关闭搜索: %v", err)
	}
	tt.Frame()

	if u := tt.Untracked(); len(u) > 0 {
		t.Errorf("tt untracked reads: %v", u)
	}
	if st := tt.StaticEffects(); len(st) > 0 {
		t.Errorf("tt static effects: %v", st)
	}
}
