package scenelay

import (
	"math"
	"sync"
)

// lattice is a box of evenly spaced nodes that a garment's fields are sampled on once. Between the nodes a uniform cubic B-spline carries them, which bends evenly and never leaves the span of the 64 nodes about a point.
type lattice struct {
	org  Vec
	cell float64
	n    [3]int
}

// newLattice spans lo to hi with cells of side cell, or larger ones when that takes more than most nodes, and two more nodes all round.
func newLattice(lo, hi Vec, cell float64, most int) lattice {
	for {
		l := lattice{cell: cell}
		total := 1
		for k := range 3 {
			l.org[k] = lo[k] - 2*cell
			l.n[k] = int(math.Ceil((hi[k]-lo[k])/cell)) + 5
			total *= l.n[k]
		}
		if total <= most {
			return l
		}
		cell *= 1.05
	}
}

func (l *lattice) size() int { return l.n[0] * l.n[1] * l.n[2] }

func (l *lattice) at(x, y, z int) int { return (z*l.n[1]+y)*l.n[0] + x }

func (l *lattice) node(x, y, z int) Vec {
	return Vec{l.org[0] + float64(float64(x)*l.cell), l.org[1] + float64(float64(y)*l.cell), l.org[2] + float64(float64(z)*l.cell)}
}

// each calls f for every node. Each z slice is its own goroutine's, writing only its own nodes, so what it fills is the same however they are scheduled.
func (l *lattice) each(f func(i, x, y, z int)) {
	var wg sync.WaitGroup
	for z := range l.n[2] {
		wg.Go(func() {
			for y := range l.n[1] {
				for x := range l.n[0] {
					f(l.at(x, y, z), x, y, z)
				}
			}
		})
	}
	wg.Wait()
}

// fill is a field sampled at every node.
func (l *lattice) fill(f func(i int, p Vec) float64) []float32 {
	out := make([]float32, l.size())
	l.each(func(i, x, y, z int) { out[i] = float32(f(i, l.node(x, y, z))) })
	return out
}

// slope is the gradient of a at the node, by its neighbours.
func (l *lattice) slope(a []float32, x, y, z int) Vec {
	d := func(k, x, y, z, step int) float64 {
		c := [3]int{x, y, z}[k]
		lo, hi := max(c-1, 0), min(c+1, l.n[k]-1)
		i := l.at(x, y, z)
		return float64(a[i+(hi-c)*step]-a[i-(c-lo)*step]) / (float64(hi-lo) * l.cell)
	}
	return Vec{d(0, x, y, z, 1), d(1, x, y, z, l.n[0]), d(2, x, y, z, l.n[0]*l.n[1])}
}

// blur averages a with its neighbours, passes times, by the binomial weights 1 2 1 along each axis.
func (l *lattice) blur(a []float32, passes int) []float32 {
	out := a
	steps := [3]int{1, l.n[0], l.n[0] * l.n[1]}
	for range passes {
		for k := range 3 {
			in := out
			out = make([]float32, len(a))
			l.each(func(i, x, y, z int) {
				c := [3]int{x, y, z}[k]
				lo, hi := i, i
				if c > 0 {
					lo -= steps[k]
				}
				if c < l.n[k]-1 {
					hi += steps[k]
				}
				out[i] = .25*in[lo] + .5*in[i] + .25*in[hi]
			})
		}
	}
	return out
}

// place is where a point lies among the nodes: the first of the 4 nodes it reads along each axis and their weights.
type place struct {
	at [3]int
	w  [3][4]float64
}

// find places p, reporting false outside the nodes that have all their neighbours.
func (l *lattice) find(p Vec) (pl place, ok bool) {
	for k := range 3 {
		t := (p[k] - l.org[k]) / l.cell
		if !(t >= 1) || t >= float64(l.n[k]-2) {
			return pl, false
		}
		i := math.Floor(t)
		t -= i
		u := 1 - t
		pl.at[k] = int(i) - 1
		pl.w[k] = [4]float64{u * u * u / 6, (3*t*t*t - 6*t*t + 4) / 6, (3*u*u*u - 6*u*u + 4) / 6, t * t * t / 6}
	}
	return pl, true
}

// read is the field a at pl.
func (l *lattice) read(a []float32, pl *place) float64 {
	sum := 0.0
	for z := range 4 {
		sy := 0.0
		for y := range 4 {
			i := l.at(pl.at[0], pl.at[1]+y, pl.at[2]+z)
			r := a[i : i+4 : i+4]
			sy += pl.w[1][y] * (float64(pl.w[0][0]*float64(r[0])) + float64(pl.w[0][1]*float64(r[1])) + float64(pl.w[0][2]*float64(r[2])) + float64(pl.w[0][3]*float64(r[3])))
		}
		sum += pl.w[2][z] * sy
	}
	return sum
}

