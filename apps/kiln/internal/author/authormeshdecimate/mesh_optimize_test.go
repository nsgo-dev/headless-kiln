package authormeshdecimate

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

func moptMakeShuffledGrid(n int, seed uint64) *scenemodel.Built {
	cols := n + 1
	vCount := cols * cols
	pos := make([]math3d.Vec3, vCount)
	nrm := make([]math3d.Vec3, vCount)
	uv := make([]math3d.Vec2, vCount)
	uv2 := make([]math3d.Vec2, vCount)
	tan := make([]math3d.Vec4, vCount)
	vcol := make([]math3d.Vec4, vCount)

	for y := range cols {
		for x := range cols {
			i := y*cols + x
			fx := float32(x) / float32(n)
			fy := float32(y) / float32(n)
			pos[i] = math3d.Vec3{X: fx * 4, Y: 0, Z: fy * 4}
			nrm[i] = math3d.Vec3{X: 0, Y: 1, Z: 0}
			uv[i] = math3d.Vec2{X: fx, Y: fy}
			uv2[i] = math3d.Vec2{X: 1 - fx, Y: 1 - fy}
			tan[i] = math3d.Vec4{X: 1, Y: 0, Z: 0, W: 1}
			vcol[i] = math3d.Vec4{X: fx, Y: fy, Z: 0.5, W: 1}
		}
	}

	tris := make([][3]uint32, 0, n*n*2)
	for y := range n {
		for x := range n {
			a := uint32(y*cols + x)
			b := uint32(y*cols + x + 1)
			c := uint32((y+1)*cols + x)
			d := uint32((y+1)*cols + x + 1)
			tris = append(tris, [3]uint32{a, c, b}, [3]uint32{b, c, d})
		}
	}

	// Deterministic Fisher-Yates shuffle to create poor cache locality.
	state := seed
	nextRand := func() uint64 {
		state = state*6364136223846793005 + 1442695040888963407
		return state >> 33
	}
	for i := len(tris) - 1; i > 0; i-- {
		j := int(nextRand() % uint64(i+1))
		tris[i], tris[j] = tris[j], tris[i]
	}

	indices := make([]uint32, 0, len(tris)*3)
	for _, t := range tris {
		indices = append(indices, t[0], t[1], t[2])
	}

	m := render3d.Mesh{
		Positions:    pos,
		Normals:      nrm,
		UVs:          uv,
		UV2s:         uv2,
		Tangents:     tan,
		LinearColors: vcol,
		Indices:      indices,
	}

	root := scene3d.NewNode("root")
	node := scene3d.NewNode("grid")
	root.AddChild(node)
	return &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"grid": node},
		Drawables: []*scenemodel.Drawable{
			{
				Node:   node,
				Object: "grid",
				Parts: []scenemodel.Part{
					{
						Mesh:         m,
						VertexColors: vcol,
						MeshID:       1,
						MaterialID:   0,
						Material: scenemodel.Material{
							Name:      "grid_mat",
							BaseColor: math3d.Vec4{X: 0.8, Y: 0.6, Z: 0.4, W: 1},
							Roughness: 0.4,
						},
					},
				},
			},
		},
		Meshes:    1,
		Materials: 1,
	}
}

func moptMeshAreaAndBounds(m render3d.Mesh) (area float64, minB, maxB math3d.Vec3) {
	minB = math3d.Vec3{X: math.MaxFloat32, Y: math.MaxFloat32, Z: math.MaxFloat32}
	maxB = math3d.Vec3{X: -math.MaxFloat32, Y: -math.MaxFloat32, Z: -math.MaxFloat32}
	for _, p := range m.Positions {
		if p.X < minB.X {
			minB.X = p.X
		}
		if p.Y < minB.Y {
			minB.Y = p.Y
		}
		if p.Z < minB.Z {
			minB.Z = p.Z
		}
		if p.X > maxB.X {
			maxB.X = p.X
		}
		if p.Y > maxB.Y {
			maxB.Y = p.Y
		}
		if p.Z > maxB.Z {
			maxB.Z = p.Z
		}
	}
	for t := 0; t+2 < len(m.Indices); t += 3 {
		a := m.Positions[m.Indices[t]]
		b := m.Positions[m.Indices[t+1]]
		c := m.Positions[m.Indices[t+2]]
		abx, aby, abz := float64(b.X-a.X), float64(b.Y-a.Y), float64(b.Z-a.Z)
		acx, acy, acz := float64(c.X-a.X), float64(c.Y-a.Y), float64(c.Z-a.Z)
		cx := aby*acz - abz*acy
		cy := abz*acx - abx*acz
		cz := abx*acy - aby*acx
		area += 0.5 * math.Sqrt(cx*cx+cy*cy+cz*cz)
	}
	return area, minB, maxB
}

