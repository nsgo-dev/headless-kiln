package authormeshshrinkwrap

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestBuildRouletteAllPresets(t *testing.T) {
	cases := []struct {
		preset       string
		wantSubMin   int
		wantEmissive bool
	}{
		{"casino", 7, false},
		{"wheel", 6, false},
		{"saloon", 7, false},
		{"modern", 8, true},
		{"scifi", 8, true},
	}

	for _, tc := range cases {
		t.Run(tc.preset, func(t *testing.T) {
			opts := DefaultMeshRouletteOptions()
			opts.Preset = tc.preset
			built, rep, err := BuildMeshRoulette(opts)
			if err != nil {
				t.Fatalf("BuildMeshRoulette(%s): %v", tc.preset, err)
			}
			if rep.Preset != tc.preset {
				t.Fatalf("got preset %q, want %q", rep.Preset, tc.preset)
			}
			if rep.Submeshes < tc.wantSubMin || len(built.Drawables) != 1 || len(built.Drawables[0].Parts) != rep.Submeshes {
				t.Fatalf("unexpected submeshes for %s: got %d, want >= %d", tc.preset, rep.Submeshes, tc.wantSubMin)
			}
			if rep.HasEmissive != tc.wantEmissive {
				t.Fatalf("%s hasEmissive=%t, want %t", tc.preset, rep.HasEmissive, tc.wantEmissive)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 {
				t.Fatalf("empty geometry for %s: verts=%d tris=%d", tc.preset, rep.Vertices, rep.Triangles)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-4 {
				t.Fatalf("%s not grounded at Y=0: boundsMin=%v", tc.preset, rep.BoundsMin)
			}
			if rep.BoundsMax[1] <= rep.BoundsMin[1] {
				t.Fatalf("%s invalid height bounds: min=%v max=%v", tc.preset, rep.BoundsMin, rep.BoundsMax)
			}

			for pi, part := range built.Drawables[0].Parts {
				m := part.Mesh
				if len(m.Positions) != len(m.Normals) || len(m.Positions) != len(m.UVs) {
					t.Fatalf("%s part %d mismatched attribute lengths: pos=%d norm=%d uv=%d",
						tc.preset, pi, len(m.Positions), len(m.Normals), len(m.UVs))
				}
				if len(m.Indices)%3 != 0 {
					t.Fatalf("%s part %d non-triangle index count %d", tc.preset, pi, len(m.Indices))
				}
				for i, idx := range m.Indices {
					if int(idx) >= len(m.Positions) {
						t.Fatalf("%s part %d index[%d]=%d out of range %d", tc.preset, pi, i, idx, len(m.Positions))
					}
				}
				for i, n := range m.Normals {
					l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
					if math.IsNaN(l) || math.Abs(l-1.0) > 1e-3 {
						t.Fatalf("%s part %d normal[%d] not unit length: len=%v (%v)", tc.preset, pi, i, l, n)
					}
				}
				for i, uv := range m.UVs {
					if math.IsNaN(float64(uv.X)) || math.IsInf(float64(uv.X), 0) ||
						math.IsNaN(float64(uv.Y)) || math.IsInf(float64(uv.Y), 0) {
						t.Fatalf("%s part %d uv[%d] non-finite: %v", tc.preset, pi, i, uv)
					}
				}
			}
		})
	}
}

func TestBuildRouletteOptionsImpact(t *testing.T) {
	base := DefaultMeshRouletteOptions()
	base.Preset = "casino"
	base.Chips = 0
	base.Pockets = 20
	base.Segments = 16
	_, repBase, err := BuildMeshRoulette(base)
	if err != nil {
		t.Fatalf("base: %v", err)
	}

	moreChips := base
	moreChips.Chips = 18
	_, repChips, err := BuildMeshRoulette(moreChips)
	if err != nil {
		t.Fatalf("moreChips: %v", err)
	}
	if repChips.Triangles <= repBase.Triangles {
		t.Fatalf("expected chips to add triangles: chips18=%d chips0=%d", repChips.Triangles, repBase.Triangles)
	}

	morePockets := base
	morePockets.Pockets = 38
	_, repPockets, err := BuildMeshRoulette(morePockets)
	if err != nil {
		t.Fatalf("morePockets: %v", err)
	}
	if repPockets.Triangles <= repBase.Triangles {
		t.Fatalf("expected 38 pockets to yield more triangles than 20: p38=%d p20=%d", repPockets.Triangles, repBase.Triangles)
	}

	fineSegs := base
	fineSegs.Segments = 40
	_, repFine, err := BuildMeshRoulette(fineSegs)
	if err != nil {
		t.Fatalf("fineSegs: %v", err)
	}
	if repFine.Triangles <= repBase.Triangles {
		t.Fatalf("expected 40 segments to yield more triangles than 16: s40=%d s16=%d", repFine.Triangles, repBase.Triangles)
	}

	// Spin angle rotates rotor deterministically.
	spinA := DefaultMeshRouletteOptions()
	spinA.Preset = "wheel"
	spinA.SpinAngle = 0
	builtA, _, err := BuildMeshRoulette(spinA)
	if err != nil {
		t.Fatalf("spinA: %v", err)
	}
	spinB := spinA
	spinB.SpinAngle = 45
	builtB, _, err := BuildMeshRoulette(spinB)
	if err != nil {
		t.Fatalf("spinB: %v", err)
	}
	diffPos := false
	for pi := range builtA.Drawables[0].Parts {
		pa := builtA.Drawables[0].Parts[pi].Mesh.Positions
		pb := builtB.Drawables[0].Parts[pi].Mesh.Positions
		if len(pa) != len(pb) {
			diffPos = true
			break
		}
		for i := range pa {
			if pa[i] != pb[i] {
				diffPos = true
				break
			}
		}
	}
	if !diffPos {
		t.Fatalf("expected spinAngle=45 to rotate wheel vertex positions relative to spinAngle=0")
	}
}

func TestBuildRouletteDeterminismAndGLBRoundTrip(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "roulette_a.glb")
	outB := filepath.Join(dir, "roulette_b.glb")
	outC := filepath.Join(dir, "roulette_c.glb")

	opts := DefaultMeshRouletteOptions()
	opts.Preset = "modern"
	opts.Pockets = 38
	opts.SpinAngle = 27.5
	opts.Chips = 14
	opts.Seed = 42

	repA, err := WriteMeshRouletteGLB(outA, opts)
	if err != nil {
		t.Fatalf("WriteMeshRouletteGLB A: %v", err)
	}
	repB, err := WriteMeshRouletteGLB(outB, opts)
	if err != nil {
		t.Fatalf("WriteMeshRouletteGLB B: %v", err)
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
	if _, err := WriteMeshRouletteGLB(outC, optsDiff); err != nil {
		t.Fatalf("WriteMeshRouletteGLB C: %v", err)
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

func TestBuildRouletteValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		mod  func(*MeshRouletteOptions)
	}{
		{"bad preset", func(o *MeshRouletteOptions) { o.Preset = "blackjack" }},
		{"zero length", func(o *MeshRouletteOptions) { o.Length = 0 }},
		{"neg width", func(o *MeshRouletteOptions) { o.Width = -1 }},
		{"nan height", func(o *MeshRouletteOptions) { o.Height = math.NaN() }},
		{"inf wheel radius", func(o *MeshRouletteOptions) { o.WheelRadius = math.Inf(1) }},
		{"low pockets", func(o *MeshRouletteOptions) { o.Pockets = 11 }},
		{"high pockets", func(o *MeshRouletteOptions) { o.Pockets = 49 }},
		{"nan spin angle", func(o *MeshRouletteOptions) { o.SpinAngle = math.NaN() }},
		{"neg chips", func(o *MeshRouletteOptions) { o.Chips = -1 }},
		{"high chips", func(o *MeshRouletteOptions) { o.Chips = 49 }},
		{"low segments", func(o *MeshRouletteOptions) { o.Segments = 7 }},
		{"high segments", func(o *MeshRouletteOptions) { o.Segments = 65 }},
		{"bad wood color", func(o *MeshRouletteOptions) { o.WoodColor = "oak" }},
		{"bad felt color", func(o *MeshRouletteOptions) { o.FeltColor = "#12345" }},
		{"bad brass color", func(o *MeshRouletteOptions) { o.BrassColor = "#zzzzzz" }},
		{"bad red color", func(o *MeshRouletteOptions) { o.RedColor = "red" }},
		{"bad black color", func(o *MeshRouletteOptions) { o.BlackColor = "000" }},
		{"bad green color", func(o *MeshRouletteOptions) { o.GreenColor = "#1234567" }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultMeshRouletteOptions()
			tc.mod(&opts)
			if _, _, err := BuildMeshRoulette(opts); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}

	if _, err := WriteMeshRouletteGLB("   ", DefaultMeshRouletteOptions()); err == nil {
		t.Fatalf("expected error for blank output path")
	}
}
