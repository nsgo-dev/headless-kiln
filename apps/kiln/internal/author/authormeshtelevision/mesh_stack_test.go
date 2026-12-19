package authormeshtelevision

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"testing"

	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenedistillery"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/marina/scenemarina"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenevertex"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

func mstkTestWriteBoxGLB(t *testing.T, dir, filename string, w, h, d float32, offset math3d.Vec3, baseColor math3d.Vec4) string {
	t.Helper()
	hx, hy, hz := w*0.5, h*0.5, d*0.5
	type face struct {
		n     math3d.Vec3
		tan   math3d.Vec4
		verts [4]math3d.Vec3
	}
	faces := []face{
		{math3d.Vec3{Z: 1}, math3d.Vec4{X: 1, W: 1}, [4]math3d.Vec3{{X: -hx, Y: -hy, Z: hz}, {X: hx, Y: -hy, Z: hz}, {X: hx, Y: hy, Z: hz}, {X: -hx, Y: hy, Z: hz}}},
		{math3d.Vec3{Z: -1}, math3d.Vec4{X: -1, W: 1}, [4]math3d.Vec3{{X: hx, Y: -hy, Z: -hz}, {X: -hx, Y: -hy, Z: -hz}, {X: -hx, Y: hy, Z: -hz}, {X: hx, Y: hy, Z: -hz}}},
		{math3d.Vec3{X: 1}, math3d.Vec4{Z: -1, W: 1}, [4]math3d.Vec3{{X: hx, Y: -hy, Z: hz}, {X: hx, Y: -hy, Z: -hz}, {X: hx, Y: hy, Z: -hz}, {X: hx, Y: hy, Z: hz}}},
		{math3d.Vec3{X: -1}, math3d.Vec4{Z: 1, W: 1}, [4]math3d.Vec3{{X: -hx, Y: -hy, Z: -hz}, {X: -hx, Y: -hy, Z: hz}, {X: -hx, Y: hy, Z: hz}, {X: -hx, Y: hy, Z: -hz}}},
		{math3d.Vec3{Y: 1}, math3d.Vec4{X: 1, W: 1}, [4]math3d.Vec3{{X: -hx, Y: hy, Z: hz}, {X: hx, Y: hy, Z: hz}, {X: hx, Y: hy, Z: -hz}, {X: -hx, Y: hy, Z: -hz}}},
		{math3d.Vec3{Y: -1}, math3d.Vec4{X: 1, W: 1}, [4]math3d.Vec3{{X: -hx, Y: -hy, Z: -hz}, {X: hx, Y: -hy, Z: -hz}, {X: hx, Y: -hy, Z: hz}, {X: -hx, Y: -hy, Z: hz}}},
	}

	positions := make([]math3d.Vec3, 0, 24)
	normals := make([]math3d.Vec3, 0, 24)
	tangents := make([]math3d.Vec4, 0, 24)
	uvs := make([]math3d.Vec2, 0, 24)
	colors := make([]math3d.Vec4, 0, 24)
	indices := make([]uint32, 0, 36)
	quadUVs := [4]math3d.Vec2{{X: 0, Y: 0}, {X: 1, Y: 0}, {X: 1, Y: 1}, {X: 0, Y: 1}}

	for _, f := range faces {
		base := uint32(len(positions))
		for i := range 4 {
			v := f.verts[i]
			positions = append(positions, math3d.Vec3{X: v.X + offset.X, Y: v.Y + offset.Y, Z: v.Z + offset.Z})
			normals = append(normals, f.n)
			tangents = append(tangents, f.tan)
			uvs = append(uvs, quadUVs[i])
			colors = append(colors, baseColor)
		}
		indices = append(indices, base, base+1, base+2, base, base+2, base+3)
	}

	root := scene3d.NewNode("root")
	n := scene3d.NewNode("box")
	n.SetParent(root, false)

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"box": n},
		Drawables: []*scenemodel.Drawable{{
			Node:   n,
			Object: "box",
			Parts: []scenemodel.Part{{
				MeshID:     1,
				MaterialID: 1,
				Material: scenemodel.Material{
					Name:      filename,
					BaseColor: baseColor,
					Metallic:  0.1,
					Roughness: 0.7,
				},
				VertexColors: colors,
				Mesh: render3d.Mesh{
					Positions:    positions,
					Normals:      normals,
					Tangents:     tangents,
					UVs:          uvs,
					LinearColors: colors,
					Indices:      indices,
				},
			}},
		}},
		Meshes:    1,
		Materials: 1,
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		t.Fatalf("ExportGLB(%s): %v", filename, err)
	}
	path := filepath.Join(dir, filename)
	if err := os.WriteFile(path, glbBytes, 0o644); err != nil {
		t.Fatalf("WriteFile(%s): %v", path, err)
	}
	return path
}

