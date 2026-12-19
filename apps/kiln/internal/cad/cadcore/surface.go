package cadcore

import (
	"math"
)

// SurfaceKind names the analytic surface a curved primitive's faces approximate.
type SurfaceKind uint8

const (
	SurfaceCylinder SurfaceKind = iota + 1
	SurfaceCone
	SurfaceSphere
	SurfaceTorus
)

// Surface is the exact surface of revolution that a face's vertices lie on, so an exporter that writes analytic geometry, such as STEP, can replace the facets with it. Faces share one *Surface per primitive, and every operator that copies a face unchanged keeps it; an exporter must still check that the vertices lie on it, since some operators move vertices of faces they keep.
type Surface struct {
	Kind SurfaceKind
	// Origin is a point on the axis: the centre of a sphere or torus, and the point where a cone has radius Radius.
	Origin Vec3
	// Axis is the unit axis of revolution, and Ref a unit direction perpendicular to it where the primitive's first ring of vertices starts.
	Axis, Ref Vec3
	// Radius is the radius of a cylinder or sphere, a cone's radius at Origin and a torus's major radius.
	Radius float64
	// Minor is a torus's tube radius.
	Minor float64
	// Slope is how much a cone's radius grows per unit along Axis.
	Slope float64
}

// transformed returns s moved by mat, or nil when mat is not a similarity (a rotation, mirror and uniform scale with a translation), which would make the surface something else.
func (s *Surface) transformed(mat Mat4) *Surface {
	cols := [3]Vec3{{mat[0][0], mat[1][0], mat[2][0]}, {mat[0][1], mat[1][1], mat[2][1]}, {mat[0][2], mat[1][2], mat[2][2]}}
	scale := cols[0].Len()
	for i := range 3 {
		if math.Abs(cols[i].Len()-scale) > 1e-9*scale || math.Abs(cols[i].Dot(cols[(i+1)%3])) > 1e-9*scale*scale {
			return nil
		}
	}
	lin := func(v Vec3) Vec3 {
		return Vec3{
			X: mat[0][0]*v.X + mat[0][1]*v.Y + mat[0][2]*v.Z,
			Y: mat[1][0]*v.X + mat[1][1]*v.Y + mat[1][2]*v.Z,
			Z: mat[2][0]*v.X + mat[2][1]*v.Y + mat[2][2]*v.Z,
		}
	}
	out := *s
	out.Origin = mat.TransformPoint(s.Origin)
	out.Axis = lin(s.Axis).Norm()
	out.Ref = lin(s.Ref).Norm()
	out.Radius *= scale
	out.Minor *= scale
	return &out
}

// transformSurfaces moves every distinct surface of m's faces by mat, dropping those mat would distort.
func (m *PolyMesh) transformSurfaces(mat Mat4) {
	moved := map[*Surface]*Surface{}
	for i := range m.Faces {
		s := m.Faces[i].Surface
		if s == nil {
			continue
		}
		ns, ok := moved[s]
		if !ok {
			ns = s.transformed(mat)
			moved[s] = ns
		}
		m.Faces[i].Surface = ns
	}
}

// setSurface assigns s to faces[from:] of m.
func (m *PolyMesh) setSurface(from int, s *Surface) {
	for i := from; i < len(m.Faces); i++ {
		m.Faces[i].Surface = s
	}
}
