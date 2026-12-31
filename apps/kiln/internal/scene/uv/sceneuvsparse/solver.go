package sceneuvsparse

import (
	"math"
	"math/bits"
	"runtime"
	"slices"
	"sync"
)

// Elem is what one triangle adds to the matrix: the lower triangle, row by row, of the 6x6 block of its three vertices' unknowns, both of the first vertex, then both of the second, then both of the third.
type Elem [21]float64

// At is where row r and column c <= r of the block are in an Elem.
func At(r, c int) int { return r*(r+1)/2 + c }

// Solver factors matrices assembled from the triangles of one mesh and solves with the factor. One Solver serves any number of matrices over the same triangles, so the order is found once. It is not safe for concurrent use.
type Solver struct {
	nv     int
	tris   [][3]int32
	order  []int32 // the vertex eliminated at each position
	fronts []front
	place  [][3]int32 // per triangle, where its vertices are in its front, -1 for those left out
	l      []float64
	tail   [][]float64   // what each front leaves to its parent
	pools  [48]sync.Pool // buffers for tail, by the power of two they hold
	x      []float64
}

// parallelWork is how many multiplications a piece of work needs to be worth a goroutine of its own.
const parallelWork = 2e6

// NewSolver finds the elimination order for the systems of tris over nv vertices. A negative entry of tris is a vertex that is no unknown.
func NewSolver(nv int, tris [][3]int32) *Solver {
	d := newDissector(meshGraph(nv, tris))
	used := make([]bool, nv)
	for _, t := range tris {
		for _, v := range t {
			if v >= 0 {
				used[v] = true
			}
		}
	}
	var verts []int32
	for v, ok := range used {
		if ok {
			verts = append(verts, int32(v))
		}
	}
	tops := d.split(verts)
	s := &Solver{nv: nv, tris: tris, order: d.order, fronts: d.fronts, place: make([][3]int32, len(tris)), x: make([]float64, 2*len(d.order))}
	for _, f := range tops {
		s.fronts[f].root = true
	}
	pos := make([]int32, nv)
	frontOf := make([]int32, len(s.order))
	for i, v := range s.order {
		pos[v] = int32(i)
	}
	seen := make([]int32, len(s.order))
	size := 0
	for fi := range s.fronts {
		f := &s.fronts[fi]
		end := f.first + f.n
		note := func(q int32) {
			if q >= end && seen[q] != int32(fi)+1 {
				seen[q] = int32(fi) + 1
				f.upd = append(f.upd, q)
			}
		}
		for p := f.first; p < end; p++ {
			frontOf[p] = int32(fi)
			for _, w := range d.around(s.order[p]) {
				note(pos[w])
			}
		}
		for _, k := range f.kids {
			for _, q := range s.fronts[k].upd {
				note(q)
			}
		}
		slices.Sort(f.upd)
		m := 2 * float64(int(f.n)+len(f.upd))
		f.work = float64(f.n) * m * m
		for _, k := range f.kids {
			kid := &s.fronts[k]
			f.work += kid.work
			kid.rel = make([]int32, len(kid.upd))
			at := int32(0)
			for i, q := range kid.upd {
				if q < end {
					kid.rel[i] = q - f.first
					continue
				}
				for f.upd[at] != q {
					at++
				}
				kid.rel[i] = f.n + at
			}
		}
		f.at = size
		size += 4 * int(f.n) * (int(f.n) + len(f.upd))
	}
	for t, tri := range tris {
		first := int32(math.MaxInt32)
		for _, v := range tri {
			if v >= 0 {
				first = min(first, pos[v])
			}
		}
		if first == math.MaxInt32 {
			continue
		}
		f := &s.fronts[frontOf[first]]
		f.elems = append(f.elems, int32(t))
		for k, v := range tri {
			s.place[t][k] = -1
			if v < 0 {
				continue
			}
			if p := pos[v]; p < f.first+f.n {
				s.place[t][k] = p - f.first
			} else {
				i, _ := slices.BinarySearch(f.upd, p)
				s.place[t][k] = f.n + int32(i)
			}
		}
	}
	s.l = make([]float64, size)
	s.tail = make([][]float64, len(s.fronts))
	return s
}

