package scenelook

import "math"

// Form is how the rows of a plait or a weave lie on a primitive.
type Form uint8

const (
	// Flat has straight rows on each side of a box: level ones on its walls, and along its longer side on top.
	Flat Form = iota
	// Turned has level rings up its wall and rings about the axis on its ends.
	Turned
	// Domed has rings about the axis from its rim to its top, and to its bottom.
	Domed
)

// Shape is the primitive a plait or a weave lies on: its form and its half sizes in metres across its axis, along the first two coordinates of Point.P.
type Shape struct {
	Form Form
	Half [2]float64
}

// plaited is where a point lies in the rows of a plait: f counts rows, u the strands across them, of which one turn holds n, or 0 on a flat side.
type plaited struct{ f, u, n float64 }

// row is the number of p's row and y where p lies across it, from -1 to 1.
func (p plaited) row() (n int64, y float64) {
	i := math.Floor(p.f)
	return int64(i), 2*(p.f-i) - 1
}

// strand is the number of the strand at u, the same one where a turn closes.
func (p plaited) strand(u float64) int64 {
	i := math.Floor(u)
	if p.n > 0 {
		i -= p.n * math.Floor(i/p.n)
	}
	return int64(i)
}

// laid is where in lies in rows one unit of the scale wide whose strands are about apart units from one another. Where the rings grow small half the strands end, and an even number of them always closes the ring.
func (l *Look) laid(in *Point, q [3]float64, apart float64) plaited {
	n := in.Side
	a, b := in.Shape.Half[0]/l.Scale, in.Shape.Half[1]/l.Scale
	if in.Shape.Form == Flat || a <= 0 || b <= 0 {
		x, y, z := math.Abs(n[0]), math.Abs(n[1]), math.Abs(n[2])
		switch {
		case z >= x && z >= y && a >= b:
			return plaited{f: q[1], u: q[0] / apart}
		case z >= x && z >= y:
			return plaited{f: q[0], u: q[1] / apart}
		case x >= y:
			return plaited{f: q[2], u: q[1] / apart}
		}
		return plaited{f: q[2], u: q[0] / apart}
	}
	mean := (a + b) / 2
	x, y := q[0]/a, q[1]/b
	r := mean * math.Hypot(x, y)
	f, ring := q[2], r
	switch {
	case in.Shape.Form == Domed:
		f = r - math.Abs(q[2])
		across, up := math.Hypot(n[0], n[1]), math.Abs(n[2])
		ring = r - (f-math.Floor(f)-0.5)*up/max(across+up, 1e-9)
	case math.Abs(n[2]) > 0.75:
		f = r
		ring = math.Floor(r) + 0.5
	}
	count := 16 * max(1, math.Round(2*math.Pi*mean/apart/16))
	if halves := math.Round(math.Log2(mean / max(ring, 0.3))); halves > 0 {
		count = max(4, 2*math.Round(count/math.Exp2(halves)/2))
	}
	return plaited{f: f, u: (math.Atan2(y, x)/(2*math.Pi) + 0.5) * count, n: count}
}

// stalk draws a part too thin to be plaited, a loose end or a handle's rod, as the one stalk it is.
func (l *Look) stalk(s *Sample, in *Point, q [3]float64) bool {
	if in.Shape.Form == Flat || in.Shape.Half[0]+in.Shape.Half[1] > 1.1*l.Scale {
		return false
	}
	if !s.heightOnly {
		tone := noise([3]float64{q[0] * 2, q[1] * 2, q[2] * 0.3}, l.Seed+531)
		s.Color = s.Color.times(0.92 + 0.12*tone)
	}
	return true
}

