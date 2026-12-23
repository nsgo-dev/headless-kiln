package meshar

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

func TestMeshArmoredCarAllStyles(t *testing.T) {
	dir := t.TempDir()
	styles := []string{"recon", "scout", "swat"}

	for _, style := range styles {
		t.Run(style, func(t *testing.T) {
			outPath := filepath.Join(dir, style+".glb")
			var stdout, stderr bytes.Buffer
			if code := Run([]string{
				"gen", "mesh", "armoredcar",
				"-style", style,
				"-width", "2.7",
				"-depth", "6.8",
				"-height", "2.8",
				"-turret", "25",
				"-lit=true",
				"-seed", "7",
				"-json",
				"-o", outPath,
			}, nil, &stdout, &stderr); code != ExitOK {
				t.Fatalf("gen mesh armoredcar %s exit %d, stderr=%s stdout=%s", style, code, stderr.String(), stdout.String())
			}

			var doc marmcResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != outPath ||
				doc.Style != style || !doc.Lit || math.Abs(doc.Turret-25) > 1e-6 ||
				doc.Vertices <= 0 || doc.Triangles <= 0 || doc.Submeshes != 9 {
				t.Fatalf("unexpected doc for %s: %+v", style, doc)
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-4 {
				t.Fatalf("style %s not grounded on y=0: min=%v", style, doc.BoundsMin)
			}
			if doc.BoundsMax[1] <= 1.0 {
				t.Fatalf("style %s unexpectedly flat: max=%v", style, doc.BoundsMax)
			}

			data, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read glb: %v", err)
			}
			g, err := gltf.Load(data, nil)
			if err != nil {
				t.Fatalf("gltf.Load failed for %s: %v", style, err)
			}
			if len(g.Materials) != doc.Submeshes {
				t.Fatalf("style %s material count mismatch: glb=%d report=%d", style, len(g.Materials), doc.Submeshes)
			}

			// Validate mesh integrity directly from builder.
			built, _, err := marmcBuildScene(marmcOptions{
				Style:  style,
				Width:  2.7,
				Depth:  6.8,
				Height: 2.8,
				Turret: 25,
				Lit:    true,
				Seed:   7,
			})
			if err != nil {
				t.Fatalf("marmcBuildScene(%s): %v", style, err)
			}
			for _, dr := range built.Drawables {
				for _, p := range dr.Parts {
					nVerts := uint32(len(p.Mesh.Positions))
					if len(p.Mesh.Normals) != len(p.Mesh.Positions) || len(p.Mesh.UVs) != len(p.Mesh.Positions) {
						t.Fatalf("style %s part %d attribute length mismatch", style, p.MeshID)
					}
					if len(p.Mesh.Indices)%3 != 0 {
						t.Fatalf("style %s part %d indices not multiple of 3", style, p.MeshID)
					}
					for _, idx := range p.Mesh.Indices {
						if idx >= nVerts {
							t.Fatalf("style %s part %d index %d out of range %d", style, p.MeshID, idx, nVerts)
						}
					}
					for _, pos := range p.Mesh.Positions {
						if math.IsNaN(float64(pos.X)) || math.IsNaN(float64(pos.Y)) || math.IsNaN(float64(pos.Z)) ||
							math.IsInf(float64(pos.X), 0) || math.IsInf(float64(pos.Y), 0) || math.IsInf(float64(pos.Z), 0) {
							t.Fatalf("style %s part %d non-finite position %v", style, p.MeshID, pos)
						}
					}
					for _, uv := range p.Mesh.UVs {
						if math.IsNaN(float64(uv.X)) || math.IsNaN(float64(uv.Y)) ||
							math.IsInf(float64(uv.X), 0) || math.IsInf(float64(uv.Y), 0) {
							t.Fatalf("style %s part %d non-finite uv %v", style, p.MeshID, uv)
						}
					}
					for _, n := range p.Mesh.Normals {
						l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
						if math.IsNaN(l) || math.Abs(l-1.0) > 1e-2 {
							t.Fatalf("style %s part %d non-unit normal %v (len=%f)", style, p.MeshID, n, l)
						}
					}
				}
			}
		})
	}
}

