package templatewrap

import (
	"math"
	"runtime"
	"sync"
)

// nicp is the optimal-step non-rigid ICP of Amberg, Romdhani and Vetter (CVPR 2007): every template vertex i carries its own affine transform X_i (4x3, p_i = [v_i 1] X_i), and each step minimises
//
//	alpha^2 sum_edges |G (X_i - X_j)|^2 + sum_i w_i |[v_i 1] X_i - u_i|^2 + sum_landmarks beta^2 |sum_k a_k [v_k 1] X_k - l|^2 + eps |X - X_prev|^2
//
// for fixed correspondences u_i, G = diag(1, 1, 1, gamma) weighing the translation against the linear part. The small eps term keeps a part of the template with no correspondence and no landmark where it was rather than leaving the system singular.
type nicp struct {
	n     int
	v     [][4]float64
	adj   [][]int32
	x     []float64 // n * 12, X_i row-major
	gamma float64
}

func newNICP(pos []v3, adj [][]int32) *nicp {
	s := &nicp{n: len(pos), v: make([][4]float64, len(pos)), adj: adj, x: make([]float64, 12*len(pos)), gamma: 1}
	for i, p := range pos {
		s.v[i] = [4]float64{p[0], p[1], p[2], 1}
		x := s.x[12*i:]
		x[0], x[4], x[8] = 1, 1, 1
	}
	return s
}

// at is vertex i's position under its transform.
func (s *nicp) at(i int) v3 {
	x := s.x[12*i:]
	v := s.v[i]
	var p v3
	for r := range 4 {
		for c := range 3 {
			p[c] += v[r] * x[r*3+c]
		}
	}
	return p
}

// linear is vertex i's 3x3 linear map, p = M x + t.
func (s *nicp) linear(i int) m3 {
	x := s.x[12*i:]
	var m m3
	for r := range 3 {
		for c := range 3 {
			m[c][r] = x[r*3+c]
		}
	}
	return m
}

// lmPair is a landmark in the solver: weights over vertices and its target.
type lmPair struct {
	idx    []int32
	w      []float64
	target v3
	beta2  float64
}

type nicpSystem struct {
	s      *nicp
	alpha2 float64
	eps    float64
	w      []float64
	u      []v3
	lms    []lmPair
	pinv   [][4][4]float64
}

func parallelFor(n int, fn func(lo, hi int)) {
	workers := min(runtime.GOMAXPROCS(0), max(1, n/256))
	if workers <= 1 {
		fn(0, n)
		return
	}
	var wg sync.WaitGroup
	chunk := (n + workers - 1) / workers
	for lo := 0; lo < n; lo += chunk {
		hi := min(n, lo+chunk)
		wg.Add(1)
		go func() {
			defer wg.Done()
			fn(lo, hi)
		}()
	}
	wg.Wait()
}

func (q *nicpSystem) g2(r int) float64 {
	if r == 3 {
		return q.s.gamma * q.s.gamma
	}
	return 1
}

// apply sets y = H x for the normal equations' matrix H. Every y_i is gathered from its own vertex and neighbours in a fixed order, so the product does not depend on how the work is split.
func (q *nicpSystem) apply(x, y []float64) {
	s := q.s
	parallelFor(s.n, func(lo, hi int) {
		for i := lo; i < hi; i++ {
			xi, yi := x[12*i:12*i+12], y[12*i:12*i+12]
			for k := range 12 {
				yi[k] = q.eps * xi[k]
			}
			if wi := q.w[i]; wi > 0 {
				v := s.v[i]
				var p [3]float64
				for r := range 4 {
					for c := range 3 {
						p[c] += v[r] * xi[r*3+c]
					}
				}
				for r := range 4 {
					for c := range 3 {
						yi[r*3+c] += wi * v[r] * p[c]
					}
				}
			}
			for _, j := range s.adj[i] {
				xj := x[12*int(j):]
				for r := range 4 {
					g := q.alpha2 * q.g2(r)
					for c := range 3 {
						yi[r*3+c] += g * (xi[r*3+c] - xj[r*3+c])
					}
				}
			}
		}
	})
	for _, l := range q.lms {
		var sum [3]float64
		for k, vi := range l.idx {
			xv, v := x[12*int(vi):], s.v[vi]
			for r := range 4 {
				for c := range 3 {
					sum[c] += l.w[k] * v[r] * xv[r*3+c]
				}
			}
		}
		for k, vi := range l.idx {
			yv, v := y[12*int(vi):], s.v[vi]
			for r := range 4 {
				for c := range 3 {
					yv[r*3+c] += l.beta2 * l.w[k] * v[r] * sum[c]
				}
			}
		}
	}
}

