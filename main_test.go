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
	if count != 2 {
		t.Fatalf("number matches: %d", count)
	}
	var dst bytes.Buffer
	if err := writeText(&dst, lines, nil); err != nil {
		t.Fatal(err)
	}
	want := "公民身份号码 [citizen_id]\n温馨提醒：请拨打[phone]办理，费用50元\n"
	if got := dst.String(); got != want {
		t.Fatalf("text output = %q, want %q", got, want)
	}
	report, err := locateNumbers(1, lines, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(report.Regions) != 2 || report.Regions[0].Types[0] != "citizen_id" || report.Regions[1].Types[0] != "phone" {
		t.Fatalf("wrong regions: %#v", report.Regions)
	}
	box := report.Regions[1].Rect
	if math.Abs(box[0]-.3) > .005 || math.Abs(box[2]-.22) > .005 {
		t.Errorf("expected only number pixels, got %v", box)
	}
	lines[1].observation.Glyphs = nil
	if _, err := locateNumbers(1, lines, nil); err == nil {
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

func TestExportDoesNotOverwriteExistingPath(t *testing.T) {
	target := filepath.Join(t.TempDir(), "original.png")
	if err := os.WriteFile(target, []byte("original"), 0600); err != nil {
		t.Fatal(err)
	}
	err := run([]string{"redact", "-o", target, target}, &bytes.Buffer{}, &bytes.Buffer{})
	data, readErr := os.ReadFile(target)
	if err == nil || readErr != nil || string(data) != "original" {
		t.Fatalf("existing file was not protected, run=%v read=%v", err, readErr)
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
