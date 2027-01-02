package cadlay

import (
	"errors"
	"fmt"
	"math"
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cad/cadcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/expr"
)

// MaxPieces is the most pieces one cover lays.
const MaxPieces = 4096

// Spec is what a cover lays, its lengths in the file's units. A length of 0, and a gap or jitter below 0, is left to the form.
type Spec struct {
	Form, Bond   string
	Long, High   float64
	Gap, Thick   float64
	Jitter       float64
	From, To     float64
	Up           vec
	Seed         int64
	Key          string
	Face, OnName string
}

// Piece is one piece of a cover. Within and Not are the solids it is cut to and by, for those that cross an edge or an opening of what they lie on, and Bevel the width of its edges once it is cut; the others have theirs.
type Piece struct {
	Mesh   *cadcore.PolyMesh
	Within *cadcore.PolyMesh
	Not    []*cadcore.PolyMesh
	Bevel  float64
}

// form is how a kind of piece looks: its height as a share of its length and the length as one of the surface, its gap, thickness and bevel as shares of its height, how much its pieces differ, and its bond.
type form struct {
	high, long, gap, thick, bevel, jitter float64
	bond                                  string
	// laps is whether each row lies on the one below it, and by how much of a row it does: nearly all of one leaves no joint open down to what they cover.
	laps float64
}

var forms = map[string]form{
	"brick":   {high: .32, long: .2, gap: .13, thick: .34, bevel: .09, jitter: .35, bond: "running"},
	"stone":   {high: .55, long: .3, gap: .1, thick: .34, bevel: .16, jitter: .8, bond: "random"},
	"shingle": {high: .9, long: .085, gap: .05, thick: .17, bevel: .05, jitter: .5, bond: "running", laps: .97},
	"scale":   {high: .8, long: .085, gap: .05, thick: .19, bevel: .06, jitter: .35, bond: "running", laps: .97},
	"plank":   {high: .16, long: .7, gap: .05, thick: .2, bevel: .05, jitter: .3, bond: "random"},
	"plate":   {high: .8, long: .25, gap: .025, thick: .05, bevel: .02, jitter: 0, bond: "running"},
	"rivet":   {high: 1, long: .02, gap: 3},
}

// layer lays one cover.
type layer struct {
	sp     Spec
	f      form
	charts []*Chart
	// long and high are a piece's size with its gap, lap how far a row runs on under the next and hang over the edge below.
	long, high, gap, thick, lap, hang float64
	regions                           map[[3]float64]*cadcore.PolyMesh
	out                               []Piece
	// starters are the pieces under the lowest row of a lapped cover, which come last.
	starters []Piece
	// steep is the slope of the lapped pieces of chart and row steepOf.
	steep   float64
	steepOf [2]int
}

