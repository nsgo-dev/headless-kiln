// Package scenemotif holds the geometry a sculpt's ornament is made of: the motifs a band or a hem repeats, each a tile of strokes and filled shapes with a signed distance, the pattern that runs whole tiles along a course, and the lobes that divide a round body into panels.
package scenemotif

import "math"

// Names are the motifs an ornament can run, in the order the spec lists them.
var Names = []string{"fret", "wave", "scroll", "cloud", "beads", "petals", "leaves", "zigzag"}

type point = [2]float64

// form is one shape of a tile: a line through points (half its thickness in half), a disc of radius half about the one point, or with fill the area the points bound.
type form struct {
	p    []point
	half float64
	fill bool
}

// tile is a motif's unit, width wide and 1 high with y up, and its usual stroke. Its lines run on into the tiles beside it.
type tile struct {
	width, stroke float64
	forms         []form
}

// tileOf is the tile of the motif name, or nil.
func tileOf(name string) *tile {
	switch name {
	case "fret":
		return fret()
	case "wave":
		return wave()
	case "scroll":
		return scroll()
	case "cloud":
		return cloud()
	case "beads":
		return &tile{.86, .12, []form{{p: []point{{.43, .5}}, half: .36}}}
	case "petals":
		return petals()
	case "leaves":
		return leaves()
	case "zigzag":
		const s = .16
		return &tile{1, s, []form{{p: []point{{-.5, .1}, {0, .9}, {.5, .1}, {1, .9}, {1.5, .1}}, half: s / 2}, disc(.5, .72, .11), disc(0, .28, .11), disc(1, .28, .11)}}
	}
	return nil
}

func disc(x, y, r float64) form { return form{p: []point{{x, y}}, half: r} }

// spiral is n steps of a curve round (cx, cy) from angle a0 to a1 while its radius goes from r0 to r1.
func spiral(cx, cy, r0, r1, a0, a1 float64, n int) []point {
	out := make([]point, n+1)
	for k := range out {
		t := float64(k) / float64(n)
		r, a := r0+(r1-r0)*t, a0+(a1-a0)*t
		out[k] = point{cx + r*math.Cos(a), cy + r*math.Sin(a)}
	}
	return out
}

// fret is the running key of lattice windows and Greek vases: one line that winds into each square from a base line, as wide as the gaps between its turns.
func fret() *tile {
	const s = 1. / 7
	at := func(x, y float64) point { return point{s * (x + .5), s * (y + .5)} }
	return &tile{8 * s, s, []form{
		{p: []point{at(0, 0), at(0, 6), at(6, 6), at(6, 2), at(2, 2), at(2, 4), at(4, 4)}, half: s / 2},
		{p: []point{at(0, 0), at(8, 0)}, half: s / 2},
	}}
}

// wave is a row of breakers, each rising from the sea and curling over.
func wave() *tile {
	const s, width, cx, cy, r = .13, 1.15, .62, .55, .385
	const from = .93 * math.Pi
	var line []point
	x, y := cx+r*math.Cos(from), cy+r*math.Sin(from)
	for k := range 10 {
		t := float64(k) / 10
		line = append(line, point{-.02 + (x+.02)*t, .065 + (y-.065)*math.Pow(t, 2.2)})
	}
	line = append(line, spiral(cx, cy, r, .07, from, from-2.9*math.Pi, 36)...)
	return &tile{width, s, []form{{p: line, half: s / 2}, {p: []point{{-.02, .065}, {width + .02, .065}}, half: s / 2}}}
}

// scroll is a winding vine: where it rises out of a bend or sinks from one, a tendril leaves it and curls up inside the bend, with a leaf on the other side.
func scroll() *tile {
	const s, width, turns = .1, 2.2, 2.4
	stem := func(t float64) point { return point{width * t, .5 + .42*math.Sin(2*math.Pi*t)} }
	var vine []point
	for k := -4; k <= 52; k++ {
		vine = append(vine, stem(float64(k)/48))
	}
	// The tendril starts where the vine passes nearest the middle of its curl, and so along the vine.
	mid := point{.75*width + .1, .58}
	var from point
	r := math.Inf(1)
	for k := range 401 {
		q := stem(.75 + .35*float64(k)/400)
		if d := math.Hypot(q[0]-mid[0], q[1]-mid[1]); d < r {
			from, r = q, d
		}
	}
	a := math.Atan2(from[1]-mid[1], from[0]-mid[0])
	var curl []point
	for k := range 41 {
		t := float64(k) / 40
		at, far := a+turns*math.Pi*t, r+(.055-r)*math.Pow(t, 1.25)
		curl = append(curl, point{mid[0] + far*math.Cos(at), mid[1] + far*math.Sin(at)})
	}
	foot := stem(.53)
	blade := leaf(foot, point{foot[0] + .42*math.Cos(1.15), foot[1] + .42*math.Sin(1.15)}, .1)
	// The bend above is the one below turned over.
	over := func(p []point) []point {
		out := make([]point, len(p))
		for k, q := range p {
			out[k] = point{q[0] - width/2, 1 - q[1]}
		}
		return out
	}
	return &tile{width, s, []form{{p: vine, half: s / 2}, {p: curl, half: s / 2}, {p: over(curl), half: s / 2}, {p: blade, fill: true}, {p: over(blade), fill: true}}}
}

