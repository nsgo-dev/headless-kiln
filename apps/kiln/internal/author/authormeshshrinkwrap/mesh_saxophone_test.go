package authormeshshrinkwrap

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestBuildSaxophoneAllPresets(t *testing.T) {
	presets := []struct {
		name        string
		wantSubmesh int
	}{
		{"alto", 6},
		{"tenor", 6},
		{"baritone", 6},
		{"soprano", 6},
		{"stage", 7},
	}

	heights := make(map[string]float64, len(presets))
	widthsX := make(map[string]float64, len(presets))

	for _, tc := range presets {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultMeshSaxophoneOptions()
			opts.Preset = tc.name
			built, rep, err := BuildMeshSaxophone(opts)
			if err != nil {
				t.Fatalf("BuildMeshSaxophone(%s): %v", tc.name, err)
			}
			if rep.Preset != tc.name {
				t.Fatalf("got preset %q, want %q", rep.Preset, tc.name)
			}
			if rep.Submeshes != tc.wantSubmesh || len(built.Drawables) != 1 || len(built.Drawables[0].Parts) != tc.wantSubmesh {
				t.Fatalf("expected %d submeshes for %s, got %d", tc.wantSubmesh, tc.name, rep.Submeshes)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 {
				t.Fatalf("empty geometry for %s: verts=%d tris=%d", tc.name, rep.Vertices, rep.Triangles)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-4 {
				t.Fatalf("%s not grounded at Y=0: boundsMin=%v", tc.name, rep.BoundsMin)
			}
			heights[tc.name] = rep.BoundsMax[1] - rep.BoundsMin[1]
			widthsX[tc.name] = rep.BoundsMax[0] - rep.BoundsMin[0]

			for pi, part := range built.Drawables[0].Parts {
				m := part.Mesh
				if len(m.Positions) != len(m.Normals) || len(m.Positions) != len(m.UVs) {
					t.Fatalf("%s part %d mismatched attribute lengths: pos=%d norm=%d uv=%d",
						tc.name, pi, len(m.Positions), len(m.Normals), len(m.UVs))
				}
				if len(m.Indices)%3 != 0 {
					t.Fatalf("%s part %d non-triangle index count %d", tc.name, pi, len(m.Indices))
				}
				for i, idx := range m.Indices {
					if int(idx) >= len(m.Positions) {
						t.Fatalf("%s part %d index[%d]=%d out of range %d", tc.name, pi, i, idx, len(m.Positions))
					}
				}
				for i, n := range m.Normals {
					l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
					if math.IsNaN(l) || math.Abs(l-1.0) > 1e-3 {
						t.Fatalf("%s part %d normal[%d] not unit length: len=%v (%v)", tc.name, pi, i, l, n)
					}
				}
				for i, uv := range m.UVs {
					if math.IsNaN(float64(uv.X)) || math.IsInf(float64(uv.X), 0) ||
						math.IsNaN(float64(uv.Y)) || math.IsInf(float64(uv.Y), 0) {
						t.Fatalf("%s part %d uv[%d] non-finite: %v", tc.name, pi, i, uv)
					}
				}
			}
		})
	}

	if heights["baritone"] <= heights["tenor"] || heights["tenor"] <= heights["alto"] {
		t.Fatalf("expected baritone > tenor > alto height, got alto=%.3f tenor=%.3f baritone=%.3f",
			heights["alto"], heights["tenor"], heights["baritone"])
	}
	if widthsX["soprano"] >= widthsX["alto"] {
		t.Fatalf("expected straight soprano to be narrower than curved alto: soprano=%.3f alto=%.3f",
			widthsX["soprano"], widthsX["alto"])
	}
}

