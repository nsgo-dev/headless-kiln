package upholstery

import (
	"math"

	. "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/meshgen/propkit"
)

// Arm is the section of a sofa's right arm seen from the front: the x of its two sides, the height of its top, the radius with which the top turns into the sides, and the height of the seat beside it.
type Arm struct {
	In, Out, Top, Turn, Seat float64
}

// Throw is a blanket laid over an arm: it lies on the seat, climbs the arm, hangs down outside and ends in a fringe on both sides.
type Throw struct {
	Arm
	// Z is where its middle lies along the arm, W how wide the folded blanket is and Low the height of its outer edge.
	Z, W, Low float64
	// Left lays it over the left arm instead.
	Left bool
	Seed int64
}

// trace is a line in the plane of an arm's section with the direction away from the arm and the length so far at each point.
type trace []struct {
	p, n [2]float64
	s    float64
}

func (t *trace) put(x, y, nx, ny float64) {
	s := 0.0
	if k := len(*t); k > 0 {
		q := (*t)[k-1]
		s = q.s + math.Hypot(x-q.p[0], y-q.p[1])
	}
	*t = append(*t, struct {
		p, n [2]float64
		s    float64
	}{[2]float64{x, y}, [2]float64{nx, ny}, s})
}

func (t *trace) line(x0, y0, x1, y1, nx, ny float64) {
	n := max(1, int(math.Ceil(math.Hypot(x1-x0, y1-y0)/0.02)))
	for i := range n {
		f := float64(i) / float64(n)
		t.put(Mix(x0, x1, f), Mix(y0, y1, f), nx, ny)
	}
}

// arc turns about a point; the arm lies on the side of the middle when out is 1.
func (t *trace) arc(cx, cy, r, from, to, out float64) {
	n := max(4, int(math.Ceil(math.Abs(to-from)*r/0.013)))
	for i := range n {
		sin, cos := math.Sincos(Mix(from, to, float64(i)/float64(n)))
		t.put(cx+r*cos, cy+r*sin, out*cos, out*sin)
	}
}

// Shells builds the blanket, whose top has UVs 0 to 1 for an image that runs from the seat over the arm, and its fringe.
func (t Throw) Shells() (cloth, fringe *Shell) {
	const (
		thick = 0.0035
		clear = 0.004 // between the cloth and what it lies on
		inner = 0.035 // the radius with which it turns from the seat up the arm
		lie   = 0.13  // how far it reaches over the seat
	)
	seed := uint64(t.Seed)
	in, out, top, r, seat := t.In-clear, t.Out+clear, t.Top+clear, t.Turn+clear, t.Seat+clear
	var path trace
	path.line(in-inner-lie, seat, in-inner, seat, 0, 1)
	path.arc(in-inner, seat+inner, inner, -math.Pi/2, 0, -1)
	path.line(in, seat+inner, in, top-r, -1, 0)
	path.arc(in+r, top-r, r, math.Pi, math.Pi/2, 1)
	path.line(in+r, top, out-r, top, 0, 1)
	path.arc(out-r, top-r, r, math.Pi/2, 0, 1)
	path.line(out, top-r, out, t.Low, 1, 0)
	path.put(out, t.Low, 1, 0)
	// over is where the blanket passes the middle of the arm.
	over := 0.0
	for _, q := range path {
		if q.p[0] <= (t.In+t.Out)/2 {
			over = q.s
		}
	}
	// lay is the point of the blanket at step i of the path and the share w across it, lifted off by up.
	lay := func(i int, w, up float64) Vec {
		q := path[i]
		// It is gathered on the arm and opens towards its ends.
		loose := Smooth(0.07, 0.5, math.Abs(q.s-over))
		z := t.Z + (w-0.5)*t.W*Mix(0.8, 1, loose) + 0.05*(q.s-over) + 0.012*(Noise(q.s*5, w*2, 0, 0, seed)-0.5)
		folds := w*4.2 + 0.35*math.Sin(q.s*3.1+1) + 0.5*(Noise(q.s*2.2, w*3, 0, 0, seed+1)-0.5)
		h := Mix(0.006, 0.026, loose) * math.Pow(0.5-0.5*math.Cos(2*math.Pi*folds), 1.3)
		if q.n[1] > 0.9 && q.s < over {
			// On the seat its own weight presses it flat.
			h *= 0.5
		}
		h += 0.003*Noise(q.s*14, w*14, 0, 0, seed+2) + up
		return Vec{q.p[0] + q.n[0]*h, q.p[1] + q.n[1]*h, z}
	}
	nu, nv := len(path)-1, 32
	sheet := func(up float64) func(u, v float64) Vec {
		return func(u, v float64) Vec { return lay(int(math.Round(u*float64(nu))), v, up) }
	}
	cloth = Slab(nu, nv, sheet(thick), sheet(0))
	for i, p := range cloth.UV {
		cloth.UV[i] = [2]float64{1 - p[1], p[0]}
	}
	rand := NewRand(t.Seed + 11)
	fringe = &Shell{}
	n := int(t.W / 0.0125)
	for _, end := range []int{0, nu} {
		dir := Vec{0, -1, 0}
		if end == 0 {
			dir = Vec{-1, 0, 0}
		}
		for k := range n {
			from := lay(end, (float64(k)+0.5)/float64(n), thick*0.5)
			l, sway := rand.In(0.05, 0.065), rand.Off(0.006)
			var p []Vec
			for i := range 5 {
				f := float64(i) / 4
				at := Add(from, Scale(dir, l*f-0.004))
				at[2] += sway * f * f
				if end == 0 {
					// It sinks onto the seat.
					at[1] = Mix(at[1], seat+0.0035, Smooth(0, 0.6, f))
				}
				p = append(p, at)
			}
			fringe.Join(Tube(p, Vec{0, 0, 1}, 5, func(t float64) (float64, float64) {
				if t > 0.2 && t < 0.3 {
					return 0.0046, 0.0046 // the knot
				}
				return 0.0032 * (1 - 0.25*t), 0.0032 * (1 - 0.25*t)
			}))
		}
	}
	if t.Left {
		cloth.Mirror()
		fringe.Mirror()
	}
	return cloth, fringe
}

// Blanket paints a wool throw woven in herringbone, with bands of a second colour near both ends, which are the top and the bottom of the image.
func Blanket(color, band Vec, seed int64) *Canvas {
	c := NewCanvas(512, 1024, color, 0.95)
	s := uint64(seed)
	c.Each(func(i int, x, y float64) {
		end := min(y, 1024-y)
		col := color
		if end > 40 && end < 58 || end > 72 && end < 128 || end > 142 && end < 160 {
			col = band
		}
		run := math.Mod(x, 48)
		if run > 24 {
			run = 48 - run
		}
		rib := 0.5 + 0.5*math.Sin((y+run*1.5)*2*math.Pi/9)
		yarn := Noise(x/2.3, y/2.3, 0, 0, s)
		c.Color[i] = Scale(col, 0.66+0.3*rib+0.22*yarn+0.14*(Fractal(x/60, y/60, 0, 0, 3, s+1)-0.5))
		c.Height[i] = 2.6*rib + 1.2*yarn
	})
	return c
}
