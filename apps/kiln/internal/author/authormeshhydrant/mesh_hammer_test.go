package authormeshhydrant

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestMeshHammerAllStyles(t *testing.T) {
	styles := []struct {
		name          string
		wantLength    float64
		wantSubmeshes int
	}{
		{"warhammer", 0.95, 3},
		{"maul", 1.35, 4},
		{"mace", 0.95, 3},
		{"sledge", 0.95, 3},
		{"scifi", 1.35, 4},
	}

	for _, tc := range styles {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultMeshHammerOptions()
			opts.Style = tc.name

			built, rep, err := BuildMeshHammer(opts)
			if err != nil {
				t.Fatalf("BuildMeshHammer(%s) failed: %v", tc.name, err)
			}
			if rep.Style != tc.name {
				t.Fatalf("style: got %q, want %q", rep.Style, tc.name)
			}
			if math.Abs(rep.Length-tc.wantLength) > 1e-6 {
				t.Fatalf("default length for %s: got %v, want %v", tc.name, rep.Length, tc.wantLength)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 {
				t.Fatalf("empty mesh for %s: verts=%d tris=%d", tc.name, rep.Vertices, rep.Triangles)
			}
			if rep.Submeshes != tc.wantSubmeshes {
				t.Fatalf("submeshes for %s: got %d, want %d", tc.name, rep.Submeshes, tc.wantSubmeshes)
			}

			// Grip-centered origin: pommel at Y < 0, hammer head at Y > 0.
			if rep.BoundsMin[1] >= -0.05 {
				t.Fatalf("%s pommel should be at Y < 0, got boundsMin=%v", tc.name, rep.BoundsMin)
			}
			if rep.BoundsMax[1] <= 0.30 {
				t.Fatalf("%s head should be at Y > 0, got boundsMax=%v", tc.name, rep.BoundsMax)
			}
			spanY := rep.BoundsMax[1] - rep.BoundsMin[1]
			if math.Abs(spanY-tc.wantLength) > 0.03 {
				t.Fatalf("%s total Y span=%v, want ~%v (min=%v max=%v)", tc.name, spanY, tc.wantLength, rep.BoundsMin[1], rep.BoundsMax[1])
			}

			// Validate every submesh: unit normals, finite UVs, valid indices, positive outward signed volume.
			for pi, part := range built.Drawables[0].Parts {
				m := part.Mesh
				if len(m.Positions) == 0 || len(m.Indices) == 0 || len(m.Indices)%3 != 0 {
					t.Fatalf("%s part %d invalid counts: pos=%d idx=%d", tc.name, pi, len(m.Positions), len(m.Indices))
				}
				if len(m.Normals) != len(m.Positions) || len(m.UVs) != len(m.Positions) {
					t.Fatalf("%s part %d attribute length mismatch", tc.name, pi)
				}
				for vi, n := range m.Normals {
					l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
					if math.IsNaN(l) || math.Abs(l-1.0) > 1e-3 {
						t.Fatalf("%s part %d vert %d non-unit normal: %v (len=%v)", tc.name, pi, vi, n, l)
					}
				}
				for vi, uv := range m.UVs {
					if math.IsNaN(float64(uv.X)) || math.IsInf(float64(uv.X), 0) ||
						math.IsNaN(float64(uv.Y)) || math.IsInf(float64(uv.Y), 0) {
						t.Fatalf("%s part %d vert %d non-finite UV: %v", tc.name, pi, vi, uv)
					}
				}
				vol6 := 0.0
				for ti := 0; ti < len(m.Indices); ti += 3 {
					ia, ib, ic := m.Indices[ti], m.Indices[ti+1], m.Indices[ti+2]
					if int(ia) >= len(m.Positions) || int(ib) >= len(m.Positions) || int(ic) >= len(m.Positions) {
						t.Fatalf("%s part %d index out of range", tc.name, pi)
					}
					a := m.Positions[ia]
					b := m.Positions[ib]
					c := m.Positions[ic]
					cx := float64(b.Y)*float64(c.Z) - float64(b.Z)*float64(c.Y)
					cy := float64(b.Z)*float64(c.X) - float64(b.X)*float64(c.Z)
					cz := float64(b.X)*float64(c.Y) - float64(b.Y)*float64(c.X)
					vol6 += float64(a.X)*cx + float64(a.Y)*cy + float64(a.Z)*cz
				}
				if vol6 <= 0 {
					t.Fatalf("%s part %d (%s) expected positive outward signed volume, got %v", tc.name, pi, part.Material.Name, vol6/6.0)
				}
			}

			// Sci-fi style must include a glowing emissive material.
			if tc.name == "scifi" {
				hasEmissive := false
				for _, part := range built.Drawables[0].Parts {
					e := part.Material.Emissive
					if e.X > 0 || e.Y > 0 || e.Z > 0 {
						hasEmissive = true
						break
					}
				}
				if !hasEmissive {
					t.Fatalf("scifi hammer missing emissive kinetic core material")
				}
			}
		})
	}
}

