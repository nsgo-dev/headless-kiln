package authormeshtelevision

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

func msbmTestCube(center math3d.Vec3, half float32) render3d.Mesh {
	type face struct {
		n math3d.Vec3
		p [4]math3d.Vec3
	}
	h := half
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
		for i := range 4 {
			m.Positions = append(m.Positions, math3d.Vec3{
				X: f.p[i].X + center.X,
				Y: f.p[i].Y + center.Y,
				Z: f.p[i].Z + center.Z,
			})
			m.Normals = append(m.Normals, f.n)
			m.UVs = append(m.UVs, math3d.Vec2{X: float32(i & 1), Y: float32((i >> 1) & 1)})
		}
		m.Indices = append(m.Indices, base, base+1, base+2, base, base+2, base+3)
	}
	return m
}

func msbmTestQuad(center math3d.Vec3, half float32) render3d.Mesh {
	h := half
	return render3d.Mesh{
		Positions: []math3d.Vec3{
			{X: center.X - h, Y: center.Y, Z: center.Z - h},
			{X: center.X + h, Y: center.Y, Z: center.Z - h},
			{X: center.X + h, Y: center.Y, Z: center.Z + h},
			{X: center.X - h, Y: center.Y, Z: center.Z + h},
		},
		Normals: []math3d.Vec3{{Y: 1}, {Y: 1}, {Y: 1}, {Y: 1}},
		UVs:     []math3d.Vec2{{X: 0, Y: 0}, {X: 1, Y: 0}, {X: 1, Y: 1}, {X: 0, Y: 1}},
		Indices: []uint32{0, 1, 2, 0, 2, 3},
	}
}

func msbmTestBuildScene(parts []scenemodel.Part) *scenemodel.Built {
	root := scene3d.NewNode("main")
	node := scene3d.NewNode("asset")
	_ = root.AddChild(node)
	aabb := math3d.AABBEmpty()
	for i := range parts {
		if parts[i].MeshID == 0 {
			parts[i].MeshID = uint32(i + 1)
		}
		if parts[i].MaterialID == 0 {
			parts[i].MaterialID = uint32(i + 1)
		}
		for _, pos := range parts[i].Mesh.Positions {
			aabb = aabb.ExpandPoint(pos)
		}
	}
	node.SetLocalBounds(aabb)
	return &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"asset": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "asset",
			Parts:  parts,
		}},
		Meshes:    len(parts),
		Materials: len(parts),
	}
}

func msbmTestWriteGLB(t *testing.T, dir, name string, parts []scenemodel.Part) string {
	t.Helper()
	built := msbmTestBuildScene(parts)
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		t.Fatalf("ExportGLB(%s): %v", name, err)
	}
	outPath := filepath.Join(dir, name)
	if err := os.WriteFile(outPath, glbBytes, 0o644); err != nil {
		t.Fatalf("WriteFile(%s): %v", outPath, err)
	}
	return outPath
}

func msbmTestThreeSubmeshParts() []scenemodel.Part {
	return []scenemodel.Part{
		{
			Mesh: msbmTestCube(math3d.Vec3{X: 0, Y: 0.5, Z: 0}, 0.5),
			Material: scenemodel.Material{
				Name:      "Body",
				BaseColor: math3d.Vec4{X: 0.7, Y: 0.7, Z: 0.75, W: 1},
				Roughness: 0.6,
				AlphaMode: render3d.AlphaOpaque,
			},
		},
		{
			Mesh: msbmTestCube(math3d.Vec3{X: 2, Y: 0.5, Z: 0}, 0.4),
			Material: scenemodel.Material{
				Name:      "Glass",
				BaseColor: math3d.Vec4{X: 0.8, Y: 0.9, Z: 1.0, W: 0.4},
				Roughness: 0.1,
				AlphaMode: render3d.AlphaBlend,
			},
		},
		{
			Mesh: msbmTestCube(math3d.Vec3{X: -2, Y: 0.5, Z: 0}, 0.5),
			Material: scenemodel.Material{
				Name:      "Helper_Box",
				BaseColor: math3d.Vec4{X: 0.2, Y: 0.9, Z: 0.2, W: 1},
				Roughness: 0.8,
				AlphaMode: render3d.AlphaOpaque,
			},
		},
	}
}

