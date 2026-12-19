package scenecamsolve

import "math"

// vec2, vec3 and mat3 are the small fixed-size types the solvers work in, in float64; a mat3 is row-major.
type (
	vec2 = [2]float64
	vec3 = [3]float64
	mat3 = [3][3]float64
)

func dot(a, b vec3) float64 { return a[0]*b[0] + a[1]*b[1] + a[2]*b[2] }

func sub(a, b vec3) vec3 { return vec3{a[0] - b[0], a[1] - b[1], a[2] - b[2]} }

func add(a, b vec3) vec3 { return vec3{a[0] + b[0], a[1] + b[1], a[2] + b[2]} }

func scale(a vec3, s float64) vec3 { return vec3{a[0] * s, a[1] * s, a[2] * s} }

func cross(a, b vec3) vec3 {
	return vec3{a[1]*b[2] - a[2]*b[1], a[2]*b[0] - a[0]*b[2], a[0]*b[1] - a[1]*b[0]}
}

func norm(a vec3) float64 { return math.Sqrt(dot(a, a)) }

func unit(a vec3) vec3 {
	if n := norm(a); n > 0 {
		return scale(a, 1/n)
	}
	return a
}

func mulMV(m mat3, v vec3) vec3 {
	return vec3{dot(m[0], v), dot(m[1], v), dot(m[2], v)}
}

func mulMM(a, b mat3) mat3 {
	var out mat3
	for i := range 3 {
		for j := range 3 {
			out[i][j] = a[i][0]*b[0][j] + a[i][1]*b[1][j] + a[i][2]*b[2][j]
		}
	}
	return out
}

func transpose(m mat3) mat3 {
	return mat3{{m[0][0], m[1][0], m[2][0]}, {m[0][1], m[1][1], m[2][1]}, {m[0][2], m[1][2], m[2][2]}}
}

func det3(m mat3) float64 { return dot(m[0], cross(m[1], m[2])) }

// inverse3 is m's inverse, and false when m is singular.
func inverse3(m mat3) (mat3, bool) {
	d := det3(m)
	if d == 0 || math.IsNaN(d) {
		return mat3{}, false
	}
	c0, c1, c2 := cross(m[1], m[2]), cross(m[2], m[0]), cross(m[0], m[1])
	return transpose(mat3{scale(c0, 1/d), scale(c1, 1/d), scale(c2, 1/d)}), true
}

// rodrigues is the rotation by |w| radians about w.
func rodrigues(w vec3) mat3 {
	th := norm(w)
	if th < 1e-300 {
		return mat3{{1, 0, 0}, {0, 1, 0}, {0, 0, 1}}
	}
	k := scale(w, 1/th)
	s, c := math.Sincos(th)
	t := 1 - c
	return mat3{
		{c + k[0]*k[0]*t, k[0]*k[1]*t - k[2]*s, k[0]*k[2]*t + k[1]*s},
		{k[1]*k[0]*t + k[2]*s, c + k[1]*k[1]*t, k[1]*k[2]*t - k[0]*s},
		{k[2]*k[0]*t - k[1]*s, k[2]*k[1]*t + k[0]*s, c + k[2]*k[2]*t},
	}
}

// angleBetween is the angle, in radians, of the rotation that takes a to b.
func angleBetween(a, b mat3) float64 {
	r := mulMM(b, transpose(a))
	c := (r[0][0] + r[1][1] + r[2][2] - 1) / 2
	return math.Acos(max(-1, min(1, c)))
}

