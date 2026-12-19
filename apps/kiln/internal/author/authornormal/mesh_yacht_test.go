package authornormal

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestBuildYachtAllPresets(t *testing.T) {
	presets := []string{"superyacht", "sport", "sailing", "runabout", "catamaran"}
	for _, preset := range presets {
		t.Run(preset, func(t *testing.T) {
			opts := DefaultMeshYachtOptions()
			opts.Preset = preset
			built, rep, err := BuildMeshYacht(opts)
			if err != nil {
				t.Fatalf("BuildMeshYacht(%s): %v", preset, err)
			}
			if rep.Preset != preset {
				t.Fatalf("got preset %q, want %q", rep.Preset, preset)
			}
			if rep.Submeshes < 5 || len(built.Drawables) != 1 || len(built.Drawables[0].Parts) != rep.Submeshes {
				t.Fatalf("expected >= 5 submeshes for %s, got %d", preset, rep.Submeshes)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 {
				t.Fatalf("empty geometry for %s: verts=%d tris=%d", preset, rep.Vertices, rep.Triangles)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-4 {
				t.Fatalf("%s not grounded at Y=0: boundsMin=%v", preset, rep.BoundsMin)
			}
			if rep.BoundsMax[1] <= 0 {
				t.Fatalf("%s invalid height bounds: boundsMax=%v", preset, rep.BoundsMax)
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

func TestBuildYachtOptionsAndSailsToggle(t *testing.T) {
	sailsOn := true
	sailsOff := false

	withSails := DefaultMeshYachtOptions()
	withSails.Preset = "sailing"
	withSails.Sails = &sailsOn
	_, repWith, err := BuildMeshYacht(withSails)
	if err != nil {
		t.Fatalf("sailing with sails: %v", err)
	}

	noSails := withSails
	noSails.Sails = &sailsOff
	_, repNo, err := BuildMeshYacht(noSails)
	if err != nil {
		t.Fatalf("sailing without sails: %v", err)
	}
	if !repWith.Sails || repNo.Sails {
		t.Fatalf("unexpected sails flags: with=%t without=%t", repWith.Sails, repNo.Sails)
	}
	if repWith.Triangles <= repNo.Triangles {
		t.Fatalf("expected sails to add triangles: with=%d without=%d", repWith.Triangles, repNo.Triangles)
	}

	// Multi-deck superyacht customization.
	fiveDeck := DefaultMeshYachtOptions()
	fiveDeck.Preset = "superyacht"
	fiveDeck.Length = 64.0
	fiveDeck.Beam = 12.0
	fiveDeck.Height = 16.0
	fiveDeck.Decks = 5
	fiveDeck.MastHeight = 8.0
	fiveDeck.Segments = 32
	_, repFive, err := BuildMeshYacht(fiveDeck)
	if err != nil {
		t.Fatalf("5-deck superyacht: %v", err)
	}
	if repFive.Decks != 5 || repFive.Length != 64.0 || repFive.Beam != 12.0 {
		t.Fatalf("unexpected custom report: %+v", repFive)
	}
}

func TestBuildYachtDeterministicGLB(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "yacht_a.glb")
	outB := filepath.Join(dir, "yacht_b.glb")

	opts := DefaultMeshYachtOptions()
	opts.Preset = "catamaran"
	opts.Seed = 42
	opts.HullColor = "#f0f4f8"
	opts.DeckColor = "#b8824a"
	opts.GlassColor = "#0b1624"
	opts.TrimColor = "#dce2e8"
	opts.AccentColor = "#24d0ee"

	repA, err := WriteMeshYachtGLB(outA, opts)
	if err != nil {
		t.Fatalf("WriteMeshYachtGLB A: %v", err)
	}
	repB, err := WriteMeshYachtGLB(outB, opts)
	if err != nil {
		t.Fatalf("WriteMeshYachtGLB B: %v", err)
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
		t.Fatalf("expected deterministic GLB output, lengths %d vs %d", len(bytesA), len(bytesB))
	}
	if repA.Vertices != repB.Vertices || repA.Triangles != repB.Triangles {
		t.Fatalf("report mismatch: %+v vs %+v", repA, repB)
	}

	g, err := gltf.Load(bytesA, nil)
	if err != nil {
		t.Fatalf("gltf.Load failed: %v", err)
	}
	if len(g.Materials) < 5 {
		t.Fatalf("expected >= 5 PBR materials in GLB, got %d", len(g.Materials))
	}
}

func TestBuildYachtValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		edit func(*MeshYachtOptions)
	}{
		{"bad preset", func(o *MeshYachtOptions) { o.Preset = "submarine" }},
		{"negative length", func(o *MeshYachtOptions) { o.Length = -10 }},
		{"nan beam", func(o *MeshYachtOptions) { o.Beam = math.NaN() }},
		{"negative height", func(o *MeshYachtOptions) { o.Height = -2 }},
		{"decks too high", func(o *MeshYachtOptions) { o.Decks = 9 }},
		{"negative mast", func(o *MeshYachtOptions) { o.MastHeight = -1 }},
		{"segments too low", func(o *MeshYachtOptions) { o.Segments = 4 }},
		{"segments too high", func(o *MeshYachtOptions) { o.Segments = 128 }},
		{"bad hull color", func(o *MeshYachtOptions) { o.HullColor = "white" }},
		{"bad deck color", func(o *MeshYachtOptions) { o.DeckColor = "#12345" }},
		{"bad glass color", func(o *MeshYachtOptions) { o.GlassColor = "#zzzzzz" }},
		{"bad trim color", func(o *MeshYachtOptions) { o.TrimColor = "nope" }},
		{"bad accent color", func(o *MeshYachtOptions) { o.AccentColor = "#1234567" }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultMeshYachtOptions()
			tc.edit(&opts)
			if _, _, err := BuildMeshYacht(opts); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}
}
