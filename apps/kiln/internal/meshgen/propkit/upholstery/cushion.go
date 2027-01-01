// Package upholstery makes the soft parts of seating: boxed cushions with piped seams, throw pillows with pinched corners and a blanket draped over an arm.
package upholstery

import (
	"math"
	"slices"

	. "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/meshgen/propkit"
)

// Cushion is a boxed cushion lying flat about the origin: two panels joined by a band, with a cord sewn into both seams.
type Cushion struct {
	// W, H and D are its width, its thickness between the seams and its depth in metres.
	W, H, D float64
	// Corner is the radius of its corners seen from above, 0 for one that suits its size.
	Corner float64
	// Crown is how far the filling lifts the top above its seam, and Under how far it pushes the bottom down.
	Crown, Under float64
	// Sag is how far the middle of the top has sunk from use.
	Sag float64
	// Bulge is how far the band stands out between the seams.
	Bulge float64
	// Welt is the radius of the cord.
	Welt float64
	Seed uint64
}

// rim is the outline of a rounded rectangle, each point with the direction that leads out of it.
func rim(w, d, r float64) (at, out [][2]float64) {
	const corner = 4
	side := func(l float64) int { return int(Clamp(math.Ceil(l/0.09), 2, 12)) }
	hw, hd := w/2-r, d/2-r
	add := func(x, z, nx, nz float64) {
		at, out = append(at, [2]float64{x, z}), append(out, [2]float64{nx, nz})
	}
	for k := range 4 {
		sin, cos := [4]float64{0, 1, 0, -1}[k], [4]float64{1, 0, -1, 0}[k]
		// turn takes the right side, run from the front to the back, to side k.
		turn := func(x, z float64) (float64, float64) { return x*cos - z*sin, -(x*sin + z*cos) }
		hx, hz := hw, hd
		if k%2 == 1 {
			hx, hz = hd, hw
		}
		n := side(2 * hz)
		for i := range n {
			x, z := turn(hx+r, Mix(-hz, hz, float64(i)/float64(n)))
			nx, nz := turn(1, 0)
			add(x, z, nx, nz)
		}
		for i := range corner {
			s, c := math.Sincos(math.Pi / 2 * float64(i) / corner)
			x, z := turn(hx+r*c, hz+r*s)
			nx, nz := turn(c, s)
			add(x, z, nx, nz)
		}
	}
	return at, out
}

// Shell builds the cushion.
func (c Cushion) Shell() *Shell {
	r := c.Corner
	if r == 0 {
		r = Clamp(min(c.W, c.D)*0.09, 0.012, 0.05)
	}
	at, out := rim(c.W, c.D, min(r, c.W/2.01, c.D/2.01))
	var rings [][]Vec
	ring := func(f func(x, z, nx, nz float64) Vec) {
		r := make([]Vec, len(at))
		for i, p := range at {
			r[i] = f(p[0], p[1], out[i][0], out[i][1])
		}
		rings = append(rings, r)
	}
	// panel is a ring of the top or the bottom at the share f of the way to the seam.
	panel := func(f, seam, rise, sag float64) {
		ring(func(x, z, _, _ float64) Vec {
			x, z = x*f, z*f
			y := rise * (1 - math.Pow(f, 4.5))
			u, v := x/(0.36*c.W), z/(0.36*c.D)
			y -= sag * math.Exp(-u*u-v*v)
			// The cover never lies quite even on its filling.
			y += math.Abs(rise) * 0.3 * (Noise(x*7+40, z*7+40, 0, 0, c.Seed) - 0.5) * (1 - f*f)
			if rise < 0 {
				y = rise * (1 - math.Pow(f, 4.5))
			}
			return Vec{x, seam + y, z}
		})
	}
	// cord is half a turn of the piping about its own middle, which stands a little out from the panels.
	cord := func(y, from, to float64) {
		const steps = 5
		for i := range steps + 1 {
			sin, cos := math.Sincos(Mix(from, to, float64(i)/steps) * math.Pi / 180)
			ring(func(x, z, nx, nz float64) Vec {
				o := c.Welt * (0.45 + cos)
				return Vec{x + nx*o, y + c.Welt*sin, z + nz*o}
			})
		}
	}
	top, low := c.H/2, -c.H/2
	for _, f := range []float64{0.15, 0.4, 0.62, 0.8, 0.91, 0.97} {
		panel(f, top, c.Crown, c.Sag)
	}
	cord(top, 150, -75)
	for i := 1; i < 4; i++ {
		t := float64(i)/4*2 - 1
		ring(func(x, z, nx, nz float64) Vec {
			o := c.Bulge * (1 - t*t) * (0.8 + 0.4*Noise(x*6+9, z*6+9, 0, 0, c.Seed+1))
			return Vec{x + nx*o, Mix(top-c.Welt, low+c.Welt, (t+1)/2), z + nz*o}
		})
	}
	cord(low, 75, -150)
	for _, f := range []float64{0.94, 0.5} {
		panel(f, low, -c.Under, 0)
	}
	slices.Reverse(rings) // Loft runs upwards
	return Loft(rings)
}
