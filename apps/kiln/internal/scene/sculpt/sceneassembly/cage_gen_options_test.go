package sceneassembly

import (
	"math"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// cageTestCube builds a hard-edged cube of half size h centred on the origin: 24 split vertices, 12 outward triangles.
func cageTestCube(h float32) render3d.Mesh {
	type face struct {
		n math3d.Vec3
		p [4]math3d.Vec3
	}
	faces := []face{
		{math3d.Vec3{Z: 1}, [4]math3d.Vec3{{X: -h, Y: -h, Z: h}, {X: h, Y: -h, Z: h}, {X: h, Y: h, Z: h}, {X: -h, Y: h, Z: h}}},
		{math3d.Vec3{Z: -1}, [4]math3d.Vec3{{X: h, Y: -h, Z: -h}, {X: -h, Y: -h, Z: -h}, {X: -h, Y: h, Z: -h}, {X: h, Y: h, Z: -h}}},
		{math3d.Vec3{X: 1}, [4]math3d.Vec3{{X: h, Y: -h, Z: h}, {X: h, Y: -h, Z: -h}, {X: h, Y: h, Z: -h}, {X: h, Y: h, Z: h}}},
		{math3d.Vec3{X: -1}, [4]math3d.Vec3{{X: -h, Y: -h, Z: -h}, {X: -h, Y: -h, Z: h}, {X: -h, Y: h, Z: h}, {X: -h, Y: h, Z: -h}}},
		{math3d.Vec3{Y: 1}, [4]math3d.Vec3{{X: -h, Y: h, Z: h}, {X: h, Y: h, Z: h}, {X: h, Y: h, Z: -h}, {X: -h, Y: h, Z: -h}}},
		{math3d.Vec3{Y: -1}, [4]math3d.Vec3{{X: -h, Y: -h, Z: -h}, {X: h, Y: -h, Z: -h}, {X: h, Y: -h, Z: h}, {X: -h, Y: -h, Z: h}}},
	}
	var m render3d.Mesh
	for _, f := range faces {
		base := uint32(len(m.Positions))
		for _, p := range f.p {
			m.Positions = append(m.Positions, p)
			m.Normals = append(m.Normals, f.n)
		}
		m.Indices = append(m.Indices, base, base+1, base+2, base, base+2, base+3)
	}
	return m
}

func cageTestBuilt(m render3d.Mesh, lods ...render3d.Mesh) *scenemodel.Built {
	node := scene3d.NewNode("cube")
	root := scene3d.NewNode("main")
	_ = root.AddChild(node)
	p := scenemodel.Part{Mesh: m, Material: scenemodel.Material{BaseColor: math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1}}}
	for i, l := range lods {
		p.LODs = append(p.LODs, scenemodel.PartLOD{Mesh: l, MeshID: uint32(i + 1)})
	}
	return &scenemodel.Built{
		Layers:    map[string]*scene3d.Node{"main": root},
		Drawables: []*scenemodel.Drawable{{Node: node, Object: "cube", Parts: []scenemodel.Part{p}}},
	}
}

func TestCageRelativeOffsetScalesByDiagonal(t *testing.T) {
	rep, err := BuildBakeCage(cageTestBuilt(cageTestCube(0.5)), BakeCageOptions{Offset: 0.1, Relative: true})
	if err != nil {
		t.Fatalf("BuildBakeCage: %v", err)
	}
	want := 0.1 * math.Sqrt(3)
	if math.Abs(rep.MinOffset-want) > 1e-9 || math.Abs(rep.MaxOffset-want) > 1e-9 {
		t.Fatalf("relative offset = [%v, %v], want %v", rep.MinOffset, rep.MaxOffset, want)
	}
}

func TestCageMaxOffsetClampsAutoFit(t *testing.T) {
	high := cageTestBuilt(cageTestCube(0.62))
	opts := BakeCageOptions{High: high, Padding: 0.01, PaddingSet: true, Smooth: 2, SmoothSet: true}
	rep, err := BuildBakeCage(cageTestBuilt(cageTestCube(0.5)), opts)
	if err != nil {
		t.Fatalf("BuildBakeCage: %v", err)
	}
	if rep.MaxOffset <= 0.1 {
		t.Fatalf("unclamped auto-fit max offset = %v, want > 0.1", rep.MaxOffset)
	}
	opts.MaxOffset = 0.05
	rep, err = BuildBakeCage(cageTestBuilt(cageTestCube(0.5)), opts)
	if err != nil {
		t.Fatalf("BuildBakeCage clamped: %v", err)
	}
	if rep.MaxOffset > 0.05+1e-12 || rep.MinOffset > 0.05+1e-12 {
		t.Fatalf("clamped offsets = [%v, %v], want <= 0.05", rep.MinOffset, rep.MaxOffset)
	}
	opts.MaxOffset = -1
	if _, err := BuildBakeCage(cageTestBuilt(cageTestCube(0.5)), opts); err == nil {
		t.Fatal("negative MaxOffset succeeded")
	}
}

func TestCageExtrudesLODsWithFinestLevel(t *testing.T) {
	base := cageTestCube(0.5)
	lod := cageTestCube(0.5)
	low := cageTestBuilt(base, lod)
	rep, err := BuildBakeCage(low, BakeCageOptions{Offset: 0.05})
	if err != nil {
		t.Fatalf("BuildBakeCage: %v", err)
	}
	if rep.LODVertices != len(lod.Positions) {
		t.Fatalf("LODVertices = %d, want %d", rep.LODVertices, len(lod.Positions))
	}
	p := low.Drawables[0].Parts[0]
	for i, got := range p.LODs[0].Mesh.Positions {
		want := p.Mesh.Positions[i]
		if d := got.Sub(want).Len(); d > 1e-5 {
			t.Fatalf("LOD vertex %d = %v, want the finest level's cage vertex %v", i, got, want)
		}
		if n := p.LODs[0].Mesh.Normals[i]; n.Sub(p.Mesh.Normals[i]).Len() > 1e-5 {
			t.Fatalf("LOD normal %d = %v, want %v", i, n, p.Mesh.Normals[i])
		}
	}

	rep, err = BuildBakeCage(cageTestBuilt(cageTestCube(0.5)), BakeCageOptions{Offset: 0.05})
	if err != nil {
		t.Fatalf("BuildBakeCage without LODs: %v", err)
	}
	if rep.LODVertices != 0 {
		t.Fatalf("LODVertices without LODs = %d", rep.LODVertices)
	}
}
