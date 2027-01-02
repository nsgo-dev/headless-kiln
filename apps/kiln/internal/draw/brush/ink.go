package brush

import "math"

// Ink is what strokes leave on the writing plane.
type Ink struct {
	Marks []Mark
	// Pool is how wide the ink fills the corner between two strokes that meet.
	Pool float64
}

// Add lays marks over what is there.
func (k *Ink) Add(ms ...Mark) {
	for _, m := range ms {
		m.bounds()
		k.Marks = append(k.Marks, m)
	}
}

// Bounds are the corners of the box around the ink.
func (k *Ink) Bounds() (lo, hi Pt) {
	lo, hi = Pt{math.Inf(1), math.Inf(1)}, Pt{math.Inf(-1), math.Inf(-1)}
	for _, m := range k.Marks {
		lo = Pt{min(lo.X, m.lo.X), min(lo.Y, m.lo.Y)}
		hi = Pt{max(hi.X, m.hi.X), max(hi.Y, m.hi.Y)}
	}
	return lo, hi
}

// dist is how far p lies outside the mark, negative within, with where along the stroke that is and how far to its side, 1 at the edge.
func (m *Mark) dist(p Pt) (d, at, side float64) {
	if m.form != nil {
		return m.form.dist(p)
	}
	d = math.Inf(1)
	// Each end is cut on its own, so that its cut leaves alone what of the stroke comes past it.
	var ends [2]float64
	for i := range ends {
		ends[i] = math.Inf(1)
	}
	l := m.At[len(m.At)-1]
	near := math.Inf(1)
	for i := 1; i < len(m.Pts); i++ {
		a, b := m.Pts[i-1], m.Pts[i]
		ab, ap := b.sub(a), p.sub(a)
		t := 0.0
		if l := ab.X*ab.X + ab.Y*ab.Y; l > 0 {
			t = min(max((ap.X*ab.X+ap.Y*ab.Y)/l, 0), 1)
		}
		r := lerp(m.R[i-1], m.R[i], t)
		e := ap.sub(ab.mul(t)).len() - r
		if e < near {
			near, at = e, lerp(m.At[i-1], m.At[i], t)
			side = (ab.X*ap.Y - ab.Y*ap.X) / max(ab.len(), 1e-9) / max(r, 1e-9)
		}
		switch {
		case m.cuts[0] != nil && m.At[i] < 1.5*m.R[0] && m.At[i] < l/2:
			ends[0] = min(ends[0], e)
		case m.cuts[1] != nil && m.At[i-1] > l-2.8*m.R[len(m.R)-1] && m.At[i-1] > l/2:
			ends[1] = min(ends[1], e)
		default:
			d = min(d, e)
		}
	}
	for i, c := range m.cuts {
		if c == nil {
			continue
		}
		e, f := ends[i], (p.X-c.p.X)*c.n.X+(p.Y-c.p.Y)*c.n.Y
		if h := .5*m.R[0] - math.Abs(e-f); h > 0 {
			e = max(e, f) + h*h/(2*m.R[0])
		} else {
			e = max(e, f)
		}
		d = min(d, e)
	}
	return d, at, side
}

// Dist is how far p lies from the ink, negative within it; beyond far it is only known to be more than that.
func (k *Ink) Dist(p Pt, far float64) float64 {
	d := math.Inf(1)
	for i := range k.Marks {
		m := &k.Marks[i]
		if p.X < m.lo.X-far || p.X > m.hi.X+far || p.Y < m.lo.Y-far || p.Y > m.hi.Y+far {
			continue
		}
		e, _, _ := m.dist(p)
		if h := k.Pool - math.Abs(d-e); h > 0 {
			d = min(d, e) - h*h/(4*k.Pool)
		} else {
			d = min(d, e)
		}
	}
	return d
}

