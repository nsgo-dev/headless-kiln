// Package cadflute works flutes into a solid: a row of channels with sharp ridges between them, as on a fluted breastplate, a column or a scallop shell.
package cadflute

import (
	"errors"
	"math"
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cad/cadcore"
)

// Options says how the flutes lie.
type Options struct {
	Count int
	// Depth is how deep a channel is, or under 0 how high the bead that stands in its place.
	Depth float64
	// Axis is the line they stand round, 0 to 2 for x, y and z, through the origin.
	Axis int
	// Radial lays them out from the axis to the rim of a disc, sunk along the axis, in place of along the axis.
	Radial bool
	// From and To are where they start and end, as shares of the way along the part where each of them lies, so that they follow a slanted or rounded edge. At 0 and 1 they stay open, elsewhere they end in a round.
	From, To float64
	// Fan is how wide the row is at From as a share of its width at To.
	Fan float64
	// Arc is how much of the way round the row takes at To, in radians, and Turn where its middle is. An Arc of 0 is all of the part.
	Arc, Turn float64
}

// gap is the widest opening in radians a part goes round with, and still counts as closed.
const gap = 20 * math.Pi / 180

// row is the flutes as they lie on one part.
type row struct {
	Options
	low, high float64
	// lows and highs are how far the part goes along at even steps round the axis.
	lows, highs []float64
	// out is how much of the flutes' length the round at an end takes.
	out float64
	// closed is set when the last flute meets the first.
	closed bool
	// wide is how far the part goes out from the axis.
	wide float64
}