func mstkAssertNear(t *testing.T, label string, got, want, tol float64) {
	t.Helper()
	if math.Abs(got-want) > tol {
		t.Fatalf("%s = %.6f, want %.6f (tol %.6f)", label, got, want, tol)
	}
}

func TestMeshStackParseAndList(t *testing.T) {
	layouts := ListStackLayouts()
	if len(layouts) != 5 {
		t.Fatalf("ListStackLayouts len = %d, want 5", len(layouts))
	}
	for _, l := range layouts {
		got, err := ParseStackLayout(string(l))
		if err != nil || got != l {
			t.Fatalf("ParseStackLayout(%q) = (%q, %v), want (%q, nil)", l, got, err, l)
		}
	}
	if def, err := ParseStackLayout(""); err != nil || def != StackLayoutStackY {
		t.Fatalf("ParseStackLayout(\"\") = (%q, %v), want (stack-y, nil)", def, err)
	}
	if _, err := ParseStackLayout("spiral"); err == nil {
		t.Fatalf("expected error for unknown layout")
	}

	aligns := ListStackAligns()
	if len(aligns) != 3 {
		t.Fatalf("ListStackAligns len = %d, want 3", len(aligns))
	}
	for _, a := range aligns {
		got, err := ParseStackAlign(string(a))
		if err != nil || got != a {
			t.Fatalf("ParseStackAlign(%q) = (%q, %v), want (%q, nil)", a, got, err, a)
		}
	}
	if _, err := ParseStackAlign("diagonal"); err == nil {
		t.Fatalf("expected error for unknown align")
	}
}

func TestMeshStackVerticalY(t *testing.T) {
	dir := t.TempDir()
	// Three boxes of different sizes, starting at arbitrary non-zero offsets.
	p1 := mstkTestWriteBoxGLB(t, dir, "pallet.glb", 2.0, 0.5, 1.5, math3d.Vec3{X: 3, Y: -2, Z: 1}, math3d.Vec4{X: 0.6, Y: 0.4, Z: 0.2, W: 1})
	p2 := mstkTestWriteBoxGLB(t, dir, "crate.glb", 1.2, 1.0, 1.0, math3d.Vec3{X: -4, Y: 5, Z: -2}, math3d.Vec4{X: 0.2, Y: 0.6, Z: 0.3, W: 1})
	p3 := mstkTestWriteBoxGLB(t, dir, "lantern.glb", 0.4, 0.75, 0.4, math3d.Vec3{X: 0, Y: 10, Z: 0}, math3d.Vec4{X: 0.9, Y: 0.8, Z: 0.2, W: 1})

	outPath := filepath.Join(dir, "stacked_y.glb")
	opts := DefaultStackOptions()
	opts.Layout = StackLayoutStackY
	opts.Gap = 0.25

	rep, err := StackGLBs([]string{p1, p2, p3}, outPath, opts)
	if err != nil {
		t.Fatalf("StackGLBs stack-y: %v", err)
	}
	if rep.Count != 3 {
		t.Fatalf("Count = %d, want 3", rep.Count)
	}
	if rep.TotalMaterials != 3 {
		t.Fatalf("TotalMaterials = %d, want 3", rep.TotalMaterials)
	}
	if rep.TotalVertices != 72 || rep.TotalTriangles != 36 {
		t.Fatalf("verts=%d tris=%d, want 72/36", rep.TotalVertices, rep.TotalTriangles)
	}

	wantMaxY := 0.5 + 1.0 + 0.75 + 2*0.25 // 2.75
	mstkAssertNear(t, "BoundsMin.Y", rep.BoundsMin[1], 0, 1e-4)
	mstkAssertNear(t, "BoundsMax.Y", rep.BoundsMax[1], wantMaxY, 1e-4)
	// CenterXZ: widest box is 2.0 on X and 1.5 on Z -> [-1, 1] x [-0.75, 0.75]
	mstkAssertNear(t, "BoundsMin.X", rep.BoundsMin[0], -1.0, 1e-4)
	mstkAssertNear(t, "BoundsMax.X", rep.BoundsMax[0], 1.0, 1e-4)
	mstkAssertNear(t, "BoundsMin.Z", rep.BoundsMin[2], -0.75, 1e-4)
	mstkAssertNear(t, "BoundsMax.Z", rep.BoundsMax[2], 0.75, 1e-4)

	// Verify align=min without CenterXZ keeps all items flush on X=0 and Z=0.
	outMin := filepath.Join(dir, "stacked_y_min.glb")
	optsMin := DefaultStackOptions()
	optsMin.Layout = StackLayoutStackY
	optsMin.Align = StackAlignMin
	optsMin.CenterXZ = false
	repMin, err := StackGLBs([]string{p1, p2, p3}, outMin, optsMin)
	if err != nil {
		t.Fatalf("StackGLBs stack-y align=min: %v", err)
	}
	mstkAssertNear(t, "align=min BoundsMin.X", repMin.BoundsMin[0], 0, 1e-4)
	mstkAssertNear(t, "align=min BoundsMax.X", repMin.BoundsMax[0], 2.0, 1e-4)
	mstkAssertNear(t, "align=min BoundsMin.Z", repMin.BoundsMin[2], 0, 1e-4)
	mstkAssertNear(t, "align=min BoundsMax.Z", repMin.BoundsMax[2], 1.5, 1e-4)
}

