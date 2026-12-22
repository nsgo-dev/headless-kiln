package authormeshbook

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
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

// moutBuildHardEdgedUnitCube builds a unit cube [-0.5, 0.5]^3 with 24 split
// vertices (4 per face, hard face normals) and 12 CCW outward triangles.
func moutBuildHardEdgedUnitCube() *scenemodel.Built {
	type faceDef struct {
		n     math3d.Vec3
		verts [4]math3d.Vec3
	}
	faces := []faceDef{
		// +Z
		{
			n: math3d.Vec3{Z: 1},
			verts: [4]math3d.Vec3{
				{X: -0.5, Y: -0.5, Z: 0.5},
				{X: 0.5, Y: -0.5, Z: 0.5},
				{X: 0.5, Y: 0.5, Z: 0.5},
				{X: -0.5, Y: 0.5, Z: 0.5},
			},
		},
		// -Z
		{
			n: math3d.Vec3{Z: -1},
			verts: [4]math3d.Vec3{
				{X: 0.5, Y: -0.5, Z: -0.5},
				{X: -0.5, Y: -0.5, Z: -0.5},
				{X: -0.5, Y: 0.5, Z: -0.5},
				{X: 0.5, Y: 0.5, Z: -0.5},
			},
		},
		// +X
		{
			n: math3d.Vec3{X: 1},
			verts: [4]math3d.Vec3{
				{X: 0.5, Y: -0.5, Z: 0.5},
				{X: 0.5, Y: -0.5, Z: -0.5},
				{X: 0.5, Y: 0.5, Z: -0.5},
				{X: 0.5, Y: 0.5, Z: 0.5},
			},
		},
		// -X
		{
			n: math3d.Vec3{X: -1},
			verts: [4]math3d.Vec3{
				{X: -0.5, Y: -0.5, Z: -0.5},
				{X: -0.5, Y: -0.5, Z: 0.5},
				{X: -0.5, Y: 0.5, Z: 0.5},
				{X: -0.5, Y: 0.5, Z: -0.5},
			},
		},
		// +Y
		{
			n: math3d.Vec3{Y: 1},
			verts: [4]math3d.Vec3{
				{X: -0.5, Y: 0.5, Z: 0.5},
				{X: 0.5, Y: 0.5, Z: 0.5},
				{X: 0.5, Y: 0.5, Z: -0.5},
				{X: -0.5, Y: 0.5, Z: -0.5},
			},
		},
		// -Y
		{
			n: math3d.Vec3{Y: -1},
			verts: [4]math3d.Vec3{
				{X: -0.5, Y: -0.5, Z: -0.5},
				{X: 0.5, Y: -0.5, Z: -0.5},
				{X: 0.5, Y: -0.5, Z: 0.5},
				{X: -0.5, Y: -0.5, Z: 0.5},
			},
		},
	}

	positions := make([]math3d.Vec3, 0, 24)
	normals := make([]math3d.Vec3, 0, 24)
	uvs := make([]math3d.Vec2, 0, 24)
	indices := make([]uint32, 0, 36)
	faceUV := [4]math3d.Vec2{{X: 0, Y: 0}, {X: 1, Y: 0}, {X: 1, Y: 1}, {X: 0, Y: 1}}

	for _, f := range faces {
		base := uint32(len(positions))
		for k := range 4 {
			positions = append(positions, f.verts[k])
			normals = append(normals, f.n)
			uvs = append(uvs, faceUV[k])
		}
		indices = append(indices, base, base+1, base+2, base, base+2, base+3)
	}

	root := scene3d.NewNode("root")
	node := scene3d.NewNode("cube")
	root.AddChild(node)

	return &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"cube": node},
		Drawables: []*scenemodel.Drawable{
			{
				Node:   node,
				Object: "cube",
				Parts: []scenemodel.Part{
					{
						Mesh: render3d.Mesh{
							Positions: positions,
							Normals:   normals,
							UVs:       uvs,
							Indices:   indices,
						},
						MeshID:     0,
						MaterialID: 0,
						Material: scenemodel.Material{
							Name:      "body",
							BaseColor: math3d.Vec4{X: 0.8, Y: 0.2, Z: 0.2, W: 1},
							Roughness: 0.6,
							Metallic:  0.0,
						},
					},
				},
			},
		},
		Meshes:    1,
		Materials: 1,
	}
}