// Outlines are the closed edges of the ink, its outer ones clockwise and its holes counter-clockwise, drawn on a grid of cell and simplified within tol.
func (k *Ink) Outlines(cell, tol float64) [][]Pt {
	lo, hi := k.Bounds()
	if len(k.Marks) == 0 {
		return nil
	}
	x0, y0 := lo.X-1.5*cell, lo.Y-1.5*cell
	nx, ny := int(math.Ceil((hi.X+1.5*cell-x0)/cell))+1, int(math.Ceil((hi.Y+1.5*cell-y0)/cell))+1
	f := make([]float64, nx*ny)
	for j := range ny {
		for i := range nx {
			v := k.Dist(Pt{x0 + float64(i)*cell, y0 + float64(j)*cell}, 2*cell)
			if v == 0 {
				v = 1e-12
			}
			f[j*nx+i] = min(v, 2*cell)
		}
	}
	// An edge of the grid is its lower node twice over, plus one when it goes up.
	next := map[int]int{}
	at := func(e int) Pt {
		n := e / 2
		i, j := n%nx, n/nx
		m := n + 1
		if e%2 == 1 {
			m = n + nx
		}
		t := f[n] / (f[n] - f[m])
		p := Pt{x0 + float64(i)*cell, y0 + float64(j)*cell}
		if e%2 == 1 {
			p.Y += t * cell
		} else {
			p.X += t * cell
		}
		return p
	}
	var starts []int
	for j := range ny - 1 {
		for i := range nx - 1 {
			n := j*nx + i
			in := [4]bool{f[n] < 0, f[n+1] < 0, f[n+nx+1] < 0, f[n+nx] < 0}
			edge := [4]int{2 * n, 2*(n+1) + 1, 2 * (n + nx), 2*n + 1}
			// Going round the cell counter-clockwise, the outline leaves through the edge where the ink starts and enters where it ends.
			var from, to []int
			for c := range 4 {
				switch a, b := in[c], in[(c+1)%4]; {
				case a && !b:
					from = append(from, c)
				case !a && b:
					to = append(to, c)
				}
			}
			switch len(from) {
			case 1:
				next[edge[to[0]]] = edge[from[0]]
				starts = append(starts, edge[to[0]])
			case 2:
				joined := f[n]+f[n+1]+f[n+nx]+f[n+nx+1] < 0
				for _, a := range to {
					// Apart, the outline cuts off the one corner with ink after the edge; joined, it goes round the corner without.
					b := (a + 1) % 4
					if joined {
						b = (a + 3) % 4
					}
					next[edge[a]] = edge[b]
					starts = append(starts, edge[a])
				}
			}
		}
	}
	var out [][]Pt
	done := map[int]bool{}
	for _, s := range starts {
		if done[s] {
			continue
		}
		var loop []Pt
		for e := s; !done[e]; e = next[e] {
			done[e] = true
			loop = append(loop, at(e))
		}
		if loop = simplify(loop, tol); len(loop) >= 3 {
			out = append(out, loop)
		}
	}
	return out
}

// simplify leaves out the points of a closed loop that lie within tol of the line without them.
func simplify(l []Pt, tol float64) []Pt {
	if len(l) < 4 {
		return l
	}
	far, a := 0.0, 0
	for i, p := range l {
		if d := p.sub(l[0]).len(); d > far {
			far, a = d, i
		}
	}
	keep := make([]bool, len(l)+1)
	keep[0], keep[a], keep[len(l)] = true, true, true
	ring := append(append([]Pt(nil), l...), l[0])
	var cut func(i, j int)
	cut = func(i, j int) {
		if j <= i+1 {
			return
		}
		ab := ring[j].sub(ring[i])
		n := ab.len()
		worst, at := tol, -1
		for k := i + 1; k < j; k++ {
			ap := ring[k].sub(ring[i])
			d := ap.len()
			if n > 0 {
				d = math.Abs(ab.X*ap.Y-ab.Y*ap.X) / n
			}
			if d > worst {
				worst, at = d, k
			}
		}
		if at >= 0 {
			keep[at] = true
			cut(i, at)
			cut(at, j)
		}
	}
	cut(0, a)
	cut(a, len(l))
	var out []Pt
	for i := range l {
		if keep[i] {
			out = append(out, l[i])
		}
	}
	return out
}
