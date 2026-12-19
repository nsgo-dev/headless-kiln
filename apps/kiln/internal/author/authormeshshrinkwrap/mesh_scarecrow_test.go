package authormeshshrinkwrap

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestMeshScarecrowAllStyles(t *testing.T) {
	dir := t.TempDir()
	cases := []struct {
		style         string
		hat           bool
		glow          bool
		wantSubmeshes int
		wantMaterials []string
	}{
		{
			style:         "farm",
			hat:           true,
			glow:          false,
			wantSubmeshes: 3,
			wantMaterials: []string{"scarecrow_wood", "scarecrow_cloth", "scarecrow_accent"},
		},
		{
			style:         "pumpkin",
			hat:           true,
			glow:          true,
			wantSubmeshes: 4,
			wantMaterials: []string{"scarecrow_wood", "scarecrow_cloth", "scarecrow_accent", "scarecrow_glow"},
		},
		{
			style:         "dummy",
			hat:           false,
			glow:          false,
			wantSubmeshes: 3,
			wantMaterials: []string{"scarecrow_wood", "scarecrow_cloth", "scarecrow_accent"},
		},
		{
			style:         "armorstand",
			hat:           false,
			glow:          false,
			wantSubmeshes: 3,
			wantMaterials: []string{"scarecrow_wood", "scarecrow_cloth", "scarecrow_accent"},
		},
		{
			style:         "archery",
			hat:           false,
			glow:          false,
			wantSubmeshes: 4,
			wantMaterials: []string{"scarecrow_wood", "scarecrow_cloth", "scarecrow_accent", "scarecrow_bullseye"},
		},
	}

	for _, tc := range cases {
		t.Run(tc.style, func(t *testing.T) {
			opts := DefaultMeshScarecrowOptions()
			opts.Style = tc.style
			opts.Hat = tc.hat
			opts.Glow = tc.glow

			built, rep, err := BuildMeshScarecrow(opts)
			if err != nil {
				t.Fatalf("BuildMeshScarecrow(%s): %v", tc.style, err)
			}
			if rep.Style != tc.style {
				t.Fatalf("style = %q, want %q", rep.Style, tc.style)
			}
			if math.Abs(rep.Height-1.9) > 1e-6 {
				t.Fatalf("height = %v, want 1.9", rep.Height)
			}
			if rep.Submeshes != tc.wantSubmeshes {
				t.Fatalf("submeshes = %d, want %d", rep.Submeshes, tc.wantSubmeshes)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 {
				t.Fatalf("expected non-empty mesh, got verts=%d tris=%d", rep.Vertices, rep.Triangles)
			}
			if rep.BoundsMin[1] != 0 {
				t.Fatalf("BoundsMin[1] = %v, want 0 (grounded)", rep.BoundsMin[1])
			}
			if math.Abs(rep.BoundsMax[1]-1.9) > 1e-3 {
				t.Fatalf("BoundsMax[1] = %v, want ~1.9", rep.BoundsMax[1])
			}

			if len(built.Drawables) != 1 || len(built.Drawables[0].Parts) != tc.wantSubmeshes {
				t.Fatalf("expected 1 drawable with %d parts, got %d drawables", tc.wantSubmeshes, len(built.Drawables))
			}

			parts := built.Drawables[0].Parts
			for i, wantName := range tc.wantMaterials {
				if parts[i].Material.Name != wantName {
					t.Fatalf("part %d material = %q, want %q", i, parts[i].Material.Name, wantName)
				}
			}

			if tc.style == "armorstand" && parts[2].Material.Metallic < 0.7 {
				t.Fatalf("expected metallic armor accent, got %v", parts[2].Material.Metallic)
			}
			if tc.style == "pumpkin" && tc.glow {
				em := parts[3].Material.Emissive
				if em.X <= 0 && em.Y <= 0 && em.Z <= 0 {
					t.Fatalf("expected positive emissive on pumpkin glow, got %+v", em)
				}
			}

			// Verify unit normals, finite UVs, and valid indices on every submesh.
			for pi, part := range parts {
				m := part.Mesh
				if len(m.Positions) == 0 || len(m.Indices) == 0 || len(m.Indices)%3 != 0 {
					t.Fatalf("part %d invalid counts: pos=%d idx=%d", pi, len(m.Positions), len(m.Indices))
				}
				if len(m.Normals) != len(m.Positions) || len(m.UVs) != len(m.Positions) {
					t.Fatalf("part %d attribute length mismatch: pos=%d nrm=%d uv=%d",
						pi, len(m.Positions), len(m.Normals), len(m.UVs))
				}
				for ni, n := range m.Normals {
					l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
					if math.IsNaN(l) || math.Abs(l-1.0) > 1e-3 {
						t.Fatalf("part %d normal %d not unit length: len=%v n=%+v", pi, ni, l, n)
					}
				}
				for ui, uv := range m.UVs {
					if math.IsNaN(float64(uv.X)) || math.IsNaN(float64(uv.Y)) ||
						math.IsInf(float64(uv.X), 0) || math.IsInf(float64(uv.Y), 0) {
						t.Fatalf("part %d uv %d not finite: %+v", pi, ui, uv)
					}
				}
				for _, idx := range m.Indices {
					if int(idx) >= len(m.Positions) {
						t.Fatalf("part %d index out of range: %d >= %d", pi, idx, len(m.Positions))
					}
				}
			}

			// Round-trip through WriteMeshScarecrowGLB and gltf.Load.
			outPath := filepath.Join(dir, tc.style+".glb")
			wrep, err := WriteMeshScarecrowGLB(outPath, opts)
			if err != nil {
				t.Fatalf("WriteMeshScarecrowGLB(%s): %v", tc.style, err)
			}
			if wrep.Output != outPath {
				t.Fatalf("report output = %q, want %q", wrep.Output, outPath)
			}
			raw, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read glb: %v", err)
			}
			doc, err := gltf.Load(raw, nil)
			if err != nil {
				t.Fatalf("gltf.Load(%s): %v", tc.style, err)
			}
			if len(doc.Materials) != tc.wantSubmeshes {
				t.Fatalf("gltf materials = %d, want %d", len(doc.Materials), tc.wantSubmeshes)
			}
			if len(doc.Meshes) == 0 {
				t.Fatalf("gltf has no meshes")
			}
		})
	}
}

