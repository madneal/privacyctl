package main

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"privacyctl/internal/native"
)

func TestNumberOnlyOutput(t *testing.T) {
	const idLine = "公民身份号码 11010519491231002X"
	const mixed = "温馨提醒：请拨打13800138000办理，费用50元"
	idPrefix := len("公民身份号码 ")
	prefix := len("温馨提醒：请拨打")
	observations := []native.Observation{
		{Kind: "text", Text: idLine, Box: native.Box{X: .02, Y: .15, W: .9, H: .1}},
		{Kind: "text", Text: mixed, Box: native.Box{X: .02, Y: .35, W: .9, H: .1}},
		{Kind: "face", Box: native.Box{X: .2, Y: .5, W: .1, H: .1}},
		{Kind: "barcode", Box: native.Box{X: .7, Y: .5, W: .1, H: .1}},
	}
	for i := 0; i < len("11010519491231002X"); i++ {
		observations[0].Glyphs = append(observations[0].Glyphs, native.Glyph{Start: idPrefix + i, End: idPrefix + i + 1, Box: native.Box{X: .3 + float64(i)*.02, Y: .15, W: .02, H: .1}})
	}
	for i := 0; i < len("13800138000"); i++ {
		observations[1].Glyphs = append(observations[1].Glyphs, native.Glyph{Start: prefix + i, End: prefix + i + 1, Box: native.Box{X: .3 + float64(i)*.02, Y: .35, W: .02, H: .1}})
	}
	lines, count := analyzeNumbers(observations)
	barcodes := detectBarcodes(observations)
	if count != 2 || len(barcodes) != 1 {
		t.Fatalf("number matches: %d, barcodes: %d", count, len(barcodes))
	}
	var dst bytes.Buffer
	if err := writeText(&dst, lines, nil); err != nil {
		t.Fatal(err)
	}
	want := "公民身份号码 [citizen_id]\n温馨提醒：请拨打[phone]办理，费用50元\n"
	if got := dst.String(); got != want {
		t.Fatalf("text output = %q, want %q", got, want)
	}
	report, err := locateNumbers(1, lines, barcodes, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(report.Regions) != 3 || report.Regions[0].Types[0] != "citizen_id" || report.Regions[1].Types[0] != "phone" || report.Regions[2].Types[0] != "barcode" {
		t.Fatalf("wrong regions: %#v", report.Regions)
	}
	box := report.Regions[1].Rect
	if math.Abs(box[0]-.3) > .005 || math.Abs(box[2]-.22) > .005 {
		t.Errorf("expected only number pixels, got %v", box)
	}
	lines[1].observation.Glyphs = nil
	if _, err := locateNumbers(1, lines, barcodes, nil); err == nil {
		t.Fatal("mixed line silently accepted without number coordinates")
	}
}

func TestExplicitManualTextMask(t *testing.T) {
	lines, _ := analyzeNumbers([]native.Observation{{Kind: "text", Text: "人工圈选", Box: native.Box{X: .1, Y: .05, W: .4, H: .1}}})
	var dst bytes.Buffer
	if err := writeText(&dst, lines, []region{{[]string{"manual"}, [4]float64{.3, .05, .12, .1}}}); err != nil || dst.String() != "[manual]\n" {
		t.Fatalf("manual text mask = %q, %v", dst.String(), err)
	}
}

func TestExportProtectsOriginalAndAllowsOverwritingOutput(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "original.png")
	src := image.NewNRGBA(image.Rect(0, 0, 16, 16))
	for i := range src.Pix {
		src.Pix[i] = 255
	}
	var pngBuf bytes.Buffer
	if err := png.Encode(&pngBuf, src); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(input, pngBuf.Bytes(), 0600); err != nil {
		t.Fatal(err)
	}

	// Refuses to overwrite the input file itself (both positional and -o).
	for _, args := range [][]string{
		{"redact", "--manual-only", "--mask", "1:0,0,0.5,0.5", input, input},
		{"redact", "--manual-only", "--mask", "1:0,0,0.5,0.5", "-o", input, input},
	} {
		err := run(args, &bytes.Buffer{}, &bytes.Buffer{})
		data, readErr := os.ReadFile(input)
		if err == nil || readErr != nil || !bytes.Equal(data, pngBuf.Bytes()) {
			t.Fatalf("input file was not protected for %v: err=%v readErr=%v", args, err, readErr)
		}
	}

	// Allows positional <input> <output> and overwrites an existing output file.
	output := filepath.Join(dir, "out.png")
	if err := os.WriteFile(output, []byte("stale"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := run([]string{"redact", "--manual-only", "--mask", "1:0,0,0.5,0.5", input, output}, &bytes.Buffer{}, &bytes.Buffer{}); err != nil {
		t.Fatalf("positional overwrite failed: %v", err)
	}
	data, err := os.ReadFile(output)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) == "stale" {
		t.Fatal("output file was not overwritten")
	}
	decoded, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		t.Fatalf("overwritten output is not a valid PNG: %v", err)
	}
	if r, g, b, _ := decoded.At(2, 2).RGBA(); r|g|b != 0 {
		t.Fatal("expected masked region to be black")
	}

	// Also supports legacy -o flag overwriting existing output.
	if err := run([]string{"redact", "--manual-only", "--mask", "1:0.5,0.5,0.5,0.5", "-o", output, input}, &bytes.Buffer{}, &bytes.Buffer{}); err != nil {
		t.Fatalf("-o overwrite failed: %v", err)
	}

	// Rejects mixing -o with two positional arguments.
	if err := run([]string{"redact", "--manual-only", "--mask", "1:0,0,0.5,0.5", "-o", output, input, output}, &bytes.Buffer{}, &bytes.Buffer{}); err == nil {
		t.Fatal("accepted ambiguous -o with two positional arguments")
	}
}

func TestPaintAndPNGDropHiddenRGB(t *testing.T) {
	img := image.NewNRGBA(image.Rect(0, 0, 8, 8))
	for j := range img.Pix {
		img.Pix[j] = 255
	}
	paint(img, []region{{[]string{"manual"}, [4]float64{.2, .2, .3, .3}}})
	var out bytes.Buffer
	if err := png.Encode(&out, img); err != nil {
		t.Fatal(err)
	}
	back, err := png.Decode(&out)
	if err != nil {
		t.Fatal(err)
	}
	for _, at := range []image.Point{{1, 1}, {2, 2}, {3, 3}} {
		if r, g, b, a := back.At(at.X, at.Y).RGBA(); r|g|b != 0 || a != 65535 {
			t.Fatalf("expected opaque black at %v", at)
		}
	}
	if c := color.NRGBAModel.Convert(back.At(4, 4)).(color.NRGBA); c.R != 255 {
		t.Fatal("pixels outside mask were modified")
	}
}

func TestManualCoordinateSyntax(t *testing.T) {
	var s selections
	for _, arg := range []string{"1:1,0,.1,.2", "0:0,0,1,1", "1:nan,0,1,1", "1:0,0,0,1", "1:0,0,1"} {
		if s.Set(arg) == nil {
			t.Fatalf("invalid mask accepted: %s", arg)
		}
	}
	if err := s.Set("2:0,0,1,1"); err != nil || len(s) != 1 || s[0].page != 2 {
		t.Fatal("full page mask should be valid", err)
	}
	var helpOut bytes.Buffer
	if err := run([]string{"--help"}, &helpOut, &bytes.Buffer{}); err != nil || !strings.Contains(helpOut.String(), "scan") {
		t.Fatal("help unavailable", err)
	}
}
