package authormeshpotion

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestBuildPianoAllPresets(t *testing.T) {
	presets := []string{"grand", "upright", "harpsichord", "electric", "synth"}
	for _, preset := range presets {
		t.Run(preset, func(t *testing.T) {
			opts := DefaultMeshPianoOptions()
			opts.Preset = preset
			built, rep, err := BuildMeshPiano(opts)
			if err != nil {
				t.Fatalf("BuildMeshPiano(%s): %v", preset, err)
			}
			if rep.Preset != preset {
				t.Fatalf("got preset %q, want %q", rep.Preset, preset)
			}
			if rep.Submeshes != 5 || len(built.Drawables) != 1 || len(built.Drawables[0].Parts) != 5 {
				t.Fatalf("expected 5 submeshes for %s, got %d", preset, rep.Submeshes)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 {
				t.Fatalf("empty geometry for %s: verts=%d tris=%d", preset, rep.Vertices, rep.Triangles)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-3 {
				t.Fatalf("%s not grounded at Y=0: boundsMin=%v", preset, rep.BoundsMin)
			}
			if rep.BoundsMax[1] < rep.Height*0.95 {
				t.Fatalf("%s boundsMax.Y=%v unexpectedly low for height=%v", preset, rep.BoundsMax[1], rep.Height)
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

			if preset == "synth" {
				feltMat := built.Drawables[0].Parts[4].Material
				if feltMat.Emissive.X <= 0 && feltMat.Emissive.Y <= 0 && feltMat.Emissive.Z <= 0 {
					t.Fatalf("synth felt/LCD material should be emissive, got %+v", feltMat.Emissive)
				}
			}
		})
	}
}

func TestBuildPianoOptionsEffects(t *testing.T) {
	// Lid angle raises overall height on grand piano.
	closed := DefaultMeshPianoOptions()
	closed.Preset = "grand"
	closed.LidAngle = 0
	_, repClosed, err := BuildMeshPiano(closed)
	if err != nil {
		t.Fatalf("grand closed: %v", err)
	}

	open := closed
	open.LidAngle = 45
	_, repOpen, err := BuildMeshPiano(open)
	if err != nil {
		t.Fatalf("grand open: %v", err)
	}
	if repOpen.BoundsMax[1] <= repClosed.BoundsMax[1]+0.3 {
		t.Fatalf("expected open lid to raise boundsMax.Y: open=%v closed=%v", repOpen.BoundsMax[1], repClosed.BoundsMax[1])
	}

	// Bench toggle adds geometry.
	withBench := DefaultMeshPianoOptions()
	withBench.Preset = "upright"
	withBench.Bench = true
	_, repWithBench, err := BuildMeshPiano(withBench)
	if err != nil {
		t.Fatalf("upright with bench: %v", err)
	}
	noBench := withBench
	noBench.Bench = false
	_, repNoBench, err := BuildMeshPiano(noBench)
	if err != nil {
		t.Fatalf("upright without bench: %v", err)
	}
	if repWithBench.Triangles <= repNoBench.Triangles {
		t.Fatalf("expected bench to add triangles: with=%d without=%d", repWithBench.Triangles, repNoBench.Triangles)
	}

	// More octaves and segments increase triangle count.
	smallOct := DefaultMeshPianoOptions()
	smallOct.Preset = "synth"
	smallOct.Octaves = 3
	smallOct.Segments = 10
	_, repSmall, err := BuildMeshPiano(smallOct)
	if err != nil {
		t.Fatalf("small synth: %v", err)
	}

	largeOct := smallOct
	largeOct.Octaves = 7
	largeOct.Segments = 32
	_, repLarge, err := BuildMeshPiano(largeOct)
	if err != nil {
		t.Fatalf("large synth: %v", err)
	}
	if repLarge.Triangles <= repSmall.Triangles {
		t.Fatalf("expected more octaves/segments to increase triangles: large=%d small=%d", repLarge.Triangles, repSmall.Triangles)
	}
}

func TestBuildPianoDeterminismAndGLBRoundTrip(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "piano_a.glb")
	outB := filepath.Join(dir, "piano_b.glb")
	outC := filepath.Join(dir, "piano_c.glb")

	opts := DefaultMeshPianoOptions()
	opts.Preset = "grand"
	opts.BodyColor = "#101014"
	opts.WhiteKeyColor = "#f5f0e2"
	opts.BlackKeyColor = "#141418"
	opts.BrassColor = "#d8ac44"
	opts.FeltColor = "#991a24"
	opts.Seed = 42

	repA, err := WriteMeshPianoGLB(outA, opts)
	if err != nil {
		t.Fatalf("WriteMeshPianoGLB A: %v", err)
	}
	repB, err := WriteMeshPianoGLB(outB, opts)
	if err != nil {
		t.Fatalf("WriteMeshPianoGLB B: %v", err)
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
	if _, err := WriteMeshPianoGLB(outC, optsDiff); err != nil {
		t.Fatalf("WriteMeshPianoGLB C: %v", err)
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
	if len(g.Materials) != 5 {
		t.Fatalf("expected 5 materials in GLB, got %d", len(g.Materials))
	}
	if len(g.Meshes) == 0 {
		t.Fatalf("expected meshes in GLB, got 0")
	}
}

func TestBuildPianoValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		mod  func(*MeshPianoOptions)
	}{
		{"bad preset", func(o *MeshPianoOptions) { o.Preset = "accordion" }},
		{"neg length", func(o *MeshPianoOptions) { o.Length = -1 }},
		{"nan width", func(o *MeshPianoOptions) { o.Width = math.NaN() }},
		{"inf height", func(o *MeshPianoOptions) { o.Height = math.Inf(1) }},
		{"neg lid angle", func(o *MeshPianoOptions) { o.LidAngle = -5 }},
		{"high lid angle", func(o *MeshPianoOptions) { o.LidAngle = 80 }},
		{"low octaves", func(o *MeshPianoOptions) { o.Octaves = 1 }},
		{"high octaves", func(o *MeshPianoOptions) { o.Octaves = 9 }},
		{"low segments", func(o *MeshPianoOptions) { o.Segments = 7 }},
		{"high segments", func(o *MeshPianoOptions) { o.Segments = 65 }},
		{"bad body color", func(o *MeshPianoOptions) { o.BodyColor = "ebony" }},
		{"bad white key color", func(o *MeshPianoOptions) { o.WhiteKeyColor = "#fff" }},
		{"bad black key color", func(o *MeshPianoOptions) { o.BlackKeyColor = "#zzzzzz" }},
		{"bad brass color", func(o *MeshPianoOptions) { o.BrassColor = "gold" }},
		{"bad felt color", func(o *MeshPianoOptions) { o.FeltColor = "#12345" }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultMeshPianoOptions()
			tc.mod(&opts)
			if _, _, err := BuildMeshPiano(opts); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}

	if _, err := WriteMeshPianoGLB("   ", DefaultMeshPianoOptions()); err == nil {
		t.Fatalf("expected error for blank output path")
	}
}

func TestGrandContourDoesNotDoubleBack(t *testing.T) {
	for _, inset := range []float64{0, 0.04} {
		pts := mpnoGrandContour(-0.76, 0.76, 0.81, -1.1, inset, 24)
		for i, b := range pts {
			a, c := pts[(i+len(pts)-1)%len(pts)], pts[(i+1)%len(pts)]
			ux, uz, vx, vz := b[0]-a[0], b[1]-a[1], c[0]-b[0], c[1]-b[1]
			if cos := (ux*vx + uz*vz) / (math.Hypot(ux, uz) * math.Hypot(vx, vz)); !(cos > -0.9) {
				t.Errorf("inset %g: the outline turns back on itself at point %d, %v", inset, i, b)
			}
		}
	}
}