// Lay covers solids as sp says.
func Lay(solids []Solid, sp Spec) ([]Piece, error) {
	l := &layer{sp: sp, f: forms[sp.Form], regions: map[[3]float64]*cadcore.PolyMesh{}, steepOf: [2]int{-1, -1}}
	ps := Patches(solids)
	ids := Pick(ps, sp.Face, sp.Form)
	if len(ids) == 0 {
		return nil, fmt.Errorf("no side of %q looks that way: give face, one of sides, top, bottom, front, back, left, right or all", sp.OnName)
	}
	if sp.Form == "rivet" {
		return l.rivets(ps, ids)
	}
	across, up, area := 0.0, 0.0, 0.0
	for _, i := range ids {
		if c, ok := newChart(ps, i, sp.Up); ok {
			l.charts = append(l.charts, c)
			w, h := c.wide, c.hi-c.lo
			area += w * h
			if c.closed {
				// Of what goes round, as much is seen at once as its front is wide, and a bit.
				if c.crossed {
					h *= 1.5 / math.Pi
				} else {
					w *= 1.5 / math.Pi
				}
			}
			across, up = max(across, w), max(up, h)
		}
	}
	if len(l.charts) == 0 {
		return nil, fmt.Errorf("the surface of %q is no wall, slope or round side a cover can follow; the cover of a *.sculpt.yaml lies on a body of any shape", sp.OnName)
	}
	if l.long, l.high = sp.Long, sp.High; l.long == 0 {
		if l.long = l.f.long * min(across, 2*up); l.high > 0 {
			l.long = l.high / l.f.high
		}
	}
	if l.high == 0 {
		l.high = l.long * l.f.high
	}
	least := min(l.long, l.high)
	if l.gap = sp.Gap; l.gap < 0 {
		l.gap = l.f.gap * least
	}
	if l.thick = sp.Thick; l.thick == 0 {
		l.thick = l.f.thick * least
	}
	if l.sp.Jitter < 0 {
		l.sp.Jitter = l.f.jitter
	}
	if l.sp.Bond == "" {
		l.sp.Bond = l.f.bond
	}
	if l.gap >= .8*least {
		return nil, fmt.Errorf("a gap of %.3g leaves nothing of pieces %.3g by %.3g", l.gap, l.long, l.high)
	}
	if n := area / (l.long * l.high); n > MaxPieces {
		return nil, fmt.Errorf("pieces of %.3g by %.3g would be about %.0f on %q, more than %d: give a larger size", l.long, l.high, n, sp.OnName, MaxPieces)
	}
	done := make([]bool, len(l.charts))
	for i, c := range l.charts {
		if done[i] {
			continue
		}
		// Walls whose rows climb the same way share their courses, so these run on round a corner.
		group := []*Chart{c}
		lo, hi := c.lo, c.hi
		for j := i + 1; j < len(l.charts) && c.m == nil; j++ {
			if o := l.charts[j]; o.m == nil && o.s.Dot(c.s) > 1-1e-9 {
				group, done[j] = append(group, o), true
				lo, hi = min(lo, o.lo), max(hi, o.hi)
			}
		}
		if err := l.courses(group, lo, hi); err != nil {
			return nil, err
		}
	}
	if len(l.out) == 0 {
		return nil, errors.New("no piece fits on the surface")
	}
	if l.out = append(l.out, l.starters...); len(l.out) > MaxPieces {
		return nil, tooMany()
	}
	return l.out, nil
}

// rnd is a number in [0, 1) that depends on the seed, the cover's name and the piece's chart, row and place, comp telling the draws of one piece apart.
func (l *layer) rnd(chart, row, j, comp int) float64 {
	return expr.Unit(l.sp.Key, l.sp.Seed, uint64(chart)<<44|uint64(row)<<28|uint64(j)<<10|uint64(comp))
}

