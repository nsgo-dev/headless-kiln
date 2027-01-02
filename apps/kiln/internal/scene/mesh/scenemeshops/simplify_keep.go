package scenemeshops

import (
	"math"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore8"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
)

const (
	// strayEdges is how many edges of the simplified mesh, in the mean, its source may lie off it: a round or a tip loses less than two, a part that is gone more.
	strayEdges = 2
	// strayPoints is about how many vertices of the source are measured.
	strayPoints = 20000
)

// strayBounds are the errors that a mesh which lost a part is simplified again within, in mean edges, until nothing is lost.
var strayBounds = []float64{.5, .25}

// Stray is a part that a simplification to its target would have lost.
type Stray struct {
	// At is the point of the source that would have been left furthest out and By how far, in metres; Left is how far out the furthest one still is when nothing kept it, 0 otherwise.
	At       [3]float64
	By, Left float64
	// Target is the triangles asked for and Triangles those it took.
	Target, Triangles int
}

// KeepParts is render3d.SimplifyMesh that gives up its target before it gives up a part. A surface full of tunnels, as scales that stand off the body they are fused with make, cannot fall below the triangles those take, so all of the collapses would fall on what is smooth, and eat a tail or a fin whole. When a point of the source ends up further from the result than that has detail, the mesh is simplified again within a bound on the error, and stray says what would have been lost. A mesh that keeps its parts comes out the same as from render3d.SimplifyMesh.
func KeepParts(stray *Stray) scenemesh.SimplifyFunc {
	return func(m render3d.Mesh, opts render3d.SimplifyOptions) (render3d.Mesh, error) {
		out, err := render3d.SimplifyMesh(m, opts)
		if err != nil || opts.MaxError > 0 || len(out.Indices) >= len(m.Indices) {
			return out, err
		}
		edge := meanEdge(out)
		at, by := strayFrom(m, out)
		if by <= strayEdges*edge {
			return out, nil
		}
		*stray = Stray{At: at, By: by, Left: by, Target: len(out.Indices) / 3}
		if opts.TargetTriangles > 0 {
			stray.Target = opts.TargetTriangles
		}
		for _, b := range strayBounds {
			opts.MaxError = float32(b * edge)
			if out, err = render3d.SimplifyMesh(m, opts); err != nil {
				return out, err
			}
			if _, stray.Left = strayFrom(m, out); stray.Left <= strayEdges*edge {
				stray.Left = 0
				break
			}
		}
		stray.Triangles = len(out.Indices) / 3
		return out, nil
	}
}

// meanEdge is the edge of the equilateral triangle that is as large as m's are in the mean.
func meanEdge(m render3d.Mesh) float64 {
	area := 0.0
	for t := 0; t+2 < len(m.Indices); t += 3 {
		a, b, c := corner(m, t), corner(m, t+1), corner(m, t+2)
		area += scenecore4.Vec3Len(scenecore3.Cross3(scenecore3.Sub3(b, a), scenecore3.Sub3(c, a))) / 2
	}
	return math.Sqrt(4 / math.Sqrt(3) * area / float64(max(len(m.Indices)/3, 1)))
}

// strayFrom is the vertex of m, of about strayPoints measured, that lies furthest from the surface of out, and how far.
func strayFrom(m, out render3d.Mesh) ([3]float64, float64) {
	tris := make([][3][3]float64, len(out.Indices)/3)
	if len(tris) == 0 {
		return [3]float64{}, 0
	}
	for t := range tris {
		tris[t] = [3][3]float64{corner(out, 3*t), corner(out, 3*t+1), corner(out, 3*t+2)}
	}
	bvh := scenecore8.NewSurfaceBVH(tris)
	var at [3]float64
	most := 0.0
	step := (len(m.Indices) + strayPoints - 1) / strayPoints
	// Only what a triangle uses is part of the surface, and prime to three, the step meets each of a triangle's corners.
	if step%3 == 0 {
		step++
	}
	for i := 0; i < len(m.Indices); i += step {
		p := corner(m, i)
		if _, d := bvh.Closest(p, nil); d > most {
			at, most = p, d
		}
	}
	return at, most
}

func corner(m render3d.Mesh, i int) [3]float64 {
	p := m.Positions[m.Indices[i]]
	return [3]float64{float64(p.X), float64(p.Y), float64(p.Z)}
}
