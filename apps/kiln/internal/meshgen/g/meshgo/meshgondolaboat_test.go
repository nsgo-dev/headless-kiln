package meshgo

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestMeshGondolaBoatAllStylesAndMeshValidity(t *testing.T) {
	styles := []string{"classic", "felze", "festival"}
	dir := t.TempDir()

	for _, style := range styles {
		t.Run(style, func(t *testing.T) {
			outPath := filepath.Join(dir, style+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "mesh", "gondolaboat",
				"-style", style,
				"-seed", "42",
				"-json",
				"-o", outPath,
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("gen mesh gondolaboat %s exit %d, stderr=%s stdout=%s", style, code, stderr.String(), stdout.String())
			}

			var doc mgndbResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != outPath || doc.Style != style {
				t.Fatalf("unexpected doc: %+v", doc)
			}
			if !doc.Lit {
				t.Fatalf("expected default -lit=true, got false")
			}
			if doc.Vertices <= 0 || doc.Triangles <= 0 || doc.Submeshes < 7 {
				t.Fatalf("expected rich multi-material mesh, got verts=%d tris=%d submeshes=%d",
					doc.Vertices, doc.Triangles, doc.Submeshes)
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-4 {
				t.Fatalf("expected grounded boundsMin.Y=0, got %v", doc.BoundsMin)
			}
			if doc.BoundsMax[1] <= 0.8 {
				t.Fatalf("expected positive gondola height, got boundsMax=%v", doc.BoundsMax)
			}

			data, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read output glb: %v", err)
			}
			g, err := gltf.Load(data, nil)
			if err != nil {
				t.Fatalf("gltf.Load failed: %v", err)
			}
			if len(g.Materials) != doc.Submeshes {
				t.Fatalf("expected %d materials in GLB, got %d", doc.Submeshes, len(g.Materials))
			}

			built, _, err := mgndbBuildGondolaBoat(mgndbOptions{
				Style: style,
				Lit:   true,
				Seed:  42,
			})
			if err != nil {
				t.Fatalf("mgndbBuildGondolaBoat: %v", err)
			}
			for _, d := range built.Drawables {
				for _, p := range d.Parts {
					nVerts := len(p.Mesh.Positions)
					if nVerts == 0 || len(p.Mesh.Normals) != nVerts || len(p.Mesh.UVs) != nVerts {
						t.Fatalf("part %s mismatched attribute lengths", p.Material.Name)
					}
					if len(p.Mesh.Indices) == 0 || len(p.Mesh.Indices)%3 != 0 {
						t.Fatalf("part %s invalid index count %d", p.Material.Name, len(p.Mesh.Indices))
					}
					for _, pos := range p.Mesh.Positions {
						if math.IsNaN(float64(pos.X)) || math.IsNaN(float64(pos.Y)) || math.IsNaN(float64(pos.Z)) ||
							math.IsInf(float64(pos.X), 0) || math.IsInf(float64(pos.Y), 0) || math.IsInf(float64(pos.Z), 0) {
							t.Fatalf("part %s non-finite position %v", p.Material.Name, pos)
						}
					}
					for _, n := range p.Mesh.Normals {
						l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
						if math.Abs(l-1.0) > 1e-3 {
							t.Fatalf("part %s non-unit normal %v (len=%v)", p.Material.Name, n, l)
						}
					}
					for _, uv := range p.Mesh.UVs {
						if math.IsNaN(float64(uv.X)) || math.IsNaN(float64(uv.Y)) ||
							math.IsInf(float64(uv.X), 0) || math.IsInf(float64(uv.Y), 0) {
							t.Fatalf("part %s non-finite UV %v", p.Material.Name, uv)
						}
					}
					for _, idx := range p.Mesh.Indices {
						if int(idx) >= nVerts {
							t.Fatalf("part %s index %d out of range [0,%d)", p.Material.Name, idx, nVerts)
						}
					}
				}
			}
		})
	}
}

