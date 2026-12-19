package mediaappicon

import (
	"image"
	"image/color"
	"math"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediacore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexdelight"
)

// Mask is a launcher icon shape.
type Mask string

// The shapes Android launchers cut adaptive icons to, and the rounded square iOS cuts its icon to.
const (
	Circle        Mask = "circle"
	Squircle      Mask = "squircle"
	RoundedSquare Mask = "rounded"
	Teardrop      Mask = "teardrop"
	IOS           Mask = "ios"
)

// Masks are the shapes the preview sheet tries the Android layers in.
var Masks = []Mask{Circle, Squircle, RoundedSquare, Teardrop}

// maskImage is the coverage of m on a size×size grid, one byte per pixel.
func maskImage(m Mask, size int) []uint8 {
	s := float64(size)
	switch m {
	case Squircle:
		// A superellipse of degree 5, close to AOSP's squircle path.
		return coverage(size, func(x, y float64) bool {
			u, v := math.Abs(2*x/s-1), math.Abs(2*y/s-1)
			return math.Pow(u, 5)+math.Pow(v, 5) <= 1
		})
	case RoundedSquare:
		return roundedRectMask(size, 0.3*s)
	case IOS:
		return roundedRectMask(size, 0.2237*s)
	case Teardrop:
		// AOSP's teardrop: a circle whose top-right quadrant is square.
		return coverage(size, func(x, y float64) bool {
			if x >= s/2 && y <= s/2 {
				return true
			}
			dx, dy := x-s/2, y-s/2
			return dx*dx+dy*dy <= s*s/4
		})
	default:
		return coverage(size, func(x, y float64) bool {
			dx, dy := x-s/2, y-s/2
			return dx*dx+dy*dy <= s*s/4
		})
	}
}

const tileSize = 256

var (
	sheetBack = color.RGBA{R: 40, G: 44, B: 52, A: 255}
	guideSafe = color.RGBA{R: 255, G: 64, B: 160, A: 255}
	guideView = color.RGBA{R: 64, G: 200, B: 255, A: 255}
)

// PreviewSheet is a contact sheet of the set: each output as it ships, the Android foreground with its 72 dp viewport and 66 dp safe circle, and the adaptive layers cut by each launcher mask with the safe circle over them.
func PreviewSheet(s *Set) *image.RGBA {
	var tiles []*image.RGBA
	var labels []string
	add := func(label string, img *image.RGBA) {
		tiles = append(tiles, img)
		labels = append(labels, label)
	}

	add("png", fit(s.PNG, checker))
	ios := clone(s.PNG)
	applyMask(ios, maskImage(IOS, MasterSize))
	add("ios", fit(ios, dark))
	add("macos", fit(s.MacOS, checker))
	watch := clone(s.WatchOS)
	applyMask(watch, maskImage(Circle, MasterSize))
	add("watchos", fit(watch, dark))
	add("windows", fit(s.Windows, checker))
	add("linux", fit(s.Linux, checker))
	for _, t := range s.TV {
		if t.Path == "Top Shelf Image.imageset/shelf@1x.png" {
			add("tv shelf", fit(t.Img, dark))
		}
	}
	add("tv icon", fit(tvIcon(s), dark))

	fg := fit(s.Foreground, checker)
	k := float64(tileSize) / AndroidLayer
	view := float64(AndroidViewport) * k
	at := (tileSize - view) / 2
	strokeRect(fg, at, at, view, guideView)
	strokeCircle(fg, tileSize/2, tileSize/2, AndroidSafe*k/2, guideSafe)
	add("fg safe", fg)
	add("background", fit(s.Background, dark))
	add("monochrome", fit(s.Monochrome, dark))
	add("legacy", fit(s.Legacy, dark))

	// A launcher cuts the 72 dp viewport of the layers.
	full := clone(s.Background)
	over(full, s.Foreground)
	inset := (AndroidLayer - AndroidViewport) / 2
	viewport := image.NewRGBA(image.Rect(0, 0, tileSize, tileSize))
	mediatexdelight.ResampleRGBA(viewport, viewport.Rect, full, image.Rect(inset, inset, inset+AndroidViewport, inset+AndroidViewport))
	for _, m := range Masks {
		cut := clone(viewport)
		applyMask(cut, maskImage(m, tileSize))
		tile := dark(tileSize, tileSize)
		over(tile, cut)
		strokeCircle(tile, tileSize/2, tileSize/2, float64(AndroidSafe)/AndroidViewport*tileSize/2, guideSafe)
		add(string(m), tile)
	}
	return mediacore.LabeledSheet(tiles, labels, 4)
}

