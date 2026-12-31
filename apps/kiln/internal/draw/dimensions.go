package draw

import (
	"cmp"
	"fmt"
	"math"
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cad/cadcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/features"
)

const (
	maxPerSide = 7 // most dimension lines stacked on a side of a view
	maxRadii   = 4 // most radius callouts per view
)

// round is a boss, or a hole with the counterbores and the countersink that share its axis, to be called out as one.
type round struct {
	parts []features.Cylinder
	r     float64 // the widest circle, which the leader touches
	text  string
}

func vec(v features.Vec) cadcore.Vec3 { return cadcore.Vec3{X: v[0], Y: v[1], Z: v[2]} }

// partRounds joins the bores of a part that follow each other along one axis: the narrowest is the hole, the wider ones are its counterbores. A broken edge may lie between two.
func partRounds(p features.Part, f func(float64) string) []round {
	size := p.PrincipalDimensions[0]
	var out []round
	used := make([]bool, len(p.Cylinders))
	joins := func(a, b features.Cylinder) bool {
		axis := vec(a.Axis)
		d := vec(b.Center).Sub(vec(a.Center))
		along := d.Dot(axis)
		return b.Kind == features.Bore && math.Abs(vec(b.Axis).Dot(axis)) > 0.9999 && d.Sub(axis.Scale(along)).Len() < 1e-3*size && math.Abs(along) <= (a.Depth+b.Depth)/2+max(1e-3*size, 0.15*max(a.Radius, b.Radius))
	}
	for i, c := range p.Cylinders {
		if used[i] {
			continue
		}
		used[i] = true
		rd := round{parts: []features.Cylinder{c}, r: c.Radius}
		if c.Kind != features.Bore {
			rd.text = "Ø" + f(c.Diameter)
			out = append(out, rd)
			continue
		}
		for k := 0; k < len(rd.parts); k++ {
			for j, d := range p.Cylinders {
				if !used[j] && joins(rd.parts[k], d) {
					used[j] = true
					rd.parts = append(rd.parts, d)
				}
			}
		}
		slices.SortStableFunc(rd.parts, func(a, b features.Cylinder) int { return cmp.Compare(a.Radius, b.Radius) })
		hole := rd.parts[0]
		rd.text = "Ø" + f(hole.Diameter)
		if hole.Through != nil && *hole.Through {
			rd.text += " THRU"
		} else {
			rd.text += " DEEP " + f(hole.Depth)
		}
		var wider []string
		for _, b := range rd.parts {
			rd.r = max(rd.r, b.Radius)
			if b.Radius > hole.Radius*1.001 {
				wider = append(wider, fmt.Sprintf(", CBORE Ø%s DEEP %s", f(b.Diameter), f(b.Depth)))
			}
			if s := b.Countersink; s != nil {
				rd.r = max(rd.r, s.Diameter/2)
				wider = append(wider, fmt.Sprintf(", CSK Ø%s X %s°", f(s.Diameter), n(s.Angle)))
			}
		}
		for i, s := range wider {
			switch {
			case slices.Contains(wider[:i], s):
			case slices.Contains(wider[i+1:], s):
				rd.text += s + " BOTH ENDS"
			default:
				rd.text += s
			}
		}
		out = append(out, rd)
	}
	return out
}

