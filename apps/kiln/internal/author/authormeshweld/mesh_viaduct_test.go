package authormeshweld

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestBuildViaductAllPresets(t *testing.T) {
	presets := []string{"railway", "highway", "truss", "ruined", "maglev"}
	for _, preset := range presets {
		t.Run(preset, func(t *testing.T) {
			opts := DefaultMeshViaductOptions()
			opts.Preset = preset
			built, rep, err := BuildMeshViaduct(opts)
			if err != nil {
				t.Fatalf("BuildMeshViaduct(%s): %v", preset, err)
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
			if rep.BoundsMax[1] < opts.Height-1e-3 {
				t.Fatalf("%s height too short: boundsMax.Y=%v, want >= %v", preset, rep.BoundsMax[1], opts.Height)
			}

			hasEmissive := false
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
				if part.Material.Name == "viaduct_accent" {
					em := part.Material.Emissive
					if em.X > 0 || em.Y > 0 || em.Z > 0 {
						hasEmissive = true
					}
				}
			}
			if !hasEmissive {
				t.Fatalf("%s expected emissive accent material", preset)
			}
		})
	}
}

func TestBuildViaductCurveDamageAndOptions(t *testing.T) {
	straight := DefaultMeshViaductOptions()
	straight.Preset = "highway"
	straight.CurveAngle = 0
	_, repStraight, err := BuildMeshViaduct(straight)
	if err != nil {
		t.Fatalf("straight highway: %v", err)
	}

	curved := straight
	curved.CurveAngle = 45
	_, repCurved, err := BuildMeshViaduct(curved)
	if err != nil {
		t.Fatalf("curved highway: %v", err)
	}
	straightZ := repStraight.BoundsMax[2] - repStraight.BoundsMin[2]
	curvedZ := repCurved.BoundsMax[2] - repCurved.BoundsMin[2]
	if curvedZ <= straightZ+1.0 {
		t.Fatalf("expected curved viaduct to expand Z bounds: straightZ=%.2f curvedZ=%.2f", straightZ, curvedZ)
	}

	// More spans produce more geometry and wider extent.
	oneSpan := DefaultMeshViaductOptions()
	oneSpan.Preset = "railway"
	oneSpan.Spans = 1
	_, repOne, err := BuildMeshViaduct(oneSpan)
	if err != nil {
		t.Fatalf("1-span railway: %v", err)
	}
	fourSpans := oneSpan
	fourSpans.Spans = 4
	_, repFour, err := BuildMeshViaduct(fourSpans)
	if err != nil {
		t.Fatalf("4-span railway: %v", err)
	}
	if repFour.Triangles <= repOne.Triangles {
		t.Fatalf("expected more spans to yield more triangles: 4=%d 1=%d", repFour.Triangles, repOne.Triangles)
	}

	// Higher segments increase tessellation detail.
	coarse := DefaultMeshViaductOptions()
	coarse.Preset = "railway"
	coarse.Segments = 8
	_, repCoarse, err := BuildMeshViaduct(coarse)
	if err != nil {
		t.Fatalf("coarse railway: %v", err)
	}
	fine := coarse
	fine.Segments = 32
	_, repFine, err := BuildMeshViaduct(fine)
	if err != nil {
		t.Fatalf("fine railway: %v", err)
	}
	if repFine.Triangles <= repCoarse.Triangles {
		t.Fatalf("expected more segments to yield more triangles: seg32=%d seg8=%d", repFine.Triangles, repCoarse.Triangles)
	}

	// Damage adds rubble/weathering geometry.
	intact := DefaultMeshViaductOptions()
	intact.Preset = "maglev"
	intact.Damage = 0
	_, repIntact, err := BuildMeshViaduct(intact)
	if err != nil {
		t.Fatalf("intact maglev: %v", err)
	}
	damaged := intact
	damaged.Damage = 0.8
	_, repDamaged, err := BuildMeshViaduct(damaged)
	if err != nil {
		t.Fatalf("damaged maglev: %v", err)
	}
	if repDamaged.Triangles <= repIntact.Triangles {
		t.Fatalf("expected damage > 0 to add rubble geometry: damaged=%d intact=%d", repDamaged.Triangles, repIntact.Triangles)
	}
}

