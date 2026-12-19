package scenecore1

import (
	"math"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

// bakeCoord is where a hit reads its material's textures: one UV, or for a triplanar material the three box-projection UVs and their blend weights.
type BakeCoord struct {
	Uv        [2]float64 `json:"-" yaml:"-" xml:"-"`
	Triplanar bool       `json:"-" yaml:"-" xml:"-"`
	Uvs       [3][2]float64
	W         [3]float64 `json:"-" yaml:"-" xml:"-"`
	LocalN    [3]float64 // unit object-space normal of a triplanar hit
}

// bakeBVHNode is a node in the binary triangle BVH.
// When count > 0, the node is a leaf indexing triIndices[start : start+count].
// Otherwise, left = start and right = start + 1 (or rightIdx).
type BakeBVHNode struct {
	MinB, MaxB [3]float64 `json:"-" yaml:"-" xml:"-"`
	Left       int        `json:"-" yaml:"-" xml:"-"` // left child index (internal) or start in triIndices (leaf)
	Right      int        `json:"-" yaml:"-" xml:"-"` // right child index (internal)
	Count      int        `json:"-" yaml:"-" xml:"-"` // >0 for leaf, 0 for internal
}

// bakeHit is a ray or closest-point hit on a high-poly triangle.
type BakeHit struct {
	TriIdx int        `json:"-" yaml:"-" xml:"-"`
	T      float64    // ray distance (or Euclidean distance for closestPoint)
	U, V   float64    `json:"-" yaml:"-" xml:"-"` // barycentric coords: p = (1-u-v)*v0 + u*v1 + v*v2
	Pos    [3]float64 `json:"-" yaml:"-" xml:"-"` // hit point in world space
}

func PointAABBDistSq(p, minB, maxB [3]float64) float64 {
	var d2 float64
	for k := range 3 {
		if p[k] < minB[k] {
			d := minB[k] - p[k]
			d2 += d * d
		} else if p[k] > maxB[k] {
			d := p[k] - maxB[k]
			d2 += d * d
		}
	}
	return d2
}

// worldNormalMatrix returns the 3x3 inverse-transpose of m's upper-left linear block.
func WorldNormalMatrix(m math3d.Mat4) ([9]float64, bool) {
	// Column-major Mat4: col0 = (m[0],m[1],m[2]), col1 = (m[4],m[5],m[6]), col2 = (m[8],m[9],m[10])
	a00, a10, a20 := float64(m[0]), float64(m[1]), float64(m[2])
	a01, a11, a21 := float64(m[4]), float64(m[5]), float64(m[6])
	a02, a12, a22 := float64(m[8]), float64(m[9]), float64(m[10])

	c00 := a11*a22 - a12*a21
	c01 := -(a10*a22 - a12*a20)
	c02 := a10*a21 - a11*a20
	det := a00*c00 + a01*c01 + a02*c02
	if math.Abs(det) < 1e-18 {
		return [9]float64{}, false
	}
	invDet := 1.0 / det
	// Cofactor matrix divided by det is directly the inverse-transpose!
	c10 := -(a01*a22 - a02*a21)
	c11 := a00*a22 - a02*a20
	c12 := -(a00*a21 - a01*a20)
	c20 := a01*a12 - a02*a11
	c21 := -(a00*a12 - a02*a10)
	c22 := a00*a11 - a01*a10
	// Store row-major for mulMat3Vec.
	return [9]float64{
		c00 * invDet, c01 * invDet, c02 * invDet,
		c10 * invDet, c11 * invDet, c12 * invDet,
		c20 * invDet, c21 * invDet, c22 * invDet,
	}, true
}

func MulMat3Vec(m [9]float64, v [3]float64) [3]float64 {
	return [3]float64{
		m[0]*v[0] + m[1]*v[1] + m[2]*v[2],
		m[3]*v[0] + m[4]*v[1] + m[5]*v[2],
		m[6]*v[0] + m[7]*v[1] + m[8]*v[2],
	}
}