func TestMeshStackRowX(t *testing.T) {
	dir := t.TempDir()
	p1 := mstkTestWriteBoxGLB(t, dir, "a.glb", 1.0, 0.8, 0.6, math3d.Vec3{Y: 2}, math3d.Vec4{X: 1, W: 1})
	p2 := mstkTestWriteBoxGLB(t, dir, "b.glb", 2.0, 1.4, 1.0, math3d.Vec3{Y: -3}, math3d.Vec4{Y: 1, W: 1})
	p3 := mstkTestWriteBoxGLB(t, dir, "c.glb", 0.5, 2.2, 0.4, math3d.Vec3{Y: 1}, math3d.Vec4{Z: 1, W: 1})

	outPath := filepath.Join(dir, "row_x.glb")
	opts := DefaultStackOptions()
	opts.Layout = StackLayoutRowX
	opts.Gap = 0.5

	rep, err := StackGLBs([]string{p1, p2, p3}, outPath, opts)
	if err != nil {
		t.Fatalf("StackGLBs row-x: %v", err)
	}
	wantSpanX := 1.0 + 2.0 + 0.5 + 2*0.5 // 4.5
	mstkAssertNear(t, "X span", rep.BoundsMax[0]-rep.BoundsMin[0], wantSpanX, 1e-4)
	mstkAssertNear(t, "BoundsMin.Y", rep.BoundsMin[1], 0, 1e-4)
	mstkAssertNear(t, "BoundsMax.Y", rep.BoundsMax[1], 2.2, 1e-4)
	mstkAssertNear(t, "Center X", (rep.BoundsMin[0]+rep.BoundsMax[0])*0.5, 0, 1e-4)
}

func TestMeshStackRowZ(t *testing.T) {
	dir := t.TempDir()
	p1 := mstkTestWriteBoxGLB(t, dir, "a.glb", 0.5, 1.0, 1.2, math3d.Vec3{}, math3d.Vec4{X: 1, W: 1})
	p2 := mstkTestWriteBoxGLB(t, dir, "b.glb", 1.5, 0.5, 0.8, math3d.Vec3{}, math3d.Vec4{Y: 1, W: 1})
	p3 := mstkTestWriteBoxGLB(t, dir, "c.glb", 1.0, 1.5, 2.0, math3d.Vec3{}, math3d.Vec4{Z: 1, W: 1})

	outPath := filepath.Join(dir, "row_z.glb")
	opts := DefaultStackOptions()
	opts.Layout = StackLayoutRowZ
	opts.Gap = 0.25

	rep, err := StackGLBs([]string{p1, p2, p3}, outPath, opts)
	if err != nil {
		t.Fatalf("StackGLBs row-z: %v", err)
	}
	wantSpanZ := 1.2 + 0.8 + 2.0 + 2*0.25 // 4.5
	mstkAssertNear(t, "Z span", rep.BoundsMax[2]-rep.BoundsMin[2], wantSpanZ, 1e-4)
	mstkAssertNear(t, "BoundsMin.Y", rep.BoundsMin[1], 0, 1e-4)
	mstkAssertNear(t, "BoundsMax.Y", rep.BoundsMax[1], 1.5, 1e-4)
}

