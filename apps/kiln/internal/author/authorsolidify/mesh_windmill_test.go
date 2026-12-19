package authorsolidify

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

func mwmlAssertValidBuilt(t *testing.T, built *scenemodel.Built, rep MeshWindmillReport) {
	t.Helper()
	if len(built.Drawables) != 1 {
		t.Fatalf("drawables = %d, want 1", len(built.Drawables))
	}
	parts := built.Drawables[0].Parts
	if len(parts) != 3 {
		t.Fatalf("parts = %d, want 3 (wall, roof, sail)", len(parts))
	}
	if rep.Materials != 3 {
		t.Fatalf("report.Materials = %d, want 3", rep.Materials)
	}
	if math.Abs(rep.MinY) > 1e-4 {
		t.Fatalf("style %s not grounded at Y=0: MinY = %v", rep.Style, rep.MinY)
	}
	if rep.MaxY <= rep.Height {
		t.Fatalf("style %s MaxY = %v, want > Height (%v)", rep.Style, rep.MaxY, rep.Height)
	}

	wantMats := []string{"windmill_wall", "windmill_roof", "windmill_sail"}
	totalVerts := 0
	totalTris := 0
	for pIdx, part := range parts {
		if part.Material.Name != wantMats[pIdx] {
			t.Fatalf("part[%d].Material.Name = %q, want %q", pIdx, part.Material.Name, wantMats[pIdx])
		}
		m := part.Mesh
		if len(m.Positions) == 0 || len(m.Indices) == 0 {
			t.Fatalf("part %q is empty", part.Material.Name)
		}
		if len(m.Normals) != len(m.Positions) || len(m.UVs) != len(m.Positions) {
			t.Fatalf("part %q attribute length mismatch: pos=%d norm=%d uv=%d",
				part.Material.Name, len(m.Positions), len(m.Normals), len(m.UVs))
		}
		if len(m.Indices)%3 != 0 {
			t.Fatalf("part %q indices length %d not divisible by 3", part.Material.Name, len(m.Indices))
		}

		for i, p := range m.Positions {
			if !mwmlIsFinite(float64(p.X)) || !mwmlIsFinite(float64(p.Y)) || !mwmlIsFinite(float64(p.Z)) {
				t.Fatalf("part %q vertex %d non-finite position: %+v", part.Material.Name, i, p)
			}
			n := m.Normals[i]
			if !mwmlIsFinite(float64(n.X)) || !mwmlIsFinite(float64(n.Y)) || !mwmlIsFinite(float64(n.Z)) {
				t.Fatalf("part %q vertex %d non-finite normal: %+v", part.Material.Name, i, n)
			}
			nLen := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
			if math.Abs(nLen-1.0) > 1e-3 {
				t.Fatalf("part %q vertex %d normal length = %v, want 1.0", part.Material.Name, i, nLen)
			}
			uv := m.UVs[i]
			if !mwmlIsFinite(float64(uv.X)) || !mwmlIsFinite(float64(uv.Y)) {
				t.Fatalf("part %q vertex %d non-finite UV: %+v", part.Material.Name, i, uv)
			}
		}

		// Verify outward CCW winding matches vertex normals
		for ti := 0; ti < len(m.Indices); ti += 3 {
			i0, i1, i2 := m.Indices[ti], m.Indices[ti+1], m.Indices[ti+2]
			if int(i0) >= len(m.Positions) || int(i1) >= len(m.Positions) || int(i2) >= len(m.Positions) {
				t.Fatalf("part %q triangle %d index out of bounds", part.Material.Name, ti/3)
			}
			p0, p1, p2 := m.Positions[i0], m.Positions[i1], m.Positions[i2]
			e1 := math3d.Vec3{X: p1.X - p0.X, Y: p1.Y - p0.Y, Z: p1.Z - p0.Z}
			e2 := math3d.Vec3{X: p2.X - p0.X, Y: p2.Y - p0.Y, Z: p2.Z - p0.Z}
			cx := float64(e1.Y*e2.Z - e1.Z*e2.Y)
			cy := float64(e1.Z*e2.X - e1.X*e2.Z)
			cz := float64(e1.X*e2.Y - e1.Y*e2.X)
			n0, n1, n2 := m.Normals[i0], m.Normals[i1], m.Normals[i2]
			nx := float64(n0.X+n1.X+n2.X) / 3.0
			ny := float64(n0.Y+n1.Y+n2.Y) / 3.0
			nz := float64(n0.Z+n1.Z+n2.Z) / 3.0
			if cx*nx+cy*ny+cz*nz <= 0 {
				t.Fatalf("part %q triangle %d has inward winding (dot <= 0)", part.Material.Name, ti/3)
			}
		}
		totalVerts += len(m.Positions)
		totalTris += len(m.Indices) / 3
	}
	if rep.Vertices != totalVerts || rep.Triangles != totalTris {
		t.Fatalf("report counts (%d verts, %d tris) != actual (%d verts, %d tris)",
			rep.Vertices, rep.Triangles, totalVerts, totalTris)
	}
}

