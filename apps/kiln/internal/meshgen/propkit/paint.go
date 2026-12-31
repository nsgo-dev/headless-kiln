package propkit

import (
	"image"
	"math"
)

// Rand is a small seeded generator with the same numbers on every machine.
type Rand struct{ state uint64 }

// NewRand returns the generator of a seed.
func NewRand(seed int64) *Rand { return &Rand{uint64(seed)*0x9e3779b97f4a7c15 + 0x632be59bd9b4e019} }

func (r *Rand) next() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ z>>30) * 0xbf58476d1ce4e5b9
	z = (z ^ z>>27) * 0x94d049bb133111eb
	return z ^ z>>31
}

// F is a number from 0 up to 1.
func (r *Rand) F() float64 { return float64(r.next()>>11) / (1 << 53) }

// In is a number from lo up to hi.
func (r *Rand) In(lo, hi float64) float64 { return lo + (hi-lo)*r.F() }

// Off is a number within a of zero.
func (r *Rand) Off(a float64) float64 { return r.In(-a, a) }

// N is a whole number from 0 up to n.
func (r *Rand) N(n int) int { return int(r.F() * float64(n)) }

func hash(x, y int, seed uint64) float64 {
	h := uint64(uint32(x))*0x8da6b343 ^ uint64(uint32(y))*0xd8163841 ^ seed*0x9e3779b97f4a7c15
	h = (h ^ h>>31) * 0xbf58476d1ce4e5b9
	h = (h ^ h>>27) * 0x94d049bb133111eb
	return float64((h^h>>31)>>11) / (1 << 53)
}

// Noise is smooth noise from 0 to 1 with cells of size 1 that repeats every px by py cells; 0 does not repeat.
func Noise(x, y float64, px, py int, seed uint64) float64 {
	fx, fy := math.Floor(x), math.Floor(y)
	ix, iy := int(fx), int(fy)
	tx, ty := x-fx, y-fy
	tx, ty = tx*tx*(3-2*tx), ty*ty*(3-2*ty)
	wrap := func(i, p int) int {
		if p <= 0 {
			return i
		}
		return ((i % p) + p) % p
	}
	x0, x1, y0, y1 := wrap(ix, px), wrap(ix+1, px), wrap(iy, py), wrap(iy+1, py)
	return Mix(Mix(hash(x0, y0, seed), hash(x1, y0, seed), tx), Mix(hash(x0, y1, seed), hash(x1, y1, seed), tx), ty)
}

// Fractal sums octaves of Noise, each twice as fine and half as strong, to 0 to 1.
func Fractal(x, y float64, px, py, octaves int, seed uint64) float64 {
	sum, amp, all := 0.0, 1.0, 0.0
	for o := range octaves {
		sum += amp * Noise(x, y, px, py, seed+uint64(o)*7919)
		all += amp
		x, y, px, py, amp = x*2, y*2, px*2, py*2, amp/2
	}
	return sum / all
}

// Canvas is a painted surface: linear colour, alpha, height in texels and roughness.
type Canvas struct {
	W, H   int
	Color  []Vec
	Alpha  []float64
	Height []float64
	Rough  []float64
}

// NewCanvas returns an opaque canvas of one colour.
func NewCanvas(w, h int, color Vec, rough float64) *Canvas {
	c := &Canvas{W: w, H: h, Color: make([]Vec, w*h), Alpha: make([]float64, w*h), Height: make([]float64, w*h), Rough: make([]float64, w*h)}
	for i := range c.Color {
		c.Color[i], c.Alpha[i], c.Rough[i] = color, 1, rough
	}
	return c
}

// Each calls f with every texel's index and its middle in texels.
func (c *Canvas) Each(f func(i int, x, y float64)) {
	for y := range c.H {
		for x := range c.W {
			f(y*c.W+x, float64(x)+0.5, float64(y)+0.5)
		}
	}
}

// Over lays a colour over a texel by a.
func (c *Canvas) Over(i int, col Vec, a float64) {
	if a > 0 {
		c.Color[i] = Lerp(c.Color[i], col, min(a, 1))
	}
}

