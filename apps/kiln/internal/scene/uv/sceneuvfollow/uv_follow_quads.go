package sceneuvfollow

import (
	"fmt"
	"slices"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

// UVEdgeLengthMode selects how Follow Active Quads spaces the grid it lays quads out on, as Blender's edge_length_mode does.
type UVEdgeLengthMode string

const (
	// UVEdgeLengthEven spaces every quad one unit apart.
	UVEdgeLengthEven UVEdgeLengthMode = "even"
	// UVEdgeLengthLength gives each quad the 3D length of its own edges along the direction it is reached in.
	UVEdgeLengthLength UVEdgeLengthMode = "length"
	// UVEdgeLengthAverage gives every quad of an edge loop the loop's average 3D edge length, so grids stay unbroken (Blender's default).
	UVEdgeLengthAverage UVEdgeLengthMode = "length-average"
)

// UVQuad is two triangles of a mesh joined across their shared diagonal: T0 and T1 index the triangles and Verts lists the quad's corners in winding order as vertex ids of the triangles.
type UVQuad struct {
	T0, T1 int
	Verts  [4]int
}

// UVQuadPairer joins triangles tris, whose ids index positions, into quads. Follow Active Quads takes it from its caller, since quad pairing lives in internal/author.
type UVQuadPairer func(positions []math3d.Vec3, tris [][3]uint32) []UVQuad

// quadHoldsTriangles reports whether q's two triangles use exactly q's four corners.
func QuadHoldsTriangles(q UVQuad, tri [][3]int) bool {
	for _, t := range [2]int{q.T0, q.T1} {
		for k := range 3 {
			if !slices.Contains(q.Verts[:], tri[t][k]) {
				return false
			}
		}
	}
	return true
}

// validEdgeLengthMode normalizes mode, defaulting to UVEdgeLengthAverage.
func ValidEdgeLengthMode(mode UVEdgeLengthMode) (UVEdgeLengthMode, error) {
	switch mode {
	case "":
		return UVEdgeLengthAverage, nil
	case UVEdgeLengthEven, UVEdgeLengthLength, UVEdgeLengthAverage:
		return mode, nil
	}
	return "", fmt.Errorf("unknown edge length mode %q (want even, length or length-average)", mode)
}
