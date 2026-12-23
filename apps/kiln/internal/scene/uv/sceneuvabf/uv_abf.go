package sceneuvabf

import (
	"math"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvlscm"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvproject"
)

// Angle Based Flattening (Sheffer and de Sturler 2001) solved as in ABF++ (Sheffer, Lévy, Mogilnitsky and Bogomyakov, ACM TOG 2005). In angle space the solver looks for the planar corner angles alpha closest, in relative squared error, to target angles beta taken from the 3D mesh, subject to the constraints that make them a flat triangulation; LSCM (Lévy, Petitjean, Ray and Maillot 2002) then turns the angles into UVs.
const (
	// abfMinTarget is the smallest target angle, in radians, so the weights 1/beta^2 stay bounded. ABF++ §4.1 notes that extremely acute and obtuse angles cause numerical trouble and keeps its simplified meshes' angles in [2.5°, 177.5°], but a full-resolution mesh cannot be held to that. Observed in Blender 5.2 with bpy.ops.uv.unwrap(method='ANGLE_BASED') on a cone fan with one sliver corner at its apex: corners down to about 0.06° keep their 3D angle scaled to the apex's 2 pi, sharper ones all come out at 1e-3 rad times that scale, so the floor is 1e-3 rad applied before the scaling.
	abfMinTarget = 1e-3
	// abfMaxTarget is the largest target angle. Observed in Blender 5.2 with the same probe on flat two-triangle strips: a corner above 179° comes out at exactly 179° and the triangle's other two corners share the remaining 1° in proportion to their 3D angles, while corners up to 179° keep their angle.
	abfMaxTarget = 179 * math.Pi / 180
	// abfMinSolved keeps the solved angles inside (0, pi) so their sines stay positive; it sits two orders of magnitude below abfMinTarget so it only catches a Newton step that overshoots, never a corner the constraints legitimately want that sharp.
	abfMinSolved = 1e-5
	// abfMaxIter bounds the Newton iterations before the chart falls back to plain LSCM. ABF++ §3.4 reports that the linearly constrained iteration typically converges in 8 to 10 steps; this allows three times that.
	abfMaxIter = 30
	// abfTolerance bounds the root mean square, over the corner angles, of the gradient of the Lagrangian with respect to the angles and the multipliers (ABF++ equation 18 stops on the norm of that gradient, without giving a threshold). At 1e-9 the angles close up far below float32 UV precision, so LSCM reproduces them exactly; the residual falls roughly quadratically, and smooth hemispheres of 300 to 3,500 triangles reach it in 5 to 7 steps.
	abfTolerance = 1e-9
)

// solveABFLayout lays chart ch out from its ABF++ angles, or returns nil when ABF does not converge or its layout flips more triangles than plain LSCM.
func solveABFLayout(ch sceneuvlscm.LscmChart, normals [][3]float64, areas []float64) [][2]float64 {
	angles, ok := solveABFChart(ch)
	if !ok {
		return nil
	}
	uvs := solveLSCMChart(ch, normals, areas, angles)
	if flipped := chartFlippedTriangles(ch, uvs); flipped > 0 && flipped > chartFlippedTriangles(ch, solveLSCMChart(ch, normals, areas, nil)) {
		return nil
	}
	return uvs
}

// chartFlippedTriangles counts the triangles of ch whose UV winding is clockwise.
func chartFlippedTriangles(ch sceneuvlscm.LscmChart, uvs [][2]float64) int {
	n := 0
	for _, tri := range ch.LocalTri {
		a, b, c := uvs[tri[0]], uvs[tri[1]], uvs[tri[2]]
		if (b[0]-a[0])*(c[1]-a[1])-(b[1]-a[1])*(c[0]-a[0]) < 0 {
			n++
		}
	}
	return n
}

// abfTriangleShape returns the local LSCM frame of a triangle with corner angles ang whose first edge keeps its 3D length |p1-p0|: the first edge's length l1, the third corner (x2, y2) and twice the area. LSCM's conformality term depends on a triangle only through its shape, so the triangle the solved angles describe stands in for the 3D one; by the law of sines the edge from corner 0 to corner 2 is l1 sin(ang[1]) / sin(ang[2]) long and leaves the first edge at ang[0].
func abfTriangleShape(p0, p1 [3]float64, ang [3]float64) (l1, x2, y2, area2 float64, ok bool) {
	l1 = scenesculpt.Norm3(scenecore3.Sub3(p1, p0))
	s2 := math.Sin(ang[2])
	if l1 < 1e-15 || !(s2 > 1e-12) {
		return 0, 0, 0, 0, false
	}
	d := l1 * math.Sin(ang[1]) / s2
	x2, y2 = d*math.Cos(ang[0]), d*math.Sin(ang[0])
	area2 = l1 * y2
	if !(area2 > 1e-18) || math.IsInf(area2, 0) {
		return 0, 0, 0, 0, false
	}
	return l1, x2, y2, area2, true
}

