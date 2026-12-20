package vcams

import (
	"image"
	"image/color"
	"math"
)

// Preview colours.
var (
	previewBack   = color.NRGBA{0x16, 0x18, 0x1d, 0xff}
	previewFloor  = color.NRGBA{0x4a, 0x50, 0x5a, 0xff}
	previewTarget = color.NRGBA{0xff, 0xff, 0xff, 0xff}
	previewCamera = color.NRGBA{0xff, 0xd7, 0x40, 0xff}
)

// previewZone are the zones' colours in order, repeating past the last.
var (
	previewZone = []color.NRGBA{
		{0x4f, 0xc3, 0xf7, 0xff}, {0xff, 0x8a, 0x65, 0xff}, {0x81, 0xc7, 0x84, 0xff}, {0xba, 0x68, 0xc8, 0xff},
		{0xf0, 0x62, 0x92, 0xff}, {0x4d, 0xd0, 0xe1, 0xff}, {0xdc, 0xe7, 0x75, 0xff}, {0x90, 0xa4, 0xae, 0xff},
	}
)

// MaxPreview bounds the preview's longer side in pixels.
const MaxPreview = 1024

// Preview draws res top-down within size pixels on its longer side (MaxPreview when 0): the floor grey, each zone's area tinted and its trigger outlined in the zone's colour with dashes, its confiner a solid outline in the same colour (where the camera may stand in 3D, the view's bounds in 2D), and the walk's target path white with the camera's path yellow over it. In 3D, X runs right and Z down, as seen from above.
func Preview(floor *Floor, res *Result, sim *Sim, size int) *image.NRGBA {
	if size <= 0 {
		size = MaxPreview
	}
	b := floor.Bounds
	for _, z := range res.Zones {
		b = b.union(z.Area).union(planeRect(z.Trigger, res.Dimension)).union(planeRect(z.Confiner, res.Dimension))
	}
	if sim != nil {
		for _, s := range sim.Path {
			for _, p := range [][3]float64{s.Target, s.Camera} {
				q := planePoint(p, res.Dimension)
				b = b.union(Rect{Min: q, Max: q})
			}
		}
	}
	s := b.size()
	pad := 0.04 * math.Max(s[0], s[1])
	b = Rect{Min: [2]float64{b.Min[0] - pad, b.Min[1] - pad}, Max: [2]float64{b.Max[0] + pad, b.Max[1] + pad}}
	s = b.size()
	scale := float64(size) / math.Max(s[0], s[1])
	w, h := max(1, int(math.Ceil(s[0]*scale))), max(1, int(math.Ceil(s[1]*scale)))
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	px := func(p [2]float64) (float64, float64) { return (p[0] - b.Min[0]) * scale, (p[1] - b.Min[1]) * scale }
	fill := func(r Rect, c color.NRGBA, alpha float64) {
		x0, y0 := px(r.Min)
		x1, y1 := px(r.Max)
		for y := max(0, int(math.Floor(y0))); y < min(h, int(math.Ceil(y1))); y++ {
			for x := max(0, int(math.Floor(x0))); x < min(w, int(math.Ceil(x1))); x++ {
				img.SetNRGBA(x, y, mix(img.NRGBAAt(x, y), c, alpha))
			}
		}
	}
	fill(Rect{Min: b.Min, Max: b.Max}, previewBack, 1)
	for _, c := range floor.Cells {
		fill(c.Rect, previewFloor, 1)
	}
	pen := max(1, size/400)
	for i, z := range res.Zones {
		fill(z.Area, previewZone[i%len(previewZone)], 0.22)
	}
	for i, z := range res.Zones {
		c := previewZone[i%len(previewZone)]
		outline(img, px, planeRect(z.Trigger, res.Dimension), pen, c, 6*pen)
		outline(img, px, planeRect(z.Confiner, res.Dimension), pen+1, c, 0)
	}
	if sim != nil {
		for k := 1; k < len(sim.Path); k++ {
			for j, pair := range [][2][3]float64{{sim.Path[k-1].Target, sim.Path[k].Target}, {sim.Path[k-1].Camera, sim.Path[k].Camera}} {
				col := previewTarget
				if j == 1 {
					col = previewCamera
				}
				x0, y0 := px(planePoint(pair[0], res.Dimension))
				x1, y1 := px(planePoint(pair[1], res.Dimension))
				thick(img, x0, y0, x1, y1, pen, col)
			}
		}
	}
	return img
}

// planeRect is box b in the level's plane.
func planeRect(b Box, dim string) Rect {
	if dim == Dim3D {
		return Rect{Min: [2]float64{b.Min[0], b.Min[2]}, Max: [2]float64{b.Max[0], b.Max[2]}}
	}
	return Rect{Min: [2]float64{b.Min[0], b.Min[1]}, Max: [2]float64{b.Max[0], b.Max[1]}}
}

// planePoint is world point p in the level's plane.
func planePoint(p [3]float64, dim string) [2]float64 {
	if dim == Dim3D {
		return [2]float64{p[0], p[2]}
	}
	return [2]float64{p[0], p[1]}
}

func mix(a, b color.NRGBA, t float64) color.NRGBA {
	l := func(x, y uint8) uint8 { return uint8(math.Round(float64(x)*(1-t) + float64(y)*t)) }
	return color.NRGBA{l(a.R, b.R), l(a.G, b.G), l(a.B, b.B), 0xff}
}

// outline draws r's edges pen pixels wide, dashed every dash pixels when dash > 0.
func outline(img *image.NRGBA, px func([2]float64) (float64, float64), r Rect, pen int, c color.NRGBA, dash int) {
	x0, y0 := px(r.Min)
	x1, y1 := px(r.Max)
	corners := [][2]float64{{x0, y0}, {x1, y0}, {x1, y1}, {x0, y1}}
	for k := range 4 {
		a, e := corners[k], corners[(k+1)%4]
		n := max(1, int(math.Ceil(math.Max(math.Abs(e[0]-a[0]), math.Abs(e[1]-a[1])))))
		for i := 0; i <= n; i++ {
			if dash > 0 && (i/dash)%2 == 1 {
				continue
			}
			t := float64(i) / float64(n)
			dot(img, a[0]+(e[0]-a[0])*t, a[1]+(e[1]-a[1])*t, pen, c)
		}
	}
}

// thick draws a line pen pixels wide.
func thick(img *image.NRGBA, x0, y0, x1, y1 float64, pen int, c color.NRGBA) {
	n := max(1, int(math.Ceil(math.Max(math.Abs(x1-x0), math.Abs(y1-y0)))))
	for i := 0; i <= n; i++ {
		t := float64(i) / float64(n)
		dot(img, x0+(x1-x0)*t, y0+(y1-y0)*t, pen, c)
	}
}

// dot fills the pen-wide square of pixels about (x, y).
func dot(img *image.NRGBA, x, y float64, pen int, c color.NRGBA) {
	cx, cy := int(math.Floor(x)), int(math.Floor(y))
	for dy := -(pen - 1) / 2; dy <= pen/2; dy++ {
		for dx := -(pen - 1) / 2; dx <= pen/2; dx++ {
			if p := image.Pt(cx+dx, cy+dy); p.In(img.Rect) {
				img.SetNRGBA(p.X, p.Y, c)
			}
		}
	}
}
