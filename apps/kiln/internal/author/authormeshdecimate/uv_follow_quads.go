package authormeshdecimate

import (
	"math"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvfollow"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

// UVQuadPairs is the scene.UVQuadPairer that Follow Active Quads (scene.UVProjectFollowQuads) uses: the Catmull-Clark quad reconstruction's pairing of adjacent triangles into convex, best-shaped quads, with Blender's Tris to Quads 40 degree face angle limit so curved strips still pair.
func UVQuadPairs(positions []math3d.Vec3, tris [][3]uint32) []sceneuvfollow.UVQuad {
	posID := make([]uint32, len(positions))
	for i := range posID {
		posID[i] = uint32(i)
	}
	pairs, _ := PairTrianglesIntoQuads(positions, tris, posID, nil, math.Cos(DefaultQuadifyFaceAngleDeg*math.Pi/180))
	out := make([]sceneuvfollow.UVQuad, len(pairs))
	for i, p := range pairs {
		out[i] = sceneuvfollow.UVQuad{T0: p.T0, T1: p.T1, Verts: [4]int{int(p.Verts[0]), int(p.Verts[1]), int(p.Verts[2]), int(p.Verts[3])}}
	}
	return out
}
