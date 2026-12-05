package pdfout

import (
	"bytes"
	"errors"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestRenderedPages(t *testing.T) {
	renderer, err := exec.LookPath("pdftoppm")
	if err != nil {
		t.Skip("Poppler unavailable")
	}
	var data bytes.Buffer
	w, err := New(&data)
	if err != nil {
		t.Fatal(err)
	}
	source := image.NewNRGBA(image.Rect(0, 0, 96, 80))
	page := source.SubImage(image.Rect(16, 8, 80, 56)).(*image.NRGBA)
	red := color.NRGBA{R: 200, A: 255}
	blue := color.NRGBA{B: 200, A: 255}
	draw.Draw(page, page.Bounds(), image.NewUniform(red), image.Point{}, draw.Src)
	draw.Draw(page, image.Rect(16, 32, 80, 56), image.NewUniform(blue), image.Point{}, draw.Src)
	for _, size := range []image.Point{{64, 48}, {32, 24}} {
		if err := w.AddPage(page, float64(size.X), float64(size.Y)); err != nil {
			t.Fatal(err)
		}
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	path := filepath.Join(dir, "pages.pdf")
	if err := os.WriteFile(path, data.Bytes(), 0600); err != nil {
		t.Fatal(err)
	}
	if output, err := exec.Command(renderer, "-r", "72", "-png", path, filepath.Join(dir, "page")).CombinedOutput(); err != nil {
		t.Fatalf("render: %v: %s", err, output)
	}
	for name, size := range map[string]image.Point{"page-1.png": {64, 48}, "page-2.png": {32, 24}} {
		pixels, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			t.Fatal(err)
		}
		img, err := png.Decode(bytes.NewReader(pixels))
		if err != nil {
			t.Fatal(err)
		}
		if img.Bounds().Size() != size {
			t.Fatalf("%s: got %v, want %v", name, img.Bounds().Size(), size)
		}
		for y, want := range map[int]color.NRGBA{size.Y / 4: red, size.Y * 3 / 4: blue} {
			got := color.NRGBAModel.Convert(img.At(size.X/2, y)).(color.NRGBA)
			if got != want {
				t.Fatalf("%s row %d: got %v, want %v", name, y, got, want)
			}
		}
	}
}

func TestTransparentPageCannotBeFinalized(t *testing.T) {
	var data bytes.Buffer
	w, err := New(&data)
	if err != nil {
		t.Fatal(err)
	}
	page := image.NewNRGBA(image.Rect(0, 0, 1, 1))
	page.SetNRGBA(0, 0, color.NRGBA{R: 128, A: 0})
	if err := w.AddPage(page, 1, 1); err == nil {
		t.Fatal("accepted a transparent pixel")
	}
	if err := w.Close(); err == nil {
		t.Fatal("finalized a partially written page")
	}
}

type shortWriter struct{}

func (shortWriter) Write(p []byte) (int, error) { return len(p) - 1, nil }

func TestShortWrite(t *testing.T) {
	if _, err := New(shortWriter{}); !errors.Is(err, io.ErrShortWrite) {
		t.Fatalf("got %v, want short write", err)
	}
}
