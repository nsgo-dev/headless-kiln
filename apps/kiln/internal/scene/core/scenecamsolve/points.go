package scenecamsolve

import (
	"fmt"
	"math"
)

// PointsInput is what SolvePoints reads: a Width x Height image, at least six pixels and the world points they show, not all on one plane, and optionally the principal point.
type PointsInput struct {
	Width, Height int
	Pixels        [][2]float64
	Points        [][3]float64
	// Principal is the principal point, held fixed while refining; nil takes the image's centre.
	Principal *[2]float64
}

// MinPoints is the fewest correspondences SolvePoints takes: the projection matrix has eleven degrees of freedom, two per point.
const MinPoints = 6

// SolvePoints matches a camera to point correspondences. The normalized direct linear transform solves the 3x4 projection matrix as the null vector of the correspondences' equations, after moving the pixels and points to their centroids and scaling them to a mean distance of √2 and √3; an RQ decomposition of its left 3x3 block gives the intrinsics and rotation and its null space the camera's centre. Damped Gauss-Newton (Levenberg-Marquardt) then refines the focal length, rotation and position, with square pixels, no skew and the principal point fixed, to minimise the squared reprojection error.
func SolvePoints(in PointsInput) (Solution, error) {
	n := len(in.Pixels)
	if in.Width <= 0 || in.Height <= 0 {
		return Solution{}, fmt.Errorf("the image is %dx%d; it needs a positive size", in.Width, in.Height)
	}
	if n != len(in.Points) {
		return Solution{}, fmt.Errorf("%d pixels for %d points", n, len(in.Points))
	}
	if n < MinPoints {
		return Solution{}, fmt.Errorf("%d correspondences; the direct linear transform needs at least %d", n, MinPoints)
	}
	for i := range n {
		for _, v := range append(in.Pixels[i][:], in.Points[i][:]...) {
			if math.IsNaN(v) || math.IsInf(v, 0) {
				return Solution{}, fmt.Errorf("correspondence %d has a coordinate that is not a finite number", i)
			}
		}
	}
	// The points' spread: the smallest eigenvalue of their covariance against the largest says how flat they are.
	var m3 vec3
	for _, p := range in.Points {
		m3 = add(m3, p)
	}
	m3 = scale(m3, 1/float64(n))
	cov := make([]float64, 9)
	for _, p := range in.Points {
		d := sub(p, m3)
		for i := range 3 {
			for j := range 3 {
				cov[i*3+j] += d[i] * d[j]
			}
		}
	}
	ev, _ := symEigen(cov, 3)
	if !(ev[2] > 0) || ev[0] < 1e-6*ev[2] {
		what := "one plane"
		if ev[1] < 1e-6*ev[2] {
			what = "one line"
		}
		return Solution{}, fmt.Errorf("the %d points lie on %s, which leaves the direct linear transform without a unique camera; add points off it, or give vanishing lines instead", n, what)
	}
	var m2 vec2
	for _, p := range in.Pixels {
		m2[0] += p[0] / float64(n)
		m2[1] += p[1] / float64(n)
	}
	d2, d3 := 0.0, 0.0
	for i := range n {
		d2 += math.Hypot(in.Pixels[i][0]-m2[0], in.Pixels[i][1]-m2[1]) / float64(n)
		d3 += norm(sub(in.Points[i], m3)) / float64(n)
	}
	if !(d2 > 0) {
		return Solution{}, fmt.Errorf("every pixel is the same; give the image point of each world point")
	}
	s2, s3 := math.Sqrt2/d2, math.Sqrt(3)/d3
	ata := make([]float64, 144)
	for i := range n {
		X := scale(sub(in.Points[i], m3), s3)
		x, y := (in.Pixels[i][0]-m2[0])*s2, (in.Pixels[i][1]-m2[1])*s2
		rows := [2][12]float64{
			{X[0], X[1], X[2], 1, 0, 0, 0, 0, -x * X[0], -x * X[1], -x * X[2], -x},
			{0, 0, 0, 0, X[0], X[1], X[2], 1, -y * X[0], -y * X[1], -y * X[2], -y},
		}
		for _, r := range rows {
			for a := range 12 {
				for b := range 12 {
					ata[a*12+b] += r[a] * r[b]
				}
			}
		}
	}
	_, vecs := symEigen(ata, 12)
	var ph [3][4]float64
	for k := range 12 {
		ph[k/4][k%4] = vecs[k*12]
	}
	// P = T2⁻¹ P̂ T3.
	var t3 [4][4]float64
	for i := range 3 {
		t3[i][i] = s3
		t3[i][3] = -s3 * m3[i]
	}
	t3[3][3] = 1
	t2inv := [3][3]float64{{1 / s2, 0, m2[0]}, {0, 1 / s2, m2[1]}, {0, 0, 1}}
	var tmp, p [3][4]float64
	for i := range 3 {
		for j := range 4 {
			for k := range 4 {
				tmp[i][j] += ph[i][k] * t3[k][j]
			}
		}
	}
	for i := range 3 {
		for j := range 4 {
			for k := range 3 {
				p[i][j] += t2inv[i][k] * tmp[k][j]
			}
		}
	}
	// The sign that puts the points in front of the camera.
	depthSum := 0.0
	for _, X := range in.Points {
		depthSum += p[2][0]*X[0] + p[2][1]*X[1] + p[2][2]*X[2] + p[2][3]
	}
	if depthSum < 0 {
		for i := range 3 {
			for j := range 4 {
				p[i][j] = -p[i][j]
			}
		}
	}
	m := mat3{{p[0][0], p[0][1], p[0][2]}, {p[1][0], p[1][1], p[1][2]}, {p[2][0], p[2][1], p[2][2]}}
	l := norm(m[2])
	if !(l > 0) {
		return Solution{}, fmt.Errorf("the correspondences give no projection; check that each pixel matches its point")
	}
	for i := range 3 {
		m[i] = scale(m[i], 1/l)
		p[i][3] /= l
	}
	// RQ: m = K R with K upper triangular, positive on its diagonal; R's rows are the camera's right, down and forward axes.
	r3 := m[2]
	cy := dot(m[1], r3)
	u := sub(m[1], scale(r3, cy))
	fy := norm(u)
	r2 := scale(u, 1/fy)
	cx := dot(m[0], r3)
	skew := dot(m[0], r2)
	u = sub(sub(m[0], scale(r3, cx)), scale(r2, skew))
	fx := norm(u)
	r1 := scale(u, 1/fx)
	R := mat3{r1, r2, r3}
	if det3(R) <= 0 || !(fx > 0) || !(fy > 0) {
		return Solution{}, fmt.Errorf("the correspondences describe a mirrored view, which no camera sees; check that each pixel matches its point and that the points use +Y up")
	}
	minv, ok := inverse3(m)
	if !ok {
		return Solution{}, fmt.Errorf("the correspondences give a singular projection; add points spread in depth")
	}
	pos := scale(mulMV(minv, vec3{p[0][3], p[1][3], p[2][3]}), -1)
	pp := vec2{float64(in.Width) / 2, float64(in.Height) / 2}
	if in.Principal != nil {
		pp = *in.Principal
	}
	rot := mat3{r1, scale(r2, -1), scale(r3, -1)}
	f := (fx + fy) / 2
	f, rot, pos = refinePoints(in.Pixels, in.Points, f, pp, rot, pos)
	sol := Solution{Method: "points", Camera: cameraFrom(f, pp, rot, pos), Scaled: true}
	for i, X := range in.Points {
		q, z := sol.Camera.Project(X)
		if !(z > 0) {
			return Solution{}, fmt.Errorf("point %d lies behind the solved camera; check that each pixel matches its point", i)
		}
		sol.Residuals = append(sol.Residuals, Residual{Kind: "point", Index: i, Pixels: math.Hypot(q[0]-in.Pixels[i][0], q[1]-in.Pixels[i][1])})
	}
	sol.summarise()
	return sol, nil
}

