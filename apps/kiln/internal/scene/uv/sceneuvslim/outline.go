package sceneuvslim

import (
	"cmp"
	"math"
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvsparse"
)

// Loops lists the boundary of tris over nv vertices as closed runs of vertices, each in the direction of its triangles. Every vertex has to have its triangles in one fan. The longest loop by count comes first, then the one with the lowest vertex.
func Loops(nv int, tris [][3]int32) [][]int32 {
	// Each side is filed under its lower vertex; one without a partner is on the boundary.
	type side struct {
		high int32
		up   bool
	}
	from := make([]int32, nv+1)
	sides := func(f func(a, b int32)) {
		for _, t := range tris {
			for k := range 3 {
				f(t[k], t[(k+1)%3])
			}
		}
	}
	sides(func(a, b int32) { from[min(a, b)+1]++ })
	for v := range nv {
		from[v+1] += from[v]
	}
	list := make([]side, from[nv])
	fill := slices.Clone(from[:nv])
	sides(func(a, b int32) {
		list[fill[min(a, b)]] = side{max(a, b), a < b}
		fill[min(a, b)]++
	})
	next := make([]int32, nv)
	for i := range next {
		next[i] = -1
	}
	for v := range int32(nv) {
		run := list[from[v]:from[v+1]]
		slices.SortFunc(run, func(a, b side) int { return cmp.Compare(a.high, b.high) })
		for i := 0; i < len(run); {
			j := i + 1
			for j < len(run) && run[j].high == run[i].high {
				j++
			}
			if j == i+1 {
				if run[i].up {
					next[v] = run[i].high
				} else {
					next[run[i].high] = v
				}
			}
			i = j
		}
	}
	return follow(next)
}

// follow is the loops next leads along, from each vertex on them to the one after, longest first.
func follow(next []int32) [][]int32 {
	var loops [][]int32
	for v := range int32(len(next)) {
		var loop []int32
		for u := v; next[u] >= 0; {
			loop = append(loop, u)
			u, next[u] = next[u], -1
		}
		if loop != nil {
			loops = append(loops, loop)
		}
	}
	slices.SortStableFunc(loops, func(a, b []int32) int { return cmp.Compare(len(b), len(a)) })
	return loops
}

// Circle lays a disk of triangles out with its boundary, loop, around a circle and every other vertex amid its neighbours, which turns no triangle over (Tutte 1963). Lengths along the boundary keep their proportions, given by length, and the circle has the area given.
func Circle(nv int, tris [][3]int32, loop []int32, length func(a, b int32) float64, area float64) [][2]float64 {
	uv := make([][2]float64, nv)
	held := make([]bool, nv)
	total := 0.0
	lengths := make([]float64, len(loop))
	for i, v := range loop {
		lengths[i] = length(v, loop[(i+1)%len(loop)])
		total += lengths[i]
	}
	// No two vertices may meet on the circle, so each side gets a little of it.
	even := total / float64(len(loop)) * 0.1
	if total == 0 {
		even = 1
	}
	total += even * float64(len(loop))
	radius := math.Sqrt(area / math.Pi)
	along := 0.0
	for i, v := range loop {
		sin, cos := math.Sincos(2 * math.Pi * along / total)
		uv[v] = [2]float64{radius * cos, radius * sin}
		held[v] = true
		along += lengths[i] + even
	}
	free := make([][3]int32, len(tris))
	elems := make([]sceneuvsparse.Elem, len(tris))
	rhs := make([]float64, 2*nv)
	for t, tri := range tris {
		for k, v := range tri {
			if free[t][k] = v; held[v] {
				free[t][k] = -1
			}
		}
		for k := range 3 {
			for c := range 2 {
				elems[t][sceneuvsparse.At(2*k+c, 2*k+c)] = 2
				for j := range k {
					elems[t][sceneuvsparse.At(2*k+c, 2*j+c)] = -1
				}
				if free[t][k] < 0 {
					for _, j := range free[t] {
						if j >= 0 {
							rhs[2*int(j)+c] += uv[tri[k]][c]
						}
					}
				}
			}
		}
	}
	s := sceneuvsparse.NewSolver(nv, free)
	s.Factor(elems)
	x := make([]float64, 2*nv)
	s.Solve(rhs, x)
	for v := range uv {
		if !held[v] {
			uv[v] = [2]float64{x[2*v], x[2*v+1]}
		}
	}
	return uv
}

// MinimizeApart is Minimize for UVs whose boundary loops cross nowhere, and leaves them so: a step ends where two parts of the boundary meet, and those stay where they are from then on. held may mark vertices that do so from the start. After a step that ended nowhere early going gets the stretch before and after it and says whether to take another. It returns the stretch in the end, infinite when more than most vertices came to be held, unless that is negative.
func MinimizeApart(uv [][2]float64, tris [][3]int32, rests []Rest, loops [][]int32, held []bool, steps, most int, going func(step int, last, now float64) bool) float64 {
	if held = slices.Clone(held); held == nil {
		held = make([]bool, len(uv))
	}
	count := 0
	problem := New(len(uv), tris, rests, held)
	from, to := make([][2]float64, len(uv)), make([][2]float64, len(uv))
	last := problem.Stretch(uv)
	for step := range steps {
		copy(from, uv)
		if problem.Minimize(uv, 1, nil) == 0 {
			break
		}
		hits := crossings(uv, loops, mostCrossings)
		if len(hits) > 0 {
			copy(to, uv)
			part := func(f float64) {
				for v := range uv {
					uv[v] = [2]float64{from[v][0] + f*(to[v][0]-from[v][0]), from[v][1] + f*(to[v][1]-from[v][1])}
				}
			}
			free, met := 0.0, 1.0
			for range 6 {
				half := (free + met) / 2
				part(half)
				if h := crossings(uv, loops, mostCrossings); len(h) > 0 {
					met, hits = half, h
				} else {
					free = half
				}
			}
			part(free)
			for _, h := range hits {
				for _, v := range h {
					if !held[v] {
						held[v] = true
						count++
					}
				}
			}
			if most >= 0 && count > most {
				return math.Inf(1)
			}
			newton := problem.newton
			problem = New(len(uv), tris, rests, held)
			problem.newton = newton
		}
		now := problem.Stretch(uv)
		if len(hits) == 0 && !going(step, last, now) {
			return now
		}
		last = now
	}
	return last
}