func (q *nicpSystem) rhs(x0 []float64) []float64 {
	s := q.s
	b := make([]float64, len(x0))
	for i := range s.n {
		bi := b[12*i:]
		for k := range 12 {
			bi[k] = q.eps * x0[12*i+k]
		}
		if wi := q.w[i]; wi > 0 {
			v, u := s.v[i], q.u[i]
			for r := range 4 {
				for c := range 3 {
					bi[r*3+c] += wi * v[r] * u[c]
				}
			}
		}
	}
	for _, l := range q.lms {
		for k, vi := range l.idx {
			bv, v := b[12*int(vi):], s.v[vi]
			for r := range 4 {
				for c := range 3 {
					bv[r*3+c] += l.beta2 * l.w[k] * v[r] * l.target[c]
				}
			}
		}
	}
	return b
}

// precondition inverts each vertex's 4x4 diagonal block of H, block Jacobi.
func (q *nicpSystem) precondition() {
	s := q.s
	blocks := make([][4][4]float64, s.n)
	for i := range s.n {
		var a [4][4]float64
		v := s.v[i]
		deg := float64(len(s.adj[i]))
		for r := range 4 {
			a[r][r] = q.eps + q.alpha2*q.g2(r)*deg
			for c := range 4 {
				a[r][c] += q.w[i] * v[r] * v[c]
			}
		}
		blocks[i] = a
	}
	for _, l := range q.lms {
		for k, vi := range l.idx {
			v := s.v[vi]
			for r := range 4 {
				for c := range 4 {
					blocks[vi][r][c] += l.beta2 * l.w[k] * l.w[k] * v[r] * v[c]
				}
			}
		}
	}
	q.pinv = make([][4][4]float64, s.n)
	for i, a := range blocks {
		inv, ok := inverse4(a)
		if !ok {
			for r := range 4 {
				inv[r] = [4]float64{}
				inv[r][r] = 1 / max(a[r][r], 1e-12)
			}
		}
		q.pinv[i] = inv
	}
}

func (q *nicpSystem) precond(r, z []float64) {
	parallelFor(q.s.n, func(lo, hi int) {
		for i := lo; i < hi; i++ {
			p := &q.pinv[i]
			ri, zi := r[12*i:12*i+12], z[12*i:12*i+12]
			for a := range 4 {
				for c := range 3 {
					v := 0.0
					for b := range 4 {
						v += p[a][b] * ri[b*3+c]
					}
					zi[a*3+c] = v
				}
			}
		}
	})
}

func dotv(a, b []float64) float64 {
	s := 0.0
	for i := range a {
		s += a[i] * b[i]
	}
	return s
}

// solve runs preconditioned conjugate gradients from the current transforms and keeps the result; it returns the iterations it took.
func (q *nicpSystem) solve(maxIter int, tol float64) int {
	s := q.s
	x0 := append([]float64(nil), s.x...)
	b := q.rhs(x0)
	q.precondition()
	n := len(b)
	x := s.x
	r, z, p, ap := make([]float64, n), make([]float64, n), make([]float64, n), make([]float64, n)
	q.apply(x, ap)
	for i := range r {
		r[i] = b[i] - ap[i]
	}
	bn := math.Sqrt(dotv(b, b))
	if bn == 0 {
		bn = 1
	}
	q.precond(r, z)
	copy(p, z)
	rz := dotv(r, z)
	it := 0
	for ; it < maxIter; it++ {
		if math.Sqrt(dotv(r, r)) <= tol*bn {
			break
		}
		q.apply(p, ap)
		pap := dotv(p, ap)
		if pap <= 0 {
			break
		}
		a := rz / pap
		for i := range x {
			x[i] += a * p[i]
			r[i] -= a * ap[i]
		}
		q.precond(r, z)
		rz2 := dotv(r, z)
		beta := rz2 / rz
		rz = rz2
		for i := range p {
			p[i] = z[i] + beta*p[i]
		}
	}
	return it
}
