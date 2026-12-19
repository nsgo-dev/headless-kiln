package authorcrowd

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
)

func TestBuildServerrackAllPresets(t *testing.T) {
	for _, preset := range MeshServerrackPresets() {
		t.Run(preset, func(t *testing.T) {
			opts := DefaultMeshServerrackOptions()
			opts.Preset = preset
			built, rep, err := BuildMeshServerrack(opts)
			if err != nil {
				t.Fatalf("BuildMeshServerrack(%s): %v", preset, err)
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
			if math.Abs(rep.BoundsMax[1]-rep.Height) > 1e-3 {
				t.Fatalf("%s height mismatch: boundsMax.Y=%v, want %v", preset, rep.BoundsMax[1], rep.Height)
			}

			hasEmissive := false
			hasGlass := false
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
				em := part.Material.Emissive
				if em.X > 0 || em.Y > 0 || em.Z > 0 {
					hasEmissive = true
				}
				if part.Material.AlphaMode == render3d.AlphaBlend {
					hasGlass = true
				}
			}
			if !hasEmissive {
				t.Fatalf("%s expected at least one emissive LED/coolant material", preset)
			}
			if preset != "network" && !hasGlass {
				t.Fatalf("%s expected translucent glass material", preset)
			}
		})
	}
}

func TestBuildServerrackOptions(t *testing.T) {
	// DoorOpen swings door forward in +Z.
	closed := DefaultMeshServerrackOptions()
	closed.Preset = "datacenter"
	closed.DoorOpen = 0
	_, repClosed, err := BuildMeshServerrack(closed)
	if err != nil {
		t.Fatalf("closed datacenter: %v", err)
	}

	opened := closed
	opened.DoorOpen = 75
	_, repOpened, err := BuildMeshServerrack(opened)
	if err != nil {
		t.Fatalf("opened datacenter: %v", err)
	}
	if repOpened.BoundsMax[2] <= repClosed.BoundsMax[2]+0.15 {
		t.Fatalf("expected opened door to extend +Z bounds: closed=%v opened=%v", repClosed.BoundsMax[2], repOpened.BoundsMax[2])
	}

	// Cables toggle adds geometry.
	withCables := DefaultMeshServerrackOptions()
	withCables.Preset = "network"
	withCables.Cables = true
	_, repWithCables, err := BuildMeshServerrack(withCables)
	if err != nil {
		t.Fatalf("network with cables: %v", err)
	}
	noCables := withCables
	noCables.Cables = false
	_, repNoCables, err := BuildMeshServerrack(noCables)
	if err != nil {
		t.Fatalf("network without cables: %v", err)
	}
	if repWithCables.Triangles <= repNoCables.Triangles {
		t.Fatalf("expected cables=true to add triangles: with=%d without=%d", repWithCables.Triangles, repNoCables.Triangles)
	}

	// Custom dimensions, units, segments, and colors.
	custom := DefaultMeshServerrackOptions()
	custom.Preset = "quantum"
	custom.Width = 0.85
	custom.Depth = 0.95
	custom.Height = 2.40
	custom.Units = 40
	custom.Segments = 24
	custom.ChassisColor = "#f0f2f5"
	custom.MetalColor = "#a8b2be"
	custom.GlassColor = "#2a5577"
	custom.LedAColor = "#00ffdd"
	custom.LedBColor = "#5566ff"
	_, repCustom, err := BuildMeshServerrack(custom)
	if err != nil {
		t.Fatalf("custom quantum: %v", err)
	}
	if math.Abs(repCustom.BoundsMax[1]-2.40) > 1e-3 || repCustom.Units != 40 || repCustom.Segments != 24 {
		t.Fatalf("unexpected custom report: %+v", repCustom)
	}

	coarse := custom
	coarse.Segments = 8
	_, repCoarse, err := BuildMeshServerrack(coarse)
	if err != nil {
		t.Fatalf("coarse quantum: %v", err)
	}
	if repCustom.Triangles <= repCoarse.Triangles {
		t.Fatalf("expected higher segments to yield more triangles: seg24=%d seg8=%d", repCustom.Triangles, repCoarse.Triangles)
	}
}

func TestBuildServerrackDeterminismAndGLBRoundTrip(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "rack_a.glb")
	outB := filepath.Join(dir, "rack_b.glb")
	outC := filepath.Join(dir, "rack_c.glb")

	opts := DefaultMeshServerrackOptions()
	opts.Preset = "datacenter"
	opts.DoorOpen = 35
	opts.Seed = 42

	repA, err := WriteMeshServerrackGLB(outA, opts)
	if err != nil {
		t.Fatalf("WriteMeshServerrackGLB A: %v", err)
	}
	repB, err := WriteMeshServerrackGLB(outB, opts)
	if err != nil {
		t.Fatalf("WriteMeshServerrackGLB B: %v", err)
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
	if _, err := WriteMeshServerrackGLB(outC, optsDiff); err != nil {
		t.Fatalf("WriteMeshServerrackGLB C: %v", err)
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

func TestBuildServerrackValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		mod  func(*MeshServerrackOptions)
	}{
		{"bad preset", func(o *MeshServerrackOptions) { o.Preset = "mainframe9000" }},
		{"neg width", func(o *MeshServerrackOptions) { o.Width = -0.5 }},
		{"nan depth", func(o *MeshServerrackOptions) { o.Depth = math.NaN() }},
		{"inf height", func(o *MeshServerrackOptions) { o.Height = math.Inf(1) }},
		{"low units", func(o *MeshServerrackOptions) { o.Units = 2 }},
		{"high units", func(o *MeshServerrackOptions) { o.Units = 60 }},
		{"neg door open", func(o *MeshServerrackOptions) { o.DoorOpen = -5 }},
		{"high door open", func(o *MeshServerrackOptions) { o.DoorOpen = 150 }},
		{"low segments", func(o *MeshServerrackOptions) { o.Segments = 4 }},
		{"high segments", func(o *MeshServerrackOptions) { o.Segments = 64 }},
		{"bad chassis color", func(o *MeshServerrackOptions) { o.ChassisColor = "black" }},
		{"bad metal color", func(o *MeshServerrackOptions) { o.MetalColor = "#12345" }},
		{"bad glass color", func(o *MeshServerrackOptions) { o.GlassColor = "#zzzzzz" }},
		{"bad led-a color", func(o *MeshServerrackOptions) { o.LedAColor = "green" }},
		{"bad led-b color", func(o *MeshServerrackOptions) { o.LedBColor = "#12" }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultMeshServerrackOptions()
			tc.mod(&opts)
			if _, _, err := BuildMeshServerrack(opts); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}

	if _, err := WriteMeshServerrackGLB("   ", DefaultMeshServerrackOptions()); err == nil {
		t.Fatalf("expected error for blank output path")
	}
}
