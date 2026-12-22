package gnfunc

import (
	"math"
	"sort"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blendgeo/gn"
)

// The matrix nodes on 4x4 transforms: combining and separating them by element or as translation, rotation and scale, inverting, multiplying, transposing, the determinant, the singular value decomposition, and transforming points and directions.

func matrixNodes() gn.Registry {
	return gn.Registry{
		"FunctionNodeCombineMatrix":      {Exec: combineMatrix},
		"FunctionNodeSeparateMatrix":     {Exec: separateMatrix},
		"FunctionNodeCombineTransform":   {Exec: combineTransform},
		"FunctionNodeSeparateTransform":  {Exec: separateTransform},
		"FunctionNodeInvertMatrix":       {Exec: invertMatrix},
		"FunctionNodeMatrixDeterminant":  {Exec: matrixDeterminant},
		"FunctionNodeMatrixMultiply":     {Exec: matrixMultiply},
		"FunctionNodeMatrixSVD":          {Exec: matrixSVD},
		"FunctionNodeProjectPoint":       {Exec: projectPoint},
		"FunctionNodeTransformDirection": {Exec: transformDirection},
		"FunctionNodeTransformPoint":     {Exec: transformPoint},
		"FunctionNodeTransposeMatrix":    {Exec: transposeMatrix},
	}
}

// elementKeys are the inputs of Combine Matrix and the outputs of Separate Matrix, column by column.
var elementKeys = func() []string {
	out := make([]string, 0, 16)
	for c := 1; c <= 4; c++ {
		for r := 1; r <= 4; r++ {
			out = append(out, "Column "+string(rune('0'+c))+" Row "+string(rune('0'+r)))
		}
	}
	return out
}()

func combineMatrix(x *gn.Exec) error {
	fs, err := ins(x, gn.TFloat, elementKeys...)
	if err != nil {
		return err
	}
	set(x, "Matrix", gn.Map(name(x), fs, gn.TMatrix, func(c *gn.Call, i int) {
		var m gn.Mat4
		for k := range m {
			m[k] = c.Float(k, i)
		}
		c.Out(0).SetMat(i, m)
	}))
	return nil
}

func separateMatrix(x *gn.Exec) error {
	m, err := x.Field("Matrix", gn.TMatrix)
	if err != nil {
		return err
	}
	types := make([]gn.Type, 16)
	for k := range types {
		types[k] = gn.TFloat
	}
	out := gn.Function(name(x), []*gn.Field{m}, types, func(c *gn.Call, i int) {
		mm := c.Mat(0, i)
		for k := range 16 {
			c.Out(k).SetFloat(i, mm[k])
		}
	})
	setAll(x, out, elementKeys...)
	return nil
}

func combineTransform(x *gn.Exec) error {
	t, err := x.Field("Translation", gn.TVector)
	if err != nil {
		return err
	}
	r, err := x.Field("Rotation", gn.TRotation)
	if err != nil {
		return err
	}
	s, err := x.Field("Scale", gn.TVector)
	if err != nil {
		return err
	}
	set(x, "Transform", gn.Map(name(x), []*gn.Field{t, r, s}, gn.TMatrix, func(c *gn.Call, i int) {
		c.Out(0).SetMat(i, gn.Recompose(v64(c.Vec(0, i)), q64(c.Quat(1, i)).normalized().q32(), v64(c.Vec(2, i))))
	}))
	return nil
}

func separateTransform(x *gn.Exec) error {
	m, err := x.Field("Transform", gn.TMatrix)
	if err != nil {
		return err
	}
	out := gn.Function(name(x), []*gn.Field{m}, []gn.Type{gn.TVector, gn.TRotation, gn.TVector}, func(c *gn.Call, i int) {
		loc, r, s := gn.Decompose(c.Mat(0, i))
		if s[0] < 0 {
			// A reflection keeps positive scales, its rotation read from the reflected axes as they are.
			for k := range 3 {
				s[k] = -s[k]
				for row := range 3 {
					r[row][k] = -r[row][k]
				}
			}
		}
		c.Out(0).SetVec(i, v32(loc))
		c.Out(1).SetQuat(i, gn.EulerToQuat(gn.Mat3ToEuler(r)))
		c.Out(2).SetVec(i, v32(s))
	})
	setAll(x, out, "Translation", "Rotation", "Scale")
	return nil
}

// m64 is m as a row-major float64 matrix.
func m64(m gn.Mat4) [4][4]float64 {
	var out [4][4]float64
	for r := range 4 {
		for c := range 4 {
			out[r][c] = float64(m.M(r, c))
		}
	}
	return out
}

func m32(a [4][4]float64) gn.Mat4 {
	var m gn.Mat4
	for r := range 4 {
		for c := range 4 {
			m.Set(r, c, float32(a[r][c]))
		}
	}
	return m
}

