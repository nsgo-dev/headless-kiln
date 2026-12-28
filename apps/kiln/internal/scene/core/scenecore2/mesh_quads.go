package scenecore2

import (
	"math"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

// MeshEdge identifies an undirected edge between two welded vertex indices (A < B).
type MeshEdge struct {
	A, B int
}

// GameTopologyInfo holds game-mesh topology quality metrics for an object or mesh.
type GameTopologyInfo struct {
	Quads         int     `json:"quads"`
	RemainingTris int     `json:"remainingTris"`
	QuadRatio     float64 `json:"quadRatio"`
	// NonManifoldEdges counts the edges more than two triangles of one part share, not as many of them running along it one way as the other. An edge where closed shells touch, such as two planks of a crate, is no such edge, since each shell is manifold by itself, and neither is one where two parts meet, which an engine draws apart.
	NonManifoldEdges int     `json:"nonManifoldEdges"`
	BoundaryEdges    int     `json:"boundaryEdges"`
	HighValencePoles int     `json:"highValencePoles"`
	SliverTriangles  int     `json:"sliverTriangles"`
	ACMR             float64 `json:"acmr"`
}

func QSub3(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

func QDot3(a, b [3]float64) float64 {
	return a[0]*b[0] + a[1]*b[1] + a[2]*b[2]
}

func QCross3(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func QLen3(a [3]float64) float64 {
	return math.Sqrt(a[0]*a[0] + a[1]*a[1] + a[2]*a[2])
}

func Clamp64(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func UvDistSq(a, b math3d.Vec2) float64 {
	du := float64(a.X) - float64(b.X)
	dv := float64(a.Y) - float64(b.Y)
	return du*du + dv*dv
}
