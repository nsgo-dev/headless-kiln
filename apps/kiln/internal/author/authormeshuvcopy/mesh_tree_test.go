package authormeshuvcopy

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestMeshTreeAllSpecies(t *testing.T) {
	speciesList := []struct {
		name      string
		submeshes int
	}{
		{"pine", 2},
		{"oak", 2},
		{"palm", 2},
		{"birch", 2},
		{"deadwood", 1},
	}

	dir := t.TempDir()
	for _, tc := range speciesList {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultMeshTreeOptions()
			opts.Species = tc.name
			opts.Height = 6.0
			opts.TrunkRadius = 0.24
			opts.CrownRadius = 1.8
			opts.Seed = 7
			opts.WindColors = true

			built, rep, err := BuildMeshTree(opts)
			if err != nil {
				t.Fatalf("BuildMeshTree(%s): %v", tc.name, err)
			}
			if rep.Species != tc.name {
				t.Fatalf("species mismatch: got %q, want %q", rep.Species, tc.name)
			}
			if rep.Submeshes != tc.submeshes {
				t.Fatalf("%s submeshes: got %d, want %d", tc.name, rep.Submeshes, tc.submeshes)
			}
			if rep.Vertices == 0 || rep.Triangles == 0 {
				t.Fatalf("%s empty mesh: verts=%d tris=%d", tc.name, rep.Vertices, rep.Triangles)
			}
			if rep.BoundsMin[1] != 0 {
				t.Fatalf("%s not grounded at Y=0: BoundsMin[1]=%g", tc.name, rep.BoundsMin[1])
			}
			if math.Abs(rep.BoundsMax[1]-opts.Height) > 1e-4 {
				t.Fatalf("%s height mismatch: BoundsMax[1]=%g, want %g", tc.name, rep.BoundsMax[1], opts.Height)
			}
			if !rep.WindColors {
				t.Fatalf("%s expected WindColors=true", tc.name)
			}

			parts := built.Drawables[0].Parts
			if len(parts) != tc.submeshes {
				t.Fatalf("%s drawable parts: got %d, want %d", tc.name, len(parts), tc.submeshes)
			}
			if parts[0].Material.Name != "bark" {
				t.Fatalf("%s part[0] material: got %q, want bark", tc.name, parts[0].Material.Name)
			}
			if tc.submeshes == 2 && parts[1].Material.Name != "foliage" {
				t.Fatalf("%s part[1] material: got %q, want foliage", tc.name, parts[1].Material.Name)
			}

			// Verify unit normals, UVs, and wind colors across all parts.
			foundGround := false
			maxTopR := -1.0
			for pi, part := range parts {
				m := part.Mesh
				if len(m.Positions) != len(m.Normals) || len(m.Positions) != len(m.UVs) {
					t.Fatalf("%s part %d attribute length mismatch", tc.name, pi)
				}
				if len(part.VertexColors) != len(m.Positions) {
					t.Fatalf("%s part %d expected %d vertex colors, got %d", tc.name, pi, len(m.Positions), len(part.VertexColors))
				}
				for vi, n := range m.Normals {
					nLen := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
					if math.Abs(nLen-1.0) > 1e-4 {
						t.Fatalf("%s part %d vert %d: normal not unit length (%g)", tc.name, pi, vi, nLen)
					}
				}
				for vi, p := range m.Positions {
					c := part.VertexColors[vi]
					if math.Abs(float64(c.Z)-0.5) > 1e-5 || math.Abs(float64(c.W)-1.0) > 1e-5 {
						t.Fatalf("%s part %d vert %d: unexpected B/A (%g, %g)", tc.name, pi, vi, c.Z, c.W)
					}
					if c.Y < -1e-5 || c.Y > 1.0+1e-5 {
						t.Fatalf("%s part %d vert %d: G out of [0,1]: %g", tc.name, pi, vi, c.Y)
					}
					if p.Y == 0 {
						foundGround = true
						if c.X != 0 {
							t.Fatalf("%s part %d vert %d: expected R==0 at ground base, got %g", tc.name, pi, vi, c.X)
						}
					}
					if float64(c.X) > maxTopR {
						maxTopR = float64(c.X)
					}
				}
			}
			if !foundGround {
				t.Fatalf("%s: expected at least one vertex at Y=0", tc.name)
			}
			if maxTopR <= 0.8 {
				t.Fatalf("%s: expected crown top wind R > 0.8, got %g", tc.name, maxTopR)
			}

			// GLB round-trip via gltf.Load.
			outPath := filepath.Join(dir, tc.name+".glb")
			wrep, err := WriteMeshTreeGLB(outPath, opts)
			if err != nil {
				t.Fatalf("WriteMeshTreeGLB(%s): %v", tc.name, err)
			}
			if wrep.Output != outPath {
				t.Fatalf("expected output %q, got %q", outPath, wrep.Output)
			}
			data, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read %s: %v", outPath, err)
			}
			g, err := gltf.Load(data, nil)
			if err != nil {
				t.Fatalf("gltf.Load(%s): %v", tc.name, err)
			}
			if len(g.Materials) != tc.submeshes {
				t.Fatalf("%s glTF materials: got %d, want %d", tc.name, len(g.Materials), tc.submeshes)
			}
			primCount := 0
			for _, gm := range g.Meshes {
				for _, prim := range gm.Primitives {
					primCount++
					for _, attr := range []string{"POSITION", "NORMAL", "TEXCOORD_0", "COLOR_0"} {
						if _, ok := prim.Attributes[attr]; !ok {
							t.Fatalf("%s glTF primitive missing %s", tc.name, attr)
						}
					}
				}
			}
			if primCount != tc.submeshes {
				t.Fatalf("%s glTF primitives: got %d, want %d", tc.name, primCount, tc.submeshes)
			}
		})
	}
}

