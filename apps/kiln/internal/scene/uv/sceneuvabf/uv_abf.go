package sceneuvabf

import (
	"math"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvlscm"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvstretch"
)

// Angle Based Flattening (Sheffer and de Sturler 2001) solved with the ABF++ reduced system (Sheffer, Lévy, Mogilnitsky and Bogomyakov 2005), Blender's default Unwrap method (source/blender/geometry/intern/uv_parametrizer.cc). The solver finds the 2D corner angles closest, in relative squared error, to the 3D ones that still close up into a flat triangulation; LSCM then lays the chart out from those angles.
const (
	// abfMinAngle keeps target angles away from 0 and pi, where the weights blow up.
	abfMinAngle = math.Pi / 180
	// abfMinSolved keeps solved angles inside (0, pi) for the sines; it sits well below abfMinAngle so a clamped corner cannot stall Newton short of the constraints.
	abfMinSolved = 1e-6
	// abfMaxIter is Blender's Newton iteration limit before it falls back to plain LSCM.
	abfMaxIter = 20
	// abfTolerance is the gradient norm, per corner angle, below which the Newton iteration has converged.
	abfTolerance = 1e-6
)

// solveABFLayout lays chart ch out from its ABF++ angles, or returns nil when ABF does not converge or its layout flips more triangles than plain LSCM.
func solveABFLayout(ch sceneuvlscm.LscmChart, normals [][3]float64, areas []float64) [][2]float64 {
	angles, ok := solveABFChart(ch)
	if !ok {
		return nil
	}
	uvs := solveLSCMChart(ch, normals, areas, angles)
	if flips := chartFlippedTriangles(ch, uvs); flips > 0 && chartFlippedTriangles(ch, solveLSCMChart(ch, normals, areas, nil)) < flips {
		return nil
	}
	return uvs
}

// chartFlippedTriangles counts the triangles of ch whose UV winding is clockwise.
func chartFlippedTriangles(ch sceneuvlscm.LscmChart, uvs [][2]float64) int {
	n := 0
	for _, t := range ch.LocalTri {
		u0, u1, u2 := uvs[t[0]], uvs[t[1]], uvs[t[2]]
		if (u1[0]-u0[0])*(u2[1]-u0[1])-(u1[1]-u0[1])*(u2[0]-u0[0]) < 0 {
			n++
		}
	}
	return n
}

// abfTriangleShape returns the local LSCM frame of a triangle with corner angles ang whose first edge keeps its 3D length |p1-p0|: the first edge's length l1, the third corner (x2, y2) and twice the area.
func abfTriangleShape(p0, p1 [3]float64, ang [3]float64) (l1, x2, y2, area2 float64, ok bool) {
	l1 = scenesculpt.Norm3(scenecore3.Sub3(p1, p0))
	s3 := math.Sin(ang[2])
	if l1 < 1e-15 || s3 < 1e-12 {
		return 0, 0, 0, 0, false
	}
	// By the law of sines |p2-p0| / |p1-p0| = sin(angle at p1) / sin(angle at p2).
	r := l1 * math.Sin(ang[1]) / s3
	x2 = r * math.Cos(ang[0])
	y2 = r * math.Sin(ang[0])
	area2 = l1 * y2
	if area2 < 1e-18 {
		return 0, 0, 0, 0, false
	}
	return l1, x2, y2, area2, true
}

// abfJacobian holds, for one corner angle, its up to three nonzero entries in the wheel constraints: its vertex's angle sum and the sine constraints of the triangle's other two vertices.
type abfJacobian struct {
	n   int
	row [3]int
	val [3]float64
}