func msbmAssertValidGLB(t *testing.T, path string) *gltf.Document {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	doc, err := gltf.Load(raw, nil)
	if err != nil {
		t.Fatalf("gltf.Load(%s): %v", path, err)
	}
	return doc
}

func TestMeshSubmeshInspectAndFilter(t *testing.T) {
	dir := t.TempDir()
	inPath := msbmTestWriteGLB(t, dir, "prop.glb", msbmTestThreeSubmeshParts())

	t.Run("inspect-only lists all submeshes without writing", func(t *testing.T) {
		rep, err := FilterMeshSubmeshesGLB(inPath, "", DefaultMeshSubmeshOptions())
		if err != nil {
			t.Fatalf("FilterMeshSubmeshesGLB inspect: %v", err)
		}
		if rep.InputSubmeshes != 3 || rep.OutputSubmeshes != 3 || rep.DroppedSubmeshes != 0 {
			t.Fatalf("unexpected counts: %+v", rep)
		}
		if rep.InputTriangles != 36 || rep.OutputTriangles != 36 {
			t.Fatalf("unexpected tris: in=%d out=%d", rep.InputTriangles, rep.OutputTriangles)
		}
		if rep.Output != "" {
			t.Fatalf("expected empty Output in inspect-only mode, got %q", rep.Output)
		}
		wantNames := []string{"Body", "Glass", "Helper_Box"}
		wantAlphas := []string{"OPAQUE", "BLEND", "OPAQUE"}
		for i, e := range rep.Submeshes {
			if e.Index != i || e.Material != wantNames[i] || e.AlphaMode != wantAlphas[i] || !e.Kept {
				t.Fatalf("submesh[%d] = %+v, want name=%s alpha=%s kept=true", i, e, wantNames[i], wantAlphas[i])
			}
			if e.Triangles != 12 || e.Vertices != 24 {
				t.Fatalf("submesh[%d] tris=%d verts=%d, want 12/24", i, e.Triangles, e.Vertices)
			}
		}
		if math.Abs(rep.Submeshes[0].BoundsMin[0]-(-0.5)) > 1e-4 || math.Abs(rep.Submeshes[0].BoundsMax[0]-0.5) > 1e-4 {
			t.Fatalf("unexpected bounds for Body: min=%v max=%v", rep.Submeshes[0].BoundsMin, rep.Submeshes[0].BoundsMax)
		}
	})

	t.Run("drop glob removes Helper_Box", func(t *testing.T) {
		outPath := filepath.Join(dir, "drop_helper.glb")
		opts := DefaultMeshSubmeshOptions()
		opts.Drop = []string{"Helper_*"}
		rep, err := FilterMeshSubmeshesGLB(inPath, outPath, opts)
		if err != nil {
			t.Fatalf("FilterMeshSubmeshesGLB drop: %v", err)
		}
		if rep.InputSubmeshes != 3 || rep.OutputSubmeshes != 2 || rep.DroppedSubmeshes != 1 {
			t.Fatalf("unexpected counts: %+v", rep)
		}
		if rep.OutputTriangles != 24 {
			t.Fatalf("OutputTriangles = %d, want 24", rep.OutputTriangles)
		}
		if !rep.Submeshes[0].Kept || !rep.Submeshes[1].Kept || rep.Submeshes[2].Kept {
			t.Fatalf("unexpected kept flags: %+v", rep.Submeshes)
		}
		doc := msbmAssertValidGLB(t, outPath)
		if len(doc.Meshes) != 1 || len(doc.Meshes[0].Primitives) != 2 {
			t.Fatalf("expected 1 mesh with 2 primitives, got %d meshes", len(doc.Meshes))
		}
		// Round-trip inspect confirms only Body and Glass remain.
		rt, err := FilterMeshSubmeshesGLB(outPath, "", DefaultMeshSubmeshOptions())
		if err != nil {
			t.Fatalf("round-trip inspect: %v", err)
		}
		if rt.InputSubmeshes != 2 || rt.Submeshes[0].Material != "Body" || rt.Submeshes[1].Material != "Glass" {
			t.Fatalf("unexpected round-trip submeshes: %+v", rt.Submeshes)
		}
	})

	t.Run("keep material retains only Body", func(t *testing.T) {
		outPath := filepath.Join(dir, "keep_body.glb")
		opts := DefaultMeshSubmeshOptions()
		opts.Keep = []string{"Body"}
		rep, err := FilterMeshSubmeshesGLB(inPath, outPath, opts)
		if err != nil {
			t.Fatalf("FilterMeshSubmeshesGLB keep: %v", err)
		}
		if rep.OutputSubmeshes != 1 || rep.DroppedSubmeshes != 2 || rep.OutputTriangles != 12 {
			t.Fatalf("unexpected report: %+v", rep)
		}
		rt, err := FilterMeshSubmeshesGLB(outPath, "", DefaultMeshSubmeshOptions())
		if err != nil {
			t.Fatalf("round-trip inspect: %v", err)
		}
		if rt.InputSubmeshes != 1 || rt.Submeshes[0].Material != "Body" {
			t.Fatalf("unexpected round-trip: %+v", rt.Submeshes)
		}
	})

	t.Run("keep by index", func(t *testing.T) {
		outPath := filepath.Join(dir, "keep_idx.glb")
		opts := DefaultMeshSubmeshOptions()
		opts.Keep = []string{"0,2"}
		rep, err := FilterMeshSubmeshesGLB(inPath, outPath, opts)
		if err != nil {
			t.Fatalf("FilterMeshSubmeshesGLB keep index: %v", err)
		}
		if rep.OutputSubmeshes != 2 {
			t.Fatalf("OutputSubmeshes = %d, want 2", rep.OutputSubmeshes)
		}
	})
}

