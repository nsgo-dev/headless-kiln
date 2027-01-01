package upholstery

import (
	"math"

	. "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/meshgen/propkit"
)

// cell is the side in metres of the squares relief keeps one height for.
const cell = 0.012

// relief is how far solids reach along one axis over the plane of the other two.
type relief struct {
	axis int
	high map[[2]int]float64
}

func (r *relief) at(p Vec) [2]int {
	return [2]int{int(math.Floor(p[(r.axis+1)%3] / cell)), int(math.Floor(p[(r.axis+2)%3] / cell))}
}

// add raises the relief by what solids reach.
func (r *relief) add(solids ...*Shell) {
	for _, s := range solids {
		for _, t := range s.T {
			a, b, c := s.P[t[0]], s.P[t[1]], s.P[t[2]]
			n := int(math.Ceil(max(Len(Sub(b, a)), Len(Sub(c, a)), Len(Sub(c, b))) / (cell * 0.7)))
			for i := range n + 1 {
				for j := range n + 1 - i {
					p := Add(a, Add(Scale(Sub(b, a), float64(i)/float64(n)), Scale(Sub(c, a), float64(j)/float64(n))))
					k := r.at(p)
					if h, ok := r.high[k]; !ok || p[r.axis] > h {
						r.high[k] = p[r.axis]
					}
				}
			}
		}
	}
}

// clear is how far s must move along the axis to lie on the solids, 0 where it lies over none of them.
func (r *relief) clear(s *Shell) float64 {
	d := math.Inf(-1)
	for _, p := range s.P {
		if h, ok := r.high[r.at(p)]; ok {
			d = max(d, h-p[r.axis])
		}
	}
	if math.IsInf(d, -1) {
		return 0
	}
	return d
}

// Nook is a seat in front of a back, in which pillows come to rest one in front of the other.
type Nook struct {
	seat, back relief
	// wide is half the room between the arms.
	wide float64
}

// NewNook makes a nook between arms width apart from the solids one sits on and those one leans on.
func NewNook(width float64, seats, backs []*Shell) *Nook {
	n := &Nook{seat: relief{1, map[[2]int]float64{}}, back: relief{2, map[[2]int]float64{}}, wide: width / 2}
	n.seat.add(seats...)
	n.back.add(backs...)
	return n
}

// give is how far soft things press into each other.
const give = 0.003

// Rest leans a pillow back by lean and turns it by yaw and roll, in radians, and moves it at x until it stands on the seat and touches what is behind it.
func (n *Nook) Rest(s *Shell, x, lean, yaw, roll float64) *Shell {
	s.RotZ(roll).RotX(-lean).RotY(yaw)
	side := 0.0
	for _, p := range s.P {
		side = max(side, math.Abs(p[0]+x)-n.wide)
	}
	s.Move(x-math.Copysign(side, x), 0.35, 0)
	low := 0.0
	for _, p := range s.P {
		low = min(low, p[1])
	}
	s.Move(0, -low, 0)
	// What the pillow leans on depends on its height, and the seat's height on where it stands.
	for range 3 {
		s.Move(0, 0, n.back.clear(s)-give)
		s.Move(0, n.seat.clear(s)-give, 0)
	}
	s.Move(0, 0, max(0, n.back.clear(s)-give))
	n.back.add(s)
	return s
}
