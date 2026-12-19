package templatewrap

import (
	"math"
	"slices"
)

// similarity is x -> S * R x + T.
type similarity struct {
	S float64
	R m3
	T v3
}

func identitySim() similarity { return similarity{S: 1, R: ident3()} }

func (s similarity) apply(p v3) v3 { return add(scale(s.R.mul(p), s.S), s.T) }

// fitSimilarity is the weighted least-squares similarity taking each a[i] to b[i] (Umeyama 1991), its rotation solved by Horn's quaternion method so it is never a reflection. It reports false when the points leave the rotation undetermined (fewer than three, or all on one line).
func fitSimilarity(a, b []v3, w []float64, withScale bool) (similarity, bool) {
	var ca, cb v3
	wsum := 0.0
	for i := range a {
		wi := 1.0
		if w != nil {
			wi = w[i]
		}
		ca = add(ca, scale(a[i], wi))
		cb = add(cb, scale(b[i], wi))
		wsum += wi
	}
	if wsum <= 0 || len(a) < 3 {
		return identitySim(), false
	}
	ca, cb = scale(ca, 1/wsum), scale(cb, 1/wsum)
	var m m3
	var cov [4][4]float64
	va := 0.0
	for i := range a {
		wi := 1.0
		if w != nil {
			wi = w[i]
		}
		x, y := sub(a[i], ca), sub(b[i], cb)
		va += wi * dot(x, x)
		for r := range 3 {
			for c := range 3 {
				m[r][c] += wi * x[r] * y[c]
				cov[r][c] += wi * x[r] * x[c]
			}
		}
	}
	vals, _ := jacobiEigen(cov, 3)
	if vals[0] <= 0 || vals[1] < 1e-10*vals[0] {
		return identitySim(), false
	}
	sxx, sxy, sxz := m[0][0], m[0][1], m[0][2]
	syx, syy, syz := m[1][0], m[1][1], m[1][2]
	szx, szy, szz := m[2][0], m[2][1], m[2][2]
	n := [4][4]float64{
		{sxx + syy + szz, syz - szy, szx - sxz, sxy - syx},
		{syz - szy, sxx - syy - szz, sxy + syx, szx + sxz},
		{szx - sxz, sxy + syx, -sxx + syy - szz, syz + szy},
		{sxy - syx, szx + sxz, syz + szy, -sxx - syy + szz},
	}
	_, vecs := jacobiEigen(n, 4)
	q := [4]float64{vecs[0][0], vecs[1][0], vecs[2][0], vecs[3][0]}
	r := quatMatrix(q)
	s := 1.0
	if withScale && va > 0 {
		num := 0.0
		for i := range a {
			wi := 1.0
			if w != nil {
				wi = w[i]
			}
			num += wi * dot(sub(b[i], cb), r.mul(sub(a[i], ca)))
		}
		if num > 0 {
			s = num / va
		}
	}
	return similarity{S: s, R: r, T: sub(cb, scale(r.mul(ca), s))}, true
}

func quatMatrix(q [4]float64) m3 {
	l := math.Sqrt(q[0]*q[0] + q[1]*q[1] + q[2]*q[2] + q[3]*q[3])
	if l == 0 {
		return ident3()
	}
	w, x, y, z := q[0]/l, q[1]/l, q[2]/l, q[3]/l
	return m3{
		{1 - 2*(y*y+z*z), 2 * (x*y - z*w), 2 * (x*z + y*w)},
		{2 * (x*y + z*w), 1 - 2*(x*x+z*z), 2 * (y*z - x*w)},
		{2 * (x*z - y*w), 2 * (y*z + x*w), 1 - 2*(x*x+y*y)},
	}
}

// rotationAngle is the angle of rotation r in degrees.
func rotationAngle(r m3) float64 {
	c := (r[0][0] + r[1][1] + r[2][2] - 1) / 2
	return math.Acos(max(-1, min(1, c))) * 180 / math.Pi
}

// moments are the area-weighted centroid and covariance of a triangle surface, so they do not depend on how densely it is meshed.
func moments(pos []v3, tris [][3]int32) (v3, [4][4]float64) {
	var c v3
	total := 0.0
	areas := make([]float64, len(tris))
	cents := make([]v3, len(tris))
	for i, t := range tris {
		a := norm(cross(sub(pos[t[1]], pos[t[0]]), sub(pos[t[2]], pos[t[0]]))) / 2
		areas[i] = a
		cents[i] = scale(add(add(pos[t[0]], pos[t[1]]), pos[t[2]]), 1.0/3)
		c = add(c, scale(cents[i], a))
		total += a
	}
	var cov [4][4]float64
	if total == 0 {
		return c, cov
	}
	c = scale(c, 1/total)
	for i := range tris {
		d := sub(cents[i], c)
		for r := range 3 {
			for k := range 3 {
				cov[r][k] += areas[i] * d[r] * d[k] / total
			}
		}
	}
	return c, cov
}

