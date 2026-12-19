package authorcrowd

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestBuildCanalAllPresets(t *testing.T) {
	presets := []string{"venetian", "amsterdam", "lock", "japanese", "scifi"}
	for _, preset := range presets {
		t.Run(preset, func(t *testing.T) {
			opts := DefaultMeshCanalOptions()
			opts.Preset = preset
			built, rep, err := BuildMeshCanal(opts)
			if err != nil {
				t.Fatalf("BuildMeshCanal(%s): %v", preset, err)
			}
			if rep.Preset != preset {
				t.Fatalf("got preset %q, want %q", rep.Preset, preset)
			}
			if rep.Submeshes < 4 || len(built.Drawables) != 1 || len(built.Drawables[0].Parts) != rep.Submeshes {
				t.Fatalf("expected >=4 submeshes for %s, got %d", preset, rep.Submeshes)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 {
				t.Fatalf("empty geometry for %s: verts=%d tris=%d", preset, rep.Vertices, rep.Triangles)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-4 {
				t.Fatalf("%s not grounded at Y=0: boundsMin=%v", preset, rep.BoundsMin)
			}
			wantHalfX := 0.5*opts.ChannelWidth + opts.QuayWidth
			if math.Abs(rep.BoundsMin[0]+wantHalfX) > 0.25 || math.Abs(rep.BoundsMax[0]-wantHalfX) > 0.25 {
				t.Fatalf("%s X bounds mismatch: min=%v max=%v wantHalfX=%v", preset, rep.BoundsMin, rep.BoundsMax, wantHalfX)
			}
			wantHalfZ := 0.5 * opts.Length
			if math.Abs(rep.BoundsMin[2]+wantHalfZ) > 0.25 || math.Abs(rep.BoundsMax[2]-wantHalfZ) > 0.25 {
				t.Fatalf("%s Z bounds mismatch: min=%v max=%v wantHalfZ=%v", preset, rep.BoundsMin, rep.BoundsMax, wantHalfZ)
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

func TestBuildCanalOptionsAndToggles(t *testing.T) {
	base := DefaultMeshCanalOptions()
	base.Preset = "amsterdam"
	base.Bridge = true
	base.Bollards = true
	_, repFull, err := BuildMeshCanal(base)
	if err != nil {
		t.Fatalf("full amsterdam: %v", err)
	}

	noBridge := base
	noBridge.Bridge = false
	_, repNoBridge, err := BuildMeshCanal(noBridge)
	if err != nil {
		t.Fatalf("no bridge: %v", err)
	}
	if repFull.Triangles <= repNoBridge.Triangles {
		t.Fatalf("expected bridge to add triangles: full=%d noBridge=%d", repFull.Triangles, repNoBridge.Triangles)
	}

	noBollards := base
	noBollards.Bollards = false
	_, repNoBollards, err := BuildMeshCanal(noBollards)
	if err != nil {
		t.Fatalf("no bollards: %v", err)
	}
	if repFull.Triangles <= repNoBollards.Triangles {
		t.Fatalf("expected bollards to add triangles: full=%d noBollards=%d", repFull.Triangles, repNoBollards.Triangles)
	}

	hiSegs := base
	hiSegs.Segments = 32
	_, repHi, err := BuildMeshCanal(hiSegs)
	if err != nil {
		t.Fatalf("high segments: %v", err)
	}
	loSegs := base
	loSegs.Segments = 8
	_, repLo, err := BuildMeshCanal(loSegs)
	if err != nil {
		t.Fatalf("low segments: %v", err)
	}
	if repHi.Triangles <= repLo.Triangles {
		t.Fatalf("expected higher segments to yield more triangles: seg32=%d seg8=%d", repHi.Triangles, repLo.Triangles)
	}
}

func TestBuildCanalDeterminismAndGLBRoundTrip(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "canal_a.glb")
	outB := filepath.Join(dir, "canal_b.glb")
	outC := filepath.Join(dir, "canal_c.glb")

	opts := DefaultMeshCanalOptions()
	opts.Preset = "scifi"
	opts.Length = 14.0
	opts.ChannelWidth = 5.2
	opts.WallHeight = 2.6
	opts.QuayWidth = 2.8
	opts.WaterLevel = 0.60
	opts.WallColor = "#242b35"
	opts.QuayColor = "#3c4552"
	opts.WaterColor = "#00f0ff"
	opts.TrimColor = "#ffaa00"
	opts.Seed = 42

	repA, err := WriteMeshCanalGLB(outA, opts)
	if err != nil {
		t.Fatalf("WriteMeshCanalGLB A: %v", err)
	}
	repB, err := WriteMeshCanalGLB(outB, opts)
	if err != nil {
		t.Fatalf("WriteMeshCanalGLB B: %v", err)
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

	// Different seed yields distinct deterministic output.
	optsDiff := opts
	optsDiff.Seed = 101
	if _, err := WriteMeshCanalGLB(outC, optsDiff); err != nil {
		t.Fatalf("WriteMeshCanalGLB C: %v", err)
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

func TestBuildCanalValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		mod  func(*MeshCanalOptions)
	}{
		{"bad preset", func(o *MeshCanalOptions) { o.Preset = "river" }},
		{"zero length", func(o *MeshCanalOptions) { o.Length = 0 }},
		{"neg channelWidth", func(o *MeshCanalOptions) { o.ChannelWidth = -2 }},
		{"nan wallHeight", func(o *MeshCanalOptions) { o.WallHeight = math.NaN() }},
		{"inf quayWidth", func(o *MeshCanalOptions) { o.QuayWidth = math.Inf(1) }},
		{"low waterLevel", func(o *MeshCanalOptions) { o.WaterLevel = 0.02 }},
		{"high waterLevel", func(o *MeshCanalOptions) { o.WaterLevel = 0.99 }},
		{"low segments", func(o *MeshCanalOptions) { o.Segments = 5 }},
		{"high segments", func(o *MeshCanalOptions) { o.Segments = 65 }},
		{"bad wall color", func(o *MeshCanalOptions) { o.WallColor = "stone" }},
		{"bad quay color", func(o *MeshCanalOptions) { o.QuayColor = "#12345" }},
		{"bad water color", func(o *MeshCanalOptions) { o.WaterColor = "#zzzzzz" }},
		{"bad trim color", func(o *MeshCanalOptions) { o.TrimColor = "gold" }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultMeshCanalOptions()
			tc.mod(&opts)
			if _, _, err := BuildMeshCanal(opts); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}

	if _, err := WriteMeshCanalGLB("   ", DefaultMeshCanalOptions()); err == nil {
		t.Fatalf("expected error for blank output path")
	}
}