func TestMeshTreeWindColorsDisabledAndColorOverrides(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "oak_nowind.glb")

	opts := DefaultMeshTreeOptions()
	opts.Species = "oak"
	opts.WindColors = false
	opts.BarkColor = "#443322"
	opts.LeafColor = "#228833"

	built, rep, err := BuildMeshTree(opts)
	if err != nil {
		t.Fatalf("BuildMeshTree: %v", err)
	}
	if rep.WindColors {
		t.Fatalf("expected WindColors=false")
	}
	for pi, part := range built.Drawables[0].Parts {
		if len(part.VertexColors) != 0 || len(part.Mesh.LinearColors) != 0 {
			t.Fatalf("part %d: expected no vertex colors when WindColors=false", pi)
		}
	}

	if _, err := WriteMeshTreeGLB(outPath, opts); err != nil {
		t.Fatalf("WriteMeshTreeGLB: %v", err)
	}
	data, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatalf("read glb: %v", err)
	}
	g, err := gltf.Load(data, nil)
	if err != nil {
		t.Fatalf("gltf.Load: %v", err)
	}
	for _, gm := range g.Meshes {
		for _, prim := range gm.Primitives {
			if _, ok := prim.Attributes["COLOR_0"]; ok {
				t.Fatalf("unexpected COLOR_0 attribute when WindColors=false")
			}
		}
	}
}

func TestMeshTreeDeterminismAndSeedVariation(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "pine_a.glb")
	outB := filepath.Join(dir, "pine_b.glb")
	outSeed2 := filepath.Join(dir, "pine_seed2.glb")

	opts := DefaultMeshTreeOptions()
	opts.Species = "oak"
	opts.Seed = 42

	repA, err := WriteMeshTreeGLB(outA, opts)
	if err != nil {
		t.Fatalf("WriteMeshTreeGLB A: %v", err)
	}
	repB, err := WriteMeshTreeGLB(outB, opts)
	if err != nil {
		t.Fatalf("WriteMeshTreeGLB B: %v", err)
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
		t.Fatalf("expected deterministic byte-identical GLB for identical seed")
	}
	if repA.Vertices != repB.Vertices || repA.Triangles != repB.Triangles {
		t.Fatalf("reports differ: %+v vs %+v", repA, repB)
	}

	opts.Seed = 99
	if _, err := WriteMeshTreeGLB(outSeed2, opts); err != nil {
		t.Fatalf("WriteMeshTreeGLB seed2: %v", err)
	}
	bytesSeed2, err := os.ReadFile(outSeed2)
	if err != nil {
		t.Fatalf("read seed2: %v", err)
	}
	if bytes.Equal(bytesA, bytesSeed2) {
		t.Fatalf("expected different seeds to produce different geometry")
	}
}

func TestMeshTreeInvalidOptions(t *testing.T) {
	cases := []struct {
		name   string
		mutate func(*MeshTreeOptions)
	}{
		{"bad species", func(o *MeshTreeOptions) { o.Species = "redwood" }},
		{"zero height", func(o *MeshTreeOptions) { o.Height = 0 }},
		{"negative height", func(o *MeshTreeOptions) { o.Height = -2 }},
		{"nan height", func(o *MeshTreeOptions) { o.Height = math.NaN() }},
		{"zero trunk radius", func(o *MeshTreeOptions) { o.TrunkRadius = 0 }},
		{"negative trunk radius", func(o *MeshTreeOptions) { o.TrunkRadius = -0.1 }},
		{"zero crown radius", func(o *MeshTreeOptions) { o.CrownRadius = 0 }},
		{"inf crown radius", func(o *MeshTreeOptions) { o.CrownRadius = math.Inf(1) }},
		{"negative tiers", func(o *MeshTreeOptions) { o.Tiers = -1 }},
		{"too many tiers", func(o *MeshTreeOptions) { o.Tiers = 20 }},
		{"negative branches", func(o *MeshTreeOptions) { o.Branches = -1 }},
		{"too many branches", func(o *MeshTreeOptions) { o.Branches = 20 }},
		{"too few fronds", func(o *MeshTreeOptions) { o.Fronds = 1 }},
		{"too many fronds", func(o *MeshTreeOptions) { o.Fronds = 25 }},
		{"bad bark color", func(o *MeshTreeOptions) { o.BarkColor = "not-hex" }},
		{"bad leaf color", func(o *MeshTreeOptions) { o.LeafColor = "#12345" }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultMeshTreeOptions()
			tc.mutate(&opts)
			if _, _, err := BuildMeshTree(opts); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}

	if _, err := WriteMeshTreeGLB("", DefaultMeshTreeOptions()); err == nil {
		t.Fatalf("expected error for empty output path")
	}
}