// Factor factors the matrix the triangles' elems add up to. An unknown whose pivot vanishes, as in a system that leaves it free, comes out as 0.
func (s *Solver) Factor(elems []Elem) {
	var tops []int32
	for i := range s.fronts {
		if s.fronts[i].root {
			tops = append(tops, int32(i))
		}
	}
	s.descend(tops, elems)
}

// descend factors the fronts in tops, which do not touch one another, and all below them.
func (s *Solver) descend(tops []int32, elems []Elem) {
	big := 0
	for _, i := range tops {
		if s.fronts[i].work > parallelWork {
			big++
		}
	}
	var wg sync.WaitGroup
	for _, i := range tops {
		one := func() {
			s.descend(s.fronts[i].kids, elems)
			s.eliminate(i, elems)
		}
		if big > 1 && s.fronts[i].work > parallelWork && runtime.GOMAXPROCS(0) > 1 {
			wg.Go(one)
		} else {
			one()
		}
	}
	wg.Wait()
}

// buffer returns n zeros.
func (s *Solver) buffer(n int) []float64 {
	if n == 0 {
		return nil
	}
	c := bits.Len(uint(n - 1))
	if b, ok := s.pools[c].Get().(*[]float64); ok {
		out := (*b)[:n]
		clear(out)
		return out
	}
	return make([]float64, n, 1<<c)
}

func (s *Solver) release(b []float64) {
	if cap(b) > 0 {
		s.pools[bits.Len(uint(cap(b)-1))].Put(&b)
	}
}

// eliminate assembles front fi from its triangles and what the fronts below left, and factors it.
func (s *Solver) eliminate(fi int32, elems []Elem) {
	f := &s.fronts[fi]
	n, u := int(f.n), len(f.upd)
	p, q := 2*n, 2*u
	l := s.l[f.at : f.at+p*(p+q)]
	clear(l)
	tail := s.buffer(q * q)
	// add adds a 2x2 block at the vertices r >= c of the front.
	add := func(r, c int32, a00, a01, a10, a11 float64) {
		if c < f.n {
			at := 2*int(r)*p + 2*int(c)
			l[at] += a00
			l[at+1] += a01
			l[at+p] += a10
			l[at+p+1] += a11
			return
		}
		at := 2*(int(r)-n)*q + 2*(int(c)-n)
		tail[at] += a00
		tail[at+1] += a01
		tail[at+q] += a10
		tail[at+q+1] += a11
	}
	for _, t := range f.elems {
		e, at := &elems[t], &s.place[t]
		for r := range 3 {
			for c := range r + 1 {
				if at[r] < 0 || at[c] < 0 {
					continue
				}
				r0, r1 := At(2*r, 2*c), At(2*r+1, 2*c)
				switch {
				case r == c:
					add(at[r], at[r], e[r0], 0, e[r1], e[r1+1])
				case at[r] >= at[c]:
					add(at[r], at[c], e[r0], e[r0+1], e[r1], e[r1+1])
				default:
					add(at[c], at[r], e[r0], e[r1], e[r0+1], e[r1+1])
				}
			}
		}
	}
	for _, k := range f.kids {
		kid := &s.fronts[k]
		b, w := s.tail[k], 2*len(kid.upd)
		for i, r := range kid.rel {
			r0, r1 := b[2*i*w:(2*i+1)*w], b[(2*i+1)*w:(2*i+2)*w]
			for j, c := range kid.rel[:i+1] {
				add(r, c, r0[2*j], r0[2*j+1], r1[2*j], r1[2*j+1])
			}
		}
		s.release(b)
		s.tail[k] = nil
	}
	cholesky(l, tail, p, q)
	s.tail[fi] = tail
}

