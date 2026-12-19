package templatewrap

import "math"

type v3 = [3]float64

func add(a, b v3) v3           { return v3{a[0] + b[0], a[1] + b[1], a[2] + b[2]} }
func sub(a, b v3) v3           { return v3{a[0] - b[0], a[1] - b[1], a[2] - b[2]} }
func scale(a v3, s float64) v3 { return v3{a[0] * s, a[1] * s, a[2] * s} }
func dot(a, b v3) float64      { return a[0]*b[0] + a[1]*b[1] + a[2]*b[2] }
func norm(a v3) float64        { return math.Sqrt(dot(a, a)) }
func cross(a, b v3) v3 {
	return v3{a[1]*b[2] - a[2]*b[1], a[2]*b[0] - a[0]*b[2], a[0]*b[1] - a[1]*b[0]}
}

func unit(a v3) v3 {
	if l := norm(a); l > 0 {
		return scale(a, 1/l)
	}
	return v3{}
}

func dist(a, b v3) float64 { return norm(sub(a, b)) }

// m3 is a 3x3 matrix, m[row][col].
type m3 [3][3]float64

func ident3() m3 { return m3{{1, 0, 0}, {0, 1, 0}, {0, 0, 1}} }

func (m m3) mul(v v3) v3 {
	return v3{
		m[0][0]*v[0] + m[0][1]*v[1] + m[0][2]*v[2],
		m[1][0]*v[0] + m[1][1]*v[1] + m[1][2]*v[2],
		m[2][0]*v[0] + m[2][1]*v[1] + m[2][2]*v[2],
	}
}

func (m m3) mulM(b m3) m3 {
	var r m3
	for i := range 3 {
		for j := range 3 {
			for k := range 3 {
				r[i][j] += m[i][k] * b[k][j]
			}
		}
	}
	return r
}

func (m m3) transpose() m3 {
	var r m3
	for i := range 3 {
		for j := range 3 {
			r[i][j] = m[j][i]
		}
	}
	return r
}

func (m m3) col(j int) v3 { return v3{m[0][j], m[1][j], m[2][j]} }

func (m m3) det() float64 { return dot(m.col(0), cross(m.col(1), m.col(2))) }

// cofactor is det(m) * m^-T, which carries a surface normal through m even when m is singular.
func (m m3) cofactor() m3 {
	c0, c1, c2 := cross(m.col(1), m.col(2)), cross(m.col(2), m.col(0)), cross(m.col(0), m.col(1))
	return m3{{c0[0], c1[0], c2[0]}, {c0[1], c1[1], c2[1]}, {c0[2], c1[2], c2[2]}}
}

func (m m3) inverse() (m3, bool) {
	d := m.det()
	if math.Abs(d) < 1e-300 {
		return m3{}, false
	}
	return m.cofactor().transpose().scaled(1 / d), true
}

func (m m3) scaled(s float64) m3 {
	for i := range 3 {
		for j := range 3 {
			m[i][j] *= s
		}
	}
	return m
}

// jacobiEigen returns the eigenvalues of the symmetric n x n matrix a (n <= 4), largest first, and the matching unit eigenvectors as the columns of vecs, by cyclic Jacobi rotations. The order of the sweeps is fixed, so the result is deterministic.
func jacobiEigen(a [4][4]float64, n int) (vals [4]float64, vecs [4][4]float64) {
	for i := range n {
		vecs[i][i] = 1
	}
	for sweep := 0; sweep < 64; sweep++ {
		off := 0.0
		for p := range n {
			for q := p + 1; q < n; q++ {
				off += a[p][q] * a[p][q]
			}
		}
		if off < 1e-30 {
			break
		}
		for p := range n {
			for q := p + 1; q < n; q++ {
				if math.Abs(a[p][q]) < 1e-300 {
					continue
				}
				theta := (a[q][q] - a[p][p]) / (2 * a[p][q])
				t := 1 / (math.Abs(theta) + math.Sqrt(theta*theta+1))
				if theta < 0 {
					t = -t
				}
				c := 1 / math.Sqrt(t*t+1)
				s := t * c
				for k := range n {
					akp, akq := a[k][p], a[k][q]
					a[k][p] = c*akp - s*akq
					a[k][q] = s*akp + c*akq
				}
				for k := range n {
					apk, aqk := a[p][k], a[q][k]
					a[p][k] = c*apk - s*aqk
					a[q][k] = s*apk + c*aqk
				}
				for k := range n {
					vkp, vkq := vecs[k][p], vecs[k][q]
					vecs[k][p] = c*vkp - s*vkq
					vecs[k][q] = s*vkp + c*vkq
				}
			}
		}
	}
	for i := range n {
		vals[i] = a[i][i]
	}
	// Selection sort, largest first; ties keep their index order.
	for i := range n {
		best := i
		for j := i + 1; j < n; j++ {
			if vals[j] > vals[best] {
				best = j
			}
		}
		if best != i {
			vals[i], vals[best] = vals[best], vals[i]
			for k := range n {
				vecs[k][i], vecs[k][best] = vecs[k][best], vecs[k][i]
			}
		}
	}
	return vals, vecs
}

// inverse4 inverts the 4x4 matrix a by Gauss-Jordan elimination with partial pivoting, reporting false when it is singular.
func inverse4(a [4][4]float64) ([4][4]float64, bool) {
	var inv [4][4]float64
	for i := range 4 {
		inv[i][i] = 1
	}
	for c := range 4 {
		p := c
		for r := c + 1; r < 4; r++ {
			if math.Abs(a[r][c]) > math.Abs(a[p][c]) {
				p = r
			}
		}
		if math.Abs(a[p][c]) < 1e-300 {
			return inv, false
		}
		a[c], a[p] = a[p], a[c]
		inv[c], inv[p] = inv[p], inv[c]
		d := 1 / a[c][c]
		for k := range 4 {
			a[c][k] *= d
			inv[c][k] *= d
		}
		for r := range 4 {
			if r == c || a[r][c] == 0 {
				continue
			}
			f := a[r][c]
			for k := range 4 {
				a[r][k] -= f * a[c][k]
				inv[r][k] -= f * inv[c][k]
			}
		}
	}
	return inv, true
}

// rotationBetween is the smallest rotation taking unit vector a onto unit vector b.
func rotationBetween(a, b v3) m3 {
	v := cross(a, b)
	c := dot(a, b)
	if c < -1+1e-12 {
		// Opposite: turn half way round any axis perpendicular to a.
		axis := cross(a, v3{1, 0, 0})
		if norm(axis) < 1e-6 {
			axis = cross(a, v3{0, 1, 0})
		}
		axis = unit(axis)
		var r m3
		for i := range 3 {
			for j := range 3 {
				r[i][j] = 2 * axis[i] * axis[j]
			}
			r[i][i] -= 1
		}
		return r
	}
	k := 1 / (1 + c)
	return m3{
		{c + v[0]*v[0]*k, v[0]*v[1]*k - v[2], v[0]*v[2]*k + v[1]},
		{v[1]*v[0]*k + v[2], c + v[1]*v[1]*k, v[1]*v[2]*k - v[0]},
		{v[2]*v[0]*k - v[1], v[2]*v[1]*k + v[0], c + v[2]*v[2]*k},
	}
}
