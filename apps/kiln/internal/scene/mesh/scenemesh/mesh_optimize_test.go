package scenemesh

import (
	"math"
	"slices"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
	"github.com/nsgo-dev/nsgo/core"
)

func makeGridMesh(cols, rows int, shuffle bool) render3d.Mesh {
	w := cols + 1
	h := rows + 1
	pos := make([]math3d.Vec3, 0, w*h)
	nrm := make([]math3d.Vec3, 0, w*h)
	uvs := make([]math3d.Vec2, 0, w*h)
	for r := range h {
		for c := range w {
			pos = append(pos, math3d.Vec3{X: float32(c), Y: 0, Z: float32(r)})
			nrm = append(nrm, math3d.Vec3{Y: 1})
			uvs = append(uvs, math3d.Vec2{X: float32(c) / float32(cols), Y: float32(r) / float32(rows)})
		}
	}
	tris := make([][3]uint32, 0, cols*rows*2)
	for r := range rows {
		for c := range cols {
			v00 := uint32(r*w + c)
			v10 := uint32(r*w + c + 1)
			v01 := uint32((r+1)*w + c)
			v11 := uint32((r+1)*w + c + 1)
			tris = append(tris, [3]uint32{v00, v01, v10}, [3]uint32{v10, v01, v11})
		}
	}
	if shuffle {
		// Deterministic Fisher-Yates shuffle using a fixed LCG seed.
		state := uint64(0x5eed123456789abc)
		for i := len(tris) - 1; i > 0; i-- {
			state = state*6364136223846793005 + 1442695040888963407
			j := int((state >> 33) % uint64(i+1))
			tris[i], tris[j] = tris[j], tris[i]
		}
	}
	idx := make([]uint32, 0, len(tris)*3)
	for _, tri := range tris {
		idx = append(idx, tri[0], tri[1], tri[2])
	}
	return render3d.Mesh{Positions: pos, Normals: nrm, UVs: uvs, Indices: idx}
}

func TestOptimizeVertexCacheReducesACMR(t *testing.T) {
	m := makeGridMesh(32, 32, true)
	before := MeasureVertexCache(m, DefaultOptimizeCacheSize)
	if before.ACMR < 1.8 {
		t.Fatalf("expected shuffled grid ACMR >= 1.8, got %.4f", before.ACMR)
	}

	opt1 := OptimizeVertexCache(m.Indices, len(m.Positions))
	opt2 := OptimizeVertexCache(m.Indices, len(m.Positions))
	if !slices.Equal(opt1, opt2) {
		t.Fatal("OptimizeVertexCache is not deterministic")
	}
	if len(opt1) != len(m.Indices) {
		t.Fatalf("triangle count changed: got %d indices, want %d", len(opt1), len(m.Indices))
	}

	// Verify exact triangle set and winding preservation.
	origSet := make(map[[3]uint32]int, len(m.Indices)/3)
	for i := 0; i < len(m.Indices); i += 3 {
		origSet[[3]uint32{m.Indices[i], m.Indices[i+1], m.Indices[i+2]}]++
	}
	for i := 0; i < len(opt1); i += 3 {
		k := [3]uint32{opt1[i], opt1[i+1], opt1[i+2]}
		origSet[k]--
		if origSet[k] < 0 {
			t.Fatalf("unexpected or extra triangle %v after OptimizeVertexCache", k)
		}
	}

	afterMesh := m
	afterMesh.Indices = opt1
	after := MeasureVertexCache(afterMesh, DefaultOptimizeCacheSize)
	if after.ACMR >= 0.85 {
		t.Fatalf("expected Forsyth 16-entry ACMR < 0.85 on 32x32 grid, got %.4f (before=%.4f)", after.ACMR, before.ACMR)
	}
	if after.ATVR >= 1.5 {
		t.Fatalf("expected Forsyth 16-entry ATVR < 1.5 on 32x32 grid, got %.4f (before=%.4f)", after.ATVR, before.ATVR)
	}
}