func moutSignedVolume(m *render3d.Mesh) float64 {
	tris := moutExtractTriangles(m)
	var sum float64
	for _, t := range tris {
		a := m.Positions[t[0]]
		b := m.Positions[t[1]]
		c := m.Positions[t[2]]
		ax, ay, az := float64(a.X), float64(a.Y), float64(a.Z)
		bx, by, bz := float64(b.X), float64(b.Y), float64(b.Z)
		cx, cy, cz := float64(c.X), float64(c.Y), float64(c.Z)
		crossX := by*cz - bz*cy
		crossY := bz*cx - bx*cz
		crossZ := bx*cy - by*cx
		sum += (ax*crossX + ay*crossY + az*crossZ) / 6.0
	}
	return sum
}

func TestMeshOutlineHardEdgedCubeNoCracks(t *testing.T) {
	b := moutBuildHardEdgedUnitCube()
	origPositions := append([]math3d.Vec3(nil), b.Drawables[0].Parts[0].Mesh.Positions...)
	if len(origPositions) != 24 {
		t.Fatalf("expected 24 split vertices, got %d", len(origPositions))
	}

	opts := DefaultMeshOutlineOptions()
	opts.Thickness = 0.06
	rep, err := OutlineMeshBuilt(b, opts)
	if err != nil {
		t.Fatalf("OutlineMeshBuilt: %v", err)
	}

	if rep.InputTriangles != 12 || rep.OutlineTriangles != 12 || rep.OutputTriangles != 24 {
		t.Fatalf("unexpected triangle counts: %+v", rep)
	}
	if math.Abs(rep.EffectiveThickness-0.06) > 1e-9 {
		t.Fatalf("EffectiveThickness = %v, want 0.06", rep.EffectiveThickness)
	}
	if rep.Color != "#141418" || rep.MaterialName != "outline" || rep.ShellOnly {
		t.Fatalf("unexpected report metadata: %+v", rep)
	}

	parts := b.Drawables[0].Parts
	if len(parts) != 2 {
		t.Fatalf("expected 2 parts (original + outline), got %d", len(parts))
	}

	origPart := &parts[0]
	outPart := &parts[1]

	// Original mesh remains positive signed volume; outline shell has negative signed volume (flipped winding).
	origVol := moutSignedVolume(&origPart.Mesh)
	outVol := moutSignedVolume(&outPart.Mesh)
	if origVol <= 0.99 {
		t.Fatalf("expected original unit cube volume ~1.0, got %v", origVol)
	}
	if outVol >= -1.0 {
		t.Fatalf("expected outline shell negative signed volume < -1.0, got %v", outVol)
	}

	// Verify outline bounds expand strictly on all 6 faces by thickness / sqrt(3).
	wantExpand := 0.06 / math.Sqrt(3.0)
	for axis := range 3 {
		if rep.BoundsBeforeMin[axis] != -0.5 || rep.BoundsBeforeMax[axis] != 0.5 {
			t.Fatalf("unexpected before bounds axis %d: [%v, %v]", axis, rep.BoundsBeforeMin[axis], rep.BoundsBeforeMax[axis])
		}
		if rep.BoundsAfterMin[axis] >= rep.BoundsBeforeMin[axis] {
			t.Fatalf("axis %d min did not expand: before=%v after=%v", axis, rep.BoundsBeforeMin[axis], rep.BoundsAfterMin[axis])
		}
		if rep.BoundsAfterMax[axis] <= rep.BoundsBeforeMax[axis] {
			t.Fatalf("axis %d max did not expand: before=%v after=%v", axis, rep.BoundsBeforeMax[axis], rep.BoundsAfterMax[axis])
		}
		if math.Abs((rep.BoundsAfterMax[axis]-0.5)-wantExpand) > 1e-4 {
			t.Fatalf("axis %d max expansion = %v, want %v", axis, rep.BoundsAfterMax[axis]-0.5, wantExpand)
		}
		if math.Abs((-0.5-rep.BoundsAfterMin[axis])-wantExpand) > 1e-4 {
			t.Fatalf("axis %d min expansion = %v, want %v", axis, -0.5-rep.BoundsAfterMin[axis], wantExpand)
		}
	}

	// Zero corner cracking: every split vertex sharing an original corner position
	// must land on the exact same extruded position.
	cornerOut := make(map[moutPosKey]math3d.Vec3)
	for i, op := range origPositions {
		key := moutQuantizePos(float64(op.X), float64(op.Y), float64(op.Z))
		ep := outPart.Mesh.Positions[i]
		if prev, seen := cornerOut[key]; seen {
			if prev != ep {
				t.Fatalf("corner crack at %v: vertex %d extruded to %v, expected %v", op, i, ep, prev)
			}
		} else {
			cornerOut[key] = ep
		}
		// Vertex normal on outline shell must point inward: dot(cornerPos, inwardNormal) == -sqrt(3)/2.
		n := outPart.Mesh.Normals[i]
		dot := float64(op.X)*float64(n.X) + float64(op.Y)*float64(n.Y) + float64(op.Z)*float64(n.Z)
		if math.Abs(dot+math.Sqrt(3.0)/2.0) > 1e-4 {
			t.Fatalf("outline normal at vertex %d does not point inward: pos=%v normal=%v dot=%v", i, op, n, dot)
		}
	}
	if len(cornerOut) != 8 {
		t.Fatalf("expected 8 unique cube corners, got %d", len(cornerOut))
	}

	// Verify outline material properties.
	mat := outPart.Material
	if mat.Name != "outline" {
		t.Fatalf("material name = %q, want outline", mat.Name)
	}
	if mat.Roughness != 1.0 || mat.Metallic != 0.0 || mat.DoubleSided {
		t.Fatalf("unexpected outline material PBR/culling flags: %+v", mat)
	}
	if outPart.MaterialID == origPart.MaterialID || outPart.MeshID == origPart.MeshID {
		t.Fatalf("outline part should have distinct MeshID/MaterialID from original")
	}
	if b.Meshes != 2 || b.Materials != 2 {
		t.Fatalf("expected b.Meshes=2 b.Materials=2, got %d %d", b.Meshes, b.Materials)
	}
}

