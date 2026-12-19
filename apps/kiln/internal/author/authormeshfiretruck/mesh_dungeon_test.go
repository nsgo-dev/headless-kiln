package authormeshfiretruck

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

func TestBuildDungeonAllPresets(t *testing.T) {
	presets := []struct {
		name         string
		minSubmeshes int
		expectWater  bool
		expectGlow   bool
	}{
		{"corridor", 4, false, true},
		{"hall", 4, false, true},
		{"prison", 4, false, true},
		{"flooded", 5, true, true},
		{"obsidian", 4, false, true},
	}

	for _, tc := range presets {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultMeshDungeonOptions()
			opts.Preset = tc.name
			built, rep, err := BuildMeshDungeon(opts)
			if err != nil {
				t.Fatalf("BuildMeshDungeon(%s): %v", tc.name, err)
			}
			if rep.Preset != tc.name {
				t.Fatalf("got preset %q, want %q", rep.Preset, tc.name)
			}
			if rep.Submeshes < tc.minSubmeshes || len(built.Drawables) != 1 || len(built.Drawables[0].Parts) != rep.Submeshes {
				t.Fatalf("expected >= %d submeshes for %s, got %d", tc.minSubmeshes, tc.name, rep.Submeshes)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 {
				t.Fatalf("empty geometry for %s: verts=%d tris=%d", tc.name, rep.Vertices, rep.Triangles)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-4 {
				t.Fatalf("%s not grounded at Y=0: boundsMin=%v", tc.name, rep.BoundsMin)
			}
			if math.Abs(rep.BoundsMax[1]-opts.Height) > 1e-3 {
				t.Fatalf("%s height mismatch: boundsMax.Y=%v, want %v", tc.name, rep.BoundsMax[1], opts.Height)
			}
			if math.Abs(rep.BoundsMin[0]+opts.Width*0.5) > 1e-3 || math.Abs(rep.BoundsMax[0]-opts.Width*0.5) > 1e-3 {
				t.Fatalf("%s width bounds mismatch: minX=%v maxX=%v want +/-%v", tc.name, rep.BoundsMin[0], rep.BoundsMax[0], opts.Width*0.5)
			}
			if math.Abs(rep.BoundsMin[2]+opts.Length*0.5) > 1e-3 || math.Abs(rep.BoundsMax[2]-opts.Length*0.5) > 1e-3 {
				t.Fatalf("%s length bounds mismatch: minZ=%v maxZ=%v want +/-%v", tc.name, rep.BoundsMin[2], rep.BoundsMax[2], opts.Length*0.5)
			}

			foundWater := false
			foundGlow := false
			for pi, part := range built.Drawables[0].Parts {
				if part.Material.Name == "dungeon_water" {
					foundWater = true
				}
				if part.Material.Name == "dungeon_glow" && part.Material.Emissive != (math3d.Vec3{}) {
					foundGlow = true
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
				for i, p := range m.Positions {
					if math.IsNaN(float64(p.X)) || math.IsInf(float64(p.X), 0) ||
						math.IsNaN(float64(p.Y)) || math.IsInf(float64(p.Y), 0) ||
						math.IsNaN(float64(p.Z)) || math.IsInf(float64(p.Z), 0) {
						t.Fatalf("%s part %d position[%d] non-finite: %v", tc.name, pi, i, p)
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
			if foundWater != tc.expectWater {
				t.Fatalf("%s water material: got %t, want %t", tc.name, foundWater, tc.expectWater)
			}
			if foundGlow != tc.expectGlow {
				t.Fatalf("%s emissive glow material: got %t, want %t", tc.name, foundGlow, tc.expectGlow)
			}
		})
	}
}

func TestBuildDungeonOptionsAndToggles(t *testing.T) {
	base := DefaultMeshDungeonOptions()
	base.Preset = "hall"
	base.Length = 12.0
	base.Width = 8.0
	base.Height = 5.5
	base.Bays = 4
	base.Segments = 20

	_, repFull, err := BuildMeshDungeon(base)
	if err != nil {
		t.Fatalf("full hall: %v", err)
	}
	if math.Abs(repFull.BoundsMax[1]-5.5) > 1e-3 || math.Abs(repFull.BoundsMax[0]-4.0) > 1e-3 || math.Abs(repFull.BoundsMax[2]-6.0) > 1e-3 {
		t.Fatalf("custom hall bounds mismatch: min=%v max=%v", repFull.BoundsMin, repFull.BoundsMax)
	}

	noTorches := base
	noTorches.Torches = false
	_, repNoTorches, err := BuildMeshDungeon(noTorches)
	if err != nil {
		t.Fatalf("no torches: %v", err)
	}
	if repFull.Triangles <= repNoTorches.Triangles {
		t.Fatalf("expected torches to add geometry: with=%d without=%d", repFull.Triangles, repNoTorches.Triangles)
	}

	noPillars := base
	noPillars.Pillars = false
	_, repNoPillars, err := BuildMeshDungeon(noPillars)
	if err != nil {
		t.Fatalf("no pillars: %v", err)
	}
	if repFull.Triangles <= repNoPillars.Triangles {
		t.Fatalf("expected pillars to add geometry: with=%d without=%d", repFull.Triangles, repNoPillars.Triangles)
	}

	fewerBays := base
	fewerBays.Bays = 1
	_, repOneBay, err := BuildMeshDungeon(fewerBays)
	if err != nil {
		t.Fatalf("one bay: %v", err)
	}
	if repFull.Triangles <= repOneBay.Triangles {
		t.Fatalf("expected more bays to add geometry: bays4=%d bays1=%d", repFull.Triangles, repOneBay.Triangles)
	}

	coarse := base
	coarse.Segments = 8
	_, repCoarse, err := BuildMeshDungeon(coarse)
	if err != nil {
		t.Fatalf("coarse segments: %v", err)
	}
	if repFull.Triangles <= repCoarse.Triangles {
		t.Fatalf("expected more segments to add geometry: seg20=%d seg8=%d", repFull.Triangles, repCoarse.Triangles)
	}
}

func TestBuildDungeonDeterminismAndGLBRoundTrip(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "dungeon_a.glb")
	outB := filepath.Join(dir, "dungeon_b.glb")
	outC := filepath.Join(dir, "dungeon_c.glb")

	opts := DefaultMeshDungeonOptions()
	opts.Preset = "obsidian"
	opts.StoneColor = "#242228"
	opts.FloorColor = "#1a181e"
	opts.IronColor = "#303238"
	opts.GlowColor = "#ff4a10"
	opts.Seed = 42

	repA, err := WriteMeshDungeonGLB(outA, opts)
	if err != nil {
		t.Fatalf("WriteMeshDungeonGLB A: %v", err)
	}
	repB, err := WriteMeshDungeonGLB(outB, opts)
	if err != nil {
		t.Fatalf("WriteMeshDungeonGLB B: %v", err)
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
	if _, err := WriteMeshDungeonGLB(outC, optsDiff); err != nil {
		t.Fatalf("WriteMeshDungeonGLB C: %v", err)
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

func TestBuildDungeonValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		mod  func(*MeshDungeonOptions)
	}{
		{"bad preset", func(o *MeshDungeonOptions) { o.Preset = "castle" }},
		{"zero length", func(o *MeshDungeonOptions) { o.Length = 0 }},
		{"neg width", func(o *MeshDungeonOptions) { o.Width = -2 }},
		{"nan height", func(o *MeshDungeonOptions) { o.Height = math.NaN() }},
		{"inf length", func(o *MeshDungeonOptions) { o.Length = math.Inf(1) }},
		{"low bays", func(o *MeshDungeonOptions) { o.Bays = 0 }},
		{"high bays", func(o *MeshDungeonOptions) { o.Bays = 13 }},
		{"low segments", func(o *MeshDungeonOptions) { o.Segments = 5 }},
		{"high segments", func(o *MeshDungeonOptions) { o.Segments = 49 }},
		{"bad stone color", func(o *MeshDungeonOptions) { o.StoneColor = "gray" }},
		{"bad floor color", func(o *MeshDungeonOptions) { o.FloorColor = "#12345" }},
		{"bad iron color", func(o *MeshDungeonOptions) { o.IronColor = "#zzzzzz" }},
		{"bad glow color", func(o *MeshDungeonOptions) { o.GlowColor = "orange" }},
		{"bad water color", func(o *MeshDungeonOptions) { o.WaterColor = "#123" }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultMeshDungeonOptions()
			tc.mod(&opts)
			if _, _, err := BuildMeshDungeon(opts); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}

	if _, err := WriteMeshDungeonGLB("   ", DefaultMeshDungeonOptions()); err == nil {
		t.Fatalf("expected error for blank output path")
	}
}