func TestOptimizeVertexFetchLocalityAndAttributes(t *testing.T) {
	// 6 vertices, where vertices 1 and 4 are unreferenced and used vertices appear out of order.
	m := render3d.Mesh{
		Positions: []math3d.Vec3{
			{X: 0, Y: 0, Z: 0},
			{X: 99, Y: 99, Z: 99}, // unused
			{X: 2, Y: 0, Z: 0},
			{X: 3, Y: 1, Z: 0},
			{X: 88, Y: 88, Z: 88}, // unused
			{X: 5, Y: 2, Z: 0},
		},
		Normals: []math3d.Vec3{
			{Y: 1}, {X: 1}, {Y: 1}, {Z: 1}, {X: -1}, {Y: -1},
		},
		Tangents: []math3d.Vec4{
			{X: 1, W: 1}, {X: 2, W: 1}, {X: 3, W: 1}, {X: 4, W: -1}, {X: 5, W: 1}, {X: 6, W: -1},
		},
		UVs: []math3d.Vec2{
			{X: 0.0, Y: 0.0}, {X: 0.1, Y: 0.1}, {X: 0.2, Y: 0.2}, {X: 0.3, Y: 0.3}, {X: 0.4, Y: 0.4}, {X: 0.5, Y: 0.5},
		},
		UV2s: []math3d.Vec2{
			{X: 1.0, Y: 0.0}, {X: 1.1, Y: 0.1}, {X: 1.2, Y: 0.2}, {X: 1.3, Y: 0.3}, {X: 1.4, Y: 0.4}, {X: 1.5, Y: 0.5},
		},
		Colors: []core.Color{
			core.RGB(0x100000),
			core.RGB(0x200000),
			core.RGB(0x300000),
			core.RGB(0x400000),
			core.RGB(0x500000),
			core.RGB(0x600000),
		},
		LinearColors: []math3d.Vec4{
			{X: 0.1, W: 1}, {X: 0.2, W: 1}, {X: 0.3, W: 1}, {X: 0.4, W: 1}, {X: 0.5, W: 1}, {X: 0.6, W: 1},
		},
		Indices: []uint32{5, 3, 2, 2, 3, 0},
	}
	att := &VertexFetchAttachments{
		VertexColors: slices.Clone(m.LinearColors),
		Skin: &scenemodel.PartSkin{
			Joints:  [][4]uint16{{0, 1, 0, 0}, {9, 9, 9, 9}, {2, 3, 0, 0}, {4, 5, 0, 0}, {8, 8, 8, 8}, {6, 7, 0, 0}},
			Weights: []math3d.Vec4{{X: 1}, {X: 1}, {X: 0.5, Y: 0.5}, {X: 0.7, Y: 0.3}, {X: 1}, {X: 0.2, Y: 0.8}},
		},
		MorphTargets: []scenemodel.MorphTarget{
			{
				Name:      "smile",
				Positions: []math3d.Vec3{{X: 0.01}, {X: 0.99}, {X: 0.02}, {X: 0.03}, {X: 0.88}, {X: 0.05}},
				Normals:   []math3d.Vec3{{Y: 0.01}, {Y: 0.99}, {Y: 0.02}, {Y: 0.03}, {Y: 0.88}, {Y: 0.05}},
			},
		},
	}

	// Snapshot expected per-corner values before reordering.
	type cornerSnap struct {
		pos    math3d.Vec3
		nrm    math3d.Vec3
		tan    math3d.Vec4
		uv     math3d.Vec2
		uv2    math3d.Vec2
		col    core.Color
		lcol   math3d.Vec4
		vcol   math3d.Vec4
		joints [4]uint16
		weight math3d.Vec4
		mPos   math3d.Vec3
		mNrm   math3d.Vec3
	}
	expected := make([]cornerSnap, len(m.Indices))
	for i, idx := range m.Indices {
		expected[i] = cornerSnap{
			pos:    m.Positions[idx],
			nrm:    m.Normals[idx],
			tan:    m.Tangents[idx],
			uv:     m.UVs[idx],
			uv2:    m.UV2s[idx],
			col:    m.Colors[idx],
			lcol:   m.LinearColors[idx],
			vcol:   att.VertexColors[idx],
			joints: att.Skin.Joints[idx],
			weight: att.Skin.Weights[idx],
			mPos:   att.MorphTargets[0].Positions[idx],
			mNrm:   att.MorphTargets[0].Normals[idx],
		}
	}

	remap := OptimizeVertexFetch(&m, att)
	if len(m.Positions) != 4 {
		t.Fatalf("expected 4 compacted vertices, got %d", len(m.Positions))
	}
	if remap[1] != ^uint32(0) || remap[4] != ^uint32(0) {
		t.Fatalf("expected unreferenced vertices 1 and 4 dropped, got remap=%v", remap)
	}
	wantIndices := []uint32{0, 1, 2, 2, 1, 3}
	if !slices.Equal(m.Indices, wantIndices) {
		t.Fatalf("first-use indices = %v, want %v", m.Indices, wantIndices)
	}

	for i, idx := range m.Indices {
		got := cornerSnap{
			pos:    m.Positions[idx],
			nrm:    m.Normals[idx],
			tan:    m.Tangents[idx],
			uv:     m.UVs[idx],
			uv2:    m.UV2s[idx],
			col:    m.Colors[idx],
			lcol:   m.LinearColors[idx],
			vcol:   att.VertexColors[idx],
			joints: att.Skin.Joints[idx],
			weight: att.Skin.Weights[idx],
			mPos:   att.MorphTargets[0].Positions[idx],
			mNrm:   att.MorphTargets[0].Normals[idx],
		}
		if got != expected[i] {
			t.Fatalf("corner %d mismatch:\n got  %+v\n want %+v", i, got, expected[i])
		}
	}
}

