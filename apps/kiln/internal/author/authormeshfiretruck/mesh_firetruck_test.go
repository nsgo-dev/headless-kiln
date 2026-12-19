package authormeshfiretruck

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

func TestBuildFiretruckAllPresets(t *testing.T) {
	presets := MeshFiretruckPresets()
	if len(presets) != 5 {
		t.Fatalf("expected 5 presets, got %d", len(presets))
	}

	for _, preset := range presets {
		t.Run(preset, func(t *testing.T) {
			opts := DefaultMeshFiretruckOptions()
			opts.Preset = preset
			built, rep, err := BuildMeshFiretruck(opts)
			if err != nil {
				t.Fatalf("BuildMeshFiretruck(%s): %v", preset, err)
			}
			if rep.Preset != preset {
				t.Fatalf("got preset %q, want %q", rep.Preset, preset)
			}
			if len(built.Drawables) != 1 {
				t.Fatalf("expected 1 drawable for %s, got %d", preset, len(built.Drawables))
			}
			wantMinSub := 7
			if preset == "vintage" {
				wantMinSub = 8
			}
			if rep.Submeshes < wantMinSub || len(built.Drawables[0].Parts) != rep.Submeshes {
				t.Fatalf("%s: expected >= %d submeshes, got %d (parts=%d)", preset, wantMinSub, rep.Submeshes, len(built.Drawables[0].Parts))
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 {
				t.Fatalf("%s: empty geometry verts=%d tris=%d", preset, rep.Vertices, rep.Triangles)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-3 {
				t.Fatalf("%s not grounded at Y=0: boundsMin=%v", preset, rep.BoundsMin)
			}
			if rep.BoundsMax[1] < rep.Height*0.95 {
				t.Fatalf("%s height too small: boundsMax.Y=%v, expected >= %.2f", preset, rep.BoundsMax[1], rep.Height*0.95)
			}

			emissiveCount := 0
			for pi, part := range built.Drawables[0].Parts {
				m := part.Mesh
				if part.Material.Emissive != (math3d.Vec3{}) {
					emissiveCount++
				}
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
			if emissiveCount < 2 {
				t.Fatalf("%s: expected >= 2 emissive light materials, got %d", preset, emissiveCount)
			}
		})
	}
}

func TestBuildFiretruckArticulationAndDimensions(t *testing.T) {
	stowed := DefaultMeshFiretruckOptions()
	stowed.Preset = "ladder"
	stowed.LadderAngle = 5
	stowed.LadderExtend = 0.0
	stowed.LadderYaw = 0
	_, repStowed, err := BuildMeshFiretruck(stowed)
	if err != nil {
		t.Fatalf("stowed ladder: %v", err)
	}

	elevated := stowed
	elevated.LadderAngle = 55
	elevated.LadderExtend = 0.9
	elevated.LadderYaw = 35
	_, repElev, err := BuildMeshFiretruck(elevated)
	if err != nil {
		t.Fatalf("elevated ladder: %v", err)
	}
	if repElev.BoundsMax[1] <= repStowed.BoundsMax[1]+3.0 {
		t.Fatalf("expected elevated & extended aerial ladder to reach significantly higher: stowed=%.2f elevated=%.2f",
			repStowed.BoundsMax[1], repElev.BoundsMax[1])
	}
	if repElev.BoundsMax[0] <= repStowed.BoundsMax[0]+1.0 {
		t.Fatalf("expected yawed aerial ladder to extend in +X: stowed=%.2f elevated=%.2f",
			repStowed.BoundsMax[0], repElev.BoundsMax[0])
	}

	coarse := DefaultMeshFiretruckOptions()
	coarse.Preset = "airport"
	coarse.Segments = 10
	_, repCoarse, err := BuildMeshFiretruck(coarse)
	if err != nil {
		t.Fatalf("coarse airport: %v", err)
	}
	fine := coarse
	fine.Segments = 32
	_, repFine, err := BuildMeshFiretruck(fine)
	if err != nil {
		t.Fatalf("fine airport: %v", err)
	}
	if repFine.Triangles <= repCoarse.Triangles {
		t.Fatalf("expected more segments to yield more triangles: seg32=%d seg10=%d",
			repFine.Triangles, repCoarse.Triangles)
	}
}

func TestBuildFiretruckDeterminismAndGLBRoundTrip(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "truck_a.glb")
	outB := filepath.Join(dir, "truck_b.glb")
	outC := filepath.Join(dir, "truck_c.glb")

	opts := DefaultMeshFiretruckOptions()
	opts.Preset = "pumper"
	opts.PaintColor = "#d92218"
	opts.StripeColor = "#f5d742"
	opts.ChromeColor = "#dce2e8"
	opts.TireColor = "#1a1c20"
	opts.LightColor = "#ff2020"
	opts.Seed = 42

	repA, err := WriteMeshFiretruckGLB(outA, opts)
	if err != nil {
		t.Fatalf("WriteMeshFiretruckGLB A: %v", err)
	}
	repB, err := WriteMeshFiretruckGLB(outB, opts)
	if err != nil {
		t.Fatalf("WriteMeshFiretruckGLB B: %v", err)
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
	if repA.Vertices != repB.Vertices || repA.Triangles != repB.Triangles || repA.Bytes != len(bytesA) {
		t.Fatalf("report mismatch between identical runs: %+v vs %+v", repA, repB)
	}

	optsDiff := opts
	optsDiff.Seed = 99
	if _, err := WriteMeshFiretruckGLB(outC, optsDiff); err != nil {
		t.Fatalf("WriteMeshFiretruckGLB C: %v", err)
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
	if len(g.Materials) != repA.Submeshes {
		t.Fatalf("expected %d materials in GLB, got %d", repA.Submeshes, len(g.Materials))
	}
	if len(g.Meshes) == 0 {
		t.Fatalf("expected meshes in GLB, got 0")
	}
}

func TestBuildFiretruckValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		mod  func(*MeshFiretruckOptions)
	}{
		{"bad preset", func(o *MeshFiretruckOptions) { o.Preset = "ambulance" }},
		{"neg length", func(o *MeshFiretruckOptions) { o.Length = -1 }},
		{"nan length", func(o *MeshFiretruckOptions) { o.Length = math.NaN() }},
		{"neg width", func(o *MeshFiretruckOptions) { o.Width = -2 }},
		{"inf height", func(o *MeshFiretruckOptions) { o.Height = math.Inf(1) }},
		{"low ladder angle", func(o *MeshFiretruckOptions) { o.LadderAngle = -5 }},
		{"high ladder angle", func(o *MeshFiretruckOptions) { o.LadderAngle = 85 }},
		{"low ladder extend", func(o *MeshFiretruckOptions) { o.LadderExtend = -0.1 }},
		{"high ladder extend", func(o *MeshFiretruckOptions) { o.LadderExtend = 1.2 }},
		{"low ladder yaw", func(o *MeshFiretruckOptions) { o.LadderYaw = -181 }},
		{"high ladder yaw", func(o *MeshFiretruckOptions) { o.LadderYaw = 181 }},
		{"low segments", func(o *MeshFiretruckOptions) { o.Segments = 7 }},
		{"high segments", func(o *MeshFiretruckOptions) { o.Segments = 49 }},
		{"bad paint color", func(o *MeshFiretruckOptions) { o.PaintColor = "red" }},
		{"bad stripe color", func(o *MeshFiretruckOptions) { o.StripeColor = "#12345" }},
		{"bad chrome color", func(o *MeshFiretruckOptions) { o.ChromeColor = "silver" }},
		{"bad tire color", func(o *MeshFiretruckOptions) { o.TireColor = "#zzzzzz" }},
		{"bad light color", func(o *MeshFiretruckOptions) { o.LightColor = "#12" }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultMeshFiretruckOptions()
			tc.mod(&opts)
			if _, _, err := BuildMeshFiretruck(opts); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}

	if _, err := WriteMeshFiretruckGLB("   ", DefaultMeshFiretruckOptions()); err == nil {
		t.Fatalf("expected error for blank output path")
	}
}
