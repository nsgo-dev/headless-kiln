package authormeshobservatory

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestBuildMechAllPresets(t *testing.T) {
	presets := []string{"assault", "scout", "loader", "spider", "siege"}
	wantMats := map[string]bool{
		"mech_armor":  true,
		"mech_frame":  true,
		"mech_visor":  true,
		"mech_accent": true,
	}

	for _, preset := range presets {
		t.Run(preset, func(t *testing.T) {
			opts := DefaultMeshMechOptions()
			opts.Preset = preset
			built, rep, err := BuildMeshMech(opts)
			if err != nil {
				t.Fatalf("BuildMeshMech(%s): %v", preset, err)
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
			if math.Abs(rep.BoundsMin[1]) > 1e-4 {
				t.Fatalf("%s not grounded at Y=0: boundsMin=%v", preset, rep.BoundsMin)
			}
			if rep.BoundsMax[1] < rep.Height*0.75 || rep.BoundsMax[1] > rep.Height*1.45 {
				t.Fatalf("%s height out of expected range: boundsMax.Y=%v, target=%v", preset, rep.BoundsMax[1], rep.Height)
			}

			seenMats := make(map[string]bool, 4)
			for pi, part := range built.Drawables[0].Parts {
				seenMats[part.Material.Name] = true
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
					if math.IsNaN(float64(p.X)) || math.IsInf(float64(p.X), 0) ||
						math.IsNaN(float64(p.Y)) || math.IsInf(float64(p.Y), 0) ||
						math.IsNaN(float64(p.Z)) || math.IsInf(float64(p.Z), 0) {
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
					if math.IsNaN(float64(uv.X)) || math.IsInf(float64(uv.X), 0) ||
						math.IsNaN(float64(uv.Y)) || math.IsInf(float64(uv.Y), 0) {
						t.Fatalf("%s part %d uv[%d] non-finite: %v", preset, pi, i, uv)
					}
				}
			}
			for name := range wantMats {
				if !seenMats[name] {
					t.Fatalf("%s missing material %q", preset, name)
				}
			}
		})
	}
}

func TestBuildMechParametersAndPose(t *testing.T) {
	base := DefaultMeshMechOptions()
	base.Preset = "assault"
	_, repBase, err := BuildMeshMech(base)
	if err != nil {
		t.Fatalf("base assault: %v", err)
	}

	// Custom height scales overall mech height.
	tall := base
	tall.Height = 8.0
	_, repTall, err := BuildMeshMech(tall)
	if err != nil {
		t.Fatalf("tall assault: %v", err)
	}
	if repTall.BoundsMax[1] <= repBase.BoundsMax[1]*1.35 {
		t.Fatalf("expected taller mech: base=%.3f tall=%.3f", repBase.BoundsMax[1], repTall.BoundsMax[1])
	}

	// TorsoWidth expands X span.
	wide := base
	wide.TorsoWidth = 1.6
	_, repWide, err := BuildMeshMech(wide)
	if err != nil {
		t.Fatalf("wide assault: %v", err)
	}
	baseSpanX := repBase.BoundsMax[0] - repBase.BoundsMin[0]
	wideSpanX := repWide.BoundsMax[0] - repWide.BoundsMin[0]
	if wideSpanX <= baseSpanX*1.15 {
		t.Fatalf("expected wider torso span: base=%.3f wide=%.3f", baseSpanX, wideSpanX)
	}

	// LegLength increases vertical height.
	longLegs := base
	longLegs.LegLength = 1.4
	_, repLegs, err := BuildMeshMech(longLegs)
	if err != nil {
		t.Fatalf("long legs assault: %v", err)
	}
	if repLegs.BoundsMax[1] <= repBase.BoundsMax[1]*1.10 {
		t.Fatalf("expected taller bounds with longer legs: base=%.3f long=%.3f", repBase.BoundsMax[1], repLegs.BoundsMax[1])
	}

	// WeaponScale expands forward Z reach.
	bigGuns := base
	bigGuns.WeaponScale = 1.6
	_, repGuns, err := BuildMeshMech(bigGuns)
	if err != nil {
		t.Fatalf("big guns assault: %v", err)
	}
	if repGuns.BoundsMax[2] <= repBase.BoundsMax[2]*1.10 {
		t.Fatalf("expected longer forward reach with larger weapons: base=%.3f big=%.3f", repBase.BoundsMax[2], repGuns.BoundsMax[2])
	}

	// TorsoYaw rotates upper body and shifts bounding box footprint.
	yawed := base
	yawed.TorsoYaw = 45.0
	_, repYaw, err := BuildMeshMech(yawed)
	if err != nil {
		t.Fatalf("yawed assault: %v", err)
	}
	if math.Abs(repYaw.BoundsMax[0]-repBase.BoundsMax[0]) < 1e-2 &&
		math.Abs(repYaw.BoundsMax[2]-repBase.BoundsMax[2]) < 1e-2 {
		t.Fatalf("expected torso yaw to alter bounds: base=%v/%v yaw=%v/%v",
			repBase.BoundsMin, repBase.BoundsMax, repYaw.BoundsMin, repYaw.BoundsMax)
	}

	// Higher segments increases triangle count.
	coarse := base
	coarse.Segments = 8
	_, repCoarse, err := BuildMeshMech(coarse)
	if err != nil {
		t.Fatalf("coarse assault: %v", err)
	}
	fine := base
	fine.Segments = 32
	_, repFine, err := BuildMeshMech(fine)
	if err != nil {
		t.Fatalf("fine assault: %v", err)
	}
	if repFine.Triangles <= repCoarse.Triangles {
		t.Fatalf("expected more segments to yield more triangles: seg32=%d seg8=%d", repFine.Triangles, repCoarse.Triangles)
	}
}

func TestBuildMechDeterminismAndGLBRoundTrip(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "mech_a.glb")
	outB := filepath.Join(dir, "mech_b.glb")
	outC := filepath.Join(dir, "mech_c.glb")

	opts := DefaultMeshMechOptions()
	opts.Preset = "siege"
	opts.TorsoYaw = -22.5
	opts.ArmorColor = "#5c6654"
	opts.FrameColor = "#22262b"
	opts.VisorColor = "#33e5ff"
	opts.AccentColor = "#d9822b"
	opts.Seed = 42

	repA, err := WriteMeshMechGLB(outA, opts)
	if err != nil {
		t.Fatalf("WriteMeshMechGLB A: %v", err)
	}
	repB, err := WriteMeshMechGLB(outB, opts)
	if err != nil {
		t.Fatalf("WriteMeshMechGLB B: %v", err)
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

	optsDiff := opts
	optsDiff.Seed = 99
	if _, err := WriteMeshMechGLB(outC, optsDiff); err != nil {
		t.Fatalf("WriteMeshMechGLB C: %v", err)
	}
	bytesC, err := os.ReadFile(outC)
	if err != nil {
		t.Fatalf("read C: %v", err)
	}
	if bytes.Equal(bytesA, bytesC) {
		t.Fatalf("expected different seed to produce distinct GLB bytes")
	}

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

func TestBuildMechValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		mod  func(*MeshMechOptions)
	}{
		{"bad preset", func(o *MeshMechOptions) { o.Preset = "titan" }},
		{"neg height", func(o *MeshMechOptions) { o.Height = -1 }},
		{"nan height", func(o *MeshMechOptions) { o.Height = math.NaN() }},
		{"inf height", func(o *MeshMechOptions) { o.Height = math.Inf(1) }},
		{"low torso width", func(o *MeshMechOptions) { o.TorsoWidth = 0.2 }},
		{"high torso width", func(o *MeshMechOptions) { o.TorsoWidth = 3.0 }},
		{"low leg length", func(o *MeshMechOptions) { o.LegLength = 0.1 }},
		{"high arm length", func(o *MeshMechOptions) { o.ArmLength = 4.0 }},
		{"nan torso yaw", func(o *MeshMechOptions) { o.TorsoYaw = math.NaN() }},
		{"low weapon scale", func(o *MeshMechOptions) { o.WeaponScale = 0.1 }},
		{"high weapon scale", func(o *MeshMechOptions) { o.WeaponScale = 3.0 }},
		{"low segments", func(o *MeshMechOptions) { o.Segments = 7 }},
		{"high segments", func(o *MeshMechOptions) { o.Segments = 49 }},
		{"bad armor color", func(o *MeshMechOptions) { o.ArmorColor = "olive" }},
		{"bad frame color", func(o *MeshMechOptions) { o.FrameColor = "#12345" }},
		{"bad visor color", func(o *MeshMechOptions) { o.VisorColor = "zzz" }},
		{"bad accent color", func(o *MeshMechOptions) { o.AccentColor = "#gggggg" }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultMeshMechOptions()
			tc.mod(&opts)
			if _, _, err := BuildMeshMech(opts); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}

	if _, err := WriteMeshMechGLB("   ", DefaultMeshMechOptions()); err == nil {
		t.Fatalf("expected error for blank output path")
	}
}
