package authormeshsplit

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
)

func TestBuildSnowmobileAllPresets(t *testing.T) {
	presets := []string{"sport", "rescue", "military", "vintage", "scifi"}
	for _, preset := range presets {
		t.Run(preset, func(t *testing.T) {
			opts := DefaultMeshSnowmobileOptions()
			opts.Preset = preset
			built, rep, err := BuildMeshSnowmobile(opts)
			if err != nil {
				t.Fatalf("BuildMeshSnowmobile(%s): %v", preset, err)
			}
			if rep.Preset != preset {
				t.Fatalf("got preset %q, want %q", rep.Preset, preset)
			}
			if rep.Submeshes != 6 || len(built.Drawables) != 1 || len(built.Drawables[0].Parts) != 6 {
				t.Fatalf("expected 6 submeshes for %s, got %d", preset, rep.Submeshes)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 {
				t.Fatalf("empty geometry for %s: verts=%d tris=%d", preset, rep.Vertices, rep.Triangles)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-3 {
				t.Fatalf("%s not grounded at Y=0: boundsMin=%v", preset, rep.BoundsMin)
			}
			if math.Abs(rep.BoundsMax[1]-opts.Height) > 0.05 {
				t.Fatalf("%s height mismatch: boundsMax.Y=%v, want ~%v", preset, rep.BoundsMax[1], opts.Height)
			}

			hasGlass := false
			hasEmissive := false
			for pi, part := range built.Drawables[0].Parts {
				if part.Material.Name == "snowmobile_glass" {
					hasGlass = true
					if part.Material.AlphaMode != render3d.AlphaBlend {
						t.Fatalf("%s glass material expected AlphaBlend, got %v", preset, part.Material.AlphaMode)
					}
				}
				if part.Material.Name == "snowmobile_light" {
					em := part.Material.Emissive
					if em.X+em.Y+em.Z > 0 {
						hasEmissive = true
					}
				}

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
			if !hasGlass {
				t.Fatalf("%s missing snowmobile_glass material", preset)
			}
			if !hasEmissive {
				t.Fatalf("%s missing emissive snowmobile_light material", preset)
			}
		})
	}
}

func TestBuildSnowmobileParameters(t *testing.T) {
	base := DefaultMeshSnowmobileOptions()
	base.Preset = "sport"
	base.Segments = 10
	_, repBase, err := BuildMeshSnowmobile(base)
	if err != nil {
		t.Fatalf("base sport: %v", err)
	}

	dense := base
	dense.Segments = 28
	_, repDense, err := BuildMeshSnowmobile(dense)
	if err != nil {
		t.Fatalf("dense sport: %v", err)
	}
	if repDense.Triangles <= repBase.Triangles {
		t.Fatalf("expected more segments to yield more triangles: seg28=%d seg10=%d", repDense.Triangles, repBase.Triangles)
	}

	steered := base
	steered.SteerAngle = 25.0
	_, repSteered, err := BuildMeshSnowmobile(steered)
	if err != nil {
		t.Fatalf("steered sport: %v", err)
	}
	if repSteered.BoundsMax[0] == repBase.BoundsMax[0] && repSteered.BoundsMin[0] == repBase.BoundsMin[0] {
		t.Fatalf("expected steerAngle=25 to shift lateral ski bounds: base=%v/%v steered=%v/%v",
			repBase.BoundsMin[0], repBase.BoundsMax[0], repSteered.BoundsMin[0], repSteered.BoundsMax[0])
	}

	scaled := base
	scaled.Length = 3.40
	scaled.Width = 1.45
	scaled.Height = 1.50
	scaled.SkiLength = 1.30
	scaled.TrackLength = 1.95
	_, repScaled, err := BuildMeshSnowmobile(scaled)
	if err != nil {
		t.Fatalf("scaled sport: %v", err)
	}
	if repScaled.BoundsMax[1] <= repBase.BoundsMax[1]+0.20 {
		t.Fatalf("expected taller snowmobile: scaled=%v base=%v", repScaled.BoundsMax[1], repBase.BoundsMax[1])
	}
	if (repScaled.BoundsMax[2] - repScaled.BoundsMin[2]) <= (repBase.BoundsMax[2] - repBase.BoundsMin[2]) {
		t.Fatalf("expected longer snowmobile: scaled=%v..%v base=%v..%v",
			repScaled.BoundsMin[2], repScaled.BoundsMax[2], repBase.BoundsMin[2], repBase.BoundsMax[2])
	}
}

func TestBuildSnowmobileDeterminismAndGLB(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "sled_a.glb")
	outB := filepath.Join(dir, "sled_b.glb")
	outC := filepath.Join(dir, "sled_c.glb")

	opts := DefaultMeshSnowmobileOptions()
	opts.Preset = "scifi"
	opts.PaintColor = "#2c3d4f"
	opts.TunnelColor = "#9aa8b4"
	opts.TrackColor = "#14181e"
	opts.SeatColor = "#20242a"
	opts.GlassColor = "#0a1c2a"
	opts.LightColor = "#00f0ff"
	opts.Seed = 17

	repA, err := WriteMeshSnowmobileGLB(outA, opts)
	if err != nil {
		t.Fatalf("WriteMeshSnowmobileGLB A: %v", err)
	}
	repB, err := WriteMeshSnowmobileGLB(outB, opts)
	if err != nil {
		t.Fatalf("WriteMeshSnowmobileGLB B: %v", err)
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
	if _, err := WriteMeshSnowmobileGLB(outC, optsDiff); err != nil {
		t.Fatalf("WriteMeshSnowmobileGLB C: %v", err)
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
	if len(g.Materials) != 6 {
		t.Fatalf("expected 6 materials in GLB, got %d", len(g.Materials))
	}
	if len(g.Meshes) == 0 {
		t.Fatalf("expected meshes in GLB, got 0")
	}
}

func TestBuildSnowmobileValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		mod  func(*MeshSnowmobileOptions)
	}{
		{"bad preset", func(o *MeshSnowmobileOptions) { o.Preset = "dogsled" }},
		{"zero length", func(o *MeshSnowmobileOptions) { o.Length = 0 }},
		{"neg width", func(o *MeshSnowmobileOptions) { o.Width = -1 }},
		{"nan height", func(o *MeshSnowmobileOptions) { o.Height = math.NaN() }},
		{"zero ski length", func(o *MeshSnowmobileOptions) { o.SkiLength = 0 }},
		{"zero track length", func(o *MeshSnowmobileOptions) { o.TrackLength = 0 }},
		{"steer too high", func(o *MeshSnowmobileOptions) { o.SteerAngle = 40 }},
		{"steer too low", func(o *MeshSnowmobileOptions) { o.SteerAngle = -40 }},
		{"low segments", func(o *MeshSnowmobileOptions) { o.Segments = 7 }},
		{"high segments", func(o *MeshSnowmobileOptions) { o.Segments = 49 }},
		{"bad paint color", func(o *MeshSnowmobileOptions) { o.PaintColor = "red" }},
		{"bad light color", func(o *MeshSnowmobileOptions) { o.LightColor = "#12345" }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultMeshSnowmobileOptions()
			tc.mod(&opts)
			if _, _, err := BuildMeshSnowmobile(opts); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}

	if _, err := WriteMeshSnowmobileGLB("   ", DefaultMeshSnowmobileOptions()); err == nil {
		t.Fatalf("expected error for blank output path")
	}
}
