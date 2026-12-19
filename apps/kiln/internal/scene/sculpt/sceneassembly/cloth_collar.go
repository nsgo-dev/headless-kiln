package sceneassembly

import (
	"image"
	"image/color"
	"math"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/character/garment"
)

// The sailor collar of rebuilt clothing is drawn as vector art: its outline is read off the concept views, smoothed, and each of its vertices given its distance from the outline's outer edge, which a one-dimensional texture of the collar's colour and stripes is mapped along. The stripes stay sharp at any texel density of the model's atlas, and run parallel to the edge on the front lapels and the back flap alike.
const (
	// collarReach is how far below the neck the collar's outline is looked for.
	CollarReach = 0.3
	// collarFill is the widest gap of another colour inside the collar's outline, a stripe, that the outline closes over.
	CollarFill = 0.007
	// collarOut is how far outside the collar's outline a triangle may lie and still be drawn with it, so the collar's edge falls inside triangles rather than along their ragged edges.
	CollarOut = 0.008
	// collarBandLo and collarBandHi are the distances from the outer edge the collar's texture spans, outside the outline below zero.
	CollarBandLo = -0.012
	collarBandHi = 0.06
	// collarSub is how many pieces each edge of the collar's triangles is split in.
	CollarSub = 3
)

// collarStripesDefault are the stripes, from and to a distance from the outer edge in metres, when the concept's cannot be read.
var CollarStripesDefault = [][2]float64{{0.010, 0.016}, {0.022, 0.028}}

// collarTexture is the collar's texture along U, from collarBandLo to collarBandHi from its outer edge: outside below the edge, the collar's colour above it with the stripes over it in trim, each edge antialiased.
func CollarTexture(outside, collar, trim color.NRGBA, stripes [][2]float64) image.Image {
	const w, h = 1024, 2
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	const ss = 8
	for x := range w {
		var acc [3]float64
		for s := range ss {
			d := CollarBandLo + (float64(x)+(float64(s)+0.5)/ss)/w*(collarBandHi-CollarBandLo)
			c := collar
			if d < 0 {
				c = outside
			} else {
				for _, st := range stripes {
					if d >= st[0] && d < st[1] {
						c = trim
					}
				}
			}
			acc[0] += float64(c.R) / ss
			acc[1] += float64(c.G) / ss
			acc[2] += float64(c.B) / ss
		}
		for y := range h {
			img.SetNRGBA(x, y, color.NRGBA{R: uint8(math.Round(acc[0])), G: uint8(math.Round(acc[1])), B: uint8(math.Round(acc[2])), A: 255})
		}
	}
	return img
}

// collarU is a corner's U on collarTexture at distance d from the outer edge, kept off the texture's ends so it never wraps.
func CollarU(d float64) float32 {
	return float32(math.Min(0.998, math.Max(0.002, (d-CollarBandLo)/(collarBandHi-CollarBandLo))))
}

func DilateMask(m []bool, w, h, r int) []bool {
	out := make([]bool, len(m))
	for y := range h {
		for x := range w {
			if !m[y*w+x] {
				continue
			}
			for dy := -r; dy <= r; dy++ {
				for dx := -r; dx <= r; dx++ {
					xx, yy := x+dx, y+dy
					if dx*dx+dy*dy <= r*r && xx >= 0 && yy >= 0 && xx < w && yy < h {
						out[yy*w+xx] = true
					}
				}
			}
		}
	}
	return out
}

func ErodeMask(m []bool, w, h, r int) []bool {
	inv := make([]bool, len(m))
	for i, v := range m {
		inv[i] = !v
	}
	inv = DilateMask(inv, w, h, r)
	for i, v := range inv {
		inv[i] = !v
	}
	return inv
}

// fillHoles sets the pixels of m the outside of its box cannot reach without crossing it.
func FillHoles(m []bool, w, h int) []bool {
	seen := make([]bool, len(m))
	var queue []int
	for i := range m {
		x, y := i%w, i/w
		if !m[i] && (x == 0 || y == 0 || x == w-1 || y == h-1) {
			seen[i] = true
			queue = append(queue, i)
		}
	}
	for q := 0; q < len(queue); q++ {
		i := queue[q]
		x, y := i%w, i/w
		for _, d := range [4][2]int{{1, 0}, {-1, 0}, {0, 1}, {0, -1}} {
			xx, yy := x+d[0], y+d[1]
			if xx >= 0 && yy >= 0 && xx < w && yy < h && !m[yy*w+xx] && !seen[yy*w+xx] {
				seen[yy*w+xx] = true
				queue = append(queue, yy*w+xx)
			}
		}
	}
	out := make([]bool, len(m))
	for i := range m {
		out[i] = m[i] || !seen[i]
	}
	return out
}

