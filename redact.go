package main

import (
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"io"
	"math"
	"strings"

	"privacyctl/internal/native"
	"privacyctl/internal/rules"
)

type region struct {
	Types []string   `json:"types"`
	Rect  [4]float64 `json:"rect"`
}

type pageReport struct {
	Page      int      `json:"page"`
	TextLines int      `json:"text_lines"`
	Regions   []region `json:"regions"`
}

func validBox(b native.Box) bool {
	return b.X >= 0 && b.Y >= 0 && b.W > 0 && b.H > 0 &&
		b.X+b.W <= 1+1e-7 && b.Y+b.H <= 1+1e-7
}

type numberLine struct {
	observation native.Observation
	matches     []rules.Match
}

func analyzeNumbers(obs []native.Observation) ([]numberLine, int) {
	var words []string
	var lines []numberLine
	for _, o := range obs {
		if o.Kind == "text" {
			words = append(words, o.Text)
			lines = append(lines, numberLine{observation: o})
		}
	}
	total := 0
	for i, hits := range rules.FindNumbers(words) {
		lines[i].matches = hits
		total += len(hits)
	}
	return lines, total
}

func detectBarcodes(obs []native.Observation) []region {
	var regions []region
	for _, o := range obs {
		if o.Kind == "barcode" && validBox(o.Box) {
			b := o.Box
			regions = append(regions, region{[]string{"barcode"}, [4]float64{b.X, b.Y, b.W, b.H}})
		}
	}
	return regions
}

func locateNumbers(page int, lines []numberLine, barcodes, manual []region) (pageReport, error) {
	report := pageReport{Page: page, TextLines: len(lines), Regions: []region{}}
	for i, line := range lines {
		for _, hit := range line.matches {
			b, ok := line.observation.NumberBox(hit.Start, hit.End)
			if !ok || !validBox(b) {
				return pageReport{}, fmt.Errorf("第 %d 个文字框中的敏感字段无法精确定位，可使用 --manual-only 配合 --mask 指定位置，或导出 TXT", i+1)
			}
			report.Regions = append(report.Regions, region{[]string{hit.Category}, [4]float64{b.X, b.Y, b.W, b.H}})
		}
	}
	report.Regions = append(report.Regions, barcodes...)
	report.Regions = append(report.Regions, manual...)
	return report, nil
}

func paint(img *image.NRGBA, regions []region) {
	bounds := img.Bounds()
	w, h := float64(bounds.Dx()), float64(bounds.Dy())
	black := image.NewUniform(color.NRGBA{A: 255})
	for _, hit := range regions {
		r := hit.Rect
		rect := image.Rect(int(math.Floor(r[0]*w)), int(math.Floor(r[1]*h)),
			int(math.Ceil((r[0]+r[2])*w)), int(math.Ceil((r[1]+r[3])*h))).Add(bounds.Min)
		draw.Draw(img, rect, black, image.Point{}, draw.Src)
	}
}

func writeText(w io.Writer, lines []numberLine, manual []region) error {
nextLine:
	for _, line := range lines {
		o := line.observation
		b := o.Box
		for _, hit := range manual {
			r := hit.Rect
			if b.X < r[0]+r[2] && r[0] < b.X+b.W && b.Y < r[1]+r[3] && r[1] < b.Y+b.H {
				if _, err := io.WriteString(w, "[manual]\n"); err != nil {
					return err
				}
				continue nextLine
			}
		}
		var text strings.Builder
		offset := 0
		for _, hit := range line.matches {
			text.WriteString(o.Text[offset:hit.Start])
			text.WriteString("[" + hit.Category + "]")
			offset = hit.End
		}
		text.WriteString(o.Text[offset:])
		text.WriteByte('\n')
		if _, err := io.WriteString(w, text.String()); err != nil {
			return err
		}
	}
	return nil
}
