package scene

import (
	"context"
	"math"
	"reflect"
	"slices"
	"testing"

	"github.com/nsgo-dev/game/pkg/gltf"
	"github.com/nsgo-dev/game/pkg/math3d"
	"github.com/nsgo-dev/game/pkg/render3d"
	"github.com/nsgo-dev/game/pkg/scene3d"
	"github.com/nsgo-dev/game/pkg/scenemodel"
)

func makeTestUVSphereMesh(rings, segs int, radius float32) render3d.Mesh {
	var pos []math3d.Vec3
	var nrm []math3d.Vec3
	var uvs []math3d.Vec2
	for r := 0; r <= rings; r++ {
		v := float64(r) / float64(rings)
		phi := v * math.Pi
		sinPhi, cosPhi := math.Sin(phi), math.Cos(phi)
		for s := 0; s <= segs; s++ {
			u := float64(s) / float64(segs)
			theta := u * 2 * math.Pi
			nx := float32(sinPhi * math.Cos(theta))
			ny := float32(cosPhi)
			nz := float32(sinPhi * math.Sin(theta))
			pos = append(pos, math3d.Vec3{X: nx * radius, Y: ny * radius, Z: nz * radius})
			nrm = append(nrm, math3d.Vec3{X: nx, Y: ny, Z: nz})
			uvs = append(uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
		}
	}
	stride := segs + 1
	var idx []uint32
	for r := 0; r < rings; r++ {
		for s := 0; s < segs; s++ {
			a := uint32(r*stride + s)
			b := uint32((r+1)*stride + s)
			c := uint32((r+1)*stride + s + 1)
			d := uint32(r*stride + s + 1)
			if r > 0 {
				idx = append(idx, a, b, d)
			}
			if r < rings-1 {
				idx = append(idx, b, c, d)
			}
		}
	}
	return render3d.Mesh{
		Positions: pos,
		Normals:   nrm,
		UVs:       uvs,
		Indices:   idx,
	}
}

func makeLODGenBuiltMesh(name string, mesh render3d.Mesh) *scenemodel.Built {
	root := scene3d.NewNode("root")
	node := scene3d.NewNode(name)
	_ = root.AddChild(node)
	d := &scenemodel.Drawable{
		Object: name,
		Node:   node,
		Parts: []scenemodel.Part{
			{
				MeshID:     1,
				MaterialID: 1,
				Mesh:       mesh,
			},
		},
	}
	return &scenemodel.Built{
		Layers:    map[string]*scene3d.Node{"main": root},
		Drawables: []*scenemodel.Drawable{d},
		Objects:   map[string]*scene3d.Node{name: node},
	}
}

func TestLODGenPresetsAndRatios(t *testing.T) {
	cases := []struct {
		preset string
		want   []float64
	}{
		{LODPresetHero, []float64{1.0, 0.5, 0.25, 0.1}},
		{LODPresetProp, []float64{1.0, 0.45, 0.18, 0.08}},
		{LODPresetFoliage, []float64{1.0, 0.5, 0.2}},
		{LODPresetMobile, []float64{1.0, 0.4, 0.15}},
	}
	for _, tc := range cases {
		got, err := LODGenPresetRatios(tc.preset)
		if err != nil {
			t.Fatalf("preset %q error: %v", tc.preset, err)
		}
		if !slices.Equal(got, tc.want) {
			t.Fatalf("preset %q = %v, want %v", tc.preset, got, tc.want)
		}
	}
	if _, err := LODGenPresetRatios("unknown"); err == nil {
		t.Fatal("expected error for unknown preset")
	}
	if _, _, err := ResolveLODGenRatios("", []float64{1.0, 0.5, 0.5}); err == nil {
		t.Fatal("expected error for non-decreasing ratios")
	}
	if _, _, err := ResolveLODGenRatios("", []float64{1.2, 0.5}); err == nil {
		t.Fatal("expected error for ratio > 1")
	}
	if _, _, err := ResolveLODGenRatios("", []float64{0.5, 0}); err == nil {
		t.Fatal("expected error for ratio <= 0")
	}
}

func TestLODGenSphereErrorScreenSizeAndDeterminism(t *testing.T) {
	mesh := makeTestUVSphereMesh(20, 32, 1.0)
	origTris := len(mesh.Indices) / 3
	origVerts := len(mesh.Positions)
	b := makeLODGenBuiltMesh("sphere", mesh)

	chain1, err := BuildLODChain(context.Background(), b, LODGenOptions{Preset: LODPresetProp})
	if err != nil {
		t.Fatalf("BuildLODChain: %v", err)
	}
	if chain1.Preset != LODPresetProp {
		t.Fatalf("preset = %q, want %q", chain1.Preset, LODPresetProp)
	}
	if len(chain1.Reports) != 4 || len(chain1.Levels) != 4 {
		t.Fatalf("got %d reports / %d levels, want 4", len(chain1.Reports), len(chain1.Levels))
	}
	if math.Abs(chain1.BoundingSphereRadius-1.0) > 1e-3 {
		t.Fatalf("boundingSphereRadius = %f, want ~1.0", chain1.BoundingSphereRadius)
	}

	// Verify source Built was restored untouched.
	if got := len(b.Drawables[0].Parts[0].Mesh.Indices) / 3; got != origTris {
		t.Fatalf("source triangles mutated: got %d, want %d", got, origTris)
	}
	if got := len(b.Drawables[0].Parts[0].Mesh.Positions); got != origVerts {
		t.Fatalf("source vertices mutated: got %d, want %d", got, origVerts)
	}

	// Verify LOD0 baseline, decreasing triangles, positive error on coarser levels,
	// GPU vertex cache quality (ACMR), and strictly monotonically decreasing screenSize.
	r0 := chain1.Reports[0]
	if r0.Level != 0 || r0.Ratio != 1.0 || r0.MaxError != 0 || r0.MeanError != 0 || r0.ScreenSize != 1.0 {
		t.Fatalf("unexpected LOD0 report: %+v", r0)
	}
	for i := 1; i < len(chain1.Reports); i++ {
		prev := chain1.Reports[i-1]
		cur := chain1.Reports[i]
		if cur.Level != i {
			t.Fatalf("level[%d].Level = %d", i, cur.Level)
		}
		if cur.Triangles >= prev.Triangles {
			t.Fatalf("LOD%d triangles (%d) did not decrease below LOD%d (%d)", i, cur.Triangles, i-1, prev.Triangles)
		}
		if cur.MaxError <= 0 || cur.MeanError <= 0 {
			t.Fatalf("LOD%d expected positive surface deviation on curved sphere, got max=%g mean=%g", i, cur.MaxError, cur.MeanError)
		}
		if cur.MaxError < cur.MeanError {
			t.Fatalf("LOD%d maxError (%g) < meanError (%g)", i, cur.MaxError, cur.MeanError)
		}
		if cur.ScreenSize <= 0 || cur.ScreenSize >= prev.ScreenSize {
			t.Fatalf("LOD%d screenSize (%g) not strictly decreasing below LOD%d (%g)", i, cur.ScreenSize, i-1, prev.ScreenSize)
		}
		if cur.ACMR <= 0 || cur.ACMR > 1.3 {
			t.Fatalf("LOD%d ACMR = %g, expected GPU-optimized cache reuse", i, cur.ACMR)
		}
	}

	// Verify 100% determinism across repeated calls.
	chain2, err := BuildLODChain(context.Background(), b, LODGenOptions{Preset: LODPresetProp})
	if err != nil {
		t.Fatalf("BuildLODChain second run: %v", err)
	}
	if !reflect.DeepEqual(chain1.Reports, chain2.Reports) {
		t.Fatalf("non-deterministic reports:\nrun1=%+v\nrun2=%+v", chain1.Reports, chain2.Reports)
	}
}

func TestLODGenFlatMeshMonotonicScreenSize(t *testing.T) {
	// A flat subdivided quad has zero geometric error on simplification; screenSize must still strictly decrease.
	cols, rows := 16, 16
	w, h := cols+1, rows+1
	pos := make([]math3d.Vec3, 0, w*h)
	nrm := make([]math3d.Vec3, 0, w*h)
	uvs := make([]math3d.Vec2, 0, w*h)
	for r := range h {
		for c := range w {
			pos = append(pos, math3d.Vec3{X: float32(c) / float32(cols), Y: 0, Z: float32(r) / float32(rows)})
			nrm = append(nrm, math3d.Vec3{Y: 1})
			uvs = append(uvs, math3d.Vec2{X: float32(c) / float32(cols), Y: float32(r) / float32(rows)})
		}
	}
	var idx []uint32
	for r := range rows {
		for c := range cols {
			v00 := uint32(r*w + c)
			v10 := uint32(r*w + c + 1)
			v01 := uint32((r+1)*w + c)
			v11 := uint32((r+1)*w + c + 1)
			idx = append(idx, v00, v01, v10, v10, v01, v11)
		}
	}
	b := makeLODGenBuiltMesh("plane", render3d.Mesh{Positions: pos, Normals: nrm, UVs: uvs, Indices: idx})

	chain, err := BuildLODChain(context.Background(), b, LODGenOptions{Preset: LODPresetHero})
	if err != nil {
		t.Fatalf("BuildLODChain flat: %v", err)
	}
	for i := 1; i < len(chain.Reports); i++ {
		if chain.Reports[i].ScreenSize <= 0 || chain.Reports[i].ScreenSize >= chain.Reports[i-1].ScreenSize {
			t.Fatalf("flat mesh LOD%d screenSize (%g) not strictly < LOD%d (%g)",
				i, chain.Reports[i].ScreenSize, i-1, chain.Reports[i-1].ScreenSize)
		}
	}
}

func TestLODGenPreservesVertexColorsAndMorphs(t *testing.T) {
	mesh := makeTestUVSphereMesh(12, 16, 1.0)
	n := len(mesh.Positions)
	colors := make([]math3d.Vec4, n)
	morphDelta := make([]math3d.Vec3, n)
	for i := range n {
		colors[i] = math3d.Vec4{X: 0.8, Y: 0.3, Z: 0.2, W: 1.0}
		morphDelta[i] = math3d.Vec3{X: 0, Y: 0.05, Z: 0}
	}
	b := makeLODGenBuiltMesh("char", mesh)
	b.Drawables[0].Parts[0].VertexColors = colors
	if err := b.Drawables[0].SetMorphTargets(0, []scenemodel.MorphTarget{{Name: "puff", Positions: morphDelta}}); err != nil {
		t.Fatalf("SetMorphTargets: %v", err)
	}

	chain, err := BuildLODChain(context.Background(), b, LODGenOptions{Ratios: []float64{1.0, 0.5, 0.25}})
	if err != nil {
		t.Fatalf("BuildLODChain with attrs: %v", err)
	}
	for i, lv := range chain.Levels {
		parts := lv.Parts[b.Drawables[0]]
		if len(parts) != 1 {
			t.Fatalf("LOD%d expected 1 part, got %d", i, len(parts))
		}
		p := parts[0]
		if len(p.VertexColors) != len(p.Mesh.Positions) {
			t.Fatalf("LOD%d vertex colors length %d != positions %d", i, len(p.VertexColors), len(p.Mesh.Positions))
		}
		if len(p.Mesh.UVs) != len(p.Mesh.Positions) {
			t.Fatalf("LOD%d UVs length %d != positions %d", i, len(p.Mesh.UVs), len(p.Mesh.Positions))
		}
		RestoreLODParts(lv.Parts)
		if mt := b.Drawables[0].MorphTargets(0); len(mt) != 1 || len(mt[0].Positions) != len(p.Mesh.Positions) {
			t.Fatalf("LOD%d morph targets not preserved: %+v", i, mt)
		}
	}
}

func TestLODGenExportCombinedGLB(t *testing.T) {
	mesh := makeTestUVSphereMesh(14, 20, 1.0)
	b := makeLODGenBuiltMesh("prop", mesh)

	chain, err := BuildLODChain(context.Background(), b, LODGenOptions{Preset: LODPresetFoliage})
	if err != nil {
		t.Fatalf("BuildLODChain: %v", err)
	}
	glb, sib, err := ExportCombinedLODGLB(b, chain, nil)
	if err != nil {
		t.Fatalf("ExportCombinedLODGLB: %v", err)
	}
	if len(sib.Skipped) != 0 {
		t.Fatalf("unexpected skipped siblings: %+v", sib.Skipped)
	}
	if b.Drawables[0].Node.Name != "prop" {
		t.Fatalf("source node name not restored: got %q, want %q", b.Drawables[0].Node.Name, "prop")
	}

	doc, err := gltf.Load(glb, nil)
	if err != nil {
		t.Fatalf("gltf.Load: %v", err)
	}
	names := map[string]bool{}
	for _, n := range doc.Nodes {
		names[n.Name] = true
	}
	for _, want := range []string{"prop_LOD0", "prop_LOD1", "prop_LOD2"} {
		if !names[want] {
			t.Fatalf("combined GLB missing node %q; got nodes: %v", want, names)
		}
	}
}
