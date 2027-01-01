package scenelodshell

import (
	"cmp"
	"math"
	"slices"
)

// Band is a shell read as a bar bent in one plane, such as an iron strap over the lid of a chest, a hoop that does not close or an angle bracket: the same oblong all along a line. It is redrawn over fewer straight lengths.
type Band struct {
	src  *Source
	tris []int32
	// across is the direction the bar keeps all along, square to the plane it is bent in.
	across Vec
	// line holds the oblongs at even steps from one end to the other.
	line []oblong
	// rough is how far the bar drawn through all of line lies from the shell.
	rough float64
	fits  []BandFit
}

// oblong is a cut through a bar: its middle, the direction through the bar in the plane it is bent in, and half its size that way and across.
type oblong struct {
	at, through Vec
	thick, wide float64
}

// BandFit is a band over fewer lengths.
type BandFit struct {
	b    *Band
	ends []oblong
	// Triangles is how many triangles it has and Error the farthest it lies from the shell.
	Triangles int
	Error     float64
}

const (
	// bandSteps is how many steps the line of a band is read in, and bandMost how many lengths it may be redrawn with.
	bandSteps = 48
	bandMost  = 16
	// bandAxes is how many directions are tried across a shell.
	bandAxes = 16
	// bandSlim is how many times longer than thick a band is at least.
	bandSlim = 5
	// bandBulge is the share of what a straight length cuts off the bend that its ends move out by: all of it, so that what the band lies on does not show through.
	bandBulge = 1.0
	// bandSmooth is how many degrees two lengths may turn and still be shaded as one surface.
	bandSmooth = 62
)

// FindBand reads the shell made of tris as a band, or returns nil when it is none: when it has more than one part, texture coordinates or an open edge, is straight or is not the same all along.
func FindBand(s *Source, tris []int32) *Band {
	if len(tris) <= BoxTriangles || len(tris) > maxBox || len(s.UVs) > 0 || !s.Closed(tris) {
		return nil
	}
	sides := s.sides(tris)
	if sides == nil {
		return nil
	}
	slices.SortStableFunc(sides, func(a, b side) int {
		switch {
		case a.area > b.area*(1+1e-9):
			return -1
		case b.area > a.area*(1+1e-9):
			return 1
		}
		return 0
	})
	// Every face of a bar looks either across it or square to that, give or take its bevels.
	whole := 0.0
	for _, f := range sides {
		whole += f.area
	}
	for _, x := range sides[:min(len(sides), bandAxes)] {
		sum := 0.0
		for _, f := range sides {
			if d := math.Abs(dot(f.n, x.n)); d < 0.1 || d > 0.95 {
				sum += f.area
			}
		}
		if sum < 0.85*whole {
			continue
		}
		// The sides of an angle bracket all look square to one another, but it is bent only one way.
		if b := bandAcross(s, tris, x.n); b != nil {
			return b
		}
	}
	return nil
}

// bandAcross reads the shell made of tris as a band that keeps across all along, or returns nil.
func bandAcross(s *Source, tris []int32, across Vec) *Band {
	b := &Band{src: s, tris: tris, across: across}
	if !b.read() {
		return nil
	}
	long, thick, wide := 0.0, 0.0, 0.0
	for k, o := range b.line {
		thick, wide = max(thick, 2*o.thick), max(wide, 2*o.wide)
		if k > 0 {
			long += dist(o.at, b.line[k-1].at)
		}
	}
	// A straight bar is a box.
	if bent, _ := b.sag(0, len(b.line)-1); long < bandSlim*thick || math.Abs(bent) < max(thick, 0.05*long) {
		return nil
	}
	for k := range b.line {
		if b.line[k].thick < 0.2*thick || b.line[k].wide < 0.2*wide {
			return nil
		}
	}
	all := BandFit{b: b, ends: b.line}
	if b.rough = all.off(); b.rough > 0.5*thick {
		return nil
	}
	return b
}