func TestBuildViaductDeterminismAndGLBRoundTrip(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "viaduct_a.glb")
	outB := filepath.Join(dir, "viaduct_b.glb")
	outC := filepath.Join(dir, "viaduct_c.glb")

	opts := DefaultMeshViaductOptions()
	opts.Preset = "ruined"
	opts.Spans = 3
	opts.CurveAngle = 20
	opts.Damage = 0.6
	opts.StoneColor = "#8c8276"
	opts.DeckColor = "#3f3a34"
	opts.MetalColor = "#5a4d44"
	opts.AccentColor = "#ff9933"
	opts.Seed = 42

	repA, err := WriteMeshViaductGLB(outA, opts)
	if err != nil {
		t.Fatalf("WriteMeshViaductGLB A: %v", err)
	}
	repB, err := WriteMeshViaductGLB(outB, opts)
	if err != nil {
		t.Fatalf("WriteMeshViaductGLB B: %v", err)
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

	// Different seed produces distinct deterministic geometry for ruined preset.
	optsDiff := opts
	optsDiff.Seed = 99
	if _, err := WriteMeshViaductGLB(outC, optsDiff); err != nil {
		t.Fatalf("WriteMeshViaductGLB C: %v", err)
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
	if len(g.Materials) != 4 {
		t.Fatalf("expected 4 materials in GLB, got %d", len(g.Materials))
	}
	if len(g.Meshes) == 0 {
		t.Fatalf("expected meshes in GLB, got 0")
	}
}

func TestBuildViaductValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		mod  func(*MeshViaductOptions)
	}{
		{"bad preset", func(o *MeshViaductOptions) { o.Preset = "suspension" }},
		{"zero spans", func(o *MeshViaductOptions) { o.Spans = 0 }},
		{"too many spans", func(o *MeshViaductOptions) { o.Spans = 13 }},
		{"zero span-length", func(o *MeshViaductOptions) { o.SpanLength = 0 }},
		{"neg span-length", func(o *MeshViaductOptions) { o.SpanLength = -5 }},
		{"zero height", func(o *MeshViaductOptions) { o.Height = 0 }},
		{"nan height", func(o *MeshViaductOptions) { o.Height = math.NaN() }},
		{"zero deck-width", func(o *MeshViaductOptions) { o.DeckWidth = 0 }},
		{"curve too high", func(o *MeshViaductOptions) { o.CurveAngle = 121 }},
		{"curve too low", func(o *MeshViaductOptions) { o.CurveAngle = -121 }},
		{"damage negative", func(o *MeshViaductOptions) { o.Damage = -0.1 }},
		{"damage above one", func(o *MeshViaductOptions) { o.Damage = 1.1 }},
		{"low segments", func(o *MeshViaductOptions) { o.Segments = 5 }},
		{"high segments", func(o *MeshViaductOptions) { o.Segments = 49 }},
		{"bad stone color", func(o *MeshViaductOptions) { o.StoneColor = "gray" }},
		{"bad deck color", func(o *MeshViaductOptions) { o.DeckColor = "#12345" }},
		{"bad metal color", func(o *MeshViaductOptions) { o.MetalColor = "#zzzzzz" }},
		{"bad accent color", func(o *MeshViaductOptions) { o.AccentColor = "cyan" }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultMeshViaductOptions()
			tc.mod(&opts)
			if _, _, err := BuildMeshViaduct(opts); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}

	if _, err := WriteMeshViaductGLB("   ", DefaultMeshViaductOptions()); err == nil {
		t.Fatalf("expected error for blank output path")
	}
}