func TestMeshOutlineShellOnlyRelativeAndCustomMaterial(t *testing.T) {
	b := moutBuildHardEdgedUnitCube()
	opts := DefaultMeshOutlineOptions()
	opts.Thickness = 0.05
	opts.Relative = true
	opts.ShellOnly = true
	opts.Color = "#FF0080"
	opts.MaterialName = "cel_ink"

	rep, err := OutlineMeshBuilt(b, opts)
	if err != nil {
		t.Fatalf("OutlineMeshBuilt: %v", err)
	}
	if rep.InputTriangles != 12 || rep.OutlineTriangles != 12 || rep.OutputTriangles != 12 {
		t.Fatalf("expected 12 output triangles for ShellOnly, got %+v", rep)
	}
	wantEff := 0.05 * math.Sqrt(3.0)
	if math.Abs(rep.EffectiveThickness-wantEff) > 1e-6 {
		t.Fatalf("EffectiveThickness = %v, want %v", rep.EffectiveThickness, wantEff)
	}
	if rep.Color != "#ff0080" || rep.MaterialName != "cel_ink" || !rep.ShellOnly {
		t.Fatalf("unexpected report: %+v", rep)
	}
	if len(b.Drawables[0].Parts) != 1 {
		t.Fatalf("expected 1 part for ShellOnly, got %d", len(b.Drawables[0].Parts))
	}
	mat := b.Drawables[0].Parts[0].Material
	if mat.Name != "cel_ink" {
		t.Fatalf("material name = %q, want cel_ink", mat.Name)
	}
	wantLin := SRGBToLinearRGB([3]float64{1.0, 0.0, 128.0 / 255.0})
	if math.Abs(float64(mat.BaseColor.X)-wantLin[0]) > 1e-5 ||
		math.Abs(float64(mat.BaseColor.Y)-wantLin[1]) > 1e-5 ||
		math.Abs(float64(mat.BaseColor.Z)-wantLin[2]) > 1e-5 ||
		mat.BaseColor.W != 1.0 {
		t.Fatalf("unexpected BaseColor %v, want linear %v", mat.BaseColor, wantLin)
	}
	if moutSignedVolume(&b.Drawables[0].Parts[0].Mesh) >= 0 {
		t.Fatalf("expected negative signed volume on shell-only output")
	}
}

