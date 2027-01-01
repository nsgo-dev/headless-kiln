package sceneboids

import (
	"math"
	"runtime"
	"sync"
	"sync/atomic"
)

// The pressure of a liquid is a 7-point Poisson system over its cells alone. Conjugate gradients solve it, preconditioned by one V-cycle of a multigrid whose coarse cells join 2x2x2 fine ones (Braess, "Towards Algebraic Multigrid for Elliptic Problems of Second Order", 1995), so the iterations stay about as many however fine the grid is. Every loop either writes only its own cells or adds up blocks of fixed size, so the result does not depend on how many cores run it.
const (
	// pressureOver scales a coarse level's correction: joining cells makes the coarse operator twice as stiff as the one it stands for.
	pressureOver = 1.8
	// pressureCoarsest is the most cells the coarsest level may have.
	pressureCoarsest   = 48
	pressureSweeps     = 2
	pressureLastSweeps = 12
	// pressureTolerance is the largest residual left, as a share of the largest at the start.
	pressureTolerance     = 1e-5
	pressureMaxIterations = 100
	// pressureBlock is how many cells one task of a loop takes.
	pressureBlock = 8192
)

// parallelBlocks runs fn on every block of size items of [0, n), in no particular order, block b covering [b*size, min((b+1)*size, n)).
func parallelBlocks(n, size int, fn func(b, lo, hi int)) {
	blocks := (n + size - 1) / size
	workers := min(runtime.GOMAXPROCS(0), blocks)
	if workers <= 1 {
		for b := range blocks {
			fn(b, b*size, min((b+1)*size, n))
		}
		return
	}
	var next atomic.Int64
	var wg sync.WaitGroup
	for range workers {
		wg.Go(func() {
			for {
				b := int(next.Add(1)) - 1
				if b >= blocks {
					return
				}
				fn(b, b*size, min((b+1)*size, n))
			}
		})
	}
	wg.Wait()
}

// pressureLevel is one grid of the multigrid: its cells numbered the even ones first, then the odd ones, each in z, y, x order, so the neighbours of one kind are all of the other.
type pressureLevel struct {
	dim    [3]int
	n, red int
	// cells are the grid indices of the cells, layers the first cell of each kind in each z layer, with one entry more for the end.
	cells  []int32
	layers [2][]int32
	// index is the number of every grid cell, -1 outside the system.
	index []int32
	// near holds each cell's neighbours at -x, +x, -y, +y, -z and +z, n for none, and weight how strongly it is tied to each, nil for 1.
	near   [][6]int32
	weight [][6]float32
	// diag is the diagonal and inv its inverse.
	diag, inv []float32
	// up is each cell's number on the next coarser level.
	up []int32
	// x and b have one zero entry more, which stands for the neighbours that are not there.
	x, b, r []float32
}

// numberCells gives every cell of the grid that in holds its number and lists them.
func (l *pressureLevel) numberCells(in func(c int) bool) {
	nx, ny, nz := l.dim[0], l.dim[1], l.dim[2]
	l.index = make([]int32, nx*ny*nz)
	for kind := range l.layers {
		l.layers[kind] = make([]int32, nz+1)
	}
	parallelBlocks(nz, 1, func(_, k, _ int) {
		for j := range ny {
			for i := range nx {
				if c := i + nx*(j+ny*k); in(c) {
					l.layers[(i+j+k)&1][k+1]++
				}
			}
		}
	})
	var n int32
	for kind := range l.layers {
		l.layers[kind][0] = n
		for k := range nz {
			n += l.layers[kind][k+1]
			l.layers[kind][k+1] = n
		}
		if kind == 0 {
			l.red = int(n)
		}
	}
	l.n = int(n)
	l.cells = make([]int32, n)
	parallelBlocks(nz, 1, func(_, k, _ int) {
		at := [2]int32{l.layers[0][k], l.layers[1][k]}
		for j := range ny {
			for i := range nx {
				c := i + nx*(j+ny*k)
				if !in(c) {
					l.index[c] = -1
					continue
				}
				kind := (i + j + k) & 1
				l.index[c] = at[kind]
				l.cells[at[kind]] = int32(c)
				at[kind]++
			}
		}
	})
	l.near = make([][6]int32, n)
	l.diag, l.inv = make([]float32, n), make([]float32, n)
	l.x, l.b, l.r = make([]float32, n+1), make([]float32, n+1), make([]float32, n+1)
}