func TestMeshStackGrid(t *testing.T) {
	dir := t.TempDir()
	paths := make([]string, 4)
	for i := range 4 {
		paths[i] = mstkTestWriteBoxGLB(t, dir, filepath.Base(string(rune('a'+i)))+".glb", 1.0, float32(i+1)*0.5, 1.0, math3d.Vec3{Y: 3}, math3d.Vec4{X: 0.2 * float32(i+1), W: 1})
	}

	outPath := filepath.Join(dir, "grid.glb")
	opts := DefaultStackOptions()
	opts.Layout = StackLayoutGrid
	opts.Gap = 1.0
	opts.Cols = 0 // auto ceil(sqrt(4)) == 2

	rep, err := StackGLBs(paths, outPath, opts)
	if err != nil {
		t.Fatalf("StackGLBs grid: %v", err)
	}
	// 2x2 grid of 1x1 boxes with 1.0 gap => total X span = 3.0, total Z span = 3.0
	mstkAssertNear(t, "grid X span", rep.BoundsMax[0]-rep.BoundsMin[0], 3.0, 1e-4)
	mstkAssertNear(t, "grid Z span", rep.BoundsMax[2]-rep.BoundsMin[2], 3.0, 1e-4)
	mstkAssertNear(t, "grid BoundsMin.Y", rep.BoundsMin[1], 0, 1e-4)
	mstkAssertNear(t, "grid BoundsMax.Y", rep.BoundsMax[1], 2.0, 1e-4)
}

func TestMeshStackCircle(t *testing.T) {
	dir := t.TempDir()
	paths := make([]string, 4)
	for i := range 4 {
		paths[i] = mstkTestWriteBoxGLB(t, dir, filepath.Base(string(rune('a'+i)))+".glb", 1.0, 1.0, 1.0, math3d.Vec3{X: 5, Y: -2, Z: -3}, math3d.Vec4{X: 0.5, Y: 0.5, Z: 0.5, W: 1})
	}

	// Explicit radius = 3.0 -> centers at (+3,0), (0,+3), (-3,0), (0,-3) -> X,Z span = 2*(3 + 0.5) = 7.0
	outPath := filepath.Join(dir, "circle.glb")
	opts := DefaultStackOptions()
	opts.Layout = StackLayoutCircle
	opts.Radius = 3.0

	rep, err := StackGLBs(paths, outPath, opts)
	if err != nil {
		t.Fatalf("StackGLBs circle explicit radius: %v", err)
	}
	mstkAssertNear(t, "circle X span", rep.BoundsMax[0]-rep.BoundsMin[0], 7.0, 1e-4)
	mstkAssertNear(t, "circle Z span", rep.BoundsMax[2]-rep.BoundsMin[2], 7.0, 1e-4)
	mstkAssertNear(t, "circle BoundsMin.Y", rep.BoundsMin[1], 0, 1e-4)

	// Auto radius should also succeed and stay symmetric and non-overlapping.
	outAuto := filepath.Join(dir, "circle_auto.glb")
	optsAuto := DefaultStackOptions()
	optsAuto.Layout = StackLayoutCircle
	optsAuto.Gap = 0.5
	repAuto, err := StackGLBs(paths, outAuto, optsAuto)
	if err != nil {
		t.Fatalf("StackGLBs circle auto radius: %v", err)
	}
	mstkAssertNear(t, "auto circle symmetric", repAuto.BoundsMax[0]-repAuto.BoundsMin[0], repAuto.BoundsMax[2]-repAuto.BoundsMin[2], 1e-4)
	mstkAssertNear(t, "auto circle BoundsMin.Y", repAuto.BoundsMin[1], 0, 1e-4)
}

