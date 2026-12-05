//go:build darwin && cgo

package native

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"os"
	"path/filepath"
	"testing"
)

func TestTransparentPixelsBecomeOpaque(t *testing.T) {
	img := image.NewNRGBA(image.Rect(0, 0, 3, 1))
	img.SetNRGBA(1, 0, color.NRGBA{R: 255, A: 128})
	img.SetNRGBA(2, 0, color.NRGBA{R: 150, A: 0})
	path := filepath.Join(t.TempDir(), "transparent.png")
	file, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := png.Encode(file, img); err != nil {
		t.Fatal(err)
	}
	if err := file.Close(); err != nil {
		t.Fatal(err)
	}
	doc, err := Open(path, 72)
	if err != nil {
		t.Fatal(err)
	}
	defer doc.Close()
	pixels, _, _, err := doc.Page(0)
	if err != nil {
		t.Fatal(err)
	}
	blank := pixels.NRGBAAt(2, 0)
	part := pixels.NRGBAAt(1, 0)
	if blank != (color.NRGBA{255, 255, 255, 255}) || part.A != 255 || part.R < 250 || part.G < 95 || part.G > 210 {
		t.Fatalf("unexpected composited pixels: %v, %v", blank, part)
	}
}

func TestUprightJPEG(t *testing.T) {
	source := image.NewRGBA(image.Rect(0, 0, 40, 20))
	for y := 0; y < 20; y++ {
		for x := 0; x < 40; x++ {
			c := color.RGBA{B: 255, A: 255}
			if y < 10 {
				c = color.RGBA{R: 255, A: 255}
			}
			source.SetRGBA(x, y, c)
		}
	}
	var encoded bytes.Buffer
	if err := jpeg.Encode(&encoded, source, nil); err != nil {
		t.Fatal(err)
	}
	// APP1 EXIF orientation 6 is a 90-degree clockwise display rotation.
	app1 := []byte{0xff, 0xe1, 0, 34, 'E', 'x', 'i', 'f', 0, 0, 'M', 'M', 0, 42, 0, 0, 0, 8, 0, 1, 1, 18, 0, 3, 0, 0, 0, 1, 0, 6, 0, 0, 0, 0, 0, 0}
	jpg := append([]byte{0xff, 0xd8}, app1...)
	jpg = append(jpg, encoded.Bytes()[2:]...)
	path := filepath.Join(t.TempDir(), "证件.jpg")
	if err := os.WriteFile(path, jpg, 0600); err != nil {
		t.Fatal(err)
	}
	doc, err := Open(path, 72)
	if err != nil {
		t.Fatal(err)
	}
	defer doc.Close()
	img, w, h, err := doc.Page(0)
	if err != nil {
		t.Fatal(err)
	}
	if w != 20 || h != 40 || img.Bounds().Size() != image.Pt(20, 40) {
		t.Fatalf("upright size: %v (%v × %v)", img.Bounds(), w, h)
	}
	left, right := img.NRGBAAt(4, 20), img.NRGBAAt(15, 20)
	if left.B < 200 || right.R < 200 || left.A != 255 || right.A != 255 {
		t.Fatalf("unexpected upright pixels: left %v right %v", left, right)
	}
}

func TestPDFCropAt200DPI(t *testing.T) {
	stream := "1 0 0 rg 20 10 10 30 re f\n"
	appearance := "0 g 0 0 10 10 re f\n"
	objects := []string{
		"<< /Type /Catalog /Pages 2 0 R >>",
		"<< /Type /Pages /Count 2 /Kids [3 0 R 5 0 R] >>",
		"<< /Type /Page /Parent 2 0 R /MediaBox [0 0 100 100] /CropBox [20 10 80 40] /Rotate 90 /Resources << >> /Contents 4 0 R /Annots [6 0 R] >>",
		fmt.Sprintf("<< /Length %d >>\nstream\n%sendstream", len(stream), stream),
		"<< /Type /Page /Parent 2 0 R /MediaBox [0 0 100 100] /CropBox [20 10 80 40] /Resources << >> /Contents 4 0 R /Annots [6 0 R] >>",
		"<< /Type /Annot /Subtype /Square /Rect [20 10 30 20] /F 4 /AP << /N 7 0 R >> >>",
		fmt.Sprintf("<< /Type /XObject /Subtype /Form /BBox [0 0 10 10] /Resources << >> /Length %d >>\nstream\n%sendstream", len(appearance), appearance),
	}
	var pdf bytes.Buffer
	pdf.WriteString("%PDF-1.4\n")
	var offsets []int
	for i, obj := range objects {
		offsets = append(offsets, pdf.Len())
		fmt.Fprintf(&pdf, "%d 0 obj\n%s\nendobj\n", i+1, obj)
	}
	start := pdf.Len()
	fmt.Fprintf(&pdf, "xref\n0 %d\n0000000000 65535 f \n", len(objects)+1)
	for _, offset := range offsets {
		fmt.Fprintf(&pdf, "%010d 00000 n \n", offset)
	}
	fmt.Fprintf(&pdf, "trailer\n<< /Size %d /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n", len(objects)+1, start)
	path := filepath.Join(t.TempDir(), "crop.pdf")
	if err := os.WriteFile(path, pdf.Bytes(), 0600); err != nil {
		t.Fatal(err)
	}
	doc, err := Open(path, 200)
	if err != nil {
		t.Fatal(err)
	}
	defer doc.Close()
	for index, tc := range []struct {
		w, h                            float64
		size, redAt, whiteAt, overlayAt image.Point
	}{
		{30, 60, image.Pt(84, 167), image.Pt(78, 5), image.Pt(42, 100), image.Pt(9, 9)},
		{60, 30, image.Pt(167, 84), image.Pt(5, 3), image.Pt(100, 42), image.Pt(10, 74)},
	} {
		img, w, h, err := doc.Page(index)
		if err != nil {
			t.Fatal(err)
		}
		if w != tc.w || h != tc.h || img.Bounds().Size() != tc.size {
			t.Fatalf("page %d crop: %v (%v × %v)", index, img.Bounds(), w, h)
		}
		red, white := img.NRGBAAt(tc.redAt.X, tc.redAt.Y), img.NRGBAAt(tc.whiteAt.X, tc.whiteAt.Y)
		overlay := img.NRGBAAt(tc.overlayAt.X, tc.overlayAt.Y)
		if overlay.R > 5 || overlay.G > 5 || overlay.B > 5 {
			t.Fatalf("page %d did not flatten annotation: %v", index, overlay)
		}
		if red.R < 250 || red.G > 5 || white.G < 250 || white.A != 255 {
			t.Fatalf("page %d unexpected crop pixels: %v, %v", index, red, white)
		}
	}
}
