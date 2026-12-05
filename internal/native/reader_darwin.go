//go:build darwin && cgo

package native

/*
#cgo darwin LDFLAGS: -framework Foundation -framework Vision -framework ImageIO -framework PDFKit -framework CoreGraphics -framework CoreFoundation
#cgo darwin CFLAGS: -fobjc-arc
#include "bridge.h"
*/
import "C"

import (
	"encoding/json"
	"errors"
	"image"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"unsafe"
)

type Document struct {
	ref   *C.native_document
	count int
	dpi   int
}

func Open(path string, dpi int) (*Document, error) {
	if dpi < 1 || dpi > 1200 {
		return nil, errors.New("DPI must be between 1 and 1200")
	}
	if strings.IndexByte(path, 0) >= 0 {
		return nil, errors.New("invalid input path")
	}
	info, err := os.Stat(path)
	if err != nil || !info.Mode().IsRegular() {
		return nil, errors.New("input is not a readable regular file")
	}
	var isPDF C.int
	switch strings.ToLower(filepath.Ext(path)) {
	case ".pdf":
		isPDF = 1
	case ".jpg", ".jpeg", ".png":
	default:
		return nil, errors.New("supported input types are PDF, PNG and JPEG")
	}
	file := C.CString(path)
	defer C.free(unsafe.Pointer(file))
	var ref *C.native_document
	var count C.int
	if msg := C.native_open(file, isPDF, &ref, &count); msg != nil {
		return nil, errors.New(C.GoString(msg))
	}
	return &Document{ref: ref, count: int(count), dpi: dpi}, nil
}

func (d *Document) Count() int { return d.count }

func (d *Document) Close() {
	if d.ref != nil {
		C.native_close(d.ref)
		d.ref = nil
	}
}

func (d *Document) Page(index int) (*image.NRGBA, float64, float64, error) {
	if d.ref == nil || index < 0 || index >= d.count {
		return nil, 0, 0, errors.New("page unavailable")
	}
	var info C.page_info
	if msg := C.native_page_info(d.ref, C.int(index), C.int(d.dpi), &info); msg != nil {
		return nil, 0, 0, errors.New(C.GoString(msg))
	}
	img := image.NewNRGBA(image.Rect(0, 0, int(info.width), int(info.height)))
	if msg := C.native_draw(d.ref, C.int(index), info, (*C.uchar)(unsafe.Pointer(&img.Pix[0]))); msg != nil {
		return nil, 0, 0, errors.New(C.GoString(msg))
	}
	return img, float64(info.point_width), float64(info.point_height), nil
}

func Detect(img *image.NRGBA) ([]Observation, error) {
	if img == nil || img.Rect.Empty() {
		return nil, errors.New("cannot analyze an empty image")
	}
	w, h := img.Rect.Dx(), img.Rect.Dy()
	if w > 32768 || h > 32768 || w*h > 48*1024*1024 || img.Stride < 4*w || img.Stride > 32768*4 || len(img.Pix) < img.Stride*(h-1)+4*w {
		return nil, errors.New("invalid or oversized image for Vision")
	}
	var data *C.char
	if msg := C.native_detect((*C.uchar)(unsafe.Pointer(&img.Pix[0])), C.int(w), C.int(h), C.int(img.Stride), &data); msg != nil {
		return nil, errors.New(C.GoString(msg))
	}
	defer C.free(unsafe.Pointer(data))
	var observations []Observation
	if err := json.Unmarshal([]byte(C.GoString(data)), &observations); err != nil {
		return nil, errors.New("invalid Vision response")
	}
	for i := range observations {
		observations[i].pixels = img
	}
	lines := observations
	centerY := func(b Box) float64 { return b.Y + b.H/2 }
	sort.SliceStable(lines, func(i, j int) bool { return centerY(lines[i].Box) < centerY(lines[j].Box) })
	// Vision can split a label and its value on the same baseline into separate observations.
	for first := 0; first < len(lines); {
		anchor := lines[first].Box
		end := first + 1
		for end < len(lines) && centerY(lines[end].Box)-centerY(anchor) <= 0.45*math.Min(anchor.H, lines[end].Box.H) {
			end++
		}
		row := lines[first:end]
		sort.SliceStable(row, func(i, j int) bool { return row[i].Box.X < row[j].Box.X })
		first = end
	}
	return observations, nil
}