func TestMeshSubmeshSortModes(t *testing.T) {
	dir := t.TempDir()
	inPath := msbmTestWriteGLB(t, dir, "sort_in.glb", msbmTestThreeSubmeshParts())

	t.Run("draw-order places opaque before blend", func(t *testing.T) {
		outPath := filepath.Join(dir, "draw_order.glb")
		opts := DefaultMeshSubmeshOptions()
		opts.Sort = "draw-order"
		rep, err := FilterMeshSubmeshesGLB(inPath, outPath, opts)
		if err != nil {
			t.Fatalf("FilterMeshSubmeshesGLB draw-order: %v", err)
		}
		if rep.Sort != "draw-order" || len(rep.Submeshes) != 3 {
			t.Fatalf("unexpected report: %+v", rep)
		}
		if rep.Submeshes[0].AlphaMode != "OPAQUE" || rep.Submeshes[1].AlphaMode != "OPAQUE" || rep.Submeshes[2].AlphaMode != "BLEND" {
			t.Fatalf("expected OPAQUE, OPAQUE, BLEND; got %s, %s, %s",
				rep.Submeshes[0].AlphaMode, rep.Submeshes[1].AlphaMode, rep.Submeshes[2].AlphaMode)
		}
		// Verify round-trip primitive order in exported GLB matches draw-order.
		rt, err := FilterMeshSubmeshesGLB(outPath, "", DefaultMeshSubmeshOptions())
		if err != nil {
			t.Fatalf("round-trip inspect: %v", err)
		}
		if rt.Submeshes[0].Material != "Body" || rt.Submeshes[1].Material != "Helper_Box" || rt.Submeshes[2].Material != "Glass" {
			t.Fatalf("round-trip order = [%s, %s, %s], want [Body, Helper_Box, Glass]",
				rt.Submeshes[0].Material, rt.Submeshes[1].Material, rt.Submeshes[2].Material)
		}
	})

	t.Run("draw-order opaque mask blend and tris-desc tie break", func(t *testing.T) {
		parts := []scenemodel.Part{
			{
				Mesh:     msbmTestQuad(math3d.Vec3{X: 0}, 1), // 2 tris, BLEND
				Material: scenemodel.Material{Name: "Z_Glass", AlphaMode: render3d.AlphaBlend},
			},
			{
				Mesh:     msbmTestQuad(math3d.Vec3{X: 2}, 1), // 2 tris, OPAQUE
				Material: scenemodel.Material{Name: "SmallOpaque", AlphaMode: render3d.AlphaOpaque},
			},
			{
				Mesh:     msbmTestQuad(math3d.Vec3{X: 4}, 1), // 2 tris, MASK
				Material: scenemodel.Material{Name: "Foliage", AlphaMode: render3d.AlphaMask, AlphaCutoff: 0.5},
			},
			{
				Mesh:     msbmTestCube(math3d.Vec3{X: 6}, 0.5), // 12 tris, OPAQUE
				Material: scenemodel.Material{Name: "BigOpaque", AlphaMode: render3d.AlphaOpaque},
			},
		}
		built := msbmTestBuildScene(parts)
		opts := DefaultMeshSubmeshOptions()
		opts.Sort = "draw-order"
		_, rep, err := FilterMeshSubmeshesBuilt(built, opts)
		if err != nil {
			t.Fatalf("FilterMeshSubmeshesBuilt: %v", err)
		}
		got := []string{rep.Submeshes[0].Material, rep.Submeshes[1].Material, rep.Submeshes[2].Material, rep.Submeshes[3].Material}
		want := []string{"BigOpaque", "SmallOpaque", "Foliage", "Z_Glass"}
		for i := range want {
			if got[i] != want[i] {
				t.Fatalf("draw-order got %v, want %v", got, want)
			}
		}
	})

	t.Run("material sort alphabetical", func(t *testing.T) {
		opts := DefaultMeshSubmeshOptions()
		opts.Sort = "material"
		rep, err := FilterMeshSubmeshesGLB(inPath, "", opts)
		if err != nil {
			t.Fatalf("material sort: %v", err)
		}
		got := []string{rep.Submeshes[0].Material, rep.Submeshes[1].Material, rep.Submeshes[2].Material}
		want := []string{"Body", "Glass", "Helper_Box"}
		for i := range want {
			if got[i] != want[i] {
				t.Fatalf("material sort got %v, want %v", got, want)
			}
		}
	})
}