// Work sinks the flutes into m. Both sides of a thin shell move alike, so that it keeps its thickness, and the inside of a thick one stays.
func Work(m *cadcore.PolyMesh, o Options) (*cadcore.PolyMesh, error) {
	switch {
	case o.Count < 1 || o.Count > 200:
		return nil, errors.New("flutes takes a count of 1 to 200")
	case o.Depth == 0 || math.IsNaN(o.Depth) || math.IsInf(o.Depth, 0):
		return nil, errors.New("flutes takes a depth other than 0")
	case !(o.From >= 0 && o.From < o.To && o.To <= 1):
		return nil, errors.New("between takes two shares from 0 to 1, the lower first")
	case !(o.Fan > 0 && o.Fan <= 20):
		return nil, errors.New("fan takes a share above 0, up to 20")
	case !(o.Arc >= 0 && o.Arc <= 2*math.Pi+1e-9):
		return nil, errors.New("the row takes at most 360 degrees")
	}
	r := &row{Options: o, low: math.Inf(1), high: math.Inf(-1)}
	for _, v := range m.Verts {
		r.low, r.high = min(r.low, r.along(v)), max(r.high, r.along(v))
		r.wide = max(r.wide, r.radius(v))
	}
	wide := r.wide
	if o.Radial || o.From == 0 || o.To == 1 {
		// The flutes come over an end, which the axis goes through: its face gets a corner there for them to start from.
		n := len(m.Verts)
		if m = pierce(m, r, wide); o.Radial && len(m.Verts) > n {
			r.low = 0
		}
	}
	if !(r.high-r.low > 1e-6*wide) {
		return nil, errors.New("the part has no length the flutes could run along")
	}
	if r.Arc == 0 {
		r.Turn, r.Arc = r.extent(m, 1e-6*wide)
	}
	r.closed = r.Arc > 2*math.Pi-1e-6 && r.Fan == 1
	r.outline(m)
	// A flute ends in half a round, half as long as it is wide.
	mean := (r.To + r.From) / 2
	sum := 0.0
	n := 0
	for _, v := range m.Verts {
		if t := r.share(v); t >= r.From && t <= r.To {
			sum += r.radius(v)
			n++
		}
	}
	if n == 0 {
		sum, n = wide, 1
		if r.Radial {
			sum *= mean
		}
	}
	width := sum / float64(n) * r.Arc / float64(r.Count)
	r.out = min(.35, width/2/((r.To-r.From)*(r.high-r.low)))

	// The lines across come first, so that every edge lies inside the flutes or outside.
	var ends, rounds []float64
	if r.From > 0 {
		ends, rounds = append(ends, 0), append(rounds, r.out)
	}
	if r.To < 1 {
		ends, rounds = append(ends, 1), append(rounds, 1-r.out)
	}
	across := func(p, _ cadcore.Vec3) float64 { return r.run(p) }
	out, corners := slice(m, corners(m), across, ends, func(cadcore.Vec3) bool { return true }, nil)
	// A channel is round enough in four facets, and a broad one in six. The outer ones are narrow, which rounds its ends.
	lines := []float64{0, .17, .5, .83}
	if r.Arc/float64(r.Count) > .35 {
		lines = []float64{0, .12, .28, .5, .72, .88}
	}
	first, last := 0, r.Count
	if r.closed {
		// A face across the seam counts on past the last flute, or back before the first.
		first, last = -last, 2*last
	}
	var levels []float64
	for k := first; k < last; k++ {
		for _, l := range lines {
			levels = append(levels, float64(k)+l)
		}
	}
	levels = append(levels, float64(last))
	ridge := func(level float64) bool { return math.Abs(level-math.Round(level)) < 1e-9 }
	inside := func(p cadcore.Vec3) bool {
		t := r.run(p)
		return (r.From == 0 || t > -1e-7) && (r.To == 1 || t < 1+1e-7)
	}
	out, corners = slice(out, corners, r.phase, levels, inside, ridge)
	// The round ends begin on the ridges, so their lines come after these.
	out, corners = slice(out, corners, across, rounds, inside, nil)
	// Curves from ridge to ridge lie round each end, the outermost where the flute begins.
	rounded := func(p cadcore.Vec3, far bool) bool {
		x, e := r.phase(p, p), r.end(p, far)
		return e > 0 && e < 1 && (r.closed || x > 0 && x < float64(r.Count))
	}
	for _, far := range [2]bool{false, true} {
		if far && r.To == 1 || !far && r.From == 0 {
			continue
		}
		out, corners = slice(out, corners, func(p, beside cadcore.Vec3) float64 { return r.nose(p, beside, far) }, []float64{.35, .7, 1}, func(p cadcore.Vec3) bool { return rounded(p, far) }, func(level float64) bool { return level == 1 })
	}
	flat := slices.Clone(out.Verts)
	moved := make([]bool, len(out.Verts))
	// What is no side of the flutes, such as the end they stop at, keeps its facets.
	for i, f := range out.Faces {
		mid := cadcore.Vec3{}
		for _, v := range f.Verts {
			mid = mid.Add(out.Verts[v].Scale(1 / float64(len(f.Verts))))
		}
		if math.Abs(out.FaceNormalArea(f.Verts).Norm().Dot(r.way(mid))) < .5 {
			for k := range corners[i] {
				corners[i][k].over = 0
			}
		}
	}
	round := bulges(out, corners)
	tree := cadcore.BuildMeshBVH(m)
	skin := make([]float64, len(out.Verts))
	for i, v := range out.Verts {
		skin[i] = r.skin(tree, v)
		out.Verts[i] = v.Add(round[i].Scale(skin[i]))
		if d := r.depth(v) * skin[i]; math.Abs(d) > 1e-12*wide {
			out.Verts[i] = out.Verts[i].Sub(r.way(v).Scale(d))
			moved[i] = true
		}
	}
	if !slices.Contains(moved, true) {
		return nil, errors.New("no flute meets the part: check between, angleDeg and turnDeg")
	}
	for i := range out.Faces {
		f := &out.Faces[i]
		if slices.ContainsFunc(f.Verts, func(v int) bool { return moved[v] }) {
			f.Surface, f.Tag, f.Smooth = nil, cadcore.FluteTag, true
		} else {
			// The corners left round an end have an edge of the flutes, not one of the part's.
			mid := cadcore.Vec3{}
			for _, v := range f.Verts {
				mid = mid.Add(flat[v].Scale(1 / float64(len(f.Verts))))
			}
			if r.From > 0 && rounded(mid, false) || r.To < 1 && rounded(mid, true) {
				f.Tag = cadcore.FluteTag
			}
		}
		if f.Surface == nil && slices.ContainsFunc(f.Verts, func(v int) bool { return moved[v] || v >= len(m.Verts) }) {
			// The cells are too slender to tell how the surface runs.
			mid := cadcore.Vec3{}
			for _, v := range f.Verts {
				mid = mid.Add(flat[v].Scale(1 / float64(len(f.Verts))))
			}
			s := &cadcore.Surface{Kind: cadcore.SurfaceWorked}
			for k, v := range f.Verts {
				s.Points = append(s.Points, out.Verts[v])
				s.Normals = append(s.Normals, r.normal(flat[v], mid, corners[i][k].n, skin[v]))
			}
			f.Surface = s
		}
	}
	return out, nil
}

