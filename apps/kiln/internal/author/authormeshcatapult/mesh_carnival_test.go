package authormeshcatapult

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestBuildCarnivalAllPresets(t *testing.T) {
	presets := []string{"booth", "ticket", "striker", "funhouse", "midway"}
	for _, preset := range presets {
		t.Run(preset, func(t *testing.T) {
			opts := DefaultMeshCarnivalOptions()
			opts.Preset = preset
			built, rep, err := BuildMeshCarnival(opts)
			if err != nil {
				t.Fatalf("BuildMeshCarnival(%s): %v", preset, err)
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
			if math.Abs(rep.BoundsMax[1]-opts.Height) > 5e-3 {
				t.Fatalf("%s height mismatch: boundsMax.Y=%v, want %v", preset, rep.BoundsMax[1], opts.Height)
			}

			hasEmissive := false
			for pi, part := range built.Drawables[0].Parts {
				if part.Material.Emissive.X > 0 || part.Material.Emissive.Y > 0 || part.Material.Emissive.Z > 0 {
					hasEmissive = true
				}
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
			if !hasEmissive {
				t.Fatalf("%s expected at least one emissive material for marquee lights", preset)
			}
		})
	}
}

func TestBuildCarnivalOptionsAndScaling(t *testing.T) {
	// More bulbs add geometry.
	withBulbs := DefaultMeshCarnivalOptions()
	withBulbs.Preset = "booth"
	withBulbs.Bulbs = 20
	_, repWith, err := BuildMeshCarnival(withBulbs)
	if err != nil {
		t.Fatalf("with bulbs: %v", err)
	}
	noBulbs := withBulbs
	noBulbs.Bulbs = 0
	_, repNo, err := BuildMeshCarnival(noBulbs)
	if err != nil {
		t.Fatalf("without bulbs: %v", err)
	}
	if repWith.Triangles <= repNo.Triangles {
		t.Fatalf("expected bulbs to add triangles: with=%d without=%d", repWith.Triangles, repNo.Triangles)
	}

	// More bays in midway add geometry.
	midSmall := DefaultMeshCarnivalOptions()
	midSmall.Preset = "midway"
	midSmall.Width = 6.0
	midSmall.Height = 4.0
	midSmall.Bays = 2
	_, repMidSmall, err := BuildMeshCarnival(midSmall)
	if err != nil {
		t.Fatalf("midway 2 bays: %v", err)
	}
	midLarge := midSmall
	midLarge.Bays = 5
	_, repMidLarge, err := BuildMeshCarnival(midLarge)
	if err != nil {
		t.Fatalf("midway 5 bays: %v", err)
	}
	if repMidLarge.Triangles <= repMidSmall.Triangles {
		t.Fatalf("expected more bays to add triangles: 5bays=%d 2bays=%d", repMidLarge.Triangles, repMidSmall.Triangles)
	}
	if math.Abs(repMidLarge.BoundsMax[1]-4.0) > 5e-3 {
		t.Fatalf("midway height mismatch: boundsMax.Y=%v, want 4.0", repMidLarge.BoundsMax[1])
	}

	// Higher segments increase striker geometry.
	stLow := DefaultMeshCarnivalOptions()
	stLow.Preset = "striker"
	stLow.Height = 5.5
	stLow.Segments = 8
	_, repLow, err := BuildMeshCarnival(stLow)
	if err != nil {
		t.Fatalf("striker low segs: %v", err)
	}
	stHigh := stLow
	stHigh.Segments = 32
	_, repHigh, err := BuildMeshCarnival(stHigh)
	if err != nil {
		t.Fatalf("striker high segs: %v", err)
	}
	if repHigh.Triangles <= repLow.Triangles {
		t.Fatalf("expected more segments to add triangles: seg32=%d seg8=%d", repHigh.Triangles, repLow.Triangles)
	}
	if math.Abs(repHigh.BoundsMax[1]-5.5) > 5e-3 {
		t.Fatalf("striker height mismatch: boundsMax.Y=%v, want 5.5", repHigh.BoundsMax[1])
	}
}

func TestBuildCarnivalDeterminismAndGLB(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "carnival_a.glb")
	outB := filepath.Join(dir, "carnival_b.glb")
	outC := filepath.Join(dir, "carnival_c.glb")

	opts := DefaultMeshCarnivalOptions()
	opts.Preset = "booth"
	opts.StripeA = "#e63946"
	opts.StripeB = "#f1faee"
	opts.Wood = "#5c3a21"
	opts.Gold = "#e9c46a"
	opts.Light = "#ffe066"
	opts.Seed = 42

	repA, err := WriteMeshCarnivalGLB(outA, opts)
	if err != nil {
		t.Fatalf("WriteMeshCarnivalGLB A: %v", err)
	}
	repB, err := WriteMeshCarnivalGLB(outB, opts)
	if err != nil {
		t.Fatalf("WriteMeshCarnivalGLB B: %v", err)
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
	if _, err := WriteMeshCarnivalGLB(outC, optsDiff); err != nil {
		t.Fatalf("WriteMeshCarnivalGLB C: %v", err)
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
	if len(g.Materials) < 5 {
		t.Fatalf("expected >= 5 materials in GLB, got %d", len(g.Materials))
	}
	if len(g.Meshes) == 0 {
		t.Fatalf("expected meshes in GLB, got 0")
	}
}

func TestBuildCarnivalValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		mod  func(*MeshCarnivalOptions)
	}{
		{"bad preset", func(o *MeshCarnivalOptions) { o.Preset = "rollercoaster" }},
		{"zero width", func(o *MeshCarnivalOptions) { o.Width = 0 }},
		{"neg depth", func(o *MeshCarnivalOptions) { o.Depth = -1 }},
		{"nan height", func(o *MeshCarnivalOptions) { o.Height = math.NaN() }},
		{"inf height", func(o *MeshCarnivalOptions) { o.Height = math.Inf(1) }},
		{"neg bulbs", func(o *MeshCarnivalOptions) { o.Bulbs = -1 }},
		{"too many bulbs", func(o *MeshCarnivalOptions) { o.Bulbs = 65 }},
		{"too few stripes", func(o *MeshCarnivalOptions) { o.Stripes = 1 }},
		{"too many stripes", func(o *MeshCarnivalOptions) { o.Stripes = 33 }},
		{"too few bays", func(o *MeshCarnivalOptions) { o.Bays = 0 }},
		{"too many bays", func(o *MeshCarnivalOptions) { o.Bays = 9 }},
		{"low segments", func(o *MeshCarnivalOptions) { o.Segments = 5 }},
		{"high segments", func(o *MeshCarnivalOptions) { o.Segments = 49 }},
		{"bad stripeA", func(o *MeshCarnivalOptions) { o.StripeA = "red" }},
		{"bad stripeB", func(o *MeshCarnivalOptions) { o.StripeB = "#12345" }},
		{"bad wood", func(o *MeshCarnivalOptions) { o.Wood = "#zzzzzz" }},
		{"bad gold", func(o *MeshCarnivalOptions) { o.Gold = "gold" }},
		{"bad light", func(o *MeshCarnivalOptions) { o.Light = "#fff" }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultMeshCarnivalOptions()
			tc.mod(&opts)
			if _, _, err := BuildMeshCarnival(opts); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}

	if _, err := WriteMeshCarnivalGLB("   ", DefaultMeshCarnivalOptions()); err == nil {
		t.Fatalf("expected error for blank output path")
	}
}
