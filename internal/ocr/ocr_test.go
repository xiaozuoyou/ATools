package ocr

import "testing"

func TestFormatBlocksPreservesLinesParagraphsAndSameLine(t *testing.T) {
	if got := FormatBlocks(nil); got != "" {
		t.Fatalf("FormatBlocks(nil) = %q, want empty", got)
	}
	if got := FormatBlocks([]TextBlock{{Text: "   \t "}}); got != "" {
		t.Fatalf("FormatBlocks(whitespace) = %q, want empty", got)
	}

	// Blocks without bounding box fall back to newline separation.
	got := FormatBlocks([]TextBlock{
		{Text: "第一行"},
		{Text: "Second line"},
	})
	if got != "第一行\nSecond line" {
		t.Fatalf("no-box FormatBlocks = %q", got)
	}

	// Vision coordinates: Y=1 is top, Y=0 is bottom.
	blocks := []TextBlock{
		{Text: "Hello", X: 0.05, Y: 0.80, W: 0.20, H: 0.06},
		{Text: "World", X: 0.30, Y: 0.805, W: 0.22, H: 0.06}, // same line
		{Text: "第二行内容", X: 0.05, Y: 0.71, W: 0.40, H: 0.06}, // normal line gap (0.80 - 0.77 = 0.03 <= 0.054)
		{Text: "新段落开始", X: 0.05, Y: 0.52, W: 0.40, H: 0.06}, // paragraph gap (0.71 - 0.58 = 0.13 > 0.054)
	}
	want := "Hello World\n第二行内容\n\n新段落开始"
	if got := FormatBlocks(blocks); got != want {
		t.Fatalf("FormatBlocks = %q, want %q", got, want)
	}
}