// courses lays the rows of charts that share them, from lo to hi.
func (l *layer) courses(group []*Chart, lo, hi float64) error {
	lo, hi = lo+(hi-lo)*l.sp.From, lo+(hi-lo)*l.sp.To
	laps := l.f.laps > 0
	l.hang = 0
	if laps && l.sp.From == 0 && !group[0].crossed {
		l.hang = .15 * l.high
	}
	n := max(int(math.Round((hi-lo+l.hang)/l.high)), 1)
	pitch := (hi - lo + l.hang) / float64(n)
	edges := make([]float64, n+1)
	for r := range edges {
		edges[r] = lo - l.hang + pitch*float64(r)
		if l.sp.Form == "stone" && r > 0 && r < n {
			// Courses of stones are as high as the stones at hand.
			edges[r] += .28 * l.sp.Jitter * pitch * (2*l.rnd(group[0].id, r, 0, 9) - 1)
		}
	}
	for g, c := range group {
		var last []float64
		for r := range n {
			y0, y1 := edges[r], edges[r+1]
			if y1 <= c.lo || y0 >= c.hi {
				continue
			}
			rw := c.row(min(max((y0+y1)/2, c.lo), c.hi))
			var out [2]float64
			for e, t := range [2]turn{c.left, c.right} {
				// At a corner the rows of the two walls take turns to run through to the outside.
				mine := (r+g)%2 == 0
				if o := [2]int{c.leftO, c.rightO}[e]; !slices.ContainsFunc(group, func(o2 *Chart) bool { return o2.id == o }) {
					t = free
				} else {
					mine = (c.id < o) == (r%2 == 0)
				}
				switch {
				case t == outer && mine:
					out[e] = l.thick
				case t == outer:
					// The other wall's piece reaches as deep as it sinks in.
					out[e] = -l.sink(c)
				case t == inner && !mine:
					out[e] = -l.thick - l.gap/2
				}
			}
			last = l.joints(c, rw, r, last)
			if err := l.fill(c, rw, r, last, [2]float64{y0, y1}, out, hi); err != nil {
				return err
			}
			if laps && r == 0 {
				// The lowest row lies as steeply as the others, on a course that fills what would gape under it. Its joints are those of an odd row, between the ones above.
				if err := l.fill(c, rw, starter, l.joints(c, rw, starter, nil), [2]float64{y0, y1}, out, hi); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

// starter is the number of the course under the lowest row of a lapped cover.
const starter = MaxPieces | 1

func tooMany() error {
	return fmt.Errorf("the cover has more than %d pieces: give a larger size", MaxPieces)
}

// fill lays the pieces of row r, which meet at the joints at, from y[0] to y[1].
func (l *layer) fill(c *Chart, rw row, r int, at []float64, y, out [2]float64, top float64) error {
	for j := range len(at) - 1 {
		x0, x1 := at[j], at[j+1]
		if !rw.closed && j == 0 {
			x0 -= out[0]
		}
		if !rw.closed && j == len(at)-2 {
			x1 += out[1]
		}
		if x1-x0-l.gap < .12*l.long {
			continue
		}
		if err := l.piece(c, rw, r, j, [4]float64{x0, x1, y[0], y[1]}, out, top); err != nil {
			return err
		}
	}
	return nil
}

// joints is where the pieces of row r meet, its two ends included; last is where the ones below do.
func (l *layer) joints(c *Chart, rw row, r int, last []float64) []float64 {
	w, jt := rw.x1-rw.x0, l.sp.Jitter
	u := func(k, comp int) float64 { return l.rnd(c.id, r, k, comp) }
	if l.sp.Bond == "random" {
		x := rw.x0
		if rw.closed {
			x += l.long * u(0, 1)
		}
		at, end := []float64{x}, x+w
		for k := 0; ; k++ {
			step := l.long * (1 + .7*max(jt, .3)*(u(k, 2)-.5))
			if k == 0 && !rw.closed {
				step *= .4 + .6*u(k, 3)
			}
			next := x + step
			for _, o := range last {
				// A joint right over another would be a crack through both rows.
				if d := next - o; math.Abs(d) < .16*l.long {
					next = o + math.Copysign(.24*l.long, d)
				}
			}
			if next > end-.35*l.long {
				return append(at, end)
			}
			at, x = append(at, next), next
		}
	}
	n := max(int(math.Round(w/l.long)), 1)
	if rw.closed {
		n = max(n, 3)
	}
	step, off := w/float64(n), 0.0
	switch l.sp.Bond {
	case "running":
		off = .5 * float64(r%2)
	case "third":
		off = float64(r%3) / 3
	}
	stray := .03
	if l.f.laps > 0 {
		stray = .1
	}
	wobble := func(k int) float64 { return stray * jt * step * (2*u(k, 1) - 1) }
	var at []float64
	if rw.closed {
		for k := range n {
			at = append(at, rw.x0+step*(float64(k)+off)+wobble(k))
		}
		return append(at, at[0]+w)
	}
	at = append(at, rw.x0)
	for k := range n + 1 {
		if x := rw.x0 + step*(float64(k)+off); x > rw.x0+.01*step && x < rw.x1-.01*step {
			at = append(at, x+wobble(k))
		}
	}
	return append(at, rw.x1)
}

// sink is how deep the pieces reach into what they lie on.
func (l *layer) sink(c *Chart) float64 {
	if c.m != nil {
		return .5 * l.thick
	}
	return .3 * l.thick
}

// sag is how far the flat strips of two rows that lie on each other may stand off the surface towards each other, at most, where the pieces of row rw meet those below: from y0 to y1, for pieces up to w long and h high.
func (c *Chart) sag(rw row, y0, y1, w, h float64) float64 {
	if c.m == nil {
		return 0
	}
	const places, steps = 37, 4
	worst := 0.0
	for k := range places {
		y := y0 + (y1-y0)*float64(k%3)/2
		x := rw.x0 + (rw.x1-rw.x0)*(float64(k)+.5)/places
		if !rw.closed {
			x = min(max(x, rw.x0+w/2), max(rw.x1-w/2, rw.x0+w/2))
		}
		a, b := c.turns(rw, x, y, w, h)
		dx, dy := w/2, h/2
		if b > a {
			dy *= min(1, bendStep/b)
		} else if a > 0 {
			dx *= min(1, bendStep/a)
		}
		off := func(dx, dy float64) (most float64) {
			p, _ := rw.at(x-dx, y-dy)
			q, _ := rw.at(x+dx, y+dy)
			for i := 1; i < steps; i++ {
				t := float64(i) / steps
				o, n := rw.at(x+(2*t-1)*dx, y+(2*t-1)*dy)
				most = max(most, math.Abs(o.Sub(p.Lerp(q, t)).Dot(n)))
			}
			return most
		}
		worst = max(worst, off(dx, 0)+off(0, dy))
	}
	// Both rows stand off, and by a little more between the places read.
	return 2.5 * worst
}

// steepness is how much the lapped pieces of row r, which begins at y, rise off the surface per length up it: enough to lie clear of the row below, which may be flatter or steeper.
func (l *layer) steepness(c *Chart, rw row, r int, y, pitch float64) float64 {
	id := [2]int{c.id, r}
	if l.steepOf == id {
		return l.steep
	}
	// The longest pieces of a row are longer than asked for where few fit.
	s := (1.04*l.thick + c.sag(rw, y, y+pitch*l.f.laps, 1.3*l.long, pitch*(1+l.f.laps))) / pitch
	if below := [2]int{c.id, r - 1}; r > 0 && l.steepOf == below {
		s = max(s, (s+l.f.laps*l.steep)/(1+l.f.laps))
	}
	l.steepOf, l.steep = id, s
	return s
}

// piece makes the piece of row r that fills cell, x0, x1, y0 and y1, of a cover that ends at top.
func (l *layer) piece(c *Chart, rw row, r, j int, cell [4]float64, out [2]float64, top float64) error {
	u := func(comp int) float64 { return l.rnd(c.id, r, j, comp) }
	jt, g, t := l.sp.Jitter, l.gap/2, l.thick*(1-.3*l.sp.Jitter*u(20))
	x0, x1, y0, y1 := cell[0]+g, cell[1]-g, cell[2]+g, cell[3]-g
	sink := l.sink(c)
	low := func(vec2) float64 { return -sink }
	high := func(vec2) float64 { return t }
	yc := (y0 + y1) / 2
	if l.f.laps > 0 {
		// Every row lies parallel to the one below, just clear of it, and its upper end on the deck.
		pitch := cell[3] - cell[2]
		end := cell[2] + pitch*(1+l.f.laps)
		y0 = cell[2] + .14*jt*pitch*u(21)
		if r == starter {
			// A course lower, and set back from the edge of the row on it, which casts its shadow there.
			end -= pitch
			y0 = cell[2] + (.14*jt+.1)*pitch
		}
		y1 = min(end, top)
		yc = (y0 + y1) / 2
		slope := l.steepness(c, rw, r%starter, cell[2], pitch)
		rest := func(p vec2) float64 { return slope * (end - yc - p.Y) }
		high = func(p vec2) float64 { return rest(p) + t }
		if low = rest; r == starter {
			low = func(vec2) float64 { return -sink }
		}
	}
	xc := (x0 + x1) / 2
	pts := l.outline(r, x1-x0, y1-y0, u)
	if l.sp.Form == "stone" {
		// A stone's face is not quite level with the wall.
		tx, ty := .5*jt*(u(22)-.5)*t/(x1-x0), .5*jt*(u(23)-.5)*t/(y1-y0)
		high = func(p vec2) float64 { return t + tx*p.X + ty*p.Y }
	}
	if l.sp.Form != "plate" && l.sp.Form != "plank" {
		// The turn stays within the gap.
		a := 2 * (u(24) - .5) * min(.5*jt*l.gap/max(x1-x0, y1-y0), .05)
		for i, p := range pts {
			pts[i] = vec2{X: p.X*math.Cos(a) - p.Y*math.Sin(a), Y: p.X*math.Sin(a) + p.Y*math.Cos(a)}
		}
	}
	_, lift := rw.at(xc, yc)
	even := 0.0
	at := func(p vec2, h float64) vec {
		q, n := rw.at(xc+p.X, yc+p.Y)
		if even > 0 {
			n = n.Lerp(lift, even).Norm()
		}
		return q.Add(n.Scale(h))
	}
	bevel := l.f.bevel * min(x1-x0, y1-y0, l.high)
	if !c.bored {
		c.holes, c.bored = c.bore(8*l.thick), true
	}
	pc := Piece{Not: c.holes}
	if c.m == nil {
		where := make([]vec2, len(pts))
		for i, p := range pts {
			where[i] = vec2{X: xc + .999*p.X, Y: yc + .999*p.Y}
		}
		switch region := c.grown(out, l.hang); crosses(where, region) {
		case outside:
			return nil
		case cut:
			key := [3]float64{float64(c.id), out[0], out[1]}
			if l.regions[key] == nil {
				m, err := cadcore.Extrude2D(region[0], region[1:], 12*l.thick)
				if err != nil {
					return fmt.Errorf("the outline of %q cannot be cut along: %w", l.sp.OnName, err)
				}
				o := c.n.Scale(c.d)
				m.Transform(cadcore.Mat4{{c.a.X, c.n.X, -c.s.X, o.X}, {c.a.Y, c.n.Y, -c.s.Y, o.Y}, {c.a.Z, c.n.Z, -c.s.Z, o.Z}, {0, 0, 0, 1}})
				l.regions[key] = m
			}
			pc.Within, pc.Bevel, bevel = l.regions[key], bevel, 0
		}
	}
	across, along := c.turns(rw, xc, yc, x1-x0, y1-y0)
	pc.Mesh = prism(pts, low, high, bevel, across, along, at)
	// Over a hollow bend what stands off the surface along its normals runs together and may cross; along one direction it does not.
	for c.m != nil && even < 1 {
		if n, _ := pc.Mesh.SelfIntersections(); n == 0 {
			break
		}
		even += .5
		pc.Mesh = prism(pts, low, high, bevel, across, along, at)
	}
	if r == starter {
		l.starters = append(l.starters, pc)
		return nil
	}
	if l.out = append(l.out, pc); len(l.out) > MaxPieces {
		return tooMany()
	}
	return nil
}

// turns is how far a curved patch turns, in radians, over a piece w long and h high about x and y, along the row and up it.
func (c *Chart) turns(rw row, x, y, w, h float64) (along, up float64) {
	if c.m == nil {
		return 0, 0
	}
	between := func(dx, dy float64) float64 {
		_, a := rw.at(x-dx, y-dy)
		_, b := rw.at(x+dx, y+dy)
		return math.Atan2(a.Cross(b).Len(), a.Dot(b))
	}
	return between(w/2, 0), between(0, h/2)
}

type vec2 = cadcore.Vec2

// outline is a piece of row r, w by h, about its middle, counterclockwise from its lower left.
func (l *layer) outline(r int, w, h float64, u func(int) float64) []vec2 {
	a, b, jt := w/2, h/2, l.sp.Jitter
	least := min(w, h)
	corners := []vec2{{X: -a, Y: -b}, {X: a, Y: -b}, {X: a, Y: b}, {X: -a, Y: b}}
	if r == starter {
		return corners
	}
	switch l.sp.Form {
	case "brick":
		for i := range corners {
			in := .05 * jt * least
			corners[i].X -= math.Copysign(in*u(30+2*i), corners[i].X)
			corners[i].Y -= math.Copysign(in*u(31+2*i), corners[i].Y)
		}
	case "stone":
		var pts []vec2
		for i, c := range corners {
			cx, cy := least*(.05+.3*jt*u(30+2*i)), least*(.05+.3*jt*u(31+2*i))
			p, q := vec2{X: c.X, Y: c.Y - math.Copysign(cy, c.Y)}, vec2{X: c.X - math.Copysign(cx, c.X), Y: c.Y}
			if i%2 == 1 {
				p, q = q, p
			}
			pts = append(pts, p, q)
		}
		return pts
	case "shingle":
		k := .06 * w
		pts := []vec2{{X: -a, Y: -b + k*(1+2*jt*u(30))}, {X: -a + k, Y: -b + .5*k*jt*u(31)}, {X: a - k, Y: -b + .5*k*jt*u(32)}, {X: a, Y: -b + k*(1+2*jt*u(33))}}
		return append(pts, corners[2:]...)
	case "scale":
		// The round end is as deep as the row above leaves in sight.
		deep := min(.5*w, .5*h/(1+l.f.laps))
		const n = 8
		var pts []vec2
		for i := range n + 1 {
			th := math.Pi * float64(i) / n
			pts = append(pts, vec2{X: -a * math.Cos(th), Y: -b + deep*(1-math.Sin(th))})
		}
		return append(pts, corners[2:]...)
	}
	return corners
}
