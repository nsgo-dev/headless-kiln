package scenemotif

import "math"

// Pattern runs a motif along a course: whole tiles between two lines, each tile stretched a little so that they come out even.
type Pattern struct {
	// Count is how many tiles the course holds, and Stroke the thickness of their lines in metres.
	Count  int
	Stroke float64
	// height is how high the course is, inner the part the tiles fill, and pitch the length of a tile.
	height, inner, pitch float64
	lines                bool
	forms                []boxed
}

// boxed is a form in metres, in every tile that reaches into the one the pattern is read in, with the box its points fill.
type boxed struct {
	form
	lo, hi point
}

// Fit is how many tiles of the motif, in multiples of each (at least 1), run best along a course total long and height high: count when that is not 0, which fitting then leaves alone.
func Fit(name string, total, height float64, count, each int, lines bool) int {
	if count > 0 {
		return count
	}
	t := tileOf(name)
	n := total / (t.width * inner(t, height, lines)) / float64(max(each, 1))
	return max(1, int(math.Round(n))) * max(each, 1)
}

// inner is the height the tiles of t fill in a course of the given height: with lines, two lines as thick as the motif's and a gap of one stroke either side of them go off it, and without them a little air.
func inner(t *tile, height float64, lines bool) float64 {
	if lines {
		return height / (1 + 5*t.stroke)
	}
	return height / (1 + t.stroke)
}

// New runs count tiles of the motif name along a course total long and height high.
func New(name string, total, height float64, count int, lines bool) *Pattern {
	t := tileOf(name)
	h := inner(t, height, lines)
	p := &Pattern{Count: count, Stroke: t.stroke * h, height: height, inner: h, pitch: total / float64(count), lines: lines}
	// Only the places are stretched along the course; a line keeps its thickness, and a disc its round where it fits.
	stretch := p.pitch / (t.width * h)
	for _, f := range t.forms {
		half := f.half * h
		if len(f.p) == 1 {
			half *= min(1, stretch)
		}
		for _, off := range []float64{-1, 0, 1} {
			b := boxed{form: form{p: make([]point, len(f.p)), half: half, fill: f.fill}, lo: point{math.Inf(1), math.Inf(1)}, hi: point{math.Inf(-1), math.Inf(-1)}}
			for k, q := range f.p {
				b.p[k] = point{q[0]*h*stretch + off*p.pitch, (q[1] - .5) * h}
				for a := range 2 {
					b.lo[a], b.hi[a] = min(b.lo[a], b.p[k][a]), max(b.hi[a], b.p[k][a])
				}
			}
			// A tile is as likely to be read at its edge as in its middle, where what a neighbour holds past the edge still has to come out right.
			if b.hi[0]+half < -p.pitch/2 || b.lo[0]-half > 1.5*p.pitch {
				continue
			}
			p.forms = append(p.forms, b)
		}
	}
	return p
}

// Dist is the signed distance in metres from the place u along the course and v up from its middle to the pattern, negative inside a stroke, and never more than the height of the course.
func (p *Pattern) Dist(u, v float64) float64 {
	d := p.height
	if p.lines {
		// The line's middle lies a stroke and a half outside the tiles, half a stroke in from the edge of the course.
		d = min(d, math.Abs(math.Abs(v)-p.inner/2-1.5*p.Stroke)-p.Stroke/2)
	}
	if over := math.Abs(v) - p.inner/2; over >= d {
		return d
	}
	u -= p.pitch * math.Floor(u/p.pitch)
	for k := range p.forms {
		f := &p.forms[k]
		ox, oy := max(f.lo[0]-u, u-f.hi[0], 0), max(f.lo[1]-v, v-f.hi[1], 0)
		if r := d + f.half; ox*ox+oy*oy >= r*r && r > 0 {
			continue
		}
		d = min(d, f.dist(u, v))
	}
	return d
}

// Reach is the most Dist comes to.
func (p *Pattern) Reach() float64 { return p.height }

// Turn is how many motifs u lies along the course.
func (p *Pattern) Turn(u float64) float64 { return u / p.pitch }
