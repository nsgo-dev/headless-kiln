package spriteshape

import (
	"image"
	"image/color"
	"math"
)

// PreviewOptions configures Preview.
type PreviewOptions struct {
	// Scale is preview pixels per sprite pixel; 0 is 1.
	Scale float64
	// Background fills the image before the shape; the zero colour leaves it transparent.
	Background color.NRGBA
	// Collider draws the collision outlines over the shape.
	Collider bool
}

// previewMargin is the empty border around the shape, in preview pixels.
const previewMargin = 4

// maxPreviewSide bounds each side of the preview.
const maxPreviewSide = 8192

// colliderColor is the colour Preview draws collision outlines in.
var colliderColor = color.NRGBA{R: 255, G: 64, B: 128, A: 255}

// Preview draws the shape on the CPU, fill first, then edge tiles and corners in spline order, sampling sprites at their nearest texel, with the same pixels on every run on one architecture.
func (r *Result) Preview(o PreviewOptions) *image.NRGBA {
	sc := o.Scale
	if !(sc > 0) {
		sc = 1
	}
	k := r.PixelsPerUnit * sc
	w := min(int(math.Ceil((r.Max[0]-r.Min[0])*k))+2*previewMargin, maxPreviewSide)
	h := min(int(math.Ceil((r.Max[1]-r.Min[1])*k))+2*previewMargin, maxPreviewSide)
	c := &canvas{img: image.NewNRGBA(image.Rect(0, 0, w, h))}
	if o.Background.A != 0 {
		for i := 0; i < len(c.img.Pix); i += 4 {
			c.img.Pix[i], c.img.Pix[i+1], c.img.Pix[i+2], c.img.Pix[i+3] = o.Background.R, o.Background.G, o.Background.B, o.Background.A
		}
	}
	toImg := func(p Vec) Vec {
		return Vec{(p[0]-r.Min[0])*k + previewMargin, (r.Max[1]-p[1])*k + previewMargin}
	}
	fromImg := func(x, y float64) Vec {
		return Vec{(x-previewMargin)/k + r.Min[0], r.Max[1] - (y-previewMargin)/k}
	}
	for _, b := range r.Splines {
		if f := b.Fill; f != nil {
			t := &r.Textures[f.Texture]
			tile := r.PixelsPerUnit / f.Scale
			for _, tri := range f.Triangles {
				c.triangle([3]Vec{toImg(f.Points[tri[0]]), toImg(f.Points[tri[1]]), toImg(f.Points[tri[2]])}, [3]Vec{}, func(x, y float64, _ Vec) color.NRGBA {
					p := fromImg(x, y)
					return texel(t, wrap(p[0]*tile, t.W), wrap(-p[1]*tile, t.H))
				})
			}
		}
		for _, sg := range b.Segments {
			for _, tl := range sg.Tiles {
				t := &r.Textures[tl.Texture]
				for j := 0; j+1 < len(tl.Outer); j++ {
					o0, o1, i0, i1 := toImg(tl.Outer[j]), toImg(tl.Outer[j+1]), toImg(tl.Inner[j]), toImg(tl.Inner[j+1])
					u0, u1 := tl.U[j], tl.U[j+1]
					c.triangle([3]Vec{o0, o1, i1}, [3]Vec{{u0, 0}, {u1, 0}, {u1, 1}}, clampSampler(t))
					c.triangle([3]Vec{o0, i1, i0}, [3]Vec{{u0, 0}, {u1, 1}, {u0, 1}}, clampSampler(t))
				}
			}
		}
		for _, q := range b.Corners {
			t := &r.Textures[q.Texture]
			p := [4]Vec{toImg(q.P[0]), toImg(q.P[1]), toImg(q.P[2]), toImg(q.P[3])}
			c.triangle([3]Vec{p[0], p[1], p[2]}, [3]Vec{{0, 0}, {1, 0}, {1, 1}}, clampSampler(t))
			c.triangle([3]Vec{p[0], p[2], p[3]}, [3]Vec{{0, 0}, {1, 1}, {0, 1}}, clampSampler(t))
		}
	}
	if o.Collider {
		for _, b := range r.Splines {
			n := len(b.Collider)
			for i := range n {
				if i+1 == n && !b.Closed {
					break
				}
				c.line(toImg(b.Collider[i]), toImg(b.Collider[(i+1)%n]), colliderColor)
			}
		}
	}
	return c.img
}

func wrap(v float64, n int) int {
	i := int(math.Floor(math.Mod(v, float64(n))))
	if i < 0 {
		i += n
	}
	return min(i, n-1)
}

