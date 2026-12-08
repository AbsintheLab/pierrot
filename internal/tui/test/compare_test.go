package test

import (
	"image"
	"image/color"
	"testing"
)

func solid(w, h int, c color.NRGBA) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.SetNRGBA(x, y, c)
		}
	}
	return img
}

func TestCompareImages(t *testing.T) {
	a := solid(10, 10, color.NRGBA{R: 100, G: 100, B: 100, A: 255})

	if d := compareImages(a, solid(10, 10, color.NRGBA{R: 100, G: 100, B: 100, A: 255})); d.Diff != 0 || d.Total != 100 || d.SizeMismatch {
		t.Errorf("equal: %+v", d)
	}

	// within the antialiasing tolerance
	if d := compareImages(a, solid(10, 10, color.NRGBA{R: 100 + channelTolerance, G: 100, B: 100, A: 255})); d.Diff != 0 {
		t.Errorf("should tolerate a difference of %d: %+v", channelTolerance, d)
	}
	// one step beyond it
	if d := compareImages(a, solid(10, 10, color.NRGBA{R: 100 + channelTolerance + 2, G: 100, B: 100, A: 255})); d.Diff != 100 {
		t.Errorf("should differ in everything: %+v", d)
	}

	b := solid(10, 10, color.NRGBA{R: 100, G: 100, B: 100, A: 255})
	b.SetNRGBA(3, 4, color.NRGBA{R: 255, A: 255})
	b.SetNRGBA(5, 6, color.NRGBA{B: 255, A: 255})
	d := compareImages(a, b)
	if d.Diff != 2 || d.ratio() != 0.02 {
		t.Fatalf("2 pixels: %+v", d)
	}
	if got := d.Image.NRGBAAt(3, 4); got != (color.NRGBA{R: 255, A: 255}) {
		t.Errorf("a different pixel should be red, it is %v", got)
	}
	if got := d.Image.NRGBAAt(0, 0); got == (color.NRGBA{R: 255, A: 255}) {
		t.Errorf("an equal pixel should not be red")
	}

	// transparency counts
	if d := compareImages(a, solid(10, 10, color.NRGBA{R: 100, G: 100, B: 100, A: 0})); d.Diff == 0 {
		t.Errorf("a different alpha should differ")
	}

	if d := compareImages(a, solid(10, 11, color.NRGBA{A: 255})); !d.SizeMismatch || d.Image != nil {
		t.Errorf("different sizes: %+v", d)
	}
}
