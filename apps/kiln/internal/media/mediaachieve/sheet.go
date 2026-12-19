package mediaachieve

import (
	"image"
	"image/color"
	"math"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediacore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexdelight"
)

// SheetTile is one icon of a contact sheet and its label.
type SheetTile struct {
	Img   *image.RGBA
	Label string
}

// sheetBG is the contact sheet's background, which framed icons' transparent corners show.
var sheetBG = color.RGBA{R: 16, G: 18, B: 24, A: 255}

// SheetTileArea is the area in pixels a contact sheet shrinks each tile to, keeping its aspect: 240x240 for square icons, 320x180 for 16:9 ones.
const SheetTileArea = 240 * 240

// Sheet lays tiles out cols to a row, each shrunk to SheetTileArea (never enlarged) and labelled in the top-left corner; every tile must be the size of the first.
func Sheet(tiles []SheetTile, cols int) *image.RGBA {
	if len(tiles) == 0 {
		return image.NewRGBA(image.Rect(0, 0, 1, 1))
	}
	b := tiles[0].Img.Bounds()
	scale := math.Min(1, math.Sqrt(SheetTileArea/float64(b.Dx()*b.Dy())))
	tw := max(1, int(math.Round(float64(b.Dx())*scale)))
	th := max(1, int(math.Round(float64(b.Dy())*scale)))
	imgs := make([]*image.RGBA, len(tiles))
	labels := make([]string, len(tiles))
	// LabeledSheet's label scale, and the characters that fit a tile at it.
	ls := max(1, min(tw/120, th/90))
	fit := max(1, (tw-8-2*max(2, 2*ls)+ls)/(4*ls))
	for i, t := range tiles {
		img := t.Img
		if img.Bounds().Dx() != tw || img.Bounds().Dy() != th {
			img = mediatexdelight.Resize(img, tw, th)
		}
		imgs[i] = Flatten(img, sheetBG)
		labels[i] = t.Label
		if len(labels[i]) > fit {
			labels[i] = labels[i][:fit]
		}
	}
	return mediacore.LabeledSheet(imgs, labels, cols)
}

// SheetColumns is the column count laying out n achievements' unlocked and locked pairs in a near-square grid.
func SheetColumns(n int) int {
	return 2 * max(1, int(math.Ceil(math.Sqrt(float64(n)/2))))
}