func TestBuildSaxophoneOptions(t *testing.T) {
	base := DefaultMeshSaxophoneOptions()
	base.Preset = "alto"
	_, repBase, err := BuildMeshSaxophone(base)
	if err != nil {
		t.Fatalf("base alto: %v", err)
	}

	// Disabling keys removes pearl submesh and reduces triangle count.
	noKeys := base
	noKeys.Keys = false
	_, repNoKeys, err := BuildMeshSaxophone(noKeys)
	if err != nil {
		t.Fatalf("no keys: %v", err)
	}
	if repNoKeys.Triangles >= repBase.Triangles || repNoKeys.Submeshes >= repBase.Submeshes {
		t.Fatalf("expected disabling keys to reduce geometry and submeshes: base=(%d,%d) noKeys=(%d,%d)",
			repBase.Triangles, repBase.Submeshes, repNoKeys.Triangles, repNoKeys.Submeshes)
	}

	// Disabling stand removes stand submesh and reduces triangle count.
	noStand := base
	noStand.Stand = false
	_, repNoStand, err := BuildMeshSaxophone(noStand)
	if err != nil {
		t.Fatalf("no stand: %v", err)
	}
	if repNoStand.Triangles >= repBase.Triangles || repNoStand.Submeshes >= repBase.Submeshes {
		t.Fatalf("expected disabling stand to reduce geometry and submeshes: base=(%d,%d) noStand=(%d,%d)",
			repBase.Triangles, repBase.Submeshes, repNoStand.Triangles, repNoStand.Submeshes)
	}
	if math.Abs(repNoStand.BoundsMin[1]) > 1e-4 {
		t.Fatalf("no-stand alto not grounded at Y=0: boundsMin=%v", repNoStand.BoundsMin)
	}

	// Scale multiplier doubles overall height.
	scaled := base
	scaled.Scale = 2.0
	_, repScaled, err := BuildMeshSaxophone(scaled)
	if err != nil {
		t.Fatalf("scaled alto: %v", err)
	}
	hBase := repBase.BoundsMax[1] - repBase.BoundsMin[1]
	hScaled := repScaled.BoundsMax[1] - repScaled.BoundsMin[1]
	if math.Abs(hScaled-2.0*hBase) > 1e-3 {
		t.Fatalf("scale=2 height mismatch: got %.4f, want %.4f", hScaled, 2.0*hBase)
	}

	// Bell radius expands bell width.
	wideBell := noStand
	wideBell.BellRadius = 1.45
	_, repWide, err := BuildMeshSaxophone(wideBell)
	if err != nil {
		t.Fatalf("wide bell: %v", err)
	}
	if repWide.BoundsMax[0] <= repNoStand.BoundsMax[0] {
		t.Fatalf("expected larger bell-radius to widen +X bound: wide=%v base=%v", repWide.BoundsMax[0], repNoStand.BoundsMax[0])
	}

	// Higher segments produce more triangles.
	fine := base
	fine.Segments = 32
	_, repFine, err := BuildMeshSaxophone(fine)
	if err != nil {
		t.Fatalf("fine segments: %v", err)
	}
	coarse := base
	coarse.Segments = 10
	_, repCoarse, err := BuildMeshSaxophone(coarse)
	if err != nil {
		t.Fatalf("coarse segments: %v", err)
	}
	if repFine.Triangles <= repCoarse.Triangles {
		t.Fatalf("expected more segments to yield more triangles: seg32=%d seg10=%d",
			repFine.Triangles, repCoarse.Triangles)
	}
}

func TestBuildSaxophoneDeterminismAndGLBRoundTrip(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "sax_a.glb")
	outB := filepath.Join(dir, "sax_b.glb")
	outC := filepath.Join(dir, "sax_c.glb")

	opts := DefaultMeshSaxophoneOptions()
	opts.Preset = "stage"
	opts.BrassColor = "#e4b840"
	opts.PearlColor = "#f6f2e8"
	opts.MouthpieceColor = "#141418"
	opts.CorkColor = "#c89658"
	opts.StandColor = "#1f2228"
	opts.Seed = 42

	repA, err := WriteMeshSaxophoneGLB(outA, opts)
	if err != nil {
		t.Fatalf("WriteMeshSaxophoneGLB A: %v", err)
	}
	repB, err := WriteMeshSaxophoneGLB(outB, opts)
	if err != nil {
		t.Fatalf("WriteMeshSaxophoneGLB B: %v", err)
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
	if _, err := WriteMeshSaxophoneGLB(outC, optsDiff); err != nil {
		t.Fatalf("WriteMeshSaxophoneGLB C: %v", err)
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
	if len(g.Materials) != 7 {
		t.Fatalf("expected 7 materials in stage GLB, got %d", len(g.Materials))
	}
	if len(g.Meshes) == 0 {
		t.Fatalf("expected meshes in GLB, got 0")
	}
}

func TestBuildSaxophoneValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		mod  func(*MeshSaxophoneOptions)
	}{
		{"bad preset", func(o *MeshSaxophoneOptions) { o.Preset = "trumpet" }},
		{"zero scale", func(o *MeshSaxophoneOptions) { o.Scale = 0 }},
		{"neg scale", func(o *MeshSaxophoneOptions) { o.Scale = -1.0 }},
		{"nan scale", func(o *MeshSaxophoneOptions) { o.Scale = math.NaN() }},
		{"inf scale", func(o *MeshSaxophoneOptions) { o.Scale = math.Inf(1) }},
		{"zero bell radius", func(o *MeshSaxophoneOptions) { o.BellRadius = 0 }},
		{"neg bell radius", func(o *MeshSaxophoneOptions) { o.BellRadius = -0.5 }},
		{"nan bell radius", func(o *MeshSaxophoneOptions) { o.BellRadius = math.NaN() }},
		{"low segments", func(o *MeshSaxophoneOptions) { o.Segments = 7 }},
		{"high segments", func(o *MeshSaxophoneOptions) { o.Segments = 65 }},
		{"bad brass color", func(o *MeshSaxophoneOptions) { o.BrassColor = "gold" }},
		{"bad pearl color", func(o *MeshSaxophoneOptions) { o.PearlColor = "#12345" }},
		{"bad mouthpiece color", func(o *MeshSaxophoneOptions) { o.MouthpieceColor = "black" }},
		{"bad cork color", func(o *MeshSaxophoneOptions) { o.CorkColor = "#zzzzzz" }},
		{"bad stand color", func(o *MeshSaxophoneOptions) { o.StandColor = "#12" }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultMeshSaxophoneOptions()
			tc.mod(&opts)
			if _, _, err := BuildMeshSaxophone(opts); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}

	if _, err := WriteMeshSaxophoneGLB("   ", DefaultMeshSaxophoneOptions()); err == nil {
		t.Fatalf("expected error for blank output path")
	}
}
