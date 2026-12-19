package authormeshbathtub

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestBuildAmbulanceAllPresets(t *testing.T) {
	presets := []string{"box", "van", "military", "vintage", "cyberpunk"}
	for _, preset := range presets {
		t.Run(preset, func(t *testing.T) {
			opts := DefaultMeshAmbulanceOptions()
			opts.Preset = preset
			built, rep, err := BuildMeshAmbulance(opts)
			if err != nil {
				t.Fatalf("BuildMeshAmbulance(%s): %v", preset, err)
			}
			if rep.Preset != preset {
				t.Fatalf("got preset %q, want %q", rep.Preset, preset)
			}
			if rep.Submeshes < 7 || len(built.Drawables) != 1 || len(built.Drawables[0].Parts) != rep.Submeshes {
				t.Fatalf("expected >=7 multi-material submeshes for %s, got %d", preset, rep.Submeshes)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 {
				t.Fatalf("empty geometry for %s: verts=%d tris=%d", preset, rep.Vertices, rep.Triangles)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-4 {
				t.Fatalf("%s not grounded at Y=0: boundsMin=%v", preset, rep.BoundsMin)
			}
			if rep.BoundsMax[1] <= 0.5*opts.Height {
				t.Fatalf("%s unexpectedly short: boundsMax.Y=%v, height=%v", preset, rep.BoundsMax[1], opts.Height)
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

func TestBuildAmbulanceDoorOpenAndGeometryParams(t *testing.T) {
	// Opening rear doors on box ambulance extends rear Z bound.
	closedOpts := DefaultMeshAmbulanceOptions()
	closedOpts.Preset = "box"
	closedOpts.DoorOpen = 0.0
	_, repClosed, err := BuildMeshAmbulance(closedOpts)
	if err != nil {
		t.Fatalf("closed box: %v", err)
	}

	openOpts := closedOpts
	openOpts.DoorOpen = 0.85
	_, repOpen, err := BuildMeshAmbulance(openOpts)
	if err != nil {
		t.Fatalf("open box: %v", err)
	}
	if repOpen.BoundsMin[2] >= repClosed.BoundsMin[2]-0.1 {
		t.Fatalf("expected open rear doors to extend -Z bound: closed=%v open=%v", repClosed.BoundsMin[2], repOpen.BoundsMin[2])
	}

	// Cyberpunk rear drop-ramp lowers and extends -Z bound when opened.
	cpClosed := DefaultMeshAmbulanceOptions()
	cpClosed.Preset = "cyberpunk"
	cpClosed.DoorOpen = 0.0
	_, repCPClosed, err := BuildMeshAmbulance(cpClosed)
	if err != nil {
		t.Fatalf("closed cyberpunk: %v", err)
	}
	cpOpen := cpClosed
	cpOpen.DoorOpen = 1.0
	_, repCPOpen, err := BuildMeshAmbulance(cpOpen)
	if err != nil {
		t.Fatalf("open cyberpunk: %v", err)
	}
	if repCPOpen.BoundsMin[2] >= repCPClosed.BoundsMin[2]-0.2 {
		t.Fatalf("expected lowered cyberpunk ramp to extend -Z bound: closed=%v open=%v", repCPClosed.BoundsMin[2], repCPOpen.BoundsMin[2])
	}

	// Higher segments yield more triangles.
	fine := DefaultMeshAmbulanceOptions()
	fine.Preset = "military"
	fine.Segments = 32
	_, repFine, err := BuildMeshAmbulance(fine)
	if err != nil {
		t.Fatalf("fine military: %v", err)
	}
	coarse := fine
	coarse.Segments = 10
	_, repCoarse, err := BuildMeshAmbulance(coarse)
	if err != nil {
		t.Fatalf("coarse military: %v", err)
	}
	if repFine.Triangles <= repCoarse.Triangles {
		t.Fatalf("expected more segments to yield more triangles: seg32=%d seg10=%d", repFine.Triangles, repCoarse.Triangles)
	}
}

func TestBuildAmbulanceDeterminismAndGLBRoundTrip(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "amb_a.glb")
	outB := filepath.Join(dir, "amb_b.glb")
	outC := filepath.Join(dir, "amb_c.glb")

	opts := DefaultMeshAmbulanceOptions()
	opts.Preset = "van"
	opts.PaintColor = "#f0e230"
	opts.StripeColor = "#1ca849"
	opts.CrossColor = "#128036"
	opts.TireColor = "#1a1c20"
	opts.LightColor = "#1e70ff"
	opts.Seed = 42

	repA, err := WriteMeshAmbulanceGLB(outA, opts)
	if err != nil {
		t.Fatalf("WriteMeshAmbulanceGLB A: %v", err)
	}
	repB, err := WriteMeshAmbulanceGLB(outB, opts)
	if err != nil {
		t.Fatalf("WriteMeshAmbulanceGLB B: %v", err)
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
	if _, err := WriteMeshAmbulanceGLB(outC, optsDiff); err != nil {
		t.Fatalf("WriteMeshAmbulanceGLB C: %v", err)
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
	if len(g.Materials) != repA.Submeshes {
		t.Fatalf("expected %d materials in GLB, got %d", repA.Submeshes, len(g.Materials))
	}
	if len(g.Meshes) == 0 {
		t.Fatalf("expected meshes in GLB, got 0")
	}
}

func TestBuildAmbulanceValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		mod  func(*MeshAmbulanceOptions)
	}{
		{"bad preset", func(o *MeshAmbulanceOptions) { o.Preset = "spaceship" }},
		{"zero length", func(o *MeshAmbulanceOptions) { o.Length = 0 }},
		{"neg length", func(o *MeshAmbulanceOptions) { o.Length = -2 }},
		{"nan length", func(o *MeshAmbulanceOptions) { o.Length = math.NaN() }},
		{"zero width", func(o *MeshAmbulanceOptions) { o.Width = 0 }},
		{"zero height", func(o *MeshAmbulanceOptions) { o.Height = 0 }},
		{"neg door open", func(o *MeshAmbulanceOptions) { o.DoorOpen = -0.1 }},
		{"high door open", func(o *MeshAmbulanceOptions) { o.DoorOpen = 1.2 }},
		{"zero wheel radius", func(o *MeshAmbulanceOptions) { o.WheelRadius = 0 }},
		{"low segments", func(o *MeshAmbulanceOptions) { o.Segments = 7 }},
		{"high segments", func(o *MeshAmbulanceOptions) { o.Segments = 65 }},
		{"bad paint color", func(o *MeshAmbulanceOptions) { o.PaintColor = "white" }},
		{"bad stripe color", func(o *MeshAmbulanceOptions) { o.StripeColor = "#12345" }},
		{"bad cross color", func(o *MeshAmbulanceOptions) { o.CrossColor = "zzzzzz" }},
		{"bad tire color", func(o *MeshAmbulanceOptions) { o.TireColor = "#12" }},
		{"bad light color", func(o *MeshAmbulanceOptions) { o.LightColor = "#gggggg" }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultMeshAmbulanceOptions()
			tc.mod(&opts)
			if _, _, err := BuildMeshAmbulance(opts); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}

	if _, err := WriteMeshAmbulanceGLB("   ", DefaultMeshAmbulanceOptions()); err == nil {
		t.Fatalf("expected error for blank output path")
	}
}
