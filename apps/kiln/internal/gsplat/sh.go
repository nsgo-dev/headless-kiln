package gsplat

import "math"

// shBasis evaluates the real spherical harmonics of band l (1 to 3) at unit direction d, in the order and with the signs of the 3DGS reference renderer (sh_utils.py), whose f_rest coefficients they weight.
func shBasis(l int, d [3]float64) []float64 {
	x, y, z := d[0], d[1], d[2]
	switch l {
	case 1:
		const c1 = 0.4886025119029199
		return []float64{-c1 * y, c1 * z, -c1 * x}
	case 2:
		xx, yy, zz := x*x, y*y, z*z
		return []float64{
			1.0925484305920792 * x * y,
			-1.0925484305920792 * y * z,
			0.31539156525252005 * (2*zz - xx - yy),
			-1.0925484305920792 * x * z,
			0.5462742152960396 * (xx - yy),
		}
	}
	xx, yy, zz := x*x, y*y, z*z
	return []float64{
		-0.5900435899266435 * y * (3*xx - yy),
		2.890611442640554 * x * y * z,
		-0.4570457994644658 * y * (4*zz - xx - yy),
		0.3731763325901154 * z * (2*zz - 3*xx - 3*yy),
		-0.4570457994644658 * x * (4*zz - xx - yy),
		1.445305721320277 * z * (xx - yy),
		-0.5900435899266435 * x * (xx - 3*yy),
	}
}

// shSamples are the directions the band rotations are fitted on: a Fibonacci sphere, far more than the seven functions of band 3 and in no symmetric arrangement that could hide one.
var shSamples = func() [][3]float64 {
	const n = 64
	out := make([][3]float64, n)
	golden := math.Pi * (3 - math.Sqrt(5))
	for i := range n {
		y := 1 - 2*(float64(i)+0.5)/n
		r := math.Sqrt(1 - y*y)
		a := golden * float64(i)
		out[i] = [3]float64{r * math.Cos(a), y, r * math.Sin(a)}
	}
	return out
}()

// shRotations returns, for bands 1 to 3, the matrix T taking a band's coefficients to those of the same colour function turned by rotation m: the turned function at d is the original at mᵀd, so T solves Y(d)·T c = Y(mᵀd)·c over shSamples in the least-squares sense, which is exact since each band is closed under rotation.
func shRotations(m [3][3]float64) [3][][]float64 {
	var out [3][][]float64
	for l := 1; l <= 3; l++ {
		w := 2*l + 1
		ata := make([][]float64, w)
		atb := make([][]float64, w)
		for i := range w {
			ata[i] = make([]float64, w)
			atb[i] = make([]float64, w)
		}
		for _, d := range shSamples {
			var back [3]float64
			for k := range 3 {
				back[k] = m[0][k]*d[0] + m[1][k]*d[1] + m[2][k]*d[2]
			}
			a, b := shBasis(l, d), shBasis(l, back)
			for i := range w {
				for j := range w {
					ata[i][j] += a[i] * a[j]
					atb[i][j] += a[i] * b[j]
				}
			}
		}
		out[l-1] = solve(ata, atb)
	}
	return out
}

// solve returns X with a·X = b by Gauss-Jordan elimination with partial pivoting; a is square and well conditioned here.
func solve(a, b [][]float64) [][]float64 {
	n := len(a)
	for col := range n {
		p := col
		for r := col + 1; r < n; r++ {
			if math.Abs(a[r][col]) > math.Abs(a[p][col]) {
				p = r
			}
		}
		a[col], a[p] = a[p], a[col]
		b[col], b[p] = b[p], b[col]
		inv := 1 / a[col][col]
		for j := range n {
			a[col][j] *= inv
			b[col][j] *= inv
		}
		for r := range n {
			if r == col || a[r][col] == 0 {
				continue
			}
			f := a[r][col]
			for j := range n {
				a[r][j] -= f * a[col][j]
				b[r][j] -= f * b[col][j]
			}
		}
	}
	return b
}

// rotateRest turns one splat's higher coefficients, per channel per band, by the band matrices t.
func rotateRest(rest []float32, perChannel int, t [3][][]float64) {
	var tmp [7]float64
	for ch := range 3 {
		c := rest[ch*perChannel : (ch+1)*perChannel]
		start := 0
		for l := 1; l <= 3 && start < perChannel; l++ {
			w := 2*l + 1
			band := c[start : start+w]
			for i := range w {
				s := 0.0
				for j := range w {
					s += t[l-1][i][j] * float64(band[j])
				}
				tmp[i] = s
			}
			for i := range w {
				band[i] = float32(tmp[i])
			}
			start += w
		}
	}
}