// cloud is the head of a ruyi: a round crown over two curls, with a pearl between one head and the next.
func cloud() *tile {
	const s, width, mid = .1, 1.62, .81
	out := &tile{width, s, []form{{p: spiral(mid, .64, .262, .262, 1.05*math.Pi, -.05*math.Pi, 16), half: s / 2}, disc(0, .72, .1), disc(width, .72, .1), disc(mid, .3, .085)}}
	left := spiral(mid-.4, .35, .278, .06, math.Pi/3, math.Pi/3+2.44*math.Pi, 32)
	right := make([]point, len(left))
	for k, q := range left {
		right[k] = point{width - q[0], q[1]}
	}
	out.forms = append(out.forms, form{p: left, half: s / 2}, form{p: right, half: s / 2})
	return out
}

// petals is a ring of upright lotus petals, each with a heart, and the tips of those behind between them.
func petals() *tile {
	const s, width = .085, .78
	petal := func(w, h, y float64) []point {
		const n = 14
		var out []point
		for k := range n + 1 {
			t := float64(k) / n
			x := w / 2 * math.Pow(math.Cos(t*math.Pi/2), .75) * (1 + .22*math.Sin(math.Pi*t))
			if k == n {
				x = 0
			}
			out = append(out, point{width/2 + x, y + h*t})
		}
		for k := n - 1; k >= 0; k-- {
			out = append(out, point{width - out[k][0], out[k][1]})
		}
		return out
	}
	// tip is what shows of the petal behind, between the tips of two.
	front := petal(width*.8, .94, .03)
	tip := func(x float64) []point {
		out := []point{{x, .5}}
		for _, q := range front {
			if math.Abs(q[0]-width/2) < .125 && q[1] > .5 {
				out = append(out, point{x + q[0] - width/2, q[1]})
			}
		}
		return out
	}
	return &tile{width, s, []form{{p: front, half: s / 2}, {p: petal(width*.34, .5, .17), fill: true}, {p: tip(0), fill: true}, {p: tip(width), fill: true}}}
}

// leaf is a pointed blade from a to b, w wide either side of the line between.
func leaf(a, b point, w float64) []point {
	const n = 10
	dx, dy := b[0]-a[0], b[1]-a[1]
	l := math.Hypot(dx, dy)
	nx, ny := -dy/l, dx/l
	var one, two []point
	for k := range n + 1 {
		t := float64(k) / n
		f := 0.0
		if k > 0 && k < n {
			f = w * math.Sin(math.Pi*math.Pow(t, .8)) * (1 - .25*t)
		}
		one = append(one, point{a[0] + dx*t + nx*f, a[1] + dy*t + ny*f})
		if k > 0 && k < n {
			two = append(two, point{a[0] + dx*t - nx*f, a[1] + dy*t - ny*f})
		}
	}
	for k := len(two) - 1; k >= 0; k-- {
		one = append(one, two[k])
	}
	return one
}

// leaves is a stem with a pair of leaves to each tile.
func leaves() *tile {
	const s, width = .085, .8
	return &tile{width, s, []form{{p: []point{{-.02, .5}, {width + .02, .5}}, half: .4 * s}, {p: leaf(point{.08, .53}, point{.66, .96}, .15), fill: true}, {p: leaf(point{.08, .47}, point{.66, .04}, .15), fill: true}}}
}

// dist is the signed distance from (x, y) to the form.
func (f *form) dist(x, y float64) float64 {
	if len(f.p) == 1 {
		return math.Hypot(x-f.p[0][0], y-f.p[0][1]) - f.half
	}
	best := math.Inf(1)
	in := false
	from := 1
	if f.fill {
		from = 0
	}
	for k := from; k < len(f.p); k++ {
		a, b := f.p[(k+len(f.p)-1)%len(f.p)], f.p[k]
		dx, dy := b[0]-a[0], b[1]-a[1]
		t := 0.0
		if l := dx*dx + dy*dy; l > 0 {
			t = min(max(((x-a[0])*dx+(y-a[1])*dy)/l, 0), 1)
		}
		ex, ey := x-a[0]-t*dx, y-a[1]-t*dy
		best = min(best, ex*ex+ey*ey)
		if f.fill && (a[1] > y) != (b[1] > y) && x < a[0]+dx*(y-a[1])/dy {
			in = !in
		}
	}
	best = math.Sqrt(best)
	switch {
	case !f.fill:
		return best - f.half
	case in:
		return -best
	}
	return best
}
