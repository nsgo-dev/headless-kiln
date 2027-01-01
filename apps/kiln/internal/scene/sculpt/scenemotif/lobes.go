package scenemotif

import "math"

// Lobes divide a round body into Count equal panels about its axis, which meet in grooves Depth deep at the body's widest: a pumpkin, a paper lantern, a melon jar. A negative Depth hollows the panels instead and leaves ridges between them, as the flutes of a column.
type Lobes struct {
	Count int
	Depth float64
	// Sharp is how sharp the grooves are, from 0, a soft swell, to 1, panels as round as sails that meet in a crease, and Phase turns them by a fraction of a panel: 0 puts a panel's middle at +Z and .5 a groove.
	Sharp, Phase float64
	// Narrow is the smallest half-width the body has across its axis where it is widest.
	Narrow float64
	// inv keeps the distance from changing faster than the distance walked.
	inv float64
}

// Set finishes l once Narrow is known.
func (l *Lobes) Set() {
	turning, rising := l.slopes()
	l.inv = 1 / math.Hypot(1+rising, turning)
}

// slopes bound how fast the depth changes per metre round the body and away from its axis.
func (l *Lobes) slopes() (turning, rising float64) {
	steepest := math.Pi/2*(1-l.Sharp) + 2*l.Sharp
	rising = math.Abs(l.Depth) / l.Narrow
	return rising * steepest * float64(l.Count) / math.Pi, rising
}

// Slope bounds how fast the depth changes per metre.
func (l *Lobes) Slope() float64 {
	turning, rising := l.slopes()
	return turning + rising
}

// Inv is what the body's distance is scaled by.
func (l *Lobes) Inv() float64 { return l.inv }

// Turn is the place at angle a about the axis, from +Z towards +X, counted in panels: a whole number is the middle of a panel and half of one a groove.
func (l *Lobes) Turn(a float64) float64 { return a*float64(l.Count)/(2*math.Pi) - l.Phase }

// Angle is the angle about the axis at turn t.
func (l *Lobes) Angle(t float64) float64 { return (t + l.Phase) * 2 * math.Pi / float64(l.Count) }

// Across is how far turn t lies from the middle of its panel, 0, towards the groove, 1.
func Across(t float64) float64 { return 2 * math.Abs(t-math.Round(t)) }

// At is how deep the surface lies under the plain body at angle a, where the body is wide times as wide as at its widest.
func (l *Lobes) At(a, wide float64) float64 {
	u := Across(l.Turn(a))
	g := (1-l.Sharp)*(1-math.Cos(math.Pi*u))/2 + l.Sharp*u*u
	if l.Depth < 0 {
		g = g - 1
	}
	return l.Depth * g * min(wide, 1)
}

// Reach is the deepest the surface lies under the plain body.
func (l *Lobes) Reach() float64 { return math.Abs(l.Depth) }

// Interval bounds the depth within r of a place where it is at.
func (l *Lobes) Interval(at, r float64) (lo, hi float64) {
	s := l.Slope() * r
	return max(0, at-s), min(l.Reach(), at+s)
}
