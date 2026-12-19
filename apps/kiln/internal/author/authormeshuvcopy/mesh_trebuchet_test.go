package authormeshuvcopy

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestBuildTrebuchetAllPresets(t *testing.T) {
	presets := []string{"counterweight", "warwolf", "traction", "rampart", "arcane"}
	for _, preset := range presets {
		t.Run(preset, func(t *testing.T) {
			opts := DefaultMeshTrebuchetOptions()
			opts.Preset = preset
			built, rep, err := BuildMeshTrebuchet(opts)
			if err != nil {
				t.Fatalf("BuildMeshTrebuchet(%s): %v", preset, err)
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
			if rep.BoundsMax[1] <= 2.0 {
				t.Fatalf("%s unexpectedly short: boundsMax=%v", preset, rep.BoundsMax)
			}

			if preset == "arcane" {
				crystalMat := built.Drawables[0].Parts[2].Material
				if crystalMat.Emissive.X <= 0 && crystalMat.Emissive.Y <= 0 && crystalMat.Emissive.Z <= 0 {
					t.Fatalf("expected arcane crystal material to have emissive glow, got %+v", crystalMat.Emissive)
				}
			}

			for pi, part := range built.Drawables[0].Parts {
				m := part.Mesh
				if len(m.Positions) != len(m.Normals) || len(m.Positions) != len(m.UVs) {
					t.Fatalf("%s part %d mismatched attribute lengths: pos=%d norm=%d uv=%d",
						preset, pi, len(m.Positions), len(m.Normals), len(m.UVs))
				}
				if len(m.Indices)%3 != 0 || len(m.Indices) == 0 {
					t.Fatalf("%s part %d invalid index count %d", preset, pi, len(m.Indices))
				}
				for i, idx := range m.Indices {
					if int(idx) >= len(m.Positions) {
						t.Fatalf("%s part %d index[%d]=%d out of range %d", preset, pi, i, idx, len(m.Positions))
					}
				}
				for i, p := range m.Positions {
					if !mtrebIsFinite(float64(p.X)) || !mtrebIsFinite(float64(p.Y)) || !mtrebIsFinite(float64(p.Z)) {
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
					if !mtrebIsFinite(float64(uv.X)) || !mtrebIsFinite(float64(uv.Y)) {
						t.Fatalf("%s part %d uv[%d] non-finite: %v", preset, pi, i, uv)
					}
				}
			}
		})
	}
}

func TestBuildTrebuchetParameters(t *testing.T) {
	// Higher armAngle raises the throwing arm tip higher.
	lowArm := DefaultMeshTrebuchetOptions()
	lowArm.ArmAngle = 0
	_, repLow, err := BuildMeshTrebuchet(lowArm)
	if err != nil {
		t.Fatalf("low arm: %v", err)
	}
	highArm := lowArm
	highArm.ArmAngle = 60
	_, repHigh, err := BuildMeshTrebuchet(highArm)
	if err != nil {
		t.Fatalf("high arm: %v", err)
	}
	if repHigh.BoundsMax[1] <= repLow.BoundsMax[1] {
		t.Fatalf("expected arm-angle=60 to reach higher than 0: high=%v low=%v", repHigh.BoundsMax[1], repLow.BoundsMax[1])
	}

	// Larger wheelRadius on warwolf increases chassis clearance / width.
	smallWheel := DefaultMeshTrebuchetOptions()
	smallWheel.Preset = "warwolf"
	smallWheel.WheelRadius = 0.35
	_, repSmallW, err := BuildMeshTrebuchet(smallWheel)
	if err != nil {
		t.Fatalf("small wheel: %v", err)
	}
	bigWheel := smallWheel
	bigWheel.WheelRadius = 0.95
	_, repBigW, err := BuildMeshTrebuchet(bigWheel)
	if err != nil {
		t.Fatalf("big wheel: %v", err)
	}
	if repBigW.BoundsMax[1] <= repSmallW.BoundsMax[1] {
		t.Fatalf("expected larger warwolf wheel-radius to raise overall height: big=%v small=%v", repBigW.BoundsMax[1], repSmallW.BoundsMax[1])
	}

	// Higher segments increases triangle count.
	coarse := DefaultMeshTrebuchetOptions()
	coarse.Segments = 8
	_, repCoarse, err := BuildMeshTrebuchet(coarse)
	if err != nil {
		t.Fatalf("coarse: %v", err)
	}
	fine := coarse
	fine.Segments = 28
	_, repFine, err := BuildMeshTrebuchet(fine)
	if err != nil {
		t.Fatalf("fine: %v", err)
	}
	if repFine.Triangles <= repCoarse.Triangles {
		t.Fatalf("expected more segments to yield more triangles: seg28=%d seg8=%d", repFine.Triangles, repCoarse.Triangles)
	}
}

func TestBuildTrebuchetDeterminismAndGLBRoundTrip(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "treb_a.glb")
	outB := filepath.Join(dir, "treb_b.glb")
	outC := filepath.Join(dir, "treb_c.glb")

	opts := DefaultMeshTrebuchetOptions()
	opts.Preset = "warwolf"
	opts.WoodColor = "#5a3d24"
	opts.IronColor = "#2e3338"
	opts.StoneColor = "#7c7972"
	opts.RopeColor = "#b89f6f"
	opts.Seed = 42

	repA, err := WriteMeshTrebuchetGLB(outA, opts)
	if err != nil {
		t.Fatalf("WriteMeshTrebuchetGLB A: %v", err)
	}
	repB, err := WriteMeshTrebuchetGLB(outB, opts)
	if err != nil {
		t.Fatalf("WriteMeshTrebuchetGLB B: %v", err)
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
	if _, err := WriteMeshTrebuchetGLB(outC, optsDiff); err != nil {
		t.Fatalf("WriteMeshTrebuchetGLB C: %v", err)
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

func TestBuildTrebuchetValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		mod  func(*MeshTrebuchetOptions)
	}{
		{"bad preset", func(o *MeshTrebuchetOptions) { o.Preset = "ballista" }},
		{"low length", func(o *MeshTrebuchetOptions) { o.Length = 0.5 }},
		{"high length", func(o *MeshTrebuchetOptions) { o.Length = 50 }},
		{"nan length", func(o *MeshTrebuchetOptions) { o.Length = math.NaN() }},
		{"low width", func(o *MeshTrebuchetOptions) { o.Width = 0.2 }},
		{"high width", func(o *MeshTrebuchetOptions) { o.Width = 30 }},
		{"low height", func(o *MeshTrebuchetOptions) { o.Height = 0.5 }},
		{"inf height", func(o *MeshTrebuchetOptions) { o.Height = math.Inf(1) }},
		{"low arm angle", func(o *MeshTrebuchetOptions) { o.ArmAngle = -50 }},
		{"high arm angle", func(o *MeshTrebuchetOptions) { o.ArmAngle = 80 }},
		{"low wheel radius", func(o *MeshTrebuchetOptions) { o.WheelRadius = 0.05 }},
		{"high wheel radius", func(o *MeshTrebuchetOptions) { o.WheelRadius = 3.0 }},
		{"low segments", func(o *MeshTrebuchetOptions) { o.Segments = 5 }},
		{"high segments", func(o *MeshTrebuchetOptions) { o.Segments = 49 }},
		{"bad wood color", func(o *MeshTrebuchetOptions) { o.WoodColor = "oak" }},
		{"bad iron color", func(o *MeshTrebuchetOptions) { o.IronColor = "#12345" }},
		{"bad stone color", func(o *MeshTrebuchetOptions) { o.StoneColor = "gray" }},
		{"bad rope color", func(o *MeshTrebuchetOptions) { o.RopeColor = "#zzzzzz" }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultMeshTrebuchetOptions()
			tc.mod(&opts)
			if _, _, err := BuildMeshTrebuchet(opts); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}

	if _, err := WriteMeshTrebuchetGLB("   ", DefaultMeshTrebuchetOptions()); err == nil {
		t.Fatalf("expected error for blank output path")
	}
}
