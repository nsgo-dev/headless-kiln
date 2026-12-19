package authormeshtelevision

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestBuildTankAllPresets(t *testing.T) {
	presets := []string{"mbt", "ww2", "heavy", "hover", "ifv"}
	for _, preset := range presets {
		t.Run(preset, func(t *testing.T) {
			opts := DefaultMeshTankOptions()
			opts.Preset = preset
			built, rep, err := BuildMeshTank(opts)
			if err != nil {
				t.Fatalf("BuildMeshTank(%s): %v", preset, err)
			}
			if rep.Preset != preset {
				t.Fatalf("got preset %q, want %q", rep.Preset, preset)
			}
			if rep.Submeshes != 4 || len(built.Drawables) != 1 || len(built.Drawables[0].Parts) != 4 {
				t.Fatalf("expected 4 submeshes for %s, got %d", preset, rep.Submeshes)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 {
				t.Fatalf("empty geometry for %s: verts=%d tris=%d", preset, rep.Vertices, rep.Triangles)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-3 {
				t.Fatalf("%s not grounded at Y=0: boundsMin=%v", preset, rep.BoundsMin)
			}
			if rep.BoundsMax[1] <= opts.Height*0.75 {
				t.Fatalf("%s height too small: boundsMax.Y=%v, height=%v", preset, rep.BoundsMax[1], opts.Height)
			}

			emissiveFound := false
			for pi, part := range built.Drawables[0].Parts {
				m := part.Mesh
				if len(m.Positions) != len(m.Normals) || len(m.Positions) != len(m.UVs) {
					t.Fatalf("%s part %d mismatched attribute lengths: pos=%d norm=%d uv=%d",
						preset, pi, len(m.Positions), len(m.Normals), len(m.UVs))
				}
				if len(m.Indices)%3 != 0 {
					t.Fatalf("%s part %d non-triangle index count %d", preset, pi, len(m.Indices))
				}
				for i, idx := range m.Indices {
					if int(idx) >= len(m.Positions) {
						t.Fatalf("%s part %d index[%d]=%d out of range %d", preset, pi, i, idx, len(m.Positions))
					}
				}
				for i, p := range m.Positions {
					if !mtnkIsFinite(float64(p.X)) || !mtnkIsFinite(float64(p.Y)) || !mtnkIsFinite(float64(p.Z)) {
						t.Fatalf("%s part %d pos[%d] non-finite: %v", preset, pi, i, p)
					}
				}
				for i, n := range m.Normals {
					l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
					if math.IsNaN(l) || math.Abs(l-1.0) > 1e-3 {
						t.Fatalf("%s part %d normal[%d] not unit length: len=%v (%v)", preset, pi, i, l, n)
					}
				}
				for i, uv := range m.UVs {
					if !mtnkIsFinite(float64(uv.X)) || !mtnkIsFinite(float64(uv.Y)) {
						t.Fatalf("%s part %d uv[%d] non-finite: %v", preset, pi, i, uv)
					}
				}
				if part.Material.Name == "tank_emissive" {
					em := part.Material.Emissive
					if em.X > 0 || em.Y > 0 || em.Z > 0 {
						emissiveFound = true
					}
				}
			}
			if !emissiveFound {
				t.Fatalf("%s expected non-zero emissive material on tank_emissive", preset)
			}
		})
	}
}

func TestBuildTankParameters(t *testing.T) {
	// TurretYaw=90 should swing the long barrel out along +X.
	base := DefaultMeshTankOptions()
	base.Preset = "mbt"
	base.TurretYaw = 0
	_, rep0, err := BuildMeshTank(base)
	if err != nil {
		t.Fatalf("yaw 0: %v", err)
	}

	turned := base
	turned.TurretYaw = 90
	_, rep90, err := BuildMeshTank(turned)
	if err != nil {
		t.Fatalf("yaw 90: %v", err)
	}
	if rep90.BoundsMax[0] <= rep0.BoundsMax[0]+2.0 {
		t.Fatalf("expected turret yaw 90 to extend +X bound: yaw0=%v yaw90=%v", rep0.BoundsMax[0], rep90.BoundsMax[0])
	}

	// Higher BarrelPitch raises BoundsMax[1].
	elevated := base
	elevated.BarrelPitch = 35
	_, repElev, err := BuildMeshTank(elevated)
	if err != nil {
		t.Fatalf("pitch 35: %v", err)
	}
	if repElev.BoundsMax[1] <= rep0.BoundsMax[1]+1.0 {
		t.Fatalf("expected barrel pitch 35 to raise +Y bound: pitch3=%v pitch35=%v", rep0.BoundsMax[1], repElev.BoundsMax[1])
	}

	// Longer BarrelLength extends +Z bound.
	longGun := base
	longGun.BarrelLength = 6.5
	_, repLong, err := BuildMeshTank(longGun)
	if err != nil {
		t.Fatalf("long barrel: %v", err)
	}
	if repLong.BoundsMax[2] <= rep0.BoundsMax[2]+1.0 {
		t.Fatalf("expected longer barrel to extend +Z bound: base=%v long=%v", rep0.BoundsMax[2], repLong.BoundsMax[2])
	}

	// More wheels & segments increase triangle count.
	coarse := base
	coarse.WheelCount = 4
	coarse.Segments = 8
	_, repCoarse, err := BuildMeshTank(coarse)
	if err != nil {
		t.Fatalf("coarse: %v", err)
	}
	fine := base
	fine.WheelCount = 8
	fine.Segments = 24
	_, repFine, err := BuildMeshTank(fine)
	if err != nil {
		t.Fatalf("fine: %v", err)
	}
	if repFine.Triangles <= repCoarse.Triangles {
		t.Fatalf("expected more wheels/segments to yield more triangles: fine=%d coarse=%d", repFine.Triangles, repCoarse.Triangles)
	}
}

func TestBuildTankDeterminismAndGLBRoundTrip(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "tank_a.glb")
	outB := filepath.Join(dir, "tank_b.glb")
	outC := filepath.Join(dir, "tank_c.glb")

	opts := DefaultMeshTankOptions()
	opts.Preset = "heavy"
	opts.ArmorColor = "#4f545c"
	opts.TrackColor = "#1f2124"
	opts.GunColor = "#343940"
	opts.AccentColor = "#ff6622"
	opts.TurretYaw = -22.5
	opts.BarrelPitch = 8.0
	opts.Seed = 42

	repA, err := WriteMeshTankGLB(outA, opts)
	if err != nil {
		t.Fatalf("WriteMeshTankGLB A: %v", err)
	}
	repB, err := WriteMeshTankGLB(outB, opts)
	if err != nil {
		t.Fatalf("WriteMeshTankGLB B: %v", err)
	}

	bytesA, err := os.ReadFile(outA)
	if err != nil {
		t.Fatalf("read A: %v", err)
	}
	bytesB, err := os.ReadFile(outB)
	if err != nil {
		t.Fatalf("read B: %v", err)
	}
	if !bytes.Equal(bytesA, bytesB) {
		t.Fatalf("GLB output not deterministic for identical options")
	}
	if repA.Vertices != repB.Vertices || repA.Triangles != repB.Triangles {
		t.Fatalf("report mismatch between identical runs: %+v vs %+v", repA, repB)
	}

	// Different seed produces distinct deterministic geometry.
	optsDiff := opts
	optsDiff.Seed = 99
	if _, err := WriteMeshTankGLB(outC, optsDiff); err != nil {
		t.Fatalf("WriteMeshTankGLB C: %v", err)
	}
	bytesC, err := os.ReadFile(outC)
	if err != nil {
		t.Fatalf("read C: %v", err)
	}
	if bytes.Equal(bytesA, bytesC) {
		t.Fatalf("expected different seed to produce distinct GLB bytes")
	}

	// Verify GLB round-trips cleanly through gltf.Load.
	g, err := gltf.Load(bytesA, nil)
	if err != nil {
		t.Fatalf("gltf.Load failed: %v", err)
	}
	if len(g.Materials) != 4 {
		t.Fatalf("expected 4 materials in GLB, got %d", len(g.Materials))
	}
	if len(g.Meshes) == 0 {
		t.Fatalf("expected meshes in GLB, got 0")
	}
}

func TestBuildTankValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		mod  func(*MeshTankOptions)
	}{
		{"bad preset", func(o *MeshTankOptions) { o.Preset = "submarine" }},
		{"zero length", func(o *MeshTankOptions) { o.Length = 0 }},
		{"neg width", func(o *MeshTankOptions) { o.Width = -1 }},
		{"nan height", func(o *MeshTankOptions) { o.Height = math.NaN() }},
		{"inf barrel", func(o *MeshTankOptions) { o.BarrelLength = math.Inf(1) }},
		{"nan yaw", func(o *MeshTankOptions) { o.TurretYaw = math.NaN() }},
		{"low pitch", func(o *MeshTankOptions) { o.BarrelPitch = -20 }},
		{"high pitch", func(o *MeshTankOptions) { o.BarrelPitch = 50 }},
		{"low wheels", func(o *MeshTankOptions) { o.WheelCount = 2 }},
		{"high wheels", func(o *MeshTankOptions) { o.WheelCount = 11 }},
		{"low segments", func(o *MeshTankOptions) { o.Segments = 7 }},
		{"high segments", func(o *MeshTankOptions) { o.Segments = 49 }},
		{"bad armor color", func(o *MeshTankOptions) { o.ArmorColor = "olive" }},
		{"bad track color", func(o *MeshTankOptions) { o.TrackColor = "#12345" }},
		{"bad gun color", func(o *MeshTankOptions) { o.GunColor = "#zzzzzz" }},
		{"bad accent color", func(o *MeshTankOptions) { o.AccentColor = "cyan" }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultMeshTankOptions()
			tc.mod(&opts)
			if _, _, err := BuildMeshTank(opts); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}

	if _, err := WriteMeshTankGLB("   ", DefaultMeshTankOptions()); err == nil {
		t.Fatalf("expected error for blank output path")
	}
}
