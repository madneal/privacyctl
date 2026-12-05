package native

import (
	"image"
	"math"
	"strings"
	"unicode/utf8"
)

// Box uses normalized coordinates relative to the upright image's top-left corner.
type Box struct {
	X, Y, W, H float64
}

type Glyph struct {
	Start, End int
	Box        Box
}

type Observation struct {
	Kind   string
	Text   string
	Box    Box
	Glyphs []Glyph
	pixels *image.NRGBA
}

func (o Observation) NumberBox(start, end int) (Box, bool) {
	if start < 0 || end <= start || end > len(o.Text) ||
		!utf8.RuneStart(o.Text[start]) || (end < len(o.Text) && !utf8.RuneStart(o.Text[end])) {
		return Box{}, false
	}
	if strings.TrimSpace(o.Text[:start]) == "" && strings.TrimSpace(o.Text[end:]) == "" {
		return o.Box, o.Box.W > 0 && o.Box.H > 0
	}
	x1, y1, x2, y2 := 1.0, 1.0, 0.0, 0.0
	cursor := start
	var firstWidth, lastWidth float64
	for _, glyph := range o.Glyphs {
		if glyph.End <= start || glyph.Start >= end {
			continue
		}
		if glyph.Start < cursor || glyph.End > end || glyph.End <= glyph.Start ||
			strings.TrimSpace(o.Text[cursor:glyph.Start]) != "" {
			return Box{}, false
		}
		b := glyph.Box
		if firstWidth == 0 {
			firstWidth = b.W
		}
		lastWidth = b.W
		x1, y1 = min(x1, b.X), min(y1, b.Y)
		x2, y2 = max(x2, b.X+b.W), max(y2, b.Y+b.H)
		cursor = glyph.End
	}
	if strings.TrimSpace(o.Text[cursor:end]) != "" || x1 >= x2 || y1 >= y2 {
		return Box{}, false
	}

	// Some Vision revisions return the entire word for each character. A label
	// and a number sharing that rectangle cannot safely be masked separately.
	for _, glyph := range o.Glyphs {
		if glyph.End <= start || glyph.Start >= end {
			b := glyph.Box
			w := max(0, min(x2, b.X+b.W)-max(x1, b.X))
			h := max(0, min(y2, b.Y+b.H)-max(y1, b.Y))
			if w*h > 0.5*b.W*b.H {
				return Box{}, false
			}
		}
	}
	if o.pixels != nil {
		x1 = glyphGap(o.pixels, x1, y1, y2, firstWidth)
		x2 = glyphGap(o.pixels, x2, y1, y2, lastWidth)
	}
	return Box{x1, y1, x2 - x1, y2 - y1}, x1 < x2
}

// Vision's approximate range sometimes places an edge a few pixels inside
// the adjacent character. Snap to a nearby paper-colored gutter when present.
func glyphGap(img *image.NRGBA, edge, top, bottom, charWidth float64) float64 {
	w, h := img.Rect.Dx(), img.Rect.Dy()
	x := int(math.Round(edge * float64(w)))
	y1 := max(0, int(math.Floor(top*float64(h))))
	y2 := min(h, int(math.Ceil(bottom*float64(h))))
	radius := int(min(charWidth*float64(w)/3, float64(y2-y1)/4))
	if radius < 1 || x < 1 || x >= w || y1 >= y2 {
		return edge
	}
	paper := func(col int) bool {
		if col < 0 || col >= w {
			return false
		}
		for y := y1; y < y2; y++ {
			i := y*img.Stride + col*4
			rgb := img.Pix[i : i+3]
			if min(rgb[0], rgb[1], rgb[2]) < 208 {
				return false
			}
		}
		return true
	}
	// Two clear columns leave room for floor/ceil rounding when painting.
	for distance := 0; distance <= radius; distance++ {
		for _, col := range [2]int{x - distance, x + distance} {
			if paper(col-1) && paper(col) {
				return float64(col) / float64(w)
			}
		}
	}
	return edge
}
