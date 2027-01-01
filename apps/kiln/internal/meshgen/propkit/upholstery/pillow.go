package upholstery

import (
	"math"

	. "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/meshgen/propkit"
)

// Pillow is a throw pillow standing about the origin, its front towards +Z: two squares of cloth sewn together all round, full in the middle and flat in the corners, with a hollow in its upper edge where a hand has pressed it down.
type Pillow struct {
	// W and H are its sides and T its thickness in the middle, in metres.
	W, H, T float64
	// Hollow is how far its upper edge is pressed down, as a share of H.
	Hollow float64
	Seed   uint64
}

// Shell builds the pillow. Its front has UVs 0 to 1 for an image, V down, and so has its back.
func (p Pillow) Shell() *Shell {
	const n, cord = 22, 0.0032
	// The cells get narrower towards the seam, where the cloth turns.
	axis := func(i int) float64 {
		t := float64(i)/n*2 - 1
		return math.Copysign(1-math.Pow(1-math.Abs(t), 1.45), t)
	}
	side := func(t float64) float64 { return math.Pow(max(0, 1-math.Pow(math.Abs(t), 2.3)), 0.6) }
	at := func(u, v, face float64) Vec {
		// The seams are drawn in between the corners by the filling.
		x := p.W / 2 * u * (1 - 0.075*(1-v*v)*u*u)
		y := p.H / 2 * v * (1 - 0.075*(1-u*u)*v*v)
		press := math.Exp(-math.Pow(u/0.42, 2))
		y -= p.Hollow * p.H * press * math.Pow(Smooth(-0.3, 1, v), 1.6)
		z := p.T / 2 * side(u) * side(v) * (1 - 0.1*v)
		// The fold that runs down from the hollow.
		z *= 1 - min(0.5, p.Hollow*5)*math.Exp(-math.Pow(u/0.17, 2))*Smooth(-0.1, 0.95, v)
		// Creases fan out from the corners, where the cloth is gathered.
		du, dv := 1-math.Abs(u), 1-math.Abs(v)
		reach := math.Hypot(du, dv)
		fan := math.Sin(math.Atan2(dv, du)*9 + 5*Noise(u*2+7, v*2+7, 0, 0, p.Seed))
		z += p.T * 0.03 * fan * Smooth(0.05, 0.25, reach) * (1 - Smooth(0.3, 0.75, reach)) * Smooth(0, 0.12, min(du, dv))
		z += p.T * 0.1 * (Fractal(u*1.7+20, v*1.7+20+face*9, 0, 0, 2, p.Seed+1) - 0.5) * side(u) * side(v)
		return Vec{x, y, face * (z + cord*0.7)}
	}
	s := &Shell{}
	grid := func(face float64) int {
		base := len(s.P)
		for j := range n + 1 {
			for i := range n + 1 {
				u, v := axis(i), axis(j)
				s.P = append(s.P, at(u, v, face))
				s.UV = append(s.UV, [2]float64{0.5 + face*u*0.5, 0.5 - v*0.5})
			}
		}
		for j := range n {
			for i := range n {
				a := base + j*(n+1) + i
				b, c, d := a+1, a+n+2, a+n+1
				if face < 0 {
					b, d = d, b
				}
				s.T = append(s.T, [3]int{a, b, c}, [3]int{a, c, d})
			}
		}
		return base
	}
	front, back := grid(1), grid(-1)
	// The cord in the seam joins the two squares.
	var loop [][2]int
	for i := range n {
		loop = append(loop, [2]int{i, 0})
	}
	for j := range n {
		loop = append(loop, [2]int{n, j})
	}
	for i := range n {
		loop = append(loop, [2]int{n - i, n})
	}
	for j := range n {
		loop = append(loop, [2]int{0, n - j})
	}
	const steps = 6
	m := len(loop)
	first := len(s.P)
	for k := range steps + 1 {
		sin, cos := math.Sincos(Mix(135, -135, float64(k)/steps) * math.Pi / 180)
		for i := range m + 1 {
			q := loop[i%m]
			id := q[1]*(n+1) + q[0]
			f, b := s.P[front+id], s.P[back+id]
			prev, next := loop[(i+m-1)%m], loop[(i+1)%m]
			along := Sub(s.P[front+next[1]*(n+1)+next[0]], s.P[front+prev[1]*(n+1)+prev[0]])
			out := Unit(Vec{along[1], -along[0], 0})
			uv := s.UV[front+id]
			switch k {
			case 0:
				s.P = append(s.P, f)
			case steps:
				s.P = append(s.P, b)
			default:
				s.P = append(s.P, Add(Add(Scale(Add(f, b), 0.5), Scale(out, cord*(0.7+cos))), Vec{0, 0, cord * sin}))
			}
			s.UV = append(s.UV, uv)
		}
	}
	for k := range steps {
		for i := range m {
			a := first + k*(m+1) + i
			s.T = append(s.T, [3]int{a, a + m + 1, a + m + 2}, [3]int{a, a + m + 2, a + 1})
		}
	}
	return s
}
