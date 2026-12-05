//go:build !darwin || !cgo

package native

import (
	"errors"
	"image"
)

var errUnavailable = errors.New("this binary has no macOS Vision backend; build on macOS with CGO_ENABLED=1")

type Document struct{}

func Open(path string, dpi int) (*Document, error) { return nil, errUnavailable }
func (*Document) Count() int                       { return 0 }
func (*Document) Close()                           {}
func (*Document) Page(index int) (*image.NRGBA, float64, float64, error) {
	return nil, 0, 0, errUnavailable
}
func Detect(img *image.NRGBA) ([]Observation, error) { return nil, errUnavailable }