func TestMeshSubmeshMinTrisAndDeterminism(t *testing.T) {
	dir := t.TempDir()
	parts := []scenemodel.Part{
		{
			Mesh:     msbmTestCube(math3d.Vec3{X: 0}, 0.5), // 12 tris
			Material: scenemodel.Material{Name: "Body", AlphaMode: render3d.AlphaOpaque},
		},
		{
			Mesh:     msbmTestQuad(math3d.Vec3{X: 2}, 0.5), // 2 tris
			Material: scenemodel.Material{Name: "TinyDecal", AlphaMode: render3d.AlphaOpaque},
		},
		{
			Mesh:     msbmTestCube(math3d.Vec3{X: -2}, 0.5), // 12 tris
			Material: scenemodel.Material{Name: "Trim", AlphaMode: render3d.AlphaOpaque},
		},
	}
	inPath := msbmTestWriteGLB(t, dir, "mintris.glb", parts)

	out1 := filepath.Join(dir, "out1.glb")
	out2 := filepath.Join(dir, "out2.glb")
	opts := DefaultMeshSubmeshOptions()
	opts.MinTris = 5
	opts.Sort = "tris-desc"

	rep1, err := FilterMeshSubmeshesGLB(inPath, out1, opts)
	if err != nil {
		t.Fatalf("run 1: %v", err)
	}
	rep2, err := FilterMeshSubmeshesGLB(inPath, out2, opts)
	if err != nil {
		t.Fatalf("run 2: %v", err)
	}
	if rep1.InputSubmeshes != 3 || rep1.OutputSubmeshes != 2 || rep1.DroppedSubmeshes != 1 {
		t.Fatalf("unexpected report: %+v", rep1)
	}
	if rep1.OutputTriangles != 24 {
		t.Fatalf("OutputTriangles = %d, want 24", rep1.OutputTriangles)
	}
	if rep1.OutputSubmeshes != rep2.OutputSubmeshes || rep1.OutputTriangles != rep2.OutputTriangles {
		t.Fatalf("non-deterministic reports: %+v vs %+v", rep1, rep2)
	}

	b1, err := os.ReadFile(out1)
	if err != nil {
		t.Fatalf("read out1: %v", err)
	}
	b2, err := os.ReadFile(out2)
	if err != nil {
		t.Fatalf("read out2: %v", err)
	}
	if !bytes.Equal(b1, b2) {
		t.Fatalf("output GLB not deterministic (%d vs %d bytes)", len(b1), len(b2))
	}
}

