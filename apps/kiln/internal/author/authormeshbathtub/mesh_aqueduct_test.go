package authormeshbathtub

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

func TestBuildAqueductAllPresets(t *testing.T) {
	presets := []struct {
		name         string
		wantEmissive bool
	}{
		{"roman", false},
		{"ruined", false},
		{"flume", false},
		{"industrial", false},
		{"arcane", true},
	}

	for _, tc := range presets {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultMeshAqueductOptions()
			opts.Preset = tc.name
			built, rep, err := BuildMeshAqueduct(opts)
			if err != nil {
				t.Fatalf("BuildMeshAqueduct(%s): %v", tc.name, err)
			}
			if rep.Preset != tc.name {
				t.Fatalf("got preset %q, want %q", rep.Preset, tc.name)
			}
			if rep.Submeshes != 4 || len(built.Drawables) != 1 || len(built.Drawables[0].Parts) != 4 {
				t.Fatalf("expected 4 submeshes for %s, got %d", tc.name, rep.Submeshes)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 {
				t.Fatalf("empty geometry for %s: verts=%d tris=%d", tc.name, rep.Vertices, rep.Triangles)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-4 {
				t.Fatalf("%s not grounded at Y=0: boundsMin=%v", tc.name, rep.BoundsMin)
			}
			if rep.BoundsMax[1] < opts.Height*0.85 {
				t.Fatalf("%s height too small: boundsMax.Y=%v, want near %v", tc.name, rep.BoundsMax[1], opts.Height)
			}

			hasEmissive := false
			for pi, part := range built.Drawables[0].Parts {
				if part.Material.Emissive != (math3d.Vec3{}) {
					hasEmissive = true
				}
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
			if hasEmissive != tc.wantEmissive {
				t.Fatalf("%s hasEmissive=%t, want %t", tc.name, hasEmissive, tc.wantEmissive)
			}
		})
	}
}

func TestBuildAqueductOptionsAndScaling(t *testing.T) {
	// Dry channel omits water submesh.
	dry := DefaultMeshAqueductOptions()
	dry.Preset = "roman"
	dry.WaterLevel = 0
	_, repDry, err := BuildMeshAqueduct(dry)
	if err != nil {
		t.Fatalf("dry roman: %v", err)
	}
	if repDry.Submeshes != 3 {
		t.Fatalf("expected 3 submeshes when waterLevel=0, got %d", repDry.Submeshes)
	}

	// More bays increases X span and triangle count.
	shortOpts := DefaultMeshAqueductOptions()
	shortOpts.Bays = 2
	_, repShort, err := BuildMeshAqueduct(shortOpts)
	if err != nil {
		t.Fatalf("2 bays: %v", err)
	}
	longOpts := shortOpts
	longOpts.Bays = 6
	_, repLong, err := BuildMeshAqueduct(longOpts)
	if err != nil {
		t.Fatalf("6 bays: %v", err)
	}
	spanShort := repShort.BoundsMax[0] - repShort.BoundsMin[0]
	spanLong := repLong.BoundsMax[0] - repLong.BoundsMin[0]
	if spanLong <= spanShort*2.0 || repLong.Triangles <= repShort.Triangles {
		t.Fatalf("expected 6 bays to be wider and denser than 2 bays: short=(span=%.2f, tris=%d) long=(span=%.2f, tris=%d)",
			spanShort, repShort.Triangles, spanLong, repLong.Triangles)
	}

	// Higher segments increases triangle count.
	coarse := DefaultMeshAqueductOptions()
	coarse.Segments = 8
	_, repCoarse, err := BuildMeshAqueduct(coarse)
	if err != nil {
		t.Fatalf("coarse: %v", err)
	}
	fine := coarse
	fine.Segments = 32
	_, repFine, err := BuildMeshAqueduct(fine)
	if err != nil {
		t.Fatalf("fine: %v", err)
	}
	if repFine.Triangles <= repCoarse.Triangles {
		t.Fatalf("expected more segments to yield more triangles: seg32=%d seg8=%d", repFine.Triangles, repCoarse.Triangles)
	}

	// Tiers 1, 2, 3 all succeed cleanly.
	for _, tiers := range []int{1, 2, 3} {
		o := DefaultMeshAqueductOptions()
		o.Tiers = tiers
		_, rep, err := BuildMeshAqueduct(o)
		if err != nil {
			t.Fatalf("tiers=%d: %v", tiers, err)
		}
		if rep.Tiers != tiers || rep.Triangles <= 0 {
			t.Fatalf("unexpected tiers=%d report: %+v", tiers, rep)
		}
	}

	// Damage adds rubble geometry to roman preset.
	clean := DefaultMeshAqueductOptions()
	clean.Damage = 0
	_, repClean, err := BuildMeshAqueduct(clean)
	if err != nil {
		t.Fatalf("clean roman: %v", err)
	}
	worn := clean
	worn.Damage = 0.6
	_, repWorn, err := BuildMeshAqueduct(worn)
	if err != nil {
		t.Fatalf("worn roman: %v", err)
	}
	if repWorn.Triangles <= repClean.Triangles {
		t.Fatalf("expected damage to add rubble/moss triangles: worn=%d clean=%d", repWorn.Triangles, repClean.Triangles)
	}
}

func TestBuildAqueductDeterminismAndGLBRoundTrip(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "aqueduct_a.glb")
	outB := filepath.Join(dir, "aqueduct_b.glb")
	outC := filepath.Join(dir, "aqueduct_c.glb")

	opts := DefaultMeshAqueductOptions()
	opts.Preset = "ruined"
	opts.Bays = 5
	opts.Damage = 0.5
	opts.StoneColor = "#b5a894"
	opts.TrimColor = "#d1c5b0"
	opts.WaterColor = "#2d7080"
	opts.MossColor = "#4e6835"
	opts.Seed = 42

	repA, err := WriteMeshAqueductGLB(outA, opts)
	if err != nil {
		t.Fatalf("WriteMeshAqueductGLB A: %v", err)
	}
	repB, err := WriteMeshAqueductGLB(outB, opts)
	if err != nil {
		t.Fatalf("WriteMeshAqueductGLB B: %v", err)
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
	if _, err := WriteMeshAqueductGLB(outC, optsDiff); err != nil {
		t.Fatalf("WriteMeshAqueductGLB C: %v", err)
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

func TestBuildAqueductValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		mod  func(*MeshAqueductOptions)
	}{
		{"bad preset", func(o *MeshAqueductOptions) { o.Preset = "canal" }},
		{"low bays", func(o *MeshAqueductOptions) { o.Bays = 0 }},
		{"high bays", func(o *MeshAqueductOptions) { o.Bays = 17 }},
		{"low tiers", func(o *MeshAqueductOptions) { o.Tiers = 0 }},
		{"high tiers", func(o *MeshAqueductOptions) { o.Tiers = 4 }},
		{"zero bay-span", func(o *MeshAqueductOptions) { o.BaySpan = 0 }},
		{"neg height", func(o *MeshAqueductOptions) { o.Height = -2 }},
		{"nan height", func(o *MeshAqueductOptions) { o.Height = math.NaN() }},
		{"zero width", func(o *MeshAqueductOptions) { o.Width = 0 }},
		{"neg water-level", func(o *MeshAqueductOptions) { o.WaterLevel = -0.1 }},
		{"high water-level", func(o *MeshAqueductOptions) { o.WaterLevel = 1.2 }},
		{"neg damage", func(o *MeshAqueductOptions) { o.Damage = -0.1 }},
		{"high damage", func(o *MeshAqueductOptions) { o.Damage = 1.5 }},
		{"low segments", func(o *MeshAqueductOptions) { o.Segments = 5 }},
		{"high segments", func(o *MeshAqueductOptions) { o.Segments = 49 }},
		{"bad stone color", func(o *MeshAqueductOptions) { o.StoneColor = "gray" }},
		{"bad trim color", func(o *MeshAqueductOptions) { o.TrimColor = "#12345" }},
		{"bad water color", func(o *MeshAqueductOptions) { o.WaterColor = "#zzzzzz" }},
		{"bad moss color", func(o *MeshAqueductOptions) { o.MossColor = "moss" }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultMeshAqueductOptions()
			tc.mod(&opts)
			if _, _, err := BuildMeshAqueduct(opts); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}

	if _, err := WriteMeshAqueductGLB("   ", DefaultMeshAqueductOptions()); err == nil {
		t.Fatalf("expected error for blank output path")
	}
}