// tvIcon is the Apple TV app icon's front layer over its back layer.
func tvIcon(s *Set) *image.RGBA {
	var front, back *image.RGBA
	for _, t := range s.TV {
		switch t.Path {
		case "App Icon.imagestack/Front.imagestacklayer/Content.imageset/front@2x.png":
			front = t.Img
		case "App Icon.imagestack/Back.imagestacklayer/Content.imageset/back@2x.png":
			back = t.Img
		}
	}
	out := clone(back)
	over(out, front)
	return out
}

// fit scales img to fit a tile over the backdrop.
func fit(img *image.RGBA, backdrop func(w, h int) *image.RGBA) *image.RGBA {
	tile := backdrop(tileSize, tileSize)
	w, h := img.Rect.Dx(), img.Rect.Dy()
	scale := math.Min(float64(tileSize)/float64(w), float64(tileSize)/float64(h))
	dw, dh := max(1, int(float64(w)*scale)), max(1, int(float64(h)*scale))
	layer := image.NewRGBA(tile.Rect)
	x, y := (tileSize-dw)/2, (tileSize-dh)/2
	mediatexdelight.ResampleRGBA(layer, image.Rect(x, y, x+dw, y+dh), img, img.Rect)
	over(tile, layer)
	return tile
}

func dark(w, h int) *image.RGBA {
	out := image.NewRGBA(image.Rect(0, 0, w, h))
	for i := 0; i < len(out.Pix); i += 4 {
		out.Pix[i], out.Pix[i+1], out.Pix[i+2], out.Pix[i+3] = sheetBack.R, sheetBack.G, sheetBack.B, 255
	}
	return out
}

// checker is the grey checkerboard transparency shows over.
func checker(w, h int) *image.RGBA {
	out := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			v := uint8(150)
			if (x/16+y/16)%2 == 0 {
				v = 110
			}
			o := out.PixOffset(x, y)
			out.Pix[o], out.Pix[o+1], out.Pix[o+2], out.Pix[o+3] = v, v, v, 255
		}
	}
	return out
}

func clone(img *image.RGBA) *image.RGBA {
	out := image.NewRGBA(img.Rect)
	copy(out.Pix, img.Pix)
	return out
}

// strokeCircle draws a 2 px ring of radius r about (cx, cy).
func strokeCircle(img *image.RGBA, cx, cy, r float64, c color.RGBA) {
	b := img.Rect
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			d := math.Hypot(float64(x)+0.5-cx, float64(y)+0.5-cy)
			if math.Abs(d-r) <= 1 {
				img.SetRGBA(x, y, c)
			}
		}
	}
}

// strokeRect draws a 2 px square outline of side size at (x, y).
func strokeRect(img *image.RGBA, x, y, size float64, c color.RGBA) {
	x0, y0, x1, y1 := int(x), int(y), int(x+size), int(y+size)
	for i := x0; i < x1; i++ {
		for t := range 2 {
			img.SetRGBA(i, y0+t, c)
			img.SetRGBA(i, y1-1-t, c)
		}
	}
	for j := y0; j < y1; j++ {
		for t := range 2 {
			img.SetRGBA(x0+t, j, c)
			img.SetRGBA(x1-1-t, j, c)
		}
	}
}