// boxBlur averages v over the (2r+1)² box round each pixel, clamped to the image.
func BoxBlur(v []float64, w, h, r int) []float64 {
	tmp := make([]float64, len(v))
	for y := range h {
		for x := range w {
			s, n := 0.0, 0
			for dx := -r; dx <= r; dx++ {
				if xx := x + dx; xx >= 0 && xx < w {
					s += v[y*w+xx]
					n++
				}
			}
			tmp[y*w+x] = s / float64(n)
		}
	}
	out := make([]float64, len(v))
	for y := range h {
		for x := range w {
			s, n := 0.0, 0
			for dy := -r; dy <= r; dy++ {
				if yy := y + dy; yy >= 0 && yy < h {
					s += tmp[yy*w+x]
					n++
				}
			}
			out[y*w+x] = s / float64(n)
		}
	}
	return out
}

// distanceTransform is each pixel's Euclidean distance in pixels to the nearest set pixel of seed, by Felzenszwalb and Huttenlocher's separable transform; +Inf with none set.
func DistanceTransform(seed []bool, w, h int) []float64 {
	const inf = 1e20
	f := make([]float64, len(seed))
	for i, s := range seed {
		if !s {
			f[i] = inf
		}
	}
	line := func(get func(int) float64, set func(int, float64), n int) {
		v := make([]int, n)
		z := make([]float64, n+1)
		g := make([]float64, n)
		for q := range n {
			g[q] = get(q)
		}
		k := 0
		v[0], z[0], z[1] = 0, -inf, inf
		for q := 1; q < n; q++ {
			s := ((g[q] + float64(q*q)) - (g[v[k]] + float64(v[k]*v[k]))) / float64(2*q-2*v[k])
			for s <= z[k] {
				k--
				s = ((g[q] + float64(q*q)) - (g[v[k]] + float64(v[k]*v[k]))) / float64(2*q-2*v[k])
			}
			k++
			v[k], z[k], z[k+1] = q, s, inf
		}
		k = 0
		for q := range n {
			for z[k+1] < float64(q) {
				k++
			}
			d := float64(q - v[k])
			set(q, d*d+g[v[k]])
		}
	}
	for x := range w {
		line(func(q int) float64 { return f[q*w+x] }, func(q int, d float64) { f[q*w+x] = d }, h)
	}
	for y := range h {
		line(func(q int) float64 { return f[y*w+q] }, func(q int, d float64) { f[y*w+q] = d }, w)
	}
	out := make([]float64, len(f))
	for i, d := range f {
		if d >= inf/2 {
			out[i] = math.Inf(1)
		} else {
			out[i] = math.Sqrt(d)
		}
	}
	return out
}

// clothSplit is a set of a cloth part's triangles drawn apart from it in a material of their own, each corner with its own UV.
type ClothSplit struct {
	Pi   int `json:"-" yaml:"-" xml:"-"`
	Tris []int
	Uv   [][3][2]float32
	Mat  garment.Material `json:"-" yaml:"-" xml:"-"`
	// sheer draws it with the outfit's sheer pieces.
	Sheer bool `json:"-" yaml:"-" xml:"-"`
	// sub, above 1, splits each triangle's edges in sub, and uvAt gives the UV at each new corner, triangle ti's point p in world space.
	Sub  int                                   `json:"-" yaml:"-" xml:"-"`
	UvAt func(ti int, p [3]float64) [2]float32 `json:"-" yaml:"-" xml:"-"`
}

// ClothCollar is the sailor collar the rebuild drew as vector art.
type ClothCollar struct {
	Triangles int `json:"triangles"`
	// Stripes are the stripes' spans from the collar's outer edge, in metres.
	Stripes [][2]float64 `json:"stripes"`
}

// collarSmooth is how many rounds of Taubin smoothing the collar's surface takes: the reconstruction ripples it, which bends the stripes into zigzags seen from above.
const CollarSmooth = 15
