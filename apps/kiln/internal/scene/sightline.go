package scene

import "math"

// Sightlines answers line-of-sight queries against a scene's visible geometry at rest, for placing gameplay markers out of each other's view.
type Sightlines struct {
	bvh *surfaceBVH
}

// NewSightlines builds the ray structure over sc's visible triangles at their rest world positions.
func NewSightlines(sc *Scene) *Sightlines {
	var tris [][3][3]float64
	if sc != nil && sc.Built != nil {
		tris = restWorldTriangles(sc.Built)
	}
	return &Sightlines{bvh: newSurfaceBVH(tris)}
}

// Clear reports whether the segment from a to b crosses no triangle.
func (s *Sightlines) Clear(a, b [3]float64) bool {
	d := sub3(b, a)
	l := math.Sqrt(dot3(d, d))
	if l < 1e-9 {
		return true
	}
	dir := [3]float64{d[0] / l, d[1] / l, d[2] / l}
	return !s.bvh.anyHit(a, dir, 1e-4, l-1e-4, -1)
}
