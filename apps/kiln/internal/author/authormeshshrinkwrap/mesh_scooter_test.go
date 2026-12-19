package authormeshshrinkwrap

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

func TestBuildScooterAllPresets(t *testing.T) {
	presets := []string{"vespa", "electric", "delivery", "trike", "cyberpunk"}
	for _, preset := range presets {
		t.Run(preset, func(t *testing.T) {
			opts := DefaultMeshScooterOptions()
			opts.Preset = preset
			built, rep, err := BuildMeshScooter(opts)
			if err != nil {
				t.Fatalf("BuildMeshScooter(%s): %v", preset, err)
			}
			if rep.Preset != preset {
				t.Fatalf("got preset %q, want %q", rep.Preset, preset)
			}
			if rep.Submeshes != 6 || len(built.Drawables) != 1 || len(built.Drawables[0].Parts) != 6 {
				t.Fatalf("expected 6 PBR submeshes for %s, got %d", preset, rep.Submeshes)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 {
				t.Fatalf("empty geometry for %s: verts=%d tris=%d", preset, rep.Vertices, rep.Triangles)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-4 {
				t.Fatalf("%s not grounded at Y=0: boundsMin=%v", preset, rep.BoundsMin)
			}
			if rep.BoundsMax[1] < opts.Height*0.85 || rep.BoundsMax[1] > opts.Height*1.25 {
				t.Fatalf("%s height out of expected range: boundsMax.Y=%v, target=%v", preset, rep.BoundsMax[1], opts.Height)
			}

			emissiveParts := 0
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
				if part.Material.Emissive != (math3d.Vec3{}) {
					emissiveParts++
				}
			}
			if emissiveParts < 2 {
				t.Fatalf("%s expected at least 2 emissive light submeshes, got %d", preset, emissiveParts)
			}
		})
	}
}

func TestBuildScooterOptionsAndSteering(t *testing.T) {
	// CargoBox adds geometry to vespa.
	base := DefaultMeshScooterOptions()
	base.Preset = "vespa"
	base.CargoBox = false
	_, repBase, err := BuildMeshScooter(base)
	if err != nil {
		t.Fatalf("base vespa: %v", err)
	}

	withBox := base
	withBox.CargoBox = true
	_, repBox, err := BuildMeshScooter(withBox)
	if err != nil {
		t.Fatalf("vespa with cargo box: %v", err)
	}
	if repBox.Vertices <= repBase.Vertices || repBox.Triangles <= repBase.Triangles {
		t.Fatalf("expected cargoBox to add geometry: with=(%d,%d) without=(%d,%d)",
			repBox.Vertices, repBox.Triangles, repBase.Vertices, repBase.Triangles)
	}
	if !repBox.CargoBox {
		t.Fatalf("expected report CargoBox=true")
	}

	// Steering keeps ground contact at Y=0 and changes front geometry.
	steered := base
	steered.SteerAngle = 28.0
	_, repSteered, err := BuildMeshScooter(steered)
	if err != nil {
		t.Fatalf("steered vespa: %v", err)
	}
	if math.Abs(repSteered.BoundsMin[1]) > 1e-4 {
		t.Fatalf("steered vespa not grounded at Y=0: boundsMin=%v", repSteered.BoundsMin)
	}
	if repSteered.BoundsMin == repBase.BoundsMin && repSteered.BoundsMax == repBase.BoundsMax {
		t.Fatalf("expected steering angle to alter bounds: base=(%v,%v) steered=(%v,%v)",
			repBase.BoundsMin, repBase.BoundsMax, repSteered.BoundsMin, repSteered.BoundsMax)
	}

	// Higher segments yield more triangles.
	hi := DefaultMeshScooterOptions()
	hi.Preset = "cyberpunk"
	hi.Segments = 32
	_, repHi, err := BuildMeshScooter(hi)
	if err != nil {
		t.Fatalf("high segs cyberpunk: %v", err)
	}
	lo := hi
	lo.Segments = 10
	_, repLo, err := BuildMeshScooter(lo)
	if err != nil {
		t.Fatalf("low segs cyberpunk: %v", err)
	}
	if repHi.Triangles <= repLo.Triangles {
		t.Fatalf("expected more segments to yield more triangles: seg32=%d seg10=%d",
			repHi.Triangles, repLo.Triangles)
	}
}

func TestBuildScooterDeterminismAndGLBRoundTrip(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "scooter_a.glb")
	outB := filepath.Join(dir, "scooter_b.glb")
	outC := filepath.Join(dir, "scooter_c.glb")

	opts := DefaultMeshScooterOptions()
	opts.Preset = "delivery"
	opts.PaintColor = "#d93829"
	opts.ChromeColor = "#dce2e8"
	opts.TireColor = "#1a1c20"
	opts.SeatColor = "#3a2c24"
	opts.LightColor = "#fff2c6"
	opts.SteerAngle = -15
	opts.Seed = 42

	repA, err := WriteMeshScooterGLB(outA, opts)
	if err != nil {
		t.Fatalf("WriteMeshScooterGLB A: %v", err)
	}
	repB, err := WriteMeshScooterGLB(outB, opts)
	if err != nil {
		t.Fatalf("WriteMeshScooterGLB B: %v", err)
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
	if _, err := WriteMeshScooterGLB(outC, optsDiff); err != nil {
		t.Fatalf("WriteMeshScooterGLB C: %v", err)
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

func TestBuildScooterValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		mod  func(*MeshScooterOptions)
	}{
		{"bad preset", func(o *MeshScooterOptions) { o.Preset = "hoverboard" }},
		{"zero length", func(o *MeshScooterOptions) { o.Length = 0 }},
		{"neg length", func(o *MeshScooterOptions) { o.Length = -1.2 }},
		{"nan length", func(o *MeshScooterOptions) { o.Length = math.NaN() }},
		{"zero width", func(o *MeshScooterOptions) { o.Width = 0 }},
		{"zero height", func(o *MeshScooterOptions) { o.Height = 0 }},
		{"inf height", func(o *MeshScooterOptions) { o.Height = math.Inf(1) }},
		{"zero wheelRadius", func(o *MeshScooterOptions) { o.WheelRadius = 0 }},
		{"huge wheelRadius", func(o *MeshScooterOptions) { o.WheelRadius = 0.9 }},
		{"steer too high", func(o *MeshScooterOptions) { o.SteerAngle = 50 }},
		{"steer too low", func(o *MeshScooterOptions) { o.SteerAngle = -46 }},
		{"low segments", func(o *MeshScooterOptions) { o.Segments = 7 }},
		{"high segments", func(o *MeshScooterOptions) { o.Segments = 65 }},
		{"bad paint color", func(o *MeshScooterOptions) { o.PaintColor = "mint" }},
		{"bad chrome color", func(o *MeshScooterOptions) { o.ChromeColor = "#12345" }},
		{"bad tire color", func(o *MeshScooterOptions) { o.TireColor = "#zzzzzz" }},
		{"bad seat color", func(o *MeshScooterOptions) { o.SeatColor = "tan" }},
		{"bad light color", func(o *MeshScooterOptions) { o.LightColor = "#123" }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultMeshScooterOptions()
			tc.mod(&opts)
			if _, _, err := BuildMeshScooter(opts); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}

	if _, err := WriteMeshScooterGLB("   ", DefaultMeshScooterOptions()); err == nil {
		t.Fatalf("expected error for blank output path")
	}
}
