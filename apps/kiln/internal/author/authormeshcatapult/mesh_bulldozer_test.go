package authormeshcatapult

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestBuildBulldozerAllPresets(t *testing.T) {
	presets := MeshBulldozerPresets()
	if len(presets) != 5 {
		t.Fatalf("expected 5 presets, got %d (%v)", len(presets), presets)
	}

	for _, preset := range presets {
		t.Run(preset, func(t *testing.T) {
			opts := MeshBulldozerOptions{
				Preset:   preset,
				Ripper:   true,
				Segments: 16,
				Seed:     1,
			}
			built, rep, err := BuildMeshBulldozer(opts)
			if err != nil {
				t.Fatalf("BuildMeshBulldozer(%s): %v", preset, err)
			}
			if rep.Preset != preset {
				t.Fatalf("got preset %q, want %q", rep.Preset, preset)
			}
			if rep.Submeshes != 6 || len(built.Drawables) != 1 || len(built.Drawables[0].Parts) != 6 {
				t.Fatalf("expected 6 submeshes for %s, got %d (%v)", preset, rep.Submeshes, rep.Materials)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 {
				t.Fatalf("empty geometry for %s: verts=%d tris=%d", preset, rep.Vertices, rep.Triangles)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-4 {
				t.Fatalf("%s not grounded at Y=0: boundsMin=%v", preset, rep.BoundsMin)
			}
			if rep.BoundsMax[1] <= 1.0 {
				t.Fatalf("%s unexpectedly short: boundsMax=%v", preset, rep.BoundsMax)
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

func TestBuildBulldozerOptionsAndVariations(t *testing.T) {
	// Ripper toggle adds geometry.
	withRipper := DefaultMeshBulldozerOptions()
	withRipper.Preset = "mining"
	withRipper.Length = 0
	withRipper.Width = 0
	withRipper.Height = 0
	withRipper.BladeWidth = 0
	withRipper.BladeHeight = 0
	withRipper.Ripper = true
	_, repWith, err := BuildMeshBulldozer(withRipper)
	if err != nil {
		t.Fatalf("mining with ripper: %v", err)
	}

	noRipper := withRipper
	noRipper.Ripper = false
	_, repNo, err := BuildMeshBulldozer(noRipper)
	if err != nil {
		t.Fatalf("mining without ripper: %v", err)
	}
	if repWith.Vertices <= repNo.Vertices || repWith.Triangles <= repNo.Triangles {
		t.Fatalf("expected ripper to add geometry: with=(%d,%d) without=(%d,%d)",
			repWith.Vertices, repWith.Triangles, repNo.Vertices, repNo.Triangles)
	}

	// Wider custom blade increases X bounds.
	narrow := DefaultMeshBulldozerOptions()
	narrow.BladeWidth = 3.2
	_, repNarrow, err := BuildMeshBulldozer(narrow)
	if err != nil {
		t.Fatalf("narrow blade: %v", err)
	}
	wide := narrow
	wide.BladeWidth = 5.4
	_, repWide, err := BuildMeshBulldozer(wide)
	if err != nil {
		t.Fatalf("wide blade: %v", err)
	}
	narrowSpan := repNarrow.BoundsMax[0] - repNarrow.BoundsMin[0]
	wideSpan := repWide.BoundsMax[0] - repWide.BoundsMin[0]
	if wideSpan <= narrowSpan+1.5 {
		t.Fatalf("expected wider blade to expand X span: narrow=%.2f wide=%.2f", narrowSpan, wideSpan)
	}

	// Blade lift keeps vehicle grounded at Y = 0 and changes geometry.
	dir := t.TempDir()
	lowPath := filepath.Join(dir, "low.glb")
	highPath := filepath.Join(dir, "high.glb")
	lowOpts := DefaultMeshBulldozerOptions()
	lowOpts.BladeLift = 0
	if _, err := WriteMeshBulldozerGLB(lowPath, lowOpts); err != nil {
		t.Fatalf("write low: %v", err)
	}
	highOpts := lowOpts
	highOpts.BladeLift = 0.75
	repHigh, err := WriteMeshBulldozerGLB(highPath, highOpts)
	if err != nil {
		t.Fatalf("write high: %v", err)
	}
	if math.Abs(repHigh.BoundsMin[1]) > 1e-4 {
		t.Fatalf("lifted blade bulldozer not grounded: min=%v", repHigh.BoundsMin)
	}
	lowBytes, _ := os.ReadFile(lowPath)
	highBytes, _ := os.ReadFile(highPath)
	if bytes.Equal(lowBytes, highBytes) {
		t.Fatalf("expected blade-lift to alter GLB output")
	}

	// Higher segments yield more triangles.
	coarse := DefaultMeshBulldozerOptions()
	coarse.Preset = "wheeled"
	coarse.Segments = 8
	_, repCoarse, err := BuildMeshBulldozer(coarse)
	if err != nil {
		t.Fatalf("coarse wheeled: %v", err)
	}
	fine := coarse
	fine.Segments = 32
	_, repFine, err := BuildMeshBulldozer(fine)
	if err != nil {
		t.Fatalf("fine wheeled: %v", err)
	}
	if repFine.Triangles <= repCoarse.Triangles {
		t.Fatalf("expected more segments to yield more triangles: seg32=%d seg8=%d",
			repFine.Triangles, repCoarse.Triangles)
	}
}

func TestBuildBulldozerDeterminismAndGLBRoundTrip(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "dozer_a.glb")
	outB := filepath.Join(dir, "dozer_b.glb")
	outC := filepath.Join(dir, "dozer_c.glb")

	opts := DefaultMeshBulldozerOptions()
	opts.Preset = "wasteland"
	opts.PaintColor = "#7a3b22"
	opts.TrackColor = "#221e1c"
	opts.SteelColor = "#5a4940"
	opts.GlassColor = "#405550"
	opts.LightColor = "#ff6611"
	opts.Seed = 42

	repA, err := WriteMeshBulldozerGLB(outA, opts)
	if err != nil {
		t.Fatalf("WriteMeshBulldozerGLB A: %v", err)
	}
	repB, err := WriteMeshBulldozerGLB(outB, opts)
	if err != nil {
		t.Fatalf("WriteMeshBulldozerGLB B: %v", err)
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
	optsDiff.Seed = 99
	if _, err := WriteMeshBulldozerGLB(outC, optsDiff); err != nil {
		t.Fatalf("WriteMeshBulldozerGLB C: %v", err)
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
	if len(g.Materials) != 6 {
		t.Fatalf("expected 6 materials in GLB, got %d", len(g.Materials))
	}
	if len(g.Meshes) == 0 {
		t.Fatalf("expected meshes in GLB, got 0")
	}
}

func TestBuildBulldozerValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		mod  func(*MeshBulldozerOptions)
	}{
		{"bad preset", func(o *MeshBulldozerOptions) { o.Preset = "submarine" }},
		{"neg length", func(o *MeshBulldozerOptions) { o.Length = -1 }},
		{"nan width", func(o *MeshBulldozerOptions) { o.Width = math.NaN() }},
		{"inf height", func(o *MeshBulldozerOptions) { o.Height = math.Inf(1) }},
		{"tiny blade width", func(o *MeshBulldozerOptions) { o.BladeWidth = 0.1 }},
		{"huge blade height", func(o *MeshBulldozerOptions) { o.BladeHeight = 99 }},
		{"neg blade lift", func(o *MeshBulldozerOptions) { o.BladeLift = -0.1 }},
		{"excess blade lift", func(o *MeshBulldozerOptions) { o.BladeLift = 5.0 }},
		{"low segments", func(o *MeshBulldozerOptions) { o.Segments = 7 }},
		{"high segments", func(o *MeshBulldozerOptions) { o.Segments = 49 }},
		{"bad paint color", func(o *MeshBulldozerOptions) { o.PaintColor = "yellow" }},
		{"bad track color", func(o *MeshBulldozerOptions) { o.TrackColor = "#12345" }},
		{"bad steel color", func(o *MeshBulldozerOptions) { o.SteelColor = "#zzzzzz" }},
		{"bad glass color", func(o *MeshBulldozerOptions) { o.GlassColor = "nope" }},
		{"bad light color", func(o *MeshBulldozerOptions) { o.LightColor = "#12" }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultMeshBulldozerOptions()
			tc.mod(&opts)
			if _, _, err := BuildMeshBulldozer(opts); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}

	if _, err := WriteMeshBulldozerGLB("   ", DefaultMeshBulldozerOptions()); err == nil {
		t.Fatalf("expected error for blank output path")
	}
}