func TestOptimizeDegenerateDuplicateAndDedup(t *testing.T) {
	negZero := float32(math.Copysign(0, -1))
	m := render3d.Mesh{
		Positions: []math3d.Vec3{
			{X: 0, Y: 0, Z: 0},
			{X: 1, Y: 0, Z: 0},
			{X: 0, Y: 1, Z: 0},
			{X: negZero, Y: 0, Z: 0}, // exact duplicate of 0 (including -0.0)
			{X: 1, Y: 0, Z: 0},       // same pos/normal as 1, different UV -> must NOT merge
			{X: 0, Y: 1, Z: 0},       // same pos/normal/UV as 2, different morph delta -> must NOT merge
		},
		Normals: []math3d.Vec3{
			{Z: 1}, {Z: 1}, {Z: 1}, {Z: 1}, {Z: 1}, {Z: 1},
		},
		UVs: []math3d.Vec2{
			{X: 0, Y: 0}, {X: 1, Y: 0}, {X: 0, Y: 1},
			{X: 0, Y: 0},
			{X: 0.5, Y: 0}, // differs from vertex 1
			{X: 0, Y: 1},
		},
		Indices: []uint32{
			0, 1, 2, // valid
			1, 2, 3, // becomes (1, 2, 0) after dedup -> cyclic duplicate of (0, 1, 2)!
			0, 2, 1, // opposite-winding backface -> must be preserved
			0, 3, 1, // becomes (0, 0, 1) after dedup -> degenerate!
			2, 2, 1, // already degenerate
			3, 4, 5, // valid with distinct UV (4) and morph delta (5)
		},
	}
	att := &VertexFetchAttachments{
		MorphTargets: []scenemodel.MorphTarget{
			{
				Name:      "lift",
				Positions: []math3d.Vec3{{}, {}, {Y: 0.1}, {}, {}, {Y: 0.5}},
			},
		},
	}

	rep := OptimizeMesh(&m, att, OptimizeOptions{CacheSize: 16, Dedup: true})
	if rep.RemovedDegenerates != 2 {
		t.Fatalf("removedDegenerates = %d, want 2", rep.RemovedDegenerates)
	}
	if rep.RemovedDuplicates != 1 {
		t.Fatalf("removedDuplicates = %d, want 1", rep.RemovedDuplicates)
	}
	if rep.Triangles != 3 {
		t.Fatalf("triangles = %d, want 3 (front, back, distinct-attr)", rep.Triangles)
	}
	if rep.Vertices != 5 {
		t.Fatalf("vertices = %d, want 5 (vertex 3 merged with 0, vertices 4 and 5 kept)", rep.Vertices)
	}
	if len(att.MorphTargets[0].Positions) != 5 {
		t.Fatalf("morph target positions len = %d, want 5", len(att.MorphTargets[0].Positions))
	}
}