func TestMeshOptimizeShuffledGridImprovesACMRAndATVR(t *testing.T) {
	built := moptMakeShuffledGrid(16, 42)
	origPart := built.Drawables[0].Parts[0]
	areaBefore, minBefore, maxBefore := moptMeshAreaAndBounds(origPart.Mesh)

	opts := DefaultMeshOptimizeOptions()
	rep, err := OptimizeMeshBuilt(built, opts)
	if err != nil {
		t.Fatalf("OptimizeMeshBuilt failed: %v", err)
	}

	if rep.Submeshes != 1 {
		t.Fatalf("Submeshes = %d, want 1", rep.Submeshes)
	}
	if rep.Triangles != 16*16*2 {
		t.Fatalf("Triangles = %d, want %d", rep.Triangles, 16*16*2)
	}
	if rep.InputVertices != 17*17 || rep.OutputVertices != 17*17 {
		t.Fatalf("vertices %d -> %d, want 289 -> 289", rep.InputVertices, rep.OutputVertices)
	}
	if rep.CacheSize != DefaultMeshOptimizeCacheSize {
		t.Fatalf("CacheSize = %d, want %d", rep.CacheSize, DefaultMeshOptimizeCacheSize)
	}
	if !(rep.ACMRAfter < rep.ACMRBefore) {
		t.Fatalf("expected ACMRAfter < ACMRBefore, got before=%.4f after=%.4f", rep.ACMRBefore, rep.ACMRAfter)
	}
	if !(rep.ATVRAfter < rep.ATVRBefore) {
		t.Fatalf("expected ATVRAfter < ATVRBefore, got before=%.4f after=%.4f", rep.ATVRBefore, rep.ATVRAfter)
	}
	if rep.ACMRAfter > 0.85 {
		t.Fatalf("expected Forsyth ACMR <= 0.85 on 16x16 grid, got %.4f (before=%.4f)", rep.ACMRAfter, rep.ACMRBefore)
	}
	if rep.CacheMissesAfter >= rep.CacheMissesBefore {
		t.Fatalf("expected fewer cache misses, got before=%d after=%d", rep.CacheMissesBefore, rep.CacheMissesAfter)
	}

	optPart := built.Drawables[0].Parts[0]
	areaAfter, minAfter, maxAfter := moptMeshAreaAndBounds(optPart.Mesh)
	if math.Abs(areaAfter-areaBefore) > 1e-4 {
		t.Fatalf("surface area changed: before=%.6f after=%.6f", areaBefore, areaAfter)
	}
	if minAfter != minBefore || maxAfter != maxBefore {
		t.Fatalf("bounds changed: min %v->%v max %v->%v", minBefore, minAfter, maxBefore, maxAfter)
	}
	if len(optPart.Mesh.Normals) != len(optPart.Mesh.Positions) ||
		len(optPart.Mesh.UVs) != len(optPart.Mesh.Positions) ||
		len(optPart.Mesh.UV2s) != len(optPart.Mesh.Positions) ||
		len(optPart.Mesh.Tangents) != len(optPart.Mesh.Positions) ||
		len(optPart.VertexColors) != len(optPart.Mesh.Positions) {
		t.Fatalf("vertex attribute lengths mismatch after optimization")
	}
	if optPart.Material.Name != "grid_mat" {
		t.Fatalf("material changed: %q", optPart.Material.Name)
	}
}

func TestMeshOptimizeVertexFetchMonotonicFirstAppearance(t *testing.T) {
	built := moptMakeShuffledGrid(16, 1337)
	opts := DefaultMeshOptimizeOptions()
	if _, err := OptimizeMeshBuilt(built, opts); err != nil {
		t.Fatalf("OptimizeMeshBuilt failed: %v", err)
	}

	indices := built.Drawables[0].Parts[0].Mesh.Indices
	seen := make(map[uint32]bool)
	var nextExpected uint32
	for pos, idx := range indices {
		if !seen[idx] {
			if idx != nextExpected {
				t.Fatalf("at index %d: first appearance vertex = %d, want %d", pos, idx, nextExpected)
			}
			seen[idx] = true
			nextExpected++
		}
	}
	if int(nextExpected) != len(built.Drawables[0].Parts[0].Mesh.Positions) {
		t.Fatalf("unique referenced vertices = %d, positions = %d", nextExpected, len(built.Drawables[0].Parts[0].Mesh.Positions))
	}
}

