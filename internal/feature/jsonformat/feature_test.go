package jsonformatfeature

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	"atools/internal/feature"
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

	check := func(path string, wantSpanCount int, wantLastText string) {
		t.Helper()
		row, ok := byPath[path]
		if !ok {
			t.Fatalf("missing row %q", path)
		}
		spans := BuildRowSpans(row)
		if len(spans) != wantSpanCount {
			t.Fatalf("%s: got %d spans, want %d (%+v)", path, len(spans), wantSpanCount, spans)
		}
		if spans[len(spans)-1].Text != wantLastText {
			t.Fatalf("%s: last span text = %q, want %q", path, spans[len(spans)-1].Text, wantLastText)
		}
	}

	check("JSON.s", 3, `"hi"`)
	check("JSON.n", 3, "42")
	check("JSON.b", 3, "true")
	check("JSON.nil", 3, "null")
	check("JSON.obj", 3, "{…} 1 key")
	check("JSON.arr", 3, "[…] 2 items")
	check("JSON.empty", 3, "{}")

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
