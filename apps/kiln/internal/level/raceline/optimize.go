package raceline

import (
	"errors"
	"fmt"
	"math"
)

// ridge keeps the curvature system positive definite; it is far below any curvature term, so it never moves the line measurably.
const ridge = 1e-12

// band is the half bandwidth of the curvature system in interleaved order: a station's neighbours two stations away, cyclically, are never more than 4 positions from it.
const band = 4

// curvatureSystem is the quadratic ½δᵀHδ + gᵀδ of a Gauss-Newton step: half the sum of the squared residuals, each linearized in the offsets of three neighbouring stations around a closed loop, plus a damping ridge. H is cyclic pentadiagonal: h[i][k] is H(i, i+k mod n) for k = 0, 1, 2.
type curvatureSystem struct {
	n int
	h [][3]float64
	g []float64
	// order lists the stations as the banded factorization takes them, 0, n-1, 1, n-2, ..., so the cyclic band folds into a plain band.
	order []int
}

// newCurvatureSystem builds the system of residuals res whose derivatives by the offsets of stations i-1, i and i+1 are jac[i], damped by lambda.
func newCurvatureSystem(res []float64, jac [][3]float64, lambda float64) *curvatureSystem {
	n := len(res)
	s := &curvatureSystem{n: n, h: make([][3]float64, n), g: make([]float64, n), order: make([]int, n)}
	for i := range n {
		idx := [3]int{(i + n - 1) % n, i, (i + 1) % n}
		for a := range 3 {
			s.g[idx[a]] += jac[i][a] * res[i]
			for b := a; b < 3; b++ {
				s.h[idx[a]][b-a] += jac[i][a] * jac[i][b]
			}
		}
	}
	for i := range n {
		s.h[i][0] += ridge + lambda
	}
	for k := range n {
		i := k / 2
		if k%2 == 1 {
			i = n - 1 - k/2
		}
		s.order[k] = i
	}
	return s
}

// at returns H(i, j), which is zero unless i and j are at most two stations apart around the loop.
func (s *curvatureSystem) at(i, j int) float64 {
	if k := (j - i + s.n) % s.n; k <= 2 {
		return s.h[i][k]
	}
	if k := (i - j + s.n) % s.n; k <= 2 {
		return s.h[j][k]
	}
	return 0
}

// neighbours are the cyclic offsets of the stations a row of H couples.
var neighbours = [4]int{-2, -1, 1, 2}

// gradient returns Hα + g.
func (s *curvatureSystem) gradient(alpha []float64) []float64 {
	out := make([]float64, s.n)
	for i := range s.n {
		v := s.g[i] + s.h[i][0]*alpha[i]
		for _, o := range neighbours {
			j := (i + o + s.n) % s.n
			v += s.at(i, j) * alpha[j]
		}
		out[i] = v
	}
	return out
}

// Active-set states of a station's offset.
const (
	free    int8 = 0
	atUpper int8 = 1
	atLower int8 = -1
	pinned  int8 = 2 // a box of no width, such as where the track is narrower than the margin
)

