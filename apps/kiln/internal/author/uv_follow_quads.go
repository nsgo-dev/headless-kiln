package author

import (
	"math"

	"github.com/nsgo-dev/game/pkg/math3d"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene"
)

// UVQuadPairs is the scene.UVQuadPairer that Follow Active Quads (scene.UVProjectFollowQuads) uses: the Catmull-Clark quad reconstruction's pairing of adjacent triangles into convex, best-shaped quads, with Blender's Tris to Quads 40 degree face angle limit so curved strips still pair.
func UVQuadPairs(positions []math3d.Vec3, tris [][3]uint32) []scene.UVQuad {
	posID := make([]uint32, len(positions))
	for i := range posID {
		posID[i] = uint32(i)
	}
	pairs, _ := pairTrianglesIntoQuads(positions, tris, posID, nil, math.Cos(DefaultQuadifyFaceAngleDeg*math.Pi/180))
	out := make([]scene.UVQuad, len(pairs))
	for i, p := range pairs {
		out[i] = scene.UVQuad{T0: p.t0, T1: p.t1, Verts: [4]int{int(p.verts[0]), int(p.verts[1]), int(p.verts[2]), int(p.verts[3])}}
	}
	return out
}