// abfCornerAngle is the 3D angle at p between the edges to a and b, 0 when either edge has no length.
func abfCornerAngle(p, a, b [3]float64) float64 {
	e1, e2 := scenecore3.Sub3(a, p), scenecore3.Sub3(b, p)
	return math.Atan2(scenesculpt.Norm3(scenecore3.Cross3(e1, e2)), sceneuvproject.UvDot3(e1, e2))
}

// abfEntry is one nonzero entry of a corner angle's column in the Jacobian of the vertex constraints: the constraint's row and the derivative.
type abfEntry struct {
	row int
	val float64
}

// solveABFChart minimizes sum (alpha - beta)^2 / beta^2 over the corner angles alpha of ch, beta being its 3D angles (kept within abfMinTarget and abfMaxTarget and scaled to sum to 2 pi around interior vertices), subject to every triangle summing to pi, every interior vertex's angles summing to 2 pi and, around every interior vertex, the product of the sines of the angles after it in their triangles equalling the product of those before it (the reconstruction constraint, ABF++ equations 2 to 4). It takes the Newton steps of ABF++ §3: the constraints are linearised at each step, so the Hessian is the diagonal 2/beta^2 of the energy, and the system is reduced first to the multipliers and then, eliminating the triangle multipliers, to a sparse symmetric positive semi-definite system in the interior vertices' two multipliers each (equations 16, 17 and 10), solved here with Jacobi-preconditioned conjugate gradients. The angles come back per local triangle in corner order; ok is false when the iteration does not reach abfTolerance within abfMaxIter steps.
func solveABFChart(ch sceneuvlscm.LscmChart) ([][3]float64, bool) {
	nt, nv := len(ch.LocalTri), len(ch.VertPos)
	if nt == 0 {
		return nil, false
	}
	na := 3 * nt

	// A vertex is interior when every edge it lies on is shared by exactly two triangles of the chart.
	onBoundary := make([]bool, nv)
	for e, n := range ch.SplitEdges {
		if n != 2 {
			onBoundary[e[0]], onBoundary[e[1]] = true, true
		}
	}
	interior := make([]int, nv)
	nInt := 0
	for v := range nv {
		interior[v] = -1
		if !onBoundary[v] {
			interior[v] = nInt
			nInt++
		}
	}
	if nInt == nv {
		// A chart without boundary has no flat triangulation.
		return nil, false
	}

	// Target angles: the 3D corner angles, with a degenerate triangle's replaced by equal thirds, a corner above abfMaxTarget lowered to it (its triangle's other corners taking up the difference in proportion), every corner raised to abfMinTarget and, around an interior vertex, all scaled to sum to 2 pi.
	beta := make([]float64, na)
	vertSum := make([]float64, nv)
	for t, tri := range ch.LocalTri {
		b := beta[3*t : 3*t+3]
		for k := range 3 {
			b[k] = abfCornerAngle(ch.VertPos[tri[k]], ch.VertPos[tri[(k+1)%3]], ch.VertPos[tri[(k+2)%3]])
		}
		if !(math.Abs(b[0]+b[1]+b[2]-math.Pi) < 1e-6) {
			b[0], b[1], b[2] = math.Pi/3, math.Pi/3, math.Pi/3
		}
		for k := range 3 {
			if b[k] > abfMaxTarget {
				k1, k2 := (k+1)%3, (k+2)%3
				if rest := b[k1] + b[k2]; rest > 0 {
					f := (math.Pi - abfMaxTarget) / rest
					b[k1], b[k2] = b[k1]*f, b[k2]*f
				} else {
					b[k1], b[k2] = 0.5*(math.Pi-abfMaxTarget), 0.5*(math.Pi-abfMaxTarget)
				}
				b[k] = abfMaxTarget
			}
		}
		for k := range 3 {
			b[k] = max(b[k], abfMinTarget)
			vertSum[tri[k]] += b[k]
		}
	}
	for t, tri := range ch.LocalTri {
		for k := range 3 {
			if v := tri[k]; interior[v] >= 0 {
				beta[3*t+k] *= 2 * math.Pi / vertSum[v]
			}
		}
	}

	// invLambda is the inverse of the diagonal Hessian Lambda = 2/beta^2 of the energy.
	invLambda := make([]float64, na)
	alpha := make([]float64, na)
	for a, b := range beta {
		invLambda[a] = 0.5 * b * b
		alpha[a] = b
	}

	nc := 2 * nInt // rows 2i (angle sum) and 2i+1 (sine products) of interior vertex i
	lamTri := make([]float64, nt)
	lamVert := make([]float64, nc)
	sinA := make([]float64, na)
	cotA := make([]float64, na)
	prodNext := make([]float64, nInt)
	prodPrev := make([]float64, nInt)
	jac := make([][3]abfEntry, na)
	jacN := make([]int, na)
	grad := make([]float64, na)
	cTri := make([]float64, nt)
	cVert := make([]float64, nc)
	invS := make([]float64, nt)
	mu := make([]float64, nt)
	rows := make([]map[int]float64, nc)

	for iter := 0; ; iter++ {
		for a, x := range alpha {
			sinA[a] = math.Sin(x)
			cotA[a] = math.Cos(x) / sinA[a]
		}
		for i := range nInt {
			prodNext[i], prodPrev[i] = 1, 1
		}
		clear(cVert)
		for t, tri := range ch.LocalTri {
			for k := range 3 {
				if i := interior[tri[k]]; i >= 0 {
					prodNext[i] *= sinA[3*t+(k+1)%3]
					prodPrev[i] *= sinA[3*t+(k+2)%3]
					cVert[2*i] += alpha[3*t+k]
				}
			}
		}

		// Constraint Jacobian columns: an angle enters its own vertex's angle sum, the sine products of the next vertex (where it is the angle before) and of the previous vertex (where it is the angle after).
		for t, tri := range ch.LocalTri {
			for k := range 3 {
				a := 3*t + k
				n := 0
				if i := interior[tri[k]]; i >= 0 {
					jac[a][n] = abfEntry{2 * i, 1}
					n++
				}
				if i := interior[tri[(k+1)%3]]; i >= 0 {
					jac[a][n] = abfEntry{2*i + 1, -cotA[a] * prodPrev[i]}
					n++
				}
				if i := interior[tri[(k+2)%3]]; i >= 0 {
					jac[a][n] = abfEntry{2*i + 1, cotA[a] * prodNext[i]}
					n++
				}
				jacN[a] = n
			}
		}

		// Gradient of the Lagrangian: with respect to the angles, then the constraints themselves.
		sq := 0.0
		for t := range nt {
			cTri[t] = alpha[3*t] + alpha[3*t+1] + alpha[3*t+2] - math.Pi
			sq += cTri[t] * cTri[t]
			for k := range 3 {
				a := 3*t + k
				g := 2*(alpha[a]-beta[a])/(beta[a]*beta[a]) + lamTri[t]
				for _, e := range jac[a][:jacN[a]] {
					g += e.val * lamVert[e.row]
				}
				grad[a] = g
				sq += g * g
			}
		}
		for i := range nInt {
			cVert[2*i] -= 2 * math.Pi
			cVert[2*i+1] = prodNext[i] - prodPrev[i]
			sq += cVert[2*i]*cVert[2*i] + cVert[2*i+1]*cVert[2*i+1]
		}
		if math.IsNaN(sq) || math.IsInf(sq, 0) {
			return nil, false
		}
		if math.Sqrt(sq/float64(na)) <= abfTolerance {
			break
		}
		if iter >= abfMaxIter {
			return nil, false
		}

		// Newton step on [Lambda J^T; J 0] [dAlpha; dLambda] = [b1; b2] with b1 = -grad and b2 = -C. Per triangle, with D = Lambda^-1 and s the sum of its three D, eliminating the triangle multiplier leaves dAlpha_k = D_k (q_k - (sum_j D_j q_j - b2_tri) / s) where q = b1 - J2^T dLambda2, so J2 dAlpha = -C_vert is the reduced system below.
		for t := range nt {
			d0, d1, d2 := invLambda[3*t], invLambda[3*t+1], invLambda[3*t+2]
			invS[t] = 1 / (d0 + d1 + d2)
			mu[t] = (-d0*grad[3*t] - d1*grad[3*t+1] - d2*grad[3*t+2] + cTri[t]) * invS[t]
		}
		dLamVert := make([]float64, nc)
		if nc > 0 {
			rhs := make([]float64, nc)
			for i := range rows {
				rows[i] = make(map[int]float64, 16)
			}
			for t := range nt {
				for k := range 3 {
					a := 3*t + k
					ck := invLambda[a] * (-grad[a] - mu[t])
					for _, e := range jac[a][:jacN[a]] {
						rhs[e.row] += e.val * ck
					}
					// J2 (D - D D^T / s) J2^T for this triangle's three angles.
					for l := range 3 {
						b := 3*t + l
						m := -invLambda[a] * invLambda[b] * invS[t]
						if l == k {
							m += invLambda[a]
						}
						for _, e1 := range jac[a][:jacN[a]] {
							row := rows[e1.row]
							for _, e2 := range jac[b][:jacN[b]] {
								row[e2.row] += e1.val * m * e2.val
							}
						}
					}
				}
			}
			for r := range nc {
				rhs[r] += cVert[r]
			}
			dLamVert = sceneuvlscm.SolvePCG(sceneuvlscm.BuildCSR(rows), rhs, 1e-12, 4*nc+1000)
		}
		for t := range nt {
			var q [3]float64
			dq := 0.0
			for k := range 3 {
				a := 3*t + k
				q[k] = -grad[a]
				for _, e := range jac[a][:jacN[a]] {
					q[k] -= e.val * dLamVert[e.row]
				}
				dq += invLambda[a] * q[k]
			}
			dLamTri := (dq + cTri[t]) * invS[t]
			lamTri[t] += dLamTri
			for k := range 3 {
				a := 3*t + k
				alpha[a] = min(max(alpha[a]+invLambda[a]*(q[k]-dLamTri), abfMinSolved), math.Pi-abfMinSolved)
			}
		}
		for r := range nc {
			lamVert[r] += dLamVert[r]
		}
	}

	angles := make([][3]float64, nt)
	for t := range nt {
		angles[t] = [3]float64{alpha[3*t], alpha[3*t+1], alpha[3*t+2]}
	}
	return angles, true
}