func TestMeshHammerLengthAndHeadSizeScaling(t *testing.T) {
	base := DefaultMeshHammerOptions()
	base.Style = "maul"
	base.Length = 1.0
	base.HeadSize = 1.0

	_, repBase, err := BuildMeshHammer(base)
	if err != nil {
		t.Fatalf("base build: %v", err)
	}

	longer := base
	longer.Length = 1.6
	_, repLong, err := BuildMeshHammer(longer)
	if err != nil {
		t.Fatalf("long build: %v", err)
	}
	spanBase := repBase.BoundsMax[1] - repBase.BoundsMin[1]
	spanLong := repLong.BoundsMax[1] - repLong.BoundsMin[1]
	if spanLong <= spanBase*1.5 {
		t.Fatalf("expected longer length to increase Y span: base=%v long=%v", spanBase, spanLong)
	}

	bigHead := base
	bigHead.HeadSize = 1.8
	_, repBig, err := BuildMeshHammer(bigHead)
	if err != nil {
		t.Fatalf("big head build: %v", err)
	}
	widthBase := repBase.BoundsMax[0] - repBase.BoundsMin[0]
	widthBig := repBig.BoundsMax[0] - repBig.BoundsMin[0]
	if widthBig <= widthBase*1.5 {
		t.Fatalf("expected larger head-size to increase X span: base=%v big=%v", widthBase, widthBig)
	}
}

func TestMeshHammerDeterminismAndGLBRoundTrip(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")
	outC := filepath.Join(dir, "c.glb")

	opts := DefaultMeshHammerOptions()
	opts.Style = "warhammer"
	opts.Seed = 42

	repA, err := WriteMeshHammerGLB(outA, opts)
	if err != nil {
		t.Fatalf("WriteMeshHammerGLB A: %v", err)
	}
	repB, err := WriteMeshHammerGLB(outB, opts)
	if err != nil {
		t.Fatalf("WriteMeshHammerGLB B: %v", err)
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
		t.Fatalf("expected byte-identical GLB for identical seed")
	}
	if repA.Vertices != repB.Vertices || repA.Triangles != repB.Triangles {
		t.Fatalf("report mismatch for identical seed: %+v vs %+v", repA, repB)
	}

	// Different seed should produce subtle geometric variation.
	optsDiff := opts
	optsDiff.Seed = 999
	if _, err := WriteMeshHammerGLB(outC, optsDiff); err != nil {
		t.Fatalf("WriteMeshHammerGLB C: %v", err)
	}
	bytesC, err := os.ReadFile(outC)
	if err != nil {
		t.Fatalf("read C: %v", err)
	}
	if bytes.Equal(bytesA, bytesC) {
		t.Fatalf("expected different GLB bytes for different seeds")
	}

	// Round-trip through gltf.Load.
	g, err := gltf.Load(bytesA, nil)
	if err != nil {
		t.Fatalf("gltf.Load failed: %v", err)
	}
	if len(g.Materials) != 3 {
		t.Fatalf("expected 3 materials in warhammer GLB, got %d", len(g.Materials))
	}
	if len(g.Meshes) == 0 {
		t.Fatalf("expected meshes in loaded GLB")
	}
}

func TestMeshHammerValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		mod  func(*MeshHammerOptions)
	}{
		{"bad style", func(o *MeshHammerOptions) { o.Style = "battleaxe" }},
		{"negative length", func(o *MeshHammerOptions) { o.Length = -1.0 }},
		{"nan length", func(o *MeshHammerOptions) { o.Length = math.NaN() }},
		{"head-size too small", func(o *MeshHammerOptions) { o.HeadSize = 0.4 }},
		{"head-size too large", func(o *MeshHammerOptions) { o.HeadSize = 2.1 }},
		{"bad head-color", func(o *MeshHammerOptions) { o.HeadColor = "nothex" }},
		{"bad shaft-color", func(o *MeshHammerOptions) { o.ShaftColor = "#12345" }},
		{"bad grip-color", func(o *MeshHammerOptions) { o.GripColor = "#zzzzzz" }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultMeshHammerOptions()
			tc.mod(&opts)
			if _, _, err := BuildMeshHammer(opts); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}

	if _, err := WriteMeshHammerGLB("", DefaultMeshHammerOptions()); err == nil {
		t.Fatalf("expected error for empty output path")
	}
}