// solveFree minimizes the quadratic over the free offsets with every other offset held where alpha has it, by banded Cholesky in interleaved order, and returns the full vector.
func (s *curvatureSystem) solveFree(state []int8, alpha []float64) ([]float64, error) {
	x := append([]float64(nil), alpha...)
	cidx := make([]int, s.n)
	var vars []int
	for _, i := range s.order {
		cidx[i] = -1
		if state[i] == free {
			cidx[i] = len(vars)
			vars = append(vars, i)
		}
	}
	m := len(vars)
	if m == 0 {
		return x, nil
	}
	a := make([][band + 1]float64, m)
	rhs := make([]float64, m)
	for ci, i := range vars {
		a[ci][0] = s.h[i][0]
		rhs[ci] = -s.g[i]
		for _, o := range neighbours {
			j := (i + o + s.n) % s.n
			hij := s.at(i, j)
			if cj := cidx[j]; cj < 0 {
				rhs[ci] -= hij * alpha[j]
			} else if cj < ci {
				d := ci - cj
				if d > band {
					return nil, fmt.Errorf("raceline: stations %d and %d fall %d apart in the band", i, j, d)
				}
				a[ci][d] += hij
			}
		}
	}
	// l[r][d] is L(r, r-d) of H_FF = L·Lᵀ.
	l := make([][band + 1]float64, m)
	for r := range m {
		for d := min(band, r); d >= 1; d-- {
			b := r - d
			v := a[r][d]
			for q := d + 1; q <= min(band, r); q++ {
				v -= l[r][q] * l[b][q-d]
			}
			l[r][d] = v / l[b][0]
		}
		v := a[r][0]
		for d := 1; d <= min(band, r); d++ {
			v -= l[r][d] * l[r][d]
		}
		if !(v > 0) {
			return nil, errors.New("raceline: the curvature system is not positive definite")
		}
		l[r][0] = math.Sqrt(v)
	}
	y := make([]float64, m)
	for r := range m {
		v := rhs[r]
		for d := 1; d <= min(band, r); d++ {
			v -= l[r][d] * y[r-d]
		}
		y[r] = v / l[r][0]
	}
	for r := m - 1; r >= 0; r-- {
		v := y[r]
		for d := 1; d <= band && r+d < m; d++ {
			v -= l[r+d][d] * y[r+d]
		}
		y[r] = v / l[r][0]
	}
	for ci, i := range vars {
		x[i] = y[ci]
	}
	return x, nil
}

// stationResidual is a station's residual: its lateral curvature, 2·sin(turn)/chord across the road whose normal is up, exact for points on a circle, times the square root of the length the station stands for, so the squared residuals add up to the bending energy ∫κ² ds.
func stationResidual(pm, p0, pp, up vec) float64 {
	a, b := p0.sub(pm), pp.sub(p0)
	la, lb, lab := a.length(), b.length(), pp.sub(pm).length()
	if la == 0 || lb == 0 || lab == 0 {
		return 0
	}
	k := 2 * a.cross(b).dot(up) / (la * lb * lab)
	return k * math.Sqrt((la+lb)/2)
}

// residuals evaluates every station's residual for the offsets alpha, and with jac set their derivatives by the offsets of the station before, the station and the one after, by central differences.
func residuals(c, r, up []vec, alpha []float64, jac [][3]float64) ([]float64, float64) {
	n := len(c)
	res := make([]float64, n)
	energy := 0.0
	const step = 1e-6
	for i := range n {
		idx := [3]int{(i + n - 1) % n, i, (i + 1) % n}
		var p [3]vec
		for a, j := range idx {
			p[a] = c[j].add(r[j].scale(alpha[j]))
		}
		res[i] = stationResidual(p[0], p[1], p[2], up[i])
		energy += res[i] * res[i]
		if jac == nil {
			continue
		}
		for a, j := range idx {
			q := p
			q[a] = c[j].add(r[j].scale(alpha[j] + step))
			hi := stationResidual(q[0], q[1], q[2], up[i])
			q[a] = c[j].add(r[j].scale(alpha[j] - step))
			lo := stationResidual(q[0], q[1], q[2], up[i])
			jac[i][a] = (hi - lo) / (2 * step)
		}
	}
	return res, energy
}

// maxSteps bounds the Levenberg-Marquardt steps of one minimizeCurvature.
const maxSteps = 60