func clampSampler(t *Texture) func(x, y float64, uv Vec) color.NRGBA {
	return func(_, _ float64, uv Vec) color.NRGBA {
		tx := min(max(int(math.Floor(uv[0]*float64(t.W))), 0), t.W-1)
		ty := min(max(int(math.Floor(uv[1]*float64(t.H))), 0), t.H-1)
		return texel(t, tx, ty)
	}
}

func texel(t *Texture, x, y int) color.NRGBA {
	b := t.Image.Bounds()
	return color.NRGBAModel.Convert(t.Image.At(b.Min.X+x, b.Min.Y+y)).(color.NRGBA)
}

// canvas composites triangles over an image in straight alpha.
type canvas struct{ img *image.NRGBA }

// triangle fills the pixels whose centres lie in the triangle p, shading each with the uv interpolated from the corners'. A pixel centre on an edge belongs to the triangle on the edge's left or top, so triangles sharing an edge never both cover it.
func (c *canvas) triangle(p [3]Vec, uv [3]Vec, shade func(x, y float64, uv Vec) color.NRGBA) {
	area := edgeFn(p[0], p[1], p[2])
	if area == 0 || math.IsNaN(area) {
		return
	}
	if area < 0 {
		p[1], p[2] = p[2], p[1]
		uv[1], uv[2] = uv[2], uv[1]
		area = -area
	}
	b := c.img.Rect
	x0 := max(int(math.Floor(min(p[0][0], p[1][0], p[2][0]))), b.Min.X)
	x1 := min(int(math.Ceil(max(p[0][0], p[1][0], p[2][0]))), b.Max.X)
	y0 := max(int(math.Floor(min(p[0][1], p[1][1], p[2][1]))), b.Min.Y)
	y1 := min(int(math.Ceil(max(p[0][1], p[1][1], p[2][1]))), b.Max.Y)
	owns := [3]bool{topLeft(p[1], p[2]), topLeft(p[2], p[0]), topLeft(p[0], p[1])}
	for y := y0; y < y1; y++ {
		cy := float64(y) + 0.5
		for x := x0; x < x1; x++ {
			cx := float64(x) + 0.5
			q := Vec{cx, cy}
			w := [3]float64{edgeFn(p[1], p[2], q), edgeFn(p[2], p[0], q), edgeFn(p[0], p[1], q)}
			in := true
			for i := range 3 {
				if w[i] < 0 || w[i] == 0 && !owns[i] {
					in = false
					break
				}
			}
			if !in {
				continue
			}
			l0, l1 := w[0]/area, w[1]/area
			l2 := 1 - l0 - l1
			c.blend(x, y, shade(cx, cy, Vec{l0*uv[0][0] + l1*uv[1][0] + l2*uv[2][0], l0*uv[0][1] + l1*uv[1][1] + l2*uv[2][1]}))
		}
	}
}

// edgeFn is twice the signed area of a, b, q: positive when q lies to the right of a to b on screen, y down.
func edgeFn(a, b, q Vec) float64 {
	return (b[0]-a[0])*(q[1]-a[1]) - (b[1]-a[1])*(q[0]-a[0])
}

// topLeft reports whether the edge a to b of a triangle wound with positive area is a top or left edge.
func topLeft(a, b Vec) bool {
	d := b.sub(a)
	return d[1] < 0 || d[1] == 0 && d[0] > 0
}

// blend composites s over the pixel at x, y.
func (c *canvas) blend(x, y int, s color.NRGBA) {
	if s.A == 0 {
		return
	}
	i := c.img.PixOffset(x, y)
	px := c.img.Pix[i : i+4 : i+4]
	if s.A == 255 || px[3] == 0 {
		px[0], px[1], px[2], px[3] = s.R, s.G, s.B, s.A
		return
	}
	sa, da := float64(s.A)/255, float64(px[3])/255
	oa := sa + da*(1-sa)
	mix := func(sc, dc uint8) uint8 {
		return uint8(math.Round((float64(sc)*sa + float64(dc)*da*(1-sa)) / oa))
	}
	px[0], px[1], px[2], px[3] = mix(s.R, px[0]), mix(s.G, px[1]), mix(s.B, px[2]), uint8(math.Round(oa*255))
}

// line draws a one-pixel line from a to b.
func (c *canvas) line(a, b Vec, col color.NRGBA) {
	d := b.sub(a)
	steps := int(math.Ceil(max(math.Abs(d[0]), math.Abs(d[1]))*2)) + 1
	for i := range steps + 1 {
		p := lerp(a, b, float64(i)/float64(steps))
		x, y := int(math.Floor(p[0])), int(math.Floor(p[1]))
		if image.Pt(x, y).In(c.img.Rect) {
			c.blend(x, y, col)
		}
	}
}