// drawStraw is flat straw plaited into a narrow braid and sewn into a hat or a mat: row beside row round the brim and up the crown, each of them two slanting lines of overlapping straws, with a dark seam between one row and the next.
func drawStraw(s *Sample, in *Point, q [3]float64, l *Look) {
	if l.stalk(s, in, q) {
		return
	}
	p := l.laid(in, q, 0.62)
	// A hand sewed it, so the rows are not quite true.
	p.f += 0.10 * noise(scaled(q, 0.35), l.Seed+501)
	row, y := p.row()
	away := math.Abs(y)
	u := p.u + 1.15*away + unit01(hash3(row, 0, 0, l.Seed+502))
	half := int64(0)
	if y > 0 {
		// The straws of one side pass under those of the other, half a straw further on.
		u, half = u+0.5, 1
	}
	x := 2*(u-math.Floor(u)) - 1
	rows, straws := l.see(in, 0.6), l.see(in, 0.35)
	braid := held(math.Sqrt(max(0, 1-away*away*away)), 0.84, rows)
	straw := held(math.Sqrt(max(0, 1-0.92*x*x))*(1-0.25*step(0.25, 0, away)), 0.785, straws)
	s.Height += l.Scale * (0.26*braid + 0.13*straw*braid)
	s.Shade = clamp01(0.75*(1-braid) + 0.35*(1-straw))
	if s.heightOnly {
		return
	}
	id := hash3(p.strand(u), row, half, l.Seed+503)
	tone := straws * (2*unit01(id) - 1)
	sun := l.fbm(in, q, 0.12, 3, 504)
	col := s.Color.times((0.52 + 0.28*braid + 0.28*straw) * (1 + 0.16*tone + 0.12*sun))
	// Here and there a straw was cut green or has browned.
	col = col.toward(col.mul(RGB{0.80, 0.86, 0.62}), straws*step(0.80, 0.95, unit01(id>>7)))
	s.Color = col.toward(col.mul(RGB{0.62, 0.50, 0.36}), 0.55*held(step(0.72, 1, away), 0.14, rows))
	s.Rough += -0.10*straw + 0.06*tone
}

// drawWicker is a basket: round rods woven over one upright stake and under the next, every row the other way from the one below.
func drawWicker(s *Sample, in *Point, q [3]float64, l *Look) {
	if l.stalk(s, in, q) {
		return
	}
	p := l.laid(in, q, 1.9)
	p.f += 0.07 * noise(scaled(q, 0.4), l.Seed+521)
	row, y := p.row()
	over := 0.5 + 0.5*math.Cos(math.Pi*(p.u+float64(row&1)))
	// What the rods come to where the texels are too coarse for them: how high, how shaded and how brown, the last weighed by the light of the rods since the brown lies in their shade.
	high, dark, brown := 0.557, 0.372, 0.117
	if p.n > 0 && p.n < 6 {
		// On a rim or a handle the rods only wind round.
		over = 1
		high, dark, brown = 0.795, 0.156, 0.025
	}
	see := l.see(in, 0.5)
	round := math.Sqrt(max(0, 1-y*y))
	rod := round * (0.28 + 0.72*over)
	x := (p.u - math.Round(p.u)) / 0.19
	stake := 0.62 * math.Sqrt(max(0, 1-x*x))
	top := max(rod, stake)
	s.Height += l.Scale * see * 0.42 * top
	s.Shade = held(clamp01(0.95*(1-top)-0.05), dark, see)
	if s.heightOnly {
		return
	}
	id, t := hash3(row, 0, 0, l.Seed+522), y
	along := [3]float64{p.u * 0.22, float64(row) * 3.7, 0}
	if p.n > 0 {
		// Round a ring the rod's own changes have to meet where it closes.
		turn := 2 * math.Pi * p.u / p.n
		along = [3]float64{0.035 * p.n * math.Cos(turn), 0.035 * p.n * math.Sin(turn), float64(row) * 3.7}
	}
	if stake > rod {
		i := p.strand(math.Round(p.u))
		id, t = hash3(i, 1, 0, l.Seed+523), x
		along = [3]float64{float64(i) * 3.7, p.f * 0.2, 50}
	}
	tone := 2*unit01(id) - 1 + 0.9*noise(along, l.Seed+524)
	// The bark's fine lines run along each rod.
	fibre := l.see(in, 0.16) * noise([3]float64{t * 4, along[0] + along[2], along[1]}, l.Seed+525)
	col := s.Color.times((0.42 + 0.68*held(top, high, see)) * (1 + 0.17*see*tone + 0.14*fibre))
	s.Color = col.toward(col.mul(RGB{0.66, 0.50, 0.36}), 0.7*held(clamp01(1.3*(0.6-top)), brown, see))
	s.Rough += 0.10*(1-held(top, high, see)) + 0.05*fibre
}
