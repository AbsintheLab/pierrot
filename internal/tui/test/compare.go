package test

import (
	"image"
	"image/color"
)

// channelTolerance is how much each channel (0-255) may differ between the
// baseline and the capture for a pixel to still count as equal; it absorbs
// antialiasing differences.
const channelTolerance = 16

type imageDiff struct {
	// pixels that differ
	Diff         int
	Total        int
	SizeMismatch bool
	// red where pixels differ and the rest faded; nil when the sizes differ
	Image *image.NRGBA
}

func (d imageDiff) ratio() float64 {
	if d.Total == 0 {
		return 0
	}
	return float64(d.Diff) / float64(d.Total)
}

func absDiff(a, b uint32) int {
	x, y := int(a>>8), int(b>>8)
	if x > y {
		return x - y
	}
	return y - x
}

func compareImages(want, got image.Image) imageDiff {
	wb, gb := want.Bounds(), got.Bounds()
	if wb.Dx() != gb.Dx() || wb.Dy() != gb.Dy() {
		return imageDiff{Total: wb.Dx() * wb.Dy(), SizeMismatch: true}
	}
	out := image.NewNRGBA(image.Rect(0, 0, wb.Dx(), wb.Dy()))
	res := imageDiff{Total: wb.Dx() * wb.Dy(), Image: out}
	for y := 0; y < wb.Dy(); y++ {
		for x := 0; x < wb.Dx(); x++ {
			wr, wg, wbl, wa := want.At(wb.Min.X+x, wb.Min.Y+y).RGBA()
			gr, gg, gbl, ga := got.At(gb.Min.X+x, gb.Min.Y+y).RGBA()
			if absDiff(wr, gr) > channelTolerance || absDiff(wg, gg) > channelTolerance ||
				absDiff(wbl, gbl) > channelTolerance || absDiff(wa, ga) > channelTolerance {
				res.Diff++
				out.SetNRGBA(x, y, color.NRGBA{R: 255, A: 255})
				continue
			}

			// an equal pixel: the capture, faded, to give the diff some context
			out.SetNRGBA(x, y, color.NRGBA{R: fade(gr), G: fade(gg), B: fade(gbl), A: 255})
		}
	}
	return res
}

func fade(c uint32) uint8 { return uint8((int(c>>8)*3 + 255*7) / 10) }
