package strokes

import (
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediacore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediasprite"
	"image"
)

// Bake evaluates and renders every frame of d from Start to End.
func Bake(d *Doc, scale float64) ([]*Frame, []*image.RGBA) {
	frames := make([]*Frame, 0, d.Frames())
	imgs := make([]*image.RGBA, 0, d.Frames())
	for n := d.Start; n <= d.End; n++ {
		f := Evaluate(d, n)
		frames = append(frames, f)
		imgs = append(imgs, f.Render(scale))
	}
	return frames, imgs
}

// onionBackground is the grey the onion-skin sheet's frames are flattened onto, so white and dark strokes and both ghost tints read.
var onionBackground = RGBA{0.15, 0.15, 0.15, 1}

// OnionSheet lays every frame out on a contact sheet with up to count frames before (blue) and after (green) it ghosted behind, Grease Pencil's onion skinning, numbered from first; loop wraps the ghosts around the ends.
func OnionSheet(imgs []*image.RGBA, first, count int, loop bool) (*image.RGBA, error) {
	n := len(imgs)
	cells := make([]*image.RGBA, n)
	labels := make([]int, n)
	for i := range imgs {
		var prev, next []*image.RGBA
		for k := 1; k <= count; k++ {
			if j := i - k; j >= 0 || loop && n > 1 {
				prev = append(prev, imgs[(j%n+n)%n])
			}
			if j := i + k; j < n || loop && n > 1 {
				next = append(next, imgs[j%n])
			}
		}
		c := mediasprite.ComposeOnionSkin(imgs[i], prev, next, mediasprite.DefaultOnionSkinOptions())
		flatten(c, onionBackground)
		cells[i], labels[i] = c, first+i
	}
	return mediacore.ContactSheet(cells, labels, 0)
}

// flatten composites the premultiplied img over an opaque colour in place.
func flatten(img *image.RGBA, bg RGBA) {
	for i := 0; i < len(img.Pix); i += 4 {
		k := 255 - int(img.Pix[i+3])
		for c, v := range []float64{bg.R, bg.G, bg.B} {
			img.Pix[i+c] = uint8(int(img.Pix[i+c]) + (int(v*255+0.5)*k+127)/255)
		}
		img.Pix[i+3] = 255
	}
}