// sample takes up to n of the indices 0..count-1, evenly spaced.
func sample(count, n int) []int {
	if count <= n {
		out := make([]int, count)
		for i := range out {
			out[i] = i
		}
		return out
	}
	out := make([]int, n)
	for i := range out {
		out[i] = i * count / n
	}
	return out
}

// residual is the trimmed mean distance from the sampled template points, moved by s, to the target: the worst fifth is left out, so a part the target lacks does not decide it.
func residual(tgt *targetSurface, pts []v3, s similarity) float64 {
	d := make([]float64, len(pts))
	for i, p := range pts {
		d[i] = math.Sqrt(tgt.closest(s.apply(p)).d2)
	}
	slices.Sort(d)
	keep := max(1, len(d)*4/5)
	sum := 0.0
	for _, x := range d[:keep] {
		sum += x
	}
	return sum / float64(keep)
}

// pcaAlign matches the template's area-weighted centroid and spread to the target's and turns it by whichever of the 24 ways of laying its principal axes on the target's fits best, keeping the identity unless a turn fits clearly better, since a model is most often already upright and facing the canonical way; iterative closest points then refine it.
func pcaAlign(tpl *surface, tgt *targetSurface) similarity {
	ct, covT := moments(tpl.pos, tpl.tris)
	cg, covG := moments(tgt.pos, tgt.tris)
	trT := covT[0][0] + covT[1][1] + covT[2][2]
	trG := covG[0][0] + covG[1][1] + covG[2][2]
	s := 1.0
	if trT > 0 && trG > 0 {
		s = math.Sqrt(trG / trT)
	}
	_, et := jacobiEigen(covT, 3)
	_, eg := jacobiEigen(covG, 3)
	var pts []v3
	for _, i := range sample(len(tpl.pos), 600) {
		pts = append(pts, tpl.pos[i])
	}
	mk := func(r m3) similarity { return similarity{S: s, R: r, T: sub(cg, scale(r.mul(ct), s))} }
	best := mk(ident3())
	bestRes := residual(tgt, pts, best)
	identRes := bestRes
	perms := [6][3]int{{0, 1, 2}, {0, 2, 1}, {1, 0, 2}, {1, 2, 0}, {2, 0, 1}, {2, 1, 0}}
	for _, pm := range perms {
		for signs := range 8 {
			var d m3
			for k := range 3 {
				sg := 1.0
				if signs&(1<<k) != 0 {
					sg = -1
				}
				d[k][pm[k]] = sg
			}
			var etT m3
			for i := range 3 {
				for j := range 3 {
					etT[i][j] = et[j][i]
				}
			}
			var egM m3
			for i := range 3 {
				for j := range 3 {
					egM[i][j] = eg[i][j]
				}
			}
			r := egM.mulM(d).mulM(etT)
			if r.det() < 0 {
				continue
			}
			cand := mk(r)
			if res := residual(tgt, pts, cand); res < bestRes {
				best, bestRes = cand, res
			}
		}
	}
	if bestRes > 0.75*identRes {
		best = mk(ident3())
	}
	return icpRefine(tpl, tgt, best, 20)
}

// icpRefine improves s by iterated closest points with scale, trimmed to the closest four fifths and to matches whose normals agree, stopping when it no longer moves the template.
func icpRefine(tpl *surface, tgt *targetSurface, s similarity, iters int) similarity {
	idx := sample(len(tpl.pos), 2000)
	nrm := tpl.vertexNormals(tpl.pos)
	lo, hi := bounds(tpl.pos)
	diag := dist(lo, hi)
	for range iters {
		type m struct {
			a, b v3
			d    float64
		}
		var ms []m
		for _, i := range idx {
			p := s.apply(tpl.pos[i])
			h := tgt.closest(p)
			if h.tri < 0 || h.border {
				continue
			}
			if dot(s.R.mul(nrm[i]), h.n) < 0.2 {
				continue
			}
			ms = append(ms, m{tpl.pos[i], h.p, math.Sqrt(h.d2)})
		}
		if len(ms) < 3 {
			break
		}
		ds := make([]float64, len(ms))
		for i := range ms {
			ds[i] = ms[i].d
		}
		slices.Sort(ds)
		cut := ds[len(ds)*4/5]
		var a, b []v3
		for _, x := range ms {
			if x.d <= cut {
				a = append(a, x.a)
				b = append(b, x.b)
			}
		}
		ns, ok := fitSimilarity(a, b, nil, true)
		if !ok {
			break
		}
		move := 0.0
		for _, i := range idx[:min(len(idx), 200)] {
			move = max(move, dist(ns.apply(tpl.pos[i]), s.apply(tpl.pos[i])))
		}
		s = ns
		if move < 1e-5*diag*s.S {
			break
		}
	}
	return s
}
