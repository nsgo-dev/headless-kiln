package blendgen

import (
	"math"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blend"
)

type vec3 = [3]float64

func add3(a, b vec3) vec3           { return vec3{a[0] + b[0], a[1] + b[1], a[2] + b[2]} }
func sub3(a, b vec3) vec3           { return vec3{a[0] - b[0], a[1] - b[1], a[2] - b[2]} }
func scale3(a vec3, s float64) vec3 { return vec3{a[0] * s, a[1] * s, a[2] * s} }
func dot3(a, b vec3) float64        { return a[0]*b[0] + a[1]*b[1] + a[2]*b[2] }
func len3(a vec3) float64           { return math.Sqrt(dot3(a, a)) }

func cross3(a, b vec3) vec3 {
	return vec3{a[1]*b[2] - a[2]*b[1], a[2]*b[0] - a[0]*b[2], a[0]*b[1] - a[1]*b[0]}
}

// norm3 is a scaled to unit length, or zero when it has none.
func norm3(a vec3) vec3 {
	if l := len3(a); l > 0 {
		return scale3(a, 1/l)
	}
	return vec3{}
}

// rotate3 turns p by angle radians about the unit axis through the origin, counterclockwise looking down the axis.
func rotate3(p, axis vec3, angle float64) vec3 {
	s, c := math.Sincos(angle)
	// Rodrigues' rotation formula.
	return add3(add3(scale3(p, c), scale3(cross3(axis, p), s)), scale3(axis, dot3(axis, p)*(1-c)))
}

// faceNormal is the unit normal of the face with the corners by Newell's method, which holds for faces that are not flat.
func faceNormal(pos [][3]float32, corners []int32) vec3 {
	var n vec3
	for i, v := range corners {
		a, b := f64(pos[v]), f64(pos[corners[(i+1)%len(corners)]])
		n = add3(n, vec3{(a[1] - b[1]) * (a[2] + b[2]), (a[2] - b[2]) * (a[0] + b[0]), (a[0] - b[0]) * (a[1] + b[1])})
	}
	return norm3(n)
}

// meshEdges are the mesh's edges, or when it stores none, its faces' edges in the order the faces first use them.
func meshEdges(cornerVerts, faceOffsets []int32, edges [][2]int32) [][2]int32 {
	if edges != nil {
		return edges
	}
	seen := map[[2]int32]bool{}
	out := [][2]int32{}
	for f := 0; f+1 < len(faceOffsets); f++ {
		a, b := faceOffsets[f], faceOffsets[f+1]
		for c := a; c < b; c++ {
			e := [2]int32{cornerVerts[c], cornerVerts[a+(c-a+1)%(b-a)]}
			if k := blend.EdgeKey(e[0], e[1]); !seen[k] {
				seen[k] = true
				out = append(out, e)
			}
		}
	}
	return out
}
