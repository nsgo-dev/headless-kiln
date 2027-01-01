package authorpartjoin

import (
	"reflect"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// sheet is a flat quad from x to x+1, facing up, or down with flip.
func sheet(x float32, flip bool) render3d.Mesh {
	m := render3d.Mesh{Positions: []math3d.Vec3{{X: x}, {X: x, Z: 1}, {X: x + 1, Z: 1}, {X: x + 1}}, Indices: []uint32{0, 1, 2, 0, 2, 3}, Faces: []uint32{4}}
	if flip {
		m.Indices = []uint32{0, 2, 1, 0, 3, 2}
	}
	return m
}

func TestGroups(t *testing.T) {
	for _, tc := range []struct {
		name  string
		parts []render3d.Mesh
		want  [][]int
	}{
		{"one", []render3d.Mesh{sheet(0, false)}, [][]int{{0}}},
		{"chain", []render3d.Mesh{sheet(0, false), sheet(5, false), sheet(2, false), sheet(1, false)}, [][]int{{0, 2, 3}, {1}}},
		{"facing the other way", []render3d.Mesh{sheet(0, false), sheet(1, true)}, [][]int{{0}, {1}}},
		{"on top of each other", []render3d.Mesh{sheet(0, false), sheet(0, false)}, [][]int{{0}, {1}}},
	} {
		d := &scenemodel.Drawable{}
		var pis []int
		for i, m := range tc.parts {
			d.Parts = append(d.Parts, scenemodel.Part{Mesh: m})
			pis = append(pis, i)
		}
		if got := Groups(d, pis); !reflect.DeepEqual(got, tc.want) {
			t.Errorf("%s: %v, want %v", tc.name, got, tc.want)
		}
	}
}

func TestJoinAndWriteKeepEachPartsAttributes(t *testing.T) {
	plain, rich := sheet(0, false), sheet(1, false)
	for range rich.Positions {
		rich.Normals = append(rich.Normals, math3d.Vec3{Y: 1})
		rich.UVs = append(rich.UVs, math3d.Vec2{X: 0.5})
		rich.Tangents = append(rich.Tangents, math3d.Vec4{X: 1, W: 1})
	}
	d := &scenemodel.Drawable{Parts: []scenemodel.Part{{Mesh: plain}, {Mesh: rich, VertexColors: make([]math3d.Vec4, 4)}}}
	j := Join(d, []int{0, 1})
	if len(j.Mesh.Positions) != 8 || len(j.Mesh.Normals) != 8 || !reflect.DeepEqual(j.Mesh.Faces, []uint32{4, 4}) || !reflect.DeepEqual(j.TriangleParts(), []int32{0, 0, 1, 1}) {
		t.Fatalf("joined %+v", j.Mesh)
	}
	j.Write(d)
	for i, want := range []render3d.Mesh{plain, rich} {
		if got := d.Parts[i].Mesh; !reflect.DeepEqual(got, want) {
			t.Errorf("part %d is %+v, want %+v", i, got, want)
		}
	}
	if d.Parts[0].VertexColors != nil || len(d.Parts[1].VertexColors) != 4 {
		t.Error("the vertex colours went to the wrong part")
	}
}