// place is the grid position of grid cell c.
func (l *pressureLevel) place(c int) (i, j, k int) {
	return c % l.dim[0], c / l.dim[0] % l.dim[1], c / (l.dim[0] * l.dim[1])
}

// joinNeighbours ties every cell to those beside it.
func (l *pressureLevel) joinNeighbours() {
	nx, nxy := l.dim[0], l.dim[0]*l.dim[1]
	none := int32(l.n)
	parallelBlocks(l.n, pressureBlock, func(_, lo, hi int) {
		for a := lo; a < hi; a++ {
			c := int(l.cells[a])
			i, j, k := l.place(c)
			nb := [6]int32{none, none, none, none, none, none}
			set := func(d int, ok bool, c int) {
				if ok && l.index[c] >= 0 {
					nb[d] = l.index[c]
				}
			}
			set(0, i > 0, c-1)
			set(1, i < nx-1, c+1)
			set(2, j > 0, c-nx)
			set(3, j < l.dim[1]-1, c+nx)
			set(4, k > 0, c-nxy)
			set(5, k < l.dim[2]-1, c+nxy)
			l.near[a] = nb
		}
	})
}

// coarser is the next level: its cells join 2x2x2 cells of l, and its operator is l's summed over them.
func (l *pressureLevel) coarser() *pressureLevel {
	p := &pressureLevel{}
	for c := range 3 {
		p.dim[c] = (l.dim[c] + 1) / 2
	}
	parent := func(c int) int {
		i, j, k := l.place(c)
		return i/2 + p.dim[0]*(j/2+p.dim[1]*(k/2))
	}
	held := make([]bool, p.dim[0]*p.dim[1]*p.dim[2])
	// Two layers of l lie in one of p, so the tasks share no cell of p.
	eachLayer := func(fn func(a int32)) {
		parallelBlocks(p.dim[2], 1, func(_, kk, _ int) {
			for k := 2 * kk; k < min(2*kk+2, l.dim[2]); k++ {
				for kind := range l.layers {
					for a := l.layers[kind][k]; a < l.layers[kind][k+1]; a++ {
						fn(a)
					}
				}
			}
		})
	}
	eachLayer(func(a int32) { held[parent(int(l.cells[a]))] = true })
	p.numberCells(func(c int) bool { return held[c] })
	p.weight = make([][6]float32, p.n)
	for a := range p.near {
		p.near[a] = [6]int32{int32(p.n), int32(p.n), int32(p.n), int32(p.n), int32(p.n), int32(p.n)}
	}
	l.up = make([]int32, l.n)
	parallelBlocks(l.n, pressureBlock, func(_, lo, hi int) {
		for a := lo; a < hi; a++ {
			l.up[a] = p.index[parent(int(l.cells[a]))]
		}
	})
	eachLayer(func(a int32) {
		q := l.up[a]
		p.diag[q] += l.diag[a]
		for d, b := range l.near[a] {
			if int(b) == l.n {
				continue
			}
			w := float32(1)
			if l.weight != nil {
				w = l.weight[a][d]
			}
			if o := l.up[b]; o == q {
				p.diag[q] -= w
			} else {
				p.near[q][d] = o
				p.weight[q][d] += w
			}
		}
	})
	p.invert()
	return p
}

// invert fills inv. A cell whose surroundings are all its own, a body of liquid without a free surface, keeps a small diagonal.
func (l *pressureLevel) invert() {
	for a, d := range l.diag {
		if d > 1e-4 {
			l.inv[a] = 1 / d
		}
	}
}