func TestMeshOptimizeDeduplicateVertsAndDropUnreferenced(t *testing.T) {
	// Unindexed quad (6 vertices for 2 triangles, 2 duplicates) + 2 unreferenced loose vertices.
	m := render3d.Mesh{
		Positions: []math3d.Vec3{
			{X: 0, Y: 0, Z: 0},
			{X: 1, Y: 0, Z: 0},
			{X: 1, Y: 1, Z: 0},
			{X: 0, Y: 0, Z: 0},
			{X: 1, Y: 1, Z: 0},
			{X: 0, Y: 1, Z: 0},
			{X: 9, Y: 9, Z: 9}, // unreferenced
			{X: 8, Y: 8, Z: 8}, // unreferenced
		},
		Normals: []math3d.Vec3{
			{Z: 1}, {Z: 1}, {Z: 1},
			{Z: 1}, {Z: 1}, {Z: 1},
			{Z: 1}, {Z: 1},
		},
		UVs: []math3d.Vec2{
			{X: 0, Y: 0}, {X: 1, Y: 0}, {X: 1, Y: 1},
			{X: 0, Y: 0}, {X: 1, Y: 1}, {X: 0, Y: 1},
			{X: 0, Y: 0}, {X: 0, Y: 0},
		},
		Indices: []uint32{0, 1, 2, 3, 4, 5},
	}
	root := scene3d.NewNode("root")
	node := scene3d.NewNode("quad")
	root.AddChild(node)
	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"quad": node},
		Drawables: []*scenemodel.Drawable{
			{
				Node:   node,
				Object: "quad",
				Parts:  []scenemodel.Part{{Mesh: m, MeshID: 1}},
			},
		},
		Meshes: 1,
	}

	opts := DefaultMeshOptimizeOptions()
	opts.OptimizeFetch = false
	rep, err := OptimizeMeshBuilt(built, opts)
	if err != nil {
		t.Fatalf("OptimizeMeshBuilt failed: %v", err)
	}
	if rep.InputVertices != 8 || rep.OutputVertices != 4 {
		t.Fatalf("vertices %d -> %d, want 8 -> 4", rep.InputVertices, rep.OutputVertices)
	}
	if rep.Triangles != 2 {
		t.Fatalf("triangles = %d, want 2", rep.Triangles)
	}
}

func TestMeshOptimizeDeterministicAndGLBRoundTrip(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "input.glb")
	outA := filepath.Join(dir, "opt_a.glb")
	outB := filepath.Join(dir, "opt_b.glb")

	built := moptMakeShuffledGrid(16, 99)
	glb, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		t.Fatalf("ExportGLB input: %v", err)
	}
	if err := os.WriteFile(inPath, glb, 0o644); err != nil {
		t.Fatalf("write input glb: %v", err)
	}

	opts := DefaultMeshOptimizeOptions()
	repA, err := OptimizeMeshGLB(inPath, outA, opts)
	if err != nil {
		t.Fatalf("OptimizeMeshGLB A: %v", err)
	}
	repB, err := OptimizeMeshGLB(inPath, outB, opts)
	if err != nil {
		t.Fatalf("OptimizeMeshGLB B: %v", err)
	}

	if repA.ACMRAfter != repB.ACMRAfter || repA.ATVRAfter != repB.ATVRAfter ||
		repA.CacheMissesAfter != repB.CacheMissesAfter || repA.OutputVertices != repB.OutputVertices {
		t.Fatalf("non-deterministic reports:\nA=%+v\nB=%+v", repA, repB)
	}
	bytesA, err := os.ReadFile(outA)
	if err != nil {
		t.Fatalf("read outA: %v", err)
	}
	bytesB, err := os.ReadFile(outB)
	if err != nil {
		t.Fatalf("read outB: %v", err)
	}
	if !bytes.Equal(bytesA, bytesB) {
		t.Fatalf("non-deterministic GLB output bytes (%d vs %d)", len(bytesA), len(bytesB))
	}

	doc, err := gltf.Load(bytesA, nil)
	if err != nil {
		t.Fatalf("gltf.Load output failed: %v", err)
	}
	if len(doc.Meshes) != 1 || len(doc.Meshes[0].Primitives) != 1 {
		t.Fatalf("unexpected GLB mesh structure: %d meshes", len(doc.Meshes))
	}
	prim := doc.Meshes[0].Primitives[0]
	if len(prim.Positions) != 17*17 || len(prim.Indices) != 16*16*2*3 {
		t.Fatalf("unexpected GLB primitive counts: pos=%d idx=%d", len(prim.Positions), len(prim.Indices))
	}
}

func TestMeshOptimizeInvalidOptionsAndCacheSizes(t *testing.T) {
	built := moptMakeShuffledGrid(4, 7)

	if _, err := OptimizeMeshBuilt(nil, DefaultMeshOptimizeOptions()); err == nil {
		t.Fatal("expected error for nil built scene")
	}

	for _, badSize := range []int{-1, 0, 7, 65, 128} {
		opts := DefaultMeshOptimizeOptions()
		opts.CacheSize = badSize
		if _, err := OptimizeMeshBuilt(built, opts); err == nil {
			t.Fatalf("expected error for CacheSize=%d", badSize)
		}
	}

	if _, err := OptimizeMeshGLB("", "out.glb", DefaultMeshOptimizeOptions()); err == nil {
		t.Fatal("expected error for empty input path")
	}
	if _, err := OptimizeMeshGLB("in.glb", "", DefaultMeshOptimizeOptions()); err == nil {
		t.Fatal("expected error for empty output path")
	}

	for _, cs := range []int{8, 16, 32, 64} {
		b := moptMakeShuffledGrid(12, 123)
		opts := DefaultMeshOptimizeOptions()
		opts.CacheSize = cs
		rep, err := OptimizeMeshBuilt(b, opts)
		if err != nil {
			t.Fatalf("CacheSize=%d failed: %v", cs, err)
		}
		if rep.CacheSize != cs || !(rep.ACMRAfter < rep.ACMRBefore) {
			t.Fatalf("CacheSize=%d: unexpected report %+v", cs, rep)
		}
	}
}