// addRounds adds callouts for the holes and bosses seen end-on, with their locations from the view's bottom-left corner and their pitches on sides hs and vs, and centre lines for those seen side-on.
func (o *ortho) addRounds(rounds []round, f func(float64) string, hs, vs side) {
	var groups []callout
	var all [][2]float64
	for _, rd := range rounds {
		first := rd.parts[0]
		along := math.Abs(vec(first.Axis).Dot(o.b.toward))
		if along < 1e-4 {
			o.axes = append(o.axes, rd.parts...)
		}
		if along < 0.9999 {
			continue
		}
		center := o.b.project(vec(first.Center))
		i := slices.IndexFunc(groups, func(g callout) bool { return g.text == rd.text })
		if i < 0 {
			groups = append(groups, callout{r: rd.r, text: rd.text})
			i = len(groups) - 1
		}
		if !slices.ContainsFunc(groups[i].centers, func(p [2]float64) bool { return near2(p, center) }) {
			groups[i].centers = append(groups[i].centers, center)
		}
		if !slices.ContainsFunc(all, func(p [2]float64) bool { return near2(p, center) }) {
			all = append(all, center)
		}
	}
	// Coordinates still to be located from the edge, and the pitches that locate the rest.
	var at [2][]float64
	var pitches [2][]dim
	pitched := [2]map[float64]bool{{}, {}}
	for _, g := range groups {
		text := g.text
		if c := len(g.centers); c > 1 {
			text = fmt.Sprintf("%dX %s", c, text)
		}
		if r, center, ok := boltCircle(g.centers, all); ok {
			g.text = text + " EQ SP ON Ø" + f(2*r) + " BC"
			o.circle = append(o.circle, g)
			for k := range 2 {
				at[k] = appendDistinct(at[k], center[k])
			}
			continue
		}
		g.text = text
		o.circle = append(o.circle, g)
		for k := range 2 {
			var s []float64
			for _, p := range g.centers {
				s = appendDistinct(s, p[k])
			}
			slices.Sort(s)
			step, even := pitch(s)
			for i, v := range s {
				if i > 0 && even {
					pitched[k][v] = true
				} else {
					at[k] = appendDistinct(at[k], v)
				}
			}
			if !even {
				continue
			}
			d := dim{a: s[0], b: s[len(s)-1], text: f(step)}
			if len(s) > 2 {
				d.text = fmt.Sprintf("%dX %s (%s)", len(s)-1, f(step), f(d.b-d.a))
			}
			pitches[k] = append(pitches[k], d)
		}
	}
	for k, sd := range []side{hs, vs} {
		s := at[k]
		slices.Sort(s)
		for _, d := range pitches[k] {
			o.addDim(sd, k, d)
		}
		mid := (o.min[k] + o.max[k]) / 2
		centred := len(s) == 1 && len(pitches[k]) == 0 && math.Abs(s[0]-mid) <= 1e-3*(o.max[k]-o.min[k])
		if centred {
			continue
		}
		added := 0
		for _, v := range s {
			// A pitch of another group already says where this one is.
			if pitched[k][v] || added == maxLocations {
				continue
			}
			if o.addDim(sd, k, dim{a: o.min[k], b: v, text: f(v - o.min[k])}) {
				added++
			}
		}
	}
}

// pitch returns the equal distance between the sorted values s, two or more.
func pitch(s []float64) (float64, bool) {
	if len(s) < 2 {
		return 0, false
	}
	span := s[len(s)-1] - s[0]
	step := span / float64(len(s)-1)
	for i := 1; i < len(s); i++ {
		if math.Abs(s[i]-s[i-1]-step) > 1e-3*span {
			return 0, false
		}
	}
	return step, true
}

// boltCircle reports whether three or more centres lie evenly on a circle about another hole or boss, or five or more about nothing, and that circle. Three or four alone are as well described by their pitches.
func boltCircle(centers, all [][2]float64) (r float64, mid [2]float64, ok bool) {
	c := len(centers)
	if c < 3 {
		return 0, mid, false
	}
	for _, p := range centers {
		mid[0] += p[0] / float64(c)
		mid[1] += p[1] / float64(c)
	}
	angles := make([]float64, c)
	for i, p := range centers {
		d := math.Hypot(p[0]-mid[0], p[1]-mid[1])
		if i == 0 {
			r = d
		}
		if d == 0 || math.Abs(d-r) > 1e-3*r {
			return 0, mid, false
		}
		angles[i] = math.Atan2(p[1]-mid[1], p[0]-mid[0])
	}
	slices.Sort(angles)
	for i := range angles {
		next := angles[(i+1)%c]
		if i == c-1 {
			next += 2 * math.Pi
		}
		if math.Abs(next-angles[i]-2*math.Pi/float64(c)) > 2e-3 {
			return 0, mid, false
		}
	}
	about := slices.ContainsFunc(all, func(p [2]float64) bool { return math.Hypot(p[0]-mid[0], p[1]-mid[1]) < 1e-3*r })
	return r, mid, about || c >= 5
}