func TestMeshStackGLBRoundTripAndDeterminism(t *testing.T) {
	dir := t.TempDir()
	p1 := mstkTestWriteBoxGLB(t, dir, "one.glb", 1.0, 1.0, 1.0, math3d.Vec3{}, math3d.Vec4{X: 0.8, Y: 0.2, Z: 0.2, W: 1})
	p2 := mstkTestWriteBoxGLB(t, dir, "two.glb", 0.5, 2.0, 0.5, math3d.Vec3{}, math3d.Vec4{X: 0.2, Y: 0.2, Z: 0.8, W: 1})

	out1 := filepath.Join(dir, "out1.glb")
	out2 := filepath.Join(dir, "out2.glb")

	opts := DefaultStackOptions()
	opts.Layout = StackLayoutStackY
	opts.Gap = 0.1

	rep1, err := StackGLBs([]string{p1, p2}, out1, opts)
	if err != nil {
		t.Fatalf("StackGLBs run 1: %v", err)
	}
	_, err = StackGLBs([]string{p1, p2}, out2, opts)
	if err != nil {
		t.Fatalf("StackGLBs run 2: %v", err)
	}

	b1, err := os.ReadFile(out1)
	if err != nil {
		t.Fatalf("ReadFile(out1): %v", err)
	}
	b2, err := os.ReadFile(out2)
	if err != nil {
		t.Fatalf("ReadFile(out2): %v", err)
	}
	if !bytes.Equal(b1, b2) {
		t.Fatalf("output GLB is not byte-deterministic (%d vs %d bytes)", len(b1), len(b2))
	}

	// Round-trip through gltf.Load and verify geometry, materials and vertex attributes.
	doc, err := gltf.Load(b1, nil)
	if err != nil {
		t.Fatalf("gltf.Load: %v", err)
	}
	if len(doc.Materials) != 2 {
		t.Fatalf("round-trip Materials = %d, want 2", len(doc.Materials))
	}
	var loadedVerts, loadedTris int
	for _, m := range doc.Meshes {
		for _, prim := range m.Primitives {
			loadedVerts += len(prim.Positions)
			loadedTris += len(prim.Indices) / 3
			if len(prim.Normals) != len(prim.Positions) {
				t.Fatalf("normals missing after round-trip: %d vs %d", len(prim.Normals), len(prim.Positions))
			}
			if len(prim.TexCoords0) != len(prim.Positions) {
				t.Fatalf("UVs missing after round-trip: %d vs %d", len(prim.TexCoords0), len(prim.Positions))
			}
			if len(prim.Colors0) != len(prim.Positions) {
				t.Fatalf("colors missing after round-trip: %d vs %d", len(prim.Colors0), len(prim.Positions))
			}
		}
	}
	if loadedVerts != rep1.TotalVertices || loadedTris != rep1.TotalTriangles {
		t.Fatalf("round-trip verts/tris = %d/%d, report = %d/%d", loadedVerts, loadedTris, rep1.TotalVertices, rep1.TotalTriangles)
	}
}

func TestMeshStackErrors(t *testing.T) {
	dir := t.TempDir()
	p1 := mstkTestWriteBoxGLB(t, dir, "only.glb", 1, 1, 1, math3d.Vec3{}, math3d.Vec4{X: 1, W: 1})
	out := filepath.Join(dir, "out.glb")

	if _, err := StackGLBs([]string{p1}, out, DefaultStackOptions()); err == nil {
		t.Fatalf("expected error for <2 inputs")
	}
	if _, err := StackGLBs([]string{p1, p1}, "", DefaultStackOptions()); err == nil {
		t.Fatalf("expected error for empty output path")
	}
	badLayout := DefaultStackOptions()
	badLayout.Layout = "bogus"
	if _, err := StackGLBs([]string{p1, p1}, out, badLayout); err == nil {
		t.Fatalf("expected error for invalid layout")
	}
	badAlign := DefaultStackOptions()
	badAlign.Align = "bogus"
	if _, err := StackGLBs([]string{p1, p1}, out, badAlign); err == nil {
		t.Fatalf("expected error for invalid align")
	}
	badGap := DefaultStackOptions()
	badGap.Gap = -0.1
	if _, err := StackGLBs([]string{p1, p1}, out, badGap); err == nil {
		t.Fatalf("expected error for negative gap")
	}
	badCols := DefaultStackOptions()
	badCols.Cols = -1
	if _, err := StackGLBs([]string{p1, p1}, out, badCols); err == nil {
		t.Fatalf("expected error for negative cols")
	}
	badRadius := DefaultStackOptions()
	badRadius.Radius = -1
	if _, err := StackGLBs([]string{p1, p1}, out, badRadius); err == nil {
		t.Fatalf("expected error for negative radius")
	}
	if _, err := StackGLBs([]string{p1, filepath.Join(dir, "missing.glb")}, out, DefaultStackOptions()); err == nil {
		t.Fatalf("expected error for missing input file")
	}
}
