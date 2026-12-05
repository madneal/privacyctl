package pdfout

import (
	"compress/zlib"
	"errors"
	"fmt"
	"image"
	"io"
	"math"
	"strconv"
)

type countedOutput struct {
	dst io.Writer
	pos int64
	err error
}

func (o *countedOutput) Write(p []byte) (int, error) {
	if o.err != nil {
		return 0, o.err
	}
	n, err := o.dst.Write(p)
	if n != len(p) && err == nil {
		err = io.ErrShortWrite
	}
	o.pos += int64(n)
	o.err = err
	return n, err
}

type Writer struct {
	out     countedOutput
	offsets []int64
	pages   []int
	closed  bool
}

func New(dst io.Writer) (*Writer, error) {
	if dst == nil {
		return nil, errors.New("missing PDF destination")
	}
	w := &Writer{out: countedOutput{dst: dst}, offsets: make([]int64, 3)}
	fmt.Fprint(&w.out, "%PDF-1.4\n%\xe2\xe3\xcf\xd3\n")
	w.offsets[1] = w.out.pos
	fmt.Fprint(&w.out, "1 0 obj\n<< /Type /Catalog /Pages 2 0 R >>\nendobj\n")
	if w.out.err != nil {
		return nil, w.out.err
	}
	return w, nil
}

func (w *Writer) startObject() int {
	id := len(w.offsets)
	w.offsets = append(w.offsets, w.out.pos)
	fmt.Fprintf(&w.out, "%d 0 obj\n", id)
	return id
}

func (w *Writer) AddPage(img *image.NRGBA, widthPT, heightPT float64) error {
	if w.closed {
		return errors.New("PDF writer is closed")
	}
	if w.out.err != nil {
		return w.out.err
	}
	if img == nil || !(widthPT > 0 && heightPT > 0) || math.IsInf(widthPT, 1) || math.IsInf(heightPT, 1) {
		return errors.New("invalid PDF page dimensions")
	}
	width, height := img.Rect.Dx(), img.Rect.Dy()
	if width <= 0 || height <= 0 || width > len(img.Pix)/4 || img.Stride < width*4 ||
		height-1 > (len(img.Pix)-width*4)/img.Stride {
		return errors.New("invalid PDF page pixel buffer")
	}

	imageID := w.startObject()
	// The length goes in the next object so compressed rows can go straight to dst.
	fmt.Fprintf(&w.out, "<< /Type /XObject /Subtype /Image /Width %d /Height %d /ColorSpace /DeviceRGB /BitsPerComponent 8 /Filter /FlateDecode /Length %d 0 R >>\nstream\n", width, height, imageID+1)
	start := w.out.pos
	encoder := zlib.NewWriter(&w.out)
	row := make([]byte, width*3)
	for y := 0; y < height; y++ {
		src := img.Pix[y*img.Stride : y*img.Stride+width*4]
		for x := 0; x < width; x++ {
			if src[x*4+3] != 255 {
				// Discarding alpha could reveal RGB values stored in transparent areas.
				w.out.err = errors.New("PDF page contains non-opaque pixels")
				return w.out.err
			}
			copy(row[x*3:x*3+3], src[x*4:x*4+3])
		}
		if _, err := encoder.Write(row); err != nil {
			return err
		}
	}
	if err := encoder.Close(); err != nil {
		return err
	}
	length := w.out.pos - start
	fmt.Fprint(&w.out, "\nendstream\nendobj\n")
	w.startObject()
	fmt.Fprintf(&w.out, "%d\nendobj\n", length)

	widthStr := strconv.FormatFloat(widthPT, 'f', -1, 64)
	heightStr := strconv.FormatFloat(heightPT, 'f', -1, 64)
	draw := fmt.Sprintf("q\n%s 0 0 %s 0 0 cm\n/Img Do\nQ\n", widthStr, heightStr)
	contentID := w.startObject()
	fmt.Fprintf(&w.out, "<< /Length %d >>\nstream\n%sendstream\nendobj\n", len(draw), draw)
	pageID := w.startObject()
	fmt.Fprintf(&w.out, "<< /Type /Page /Parent 2 0 R /MediaBox [0 0 %s %s] /Resources << /XObject << /Img %d 0 R >> >> /Contents %d 0 R >>\nendobj\n", widthStr, heightStr, imageID, contentID)
	w.pages = append(w.pages, pageID)
	return w.out.err
}

func (w *Writer) Close() error {
	if w.closed || w.out.err != nil {
		return w.out.err
	}
	w.closed = true
	if len(w.pages) == 0 {
		w.out.err = errors.New("cannot write a PDF without pages")
		return w.out.err
	}
	w.offsets[2] = w.out.pos
	fmt.Fprintf(&w.out, "2 0 obj\n<< /Type /Pages /Count %d /Kids [", len(w.pages))
	for _, page := range w.pages {
		fmt.Fprintf(&w.out, "%d 0 R ", page)
	}
	fmt.Fprint(&w.out, "] >>\nendobj\n")
	startXref := w.out.pos
	// Classic cross-reference entries have exactly ten digits for the byte offset.
	if startXref > 9999999999 {
		w.out.err = errors.New("PDF exceeds the classic cross-reference size limit")
		return w.out.err
	}
	fmt.Fprintf(&w.out, "xref\n0 %d\n0000000000 65535 f \n", len(w.offsets))
	for _, offset := range w.offsets[1:] {
		fmt.Fprintf(&w.out, "%010d 00000 n \n", offset)
	}
	fmt.Fprintf(&w.out, "trailer\n<< /Size %d /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n", len(w.offsets), startXref)
	return w.out.err
}