// symEigen is the eigen decomposition of the symmetric n x n row-major matrix a by cyclic Jacobi rotations: the eigenvalues in ascending order and, column k of vecs (row-major n x n), the unit eigenvector of value k.
func symEigen(a []float64, n int) (vals, vecs []float64) {
	m := append([]float64(nil), a...)
	v := make([]float64, n*n)
	for i := range n {
		v[i*n+i] = 1
	}
	total := 0.0
	for _, x := range m {
		total += x * x
	}
	for sweep := 0; sweep < 100; sweep++ {
		off := 0.0
		for i := range n {
			for j := i + 1; j < n; j++ {
				off += m[i*n+j] * m[i*n+j]
			}
		}
		if off <= 1e-32*total {
			break
		}
		for p := range n {
			for q := p + 1; q < n; q++ {
				apq := m[p*n+q]
				if math.Abs(apq) < 1e-300 {
					continue
				}
				theta := (m[q*n+q] - m[p*n+p]) / (2 * apq)
				t := 1 / (math.Abs(theta) + math.Sqrt(theta*theta+1))
				if theta < 0 {
					t = -t
				}
				c := 1 / math.Sqrt(t*t+1)
				s := t * c
				for k := range n {
					mkp, mkq := m[k*n+p], m[k*n+q]
					m[k*n+p], m[k*n+q] = c*mkp-s*mkq, s*mkp+c*mkq
				}
				for k := range n {
					mpk, mqk := m[p*n+k], m[q*n+k]
					m[p*n+k], m[q*n+k] = c*mpk-s*mqk, s*mpk+c*mqk
				}
				for k := range n {
					vkp, vkq := v[k*n+p], v[k*n+q]
					v[k*n+p], v[k*n+q] = c*vkp-s*vkq, s*vkp+c*vkq
				}
			}
		}
	}
	order := make([]int, n)
	for i := range order {
		order[i] = i
	}
	// Insertion sort keeps equal eigenvalues in a fixed order.
	for i := 1; i < n; i++ {
		for j := i; j > 0 && m[order[j]*n+order[j]] < m[order[j-1]*n+order[j-1]]; j-- {
			order[j], order[j-1] = order[j-1], order[j]
		}
	}
	vals = make([]float64, n)
	vecs = make([]float64, n*n)
	for k, o := range order {
		vals[k] = m[o*n+o]
		for i := range n {
			vecs[i*n+k] = v[i*n+o]
		}
	}
	return vals, vecs
}

// nearestRotation is the rotation nearest m in the Frobenius norm, m (mᵀm)^(-1/2), and false when m is singular or a reflection.
func nearestRotation(m mat3) (mat3, bool) {
	mtm := mulMM(transpose(m), m)
	vals, vecs := symEigen([]float64{mtm[0][0], mtm[0][1], mtm[0][2], mtm[1][0], mtm[1][1], mtm[1][2], mtm[2][0], mtm[2][1], mtm[2][2]}, 3)
	if !(vals[0] > 1e-12*vals[2]) || det3(m) <= 0 {
		return mat3{}, false
	}
	var inv mat3
	for i := range 3 {
		for j := range 3 {
			for k := range 3 {
				inv[i][j] += vecs[i*3+k] * vecs[j*3+k] / math.Sqrt(vals[k])
			}
		}
	}
	return mulMM(m, inv), true
}

// solveLinear solves the n x n row-major system a x = b by Gaussian elimination with partial pivoting, and reports false when a is singular.
func solveLinear(a []float64, b []float64, n int) ([]float64, bool) {
	m := append([]float64(nil), a...)
	x := append([]float64(nil), b...)
	for c := range n {
		p := c
		for r := c + 1; r < n; r++ {
			if math.Abs(m[r*n+c]) > math.Abs(m[p*n+c]) {
				p = r
			}
		}
		if math.Abs(m[p*n+c]) < 1e-300 {
			return nil, false
		}
		if p != c {
			for k := range n {
				m[c*n+k], m[p*n+k] = m[p*n+k], m[c*n+k]
			}
			x[c], x[p] = x[p], x[c]
		}
		for r := c + 1; r < n; r++ {
			f := m[r*n+c] / m[c*n+c]
			for k := c; k < n; k++ {
				m[r*n+k] -= f * m[c*n+k]
			}
			x[r] -= f * x[c]
		}
	}
	for c := n - 1; c >= 0; c-- {
		for k := c + 1; k < n; k++ {
			x[c] -= m[c*n+k] * x[k]
		}
		x[c] /= m[c*n+c]
	}
	return x, true
}
