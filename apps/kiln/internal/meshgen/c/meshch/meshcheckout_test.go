package meshch

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenedistillery"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/marina/scenemarina"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenevertex"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestMeshCheckoutPresetsAndValidity(t *testing.T) {
	presets := []string{"supermarket", "selfcheckout", "convenience", "express", "fastfood", "cyber"}
	for _, preset := range presets {
		t.Run(preset, func(t *testing.T) {
			built, rep, err := mchkBuild(mchkOptions{
				Preset: preset,
				Color:  "blue",
				Scale:  1.0,
				Items:  true,
				Lit:    true,
				Seed:   1,
			})
			if err != nil {
				t.Fatalf("mchkBuild(%s): %v", preset, err)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 || rep.Submeshes < 5 {
				t.Fatalf("unexpected report for %s: %+v", preset, rep)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-5 {
				t.Fatalf("%s not grounded on y=0: boundsMin=%v", preset, rep.BoundsMin)
			}
			if rep.BoundsMax[1] <= 0.8 {
				t.Fatalf("%s unexpectedly short: boundsMax=%v", preset, rep.BoundsMax)
			}

			for _, dr := range built.Drawables {
				for _, part := range dr.Parts {
					m := part.Mesh
					if len(m.Positions) == 0 || len(m.Indices) == 0 || len(m.Indices)%3 != 0 {
						t.Fatalf("%s part %d has invalid vertex/index counts", preset, part.MeshID)
					}
					if len(m.Normals) != len(m.Positions) || len(m.UVs) != len(m.Positions) {
						t.Fatalf("%s part %d attribute length mismatch", preset, part.MeshID)
					}
					for i, p := range m.Positions {
						if math.IsNaN(float64(p.X)) || math.IsNaN(float64(p.Y)) || math.IsNaN(float64(p.Z)) ||
							math.IsInf(float64(p.X), 0) || math.IsInf(float64(p.Y), 0) || math.IsInf(float64(p.Z), 0) {
							t.Fatalf("%s part %d vertex %d non-finite: %v", preset, part.MeshID, i, p)
						}
					}
					for i, n := range m.Normals {
						l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
						if math.IsNaN(l) || math.Abs(l-1.0) > 1e-3 {
							t.Fatalf("%s part %d normal %d not unit length (len=%v): %v", preset, part.MeshID, i, l, n)
						}
					}
					vCount := uint32(len(m.Positions))
					for i := 0; i < len(m.Indices); i += 3 {
						i0, i1, i2 := m.Indices[i], m.Indices[i+1], m.Indices[i+2]
						if i0 >= vCount || i1 >= vCount || i2 >= vCount {
							t.Fatalf("%s part %d index out of range", preset, part.MeshID)
						}
						if i0 == i1 || i1 == i2 || i0 == i2 {
							t.Fatalf("%s part %d degenerate triangle at %d", preset, part.MeshID, i)
						}
					}
				}
			}

			glb, _, err := sceneexportglb.ExportGLB(built, nil)
			if err != nil {
				t.Fatalf("ExportGLB(%s): %v", preset, err)
			}
			g, err := gltf.Load(glb, nil)
			if err != nil {
				t.Fatalf("gltf.Load(%s): %v", preset, err)
			}
			if len(g.Materials) != rep.Submeshes {
				t.Fatalf("%s: gltf materials=%d, want %d", preset, len(g.Materials), rep.Submeshes)
			}
		})
	}
}

func TestMeshCheckoutFlagsAndDeterminism(t *testing.T) {
	// Determinism: identical options produce byte-identical GLBs.
	opts := mchkOptions{Preset: "supermarket", Color: "red", Scale: 1.0, Items: true, Lit: true, Seed: 42}
	b1, _, err := mchkBuild(opts)
	if err != nil {
		t.Fatalf("build 1: %v", err)
	}
	b2, _, err := mchkBuild(opts)
	if err != nil {
		t.Fatalf("build 2: %v", err)
	}
	glb1, _, err := sceneexportglb.ExportGLB(b1, nil)
	if err != nil {
		t.Fatalf("export 1: %v", err)
	}
	glb2, _, err := sceneexportglb.ExportGLB(b2, nil)
	if err != nil {
		t.Fatalf("export 2: %v", err)
	}
	if !bytes.Equal(glb1, glb2) {
		t.Fatalf("expected deterministic byte-identical GLB output")
	}

	// Items toggle reduces triangle count when disabled.
	_, repWithItems, err := mchkBuild(mchkOptions{Preset: "supermarket", Color: "blue", Scale: 1.0, Items: true, Lit: true, Seed: 1})
	if err != nil {
		t.Fatalf("build with items: %v", err)
	}
	_, repNoItems, err := mchkBuild(mchkOptions{Preset: "supermarket", Color: "blue", Scale: 1.0, Items: false, Lit: true, Seed: 1})
	if err != nil {
		t.Fatalf("build without items: %v", err)
	}
	if repNoItems.Triangles >= repWithItems.Triangles {
		t.Fatalf("expected -items=false (%d tris) < -items=true (%d tris)", repNoItems.Triangles, repWithItems.Triangles)
	}

	// Scale multiplies bounds proportionally while remaining grounded.
	_, repScaled, err := mchkBuild(mchkOptions{Preset: "express", Color: "green", Scale: 1.5, Items: true, Lit: true, Seed: 1})
	if err != nil {
		t.Fatalf("build scaled: %v", err)
	}
	_, repBase, err := mchkBuild(mchkOptions{Preset: "express", Color: "green", Scale: 1.0, Items: true, Lit: true, Seed: 1})
	if err != nil {
		t.Fatalf("build base: %v", err)
	}
	if math.Abs(repScaled.BoundsMin[1]) > 1e-5 {
		t.Fatalf("scaled mesh not grounded: %v", repScaled.BoundsMin)
	}
	if math.Abs(repScaled.BoundsMax[1]-repBase.BoundsMax[1]*1.5) > 1e-4 {
		t.Fatalf("scaled height mismatch: got %v, want %v", repScaled.BoundsMax[1], repBase.BoundsMax[1]*1.5)
	}

	// Lit toggle controls emissive on checkout_glow material.
	bLit, _, err := mchkBuild(mchkOptions{Preset: "cyber", Color: "cyber", Scale: 1.0, Items: true, Lit: true, Seed: 3})
	if err != nil {
		t.Fatalf("build lit: %v", err)
	}
	bUnlit, _, err := mchkBuild(mchkOptions{Preset: "cyber", Color: "cyber", Scale: 1.0, Items: true, Lit: false, Seed: 3})
	if err != nil {
		t.Fatalf("build unlit: %v", err)
	}
	var litEm, unlitEm float32
	for _, p := range bLit.Drawables[0].Parts {
		if p.Material.Name == "checkout_glow" {
			litEm = p.Material.Emissive.X + p.Material.Emissive.Y + p.Material.Emissive.Z
		}
	}
	for _, p := range bUnlit.Drawables[0].Parts {
		if p.Material.Name == "checkout_glow" {
			unlitEm = p.Material.Emissive.X + p.Material.Emissive.Y + p.Material.Emissive.Z
		}
	}
	if litEm <= 0 || unlitEm != 0 {
		t.Fatalf("expected lit emissive > 0 (%v) and unlit emissive == 0 (%v)", litEm, unlitEm)
	}

	// All color themes build cleanly.
	for _, col := range []string{"blue", "red", "green", "gray", "cyber"} {
		if _, _, err := mchkBuild(mchkOptions{Preset: "selfcheckout", Color: col, Scale: 1.0, Items: true, Lit: true, Seed: 5}); err != nil {
			t.Fatalf("color %s failed: %v", col, err)
		}
	}
}

func TestMeshCheckoutCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outSuper := filepath.Join(dir, "supermarket.glb")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "checkout",
		"-preset", "supermarket",
		"-color", "blue",
		"-scale", "1.1",
		"-items=true",
		"-lit=true",
		"-seed", "7",
		"-json",
		"-out", outSuper,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshcheckout supermarket exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mchkResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outSuper ||
		doc.Preset != "supermarket" || doc.Color != "blue" || !doc.Items || !doc.Lit ||
		doc.Seed != 7 || doc.Vertices <= 0 || doc.Triangles <= 0 || doc.Submeshes < 6 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if math.Abs(doc.BoundsMin[1]) > 1e-4 {
		t.Fatalf("expected grounded boundsMin.Y=0, got %v", doc.BoundsMin)
	}

	data, err := os.ReadFile(outSuper)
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

	// Plain text run for convenience counter without items.
	outConv := filepath.Join(dir, "convenience.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "checkout",
		"-preset", "convenience",
		"-color", "green",
		"-items=false",
		"-lit=false",
		"-out", outConv,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshcheckout convenience exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outConv) ||
		!strings.Contains(stdout.String(), "preset=convenience") ||
		!strings.Contains(stdout.String(), "items=false") ||
		!strings.Contains(stdout.String(), "lit=false") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshCheckoutCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "checkout"},
		{"gen", "mesh", "checkout", "extra.glb", "-out", outPath},
		{"gen", "mesh", "checkout", "-preset", "unknown", "-out", outPath},
		{"gen", "mesh", "checkout", "-color", "purple", "-out", outPath},
		{"gen", "mesh", "checkout", "-scale", "0", "-out", outPath},
		{"gen", "mesh", "checkout", "-scale", "-1", "-out", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