// Solve solves for the right side b, two numbers per vertex, into x, with the matrix last factored. Vertices no triangle uses come out as 0.
func (s *Solver) Solve(b, x []float64) {
	y := s.x
	for i, v := range s.order {
		y[2*i], y[2*i+1] = b[2*v], b[2*v+1]
	}
	for fi := range s.fronts {
		f := &s.fronts[fi]
		p := 2 * int(f.n)
		l := s.l[f.at : f.at+p*(p+2*len(f.upd))]
		own := y[2*int(f.first) : 2*int(f.first)+p]
		for i := range own {
			row := l[i*p : i*p+p]
			own[i] = (own[i] - dot(row[:i], own[:i])) * row[i]
		}
		for i, q := range f.upd {
			at := (p + 2*i) * p
			y[2*q] -= dot(l[at:at+p], own)
			y[2*q+1] -= dot(l[at+p:at+2*p], own)
		}
	}
	for fi := len(s.fronts) - 1; fi >= 0; fi-- {
		f := &s.fronts[fi]
		p := 2 * int(f.n)
		l := s.l[f.at : f.at+p*(p+2*len(f.upd))]
		own := y[2*int(f.first) : 2*int(f.first)+p]
		for i, q := range f.upd {
			at := (p + 2*i) * p
			r0, r1 := l[at:at+p], l[at+p:at+2*p]
			y0, y1 := y[2*q], y[2*q+1]
			for j := range own {
				own[j] -= r0[j]*y0 + r1[j]*y1
			}
		}
		for i := p - 1; i >= 0; i-- {
			row := l[i*p : i*p+p]
			own[i] *= row[i]
			at := own[i]
			for j, a := range row[:i] {
				own[j] -= a * at
			}
		}
	}
	clear(x)
	for i, v := range s.order {
		x[2*v], x[2*v+1] = y[2*i], y[2*i+1]
	}
}

// Multiply sets y to the matrix of elems times x.
func (s *Solver) Multiply(elems []Elem, x, y []float64) {
	clear(y)
	for t, tri := range s.tris {
		var in, out [6]float64
		for k, v := range tri {
			if v >= 0 {
				in[2*k], in[2*k+1] = x[2*v], x[2*v+1]
			}
		}
		e := &elems[t]
		at := 0
		for r := range 6 {
			sum := 0.0
			for c := range r {
				sum += e[at] * in[c]
				out[c] += e[at] * in[r]
				at++
			}
			out[r] += sum + e[at]*in[r]
			at++
		}
		for k, v := range tri {
			if v >= 0 {
				y[2*v] += out[2*k]
				y[2*v+1] += out[2*k+1]
			}
		}
	}
}

// Refine solves the system of elems for b into x by conjugate gradients, preconditioned with the matrix last factored, which has to be near elems: exactly it to take the rounding out of a solution, or that of an earlier step of a Newton iteration. It starts from x, stops when the residual is below tol of b, and reports false when it does not get there in steps.
func (s *Solver) Refine(elems []Elem, b, x []float64, tol float64, steps int) bool {
	n := 2 * s.nv
	r, z, p, ap := make([]float64, n), make([]float64, n), make([]float64, n), make([]float64, n)
	s.Multiply(elems, x, ap)
	for i := range r {
		r[i] = b[i] - ap[i]
	}
	want := tol * math.Sqrt(dot(b, b))
	old := 0.0
	for step := 0; ; step++ {
		norm := math.Sqrt(dot(r, r))
		if norm <= want {
			return true
		}
		if step >= steps || math.IsNaN(norm) {
			return false
		}
		s.Solve(r, z)
		rz := dot(r, z)
		beta := 0.0
		if step > 0 {
			beta = rz / old
		}
		old = rz
		for i := range p {
			p[i] = z[i] + beta*p[i]
		}
		s.Multiply(elems, p, ap)
		pap := dot(p, ap)
		if !(pap > 0) {
			return false
		}
		alpha := rz / pap
		for i := range x {
			x[i] += alpha * p[i]
			r[i] -= alpha * ap[i]
		}
	}
}