// Stroke draws a line of half width r0 at its start and r1 at its end with soft edges.
func (c *Canvas) Stroke(x0, y0, x1, y1, r0, r1 float64, col Vec, a float64) {
	r := max(r0, r1) + 1
	dx, dy := x1-x0, y1-y0
	l := max(dx*dx+dy*dy, 1e-9)
	c.Within(min(x0, x1)-r, min(y0, y1)-r, max(x0, x1)+r, max(y0, y1)+r, func(i int, x, y float64) {
		t := Clamp(((x-x0)*dx+(y-y0)*dy)/l, 0, 1)
		d := math.Hypot(x-x0-dx*t, y-y0-dy*t)
		c.Over(i, col, a*Clamp(Mix(r0, r1, t)-d+0.5, 0, 1))
	})
}

// Petal draws a leaf from a base point along an angle, pointed at its end.
func (c *Canvas) Petal(x, y, angle, length, width float64, col Vec, a float64) {
	sin, cos := math.Sincos(angle)
	r := length + 1
	c.Within(x-r, y-r, x+r, y+r, func(i int, px, py float64) {
		u, v := (px-x)*cos+(py-y)*sin, -(px-x)*sin+(py-y)*cos
		t := u / length
		if t < -0.05 || t > 1.05 {
			return
		}
		t = Clamp(t, 0, 1)
		half := width / 2 * math.Sin(math.Pi*math.Pow(t, 0.75))
		c.Over(i, col, a*Clamp(half-math.Abs(v)+0.5, 0, 1))
	})
}

// Lobe draws a petal that is broad and round towards its end.
func (c *Canvas) Lobe(x, y, angle, length, width float64, col Vec, a float64) {
	sin, cos := math.Sincos(angle)
	r := length + width/2 + 1
	c.Within(x-r, y-r, x+r, y+r, func(i int, px, py float64) {
		u, v := (px-x)*cos+(py-y)*sin, -(px-x)*sin+(py-y)*cos
		const widest = 0.66
		t := u/length - widest
		if t < 0 {
			t /= widest
		} else {
			t /= 1 - widest
		}
		if t < -1 || t > 1 {
			return
		}
		half := width / 2 * math.Sqrt(1-t*t)
		c.Over(i, col, a*Clamp(half-math.Abs(v)+0.5, 0, 1))
	})
}

// Dot draws a disc.
func (c *Canvas) Dot(x, y, r float64, col Vec, a float64) { c.Stroke(x, y, x, y, r, r, col, a) }

// Within visits the texels of a rectangle, which wraps round from side to side.
func (c *Canvas) Within(x0, y0, x1, y1 float64, f func(i int, x, y float64)) {
	for y := max(0, int(math.Floor(y0))); y <= min(c.H-1, int(math.Ceil(y1))); y++ {
		for x := int(math.Floor(x0)); x <= int(math.Ceil(x1)); x++ {
			f(y*c.W+((x%c.W)+c.W)%c.W, float64(x)+0.5, float64(y)+0.5)
		}
	}
}

func byte255(v float64) uint8 { return uint8(math.Round(Clamp(v, 0, 1) * 255)) }

// Base is the canvas's colour and alpha as an sRGB image.
func (c *Canvas) Base() *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, c.W, c.H))
	for i, p := range c.Color {
		img.Pix[4*i], img.Pix[4*i+1], img.Pix[4*i+2], img.Pix[4*i+3] = byte255(srgb(p[0])), byte255(srgb(p[1])), byte255(srgb(p[2])), byte255(c.Alpha[i])
	}
	return img
}

// Normal is the canvas's height as a tangent-space normal map, green up.
func (c *Canvas) Normal(strength float64) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, c.W, c.H))
	at := func(x, y int) float64 { return c.Height[((y+c.H)%c.H)*c.W+(x+c.W)%c.W] }
	for y := range c.H {
		for x := range c.W {
			n := Unit(Vec{-(at(x+1, y) - at(x-1, y)) / 2 * strength, (at(x, y+1) - at(x, y-1)) / 2 * strength, 1})
			i := 4 * (y*c.W + x)
			img.Pix[i], img.Pix[i+1], img.Pix[i+2], img.Pix[i+3] = byte255(n[0]/2+0.5), byte255(n[1]/2+0.5), byte255(n[2]/2+0.5), 255
		}
	}
	return img
}

// ORM is the canvas's roughness as a glTF metallic-roughness image of a metalness.
func (c *Canvas) ORM(metallic float64) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, c.W, c.H))
	for i, r := range c.Rough {
		img.Pix[4*i], img.Pix[4*i+1], img.Pix[4*i+2], img.Pix[4*i+3] = 255, byte255(r), byte255(metallic), 255
	}
	return img
}