func TestMeshOutlineGLBRoundTripAndDeterminism(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "cube.glb")
	outPathA := filepath.Join(dir, "cube-outline-a.glb")
	outPathB := filepath.Join(dir, "cube-outline-b.glb")

	glbIn, _, err := sceneexportglb.ExportGLB(moutBuildHardEdgedUnitCube(), nil)
	if err != nil {
		t.Fatalf("export input glb: %v", err)
	}
	if err := os.WriteFile(inPath, glbIn, 0o644); err != nil {
		t.Fatalf("write input glb: %v", err)
	}

	opts := DefaultMeshOutlineOptions()
	opts.Thickness = 0.03
	opts.Color = "#1a1a24"
	opts.MaterialName = "anime_ink"

	repA, err := OutlineMeshGLB(inPath, outPathA, opts)
	if err != nil {
		t.Fatalf("OutlineMeshGLB A: %v", err)
	}
	repB, err := OutlineMeshGLB(inPath, outPathB, opts)
	if err != nil {
		t.Fatalf("OutlineMeshGLB B: %v", err)
	}

	if repA.OutputTriangles != 24 || repB.OutputTriangles != 24 {
		t.Fatalf("unexpected output tris: A=%d B=%d", repA.OutputTriangles, repB.OutputTriangles)
	}
	bytesA, err := os.ReadFile(outPathA)
	if err != nil {
		t.Fatalf("read A: %v", err)
	}
	bytesB, err := os.ReadFile(outPathB)
	if err != nil {
		t.Fatalf("read B: %v", err)
	}
	if !bytes.Equal(bytesA, bytesB) {
		t.Fatalf("OutlineMeshGLB output is not byte-for-byte deterministic")
	}

	doc, err := gltf.Load(bytesA, nil)
	if err != nil {
		t.Fatalf("gltf.Load failed: %v", err)
	}
	foundMat := false
	for _, m := range doc.Materials {
		if m.Name == "anime_ink" {
			foundMat = true
			if m.DoubleSided {
				t.Fatalf("outline material should be single-sided (DoubleSided=false)")
			}
		}
	}
	if !foundMat {
		t.Fatalf("outline material %q not found in exported GLB", "anime_ink")
	}

	reloaded, ds, err := sceneclothedit1.LoadModelFS(os.DirFS(dir), filepath.Base(outPathA), scenecore2.ImportOptions{})
	if err != nil || len(ds) > 0 || reloaded == nil || reloaded.Built == nil {
		t.Fatalf("reload exported GLB failed: err=%v ds=%v", err, ds)
	}
	totalTris := 0
	for _, d := range reloaded.Built.Drawables {
		for pi := range d.Parts {
			totalTris += len(moutExtractTriangles(&d.Parts[pi].Mesh))
		}
	}
	if totalTris != 24 {
		t.Fatalf("reloaded GLB total triangles = %d, want 24", totalTris)
	}
}

func TestMeshOutlineInvalidOptions(t *testing.T) {
	b := moutBuildHardEdgedUnitCube()

	if _, err := OutlineMeshBuilt(nil, DefaultMeshOutlineOptions()); err == nil {
		t.Fatalf("expected error for nil built scene")
	}

	badThicknesses := []float64{0, -0.02, math.NaN(), math.Inf(1)}
	for _, th := range badThicknesses {
		opts := DefaultMeshOutlineOptions()
		opts.Thickness = th
		if _, err := OutlineMeshBuilt(b, opts); err == nil {
			t.Fatalf("expected error for thickness=%v", th)
		}
	}

	badColors := []string{"", "14141", "#123", "#12345", "#1234567", "#zzzzzz", "red"}
	for _, col := range badColors {
		opts := DefaultMeshOutlineOptions()
		opts.Color = col
		if _, err := OutlineMeshBuilt(b, opts); err == nil {
			t.Fatalf("expected error for color=%q", col)
		}
	}

	if _, err := OutlineMeshGLB("", "out.glb", DefaultMeshOutlineOptions()); err == nil {
		t.Fatalf("expected error for empty input path")
	}
	if _, err := OutlineMeshGLB("in.glb", "", DefaultMeshOutlineOptions()); err == nil {
		t.Fatalf("expected error for empty output path")
	}
}

