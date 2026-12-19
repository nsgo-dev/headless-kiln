package scenecore

import (
	"math"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

// SurfaceKind names an analytic surface EncodeSTEP can write a curved face on.
type SurfaceKind uint8

// Surface is an exact surface of revolution that some triangles of a drawable approximate, in the drawable's mesh coordinates.
type Surface struct {
	Kind SurfaceKind
	// Origin is a point on the axis: the centre of a sphere or torus, and the point where a cone has radius Radius.
	Origin [3]float64
	// Axis is the unit axis, and Ref a unit direction perpendicular to it where a seam may run.
	Axis, Ref [3]float64
	// Radius is the radius of a cylinder or sphere, a cone's radius at Origin and a torus's major radius.
	Radius float64
	// Minor is a torus's tube radius.
	Minor float64
	// Slope is how much a cone's radius grows per unit along Axis.
	Slope float64
}

// DrawableSurfaces says which Surface each triangle of a drawable's parts lies on: Parts[i][t] indexes Surfaces for triangle t of part i, or is -1. A part whose triangle count differs from its list is taken as having none.
type DrawableSurfaces struct {
	Surfaces []Surface
	Parts    [][]int32
}

// transformed maps s by m, a similarity, scaling its radii by the scale of m's first column.
func (s Surface) Transformed(m math3d.Mat4) Surface {
	pt := func(p [3]float64) [3]float64 {
		var o [3]float64
		for r := range 3 {
			o[r] = float64(m.At(r, 0))*p[0] + float64(m.At(r, 1))*p[1] + float64(m.At(r, 2))*p[2] + float64(m.At(r, 3))
		}
		return o
	}
	dir := func(d [3]float64) [3]float64 {
		var o [3]float64
		for r := range 3 {
			o[r] = float64(m.At(r, 0))*d[0] + float64(m.At(r, 1))*d[1] + float64(m.At(r, 2))*d[2]
		}
		return o
	}
	sc := math.Sqrt(scenecore3.Dot3(dir([3]float64{1, 0, 0}), dir([3]float64{1, 0, 0})))
	out := s
	out.Origin = pt(s.Origin)
	out.Axis = scenesculpt.Unit3(dir(s.Axis))
	out.Ref = scenesculpt.Unit3(dir(s.Ref))
	out.Radius *= sc
	out.Minor *= sc
	return out
}
