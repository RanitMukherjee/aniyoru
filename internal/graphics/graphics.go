// Package graphics draws images in terminals that support Sixel.
package graphics

import (
	"bytes"
	"image"
	_ "image/jpeg" // posters are usually WebP, sometimes JPEG or PNG
	_ "image/png"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/mattn/go-sixel"
	"golang.org/x/image/draw"
	_ "golang.org/x/image/webp"
)

// Terminal describes Sixel support. The zero value means no images.
type Terminal struct {
	CellW, CellH int // size of one character cell in pixels
}

// Supported reports whether images can be drawn.
func (t Terminal) Supported() bool { return t.CellW > 0 && t.CellH > 0 }

var (
	attributesRE = regexp.MustCompile("\x1b\\[\\?([0-9;]*)c")
	cellSizeRE   = regexp.MustCompile("\x1b\\[6;([0-9]+);([0-9]+)t")
)

// parseReplies reads the answers to the device attribute and cell size
// queries. Attribute 4 means Sixel. fallbackW and fallbackH are used when the
// terminal does not report its cell size.
func parseReplies(reply string, fallbackW, fallbackH int) Terminal {
	m := attributesRE.FindStringSubmatch(reply)
	if m == nil || !slices.Contains(strings.Split(m[1], ";"), "4") {
		return Terminal{}
	}
	t := Terminal{CellW: fallbackW, CellH: fallbackH}
	if s := cellSizeRE.FindStringSubmatch(reply); s != nil {
		t.CellH, _ = strconv.Atoi(s[1])
		t.CellW, _ = strconv.Atoi(s[2])
	}
	if !t.Supported() {
		return Terminal{}
	}
	return t
}

// Encode turns an image file into a Sixel sequence that fits in maxW by maxH
// pixels, keeping its shape, and reports the width it came out at.
func Encode(file []byte, maxW, maxH int) (string, int, error) {
	src, _, err := image.Decode(bytes.NewReader(file))
	if err != nil {
		return "", 0, err
	}
	b := src.Bounds()
	w, h := maxW, b.Dy()*maxW/max(1, b.Dx())
	if h > maxH {
		w, h = b.Dx()*maxH/max(1, b.Dy()), maxH
	}
	// Sixel is drawn in bands six pixels high; a partial band could spill into
	// the row below the space reserved for the image.
	h -= h % 6
	if w < 1 || h < 6 {
		return "", 0, nil
	}
	dst := image.NewRGBA(image.Rect(0, 0, w, h))
	draw.CatmullRom.Scale(dst, dst.Bounds(), src, b, draw.Src, nil)

	var out bytes.Buffer
	enc := sixel.NewEncoder(&out)
	enc.Dither = true
	if err := enc.Encode(dst); err != nil {
		return "", 0, err
	}
	return out.String(), w, nil
}
