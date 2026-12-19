package rig2d

import (
	"image"
	"image/color"
	"math"
)

// bonePalette colours the bones in turn, and each vertex by the weights it takes from them.
var bonePalette = []color.NRGBA{
	{230, 60, 60, 255}, {50, 130, 230, 255}, {240, 180, 30, 255}, {60, 190, 90, 255},
	{180, 80, 220, 255}, {30, 190, 190, 255}, {240, 110, 30, 255}, {120, 120, 120, 255},
	{240, 120, 180, 255}, {20, 80, 160, 255}, {150, 200, 40, 255}, {130, 70, 30, 255},
	{100, 60, 200, 255}, {20, 130, 100, 255}, {200, 200, 110, 255}, {40, 40, 40, 255},
}

// PreviewScale is the whole-number zoom Preview draws a w x h canvas at: up to 8, so the longer side reaches about 512 pixels.
func PreviewScale(w, h int) int {
	return min(max(512/max(w, h, 1), 1), 8)
}

// Preview draws the parts back to front over a checkerboard, enlarged scale times, each triangle tinted by its vertices' bone weights in the palette's colours, the mesh edges dark, and each bone as a line in its colour from a dot at its head.
func (r *Rig) Preview(parts []Part, scale int) *image.NRGBA {
	k := float64(scale)
	out := image.NewNRGBA(image.Rect(0, 0, r.Width*scale, r.Height*scale))
	for y := range out.Rect.Dy() {
		for x := range out.Rect.Dx() {
			c := uint8(205)
			if (x/8+y/8)%2 == 1 {
				c = 235
			}
			out.SetNRGBA(x, y, color.NRGBA{c, c, c, 255})
		}
	}
	for _, p := range parts {
		for y := range out.Rect.Dy() {
			for x := range out.Rect.Dx() {
				blend(out, x, y, p.Image.NRGBAAt(x/scale, y/scale), 1)
			}
		}
	}
	tint := func(inf []Influence) color.NRGBA {
		var c [3]float64
		for _, w := range inf {
			pc := bonePalette[w.Bone%len(bonePalette)]
			c[0] += w.Weight * float64(pc.R)
			c[1] += w.Weight * float64(pc.G)
			c[2] += w.Weight * float64(pc.B)
		}
		return color.NRGBA{uint8(math.Round(c[0])), uint8(math.Round(c[1])), uint8(math.Round(c[2])), 255}
	}
	to := func(v Vec) Vec { return Vec{v[0] * k, v[1] * k} }
	for _, m := range r.Meshes {
		for _, t := range m.Triangles {
			fillTriangle(out, to(m.Vertices[t[0]]), to(m.Vertices[t[1]]), to(m.Vertices[t[2]]), [3]color.NRGBA{tint(m.Weights[t[0]]), tint(m.Weights[t[1]]), tint(m.Weights[t[2]])}, 0.5)
		}
		edge := color.NRGBA{30, 30, 30, 255}
		for _, t := range m.Triangles {
			for e := range 3 {
				drawLine(out, to(m.Vertices[t[e]]), to(m.Vertices[t[(e+1)%3]]), edge, 0.55)
			}
		}
	}
	for i, b := range r.Bones {
		c := bonePalette[i%len(bonePalette)]
		h, t := to(b.Head), to(b.Tail)
		for _, d := range [][2]float64{{0, 0}, {0.5, 0}, {0, 0.5}, {0.5, 0.5}} {
			drawLine(out, Vec{h[0] + d[0], h[1] + d[1]}, Vec{t[0] + d[0], t[1] + d[1]}, c, 1)
		}
		dot := max(2, scale/2)
		for y := -dot; y <= dot; y++ {
			for x := -dot; x <= dot; x++ {
				if x*x+y*y <= dot*dot {
					blend(out, int(math.Floor(h[0]))+x, int(math.Floor(h[1]))+y, color.NRGBA{255, 255, 255, 255}, 1)
				}
			}
		}
		for y := -dot + 1; y < dot; y++ {
			for x := -dot + 1; x < dot; x++ {
				if x*x+y*y < (dot-1)*(dot-1)+1 {
					blend(out, int(math.Floor(h[0]))+x, int(math.Floor(h[1]))+y, c, 1)
				}
			}
		}
	}
	return out
}

// blend draws c over the pixel at opacity a times c's alpha.
func blend(img *image.NRGBA, x, y int, c color.NRGBA, a float64) {
	if !image.Pt(x, y).In(img.Rect) {
		return
	}
	a *= float64(c.A) / 255
	if a <= 0 {
		return
	}
	d := img.NRGBAAt(x, y)
	mix := func(u, v uint8) uint8 { return uint8(math.Round(float64(u)*(1-a) + float64(v)*a)) }
	img.SetNRGBA(x, y, color.NRGBA{mix(d.R, c.R), mix(d.G, c.G), mix(d.B, c.B), 255})
}

func drawLine(img *image.NRGBA, a, b Vec, c color.NRGBA, op float64) {
	steps := int(math.Ceil(max(math.Abs(b[0]-a[0]), math.Abs(b[1]-a[1])))) + 1
	for s := 0; s <= steps; s++ {
		t := float64(s) / float64(steps)
		blend(img, int(math.Floor(a[0]+t*(b[0]-a[0]))), int(math.Floor(a[1]+t*(b[1]-a[1]))), c, op)
	}
}

// fillTriangle blends, at opacity op, the colours of a triangle's corners interpolated over the pixels whose centres lie inside it.
func fillTriangle(img *image.NRGBA, a, b, c Vec, col [3]color.NRGBA, op float64) {
	area := cross(a, b, c)
	if math.Abs(area) < 1e-12 {
		return
	}
	r := image.Rect(int(math.Floor(min(a[0], b[0], c[0]))), int(math.Floor(min(a[1], b[1], c[1]))), int(math.Ceil(max(a[0], b[0], c[0]))), int(math.Ceil(max(a[1], b[1], c[1])))).Intersect(img.Rect)
	for y := r.Min.Y; y < r.Max.Y; y++ {
		for x := r.Min.X; x < r.Max.X; x++ {
			p := Vec{float64(x) + 0.5, float64(y) + 0.5}
			wa, wb, wc := cross(b, c, p)/area, cross(c, a, p)/area, cross(a, b, p)/area
			if wa < 0 || wb < 0 || wc < 0 {
				continue
			}
			mix := func(f func(color.NRGBA) uint8) uint8 {
				return uint8(math.Round(wa*float64(f(col[0])) + wb*float64(f(col[1])) + wc*float64(f(col[2]))))
			}
			blend(img, x, y, color.NRGBA{mix(func(c color.NRGBA) uint8 { return c.R }), mix(func(c color.NRGBA) uint8 { return c.G }), mix(func(c color.NRGBA) uint8 { return c.B }), 255}, op)
		}
	}
}