// pierce parts each face of m that the axis goes through into triangles round the place where it does.
func pierce(m *cadcore.PolyMesh, r *row, wide float64) *cadcore.PolyMesh {
	out := m.Clone()
	out.Faces = nil
	for _, f := range m.Faces {
		// The axis is inside where the corners go round it once, and no side comes close.
		round, near := 0.0, math.Inf(1)
		for k, a := range f.Verts {
			_, x, y := r.parts(m.Verts[a])
			_, u, v := r.parts(m.Verts[f.Verts[(k+1)%len(f.Verts)]])
			cross := x*v - y*u
			round += math.Atan2(cross, x*u+y*v)
			near = min(near, math.Abs(cross)/max(math.Hypot(u-x, v-y), 1e-12*wide))
		}
		n := m.FaceNormalArea(f.Verts).Norm()
		lean, _, _ := r.parts(n)
		if math.Abs(round) < math.Pi || near < 1e-6*wide || math.Abs(lean) < 1e-3 {
			out.Faces = append(out.Faces, f)
			continue
		}
		at := [3]cadcore.Vec3{{X: 1}, {Y: 1}, {Z: 1}}[r.Axis].Scale(n.Dot(m.Verts[f.Verts[0]]) / lean)
		c := out.AddVert(at)
		for k, a := range f.Verts {
			t := f
			t.Verts = []int{a, f.Verts[(k+1)%len(f.Verts)], c}
			out.Faces = append(out.Faces, t)
		}
	}
	return out
}

// parts are the coordinates of v along the axis and across it, the first of these the way turn counts from.
func (r *row) parts(v cadcore.Vec3) (h, x, y float64) {
	switch r.Axis {
	case 0:
		return v.X, v.Z, v.Y
	case 2:
		return v.Z, v.Y, v.X
	}
	return v.Y, v.Z, v.X
}

func (r *row) radius(v cadcore.Vec3) float64 {
	_, x, y := r.parts(v)
	return math.Hypot(x, y)
}

// along is how far v is along the flutes.
func (r *row) along(v cadcore.Vec3) float64 {
	if r.Radial {
		return r.radius(v)
	}
	h, _, _ := r.parts(v)
	return h
}

// share is along as a share of the part's whole length, and run as one of the length of the flutes beside v.
func (r *row) share(v cadcore.Vec3) float64 { return (r.along(v) - r.low) / (r.high - r.low) }
func (r *row) run(v cadcore.Vec3) float64 {
	_, x, y := r.parts(v)
	a := (math.Atan2(y, x)/(2*math.Pi) + .5) * steps
	k := min(int(a), steps-1)
	next, t := (k+1)%steps, a-float64(k)
	low, high := r.lows[k]*(1-t)+r.lows[next]*t, r.highs[k]*(1-t)+r.highs[next]*t
	// Where the part comes to a point, no flute has room.
	return ((r.along(v)-low)/max(high-low, 1e-3*(r.high-r.low)) - r.From) / (r.To - r.From)
}

// steps is how many places round the axis the outline of a part is taken at.
const steps = 1440