// refinePoints minimises the squared reprojection error over the focal length, a rotation applied before rot and the position by Levenberg-Marquardt with forward-difference Jacobians, the principal point fixed.
func refinePoints(px [][2]float64, pts [][3]float64, f float64, pp vec2, rot mat3, pos vec3) (float64, mat3, vec3) {
	const np = 7
	params := func(th [np]float64) (float64, mat3, vec3) {
		return th[0], mulMM(rodrigues(vec3{th[1], th[2], th[3]}), rot), vec3{th[4], th[5], th[6]}
	}
	resid := func(th [np]float64, out []float64) float64 {
		f, r, c := params(th)
		sum := 0.0
		for i, X := range pts {
			q, z := project(f, pp, r, c, X)
			if !(z > 0) {
				q = vec2{math.Inf(1), math.Inf(1)}
			}
			out[2*i], out[2*i+1] = q[0]-px[i][0], q[1]-px[i][1]
			sum += out[2*i]*out[2*i] + out[2*i+1]*out[2*i+1]
		}
		if math.IsNaN(sum) {
			return math.Inf(1)
		}
		return sum
	}
	th := [np]float64{f, 0, 0, 0, pos[0], pos[1], pos[2]}
	m := 2 * len(pts)
	r, rt := make([]float64, m), make([]float64, m)
	jac := make([]float64, m*np)
	cost := resid(th, r)
	lambda := 1e-3
	for iter := 0; iter < 200 && lambda < 1e12; iter++ {
		steps := [np]float64{1e-6 * f, 1e-7, 1e-7, 1e-7}
		sc := max(1, norm(vec3{th[4], th[5], th[6]}))
		for k := 4; k < np; k++ {
			steps[k] = 1e-7 * sc
		}
		for k := range np {
			t := th
			t[k] += steps[k]
			resid(t, rt)
			for i := range m {
				jac[i*np+k] = (rt[i] - r[i]) / steps[k]
			}
		}
		var h [np * np]float64
		var g [np]float64
		for i := range m {
			for a := range np {
				g[a] += jac[i*np+a] * r[i]
				for b := range np {
					h[a*np+b] += jac[i*np+a] * jac[i*np+b]
				}
			}
		}
		improved := false
		for lambda < 1e12 {
			damped := h
			rhs := make([]float64, np)
			for a := range np {
				damped[a*np+a] += lambda * max(h[a*np+a], 1e-12)
				rhs[a] = -g[a]
			}
			delta, ok := solveLinear(damped[:], rhs, np)
			if !ok {
				lambda *= 10
				continue
			}
			t := th
			for a := range np {
				t[a] += delta[a]
			}
			c := resid(t, rt)
			if c < cost {
				small := cost-c < 1e-12*cost
				th, cost = t, c
				copy(r, rt)
				lambda = max(lambda/10, 1e-12)
				improved = !small
				break
			}
			lambda *= 10
		}
		if !improved {
			break
		}
	}
	f, rr, c := params(th)
	// Re-orthonormalise the rotation the small updates built up.
	if q, ok := nearestRotation(rr); ok {
		rr = q
	}
	return f, rr, c
}
