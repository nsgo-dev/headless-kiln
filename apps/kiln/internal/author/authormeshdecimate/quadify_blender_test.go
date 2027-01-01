package authormeshdecimate

import (
	"encoding/json"
	"os"
	"slices"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// TestQuadifyMatchesBlender runs QuadifyBuilt on the triangle meshes of testdata/quadify_blender.json (written by testdata/gen/quadify.py) and checks it makes exactly the quads Blender's Triangles to Quads made, by their vertex sets.
func TestQuadifyMatchesBlender(t *testing.T) {
	data, err := os.ReadFile("testdata/quadify_blender.json")
	if err != nil {
		t.Fatal(err)
	}
	var g struct {
		Meshes []struct {
			Name      string       `json:"name"`
			Positions [][3]float64 `json:"positions"`
			Triangles [][3]uint32  `json:"triangles"`
			Cases     []struct {
				Name       string     `json:"name"`
				FaceAngle  float64    `json:"faceAngle"`
				ShapeAngle float64    `json:"shapeAngle"`
				Quads      [][]uint32 `json:"quads"`
			} `json:"cases"`
		} `json:"meshes"`
	}
	if err := json.Unmarshal(data, &g); err != nil {
		t.Fatal(err)
	}
	if len(g.Meshes) == 0 {
		t.Fatal("golden has no meshes")
	}
	for _, m := range g.Meshes {
		var mesh render3d.Mesh
		for _, p := range m.Positions {
			mesh.Positions = append(mesh.Positions, math3d.Vec3{X: float32(p[0]), Y: float32(p[1]), Z: float32(p[2])})
		}
		for _, tri := range m.Triangles {
			mesh.Indices = append(mesh.Indices, tri[:]...)
		}
		for _, c := range m.Cases {
			opts := DefaultQuadifyOptions()
			opts.FaceAngleDeg, opts.ShapeAngleDeg = c.FaceAngle, c.ShapeAngle
			b := qfTestBuilt(scenemodel.Part{Mesh: render3d.Mesh{Positions: slices.Clone(mesh.Positions), Indices: slices.Clone(mesh.Indices)}})
			rep, err := QuadifyBuilt(b, opts)
			if err != nil {
				t.Fatal(err)
			}
			p := &b.Drawables[0].Parts[0]
			idx := p.Mesh.Indices
			var got [][]uint32
			for k, n := range p.Mesh.Faces {
				if n != 4 {
					break
				}
				q := []uint32{idx[6*k], idx[6*k+1], idx[6*k+2], idx[6*k+3], idx[6*k+4], idx[6*k+5]}
				slices.Sort(q)
				got = append(got, slices.Compact(q))
			}
			want := slices.Clone(c.Quads)
			for _, q := range want {
				slices.Sort(q)
			}
			cmp := func(a, b []uint32) int { return slices.Compare(a, b) }
			slices.SortFunc(got, cmp)
			slices.SortFunc(want, cmp)
			if rep.Quads != len(want) || !slices.EqualFunc(got, want, slices.Equal) {
				t.Errorf("%s/%s: %d quads, Blender %d; kiln %v, Blender %v", m.Name, c.Name, rep.Quads, len(want), got, want)
			}
		}
	}
}
