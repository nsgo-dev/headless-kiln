// Package polymesh holds what the polygon-mesh interchange readers share: column-major 4x4 matrices in double precision, polygon triangulation by ear clipping, and an indexed vertex builder that welds corners whose attributes are the same. It imports only the standard library.
package polymesh

import (
	"math"
	"slices"
)

// Mat4 is a column-major 4x4 matrix for column vectors, translation in elements 12 to 14.
type Mat4 [16]float64

// Identity returns the identity matrix.
func Identity() Mat4 { return Mat4{0: 1, 5: 1, 10: 1, 15: 1} }

// FromRows returns the matrix whose rows are r, as a row-major listing writes it.
func FromRows(r [16]float64) Mat4 {
	var m Mat4
	for row := range 4 {
		for col := range 4 {
			m[col*4+row] = r[row*4+col]
		}
	}
	return m
}

// Mul returns a·b.
func (a Mat4) Mul(b Mat4) Mat4 {
	var out Mat4
	for c := range 4 {
		for r := range 4 {
			var s float64
			for k := range 4 {
				s += a[k*4+r] * b[c*4+k]
			}
			out[c*4+r] = s
		}
	}
	return out
}

// Translate returns the translation by t.
func Translate(t [3]float64) Mat4 {
	m := Identity()
	m[12], m[13], m[14] = t[0], t[1], t[2]
	return m
}

// Scale returns the scaling by s.
func Scale(s [3]float64) Mat4 {
	return Mat4{0: s[0], 5: s[1], 10: s[2], 15: 1}
}

// Rotate returns the rotation by deg degrees about axis (unit length or not; a zero axis gives the identity), counter-clockwise looking down the axis.
func Rotate(axis [3]float64, deg float64) Mat4 {
	l := math.Sqrt(axis[0]*axis[0] + axis[1]*axis[1] + axis[2]*axis[2])
	if l == 0 {
		return Identity()
	}
	x, y, z := axis[0]/l, axis[1]/l, axis[2]/l
	s, c := math.Sincos(deg * math.Pi / 180)
	t := 1 - c
	return Mat4{
		t*x*x + c, t*x*y + s*z, t*x*z - s*y, 0,
		t*x*y - s*z, t*y*y + c, t*y*z + s*x, 0,
		t*x*z + s*y, t*y*z - s*x, t*z*z + c, 0,
		0, 0, 0, 1,
	}
}

// Quat returns the rotation of the quaternion (x, y, z, w), normalised; a zero quaternion gives the identity.
func Quat(x, y, z, w float64) Mat4 {
	l := math.Sqrt(x*x + y*y + z*z + w*w)
	if l == 0 {
		return Identity()
	}
	x, y, z, w = x/l, y/l, z/l, w/l
	return Mat4{
		1 - 2*(y*y+z*z), 2 * (x*y + z*w), 2 * (x*z - y*w), 0,
		2 * (x*y - z*w), 1 - 2*(x*x+z*z), 2 * (y*z + x*w), 0,
		2 * (x*z + y*w), 2 * (y*z - x*w), 1 - 2*(x*x+y*y), 0,
		0, 0, 0, 1,
	}
}

// Point transforms the point p.
func (a Mat4) Point(p [3]float64) [3]float64 {
	return [3]float64{
		a[0]*p[0] + a[4]*p[1] + a[8]*p[2] + a[12],
		a[1]*p[0] + a[5]*p[1] + a[9]*p[2] + a[13],
		a[2]*p[0] + a[6]*p[1] + a[10]*p[2] + a[14],
	}
}

// Vector transforms the direction v, without translation.
func (a Mat4) Vector(v [3]float64) [3]float64 {
	return [3]float64{
		a[0]*v[0] + a[4]*v[1] + a[8]*v[2],
		a[1]*v[0] + a[5]*v[1] + a[9]*v[2],
		a[2]*v[0] + a[6]*v[1] + a[10]*v[2],
	}
}

// Normal transforms the normal n by the inverse transpose of a's linear part and normalises it; n is returned unchanged when a is singular or n is zero.
func (a Mat4) Normal(n [3]float64) [3]float64 {
	inv, ok := a.Inverse()
	if !ok {
		return n
	}
	r := [3]float64{
		inv[0]*n[0] + inv[1]*n[1] + inv[2]*n[2],
		inv[4]*n[0] + inv[5]*n[1] + inv[6]*n[2],
		inv[8]*n[0] + inv[9]*n[1] + inv[10]*n[2],
	}
	l := math.Sqrt(r[0]*r[0] + r[1]*r[1] + r[2]*r[2])
	if l == 0 {
		return n
	}
	return [3]float64{r[0] / l, r[1] / l, r[2] / l}
}