// relax runs one Gauss-Seidel sweep over the cells of one kind.
func (l *pressureLevel) relax(kind int) {
	from, to := 0, l.red
	if kind == 1 {
		from, to = l.red, l.n
	}
	x, b := l.x, l.b
	parallelBlocks(to-from, pressureBlock, func(_, lo, hi int) {
		for a := from + lo; a < from+hi; a++ {
			nb := &l.near[a]
			var s float32
			if l.weight == nil {
				s = x[nb[0]] + x[nb[1]] + x[nb[2]] + x[nb[3]] + x[nb[4]] + x[nb[5]]
			} else {
				w := &l.weight[a]
				s = w[0]*x[nb[0]] + w[1]*x[nb[1]] + w[2]*x[nb[2]] + w[3]*x[nb[3]] + w[4]*x[nb[4]] + w[5]*x[nb[5]]
			}
			x[a] = (b[a] + s) * l.inv[a]
		}
	})
}

// residual fills r with b less the operator on x.
func (l *pressureLevel) residual() {
	x := l.x
	parallelBlocks(l.n, pressureBlock, func(_, lo, hi int) {
		for a := lo; a < hi; a++ {
			nb := &l.near[a]
			var s float32
			if l.weight == nil {
				s = x[nb[0]] + x[nb[1]] + x[nb[2]] + x[nb[3]] + x[nb[4]] + x[nb[5]]
			} else {
				w := &l.weight[a]
				s = w[0]*x[nb[0]] + w[1]*x[nb[1]] + w[2]*x[nb[2]] + w[3]*x[nb[3]] + w[4]*x[nb[4]] + w[5]*x[nb[5]]
			}
			l.r[a] = l.b[a] + s - l.diag[a]*x[a]
		}
	})
}

// liquidPressure is the system of one step.
type liquidPressure struct {
	levels []*pressureLevel
}

// newLiquidPressure is the system over the cells of a grid of dim cells that in holds, with the diagonal diag gives each grid cell.
func newLiquidPressure(dim [3]int, in func(c int) bool, diag func(i, j, k int) float32) *liquidPressure {
	l := &pressureLevel{dim: dim}
	l.numberCells(in)
	l.joinNeighbours()
	parallelBlocks(l.n, pressureBlock, func(_, lo, hi int) {
		for a := lo; a < hi; a++ {
			l.diag[a] = diag(l.place(int(l.cells[a])))
		}
	})
	l.invert()
	p := &liquidPressure{levels: []*pressureLevel{l}}
	for l.n > pressureCoarsest && max(l.dim[0], l.dim[1], l.dim[2]) > 2 {
		l = l.coarser()
		p.levels = append(p.levels, l)
	}
	return p
}

// cycle solves the system roughly for r into z by one symmetric V-cycle.
func (p *liquidPressure) cycle(r, z []float64) {
	top := p.levels[0]
	parallelBlocks(top.n, pressureBlock, func(_, lo, hi int) {
		for a := lo; a < hi; a++ {
			top.b[a] = float32(r[a])
		}
	})
	p.descend(0)
	parallelBlocks(top.n, pressureBlock, func(_, lo, hi int) {
		for a := lo; a < hi; a++ {
			z[a] = float64(top.x[a])
		}
	})
}

func (p *liquidPressure) descend(at int) {
	l := p.levels[at]
	clear(l.x)
	if at == len(p.levels)-1 {
		for range pressureLastSweeps {
			l.relax(0)
			l.relax(1)
		}
		for range pressureLastSweeps {
			l.relax(1)
			l.relax(0)
		}
		return
	}
	for range pressureSweeps {
		l.relax(0)
		l.relax(1)
	}
	l.residual()
	q := p.levels[at+1]
	clear(q.b)
	parallelBlocks(q.dim[2], 1, func(_, kk, _ int) {
		for k := 2 * kk; k < min(2*kk+2, l.dim[2]); k++ {
			for kind := range l.layers {
				for a := l.layers[kind][k]; a < l.layers[kind][k+1]; a++ {
					q.b[l.up[a]] += l.r[a]
				}
			}
		}
	})
	p.descend(at + 1)
	parallelBlocks(l.n, pressureBlock, func(_, lo, hi int) {
		for a := lo; a < hi; a++ {
			l.x[a] += pressureOver * q.x[l.up[a]]
		}
	})
	for range pressureSweeps {
		l.relax(1)
		l.relax(0)
	}
}