// addDim stacks a dimension along axis k (0 horizontal, 1 vertical) of the view on side s, unless it has no length, the side is full or one of the same span is there.
func (o *ortho) addDim(s side, k int, d dim) bool {
	size := o.max[k] - o.min[k]
	if d.b-d.a <= 1e-6*size || len(o.dims[s]) >= maxPerSide {
		return false
	}
	if slices.ContainsFunc(o.dims[s], func(x dim) bool {
		return math.Abs(x.a-d.a) < 1e-4*size && math.Abs(x.b-d.b) < 1e-4*size
	}) {
		return false
	}
	// Extension lines start at the edge of the view the side is on.
	ref := o.min[1-k]
	if s == sideTop || s == sideRight {
		ref = o.max[1-k]
	}
	d.ea[k], d.eb[k] = d.a, d.b
	d.ea[1-k], d.eb[1-k] = ref, ref
	o.dims[s] = append(o.dims[s], d)
	return true
}

// addSteps dimensions the flat faces across axis k of the view that lie between its edges, the steps, ledges and walls of the parts, from the edge the others are measured from. The largest faces come first when there are too many, and the floor of a hole, whose callout gives its depth, is left out.
func (o *ortho) addSteps(parts []features.Part, k int, s side, f func(float64) string) {
	dir := o.b.right
	if k == 1 {
		dir = o.b.up
	}
	size := o.max[k] - o.min[k]
	type step struct{ at, area float64 }
	var steps []step
	for _, p := range parts {
		for _, pl := range p.Planes {
			c := vec(pl.Normal).Dot(dir)
			if math.Abs(c) < 0.99999 {
				continue
			}
			at := pl.Offset * c
			if at-o.min[k] < 2e-3*size || o.max[k]-at < 2e-3*size {
				continue
			}
			floor := slices.ContainsFunc(p.Cylinders, func(b features.Cylinder) bool {
				if b.Kind != features.Bore || math.Abs(vec(b.Axis).Dot(dir)) < 0.9999 || pl.Area > math.Pi*b.Radius*b.Radius*1.01 {
					return false
				}
				return math.Abs(math.Abs(at-vec(b.Center).Dot(dir))-b.Depth/2) < 1e-3*size
			})
			if floor {
				continue
			}
			if i := slices.IndexFunc(steps, func(x step) bool { return math.Abs(x.at-at) < 1e-3*size }); i >= 0 {
				steps[i].area += pl.Area
			} else {
				steps = append(steps, step{at, pl.Area})
			}
		}
	}
	slices.SortStableFunc(steps, func(a, b step) int { return cmp.Or(cmp.Compare(b.area, a.area), cmp.Compare(a.at, b.at)) })
	for _, st := range steps {
		o.addDim(s, k, dim{a: o.min[k], b: st.at, text: f(st.at - o.min[k])})
	}
}

// addArcs calls out the radii of the rounded corners and fillets seen end-on, the ones there are most of first.
func (o *ortho) addArcs(arcs []features.Arc, f func(float64) string) {
	var groups []callout
	for _, a := range arcs {
		if math.Abs(vec(a.Axis).Dot(o.b.toward)) < 0.9999 {
			continue
		}
		text := "R" + f(a.Radius)
		p := o.b.project(vec(a.Middle))
		i := slices.IndexFunc(groups, func(g callout) bool { return g.text == text })
		if i < 0 {
			groups = append(groups, callout{text: text, arc: true})
			i = len(groups) - 1
		}
		if !slices.ContainsFunc(groups[i].centers, func(q [2]float64) bool { return near2(p, q) }) {
			groups[i].centers = append(groups[i].centers, p)
		}
	}
	slices.SortStableFunc(groups, func(a, b callout) int { return cmp.Compare(len(b.centers), len(a.centers)) })
	for _, g := range groups[:min(len(groups), maxRadii)] {
		if c := len(g.centers); c > 1 {
			g.text = fmt.Sprintf("%dX %s", c, g.text)
		}
		o.circle = append(o.circle, g)
	}
}