// moutJitterCubeFaces moves the four vertices of face f of a hard-edged cube by f*step on every axis, so the split corners of neighbouring faces no longer coincide exactly.
func moutJitterCubeFaces(b *scenemodel.Built, step float32) {
	m := &b.Drawables[0].Parts[0].Mesh
	for i := range m.Positions {
		d := float32(i/4) * step
		m.Positions[i].X += d
		m.Positions[i].Y += d
		m.Positions[i].Z += d
	}
}

// moutMaxCornerSpread returns the largest distance between the extruded outline vertices of split vertices whose original positions round to the same corner at 1 mm.
func moutMaxCornerSpread(orig []math3d.Vec3, out []math3d.Vec3) float64 {
	groups := map[[3]int64][]math3d.Vec3{}
	for i, p := range orig {
		k := [3]int64{int64(math.Round(float64(p.X) * 1e3)), int64(math.Round(float64(p.Y) * 1e3)), int64(math.Round(float64(p.Z) * 1e3))}
		groups[k] = append(groups[k], out[i])
	}
	spread := 0.0
	for _, g := range groups {
		for _, a := range g {
			for _, c := range g {
				dx, dy, dz := float64(a.X-c.X), float64(a.Y-c.Y), float64(a.Z-c.Z)
				spread = max(spread, math.Sqrt(dx*dx+dy*dy+dz*dz))
			}
		}
	}
	return spread
}

func TestMeshOutlineWeldTolJoinsNearCoincidentCorners(t *testing.T) {
	run := func(weldTol float64) float64 {
		t.Helper()
		b := moutBuildHardEdgedUnitCube()
		moutJitterCubeFaces(b, 2e-5)
		orig := append([]math3d.Vec3(nil), b.Drawables[0].Parts[0].Mesh.Positions...)
		opts := DefaultMeshOutlineOptions()
		opts.Thickness = 0.06
		opts.WeldTol = weldTol
		if _, err := OutlineMeshBuilt(b, opts); err != nil {
			t.Fatalf("OutlineMeshBuilt(weldTol=%v): %v", weldTol, err)
		}
		return moutMaxCornerSpread(orig, b.Drawables[0].Parts[1].Mesh.Positions)
	}
	if spread := run(0); spread < 0.01 {
		t.Fatalf("default weld tolerance spread = %v, want corners cracked open by the 1e-4 jitter", spread)
	}
	if spread := run(1e-3); spread > 2e-4 {
		t.Fatalf("weld tolerance 1e-3 spread = %v, want corners closed", spread)
	}
}

func TestMeshOutlineDefaultWeldTolMatchesZero(t *testing.T) {
	outline := func(weldTol float64) []math3d.Vec3 {
		b := moutBuildHardEdgedUnitCube()
		opts := DefaultMeshOutlineOptions()
		opts.WeldTol = weldTol
		if _, err := OutlineMeshBuilt(b, opts); err != nil {
			t.Fatalf("OutlineMeshBuilt: %v", err)
		}
		return b.Drawables[0].Parts[1].Mesh.Positions
	}
	a, c := outline(0), outline(DefaultMeshOutlineWeldTol)
	for i := range a {
		if a[i] != c[i] {
			t.Fatalf("vertex %d: weld-tol 0 gives %v, default gives %v", i, a[i], c[i])
		}
	}
}

func TestMeshOutlineColorWithoutHash(t *testing.T) {
	canon, lin, err := moutParseHexColor("1A1A24")
	if err != nil || canon != "#1a1a24" {
		t.Fatalf("moutParseHexColor(1A1A24) = %q, %v", canon, err)
	}
	if _, want, _ := moutParseHexColor("#1a1a24"); lin != want {
		t.Fatalf("colour without # = %v, want %v", lin, want)
	}
	if _, _, err := moutParseHexColor("black"); err == nil {
		t.Fatal("moutParseHexColor(black) succeeded")
	}
}