func TestMeshSubmeshErrors(t *testing.T) {
	dir := t.TempDir()
	inPath := msbmTestWriteGLB(t, dir, "err.glb", msbmTestThreeSubmeshParts())

	t.Run("keep and drop mutually exclusive", func(t *testing.T) {
		opts := DefaultMeshSubmeshOptions()
		opts.Keep = []string{"Body"}
		opts.Drop = []string{"Glass"}
		if _, err := FilterMeshSubmeshesGLB(inPath, "", opts); err == nil {
			t.Fatal("expected error when both Keep and Drop are set")
		}
	})

	t.Run("unknown sort mode", func(t *testing.T) {
		opts := DefaultMeshSubmeshOptions()
		opts.Sort = "random"
		if _, err := FilterMeshSubmeshesGLB(inPath, "", opts); err == nil {
			t.Fatal("expected error for unknown sort mode")
		}
	})

	t.Run("negative min-tris", func(t *testing.T) {
		opts := DefaultMeshSubmeshOptions()
		opts.MinTris = -1
		if _, err := FilterMeshSubmeshesGLB(inPath, "", opts); err == nil {
			t.Fatal("expected error for negative min-tris")
		}
	})

	t.Run("0 submeshes remaining rejected on write", func(t *testing.T) {
		outPath := filepath.Join(dir, "empty.glb")
		opts := DefaultMeshSubmeshOptions()
		opts.Keep = []string{"DoesNotExist"}
		if _, err := FilterMeshSubmeshesGLB(inPath, outPath, opts); err == nil {
			t.Fatal("expected error when 0 submeshes remain")
		}
		if _, err := os.Stat(outPath); !os.IsNotExist(err) {
			t.Fatalf("expected no output file written, stat err=%v", err)
		}
	})

	t.Run("0 submeshes remaining rejected in FilterMeshSubmeshesBuilt", func(t *testing.T) {
		built := msbmTestBuildScene(msbmTestThreeSubmeshParts())
		opts := DefaultMeshSubmeshOptions()
		opts.MinTris = 100
		if _, _, err := FilterMeshSubmeshesBuilt(built, opts); err == nil {
			t.Fatal("expected error when 0 submeshes remain in FilterMeshSubmeshesBuilt")
		}
	})

	t.Run("nil built scene", func(t *testing.T) {
		if _, _, err := FilterMeshSubmeshesBuilt(nil, DefaultMeshSubmeshOptions()); err == nil {
			t.Fatal("expected error for nil built scene")
		}
	})
}
