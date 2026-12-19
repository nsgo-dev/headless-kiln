package pointcache

import (
	"image"
	"image/color"
	"math"
)

// previewPanel is the side of each square panel of Preview in pixels, drawn at previewSS times the size and averaged down.
const (
	previewPanel = 512
	previewSS    = 2
)

// Preview draws the source mesh and its points side by side from the same three-quarter view: the mesh flat-lit in its base colour, and each point as a dot lit by its normal in its albedo times its colour. Dots nearer the camera hide farther ones, so a volume reads as filled and a surface as a skin.
func Preview(m *Mesh, c *Cloud) *image.NRGBA {
	size := previewPanel * previewSS
	lo, hi := m.Bounds()
	center := [3]float64{(lo[0] + hi[0]) / 2, (lo[1] + hi[1]) / 2, (lo[2] + hi[2]) / 2}
	radius := 0.5 * norm(sub(hi, lo))
	if !(radius > 0) {
		radius = 1
	}
	yaw, pitch := 35*math.Pi/180, 25*math.Pi/180
	sy, cy := math.Sincos(yaw)
	sp, cp := math.Sincos(pitch)
	// view maps a world point to pixel x, y and depth (larger is nearer).
	scale := float64(size) * 0.46 / radius
	view := func(p [3]float64) (float64, float64, float64) {
		d := sub(p, center)
		x := cy*d[0] - sy*d[2]
		z := sy*d[0] + cy*d[2]
		y := cp*d[1] - sp*z
		z = sp*d[1] + cp*z
		return float64(size)/2 + x*scale, float64(size)/2 - y*scale, z
	}
	light := unit([3]float64{-0.4, 0.8, 0.6})
	shade := func(n [3]float64, base [4]float64) [3]float64 {
		l := 0.3 + 0.7*max(0, dot(n, light))
		return [3]float64{base[0] * l, base[1] * l, base[2] * l}
	}

	left := newCanvas(size)
	for ti, t := range m.Tris {
		var px, py, pz [3]float64
		for k, v := range t {
			px[k], py[k], pz[k] = view(m.Positions[v])
		}
		fn := unit(m.faceCross(t))
		left.triangle(px, py, pz, func(w [3]float64) [3]float64 {
			_, _, col, _, alb := m.point(ti, w)
			for a := range 4 {
				alb[a] *= col[a]
			}
			return shade(fn, alb)
		})
	}

	right := newCanvas(size)
	r := max(1.0, math.Round(float64(size)/math.Sqrt(float64(max(c.Len(), 1)))*0.2))
	for i, p := range c.Positions {
		x, y, z := view([3]float64{float64(p[0]), float64(p[1]), float64(p[2])})
		n := c.Normals[i]
		var base [4]float64
		for a := range 4 {
			base[a] = float64(c.Albedo[i][a]) * float64(c.Colors[i][a])
		}
		right.dot(x, y, z, r, shade([3]float64{float64(n[0]), float64(n[1]), float64(n[2])}, base))
	}

	out := image.NewNRGBA(image.Rect(0, 0, 2*previewPanel, previewPanel))
	left.downsample(out, 0)
	right.downsample(out, previewPanel)
	return out
}

// canvas is a linear colour buffer with depth, larger depth nearer.
type canvas struct {
	size  int
	rgb   [][3]float64
	depth []float64
}

func newCanvas(size int) *canvas {
	c := &canvas{size: size, rgb: make([][3]float64, size*size), depth: make([]float64, size*size)}
	for i := range c.depth {
		c.depth[i] = math.Inf(-1)
		c.rgb[i] = [3]float64{0.02, 0.022, 0.026}
	}
	return c
}

func (c *canvas) plot(x, y int, z float64, col [3]float64) {
	if x < 0 || y < 0 || x >= c.size || y >= c.size {
		return
	}
	i := y*c.size + x
	if z > c.depth[i] {
		c.depth[i], c.rgb[i] = z, col
	}
}

// triangle fills the triangle at pixel corners px, py with depths pz, colouring each pixel by its barycentric weights.
func (c *canvas) triangle(px, py, pz [3]float64, col func(w [3]float64) [3]float64) {
	area := (px[1]-px[0])*(py[2]-py[0]) - (px[2]-px[0])*(py[1]-py[0])
	if math.Abs(area) < 1e-12 {
		return
	}
	x0 := max(0, int(math.Floor(min(px[0], px[1], px[2]))))
	x1 := min(c.size-1, int(math.Ceil(max(px[0], px[1], px[2]))))
	y0 := max(0, int(math.Floor(min(py[0], py[1], py[2]))))
	y1 := min(c.size-1, int(math.Ceil(max(py[0], py[1], py[2]))))
	for y := y0; y <= y1; y++ {
		for x := x0; x <= x1; x++ {
			fx, fy := float64(x)+0.5, float64(y)+0.5
			w0 := ((px[1]-fx)*(py[2]-fy) - (px[2]-fx)*(py[1]-fy)) / area
			w1 := ((px[2]-fx)*(py[0]-fy) - (px[0]-fx)*(py[2]-fy)) / area
			w2 := 1 - w0 - w1
			if w0 < 0 || w1 < 0 || w2 < 0 {
				continue
			}
			z := w0*pz[0] + w1*pz[1] + w2*pz[2]
			if i := y*c.size + x; z > c.depth[i] {
				c.depth[i], c.rgb[i] = z, col([3]float64{w0, w1, w2})
			}
		}
	}
}

// dot draws a disc of radius r around x, y at depth z.
func (c *canvas) dot(x, y, z, r float64, col [3]float64) {
	for iy := int(math.Floor(y - r)); iy <= int(math.Ceil(y+r)); iy++ {
		for ix := int(math.Floor(x - r)); ix <= int(math.Ceil(x+r)); ix++ {
			dx, dy := float64(ix)+0.5-x, float64(iy)+0.5-y
			if dx*dx+dy*dy <= r*r {
				c.plot(ix, iy, z, col)
			}
		}
	}
}

// downsample averages previewSS x previewSS blocks into out from column x0 on, encoding sRGB.
func (c *canvas) downsample(out *image.NRGBA, x0 int) {
	n := c.size / previewSS
	for y := range n {
		for x := range n {
			var s [3]float64
			for j := range previewSS {
				for i := range previewSS {
					p := c.rgb[(y*previewSS+j)*c.size+x*previewSS+i]
					for a := range 3 {
						s[a] += p[a]
					}
				}
			}
			k := float64(previewSS * previewSS)
			out.SetNRGBA(x0+x, y, color.NRGBA{R: srgb8(s[0] / k), G: srgb8(s[1] / k), B: srgb8(s[2] / k), A: 255})
		}
	}
}

func srgb8(v float64) uint8 {
	v = min(1, max(0, v))
	if v <= 0.0031308 {
		v *= 12.92
	} else {
		v = 1.055*math.Pow(v, 1/2.4) - 0.055
	}
	return uint8(math.Round(v * 255))
}
