package graphics

import (
	"bytes"
	"image"
	"image/png"
	"strings"
	"testing"
)

func TestParseReplies(t *testing.T) {
	cases := []struct {
		reply string
		want  Terminal
	}{
		{"\x1b[6;20;9t\x1b[?62;4;22c", Terminal{CellW: 9, CellH: 20}},
		{"\x1b[?62;4c", Terminal{CellW: 8, CellH: 16}}, // fallback size
		{"\x1b[6;20;9t\x1b[?62;22c", Terminal{}},       // no Sixel
		{"\x1b[?64;14c", Terminal{}},                   // 14 is not 4
		{"", Terminal{}},
	}
	for _, c := range cases {
		if got := parseReplies(c.reply, 8, 16); got != c.want {
			t.Errorf("parseReplies(%q) = %+v, want %+v", c.reply, got, c.want)
		}
	}
}

func TestEncodeFitsAndHasNoNewline(t *testing.T) {
	var file bytes.Buffer
	if err := png.Encode(&file, image.NewRGBA(image.Rect(0, 0, 300, 400))); err != nil {
		t.Fatal(err)
	}
	out, width, err := Encode(file.Bytes(), 400, 200)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(out, "\x1bP") || !strings.HasSuffix(out, "\x1b\\") || strings.Contains(out, "\n") {
		t.Fatalf("unexpected sequence: %.60q", out)
	}
	// 300x400 into 400x200: height 198 after rounding to bands, width 150.
	if width != 150 {
		t.Fatalf("width = %d, want 150", width)
	}
}