// outline finds how far m goes along at each step round the axis. Between steps without any of m the nearest counts.
func (r *row) outline(m *cadcore.PolyMesh) {
	r.lows, r.highs = make([]float64, steps), make([]float64, steps)
	for k := range steps {
		r.lows[k], r.highs[k] = math.Inf(1), math.Inf(-1)
	}
	note := func(k int, at cadcore.Vec3) {
		k = ((k % steps) + steps) % steps
		r.lows[k], r.highs[k] = min(r.lows[k], r.along(at)), max(r.highs[k], r.along(at))
	}
	for _, f := range m.Faces {
		for k, a := range f.Verts {
			p, q := m.Verts[a], m.Verts[f.Verts[(k+1)%len(f.Verts)]]
			if r.radius(p) < 1e-9*r.wide {
				// A place on the axis is at every step.
				for k := range steps {
					note(k, p)
				}
				continue
			}
			if r.radius(q) < 1e-9*r.wide {
				continue
			}
			_, x, y := r.parts(p)
			_, u, v := r.parts(q)
			from := (math.Atan2(y, x)/(2*math.Pi) + .5) * steps
			to := (math.Atan2(v, u)/(2*math.Pi) + .5) * steps
			to += steps * math.Round((from-to)/steps)
			if from > to {
				from, to = to, from
			}
			for k := int(math.Ceil(from)); k <= int(math.Floor(to)); k++ {
				// The edge crosses the half plane of this step where it is as far to one side of it as to the other.
				sin, cos := math.Sincos((float64(k)/steps - .5) * 2 * math.Pi)
				if s, t := x*sin-y*cos, u*sin-v*cos; to-from > 1e-6 {
					note(k, p.Lerp(q, min(max(s/(s-t), 0), 1)))
				} else {
					// It lies along the half plane.
					note(k, p)
					note(k, q)
				}
			}
		}
	}
	var known []int
	for k := range steps {
		if r.highs[k] >= r.lows[k] {
			known = append(known, k)
		}
	}
	if len(known) == 0 {
		for k := range steps {
			r.lows[k], r.highs[k] = r.low, r.high
		}
		return
	}
	for i, k := range known {
		next := known[(i+1)%len(known)]
		if i+1 == len(known) {
			next += steps
		}
		for j := k + 1; j < next; j++ {
			near := k
			if next-j < j-k {
				near = next % steps
			}
			r.lows[j%steps], r.highs[j%steps] = r.lows[near], r.highs[near]
		}
	}
}

// turn is the angle of v from the middle of the row, within half a turn of near.
func (r *row) turn(v cadcore.Vec3, near float64) float64 {
	_, x, y := r.parts(v)
	a := math.Atan2(y, x) - r.Turn
	return a + 2*math.Pi*math.Round((near-a)/(2*math.Pi))
}

// phase is how many flutes of the row lie before p, seen from a place beside it on the same face, and no number on the axis, where all of them meet.
func (r *row) phase(p, beside cadcore.Vec3) float64 {
	if r.radius(p) < 1e-9*r.wide {
		return math.NaN()
	}
	a := r.turn(p, r.turn(beside, 0))
	t := min(max((r.share(p)-r.From)/(r.To-r.From), 0), 1)
	return float64(r.Count) * (.5 + a/(r.Arc*(r.Fan+(1-r.Fan)*t)))
}

// depth is how far the flutes sink v.
func (r *row) depth(v cadcore.Vec3) float64 {
	x := r.phase(v, v)
	if math.IsNaN(x) {
		return 0
	}
	if !r.closed && (x < 0 || x > float64(r.Count)) {
		return 0
	}
	// A flute is as deep as it is far from its sides, and round its end from the middle the end goes round.
	_, x = math.Modf(x)
	from := math.Abs(2*math.Abs(x) - 1)
	if e := r.end(v, false); r.From > 0 && e < 1 {
		from = math.Hypot(from, 1-e)
	}
	if e := r.end(v, true); r.To < 1 && e < 1 {
		from = math.Hypot(from, 1-e)
	}
	return r.Depth * math.Cos(math.Pi/2*min(from, 1))
}