// read sets the line of b, and reports whether it has one.
func (b *Band) read() bool {
	s := b.src
	weld := s.Weld()
	flat := func(p Vec) Vec { return sub(p, scale(b.across, dot(p, b.across))) }
	// The corners of the shell seen from across it, and the edges between them.
	type edge struct {
		to   int
		long float64
	}
	index := map[int32]int{}
	var at []Vec
	var next [][]edge
	corner := func(v int32) int {
		i, ok := index[weld[v]]
		if !ok {
			i = len(at)
			index[weld[v]] = i
			at, next = append(at, flat(s.Pos[v])), append(next, nil)
		}
		return i
	}
	for _, t := range b.tris {
		v := s.Tris[t]
		for k := range 3 {
			i, j := corner(v[k]), corner(v[(k+1)%3])
			l := dist(at[i], at[j])
			next[i], next[j] = append(next[i], edge{j, l}), append(next[j], edge{i, l})
		}
	}
	// walk returns how far along the shell every corner lies from one.
	walk := func(from int) []float64 {
		far, done := make([]float64, len(at)), make([]bool, len(at))
		for i := range far {
			far[i] = math.Inf(1)
		}
		far[from] = 0
		for range at {
			i := -1
			for j := range at {
				if !done[j] && !math.IsInf(far[j], 1) && (i < 0 || far[j] < far[i]) {
					i = j
				}
			}
			if i < 0 {
				break
			}
			done[i] = true
			for _, e := range next[i] {
				far[e.to] = min(far[e.to], far[i]+e.long)
			}
		}
		return far
	}
	farthest := func(far []float64) int {
		best := 0
		for i, d := range far {
			if d > far[best]*(1+1e-9) {
				best = i
			}
		}
		return best
	}
	head := walk(farthest(walk(0)))
	tail := walk(farthest(head))
	// along is the share of the way from one end to the other.
	along := func(v int32) float64 {
		i := index[weld[v]]
		return head[i] / max(head[i]+tail[i], 1e-300)
	}
	line := make([]oblong, bandSteps+1)
	for k := 1; k < bandSteps; k++ {
		share := float64(k) / bandSteps
		var sum Vec
		long := 0.0
		for _, t := range b.tris {
			v := s.Tris[t]
			if p, q, ok := cut([3]Vec{s.Pos[v[0]], s.Pos[v[1]], s.Pos[v[2]]}, [3]float64{along(v[0]) - share, along(v[1]) - share, along(v[2]) - share}); ok {
				l := dist(p, q)
				sum, long = add(sum, scale(add(p, q), l/2)), long+l
			}
		}
		if long == 0 {
			return false
		}
		line[k].at = scale(sum, 1/long)
	}
	line[0].at, line[bandSteps].at = add(line[1].at, sub(line[1].at, line[2].at)), add(line[bandSteps-1].at, sub(line[bandSteps-1].at, line[bandSteps-2].at))
	// The cuts so far lean where one side of the bar is longer than the other; now they go straight through it.
	for range 2 {
		was := slices.Clone(line)
		for k := 1; k < bandSteps; k++ {
			ahead := unit(flat(sub(was[k+1].at, was[k-1].at)))
			if ahead == (Vec{}) {
				return false
			}
			o := oblong{through: cross(b.across, ahead)}
			lo, hi := [2]float64{math.Inf(1), math.Inf(1)}, [2]float64{math.Inf(-1), math.Inf(-1)}
			share := float64(k) / bandSteps
			for _, t := range b.tris {
				v := s.Tris[t]
				p := [3]Vec{s.Pos[v[0]], s.Pos[v[1]], s.Pos[v[2]]}
				// The plane may meet the bar again farther on.
				if a, b, c := along(v[0]), along(v[1]), along(v[2]); min(a, b, c) > share+0.12 || max(a, b, c) < share-0.12 {
					continue
				}
				var d [3]float64
				for i := range p {
					d[i] = dot(sub(p[i], was[k].at), ahead)
				}
				x, y, ok := cut(p, d)
				if !ok {
					continue
				}
				for _, q := range [2]Vec{x, y} {
					for i, dir := range [2]Vec{o.through, b.across} {
						r := dot(sub(q, was[k].at), dir)
						lo[i], hi[i] = min(lo[i], r), max(hi[i], r)
					}
				}
			}
			if lo[0] >= hi[0] || lo[1] >= hi[1] {
				return false
			}
			o.at = add(was[k].at, add(scale(o.through, (lo[0]+hi[0])/2), scale(b.across, (lo[1]+hi[1])/2)))
			o.thick, o.wide = (hi[0]-lo[0])/2, (hi[1]-lo[1])/2
			line[k] = o
		}
		// The ends lie as far out as the shell goes.
		for _, e := range [2][3]int{{0, 1, 2}, {bandSteps, bandSteps - 1, bandSteps - 2}} {
			o := line[e[1]]
			out := unit(flat(sub(o.at, line[e[2]].at)))
			far := 0.0
			for _, t := range b.tris {
				for _, v := range s.Tris[t] {
					if a := along(v); math.Abs(a-float64(e[0])/bandSteps) < 2.5/bandSteps {
						far = max(far, dot(sub(s.Pos[v], o.at), out))
					}
				}
			}
			o.at = add(o.at, scale(out, far))
			line[e[0]] = o
		}
	}
	b.line = line
	return true
}

