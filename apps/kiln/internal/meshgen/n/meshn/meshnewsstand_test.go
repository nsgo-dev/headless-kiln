package meshn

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

func TestMeshNewsstandAllStylesAndMeshValidity(t *testing.T) {
	styles := []string{"nyc", "parisian", "tokyo"}
	for _, style := range styles {
		t.Run(style, func(t *testing.T) {
			built, doc, err := mnwsBuild(mnwsOptions{
				style: style,
				lit:   true,
				seed:  42,
			})
			if err != nil {
				t.Fatalf("mnwsBuild(%s): %v", style, err)
			}
			if doc.Style != style || doc.Vertices <= 0 || doc.Triangles <= 0 || doc.Submeshes < 8 {
				t.Fatalf("unexpected report for %s: %+v", style, doc)
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-4 {
				t.Fatalf("style %s not grounded at y=0: boundsMin=%v", style, doc.BoundsMin)
			}
			if doc.BoundsMax[1] < 2.0 {
				t.Fatalf("style %s height unexpectedly low: boundsMax=%v", style, doc.BoundsMax)
			}

			for _, d := range built.Drawables {
				for _, p := range d.Parts {
					nVerts := len(p.Mesh.Positions)
					if nVerts == 0 || len(p.Mesh.Normals) != nVerts || len(p.Mesh.UVs) != nVerts {
						t.Fatalf("style %s part %s attribute length mismatch", style, p.Material.Name)
					}
					if len(p.Mesh.Indices) == 0 || len(p.Mesh.Indices)%3 != 0 {
						t.Fatalf("style %s part %s invalid index count %d", style, p.Material.Name, len(p.Mesh.Indices))
					}
					for i, pos := range p.Mesh.Positions {
						if math.IsNaN(float64(pos.X)) || math.IsNaN(float64(pos.Y)) || math.IsNaN(float64(pos.Z)) ||
							math.IsInf(float64(pos.X), 0) || math.IsInf(float64(pos.Y), 0) || math.IsInf(float64(pos.Z), 0) {
							t.Fatalf("style %s part %s vertex %d non-finite: %+v", style, p.Material.Name, i, pos)
						}
						if pos.Y < -1e-4 {
							t.Fatalf("style %s part %s vertex %d below ground: y=%v", style, p.Material.Name, i, pos.Y)
						}
					}
					for i, n := range p.Mesh.Normals {
						l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
						if math.IsNaN(l) || math.Abs(l-1.0) > 1e-2 {
							t.Fatalf("style %s part %s normal %d not unit length: len=%v", style, p.Material.Name, i, l)
						}
					}
					for i, uv := range p.Mesh.UVs {
						if math.IsNaN(float64(uv.X)) || math.IsNaN(float64(uv.Y)) ||
							math.IsInf(float64(uv.X), 0) || math.IsInf(float64(uv.Y), 0) {
							t.Fatalf("style %s part %s uv %d non-finite: %+v", style, p.Material.Name, i, uv)
						}
					}
					for _, idx := range p.Mesh.Indices {
						if int(idx) >= nVerts {
							t.Fatalf("style %s part %s index %d out of range %d", style, p.Material.Name, idx, nVerts)
						}
					}
				}
			}
		})
	}
}

func TestMeshNewsstandLitToggleAndDimensions(t *testing.T) {
	// Lit vs unlit signbox emissive behavior across all styles.
	for _, style := range []string{"nyc", "parisian", "tokyo"} {
		litBuilt, _, err := mnwsBuild(mnwsOptions{style: style, lit: true, seed: 7})
		if err != nil {
			t.Fatalf("lit build %s: %v", style, err)
		}
		unlitBuilt, _, err := mnwsBuild(mnwsOptions{style: style, lit: false, seed: 7})
		if err != nil {
			t.Fatalf("unlit build %s: %v", style, err)
		}
		var litEmissive, unlitEmissive float32
		for _, p := range litBuilt.Drawables[0].Parts {
			if p.Material.Name == "newsstand_sign" {
				litEmissive = p.Material.Emissive.X + p.Material.Emissive.Y + p.Material.Emissive.Z
			}
		}
		for _, p := range unlitBuilt.Drawables[0].Parts {
			if p.Material.Name == "newsstand_sign" {
				unlitEmissive = p.Material.Emissive.X + p.Material.Emissive.Y + p.Material.Emissive.Z
			}
		}
		if litEmissive <= 0 || unlitEmissive != 0 {
			t.Fatalf("style %s: expected lit emissive > 0 (%v) and unlit == 0 (%v)", style, litEmissive, unlitEmissive)
		}
	}

	// Custom dimensions produce taller/wider bounds while remaining grounded.
	_, baseDoc, err := mnwsBuild(mnwsOptions{style: "nyc", lit: true, seed: 1})
	if err != nil {
		t.Fatalf("base build: %v", err)
	}
	_, tallDoc, err := mnwsBuild(mnwsOptions{style: "nyc", width: 4.2, depth: 2.0, height: 3.4, lit: true, seed: 1})
	if err != nil {
		t.Fatalf("tall build: %v", err)
	}
	if math.Abs(tallDoc.BoundsMin[1]) > 1e-4 {
		t.Fatalf("custom dims not grounded: %v", tallDoc.BoundsMin)
	}
	if tallDoc.BoundsMax[1] <= baseDoc.BoundsMax[1]+0.5 {
		t.Fatalf("expected taller boundsMax[1] (%v) > base (%v)", tallDoc.BoundsMax[1], baseDoc.BoundsMax[1])
	}
	if (tallDoc.BoundsMax[0] - tallDoc.BoundsMin[0]) <= (baseDoc.BoundsMax[0] - baseDoc.BoundsMin[0]) {
		t.Fatalf("expected wider X span for custom width")
	}

	// Parisian cupola should be significantly taller than compact Tokyo station kiosk by default.
	_, parisDoc, err := mnwsBuild(mnwsOptions{style: "parisian", lit: true, seed: 1})
	if err != nil {
		t.Fatalf("paris build: %v", err)
	}
	_, tokyoDoc, err := mnwsBuild(mnwsOptions{style: "tokyo", lit: true, seed: 1})
	if err != nil {
		t.Fatalf("tokyo build: %v", err)
	}
	if parisDoc.BoundsMax[1] <= tokyoDoc.BoundsMax[1]+1.0 {
		t.Fatalf("expected parisian cupola (%v) taller than tokyo booth (%v)", parisDoc.BoundsMax[1], tokyoDoc.BoundsMax[1])
	}
}

func TestMeshNewsstandDeterminismAndCLI(t *testing.T) {
	dir := t.TempDir()
	out1 := filepath.Join(dir, "nyc_1.glb")
	out2 := filepath.Join(dir, "nyc_2.glb")

	runJSON := func(out string) mnwsResult {
		var stdout, stderr bytes.Buffer
		args := []string{
			"gen", "mesh", "newsstand",
			"-style", "nyc",
			"-width", "3.4",
			"-depth", "1.7",
			"-height", "2.8",
			"-lit=true",
			"-seed", "99",
			"-json",
			"-o", out,
		}
		if code := Run(args, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("gen mesh newsstand exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
		}
		var doc mnwsResult
		if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
			t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
		}
		return doc
	}

	doc1 := runJSON(out1)
	doc2 := runJSON(out2)

	if !doc1.OK || doc1.Command != "gen" || doc1.Output != out1 ||
		doc1.Style != "nyc" || doc1.Vertices <= 0 || doc1.Triangles <= 0 {
		t.Fatalf("unexpected doc1: %+v", doc1)
	}
	if doc1.Vertices != doc2.Vertices || doc1.Triangles != doc2.Triangles || doc1.BoundsMax != doc2.BoundsMax {
		t.Fatalf("non-deterministic reports: %+v vs %+v", doc1, doc2)
	}

	b1, err := os.ReadFile(out1)
	if err != nil {
		t.Fatalf("read out1: %v", err)
	}
	b2, err := os.ReadFile(out2)
	if err != nil {
		t.Fatalf("read out2: %v", err)
	}
	if !bytes.Equal(b1, b2) {
		t.Fatalf("expected identical deterministic GLB bytes")
	}

	g, err := gltf.Load(b1, nil)
	if err != nil {
		t.Fatalf("gltf.Load failed: %v", err)
	}
	if len(g.Materials) != doc1.Submeshes {
		t.Fatalf("expected %d materials in GLB, got %d", doc1.Submeshes, len(g.Materials))
	}

	// Plain-text run for Parisian and Tokyo styles.
	for _, st := range []string{"parisian", "tokyo"} {
		outSt := filepath.Join(dir, st+".glb")
		var stdout, stderr bytes.Buffer
		if code := Run([]string{
			"gen", "mesh", "newsstand",
			"-style", st,
			"-lit=false",
			"-o", outSt,
		}, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("gen mesh newsstand %s exit %d, stderr=%s", st, code, stderr.String())
		}
		if !strings.Contains(stdout.String(), outSt) || !strings.Contains(stdout.String(), "style="+st) {
			t.Fatalf("unexpected plain stdout for %s: %q", st, stdout.String())
		}
	}
}

func TestMeshNewsstandCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "newsstand"},
		{"gen", "mesh", "newsstand", "extra.glb", "-o", outPath},
		{"gen", "mesh", "newsstand", "-style", "london", "-o", outPath},
		{"gen", "mesh", "newsstand", "-width", "-1", "-o", outPath},
		{"gen", "mesh", "newsstand", "-depth", "-0.5", "-o", outPath},
		{"gen", "mesh", "newsstand", "-height", "-2", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