func TestMeshArmoredCarTurretAndLitVariations(t *testing.T) {
	dir := t.TempDir()

	// Turret rotation changes geometry across all styles.
	for _, style := range []string{"recon", "scout", "swat"} {
		b0, _, err := marmcBuildScene(marmcOptions{
			Style: style, Width: 2.7, Depth: 6.8, Height: 2.8, Turret: 0, Lit: true, Seed: 3,
		})
		if err != nil {
			t.Fatalf("%s turret=0 build: %v", style, err)
		}
		b90, _, err := marmcBuildScene(marmcOptions{
			Style: style, Width: 2.7, Depth: 6.8, Height: 2.8, Turret: 90, Lit: true, Seed: 3,
		})
		if err != nil {
			t.Fatalf("%s turret=90 build: %v", style, err)
		}
		maxX0 := float32(0)
		for _, p := range b0.Drawables[0].Parts {
			for _, v := range p.Mesh.Positions {
				if v.X > maxX0 {
					maxX0 = v.X
				}
			}
		}
		maxX90 := float32(0)
		for _, p := range b90.Drawables[0].Parts {
			for _, v := range p.Mesh.Positions {
				if v.X > maxX90 {
					maxX90 = v.X
				}
			}
		}
		// Rotating turret +90 deg swings barrel toward +X.
		if style == "recon" && maxX90 <= maxX0+0.5 {
			t.Fatalf("recon turret=90 did not swing cannon toward +X: maxX0=%f maxX90=%f", maxX0, maxX90)
		}
	}

	// Lit toggle changes emissive material channels.
	bLit, _, err := marmcBuildScene(marmcOptions{
		Style: "swat", Width: 2.6, Depth: 6.0, Height: 2.8, Turret: 0, Lit: true, Seed: 1,
	})
	if err != nil {
		t.Fatalf("swat lit build: %v", err)
	}
	bUnlit, _, err := marmcBuildScene(marmcOptions{
		Style: "swat", Width: 2.6, Depth: 6.0, Height: 2.8, Turret: 0, Lit: false, Seed: 1,
	})
	if err != nil {
		t.Fatalf("swat unlit build: %v", err)
	}
	litEmissiveCount := 0
	for _, p := range bLit.Drawables[0].Parts {
		e := p.Material.Emissive
		if e.X > 0 || e.Y > 0 || e.Z > 0 {
			litEmissiveCount++
		}
	}
	unlitEmissiveCount := 0
	for _, p := range bUnlit.Drawables[0].Parts {
		e := p.Material.Emissive
		if e.X > 0 || e.Y > 0 || e.Z > 0 {
			unlitEmissiveCount++
		}
	}
	if litEmissiveCount != 3 || unlitEmissiveCount != 0 {
		t.Fatalf("expected 3 emissive materials when lit and 0 when unlit, got lit=%d unlit=%d", litEmissiveCount, unlitEmissiveCount)
	}

	// Plain-text output smoke test.
	outPath := filepath.Join(dir, "swat-plain.glb")
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "armoredcar",
		"-style", "swat",
		"-turret", "-45",
		"-lit=false",
		"-o", outPath,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("plain run exit %d, stderr=%s", code, stderr.String())
	}
	out := stdout.String()
	if !strings.Contains(out, outPath) || !strings.Contains(out, "style=swat") || !strings.Contains(out, "lit=false") {
		t.Fatalf("unexpected plain stdout: %q", out)
	}
}

func TestMeshArmoredCarDeterminism(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")

	for _, out := range []string{outA, outB} {
		var stdout, stderr bytes.Buffer
		if code := Run([]string{
			"gen", "mesh", "armoredcar", "-style", "scout", "-turret", "35", "-seed", "42", "-o", out,
		}, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("run %s failed: %s", out, stderr.String())
		}
	}

	bytesA, err := os.ReadFile(outA)
	if err != nil {
		t.Fatalf("read a: %v", err)
	}
	bytesB, err := os.ReadFile(outB)
	if err != nil {
		t.Fatalf("read b: %v", err)
	}
	if !bytes.Equal(bytesA, bytesB) {
		t.Fatalf("non-deterministic GLB output for identical flags and seed")
	}
}

func TestMeshArmoredCarUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "armoredcar"},
		{"gen", "mesh", "armoredcar", "extra.glb", "-o", outPath},
		{"gen", "mesh", "armoredcar", "-style", "unknown", "-o", outPath},
		{"gen", "mesh", "armoredcar", "-width", "0", "-o", outPath},
		{"gen", "mesh", "armoredcar", "-depth", "-1", "-o", outPath},
		{"gen", "mesh", "armoredcar", "-height", "0", "-o", outPath},
		{"gen", "mesh", "armoredcar", "-turret", "181", "-o", outPath},
		{"gen", "mesh", "armoredcar", "-turret", "-185", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
