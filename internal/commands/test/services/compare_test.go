package commands_test_services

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
		t.Errorf("iguais: %+v", d)
	}

	// dentro da tolerância de antialias
	if d := compareImages(a, solid(10, 10, color.NRGBA{R: 100 + channelTolerance, G: 100, B: 100, A: 255})); d.Diff != 0 {
		t.Errorf("devia tolerar variação de %d: %+v", channelTolerance, d)
	}
	// um passo além
	if d := compareImages(a, solid(10, 10, color.NRGBA{R: 100 + channelTolerance + 2, G: 100, B: 100, A: 255})); d.Diff != 100 {
		t.Errorf("devia diferir em tudo: %+v", d)
	}

	b := solid(10, 10, color.NRGBA{R: 100, G: 100, B: 100, A: 255})
	b.SetNRGBA(3, 4, color.NRGBA{R: 255, A: 255})
	b.SetNRGBA(5, 6, color.NRGBA{B: 255, A: 255})
	d := compareImages(a, b)
	if d.Diff != 2 || d.ratio() != 0.02 {
		t.Fatalf("2 pixels: %+v", d)
	}
	if got := d.Image.NRGBAAt(3, 4); got != (color.NRGBA{R: 255, A: 255}) {
		t.Errorf("pixel diferente devia ser vermelho, é %v", got)
	}
	if got := d.Image.NRGBAAt(0, 0); got == (color.NRGBA{R: 255, A: 255}) {
		t.Errorf("pixel igual não devia ser vermelho")
	}

	// transparência conta
	if d := compareImages(a, solid(10, 10, color.NRGBA{R: 100, G: 100, B: 100, A: 0})); d.Diff == 0 {
		t.Errorf("alfa diferente devia diferir")
	}

	if d := compareImages(a, solid(10, 11, color.NRGBA{A: 255})); !d.SizeMismatch || d.Image != nil {
		t.Errorf("tamanhos diferentes: %+v", d)
	}
}
