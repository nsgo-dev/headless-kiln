package spriteshatter

import (
	"image"
	"image/color"
	"math"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/game2d/spritephysics"
)

// DefaultSpread is how far Preview pushes each shard out, as a fraction of its distance from the origin.
const DefaultSpread = 0.35

// previewPalette colours the shards' collider outlines in turn.
var previewPalette = []color.NRGBA{
	{230, 60, 60, 255}, {40, 140, 230, 255}, {240, 180, 30, 255}, {40, 180, 90, 255},
	{180, 80, 220, 255}, {20, 190, 190, 255}, {240, 110, 30, 255}, {90, 90, 90, 255},
}

// Offset is where Preview draws a shard: moved from its place on the sprite along its impulse by spread times its distance from the origin plus a gap of a few pixels, rounded to whole pixels.
func (r *Result) Offset(s Shard, spread float64) image.Point {
	gap := max(2, 0.03*math.Hypot(float64(r.Width), float64(r.Height)))
	d := s.Distance*spread + gap
	return image.Pt(int(math.Round(s.Impulse[0]*d)), int(math.Round(s.Impulse[1]*d)))
}

// Preview draws the shards pushed out from the origin over a checkerboard, each with its collider pieces outlined in its own colour and the origin as a magenta cross, enlarged by scale (0 picks spritephysics.OverlayScale of the exploded size).
func (r *Result) Preview(spread float64, scale int) *image.NRGBA {
	bounds := image.Rectangle{}
	offs := make([]image.Point, len(r.Shards))
	for i, s := range r.Shards {
		offs[i] = r.Offset(s, spread)
		bounds = bounds.Union(image.Rect(s.X, s.Y, s.X+s.W, s.Y+s.H).Add(offs[i]))
	}
	o := image.Pt(int(math.Floor(r.Origin[0])), int(math.Floor(r.Origin[1])))
	bounds = bounds.Union(image.Rect(o.X, o.Y, o.X+1, o.Y+1)).Inset(-2)
	k := scale
	if k <= 0 {
		k = spritephysics.OverlayScale(bounds.Dx(), bounds.Dy())
	}
	out := image.NewNRGBA(image.Rect(0, 0, bounds.Dx()*k, bounds.Dy()*k))
	for y := range out.Rect.Dy() {
		for x := range out.Rect.Dx() {
			c := uint8(205)
			if (x/8+y/8)%2 == 1 {
				c = 235
			}
			out.SetNRGBA(x, y, color.NRGBA{c, c, c, 255})
		}
	}
	for i, s := range r.Shards {
		ox, oy := (s.X+offs[i].X-bounds.Min.X)*k, (s.Y+offs[i].Y-bounds.Min.Y)*k
		for y := range s.H {
			for x := range s.W {
				p := s.Image.NRGBAAt(x, y)
				if p.A == 0 {
					continue
				}
				for yy := range k {
					for xx := range k {
						blend(out, ox+x*k+xx, oy+y*k+yy, p)
					}
				}
			}
		}
	}
	for i, s := range r.Shards {
		c := previewPalette[i%len(previewPalette)]
		to := func(q [2]float64) Vec {
			return Vec{(q[0] + s.Pivot[0] + float64(offs[i].X-bounds.Min.X)) * float64(k), (q[1] + s.Pivot[1] + float64(offs[i].Y-bounds.Min.Y)) * float64(k)}
		}
		for _, piece := range s.Pieces {
			for j := range piece {
				line(out, to(piece[j]), to(piece[(j+1)%len(piece)]), c)
			}
		}
	}
	cx, cy := int(math.Round((r.Origin[0]-float64(bounds.Min.X))*float64(k))), int(math.Round((r.Origin[1]-float64(bounds.Min.Y))*float64(k)))
	mag := color.NRGBA{230, 0, 200, 255}
	arm := max(2, 2*k)
	for d := -arm; d <= arm; d++ {
		set(out, cx+d, cy, mag)
		set(out, cx, cy+d, mag)
	}
	return out
}

func set(img *image.NRGBA, x, y int, c color.NRGBA) {
	if image.Pt(x, y).In(img.Rect) {
		img.SetNRGBA(x, y, c)
	}
}

// blend draws c over the opaque pixel at x, y.
func blend(img *image.NRGBA, x, y int, c color.NRGBA) {
	if !image.Pt(x, y).In(img.Rect) {
		return
	}
	d := img.NRGBAAt(x, y)
	a := float64(c.A) / 255
	mix := func(u, v uint8) uint8 { return uint8(math.Round(float64(u)*(1-a) + float64(v)*a)) }
	img.SetNRGBA(x, y, color.NRGBA{mix(d.R, c.R), mix(d.G, c.G), mix(d.B, c.B), 255})
}

// line draws a one-pixel line from a to b.
func line(img *image.NRGBA, a, b Vec, c color.NRGBA) {
	steps := int(math.Ceil(max(math.Abs(b[0]-a[0]), math.Abs(b[1]-a[1])))) + 1
	for s := 0; s <= steps; s++ {
		t := float64(s) / float64(steps)
		set(img, int(math.Floor(a[0]+t*(b[0]-a[0]))), int(math.Floor(a[1]+t*(b[1]-a[1]))), c)
	}
}
