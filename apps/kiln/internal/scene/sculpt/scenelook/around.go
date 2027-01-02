package scenelook

import "slices"

// Around is what a coat sees of the whole model from a point, as far as Reach metres: Open is the share of the sky that everything on the model leaves, the gaps between its parts too, and Curv how the surface curves over that distance, from -1 to 1.
type Around struct {
	Reach, Open, Curv float64
	// Groove is how close beside the point something stands over it, from 0 as far off as a groove is wide (GrooveReach) to 1 at the bottom of a seam.
	Groove float64
}

// looksAround reports whether where the coat settles depends on what lies round a point.
func (c *Coat) looksAround() bool {
	return c.kind.process != nil && c.From == "" || c.kind.on == "cavity" || c.kind.on == "edge" || c.kind.on == "up" && c.kind.cavity != 0
}

// Grows reports whether a coat of c's name and mask grows by water.
func Grows(c Coat) bool { return c.filled().kind.process != nil }

// LooksAround reports whether a coat of c's name and mask takes a Reach.
func LooksAround(c Coat) bool {
	c = c.filled()
	return c.looksAround()
}

// groove is how deep in a groove the point lies, as Around.Groove or as Point.Groove.
func (in *Point) groove() float64 {
	g := in.Groove
	for i := range in.Around {
		g = max(g, in.Around[i].Groove)
	}
	return g
}

// settles reports whether the coat gathers in the cavities as far as the model's own occlusion looks.
func (c *Coat) settles() bool { return c.kind.process == nil && c.kind.on == "cavity" && c.Reach == 0 }

// Settles reports whether a coat of the look gathers in the cavities without a reach of its own.
func (l *Look) Settles() bool {
	return slices.ContainsFunc(l.Coats, func(c Coat) bool { return c.settles() })
}

// Settle gives reach to the coats for which Settles holds.
func (l *Look) Settle(reach float64) {
	for i := range l.Coats {
		if c := &l.Coats[i]; c.settles() {
			c.Reach, l.settled = reach, true
		}
	}
}

// Reaches are the distances the look's coats see the model from, 0 for that of the sculpt's own occlusion. That one stays among them when Settle shortened a coat's, since the occlusion map is as dark as it finds the gaps.
func (l *Look) Reaches() []float64 {
	var out []float64
	if l.settled {
		out = append(out, 0)
	}
	for i := range l.Coats {
		if c := &l.Coats[i]; c.looksAround() && !slices.Contains(out, c.Reach) {
			out = append(out, c.Reach)
		}
	}
	return out
}

// around is what the coat sees of the model from in, or what the surface alone says where nobody looked.
func (c *Coat) around(in *Point) (open, curv float64, seen bool) {
	for i := range in.Around {
		if a := &in.Around[i]; a.Reach == c.Reach {
			if c.Reach == 0 {
				return a.Open, in.Curv, true
			}
			return a.Open, a.Curv, true
		}
	}
	return in.Open, in.Curv, false
}