func TestMeshScarecrowHatAndGlowToggles(t *testing.T) {
	// Farm with hat vs without hat.
	withHat := DefaultMeshScarecrowOptions()
	withHat.Style = "farm"
	withHat.Hat = true
	_, repHat, err := BuildMeshScarecrow(withHat)
	if err != nil {
		t.Fatalf("farm with hat: %v", err)
	}

	noHat := withHat
	noHat.Hat = false
	_, repNoHat, err := BuildMeshScarecrow(noHat)
	if err != nil {
		t.Fatalf("farm without hat: %v", err)
	}
	if !repHat.Hat || repNoHat.Hat {
		t.Fatalf("unexpected hat flags: with=%v without=%v", repHat.Hat, repNoHat.Hat)
	}
	if repHat.Vertices <= repNoHat.Vertices || repHat.Triangles <= repNoHat.Triangles {
		t.Fatalf("expected hat to add geometry: with=(%d,%d) without=(%d,%d)",
			repHat.Vertices, repHat.Triangles, repNoHat.Vertices, repNoHat.Triangles)
	}

	// Pumpkin with glow=true vs glow=false.
	pGlow := DefaultMeshScarecrowOptions()
	pGlow.Style = "pumpkin"
	pGlow.Glow = true
	builtGlow, repGlow, err := BuildMeshScarecrow(pGlow)
	if err != nil {
		t.Fatalf("pumpkin glow=true: %v", err)
	}
	if !repGlow.Glow {
		t.Fatalf("expected repGlow.Glow=true")
	}
	emOn := builtGlow.Drawables[0].Parts[3].Material.Emissive
	if emOn.X <= 0 && emOn.Y <= 0 && emOn.Z <= 0 {
		t.Fatalf("expected positive emissive when glow=true, got %+v", emOn)
	}

	pDark := pGlow
	pDark.Glow = false
	builtDark, repDark, err := BuildMeshScarecrow(pDark)
	if err != nil {
		t.Fatalf("pumpkin glow=false: %v", err)
	}
	if repDark.Glow {
		t.Fatalf("expected repDark.Glow=false")
	}
	emOff := builtDark.Drawables[0].Parts[3].Material.Emissive
	if emOff.X != 0 || emOff.Y != 0 || emOff.Z != 0 {
		t.Fatalf("expected zero emissive when glow=false, got %+v", emOff)
	}
}

func TestMeshScarecrowDeterminismAndSeedVariation(t *testing.T) {
	dir := t.TempDir()
	opts := DefaultMeshScarecrowOptions()
	opts.Style = "farm"
	opts.Height = 2.2
	opts.WoodColor = "#553822"
	opts.ClothColor = "#a88754"
	opts.AccentColor = "#d9a944"
	opts.Seed = 42

	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")
	if _, err := WriteMeshScarecrowGLB(outA, opts); err != nil {
		t.Fatalf("WriteMeshScarecrowGLB A: %v", err)
	}
	if _, err := WriteMeshScarecrowGLB(outB, opts); err != nil {
		t.Fatalf("WriteMeshScarecrowGLB B: %v", err)
	}
	rawA, err := os.ReadFile(outA)
	if err != nil {
		t.Fatalf("read A: %v", err)
	}
	rawB, err := os.ReadFile(outB)
	if err != nil {
		t.Fatalf("read B: %v", err)
	}
	if !bytes.Equal(rawA, rawB) {
		t.Fatalf("expected byte-identical GLB output for identical seed")
	}

	// Different seed should produce distinct geometry.
	opts2 := opts
	opts2.Seed = 99
	outC := filepath.Join(dir, "c.glb")
	if _, err := WriteMeshScarecrowGLB(outC, opts2); err != nil {
		t.Fatalf("WriteMeshScarecrowGLB C: %v", err)
	}
	rawC, err := os.ReadFile(outC)
	if err != nil {
		t.Fatalf("read C: %v", err)
	}
	if bytes.Equal(rawA, rawC) {
		t.Fatalf("expected different GLB output for different seeds")
	}
}

func TestMeshScarecrowValidationErrors(t *testing.T) {
	bad := []MeshScarecrowOptions{
		{Style: "snowman"},
		{Style: "farm", Height: -0.5},
		{Style: "farm", Height: math.NaN()},
		{Style: "farm", Height: math.Inf(1)},
		{Style: "farm", WoodColor: "brown"},
		{Style: "farm", ClothColor: "#12345"},
		{Style: "farm", AccentColor: "#gggggg"},
	}
	for i, opts := range bad {
		if _, _, err := BuildMeshScarecrow(opts); err == nil {
			t.Fatalf("case %d (%+v): expected error, got nil", i, opts)
		}
	}

	if _, err := WriteMeshScarecrowGLB("", DefaultMeshScarecrowOptions()); err == nil {
		t.Fatalf("expected error on empty output path")
	}
}