// minimizeCurvature returns the offsets α, lo[i] <= α[i] <= hi[i], whose line c[i] + α[i]·r[i] around the closed loop has the least bending energy, the integral of its squared lateral curvature on the road whose normals are up: the discrete minimum-curvature line. It takes Levenberg-Marquardt steps from the centreline, each a banded box-constrained quadratic program in the curvature residuals linearized where the line is, keeping a step only when it lowers the energy, until a step gains less than a billionth of the energy.
func minimizeCurvature(c, r, up []vec, lo, hi []float64) ([]float64, error) {
	n := len(c)
	alpha := make([]float64, n)
	for i := range n {
		alpha[i] = min(max(0, lo[i]), hi[i])
	}
	jac := make([][3]float64, n)
	res, energy := residuals(c, r, up, alpha, jac)
	lambda := 1e-9
	trial := make([]float64, n)
	dlo, dhi := make([]float64, n), make([]float64, n)
	for range maxSteps {
		for i := range n {
			dlo[i], dhi[i] = lo[i]-alpha[i], max(hi[i], lo[i])-alpha[i]
		}
		delta, err := solveBoxQP(newCurvatureSystem(res, jac, lambda), dlo, dhi)
		if err != nil {
			return nil, err
		}
		for i := range n {
			trial[i] = min(max(alpha[i]+delta[i], lo[i]), max(hi[i], lo[i]))
		}
		_, e := residuals(c, r, up, trial, nil)
		if !(e < energy) {
			if lambda *= 10; lambda > 1e6 {
				break
			}
			continue
		}
		gain := energy - e
		copy(alpha, trial)
		res, energy = residuals(c, r, up, alpha, jac)
		lambda = max(lambda/10, 1e-12)
		if gain <= 1e-9*energy {
			break
		}
	}
	return alpha, nil
}

// solveBoxQP minimizes the system's quadratic subject to lo[i] <= α[i] <= hi[i] by a primal active-set method. It starts from α = 0 moved into each box, which is feasible, so every iterate stays inside the boxes and the result is the global minimum of the strictly convex problem. It is deterministic: it visits stations in a fixed order and breaks ties by the lowest station.
func solveBoxQP(s *curvatureSystem, lo, hi []float64) ([]float64, error) {
	n := s.n
	alpha := make([]float64, n)
	state := make([]int8, n)
	for i := range n {
		hi[i] = max(hi[i], lo[i])
		alpha[i] = min(max(0, lo[i]), hi[i])
		if hi[i]-lo[i] <= 1e-9 {
			state[i] = pinned
		}
	}
	const (
		stepTol = 1e-10 // metres
		gradTol = 1e-9
	)
	maxIter := 50*n + 100
	for range maxIter {
		x, err := s.solveFree(state, alpha)
		if err != nil {
			return nil, err
		}
		moved := false
		for i := range n {
			if state[i] == free && math.Abs(x[i]-alpha[i]) > stepTol {
				moved = true
				break
			}
		}
		if !moved {
			copy(alpha, x)
			// Optimal on this working set: release the bound whose multiplier is most negative, or stop.
			grad := s.gradient(alpha)
			worst, worstV := -1, gradTol
			for i := range n {
				v := 0.0
				switch state[i] {
				case atUpper:
					v = grad[i]
				case atLower:
					v = -grad[i]
				}
				if v > worstV {
					worst, worstV = i, v
				}
			}
			if worst < 0 {
				return alpha, nil
			}
			state[worst] = free
			continue
		}
		t, block, side := 1.0, -1, free
		for i := range n {
			if state[i] != free {
				continue
			}
			d := x[i] - alpha[i]
			var lim float64
			sd := atUpper
			switch {
			case d > 0:
				lim = (hi[i] - alpha[i]) / d
			case d < 0:
				lim, sd = (lo[i]-alpha[i])/d, atLower
			default:
				continue
			}
			lim = max(lim, 0)
			if lim < t {
				t, block, side = lim, i, sd
			}
		}
		for i := range n {
			if state[i] == free {
				alpha[i] += t * (x[i] - alpha[i])
			}
		}
		if block >= 0 {
			state[block] = side
			alpha[block] = hi[block]
			if side == atLower {
				alpha[block] = lo[block]
			}
		}
	}
	return nil, fmt.Errorf("raceline: the racing line did not converge in %d active-set steps", maxIter)
}
