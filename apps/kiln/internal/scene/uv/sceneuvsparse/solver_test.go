package sceneuvsparse

import (
	"fmt"
	"math"
	"runtime"
	"testing"
)

// gridTris is a cols x rows grid of vertices cut into triangles.
func gridTris(cols, rows int) (int, [][3]int32) {
	var tris [][3]int32
	for r := range rows - 1 {
		for c := range cols - 1 {
			a := int32(r*cols + c)
			b, d, e := a+1, a+int32(cols), a+int32(cols)+1
			tris = append(tris, [3]int32{a, b, e}, [3]int32{a, e, d})
		}
	}
	return cols * rows, tris
}

// randomElems is a positive definite block per triangle, G Gᵀ of six rows of four numbers and a little on the diagonal.
func randomElems(n int, seed uint64) []Elem {
	next := func() float64 {
		seed = seed*6364136223846793005 + 1442695040888963407
		return float64(seed>>33)/(1<<30) - 1
	}
	out := make([]Elem, n)
	for t := range out {
		var g [6][4]float64
		for r := range g {
			for c := range g[r] {
				g[r][c] = next()
			}
		}
		for r := range 6 {
			for c := range r + 1 {
				for k := range 4 {
					out[t][At(r, c)] += g[r][k] * g[c][k]
				}
				if r == c {
					out[t][At(r, c)] += 1e-3
				}
			}
		}
	}
	return out
}

func residual(s *Solver, elems []Elem, x, b []float64) float64 {
	y := make([]float64, len(b))
	s.Multiply(elems, x, y)
	worst := 0.0
	for i := range b {
		worst = max(worst, math.Abs(y[i]-b[i]))
	}
	return worst
}

func TestSolverSolves(t *testing.T) {
	fan := func(n int) (int, [][3]int32) {
		var tris [][3]int32
		for i := range n {
			tris = append(tris, [3]int32{0, int32(1 + i), int32(1 + (i+1)%n)})
		}
		return n + 1, tris
	}
	two := func() (int, [][3]int32) {
		n, tris := gridTris(9, 7)
		m, more := gridTris(5, 11)
		for _, tri := range more {
			tris = append(tris, [3]int32{tri[0] + int32(n), tri[1] + int32(n), tri[2] + int32(n)})
		}
		return n + m + 3, tris // and three vertices no triangle uses
	}
	for name, mesh := range map[string]func() (int, [][3]int32){
		"one":    func() (int, [][3]int32) { return gridTris(2, 2) },
		"grid":   func() (int, [][3]int32) { return gridTris(40, 31) },
		"strip":  func() (int, [][3]int32) { return gridTris(500, 2) },
		"fan":    func() (int, [][3]int32) { return fan(700) },
		"pieces": two,
	} {
		t.Run(name, func(t *testing.T) {
			nv, tris := mesh()
			// Two vertices are held, as LSCM holds its pins.
			for i := range tris {
				for k := range 3 {
					if v := tris[i][k]; v == 0 || v == 3 {
						tris[i][k] = -1
					}
				}
			}
			elems := randomElems(len(tris), 7)
			b, x := make([]float64, 2*nv), make([]float64, 2*nv)
			used := make([]bool, nv)
			for _, tri := range tris {
				for _, v := range tri {
					if v >= 0 {
						used[v] = true
					}
				}
			}
			for v, ok := range used {
				if ok {
					b[2*v], b[2*v+1] = math.Sin(float64(v)), math.Cos(float64(3*v))
				}
			}
			s := NewSolver(nv, tris)
			s.Factor(elems)
			s.Solve(b, x)
			if r := residual(s, elems, x, b); r > 1e-9 {
				t.Errorf("residual %g", r)
			}
			// A nearby matrix is solved with the factor at hand.
			for i := range elems {
				for k := range elems[i] {
					elems[i][k] *= 1 + 0.1*math.Sin(float64(i))
				}
			}
			if !s.Refine(elems, b, x, 1e-10, 60) {
				t.Error("no convergence from the factor of a nearby matrix")
			}
			if r := residual(s, elems, x, b); r > 1e-8 {
				t.Errorf("refined residual %g", r)
			}
			// Factoring again leaves nothing behind of the last matrix.
			s.Factor(elems)
			s.Solve(b, x)
			if r := residual(s, elems, x, b); r > 1e-9 {
				t.Errorf("second factor: residual %g", r)
			}
		})
	}
}

// TestSolverSameOnAnyProcessorCount checks that the factorization's parallel parts leave no trace in the result.
func TestSolverSameOnAnyProcessorCount(t *testing.T) {
	nv, tris := gridTris(150, 140)
	elems := randomElems(len(tris), 3)
	b := make([]float64, 2*nv)
	for i := range b {
		b[i] = math.Sin(float64(i))
	}
	solve := func(procs int) []float64 {
		defer runtime.GOMAXPROCS(runtime.GOMAXPROCS(procs))
		x := make([]float64, 2*nv)
		s := NewSolver(nv, tris)
		s.Factor(elems)
		s.Solve(b, x)
		return x
	}
	one, many := solve(1), solve(8)
	for i := range one {
		if one[i] != many[i] {
			t.Fatalf("unknown %d is %v on one processor and %v on eight", i, one[i], many[i])
		}
	}
}

func BenchmarkSolver(b *testing.B) {
	for _, side := range []int{64, 354} {
		nv, tris := gridTris(side, side)
		elems := randomElems(len(tris), 3)
		rhs, x := make([]float64, 2*nv), make([]float64, 2*nv)
		rhs[0] = 1
		b.Run(fmt.Sprintf("order/%d", side), func(b *testing.B) {
			for b.Loop() {
				NewSolver(nv, tris)
			}
		})
		s := NewSolver(nv, tris)
		work := 0.0
		for _, f := range s.fronts {
			if f.root {
				work += f.work
			}
		}
		b.Run(fmt.Sprintf("factor/%d", side), func(b *testing.B) {
			b.ReportMetric(float64(len(s.l)), "nnz")
			b.ReportMetric(work, "mults")
			for b.Loop() {
				s.Factor(elems)
			}
		})
		b.Run(fmt.Sprintf("solve/%d", side), func(b *testing.B) {
			for b.Loop() {
				s.Solve(rhs, x)
			}
		})
	}
}