// blockSum adds up fn over blocks of [0, n), whose own sums it adds in order.
func blockSum(n int, fn func(lo, hi int) float64) float64 {
	sums := make([]float64, (n+pressureBlock-1)/pressureBlock)
	parallelBlocks(n, pressureBlock, func(b, lo, hi int) { sums[b] = fn(lo, hi) })
	var t float64
	for _, v := range sums {
		t += v
	}
	return t
}

// blockMax is the largest magnitude in v.
func blockMax(v []float64) float64 {
	tops := make([]float64, (len(v)+pressureBlock-1)/pressureBlock)
	parallelBlocks(len(v), pressureBlock, func(b, lo, hi int) {
		var t float64
		for _, x := range v[lo:hi] {
			t = max(t, math.Abs(x))
		}
		tops[b] = t
	})
	var t float64
	for _, v := range tops {
		t = max(t, v)
	}
	return t
}

// solve returns the pressure of every cell of the finest level for the right-hand side b by cell, which it overwrites, and the iterations it took.
func (p *liquidPressure) solve(b []float64) ([]float64, int) {
	l := p.levels[0]
	n := l.n
	x := make([]float64, n+1)
	sealed := true
	for a := range n {
		free := l.diag[a]
		for _, nb := range l.near[a] {
			if int(nb) < n {
				free--
			}
		}
		if free > 0 {
			sealed = false
			break
		}
	}
	if sealed {
		// Liquid that fills its room has no surface to give way to, so only the differences of its pressure count.
		mean := blockSum(n, func(lo, hi int) float64 {
			var t float64
			for _, v := range b[lo:hi] {
				t += v
			}
			return t
		}) / float64(max(n, 1))
		for a := range b {
			b[a] -= mean
		}
	}
	r := b
	start := blockMax(r)
	if start == 0 {
		return x, 0
	}
	z, as := make([]float64, n), make([]float64, n)
	dir := make([]float64, n+1)
	last := make([]float64, n)
	p.cycle(r, z)
	copy(dir, z)
	dot := func(a, b []float64) float64 {
		return blockSum(n, func(lo, hi int) float64 {
			var t float64
			for i := lo; i < hi; i++ {
				t += a[i] * b[i]
			}
			return t
		})
	}
	rz := dot(r, z)
	for it := 1; ; it++ {
		parallelBlocks(n, pressureBlock, func(_, lo, hi int) {
			for a := lo; a < hi; a++ {
				nb := &l.near[a]
				as[a] = float64(l.diag[a])*dir[a] - (dir[nb[0]] + dir[nb[1]] + dir[nb[2]] + dir[nb[3]] + dir[nb[4]] + dir[nb[5]])
			}
		})
		den := dot(dir[:n], as)
		if !(den > 0) {
			return x, it
		}
		alpha := rz / den
		copy(last, r)
		parallelBlocks(n, pressureBlock, func(_, lo, hi int) {
			for a := lo; a < hi; a++ {
				x[a] += alpha * dir[a]
				r[a] -= alpha * as[a]
			}
		})
		if it == pressureMaxIterations || blockMax(r) <= pressureTolerance*start {
			return x, it
		}
		p.cycle(r, z)
		// The cycle rounds to float32, so the new direction is made conjugate by what the residual changed (Polak and Ribière).
		next := blockSum(n, func(lo, hi int) float64 {
			var t float64
			for i := lo; i < hi; i++ {
				t += z[i] * (r[i] - last[i])
			}
			return t
		})
		beta := next / rz
		rz = dot(r, z)
		parallelBlocks(n, pressureBlock, func(_, lo, hi int) {
			for a := lo; a < hi; a++ {
				dir[a] = z[a] + beta*dir[a]
			}
		})
	}
}
