package spritephysics

import (
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediasprite"
	"image"
	"image/color"
	"math"
)

// overlayPalette colours the convex pieces in turn.
var overlayPalette = []color.NRGBA{
	{230, 80, 80, 255}, {80, 160, 230, 255}, {240, 190, 60, 255}, {120, 200, 110, 255},
	{190, 110, 220, 255}, {70, 200, 190, 255}, {240, 130, 50, 255}, {160, 160, 160, 255},
}

// OverlayScale is the whole-number zoom Overlay draws a w x h image at: up to 8, so the longer side reaches about 512 pixels.
func OverlayScale(w, h int) int {
	return min(max(512/max(w, h, 1), 1), 8)
}

// Overlay draws the image enlarged over a checkerboard, each frame's convex pieces filled in turn with the palette's colours, outlines in green, holes in red, vertices as dots and each pivot as a magenta cross, to check the shapes against the pixels.
func Overlay(img image.Image, s *Sheet) *image.NRGBA {
	src := mediasprite.ToNRGBA(img)
	b := src.Bounds()
	k := OverlayScale(b.Dx(), b.Dy())
	out := image.NewNRGBA(image.Rect(0, 0, b.Dx()*k, b.Dy()*k))
	for y := range out.Rect.Dy() {
		for x := range out.Rect.Dx() {
			c := uint8(200)
			if (x/8+y/8)%2 == 1 {
				c = 235
			}
			sp := src.NRGBAAt(x/k, y/k)
			a := float64(sp.A) / 255 * 0.6
			mix := func(v uint8) uint8 { return uint8(math.Round(float64(c)*(1-a) + float64(v)*a)) }
			out.SetNRGBA(x, y, color.NRGBA{mix(sp.R), mix(sp.G), mix(sp.B), 255})
		}
	}
	for _, f := range s.Frames {
		origin := Vec{float64(f.X - f.OffsetX), float64(f.Y - f.OffsetY)}
		toOut := func(p [2]float64) Vec { return Vec{(p[0] + origin[0]) * float64(k), (p[1] + origin[1]) * float64(k)} }
		frame := [][2]float64{{float64(f.OffsetX), float64(f.OffsetY)}, {float64(f.OffsetX + f.W), float64(f.OffsetY)}, {float64(f.OffsetX + f.W), float64(f.OffsetY + f.H)}, {float64(f.OffsetX), float64(f.OffsetY + f.H)}}
		drawLoop(out, frame, toOut, color.NRGBA{110, 110, 110, 255})
		n := 0
		for _, p := range f.Polygons {
			for _, piece := range p.Pieces {
				fillConvex(out, piece, toOut, overlayPalette[n%len(overlayPalette)], 0.45)
				drawLoop(out, piece, toOut, color.NRGBA{255, 255, 255, 255})
				n++
			}
		}
		for _, p := range f.Polygons {
			drawLoop(out, p.Outer, toOut, color.NRGBA{20, 170, 60, 255})
			for _, h := range p.Holes {
				drawLoop(out, h, toOut, color.NRGBA{220, 40, 40, 255})
			}
			for _, loop := range append([][][2]float64{p.Outer}, p.Holes...) {
				for _, v := range loop {
					q := toOut(v)
					fillRect(out, int(math.Round(q[0]))-1, int(math.Round(q[1]))-1, 3, 3, color.NRGBA{20, 20, 20, 255})
				}
			}
		}
		pv := toOut(f.Pivot)
		px, py := int(math.Round(pv[0])), int(math.Round(pv[1]))
		mag := color.NRGBA{230, 0, 200, 255}
		fillRect(out, px-4, py, 9, 1, mag)
		fillRect(out, px, py-4, 1, 9, mag)
	}
	return out
}

func fillRect(img *image.NRGBA, x, y, w, h int, c color.NRGBA) {
	r := image.Rect(x, y, x+w, y+h).Intersect(img.Rect)
	for yy := r.Min.Y; yy < r.Max.Y; yy++ {
		for xx := r.Min.X; xx < r.Max.X; xx++ {
			img.SetNRGBA(xx, yy, c)
		}
	}
}

// drawLoop draws a closed loop one pixel wide.
func drawLoop(img *image.NRGBA, loop [][2]float64, to func([2]float64) Vec, c color.NRGBA) {
	for i := range loop {
		a, b := to(loop[i]), to(loop[(i+1)%len(loop)])
		steps := int(math.Ceil(max(math.Abs(b[0]-a[0]), math.Abs(b[1]-a[1])))) + 1
		for s := 0; s <= steps; s++ {
			t := float64(s) / float64(steps)
			x, y := int(math.Floor(a[0]+t*(b[0]-a[0]))), int(math.Floor(a[1]+t*(b[1]-a[1])))
			if image.Pt(x, y).In(img.Rect) {
				img.SetNRGBA(x, y, c)
			}
		}
	}
}

// fillConvex blends c at opacity a over the pixels whose centres lie inside a convex loop.
func fillConvex(img *image.NRGBA, loop [][2]float64, to func([2]float64) Vec, c color.NRGBA, a float64) {
	pts := make([]Vec, len(loop))
	x0, y0, x1, y1 := math.Inf(1), math.Inf(1), math.Inf(-1), math.Inf(-1)
	for i, p := range loop {
		pts[i] = to(p)
		x0, x1 = min(x0, pts[i][0]), max(x1, pts[i][0])
		y0, y1 = min(y0, pts[i][1]), max(y1, pts[i][1])
	}
	r := image.Rect(int(math.Floor(x0)), int(math.Floor(y0)), int(math.Ceil(x1)), int(math.Ceil(y1))).Intersect(img.Rect)
	for y := r.Min.Y; y < r.Max.Y; y++ {
		for x := r.Min.X; x < r.Max.X; x++ {
			p := Vec{float64(x) + 0.5, float64(y) + 0.5}
			in := true
			for i := range pts {
				if cross(pts[i], pts[(i+1)%len(pts)], p) < 0 {
					in = false
					break
				}
			}
			if !in {
				continue
			}
			d := img.NRGBAAt(x, y)
			mix := func(u, v uint8) uint8 { return uint8(math.Round(float64(u)*(1-a) + float64(v)*a)) }
			img.SetNRGBA(x, y, color.NRGBA{mix(d.R, c.R), mix(d.G, c.G), mix(d.B, c.B), 255})
		}
	}
}