// Det3 returns the determinant of a's linear part; it is negative for a mirroring transform.
func (a Mat4) Det3() float64 {
	return a[0]*(a[5]*a[10]-a[9]*a[6]) - a[4]*(a[1]*a[10]-a[9]*a[2]) + a[8]*(a[1]*a[6]-a[5]*a[2])
}

// Inverse returns a's inverse, false when a is singular.
func (a Mat4) Inverse() (Mat4, bool) {
	var inv Mat4
	inv[0] = a[5]*a[10]*a[15] - a[5]*a[11]*a[14] - a[9]*a[6]*a[15] + a[9]*a[7]*a[14] + a[13]*a[6]*a[11] - a[13]*a[7]*a[10]
	inv[4] = -a[4]*a[10]*a[15] + a[4]*a[11]*a[14] + a[8]*a[6]*a[15] - a[8]*a[7]*a[14] - a[12]*a[6]*a[11] + a[12]*a[7]*a[10]
	inv[8] = a[4]*a[9]*a[15] - a[4]*a[11]*a[13] - a[8]*a[5]*a[15] + a[8]*a[7]*a[13] + a[12]*a[5]*a[11] - a[12]*a[7]*a[9]
	inv[12] = -a[4]*a[9]*a[14] + a[4]*a[10]*a[13] + a[8]*a[5]*a[14] - a[8]*a[6]*a[13] - a[12]*a[5]*a[10] + a[12]*a[6]*a[9]
	inv[1] = -a[1]*a[10]*a[15] + a[1]*a[11]*a[14] + a[9]*a[2]*a[15] - a[9]*a[3]*a[14] - a[13]*a[2]*a[11] + a[13]*a[3]*a[10]
	inv[5] = a[0]*a[10]*a[15] - a[0]*a[11]*a[14] - a[8]*a[2]*a[15] + a[8]*a[3]*a[14] + a[12]*a[2]*a[11] - a[12]*a[3]*a[10]
	inv[9] = -a[0]*a[9]*a[15] + a[0]*a[11]*a[13] + a[8]*a[1]*a[15] - a[8]*a[3]*a[13] - a[12]*a[1]*a[11] + a[12]*a[3]*a[9]
	inv[13] = a[0]*a[9]*a[14] - a[0]*a[10]*a[13] - a[8]*a[1]*a[14] + a[8]*a[2]*a[13] + a[12]*a[1]*a[10] - a[12]*a[2]*a[9]
	inv[2] = a[1]*a[6]*a[15] - a[1]*a[7]*a[14] - a[5]*a[2]*a[15] + a[5]*a[3]*a[14] + a[13]*a[2]*a[7] - a[13]*a[3]*a[6]
	inv[6] = -a[0]*a[6]*a[15] + a[0]*a[7]*a[14] + a[4]*a[2]*a[15] - a[4]*a[3]*a[14] - a[12]*a[2]*a[7] + a[12]*a[3]*a[6]
	inv[10] = a[0]*a[5]*a[15] - a[0]*a[7]*a[13] - a[4]*a[1]*a[15] + a[4]*a[3]*a[13] + a[12]*a[1]*a[7] - a[12]*a[3]*a[5]
	inv[14] = -a[0]*a[5]*a[14] + a[0]*a[6]*a[13] + a[4]*a[1]*a[14] - a[4]*a[2]*a[13] - a[12]*a[1]*a[6] + a[12]*a[2]*a[5]
	inv[3] = -a[1]*a[6]*a[11] + a[1]*a[7]*a[10] + a[5]*a[2]*a[11] - a[5]*a[3]*a[10] - a[9]*a[2]*a[7] + a[9]*a[3]*a[6]
	inv[7] = a[0]*a[6]*a[11] - a[0]*a[7]*a[10] - a[4]*a[2]*a[11] + a[4]*a[3]*a[10] + a[8]*a[2]*a[7] - a[8]*a[3]*a[6]
	inv[11] = -a[0]*a[5]*a[11] + a[0]*a[7]*a[9] + a[4]*a[1]*a[11] - a[4]*a[3]*a[9] - a[8]*a[1]*a[7] + a[8]*a[3]*a[5]
	inv[15] = a[0]*a[5]*a[10] - a[0]*a[6]*a[9] - a[4]*a[1]*a[10] + a[4]*a[2]*a[9] + a[8]*a[1]*a[6] - a[8]*a[2]*a[5]
	det := a[0]*inv[0] + a[1]*inv[4] + a[2]*inv[8] + a[3]*inv[12]
	if det == 0 || math.IsNaN(det) || math.IsInf(det, 0) {
		return Identity(), false
	}
	for i := range inv {
		inv[i] /= det
	}
	return inv, true
}