// inverse4 inverts a by Gauss-Jordan elimination with partial pivoting, false when it is singular.
func inverse4(a [4][4]float64) ([4][4]float64, bool) {
	var inv [4][4]float64
	for i := range 4 {
		inv[i][i] = 1
	}
	for col := range 4 {
		p := col
		for r := col + 1; r < 4; r++ {
			if math.Abs(a[r][col]) > math.Abs(a[p][col]) {
				p = r
			}
		}
		if a[p][col] == 0 {
			return [4][4]float64{}, false
		}
		a[col], a[p] = a[p], a[col]
		inv[col], inv[p] = inv[p], inv[col]
		d := a[col][col]
		for c := range 4 {
			a[col][c] /= d
			inv[col][c] /= d
		}
		for r := range 4 {
			if r == col {
				continue
			}
			f := a[r][col]
			for c := range 4 {
				a[r][c] -= f * a[col][c]
				inv[r][c] -= f * inv[col][c]
			}
		}
	}
	return inv, true
}

// det4 is a's determinant by cofactor expansion along the first row.
func det4(a [4][4]float64) float64 {
	var d float64
	for c := range 4 {
		var m [3][3]float64
		for r := 1; r < 4; r++ {
			k := 0
			for cc := range 4 {
				if cc == c {
					continue
				}
				m[r-1][k] = a[r][cc]
				k++
			}
		}
		s := a[0][c] * det3(m)
		if c%2 == 1 {
			s = -s
		}
		d += s
	}
	return d
}

func det3(m [3][3]float64) float64 {
	return m[0][0]*(m[1][1]*m[2][2]-m[1][2]*m[2][1]) - m[0][1]*(m[1][0]*m[2][2]-m[1][2]*m[2][0]) + m[0][2]*(m[1][0]*m[2][1]-m[1][1]*m[2][0])
}

// invertMatrix gives the inverse and true, or for a singular matrix the identity and false.
func invertMatrix(x *gn.Exec) error {
	m, err := x.Field("Matrix", gn.TMatrix)
	if err != nil {
		return err
	}
	out := gn.Function(name(x), []*gn.Field{m}, []gn.Type{gn.TMatrix, gn.TBool}, func(c *gn.Call, i int) {
		inv, ok := inverse4(m64(c.Mat(0, i)))
		if !ok {
			inv = [4][4]float64{{1, 0, 0, 0}, {0, 1, 0, 0}, {0, 0, 1, 0}, {0, 0, 0, 1}}
		}
		c.Out(0).SetMat(i, m32(inv))
		c.Out(1).SetBool(i, ok)
	})
	setAll(x, out, "Matrix", "Invertible")
	return nil
}

func matrixDeterminant(x *gn.Exec) error {
	m, err := x.Field("Matrix", gn.TMatrix)
	if err != nil {
		return err
	}
	set(x, "Determinant", gn.Map(name(x), []*gn.Field{m}, gn.TFloat, func(c *gn.Call, i int) {
		c.Out(0).SetFloat(i, float32(det4(m64(c.Mat(0, i)))))
	}))
	return nil
}

func matrixMultiply(x *gn.Exec) error {
	ms, err := ins(x, gn.TMatrix, "Matrix", "Matrix_001")
	if err != nil {
		return err
	}
	set(x, "Matrix", gn.Map(name(x), ms, gn.TMatrix, func(c *gn.Call, i int) {
		a, b := m64(c.Mat(0, i)), m64(c.Mat(1, i))
		var p [4][4]float64
		for r := range 4 {
			for cc := range 4 {
				for k := range 4 {
					p[r][cc] += a[r][k] * b[k][cc]
				}
			}
		}
		c.Out(0).SetMat(i, m32(p))
	}))
	return nil
}

func transposeMatrix(x *gn.Exec) error {
	m, err := x.Field("Matrix", gn.TMatrix)
	if err != nil {
		return err
	}
	set(x, "Matrix", gn.Map(name(x), []*gn.Field{m}, gn.TMatrix, func(c *gn.Call, i int) {
		a := c.Mat(0, i)
		var t gn.Mat4
		for r := range 4 {
			for cc := range 4 {
				t.Set(r, cc, a.M(cc, r))
			}
		}
		c.Out(0).SetMat(i, t)
	}))
	return nil
}

// transform applies m to (v, w).
func transform(m gn.Mat4, v vec3, w float64) [4]float64 {
	a := m64(m)
	p := [4]float64{float64(v.X), float64(v.Y), float64(v.Z), w}
	var out [4]float64
	for r := range 4 {
		for k := range 4 {
			out[r] += a[r][k] * p[k]
		}
	}
	return out
}

func pointTransform(x *gn.Exec, vkey, out string, fn func(m gn.Mat4, v vec3) vec3) error {
	v, err := x.Field(vkey, gn.TVector)
	if err != nil {
		return err
	}
	m, err := x.Field("Transform", gn.TMatrix)
	if err != nil {
		return err
	}
	set(x, out, gn.Map(name(x), []*gn.Field{v, m}, gn.TVector, func(c *gn.Call, i int) {
		c.Out(0).SetVec(i, fn(c.Mat(1, i), c.Vec(0, i)))
	}))
	return nil
}

func transformPoint(x *gn.Exec) error {
	return pointTransform(x, "Vector", "Vector", func(m gn.Mat4, v vec3) vec3 {
		p := transform(m, v, 1)
		return v32([3]float64{p[0], p[1], p[2]})
	})
}

