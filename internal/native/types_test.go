package native

import (
	"image"
	"image/draw"
	"math"
	"strings"
	"testing"
)

func TestNumberBoxPreservesAdjacentText(t *testing.T) {
	line := Observation{Text: "号１２ ３元", Box: Box{0, .25, .9, .1}}
	edge := []float64{0, .15, .30, .45, .48, .63, .9}
	var glyph int
	for start, r := range line.Text {
		if r != ' ' {
			line.Glyphs = append(line.Glyphs, Glyph{start, start + len(string(r)), Box{edge[glyph], .25, edge[glyph+1] - edge[glyph], .1}})
		}
		glyph++
	}
	start, end := strings.Index(line.Text, "１"), strings.Index(line.Text, "元")
	box, ok := line.NumberBox(start, end)
	if !ok || math.Abs(box.X-.15) > 1e-10 || math.Abs(box.W-.48) > 1e-10 {
		t.Fatalf("got %v, %v", box, ok)
	}
	if _, ok := line.NumberBox(start+1, end); ok {
		t.Fatal("matched part of a UTF-8 character")
	}
	line.Glyphs[0].Box = line.Glyphs[1].Box
	if _, ok := line.NumberBox(start, end); ok {
		t.Fatal("accepted a box shared by label and number")
	}
	line.Glyphs = nil
	if _, ok := line.NumberBox(start, end); ok {
		t.Fatal("used whole-line fallback for a partial match")
	}
	line.Text = " 13800000000 "
	if box, ok := line.NumberBox(1, 12); !ok || box != line.Box {
		t.Fatal("standalone number should use line geometry")
	}
}

func TestNumberEdgeKeepsNeighborInk(t *testing.T) {
	img := image.NewNRGBA(image.Rect(0, 0, 80, 30))
	draw.Draw(img, img.Bounds(), image.White, image.Point{}, draw.Src)
	for _, box := range []image.Rectangle{image.Rect(14, 5, 25, 25), image.Rect(30, 5, 43, 25), image.Rect(45, 5, 60, 25)} {
		draw.Draw(img, box, image.Black, image.Point{}, draw.Src)
	}
	o := Observation{Text: "号12元", Box: Box{0, 0, 1, 1}, pixels: img,
		Glyphs: []Glyph{
			{0, 3, Box{0, 0, .15, 1}},
			{3, 4, Box{.16, 0, .2, 1}},
			{4, 5, Box{.36, 0, .21, 1}},
			{5, 8, Box{.57, 0, .23, 1}},
		},
	}
	b, ok := o.NumberBox(3, 5)
	if !ok {
		t.Fatal("missing number box")
	}
	left, right := int(math.Floor(b.X*80)), int(math.Ceil((b.X+b.W)*80))
	if left > 14 || right < 43 || right > 45 {
		t.Fatalf("refinement clipped number or overlapped suffix: %d..%d", left, right)
	}
}