// Finite reports whether every element of a is a finite number.
func (a Mat4) Finite() bool {
	for _, v := range a {
		if math.IsNaN(v) || math.IsInf(v, 0) {
			return false
		}
	}
	return true
}

// Triangulate splits the polygon whose corners lie at pts, in order, into triangles of corner indices wound as the polygon is: a triangle as it is, a quad along the diagonal from its first corner where that lies inside it, as the .obj and .fbx readers do, another polygon by ear clipping in the plane of its Newell normal, each triangle starting at the corner it cuts off, and a degenerate one, or one ear clipping cannot finish, by a fan from its first corner. A polygon of n corners always gives n-2 triangles.
func Triangulate(pts [][3]float64) [][3]int {
	n := len(pts)
	if n < 3 {
		return nil
	}
	if n == 3 {
		return [][3]int{{0, 1, 2}}
	}
	fan := func() [][3]int {
		out := make([][3]int, 0, n-2)
		for k := 1; k+1 < n; k++ {
			out = append(out, [3]int{0, k, k + 1})
		}
		return out
	}
	var nrm [3]float64
	for i := range n {
		a, b := pts[i], pts[(i+1)%n]
		nrm[0] += (a[1] - b[1]) * (a[2] + b[2])
		nrm[1] += (a[2] - b[2]) * (a[0] + b[0])
		nrm[2] += (a[0] - b[0]) * (a[1] + b[1])
	}
	// Project onto the plane by dropping the normal's largest axis, keeping the winding counter-clockwise.
	ax := 0
	for k := 1; k < 3; k++ {
		if math.Abs(nrm[k]) > math.Abs(nrm[ax]) {
			ax = k
		}
	}
	if nrm[ax] == 0 || math.IsNaN(nrm[ax]) {
		return fan()
	}
	u, v := (ax+1)%3, (ax+2)%3
	if nrm[ax] < 0 {
		u, v = v, u
	}
	p2 := make([][2]float64, n)
	for i, p := range pts {
		p2[i] = [2]float64{p[u], p[v]}
	}
	cross := func(a, b, c [2]float64) float64 {
		return (b[0]-a[0])*(c[1]-a[1]) - (b[1]-a[1])*(c[0]-a[0])
	}
	if n == 4 && cross(p2[0], p2[1], p2[2]) > 0 && cross(p2[2], p2[3], p2[0]) > 0 {
		return fan()
	}
	idx := make([]int, n)
	for i := range idx {
		idx[i] = i
	}
	out := make([][3]int, 0, n-2)
	for guard := 0; len(idx) > 3 && guard < n*n; guard++ {
		m := len(idx)
		clipped := false
		for i := range m {
			a, b, c := idx[(i+m-1)%m], idx[i], idx[(i+1)%m]
			if cross(p2[a], p2[b], p2[c]) <= 0 {
				continue
			}
			inside := false
			for _, o := range idx {
				if o == a || o == b || o == c {
					continue
				}
				if cross(p2[a], p2[b], p2[o]) >= 0 && cross(p2[b], p2[c], p2[o]) >= 0 && cross(p2[c], p2[a], p2[o]) >= 0 {
					inside = true
					break
				}
			}
			if inside {
				continue
			}
			out = append(out, [3]int{b, c, a})
			idx = append(idx[:i], idx[i+1:]...)
			clipped = true
			break
		}
		if !clipped {
			return fan()
		}
	}
	if len(idx) != 3 {
		return fan()
	}
	return append(out, [3]int{idx[0], idx[1], idx[2]})
}

// Welder builds an indexed vertex list from polygon corners, giving corners with the same key the same vertex.
type Welder[K comparable] struct {
	index map[K]uint32
	// Keys lists each vertex's key in the order the vertices were made.
	Keys []K
}

// Vertex returns the vertex of key, making it when it is new.
func (w *Welder[K]) Vertex(key K) uint32 {
	if w.index == nil {
		w.index = map[K]uint32{}
	}
	if i, ok := w.index[key]; ok {
		return i
	}
	i := uint32(len(w.Keys))
	w.index[key] = i
	w.Keys = append(w.Keys, key)
	return i
}

// PickSets returns the UV sets of have, those a mesh in a file has, that the mesh keeps: up to two, those its maps name in named before others, in the order of have. left are the ones without room.
func PickSets(have, named []string) (keep, left []string) {
	picked := map[string]bool{}
	for _, names := range [][]string{named, have} {
		for _, n := range names {
			if len(picked) < 2 && slices.Contains(have, n) {
				picked[n] = true
			}
		}
	}
	for _, n := range have {
		if picked[n] {
			keep = append(keep, n)
		} else {
			left = append(left, n)
		}
	}
	return keep, left
}