// value is the field a at p, clamped to the nodes.
func (l *lattice) value(a []float32, p Vec) float64 {
	for k := range 3 {
		p[k] = min(max(p[k], l.org[k]+l.cell*1.0001), l.org[k]+(float64(l.n[k])-2.0001)*l.cell)
	}
	pl, _ := l.find(p)
	return l.read(a, &pl)
}

// spans are the least and the greatest of a over the 4 nodes along each axis that a point in each cell reads, and the steepest a gets in the cell. Cell i runs from node i to the next.
func (l *lattice) spans(a []float32) (lo, hi, steep []float32) {
	steps := [3]int{1, l.n[0], l.n[0] * l.n[1]}
	window := func(in []float32, k, from, to int, pick func(a, b float32) float32) []float32 {
		out := make([]float32, len(in))
		l.each(func(i, x, y, z int) {
			c := [3]int{x, y, z}[k]
			v := in[i]
			for d := from; d <= to; d++ {
				if c+d >= 0 && c+d < l.n[k] {
					v = pick(v, in[i+d*steps[k]])
				}
			}
			out[i] = v
		})
		return out
	}
	least := func(a, b float32) float32 { return min(a, b) }
	most := func(a, b float32) float32 { return max(a, b) }
	lo, hi = a, a
	for k := range 3 {
		lo, hi = window(lo, k, -1, 2, least), window(hi, k, -1, 2, most)
	}
	sum := make([]float32, len(a))
	for k := range 3 {
		d := make([]float32, len(a))
		l.each(func(i, x, y, z int) {
			if [3]int{x, y, z}[k] < l.n[k]-1 {
				d[i] = float32(math.Abs(float64(a[i+steps[k]]-a[i])) / l.cell)
			}
		})
		for j := range 3 {
			if j == k {
				d = window(d, j, -1, 1, most)
			} else {
				d = window(d, j, -1, 2, most)
			}
		}
		for i := range sum {
			sum[i] += d[i] * d[i]
		}
	}
	for i := range sum {
		sum[i] = float32(math.Sqrt(float64(sum[i])))
	}
	return lo, hi, sum
}

// pyramid holds the least of lo and the greatest of hi and steep over blocks of cells, each level's twice as wide as the one below.
type pyramid struct {
	n             [][3]int
	lo, hi, steep [][]float32
}

func newPyramid(n [3]int, lo, hi, steep []float32) *pyramid {
	p := &pyramid{n: [][3]int{n}, lo: [][]float32{lo}, hi: [][]float32{hi}, steep: [][]float32{steep}}
	for n != [3]int{1, 1, 1} {
		k := len(p.n) - 1
		m := [3]int{(n[0] + 1) / 2, (n[1] + 1) / 2, (n[2] + 1) / 2}
		size := m[0] * m[1] * m[2]
		l, h, s := make([]float32, size), make([]float32, size), make([]float32, size)
		for i := range l {
			l[i], h[i] = float32(math.Inf(1)), float32(math.Inf(-1))
		}
		for z := range n[2] {
			for y := range n[1] {
				for x := range n[0] {
					i, j := (z*n[1]+y)*n[0]+x, (z/2*m[1]+y/2)*m[0]+x/2
					l[j], h[j], s[j] = min(l[j], p.lo[k][i]), max(h[j], p.hi[k][i]), max(s[j], p.steep[k][i])
				}
			}
		}
		p.n, p.lo, p.hi, p.steep = append(p.n, m), append(p.lo, l), append(p.hi, h), append(p.steep, s)
		n = m
	}
	return p
}

// over reads the blocks that hold cells a to b.
func (p *pyramid) over(a, b [3]int) (lo, hi, steep float64) {
	k := 0
	for {
		wide := 0
		for j := range 3 {
			wide = max(wide, b[j]>>k-a[j]>>k)
		}
		if wide <= 2 || k == len(p.n)-1 {
			break
		}
		k++
	}
	lo, hi = math.Inf(1), math.Inf(-1)
	n := p.n[k]
	for z := a[2] >> k; z <= b[2]>>k; z++ {
		for y := a[1] >> k; y <= b[1]>>k; y++ {
			for x := a[0] >> k; x <= b[0]>>k; x++ {
				i := (z*n[1]+y)*n[0] + x
				lo, hi, steep = min(lo, float64(p.lo[k][i])), max(hi, float64(p.hi[k][i])), max(steep, float64(p.steep[k][i]))
			}
		}
	}
	return lo, hi, steep
}
