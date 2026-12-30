package groundpatch

import "math"

type vec2 = [2]float64

type vec3 = [3]float64

func mix(a, b, t float64) float64 { return a + (b-a)*t }

func clamp01(x float64) float64 { return min(max(x, 0), 1) }

// smooth is the smoothstep of x between a and b, which may run downwards.
func smooth(a, b, x float64) float64 {
	t := clamp01((x - a) / (b - a))
	return t * t * (3 - 2*t)
}

func hash(x, y int64, seed uint64) uint64 {
	h := uint64(x)*0x9e3779b97f4a7c15 ^ uint64(y)*0xc2b2ae3d27d4eb4f ^ seed*0xd6e8feb86659fd93
	h ^= h >> 32
	h *= 0xbf58476d1ce4e5b9
	h ^= h >> 29
	h *= 0x94d049bb133111eb
	return h ^ h>>32
}

// noise is gradient noise in about [-1, 1] with features one unit wide.
func noise(x, y float64, seed uint64) float64 {
	fx, fy := math.Floor(x), math.Floor(y)
	ix, iy := int64(fx), int64(fy)
	x, y = x-fx, y-fy
	corner := func(cx, cy int64) float64 {
		h := hash(ix+cx, iy+cy, seed)
		gx, gy := float64(h&0xffff)/32767.5-1, float64(h>>16&0xffff)/32767.5-1
		return gx*(x-float64(cx)) + gy*(y-float64(cy))
	}
	u, v := x*x*x*(x*(x*6-15)+10), y*y*y*(y*(y*6-15)+10)
	return 1.7 * mix(mix(corner(0, 0), corner(1, 0), u), mix(corner(0, 1), corner(1, 1), u), v)
}

// fbm adds octaves of noise, each twice as fine and half as strong, turned so that their grids never line up.
func fbm(x, y float64, octaves int, seed uint64) float64 {
	sum, amp, total := 0.0, 1.0, 0.0
	for o := range octaves {
		sum += amp * noise(x, y, seed+uint64(o)*7919)
		total += amp
		amp /= 2
		x, y = 1.6*x-1.2*y+3.7, 1.2*x+1.6*y-1.3
	}
	return sum / total
}

// source is a splitmix64 random source.
type source uint64

func (s *source) next() uint64 {
	*s += 0x9e3779b97f4a7c15
	z := uint64(*s)
	z = (z ^ z>>30) * 0xbf58476d1ce4e5b9
	z = (z ^ z>>27) * 0x94d049bb133111eb
	return z ^ z>>31
}

func (s *source) unit() float64 { return float64(s.next()>>11) / (1 << 53) }

func (s *source) between(a, b float64) float64 { return a + (b-a)*s.unit() }

func normalize(a vec3) vec3 {
	l := math.Sqrt(a[0]*a[0] + a[1]*a[1] + a[2]*a[2])
	if l < 1e-12 {
		return vec3{0, 1, 0}
	}
	return vec3{a[0] / l, a[1] / l, a[2] / l}
}

func cross(a, b vec3) vec3 {
	return vec3{a[1]*b[2] - a[2]*b[1], a[2]*b[0] - a[0]*b[2], a[0]*b[1] - a[1]*b[0]}
}

func sub(a, b vec3) vec3 { return vec3{a[0] - b[0], a[1] - b[1], a[2] - b[2]} }

func toLinear(c float64) float64 {
	if c = clamp01(c); c <= 0.04045 {
		return c / 12.92
	}
	return math.Pow((c+0.055)/1.055, 2.4)
}

func linear(c rgb) vec3 { return vec3{toLinear(c[0]), toLinear(c[1]), toLinear(c[2])} }