func TestMeshWindmillAllStyles(t *testing.T) {
	cases := []struct {
		style      MeshWindmillStyle
		wantBlades int
	}{
		{MeshWindmillDutch, 4},
		{MeshWindmillStone, 4},
		{MeshWindmillFarm, 12},
		{MeshWindmillMediterranean, 4},
		{MeshWindmillTurbine, 3},
	}

	dir := t.TempDir()
	for _, tc := range cases {
		t.Run(string(tc.style), func(t *testing.T) {
			opts := DefaultMeshWindmillOptions()
			opts.Style = tc.style

			built, rep, err := BuildMeshWindmill(opts)
			if err != nil {
				t.Fatalf("BuildMeshWindmill(%s): %v", tc.style, err)
			}
			if rep.Style != string(tc.style) {
				t.Fatalf("rep.Style = %q, want %q", rep.Style, tc.style)
			}
			if rep.Blades != tc.wantBlades {
				t.Fatalf("rep.Blades = %d, want %d", rep.Blades, tc.wantBlades)
			}
			mwmlAssertValidBuilt(t, built, rep)

			outPath := filepath.Join(dir, string(tc.style)+".glb")
			wRep, err := WriteMeshWindmillGLB(outPath, opts)
			if err != nil {
				t.Fatalf("WriteMeshWindmillGLB(%s): %v", tc.style, err)
			}
			if wRep.Output != outPath {
				t.Fatalf("Output = %q, want %q", wRep.Output, outPath)
			}
			glbBytes, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("ReadFile: %v", err)
			}
			parsed, err := gltf.Load(glbBytes, nil)
			if err != nil {
				t.Fatalf("gltf.Load(%s): %v", tc.style, err)
			}
			if len(parsed.Materials) != 3 {
				t.Fatalf("gltf.Load(%s) materials = %d, want 3", tc.style, len(parsed.Materials))
			}
		})
	}
}

func TestMeshWindmillBladesAndAngle(t *testing.T) {
	optsA := DefaultMeshWindmillOptions()
	optsA.Style = MeshWindmillMediterranean
	optsA.Blades = 6
	optsA.Angle = 0

	builtA, repA, err := BuildMeshWindmill(optsA)
	if err != nil {
		t.Fatalf("BuildMeshWindmill A: %v", err)
	}
	if repA.Blades != 6 {
		t.Fatalf("repA.Blades = %d, want 6", repA.Blades)
	}
	mwmlAssertValidBuilt(t, builtA, repA)

	optsB := optsA
	optsB.Angle = 45
	builtB, repB, err := BuildMeshWindmill(optsB)
	if err != nil {
		t.Fatalf("BuildMeshWindmill B: %v", err)
	}
	mwmlAssertValidBuilt(t, builtB, repB)

	// Tower wall vertices must be identical, while sail vertices must rotate.
	wallA := builtA.Drawables[0].Parts[0].Mesh.Positions
	wallB := builtB.Drawables[0].Parts[0].Mesh.Positions
	if len(wallA) != len(wallB) {
		t.Fatalf("wall vertex count changed with angle: %d vs %d", len(wallA), len(wallB))
	}
	for i := range wallA {
		if wallA[i] != wallB[i] {
			t.Fatalf("wall vertex %d changed with angle: %v vs %v", i, wallA[i], wallB[i])
		}
	}

	sailA := builtA.Drawables[0].Parts[2].Mesh.Positions
	sailB := builtB.Drawables[0].Parts[2].Mesh.Positions
	moved := 0
	for i := range sailA {
		if math.Abs(float64(sailA[i].X-sailB[i].X)) > 1e-3 || math.Abs(float64(sailA[i].Y-sailB[i].Y)) > 1e-3 {
			moved++
		}
	}
	if moved == 0 {
		t.Fatalf("sail vertices did not rotate when -angle changed from 0 to 45")
	}
}

