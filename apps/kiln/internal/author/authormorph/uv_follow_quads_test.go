package authormorph

import (
	"math"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshdecimate"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvabf"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvfollow"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvpack"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvproject"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// uvfqPipeBend is a quarter bend of a pipe split into triangles, segs around and bends along, without vertex normals so every triangle carries its own corners.
func uvfqPipeBend(segs, bends int) render3d.Mesh {
	var m render3d.Mesh
	ring := func(i, j int) math3d.Vec3 {
		a := 0.5 * math.Pi * float64(i) / float64(bends)
		b := 2 * math.Pi * float64(j) / float64(segs)
		r := 2 + 0.3*math.Cos(b)
		return math3d.Vec3{X: float32(r * math.Cos(a)), Y: float32(0.3 * math.Sin(b)), Z: float32(r * math.Sin(a))}
	}
	for i := range bends {
		for j := range segs {
			p00, p10, p11, p01 := ring(i, j), ring(i+1, j), ring(i+1, j+1), ring(i, j+1)
			m.Positions = append(m.Positions, p00, p10, p11, p00, p11, p01)
		}
	}
	return m
}

func TestUVQuadPairsFollowQuadsPipe(t *testing.T) {
	const segs, bends = 8, 6
	node := scene3d.NewNode("pipe")
	mesh := uvfqPipeBend(segs, bends)
	node.LocalBounds = mesh.Bounds()
	b := &scenemodel.Built{Drawables: []*scenemodel.Drawable{{Node: node, Object: "pipe", Parts: []scenemodel.Part{{Mesh: mesh}}}}}
	rep, err := sceneuvabf.ProjectBuiltUVs(b, "", sceneuvproject.UVProjectOptions{
		Mode:       sceneuvproject.UVProjectFollowQuads,
		EdgeLength: sceneuvfollow.UVEdgeLengthAverage,
		PairQuads:  authormeshdecimate.UVQuadPairs,
		PackOpts:   sceneuvpack.UVPackOptions{Size: 512, Margin: 2},
	})
	if err != nil {
		t.Fatal(err)
	}
	if rep.Quads != segs*bends || rep.Charts != 1 {
		t.Fatalf("report %+v, want %d quads in 1 chart", rep, segs*bends)
	}
	m := b.Drawables[0].Parts[0].Mesh
	// Every edge but each quad's diagonal (the edge its two triangles share) is axis-aligned.
	for q := range segs * bends {
		tris := [2][3]uint32{}
		for k := range 2 {
			copy(tris[k][:], m.Indices[3*(2*q+k):3*(2*q+k)+3])
		}
		samePos := func(a, b uint32) bool { return m.Positions[a] == m.Positions[b] }
		for k, tri := range tris {
			other := tris[1-k]
			for e := range 3 {
				a, c := tri[e], tri[(e+1)%3]
				diag := 0
				for _, o := range other {
					if samePos(o, a) || samePos(o, c) {
						diag++
					}
				}
				if diag == 2 {
					continue
				}
				if ua, uc := m.UVs[a], m.UVs[c]; ua.X != uc.X && ua.Y != uc.Y {
					t.Fatalf("quad %d edge %v -> %v is not axis-aligned", q, ua, uc)
				}
			}
		}
	}
}
