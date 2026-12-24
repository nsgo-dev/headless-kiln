package voxworld_test

import (
	"bytes"
	"errors"
	"maps"
	"reflect"
	"slices"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/voxworld"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/voxwrite"
	"github.com/nsgo-dev/nsgo-game/pkg/resource"
	"github.com/nsgo-dev/nsgo-game/pkg/voxel"
)

// barGrid is a 6x2x1 grid: a red bar of five voxels along X on the floor, a glass voxel on its first, and an unused green swatch, so a 4-block chunk splits the bar in two.
func barGrid() *voxwrite.Grid {
	g := &voxwrite.Grid{Size: [3]int{6, 2, 1}, Cells: make([]int32, 12), Swatches: []voxwrite.Swatch{
		{R: 200, G: 30, B: 30},
		{R: 0, G: 255, B: 0},
		{R: 120, G: 180, B: 255, Material: voxwrite.Material{Kind: voxwrite.Glass, Trans: 0.6, Rough: 0.1, IOR: 1.4}},
	}}
	for x := range 5 {
		g.Cells[x] = 1
	}
	g.Cells[6] = 3
	return g
}

// TestBuild writes one block type per used swatch in swatch order, splits the bar across two chunks of 4, lists each material file in its directory, and holds a document that voxel.Validate accepts, that parses back to itself and that a voxel.World loaded from it exports unchanged, so the runs are canonical.
func TestBuild(t *testing.T) {
	res, err := voxworld.Build(barGrid(), voxworld.Options{Name: "bar", ChunkSize: 4, VoxelSize: 0.5, MaterialsDir: "bar.materials"})
	if err != nil {
		t.Fatal(err)
	}
	doc := res.Doc
	want := []voxel.BlockDoc{
		{ID: 1, Name: "color_c81e1e", MaterialID: 1, Color: "#c81e1e"},
		{ID: 2, Name: "color_78b4ff", Transparent: true, MaterialID: 2, LightOpacity: 6, Color: "#78b4ff"},
	}
	if !reflect.DeepEqual(doc.Palette, want) {
		t.Fatalf("palette %+v, want %+v", doc.Palette, want)
	}
	if wantMats := []voxel.MaterialDoc{{ID: 1, Path: "bar.materials/1.material.yaml"}, {ID: 2, Path: "bar.materials/2.material.yaml"}}; !reflect.DeepEqual(doc.Materials, wantMats) {
		t.Fatalf("materials %+v, want %+v", doc.Materials, wantMats)
	}
	if len(doc.Chunks) != 2 || doc.Chunks[0].X != 0 || doc.Chunks[1].X != 1 || doc.VoxelSize != 0.5 {
		t.Fatalf("chunks %+v, voxel size %v", doc.Chunks, doc.VoxelSize)
	}
	r := res.Report
	if r.Size != [3]int{6, 2, 1} || r.Chunks != 2 || r.Voxels != 6 || len(r.Blocks) != 2 || r.Blocks[0].Voxels != 5 || r.Materials != 2 {
		t.Fatalf("report %+v", r)
	}
	if err := voxel.Validate(doc); err != nil {
		t.Fatal(err)
	}
	data, mats, err := res.Encode()
	if err != nil {
		t.Fatal(err)
	}
	back, err := voxel.Parse(data)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(back, doc) {
		t.Fatalf("parsed %+v, want %+v", back, doc)
	}
	w, err := voxel.FromDoc(back)
	if err != nil {
		t.Fatal(err)
	}
	if again := w.ToDoc("bar"); !reflect.DeepEqual(again, doc) {
		t.Fatalf("world exports %+v, want %+v", again, doc)
	}
	if w.Block(voxel.BlockCoord{X: 4}) != 1 || w.Block(voxel.BlockCoord{Y: 1}) != 2 || w.Block(voxel.BlockCoord{X: 5}) != voxel.Air {
		t.Fatal("blocks are not where the cells were")
	}

	if names := slices.Sorted(maps.Keys(mats)); !slices.Equal(names, []string{"1.material.yaml", "2.material.yaml"}) {
		t.Fatalf("material files %v", names)
	}
	glass, err := resource.ParseAs[*resource.Material](mats["2.material.yaml"])
	if err != nil {
		t.Fatal(err)
	}
	if glass.Name != "color_78b4ff" || glass.BaseColor != "" || glass.Transmission != 0.6 || glass.IOR != 1.4 || glass.Roughness == nil || *glass.Roughness != 0.1 {
		t.Fatalf("glass material %+v", glass)
	}
	red, err := resource.ParseAs[*resource.Material](mats["1.material.yaml"])
	if err != nil {
		t.Fatal(err)
	}
	if red.BaseColor != "" || red.Roughness != nil || red.Transmission != 0 {
		t.Fatalf("red material %+v", red)
	}
}

