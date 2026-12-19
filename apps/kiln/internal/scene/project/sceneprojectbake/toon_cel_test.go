package sceneprojectbake

import (
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/fbx/scenefbx"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/lod/sceneface"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

func TestDecimateJoinedKeepsColoursToTheirParts(t *testing.T) {
	grid := func(x0 float32) render3d.Mesh {
		var m render3d.Mesh
		const n = 6
		for y := range n {
			for x := range n {
				m.Positions = append(m.Positions, math3d.Vec3{X: x0 + float32(x), Y: float32(y)})
				m.Normals = append(m.Normals, math3d.Vec3{Z: 1})
				m.UVs = append(m.UVs, math3d.Vec2{X: float32(x) / n, Y: float32(y) / n})
			}
		}
		for y := range n - 1 {
			for x := range n - 1 {
				i := uint32(y*n + x)
				m.Indices = append(m.Indices, i, i+1, i+n, i+1, i+n+1, i+n)
			}
		}
		return m
	}
	cloth, hair := grid(0), grid(5)
	alpha := make([]math3d.Vec4, len(hair.Positions))
	for i := range alpha {
		alpha[i] = math3d.Vec4{X: 1, Y: 1, Z: 1, W: 0.5}
	}
	b := colorBuilt(cloth, nil)
	d := b.Drawables[0]
	d.Parts = append(d.Parts, scenemodel.Part{Mesh: hair, MeshID: 2, MaterialID: 2, VertexColors: alpha})
	// The outline width mask on one part leaves the parts one surface to decimate.
	if !scenemesh.Joinable(d) {
		t.Fatal("a part with vertex colours beside one without is not joinable")
	}
	mm := &scenemesh.MeshMutator{Next: 3}
	if err := scenemesh.DecimateJoined(d, render3d.SimplifyOptions{TargetTriangles: 60}, mm, "test"); err != nil {
		t.Fatal(err)
	}
	if c := d.Parts[0].VertexColors; c != nil {
		t.Errorf("the part without colours came back with %d", len(c))
	}
	if c := d.Parts[1].VertexColors; len(c) != len(d.Parts[1].Mesh.Positions) || c[0].W != 0.5 {
		t.Errorf("the masked part's colours = %d for %d vertices", len(c), len(d.Parts[1].Mesh.Positions))
	}
}

func TestToonCharacterRefusesUnknownFlatKeep(t *testing.T) {
	b := colorBuilt(render3d.Mesh{Positions: []math3d.Vec3{{}, {X: 1}, {Y: 1}}, Indices: []uint32{0, 1, 2}}, nil)
	if _, _, err := sceneface.ToonCharacter(b, scenefbx.ToonOptions{Flat: 1, FlatKeep: []string{"cape"}}); err == nil || !strings.Contains(err.Error(), `"cape"`) {
		t.Errorf("err = %v, want the unknown part named", err)
	}
	if !scenefbx.IsToonPart("hair") || scenefbx.IsToonPart("cape") {
		t.Error("IsToonPart does not know the parts")
	}
}
