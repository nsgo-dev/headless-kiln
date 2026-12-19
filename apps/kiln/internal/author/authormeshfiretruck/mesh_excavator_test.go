package authormeshfiretruck

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestBuildExcavatorAllPresets(t *testing.T) {
	presets := MeshExcavatorPresets()
	if len(presets) != 5 {
		t.Fatalf("expected 5 excavator presets, got %d: %v", len(presets), presets)
	}

	for _, preset := range presets {
		t.Run(preset, func(t *testing.T) {
			opts := MeshExcavatorOptions{
				Preset:   preset,
				Segments: DefaultMeshExcavatorSegments,
				Seed:     DefaultMeshExcavatorSeed,
			}
			built, rep, err := BuildMeshExcavator(opts)
			if err != nil {
				t.Fatalf("BuildMeshExcavator(%s): %v", preset, err)
			}
			if rep.Preset != preset {
				t.Fatalf("got preset %q, want %q", rep.Preset, preset)
			}
			if rep.Submeshes != 5 || len(built.Drawables) != 1 || len(built.Drawables[0].Parts) != 5 {
				t.Fatalf("expected 5 PBR submeshes for %s, got %d (%v)", preset, rep.Submeshes, rep.Materials)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 {
				t.Fatalf("empty geometry for %s: verts=%d tris=%d", preset, rep.Vertices, rep.Triangles)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-4 {
				t.Fatalf("%s not grounded at Y=0: boundsMin=%v", preset, rep.BoundsMin)
			}
			if rep.BoundsMax[0] <= rep.BoundsMin[0] || rep.BoundsMax[1] <= rep.BoundsMin[1] || rep.BoundsMax[2] <= rep.BoundsMin[2] {
				t.Fatalf("%s degenerate bounds: min=%v max=%v", preset, rep.BoundsMin, rep.BoundsMax)
			}

			for pi, part := range built.Drawables[0].Parts {
				m := part.Mesh
				if len(m.Positions) != len(m.Normals) || len(m.Positions) != len(m.UVs) {
					t.Fatalf("%s part %d mismatched attribute lengths: pos=%d norm=%d uv=%d",
						preset, pi, len(m.Positions), len(m.Normals), len(m.UVs))
				}
				if len(m.Indices)%3 != 0 || len(m.Indices) == 0 {
					t.Fatalf("%s part %d invalid triangle index count %d", preset, pi, len(m.Indices))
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

func TestBuildExcavatorArticulationAndDimensions(t *testing.T) {
	base := DefaultMeshExcavatorOptions()
	_, repBase, err := BuildMeshExcavator(base)
	if err != nil {
		t.Fatalf("base build: %v", err)
	}

	// Raising boom angle should raise overall max Y.
	highBoom := base
	highBoom.BoomAngle = 72
	highBoom.BoomAngleSet = true
	_, repHigh, err := BuildMeshExcavator(highBoom)
	if err != nil {
		t.Fatalf("high boom build: %v", err)
	}
	if repHigh.BoundsMax[1] <= repBase.BoundsMax[1] {
		t.Fatalf("expected raised boom to increase BoundsMax.Y: high=%.3f base=%.3f", repHigh.BoundsMax[1], repBase.BoundsMax[1])
	}

	// Rotating cabYaw by 90 degrees should swing the arm laterally along +X.
	yawed := base
	yawed.CabYaw = 90
	_, repYaw, err := BuildMeshExcavator(yawed)
	if err != nil {
		t.Fatalf("yawed build: %v", err)
	}
	if repYaw.BoundsMax[0] <= repBase.BoundsMax[0]+0.5 {
		t.Fatalf("expected 90deg cabYaw to extend BoundsMax.X: yaw=%.3f base=%.3f", repYaw.BoundsMax[0], repBase.BoundsMax[0])
	}

	// Increasing segments should increase triangle count.
	coarse := base
	coarse.Segments = 8
	_, repCoarse, err := BuildMeshExcavator(coarse)
	if err != nil {
		t.Fatalf("coarse build: %v", err)
	}
	fine := base
	fine.Segments = 32
	_, repFine, err := BuildMeshExcavator(fine)
	if err != nil {
		t.Fatalf("fine build: %v", err)
	}
	if repFine.Triangles <= repCoarse.Triangles {
		t.Fatalf("expected more segments to yield more triangles: seg32=%d seg8=%d", repFine.Triangles, repCoarse.Triangles)
	}

	// Larger custom dimensions should expand bounds.
	large := base
	large.Length = 6.5
	large.Width = 4.0
	large.Height = 4.5
	_, repLarge, err := BuildMeshExcavator(large)
	if err != nil {
		t.Fatalf("large build: %v", err)
	}
	if repLarge.BoundsMax[0]-repLarge.BoundsMin[0] <= repBase.BoundsMax[0]-repBase.BoundsMin[0] {
		t.Fatalf("expected larger width to widen bounds: large=%v base=%v", repLarge.BoundsMax, repBase.BoundsMax)
	}
}

func TestBuildExcavatorDeterminismAndGLBRoundTrip(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "exc_a.glb")
	outB := filepath.Join(dir, "exc_b.glb")
	outC := filepath.Join(dir, "exc_c.glb")

	opts := DefaultMeshExcavatorOptions()
	opts.Preset = "mining"
	opts.Length = 0
	opts.Width = 0
	opts.Height = 0
	opts.BoomAngle = 40
	opts.BoomAngleSet = true
	opts.CabYaw = 25
	opts.PaintColor = "#e09a12"
	opts.TrackColor = "#202428"
	opts.SteelColor = "#d4dae0"
	opts.GlassColor = "#1a3040"
	opts.LightColor = "#ffaa1a"
	opts.Seed = 42

	repA, err := WriteMeshExcavatorGLB(outA, opts)
	if err != nil {
		t.Fatalf("WriteMeshExcavatorGLB A: %v", err)
	}
	repB, err := WriteMeshExcavatorGLB(outB, opts)
	if err != nil {
		t.Fatalf("WriteMeshExcavatorGLB B: %v", err)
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

	// Different seed produces distinct deterministic geometry.
	optsDiff := opts
	optsDiff.Seed = 1337
	if _, err := WriteMeshExcavatorGLB(outC, optsDiff); err != nil {
		t.Fatalf("WriteMeshExcavatorGLB C: %v", err)
	}
	bytesC, err := os.ReadFile(outC)
	if err != nil {
		t.Fatalf("read C: %v", err)
	}
	if bytes.Equal(bytesA, bytesC) {
		t.Fatalf("expected different seed to produce distinct GLB bytes")
	}

	// Verify GLB round-trips cleanly through gltf.Load with all 5 materials.
	g, err := gltf.Load(bytesA, nil)
	if err != nil {
		t.Fatalf("gltf.Load failed: %v", err)
	}
	if len(g.Materials) != 5 {
		t.Fatalf("expected 5 materials in GLB, got %d", len(g.Materials))
	}
	if len(g.Meshes) == 0 {
		t.Fatalf("expected meshes in GLB, got 0")
	}
}

func TestBuildExcavatorValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		mod  func(*MeshExcavatorOptions)
	}{
		{"bad preset", func(o *MeshExcavatorOptions) { o.Preset = "bulldozer" }},
		{"neg length", func(o *MeshExcavatorOptions) { o.Length = -1 }},
		{"tiny width", func(o *MeshExcavatorOptions) { o.Width = 0.1 }},
		{"huge height", func(o *MeshExcavatorOptions) { o.Height = 99 }},
		{"nan length", func(o *MeshExcavatorOptions) { o.Length = math.NaN() }},
		{"inf width", func(o *MeshExcavatorOptions) { o.Width = math.Inf(1) }},
		{"low boom angle", func(o *MeshExcavatorOptions) { o.BoomAngle = -45; o.BoomAngleSet = true }},
		{"high boom angle", func(o *MeshExcavatorOptions) { o.BoomAngle = 100; o.BoomAngleSet = true }},
		{"low stick angle", func(o *MeshExcavatorOptions) { o.StickAngle = -180; o.StickAngleSet = true }},
		{"high bucket angle", func(o *MeshExcavatorOptions) { o.BucketAngle = 90; o.BucketAngleSet = true }},
		{"out of range cab yaw", func(o *MeshExcavatorOptions) { o.CabYaw = 400 }},
		{"low segments", func(o *MeshExcavatorOptions) { o.Segments = 5 }},
		{"high segments", func(o *MeshExcavatorOptions) { o.Segments = 64 }},
		{"bad paint color", func(o *MeshExcavatorOptions) { o.PaintColor = "yellow" }},
		{"bad track color", func(o *MeshExcavatorOptions) { o.TrackColor = "#12345" }},
		{"bad steel color", func(o *MeshExcavatorOptions) { o.SteelColor = "#zzzzzz" }},
		{"bad glass color", func(o *MeshExcavatorOptions) { o.GlassColor = "#12" }},
		{"bad light color", func(o *MeshExcavatorOptions) { o.LightColor = "amber" }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultMeshExcavatorOptions()
			tc.mod(&opts)
			if _, _, err := BuildMeshExcavator(opts); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}

	if _, err := WriteMeshExcavatorGLB("   ", DefaultMeshExcavatorOptions()); err == nil {
		t.Fatalf("expected error for blank output path")
	}
}