// cut returns the line on which triangle p crosses the spots where d, given at its corners, is 0.
func cut(p [3]Vec, d [3]float64) (Vec, Vec, bool) {
	var at [2]Vec
	n := 0
	for k := range 3 {
		i := (k + 1) % 3
		if (d[k] < 0) != (d[i] < 0) && n < 2 {
			at[n] = lerp(p[k], p[i], d[k]/(d[k]-d[i]))
			n++
		}
	}
	return at[0], at[1], n == 2
}

// sag returns how far the line of b between steps i and j leaves the straight one at most, above zero toward its through side, and the normal it is measured along.
func (b *Band) sag(i, j int) (float64, Vec) {
	p, q := b.line[i].at, b.line[j].at
	n := unit(cross(b.across, sub(q, p)))
	worst := 0.0
	for k := i + 1; k < j; k++ {
		if d := dot(sub(b.line[k].at, p), n); math.Abs(d) > math.Abs(worst) {
			worst = d
		}
	}
	return worst, n
}

// Side returns which of the four long sides of b a face of the shell at p that looks along n makes, or -1 for an end or a bevel.
func (b *Band) Side(p, n Vec) int {
	if d := dot(n, b.across); math.Abs(d) > 0.95 {
		return 2 + b2i(d > 0)
	}
	near := slices.MinFunc(b.line, func(x, y oblong) int { return cmp.Compare(dist(p, x.at), dist(p, y.at)) })
	if d := dot(n, near.through); math.Abs(d) > 0.8 {
		return b2i(d > 0)
	}
	return -1
}

// At returns b over the fewest lengths that lie within bound of the shell, or false when there are none.
func (b *Band) At(bound float64) (BandFit, bool) {
	if b.fits == nil {
		b.redraw()
	}
	for _, f := range b.fits {
		if f.Error <= bound {
			return f, true
		}
	}
	return BandFit{}, false
}

// redraw lists b over every number of lengths, the fewest first.
func (b *Band) redraw() {
	n := len(b.line)
	sags := make([]float64, n*n)
	for i := range n {
		for j := i + 1; j < n; j++ {
			sags[i*n+j], _ = b.sag(i, j)
		}
	}
	// worst[j] is the farthest the best way to step j over as many lengths as the round lies off, and from[m][j] the step before it.
	worst := make([]float64, n)
	for j := 1; j < n; j++ {
		worst[j] = math.Abs(sags[j])
	}
	from := [][]int{nil, make([]int, n)}
	for m := 2; m <= bandMost; m++ {
		now, back := make([]float64, n), make([]int, n)
		for j := range n {
			now[j] = math.Inf(1)
			for i := m - 1; i < j; i++ {
				// Of ways as good as one another the most even one.
				if w := max(worst[i], math.Abs(sags[i*n+j])); w < now[j]*(1-1e-9) {
					now[j], back[j] = w, i
				}
			}
		}
		worst, from = now, append(from, back)
		steps := make([]int, m+1)
		steps[m] = n - 1
		for k := m; k > 1; k-- {
			steps[k-1] = from[k][steps[k]]
		}
		b.fits = append(b.fits, b.over(steps))
	}
}

// over returns b with straight lengths between steps.
func (b *Band) over(steps []int) BandFit {
	m := len(steps) - 1
	f := BandFit{b: b, Triangles: 8*m + 4, ends: make([]oblong, m+1)}
	dirs := make([]Vec, m)
	lift := make([]float64, m)
	for k := range m {
		lift[k], dirs[k] = b.sag(steps[k], steps[k+1])
	}
	for k, step := range steps {
		o := b.line[step]
		before, after := dirs[max(k-1, 0)], dirs[min(k, m-1)]
		o.through = unit(add(before, after))
		half := max(dot(o.through, before), 0.5)
		o.at = add(o.at, scale(o.through, bandBulge*(lift[max(k-1, 0)]+lift[min(k, m-1)])/2/half))
		o.thick /= half
		f.ends[k] = o
	}
	for k := range m {
		p, q := f.ends[k].at, f.ends[k+1].at
		for i := steps[k]; i <= steps[k+1]; i++ {
			f.Error = max(f.Error, segDist(b.line[i].at, p, q))
		}
		for _, at := range [2]Vec{p, lerp(p, q, 0.5)} {
			near := math.Inf(1)
			for i := range len(b.line) - 1 {
				near = min(near, segDist(at, b.line[i].at, b.line[i+1].at))
			}
			f.Error = max(f.Error, near)
		}
	}
	f.Error += b.rough
	return f
}

