package authormeshglobe

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestBuildGarbageAllPresets(t *testing.T) {
	presets := []string{"rearloader", "frontloader", "recycling", "sweeper", "rolloff"}
	for _, preset := range presets {
		t.Run(preset, func(t *testing.T) {
			opts := DefaultMeshGarbageOptions()
			opts.Preset = preset
			built, rep, err := BuildMeshGarbage(opts)
			if err != nil {
				t.Fatalf("BuildMeshGarbage(%s): %v", preset, err)
			}
			if rep.Preset != preset {
				t.Fatalf("got preset %q, want %q", rep.Preset, preset)
			}
			if rep.Submeshes != 7 || len(built.Drawables) != 1 || len(built.Drawables[0].Parts) != 7 {
				t.Fatalf("expected 7 multi-material submeshes for %s, got %d", preset, rep.Submeshes)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 {
				t.Fatalf("empty geometry for %s: verts=%d tris=%d", preset, rep.Vertices, rep.Triangles)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-4 {
				t.Fatalf("%s not grounded at Y=0: boundsMin=%v", preset, rep.BoundsMin)
			}
			if rep.BoundsMax[1] <= opts.WheelRadius*2.0 {
				t.Fatalf("%s unexpectedly flat: boundsMax=%v", preset, rep.BoundsMax)
			}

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
		})
	}
}

func TestBuildGarbageArticulationAndOptions(t *testing.T) {
	// Opening tailgate on rearloader changes geometry bounds.
	closed := DefaultMeshGarbageOptions()
	closed.Preset = "rearloader"
	closed.TailgateAngle = 0
	_, repClosed, err := BuildMeshGarbage(closed)
	if err != nil {
		t.Fatalf("rearloader closed: %v", err)
	}

	opened := closed
	opened.TailgateAngle = 55
	_, repOpen, err := BuildMeshGarbage(opened)
	if err != nil {
		t.Fatalf("rearloader open: %v", err)
	}
	if repOpen.BoundsMax[1] <= repClosed.BoundsMax[1]+0.05 {
		t.Fatalf("expected opened tailgate to raise max Y: closed=%v open=%v", repClosed.BoundsMax[1], repOpen.BoundsMax[1])
	}

	// Raising frontloader fork arms changes bounds.
	lowArm := DefaultMeshGarbageOptions()
	lowArm.Preset = "frontloader"
	lowArm.ArmAngle = 0
	_, repLowArm, err := BuildMeshGarbage(lowArm)
	if err != nil {
		t.Fatalf("frontloader low arm: %v", err)
	}
	highArm := lowArm
	highArm.ArmAngle = 75
	_, repHighArm, err := BuildMeshGarbage(highArm)
	if err != nil {
		t.Fatalf("frontloader high arm: %v", err)
	}
	if repHighArm.BoundsMax[1] <= repLowArm.BoundsMax[1]+0.1 {
		t.Fatalf("expected raised fork arms to increase max Y: low=%v high=%v", repLowArm.BoundsMax[1], repHighArm.BoundsMax[1])
	}

	// Higher segments yields more triangles.
	fine := DefaultMeshGarbageOptions()
	fine.Preset = "sweeper"
	fine.Segments = 32
	_, repFine, err := BuildMeshGarbage(fine)
	if err != nil {
		t.Fatalf("sweeper fine: %v", err)
	}
	coarse := fine
	coarse.Segments = 10
	_, repCoarse, err := BuildMeshGarbage(coarse)
	if err != nil {
		t.Fatalf("sweeper coarse: %v", err)
	}
	if repFine.Triangles <= repCoarse.Triangles {
		t.Fatalf("expected more segments to yield more triangles: seg32=%d seg10=%d", repFine.Triangles, repCoarse.Triangles)
	}
}

func TestBuildGarbageDeterminismAndGLBRoundTrip(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "garbage_a.glb")
	outB := filepath.Join(dir, "garbage_b.glb")
	outC := filepath.Join(dir, "garbage_c.glb")

	opts := DefaultMeshGarbageOptions()
	opts.Preset = "rolloff"
	opts.TailgateAngle = 25
	opts.ArmAngle = 30
	opts.CabColor = "#e08a1e"
	opts.BodyColor = "#2f4f68"
	opts.SteelColor = "#333940"
	opts.TireColor = "#181a1d"
	opts.GlassColor = "#162634"
	opts.LightColor = "#ffaa14"
	opts.Seed = 42

	repA, err := WriteMeshGarbageGLB(outA, opts)
	if err != nil {
		t.Fatalf("WriteMeshGarbageGLB A: %v", err)
	}
	repB, err := WriteMeshGarbageGLB(outB, opts)
	if err != nil {
		t.Fatalf("WriteMeshGarbageGLB B: %v", err)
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
	if _, err := WriteMeshGarbageGLB(outC, optsDiff); err != nil {
		t.Fatalf("WriteMeshGarbageGLB C: %v", err)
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
	if len(g.Materials) != 7 {
		t.Fatalf("expected 7 materials in GLB, got %d", len(g.Materials))
	}
	if len(g.Meshes) == 0 {
		t.Fatalf("expected meshes in GLB, got 0")
	}
}

func TestBuildGarbageValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		mod  func(*MeshGarbageOptions)
	}{
		{"bad preset", func(o *MeshGarbageOptions) { o.Preset = "bulldozer" }},
		{"zero length", func(o *MeshGarbageOptions) { o.Length = 0 }},
		{"neg width", func(o *MeshGarbageOptions) { o.Width = -2 }},
		{"nan height", func(o *MeshGarbageOptions) { o.Height = math.NaN() }},
		{"low tailgate", func(o *MeshGarbageOptions) { o.TailgateAngle = -1 }},
		{"high tailgate", func(o *MeshGarbageOptions) { o.TailgateAngle = 80 }},
		{"low arm", func(o *MeshGarbageOptions) { o.ArmAngle = -35 }},
		{"high arm", func(o *MeshGarbageOptions) { o.ArmAngle = 125 }},
		{"zero wheel radius", func(o *MeshGarbageOptions) { o.WheelRadius = 0 }},
		{"oversized wheel radius", func(o *MeshGarbageOptions) { o.WheelRadius = 2.0 }},
		{"low segments", func(o *MeshGarbageOptions) { o.Segments = 7 }},
		{"high segments", func(o *MeshGarbageOptions) { o.Segments = 65 }},
		{"bad cab color", func(o *MeshGarbageOptions) { o.CabColor = "green" }},
		{"bad body color", func(o *MeshGarbageOptions) { o.BodyColor = "#12345" }},
		{"bad steel color", func(o *MeshGarbageOptions) { o.SteelColor = "#zzzzzz" }},
		{"bad tire color", func(o *MeshGarbageOptions) { o.TireColor = "black" }},
		{"bad glass color", func(o *MeshGarbageOptions) { o.GlassColor = "#12" }},
		{"bad light color", func(o *MeshGarbageOptions) { o.LightColor = "amber" }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultMeshGarbageOptions()
			tc.mod(&opts)
			if _, _, err := BuildMeshGarbage(opts); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}

	if _, err := WriteMeshGarbageGLB("   ", DefaultMeshGarbageOptions()); err == nil {
		t.Fatalf("expected error for blank output path")
	}
}