func TestMeshGondolaBoatDeterminismLitAndDimensions(t *testing.T) {
	dir := t.TempDir()

	// Determinism: identical flags and seed produce byte-identical GLBs.
	outA := filepath.Join(dir, "det_a.glb")
	outB := filepath.Join(dir, "det_b.glb")
	for _, out := range []string{outA, outB} {
		var stdout, stderr bytes.Buffer
		if code := Run([]string{
			"gen", "mesh", "gondolaboat",
			"-style", "festival",
			"-width", "1.65",
			"-depth", "12.00",
			"-height", "2.50",
			"-lit=true",
			"-seed", "99",
			"-o", out,
		}, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("determinism run failed (%d): stderr=%s", code, stderr.String())
		}
		if !strings.Contains(stdout.String(), "style=festival") || !strings.Contains(stdout.String(), "lit=true") {
			t.Fatalf("unexpected plain stdout: %q", stdout.String())
		}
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
		t.Fatalf("expected byte-identical deterministic GLBs, got %d vs %d bytes", len(bytesA), len(bytesB))
	}

	// -lit toggle changes lantern glass emissive material.
	builtLit, repLit, err := mgndbBuildGondolaBoat(mgndbOptions{Style: "classic", Lit: true, Seed: 7})
	if err != nil {
		t.Fatalf("build lit: %v", err)
	}
	builtDark, repDark, err := mgndbBuildGondolaBoat(mgndbOptions{Style: "classic", Lit: false, Seed: 7})
	if err != nil {
		t.Fatalf("build unlit: %v", err)
	}
	if !repLit.Lit || repDark.Lit {
		t.Fatalf("expected lit=true / lit=false in reports, got %t / %t", repLit.Lit, repDark.Lit)
	}
	findGlassEmissive := func(partsLen int, fn func(i int) (string, float32)) float32 {
		for i := 0; i < partsLen; i++ {
			name, em := fn(i)
			if name == "gondolaboat_lantern_glass" {
				return em
			}
		}
		return -1
	}
	litEm := findGlassEmissive(len(builtLit.Drawables[0].Parts), func(i int) (string, float32) {
		p := builtLit.Drawables[0].Parts[i]
		return p.Material.Name, p.Material.Emissive.X + p.Material.Emissive.Y + p.Material.Emissive.Z
	})
	darkEm := findGlassEmissive(len(builtDark.Drawables[0].Parts), func(i int) (string, float32) {
		p := builtDark.Drawables[0].Parts[i]
		return p.Material.Name, p.Material.Emissive.X + p.Material.Emissive.Y + p.Material.Emissive.Z
	})
	if litEm <= 0 || darkEm != 0 {
		t.Fatalf("expected lit emissive > 0 and unlit == 0, got lit=%v dark=%v", litEm, darkEm)
	}

	// Custom dimensions expand hull length and height while staying grounded.
	_, repDefault, err := mgndbBuildGondolaBoat(mgndbOptions{Style: "felze", Lit: true, Seed: 1})
	if err != nil {
		t.Fatalf("build felze default: %v", err)
	}
	_, repLarge, err := mgndbBuildGondolaBoat(mgndbOptions{Style: "felze", Width: 1.90, Depth: 13.50, Height: 2.60, Lit: true, Seed: 1})
	if err != nil {
		t.Fatalf("build felze large: %v", err)
	}
	if math.Abs(repLarge.BoundsMin[1]) > 1e-4 {
		t.Fatalf("expected grounded custom felze, boundsMin=%v", repLarge.BoundsMin)
	}
	if (repLarge.BoundsMax[2] - repLarge.BoundsMin[2]) <= (repDefault.BoundsMax[2] - repDefault.BoundsMin[2]) {
		t.Fatalf("expected larger depth span for custom dimensions: large=%v default=%v", repLarge.BoundsMax, repDefault.BoundsMax)
	}
	if repLarge.BoundsMax[1] <= repDefault.BoundsMax[1] {
		t.Fatalf("expected taller boundsMax.Y for custom height: large=%v default=%v", repLarge.BoundsMax[1], repDefault.BoundsMax[1])
	}

	// Festival and felze add richer superstructure geometry compared to classic open-deck gondola.
	_, repClassic, err := mgndbBuildGondolaBoat(mgndbOptions{Style: "classic", Lit: true, Seed: 1})
	if err != nil {
		t.Fatalf("build classic: %v", err)
	}
	_, repFestival, err := mgndbBuildGondolaBoat(mgndbOptions{Style: "festival", Lit: true, Seed: 1})
	if err != nil {
		t.Fatalf("build festival: %v", err)
	}
	if repFestival.Triangles <= repClassic.Triangles {
		t.Fatalf("expected festival triangles (%d) > classic triangles (%d)", repFestival.Triangles, repClassic.Triangles)
	}
	if repDefault.Triangles <= repClassic.Triangles {
		t.Fatalf("expected felze triangles (%d) > classic triangles (%d)", repDefault.Triangles, repClassic.Triangles)
	}
}

func TestMeshGondolaBoatUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "gondolaboat"},
		{"gen", "mesh", "gondolaboat", "extra.glb", "-o", outPath},
		{"gen", "mesh", "gondolaboat", "-style", "unknown", "-o", outPath},
		{"gen", "mesh", "gondolaboat", "-width", "0", "-o", outPath},
		{"gen", "mesh", "gondolaboat", "-width", "-1.5", "-o", outPath},
		{"gen", "mesh", "gondolaboat", "-depth", "0", "-o", outPath},
		{"gen", "mesh", "gondolaboat", "-depth", "-8", "-o", outPath},
		{"gen", "mesh", "gondolaboat", "-height", "0", "-o", outPath},
		{"gen", "mesh", "gondolaboat", "-height", "-2", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