// Lengths returns how many straight lengths f has, the triangles each of its long sides takes two of.
func (f BandFit) Lengths() int { return len(f.ends) - 1 }

// quads calls do for every flat side of f but those of the sides bare holds, with its corners in order round it, the direction it looks in and the normal at each corner.
func (f BandFit) quads(bare Sides, do func(p, normals [4]Vec, n Vec)) {
	a := f.b.across
	ring := func(o oblong) [4]Vec {
		t, w := scale(o.through, o.thick), scale(a, o.wide)
		return [4]Vec{sub(sub(o.at, t), w), add(sub(o.at, t), w), add(add(o.at, t), w), sub(add(o.at, t), w)}
	}
	put := func(p, normals [4]Vec, n Vec) {
		if dot(cross(sub(p[1], p[0]), sub(p[2], p[0])), n) < 0 {
			p[1], p[3] = p[3], p[1]
			normals[1], normals[3] = normals[3], normals[1]
		}
		do(p, normals, n)
	}
	m := len(f.ends) - 1
	dirs := make([]Vec, m)
	for k := range m {
		dirs[k] = unit(cross(a, sub(f.ends[k+1].at, f.ends[k].at)))
	}
	for k := range m {
		p, q := ring(f.ends[k]), ring(f.ends[k+1])
		// The normals at both ends of this length, shared with the next one where it turns little.
		lo, hi := dirs[k], dirs[k]
		if k > 0 && angle(dirs[k-1], dirs[k]) < bandSmooth {
			lo = f.ends[k].through
		}
		if k < m-1 && angle(dirs[k], dirs[k+1]) < bandSmooth {
			hi = f.ends[k+1].through
		}
		for _, way := range [2]float64{-1, 1} {
			i, j := 0, 1
			if way > 0 {
				i, j = 2, 3
			}
			l, h := scale(lo, way), scale(hi, way)
			if !bare.Has(b2i(way > 0)) {
				put([4]Vec{p[i], p[j], q[j], q[i]}, [4]Vec{l, l, h, h}, scale(dirs[k], way))
			}
			if i, j = 0, 3; way > 0 {
				i, j = 1, 2
			}
			n := scale(a, way)
			if !bare.Has(2 + b2i(way > 0)) {
				put([4]Vec{p[i], p[j], q[j], q[i]}, [4]Vec{n, n, n, n}, n)
			}
		}
	}
	for _, end := range [2][2]int{{0, 1}, {m, m - 1}} {
		o := f.ends[end[0]]
		n := cross(o.through, a)
		if dot(n, sub(f.ends[end[1]].at, o.at)) > 0 {
			n = scale(n, -1)
		}
		put(ring(o), [4]Vec{n, n, n, n}, n)
	}
}

// off returns the farthest f lies from the shell, at spots on both.
func (f BandFit) off() float64 {
	s := f.b.src
	worst := 0.0
	var made [][3]Vec
	f.quads(0, func(p, _ [4]Vec, _ Vec) {
		made = append(made, [3]Vec{p[0], p[1], p[2]}, [3]Vec{p[0], p[2], p[3]})
	})
	for _, t := range f.b.tris {
		v := s.Tris[t]
		for _, at := range spots(s.Pos[v[0]], s.Pos[v[1]], s.Pos[v[2]]) {
			near := math.Inf(1)
			for _, m := range made {
				near = min(near, triDist(at, m[0], m[1], m[2]))
			}
			worst = max(worst, near)
		}
	}
	for _, m := range made {
		at := scale(add(m[0], add(m[1], m[2])), 1.0/3)
		near := math.Inf(1)
		for _, t := range f.b.tris {
			v := s.Tris[t]
			near = min(near, triDist(at, s.Pos[v[0]], s.Pos[v[1]], s.Pos[v[2]]))
		}
		worst = max(worst, near)
	}
	return worst
}

// Faces returns the triangles of f but for those of the sides bare holds, each corner with the attributes of the vertex of the shell nearest to it on a face that looks the same way.
func (f BandFit) Faces(bare Sides) []Face {
	s, tris := f.b.src, f.b.tris
	part := s.Parts[tris[0]]
	var out []Face
	f.quads(bare, func(p, normals [4]Vec, n Vec) {
		var c [4]Vertex
		for k := range p {
			c[k] = Vertex{Pos: p[k], Normal: normals[k], Src: [4]int32{s.nearest(tris, p[k], n)}, Weight: [4]float64{1}}
		}
		out = append(out, Face{V: [3]Vertex{c[0], c[1], c[2]}, Part: part}, Face{V: [3]Vertex{c[0], c[2], c[3]}, Part: part})
	})
	return out
}