func transformDirection(x *gn.Exec) error {
	return pointTransform(x, "Direction", "Direction", func(m gn.Mat4, v vec3) vec3 {
		p := transform(m, v, 0)
		return v32([3]float64{p[0], p[1], p[2]})
	})
}

// projectPoint divides the transformed point by its w, even a zero one.
func projectPoint(x *gn.Exec) error {
	return pointTransform(x, "Vector", "Vector", func(m gn.Mat4, v vec3) vec3 {
		p := transform(m, v, 1)
		p[0], p[1], p[2] = p[0]/p[3], p[1]/p[3], p[2]/p[3]
		return v32([3]float64{p[0], p[1], p[2]})
	})
}

// matrixSVD decomposes the matrix's 3x3 part as U diag(S) V^T: S the singular values, largest first, U and V rotations or reflections.
func matrixSVD(x *gn.Exec) error {
	m, err := x.Field("Matrix", gn.TMatrix)
	if err != nil {
		return err
	}
	out := gn.Function(name(x), []*gn.Field{m}, []gn.Type{gn.TMatrix, gn.TVector, gn.TMatrix}, func(c *gn.Call, i int) {
		a := m64(c.Mat(0, i))
		var a3 [3][3]float64
		for r := range 3 {
			for cc := range 3 {
				a3[r][cc] = a[r][cc]
			}
		}
		u, s, v := svd3(a3)
		c.Out(0).SetMat(i, mat3To4(u))
		c.Out(1).SetVec(i, v32(s))
		c.Out(2).SetMat(i, mat3To4(v))
	})
	setAll(x, out, "U", "S", "V")
	return nil
}

func mat3To4(m [3][3]float64) gn.Mat4 {
	out := gn.Identity
	for r := range 3 {
		for c := range 3 {
			out.Set(r, c, float32(m[r][c]))
		}
	}
	return out
}

// svd3 decomposes a as u diag(s) v^T through the eigenvectors of a^T a by Jacobi rotations.
func svd3(a [3][3]float64) (u [3][3]float64, s [3]float64, v [3][3]float64) {
	var ata [3][3]float64
	for r := range 3 {
		for c := range 3 {
			for k := range 3 {
				ata[r][c] += a[k][r] * a[k][c]
			}
		}
	}
	vals, vecs := jacobiEigen(ata)
	idx := []int{0, 1, 2}
	sort.SliceStable(idx, func(p, q int) bool { return vals[idx[p]] > vals[idx[q]] })
	for k, j := range idx {
		s[k] = math.Sqrt(max(vals[j], 0))
		for r := range 3 {
			v[r][k] = vecs[r][j]
		}
	}
	for k := range 3 {
		var col [3]float64
		for r := range 3 {
			for j := range 3 {
				col[r] += a[r][j] * v[j][k]
			}
		}
		if s[k] > 1e-12 {
			for r := range 3 {
				u[r][k] = col[r] / s[k]
			}
		}
	}
	// Columns of u for zero singular values complete it to an orthonormal basis.
	for k := range 3 {
		if s[k] > 1e-12 {
			continue
		}
		var c0, c1 [3]float64
		for r := range 3 {
			c0[r], c1[r] = u[r][(k+1)%3], u[r][(k+2)%3]
		}
		n, l := norm64(cross64(c0, c1))
		if l == 0 {
			n = [3]float64{}
			n[k] = 1
		}
		for r := range 3 {
			u[r][k] = n[r]
		}
	}
	return u, s, v
}

// jacobiEigen returns the eigenvalues and eigenvectors (columns) of symmetric m.
func jacobiEigen(m [3][3]float64) ([3]float64, [3][3]float64) {
	v := [3][3]float64{{1, 0, 0}, {0, 1, 0}, {0, 0, 1}}
	for range 64 {
		off := m[0][1]*m[0][1] + m[0][2]*m[0][2] + m[1][2]*m[1][2]
		if off < 1e-30 {
			break
		}
		for p := range 2 {
			for q := p + 1; q < 3; q++ {
				if m[p][q] == 0 {
					continue
				}
				theta := (m[q][q] - m[p][p]) / (2 * m[p][q])
				t := 1 / (math.Abs(theta) + math.Sqrt(theta*theta+1))
				if theta < 0 {
					t = -t
				}
				c := 1 / math.Sqrt(t*t+1)
				s := t * c
				for k := range 3 {
					mkp, mkq := m[k][p], m[k][q]
					m[k][p], m[k][q] = c*mkp-s*mkq, s*mkp+c*mkq
				}
				for k := range 3 {
					mpk, mqk := m[p][k], m[q][k]
					m[p][k], m[q][k] = c*mpk-s*mqk, s*mpk+c*mqk
				}
				for k := range 3 {
					vkp, vkq := v[k][p], v[k][q]
					v[k][p], v[k][q] = c*vkp-s*vkq, s*vkp+c*vkq
				}
			}
		}
	}
	return [3]float64{m[0][0], m[1][1], m[2][2]}, v
}
