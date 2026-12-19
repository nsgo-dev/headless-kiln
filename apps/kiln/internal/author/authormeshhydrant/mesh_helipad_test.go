package authormeshhydrant

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestBuildHelipadAllPresets(t *testing.T) {
	presets := []string{"rooftop", "offshore", "hospital", "military", "scifi"}
	for _, preset := range presets {
		t.Run(preset, func(t *testing.T) {
			opts := DefaultMeshHelipadOptions()
			opts.Preset = preset
			built, rep, err := BuildMeshHelipad(opts)
			if err != nil {
				t.Fatalf("BuildMeshHelipad(%s): %v", preset, err)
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
			if math.Abs(rep.BoundsMin[1]) > 1e-4 {
				t.Fatalf("%s not grounded at Y=0: boundsMin=%v", preset, rep.BoundsMin)
			}
			if rep.BoundsMax[1] <= opts.DeckHeight {
				t.Fatalf("%s expected geometry above deckHeight=%v, got boundsMax=%v", preset, opts.DeckHeight, rep.BoundsMax)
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

func TestBuildHelipadOptionsAndToggles(t *testing.T) {
	base := DefaultMeshHelipadOptions()
	base.Preset = "rooftop"
	_, repFull, err := BuildMeshHelipad(base)
	if err != nil {
		t.Fatalf("full rooftop: %v", err)
	}

	noNet := base
	noNet.SafetyNet = false
	_, repNoNet, err := BuildMeshHelipad(noNet)
	if err != nil {
		t.Fatalf("no safety net: %v", err)
	}
	if repFull.Triangles <= repNoNet.Triangles {
		t.Fatalf("expected safety-net to add geometry: full=%d noNet=%d", repFull.Triangles, repNoNet.Triangles)
	}

	noWindsock := base
	noWindsock.Windsock = false
	_, repNoSock, err := BuildMeshHelipad(noWindsock)
	if err != nil {
		t.Fatalf("no windsock: %v", err)
	}
	if repFull.Triangles <= repNoSock.Triangles {
		t.Fatalf("expected windsock to add geometry: full=%d noSock=%d", repFull.Triangles, repNoSock.Triangles)
	}

	noLights := base
	noLights.LightCount = 0
	noLights.Windsock = false
	_, repNoLights, err := BuildMeshHelipad(noLights)
	if err != nil {
		t.Fatalf("no lights/windsock: %v", err)
	}
	if repNoLights.Submeshes != 3 {
		t.Fatalf("expected 3 submeshes when lightCount=0 and windsock=false on rooftop, got %d", repNoLights.Submeshes)
	}

	hiSeg := DefaultMeshHelipadOptions()
	hiSeg.Preset = "hospital"
	hiSeg.Segments = 36
	hiSeg.Radius = 10.0
	hiSeg.DeckHeight = 3.2
	_, repHi, err := BuildMeshHelipad(hiSeg)
	if err != nil {
		t.Fatalf("high-segment hospital: %v", err)
	}

	loSeg := hiSeg
	loSeg.Segments = 12
	_, repLo, err := BuildMeshHelipad(loSeg)
	if err != nil {
		t.Fatalf("low-segment hospital: %v", err)
	}
	if repHi.Triangles <= repLo.Triangles {
		t.Fatalf("expected higher segments to yield more triangles: hi=%d lo=%d", repHi.Triangles, repLo.Triangles)
	}
}

func TestBuildHelipadDeterminismAndGLBRoundTrip(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "helipad_a.glb")
	outB := filepath.Join(dir, "helipad_b.glb")
	outC := filepath.Join(dir, "helipad_c.glb")

	opts := DefaultMeshHelipadOptions()
	opts.Preset = "scifi"
	opts.DeckColor = "#2a313b"
	opts.MarkingColor = "#f0a020"
	opts.SteelColor = "#586270"
	opts.LightColor = "#1ce8ff"
	opts.Seed = 42

	repA, err := WriteMeshHelipadGLB(outA, opts)
	if err != nil {
		t.Fatalf("WriteMeshHelipadGLB A: %v", err)
	}
	repB, err := WriteMeshHelipadGLB(outB, opts)
	if err != nil {
		t.Fatalf("WriteMeshHelipadGLB B: %v", err)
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
	if _, err := WriteMeshHelipadGLB(outC, optsDiff); err != nil {
		t.Fatalf("WriteMeshHelipadGLB C: %v", err)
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

func TestBuildHelipadValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		mod  func(*MeshHelipadOptions)
	}{
		{"bad preset", func(o *MeshHelipadOptions) { o.Preset = "suborbital" }},
		{"zero radius", func(o *MeshHelipadOptions) { o.Radius = 0 }},
		{"neg radius", func(o *MeshHelipadOptions) { o.Radius = -4 }},
		{"nan radius", func(o *MeshHelipadOptions) { o.Radius = math.NaN() }},
		{"inf radius", func(o *MeshHelipadOptions) { o.Radius = math.Inf(1) }},
		{"zero deck height", func(o *MeshHelipadOptions) { o.DeckHeight = 0 }},
		{"neg deck height", func(o *MeshHelipadOptions) { o.DeckHeight = -1 }},
		{"neg lights", func(o *MeshHelipadOptions) { o.LightCount = -1 }},
		{"too many lights", func(o *MeshHelipadOptions) { o.LightCount = 65 }},
		{"low segments", func(o *MeshHelipadOptions) { o.Segments = 5 }},
		{"high segments", func(o *MeshHelipadOptions) { o.Segments = 65 }},
		{"bad deck color", func(o *MeshHelipadOptions) { o.DeckColor = "gray" }},
		{"bad marking color", func(o *MeshHelipadOptions) { o.MarkingColor = "#12345" }},
		{"bad steel color", func(o *MeshHelipadOptions) { o.SteelColor = "#zzzzzz" }},
		{"bad light color", func(o *MeshHelipadOptions) { o.LightColor = "#12" }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultMeshHelipadOptions()
			tc.mod(&opts)
			if _, _, err := BuildMeshHelipad(opts); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}

	if _, err := WriteMeshHelipadGLB("   ", DefaultMeshHelipadOptions()); err == nil {
		t.Fatalf("expected error for blank output path")
	}
}