// Overlaps reports whether triangles laid out at uv, none turned over, cover a place twice, given their boundary loops. Without a turned triangle that is so exactly when the boundary crosses itself or winds more than once around the triangles inside it, so only the boundary is looked at.
func Overlaps(uv [][2]float64, loops [][]int32) bool {
	return len(crossings(uv, loops, 1)) > 0 || len(loops) > 1 && wound(uv, loops)
}

// crossings finds where the boundary loops cross at uv, at most limit times: each is two sides by the vertices they start from and end at.
func crossings(uv [][2]float64, loops [][]int32, limit int) [][4]int32 {
	type side struct{ a, b int32 }
	var rim []side
	total := 0.0
	lo, hi := [2]float64{math.Inf(1), math.Inf(1)}, [2]float64{math.Inf(-1), math.Inf(-1)}
	for _, loop := range loops {
		for i, a := range loop {
			b := loop[(i+1)%len(loop)]
			rim = append(rim, side{a, b})
			total += math.Hypot(uv[b][0]-uv[a][0], uv[b][1]-uv[a][1])
			lo = [2]float64{min(lo[0], uv[a][0]), min(lo[1], uv[a][1])}
			hi = [2]float64{max(hi[0], uv[a][0]), max(hi[1], uv[a][1])}
		}
	}
	if len(rim) == 0 {
		return nil
	}
	extent := max(hi[0]-lo[0], hi[1]-lo[1])
	cell := max(total/float64(len(rim)), extent/1024)
	if !(cell > 0) {
		return nil
	}
	var out [][4]int32
	wide := int((hi[0]-lo[0])/cell) + 1
	at := func(q [2]float64) (int, int) { return int((q[0] - lo[0]) / cell), int((q[1] - lo[1]) / cell) }
	squares := make([][]int32, wide*(int((hi[1]-lo[1])/cell)+1))
	for i, e := range rim {
		a, b := uv[e.a], uv[e.b]
		x0, y0 := at([2]float64{min(a[0], b[0]), min(a[1], b[1])})
		x1, y1 := at([2]float64{max(a[0], b[0]), max(a[1], b[1])})
		for y := y0; y <= y1; y++ {
			for x := x0; x <= x1; x++ {
				s := y*wide + x
				for _, j := range squares[s] {
					o := rim[j]
					if o.a != e.a && o.a != e.b && o.b != e.a && o.b != e.b && cross(a, b, uv[o.a], uv[o.b]) {
						// Two sides may share several squares.
						if c := [4]int32{o.a, o.b, e.a, e.b}; !slices.Contains(out, c) {
							if out = append(out, c); len(out) == limit {
								return out
							}
						}
					}
				}
				squares[s] = append(squares[s], int32(i))
			}
		}
	}
	return out
}

// wound reports whether the boundary winds other than once around a place just inside one of the loops.
func wound(uv [][2]float64, loops [][]int32) bool {
	for _, loop := range loops {
		best, longest := 0, -1.0
		for i, v := range loop {
			a, b := uv[v], uv[loop[(i+1)%len(loop)]]
			if d := math.Hypot(b[0]-a[0], b[1]-a[1]); d > longest {
				best, longest = i, d
			}
		}
		a, b := uv[loop[best]], uv[loop[(best+1)%len(loop)]]
		const in = 1e-6
		q := [2]float64{(a[0]+b[0])/2 - in*(b[1]-a[1]), (a[1]+b[1])/2 + in*(b[0]-a[0])}
		winding := 0
		for _, other := range loops {
			for i, v := range other {
				s, t := uv[v], uv[other[(i+1)%len(other)]]
				if (s[1] <= q[1]) == (t[1] <= q[1]) {
					continue
				}
				left := (t[0]-s[0])*(q[1]-s[1]) - (t[1]-s[1])*(q[0]-s[0])
				switch {
				case s[1] <= q[1] && left > 0:
					winding++
				case t[1] <= q[1] && left < 0:
					winding--
				}
			}
		}
		if winding != 1 {
			return true
		}
	}
	return false
}

// cross reports whether the segments a-b and c-d pass through one another.
func cross(a, b, c, d [2]float64) bool {
	side := func(p, q, r [2]float64) float64 { return (q[0]-p[0])*(r[1]-p[1]) - (q[1]-p[1])*(r[0]-p[0]) }
	return side(a, b, c)*side(a, b, d) < 0 && side(c, d, a)*side(c, d, b) < 0
}