func TestMeshWindmillDeterminismAndSeed(t *testing.T) {
	dir := t.TempDir()
	opts := DefaultMeshWindmillOptions()
	opts.Style = MeshWindmillDutch
	opts.Seed = 42

	p1 := filepath.Join(dir, "a.glb")
	p2 := filepath.Join(dir, "b.glb")
	if _, err := WriteMeshWindmillGLB(p1, opts); err != nil {
		t.Fatalf("WriteMeshWindmillGLB 1: %v", err)
	}
	if _, err := WriteMeshWindmillGLB(p2, opts); err != nil {
		t.Fatalf("WriteMeshWindmillGLB 2: %v", err)
	}
	b1, _ := os.ReadFile(p1)
	b2, _ := os.ReadFile(p2)
	if !bytes.Equal(b1, b2) {
		t.Fatalf("same seed produced non-deterministic GLB bytes")
	}

	optsDiff := opts
	optsDiff.Seed = 99
	p3 := filepath.Join(dir, "c.glb")
	if _, err := WriteMeshWindmillGLB(p3, optsDiff); err != nil {
		t.Fatalf("WriteMeshWindmillGLB 3: %v", err)
	}
	b3, _ := os.ReadFile(p3)
	if bytes.Equal(b1, b3) {
		t.Fatalf("different seeds produced identical GLB bytes")
	}
}

func TestMeshWindmillCustomColors(t *testing.T) {
	opts := DefaultMeshWindmillOptions()
	opts.Style = MeshWindmillStone
	opts.WallColor = "#112233"
	opts.RoofColor = "#445566"
	opts.SailColor = "#778899"

	_, rep, err := BuildMeshWindmill(opts)
	if err != nil {
		t.Fatalf("BuildMeshWindmill: %v", err)
	}
	if rep.WallColor != "#112233" || rep.RoofColor != "#445566" || rep.SailColor != "#778899" {
		t.Fatalf("resolved colors = (%s, %s, %s), want (#112233, #445566, #778899)",
			rep.WallColor, rep.RoofColor, rep.SailColor)
	}
}

func TestMeshWindmillValidationErrors(t *testing.T) {
	base := DefaultMeshWindmillOptions()

	tests := []struct {
		name   string
		mutate func(*MeshWindmillOptions)
	}{
		{"bad_style", func(o *MeshWindmillOptions) { o.Style = "space" }},
		{"zero_height", func(o *MeshWindmillOptions) { o.Height = 0 }},
		{"neg_height", func(o *MeshWindmillOptions) { o.Height = -4 }},
		{"nan_height", func(o *MeshWindmillOptions) { o.Height = math.NaN() }},
		{"zero_blade_len", func(o *MeshWindmillOptions) { o.BladeLength = 0 }},
		{"blade_exceeds_height", func(o *MeshWindmillOptions) { o.BladeLength = o.Height }},
		{"too_few_blades", func(o *MeshWindmillOptions) { o.Blades = 1 }},
		{"too_many_blades", func(o *MeshWindmillOptions) { o.Blades = 40 }},
		{"inf_angle", func(o *MeshWindmillOptions) { o.Angle = math.Inf(1) }},
		{"bad_wall_color", func(o *MeshWindmillOptions) { o.WallColor = "red" }},
		{"bad_roof_color", func(o *MeshWindmillOptions) { o.RoofColor = "#12345" }},
		{"bad_sail_color", func(o *MeshWindmillOptions) { o.SailColor = "#GGGGGG" }},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			o := base
			tc.mutate(&o)
			if _, _, err := BuildMeshWindmill(o); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}

	if _, err := WriteMeshWindmillGLB("   ", base); err == nil {
		t.Fatalf("expected error for empty output path, got nil")
	}
}
