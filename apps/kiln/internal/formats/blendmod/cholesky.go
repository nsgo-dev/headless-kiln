package blendmod

import (
	"math"
	"slices"
)

// envelopeCholesky is the Cholesky factor of a symmetric positive definite sparse matrix, its rows and columns renumbered by reverse Cuthill-McKee to keep the nonzeros near the diagonal, each row of the factor stored from its first nonzero column to the diagonal.
type envelopeCholesky struct {
	order []int       // order[k] is the original index of row k
	first []int       // the first stored column of each row
	rows  [][]float64 // row k's entries from column first[k] to k
}

// cholesky factors s, which must be symmetric; false when it is not positive definite, as when part of the matrix's graph is held by nothing.
func cholesky(s *sparseSystem) (*envelopeCholesky, bool) {
	n := len(s.diag)
	order := cuthillMcKee(s)
	pos := make([]int, n)
	for k, i := range order {
		pos[i] = k
	}
	c := &envelopeCholesky{order: order, first: make([]int, n), rows: make([][]float64, n)}
	for k, i := range order {
		f := k
		for _, e := range s.rows[i] {
			f = min(f, pos[e.col])
		}
		c.first[k] = f
		row := make([]float64, k-f+1)
		row[k-f] = s.diag[i]
		for _, e := range s.rows[i] {
			if p := pos[e.col]; p < k {
				row[p-f] += e.w
			}
		}
		c.rows[k] = row
	}
	for k := range n {
		f, row := c.first[k], c.rows[k]
		for j := f; j < k; j++ {
			fj, rj := c.first[j], c.rows[j]
			lo := max(f, fj)
			sum := row[j-f]
			for q := lo; q < j; q++ {
				sum -= row[q-f] * rj[q-fj]
			}
			row[j-f] = sum / rj[j-fj]
		}
		d := row[k-f]
		for q := f; q < k; q++ {
			d -= row[q-f] * row[q-f]
		}
		if !(d > 1e-12*s.diag[order[k]]) {
			return nil, false
		}
		row[k-f] = math.Sqrt(d)
	}
	return c, true
}

// solve returns x with the factored matrix times x equal to b.
func (c *envelopeCholesky) solve(b []float64) []float64 {
	n := len(b)
	y := make([]float64, n)
	for k, i := range c.order {
		y[k] = b[i]
	}
	for k := range n {
		f, row := c.first[k], c.rows[k]
		v := y[k]
		for q := f; q < k; q++ {
			v -= row[q-f] * y[q]
		}
		y[k] = v / row[k-f]
	}
	for k := n - 1; k >= 0; k-- {
		f, row := c.first[k], c.rows[k]
		y[k] /= row[k-f]
		for q := f; q < k; q++ {
			y[q] -= row[q-f] * y[k]
		}
	}
	x := make([]float64, n)
	for k, i := range c.order {
		x[i] = y[k]
	}
	return x
}

// cuthillMcKee orders s's rows by reverse Cuthill-McKee: breadth first through the matrix's graph from a vertex of least degree in each part, neighbours by rising degree then index, the whole order reversed.
func cuthillMcKee(s *sparseSystem) []int {
	n := len(s.diag)
	seen := make([]bool, n)
	starts := make([]int, n)
	for i := range starts {
		starts[i] = i
	}
	degree := func(i int) int { return len(s.rows[i]) }
	slices.SortStableFunc(starts, func(a, b int) int { return degree(a) - degree(b) })
	order := make([]int, 0, n)
	var next []int
	for _, st := range starts {
		if seen[st] {
			continue
		}
		seen[st] = true
		order = append(order, st)
		for head := len(order) - 1; head < len(order); head++ {
			next = next[:0]
			for _, e := range s.rows[order[head]] {
				if j := int(e.col); !seen[j] {
					seen[j] = true
					next = append(next, j)
				}
			}
			slices.SortFunc(next, func(a, b int) int {
				if d := degree(a) - degree(b); d != 0 {
					return d
				}
				return a - b
			})
			order = append(order, next...)
		}
	}
	slices.Reverse(order)
	return order
}