// solveABFChart minimizes sum w (alpha - beta)^2 with w = 1/beta^2 over the corner angles alpha of ch, beta being its 3D angles (scaled to sum to 2 pi around interior vertices), subject to every triangle summing to pi, every interior vertex's angles summing to 2 pi and the product of sines around it closing (the wheel constraint). It takes Newton steps on the Lagrangian with the Hessian's diagonal, reduced as in ABF++ to a system in the interior vertices' multipliers. The angles come back per local triangle in corner order; ok is false when the iteration does not converge.
func solveABFChart(ch sceneuvlscm.LscmChart) ([][3]float64, bool) {
	nt := len(ch.LocalTri)
	nv := len(ch.VertPos)
	if nt == 0 {
		return nil, false
	}
	nc := 3 * nt

	// A vertex is interior when every edge around it joins exactly two triangles of the chart.
	boundary := make([]bool, nv)
	for e, cnt := range ch.SplitEdges {
		if cnt != 2 {
			boundary[e[0]] = true
			boundary[e[1]] = true
		}
	}
	interior := make([]int, nv)
	ni := 0
	for v := range nv {
		interior[v] = -1
		if !boundary[v] {
			interior[v] = ni
			ni++
		}
	}

	beta := make([]float64, nc)
	for lt, t := range ch.LocalTri {
		p0, p1, p2 := ch.VertPos[t[0]], ch.VertPos[t[1]], ch.VertPos[t[2]]
		a := sceneuvstretch.TriAngles3D(p0, p1, p2)
		for k := range 3 {
			beta[3*lt+k] = min(max(a[k], abfMinAngle), math.Pi-abfMinAngle)
		}
	}
	// The wheel of each interior vertex: the corners at it, and in each of its triangles the corner after it (a) and the one after that (b).
	wheelV := make([][]int, ni)
	wheelA := make([][]int, ni)
	wheelB := make([][]int, ni)
	for lt, t := range ch.LocalTri {
		for k := range 3 {
			if vi := interior[t[k]]; vi >= 0 {
				wheelV[vi] = append(wheelV[vi], 3*lt+k)
				wheelA[vi] = append(wheelA[vi], 3*lt+(k+1)%3)
				wheelB[vi] = append(wheelB[vi], 3*lt+(k+2)%3)
			}
		}
	}
	for vi := range ni {
		sum := 0.0
		for _, c := range wheelV[vi] {
			sum += beta[c]
		}
		if sum > 0 {
			s := 2 * math.Pi / sum
			for _, c := range wheelV[vi] {
				beta[c] *= s
			}
		}
	}
	lambdaInv := make([]float64, nc) // inverse of the Hessian's diagonal 2w = 2/beta^2
	for c, b := range beta {
		lambdaInv[c] = 0.5 * b * b
	}

	alpha := append([]float64(nil), beta...)
	lTri := make([]float64, nt)
	l2 := make([]float64, 2*ni) // angle-sum multipliers, then sine multipliers
	sinA := make([]float64, nc)
	cosA := make([]float64, nc)
	jac := make([]abfJacobian, nc)
	c2 := make([]float64, 2*ni)
	grad := make([]float64, nc)
	cTri := make([]float64, nt)
	cvec := make([]float64, nc)
	rhs := make([]float64, 2*ni)
	tvec := make([]float64, nc)
	var pre, suf []float64

	addJac := func(c, row int, val float64) {
		j := &jac[c]
		j.row[j.n] = row
		j.val[j.n] = val
		j.n++
	}
	// sineTerms adds to the Jacobian the derivatives of prod sin(alpha[cs]), each the cosine of its angle times the product of the other sines, with sign, and returns the product.
	sineTerms := func(cs []int, row int, sign float64) float64 {
		n := len(cs)
		pre = append(pre[:0], 1)
		for _, c := range cs {
			pre = append(pre, pre[len(pre)-1]*sinA[c])
		}
		suf = append(suf[:0], make([]float64, n+1)...)
		suf[n] = 1
		for i := n - 1; i >= 0; i-- {
			suf[i] = suf[i+1] * sinA[cs[i]]
		}
		for i, c := range cs {
			addJac(c, row, sign*cosA[c]*pre[i]*suf[i+1])
		}
		return pre[n]
	}

	tol := abfTolerance * math.Sqrt(float64(nc))
	for iter := 0; ; iter++ {
		for c, a := range alpha {
			sinA[c], cosA[c] = math.Sincos(a)
			jac[c].n = 0
		}
		for vi := range ni {
			sum := 0.0
			for _, c := range wheelV[vi] {
				sum += alpha[c]
				addJac(c, vi, 1)
			}
			c2[vi] = sum - 2*math.Pi
			c2[ni+vi] = sineTerms(wheelA[vi], ni+vi, 1) - sineTerms(wheelB[vi], ni+vi, -1)
		}
		norm := 0.0
		for f := range nt {
			sum := 0.0
			for k := range 3 {
				c := 3*f + k
				g := (alpha[c]-beta[c])/lambdaInv[c] + lTri[f]
				for j := range jac[c].n {
					g += jac[c].val[j] * l2[jac[c].row[j]]
				}
				grad[c] = g
				norm += g * g
				sum += alpha[c]
			}
			cTri[f] = sum - math.Pi
			norm += cTri[f] * cTri[f]
		}
		for _, v := range c2 {
			norm += v * v
		}
		norm = math.Sqrt(norm)
		if math.IsNaN(norm) || math.IsInf(norm, 0) {
			return nil, false
		}
		if norm <= tol {
			break
		}
		if iter >= abfMaxIter {
			return nil, false
		}

		// Eliminate the angle steps and the triangle multipliers face by face (b1 = -grad, b2 = -cTri, b3 = -c2).
		clear(rhs)
		dStar := make([]float64, nt)
		bStar := make([]float64, nt)
		for f := range nt {
			sumInv, bs := 0.0, 0.0
			for k := range 3 {
				c := 3*f + k
				sumInv += lambdaInv[c]
				bs -= grad[c] * lambdaInv[c]
			}
			bs += cTri[f]
			dStar[f] = 1 / sumInv
			bStar[f] = bs
			q := dStar[f] * bs
			for k := range 3 {
				c := 3*f + k
				cvec[c] = (-grad[c] - q) * lambdaInv[c]
				for j := range jac[c].n {
					rhs[jac[c].row[j]] += jac[c].val[j] * cvec[c]
				}
			}
		}
		for r := range rhs {
			rhs[r] += c2[r]
		}
		var dl2 []float64
		if ni > 0 {
			rows := make([]map[int]float64, 2*ni)
			for r := range rows {
				rows[r] = make(map[int]float64, 16)
			}
			for f := range nt {
				for k := range 3 {
					c := 3*f + k
					for kk := range 3 {
						d := 3*f + kk
						bcd := -lambdaInv[c] * lambdaInv[d] * dStar[f]
						if c == d {
							bcd += lambdaInv[c]
						}
						for i := range jac[c].n {
							r := jac[c].row[i]
							for j := range jac[d].n {
								rows[r][jac[d].row[j]] += jac[c].val[i] * bcd * jac[d].val[j]
							}
						}
					}
				}
			}
			dim := 2 * ni
			dl2 = sceneuvlscm.SolvePCG(sceneuvlscm.BuildCSR(rows), rhs, 1e-12, max(4000, 8*dim))
		}
		for c := range tvec {
			t := 0.0
			for j := range jac[c].n {
				t += jac[c].val[j] * dl2[jac[c].row[j]]
			}
			tvec[c] = t
		}
		for f := range nt {
			s := bStar[f]
			for k := range 3 {
				c := 3*f + k
				s -= lambdaInv[c] * tvec[c]
			}
			dl1 := dStar[f] * s
			lTri[f] += dl1
			for k := range 3 {
				c := 3*f + k
				alpha[c] += lambdaInv[c] * (-grad[c] - dl1 - tvec[c])
				alpha[c] = min(max(alpha[c], abfMinSolved), math.Pi-abfMinSolved)
			}
		}
		for r := range dl2 {
			l2[r] += dl2[r]
		}
	}

	angles := make([][3]float64, nt)
	for f := range nt {
		angles[f] = [3]float64{alpha[3*f], alpha[3*f+1], alpha[3*f+2]}
	}
	return angles, true
}