// end is how far v lies from the flutes' end, the far one or the near one, as a share of half a flute's width.
func (r *row) end(v cadcore.Vec3, far bool) float64 {
	if t := r.run(v); far {
		return (1 - t) / r.out
	} else {
		return t / r.out
	}
}

// nose is which of the curves round a flute's end goes through p: 0 straight across where the end begins and 1 where the flute does. All of them meet on the ridges, where it gives no number.
func (r *row) nose(p, beside cadcore.Vec3, far bool) float64 {
	x, e := r.phase(p, beside), 1-r.end(p, far)
	_, x = math.Modf(math.Abs(x))
	half := math.Sqrt(max(4*x*(1-x), 0))
	if x < 1e-6 || x > 1-1e-6 {
		half = 0
	}
	if math.Abs(e) < 1e-6 {
		e = 0
		if half == 0 {
			return math.NaN()
		}
	}
	return e / half
}

// normal is the way out of the fluted surface at v, seen from inside a face round mid, where the part's own is n.
func (r *row) normal(v, mid, n cadcore.Vec3, skin float64) cadcore.Vec3 {
	// Beside a ridge only the near side of it counts.
	step := 1e-5 * r.wide
	at := v.Add(mid.Sub(v).Scale(1e-3))
	slope := func(d cadcore.Vec3) float64 {
		return skin * (r.depth(at.Add(d.Scale(step))) - r.depth(at.Sub(d.Scale(step)))) / (2 * step)
	}
	g := cadcore.Vec3{X: slope(cadcore.Vec3{X: 1}), Y: slope(cadcore.Vec3{Y: 1}), Z: slope(cadcore.Vec3{Z: 1})}
	g = g.Sub(n.Scale(g.Dot(n)))
	way := r.way(v)
	out := n.Add(g.Scale(n.Dot(way) / max(1-g.Dot(way), .1))).Norm()
	if out.LenSq() == 0 {
		return n
	}
	return out
}

// skin is how far v follows the outside of the part over it: all the way under a wall three flutes' depth thick, and not at all from twice that on.
func (r *row) skin(tree *cadcore.TriBVH, v cadcore.Vec3) float64 {
	way, far := r.way(v), 3*(r.wide+math.Abs(r.along(v))+r.high-r.low)
	hit := tree.Raycast(v.Add(way.Scale(far)), way.Neg(), 0, far)
	if !hit.Hit {
		return 1
	}
	return min(max(2-(far-hit.Dist)/(3*math.Abs(r.Depth)), 0), 1)
}

// way is out of the part at v.
func (r *row) way(v cadcore.Vec3) cadcore.Vec3 {
	axis := [3]cadcore.Vec3{{X: 1}, {Y: 1}, {Z: 1}}[r.Axis]
	if r.Radial {
		return axis
	}
	h, _, _ := r.parts(v)
	return v.Sub(axis.Scale(h)).Norm()
}

// extent is the middle and the breadth of what m takes of the way round the axis.
func (r *row) extent(m *cadcore.PolyMesh, near float64) (turn, arc float64) {
	var at []float64
	for _, f := range m.Faces {
		for k, a := range f.Verts {
			// An edge that goes far round is followed by the places along it.
			p, q := m.Verts[a], m.Verts[f.Verts[(k+1)%len(f.Verts)]]
			for s := range 8 {
				if v := p.Lerp(q, float64(s)/8); r.radius(v) > near {
					_, x, y := r.parts(v)
					at = append(at, math.Atan2(y, x))
				}
			}
		}
	}
	slices.Sort(at)
	widest, from := 0.0, 0.0
	for i, a := range at {
		next := at[(i+1)%len(at)]
		if i+1 == len(at) {
			next += 2 * math.Pi
		}
		if next-a > widest {
			widest, from = next-a, next
		}
	}
	if widest < gap {
		return 0, 2 * math.Pi
	}
	arc = 2*math.Pi - widest
	return from + arc/2, arc
}