// TestBuildDeterministic encodes the same bytes twice.
func TestBuildDeterministic(t *testing.T) {
	var outs [2][]byte
	for i := range outs {
		res, err := voxworld.Build(barGrid(), voxworld.Options{Name: "bar", ChunkSize: 4})
		if err != nil {
			t.Fatal(err)
		}
		data, mats, err := res.Encode()
		if err != nil {
			t.Fatal(err)
		}
		outs[i] = append(append(data, mats["1.material.yaml"]...), mats["2.material.yaml"]...)
	}
	if !bytes.Equal(outs[0], outs[1]) {
		t.Fatal("two builds differ")
	}
}

// TestBuildMeshFaces loads the world into a voxel.World and meshes its chunk: the bar's five opaque voxels and the glass voxel on top show 27 faces one by one, since the red top under the glass shows through it while the glass face on the red is hidden, and greedy meshing merges the bar to 6 quads beside the glass's 5.
func TestBuildMeshFaces(t *testing.T) {
	res, err := voxworld.Build(barGrid(), voxworld.Options{})
	if err != nil {
		t.Fatal(err)
	}
	w, err := voxel.FromDoc(res.Doc)
	if err != nil {
		t.Fatal(err)
	}
	m := voxel.NewMesher()
	naive := m.MeshChunk(w, voxel.ChunkCoord{}, voxel.MeshOptions{DisableGreedy: true})
	// The bar: 5 voxels × 4 sides + 2 ends = 22 faces. The glass: 6 faces less the one on the bar.
	if naive.QuadCount != 27 {
		t.Fatalf("naive mesh has %d quads, want 27", naive.QuadCount)
	}
	greedy := m.MeshChunk(w, voxel.ChunkCoord{}, voxel.MeshOptions{})
	if greedy.QuadCount != 11 || len(greedy.SubMeshes) != 2 || greedy.SubMeshes[0].MaterialID != 1 || greedy.SubMeshes[1].MaterialID != 2 {
		t.Fatalf("greedy mesh has %d quads in %+v, want 11 in materials 1 and 2", greedy.QuadCount, greedy.SubMeshes)
	}
}

// TestBuildByKind groups blocks by material type into the fixed kind MaterialIDs, leaves the colours on the blocks, marks emitters' light level and nonSolid colours, and refuses a nonSolid colour no voxel uses.
func TestBuildByKind(t *testing.T) {
	g := &voxwrite.Grid{Size: [3]int{4, 1, 1}, Cells: []int32{1, 1, 2, 3}, Swatches: []voxwrite.Swatch{
		{R: 255, G: 0, B: 0},
		{R: 0, G: 0, B: 255},
		{R: 255, G: 255, B: 0, Material: voxwrite.Material{Kind: voxwrite.Emit, Emit: 0.6}},
	}}
	res, err := voxworld.Build(g, voxworld.Options{MaterialBy: voxworld.ByKind, Names: []string{"brick", "", ""}, NonSolid: [][3]uint8{{0, 0, 255}}})
	if err != nil {
		t.Fatal(err)
	}
	want := []voxel.BlockDoc{
		{ID: 1, Name: "brick", MaterialID: 1, Color: "#ff0000"},
		{ID: 2, Name: "color_0000ff", MaterialID: 1, NonSolid: true, Color: "#0000ff"},
		{ID: 3, Name: "color_ffff00", MaterialID: 4, Emissive: 9, Color: "#ffff00"},
	}
	if !reflect.DeepEqual(res.Doc.Palette, want) {
		t.Fatalf("palette %+v, want %+v", res.Doc.Palette, want)
	}
	if len(res.Materials) != 2 || res.Materials[0].ID != 1 || res.Materials[1].ID != 4 {
		t.Fatalf("materials %+v", res.Materials)
	}
	// The blocks carry their colours, so the materials are white.
	if d := res.Materials[0].Resource; d.Name != "diffuse" || d.BaseColor != "" {
		t.Fatalf("diffuse material %+v", d)
	}
	if e := res.Materials[1].Resource; e.Name != "emit" || e.BaseColor != "" || e.Emissive == "" {
		t.Fatalf("emit material %+v", e)
	}
	if _, err := voxworld.Build(g, voxworld.Options{NonSolid: [][3]uint8{{1, 2, 3}}}); !errors.Is(err, voxworld.ErrNonSolidUnused) {
		t.Fatalf("unused nonSolid colour: %v", err)
	}
	if _, err := voxworld.Build(g, voxworld.Options{ChunkSize: 12}); err == nil {
		t.Fatal("chunk size 12 accepted")
	}
}