func TestOptimizeBuiltPreservesMorphsAndLODs(t *testing.T) {
	grid := makeGridMesh(16, 16, true)
	lodGrid := makeGridMesh(8, 8, true)

	morphPos := make([]math3d.Vec3, len(grid.Positions))
	for i := range morphPos {
		morphPos[i] = math3d.Vec3{Y: float32(i) * 0.001}
	}

	root := scene3d.NewNode("main")
	n := scene3d.NewNode("panel")
	_ = root.AddChild(n)
	d := &scenemodel.Drawable{
		Node:   n,
		Object: "panel",
		Parts: []scenemodel.Part{{
			Mesh:       grid,
			MeshID:     1,
			Material:   scenemodel.Material{BaseColor: math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1}, Roughness: 0.5},
			MaterialID: 1,
			LODs: []scenemodel.PartLOD{{
				Mesh:           lodGrid,
				MeshID:         2,
				MinScreenRatio: 0.2,
				Triangles:      uint32(len(lodGrid.Indices) / 3),
				Vertices:       uint32(len(lodGrid.Positions)),
			}},
		}},
	}
	if err := d.SetMorphTargets(0, []scenemodel.MorphTarget{{Name: "ripple", Positions: morphPos}}); err != nil {
		t.Fatalf("SetMorphTargets: %v", err)
	}

	b := &scenemodel.Built{
		Layers:    map[string]*scene3d.Node{"main": root},
		Objects:   map[string]*scene3d.Node{"panel": n},
		Drawables: []*scenemodel.Drawable{d},
		Meshes:    2,
		Materials: 1,
	}

	rep := OptimizeBuilt(b, OptimizeOptions{CacheSize: 16})
	if rep.Parts != 1 {
		t.Fatalf("parts = %d, want 1", rep.Parts)
	}
	if rep.After.ACMR >= rep.Before.ACMR {
		t.Fatalf("expected ACMR improvement: before=%.4f after=%.4f", rep.Before.ACMR, rep.After.ACMR)
	}
	if rep.ACMR != rep.After.ACMR || rep.ATVR != rep.After.ATVR {
		t.Fatalf("top-level metrics mismatch: %+v", rep)
	}
	gotMorphs := d.MorphTargets(0)
	if len(gotMorphs) != 1 || len(gotMorphs[0].Positions) != len(d.Parts[0].Mesh.Positions) {
		t.Fatalf("morph targets not preserved/reordered: %+v", gotMorphs)
	}
	// Verify every vertex's morph delta still corresponds to its original grid vertex.
	w := 17
	for vi, p := range d.Parts[0].Mesh.Positions {
		origIdx := int(p.Z)*w + int(p.X)
		wantY := float32(origIdx) * 0.001
		if math.Abs(float64(gotMorphs[0].Positions[vi].Y-wantY)) > 1e-6 {
			t.Fatalf("vertex %d (orig %d) morph delta = %v, want %v", vi, origIdx, gotMorphs[0].Positions[vi].Y, wantY)
		}
	}
	// Verify LOD was also optimized.
	lodAfter := MeasureVertexCache(d.Parts[0].LODs[0].Mesh, 16)
	if lodAfter.ACMR >= 0.9 {
		t.Fatalf("expected LOD ACMR < 0.9, got %.4f", lodAfter.ACMR)
	}
}
