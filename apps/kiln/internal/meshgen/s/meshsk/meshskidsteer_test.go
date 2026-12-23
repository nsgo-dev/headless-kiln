package meshsk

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

func TestMeshSkidSteerAllStyles(t *testing.T) {
	dir := t.TempDir()
	styles := []string{"bucket", "tracked", "breaker"}

	for _, style := range styles {
		t.Run(style, func(t *testing.T) {
			outPath := filepath.Join(dir, style+".glb")
			var stdout, stderr bytes.Buffer
			if code := Run([]string{
				"gen", "mesh", "skidsteer",
				"-style", style,
				"-width", "1.80",
				"-depth", "3.25",
				"-height", "2.10",
				"-lift", "0.20",
				"-lit=true",
				"-seed", "7",
				"-json",
				"-o", outPath,
			}, nil, &stdout, &stderr); code != ExitOK {
				t.Fatalf("gen mesh skidsteer %s exit %d, stderr=%s stdout=%s", style, code, stderr.String(), stdout.String())
			}

			var doc mskdsResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != outPath ||
				doc.Style != style || !doc.Lit || math.Abs(doc.Lift-0.20) > 1e-6 ||
				doc.Vertices <= 0 || doc.Triangles <= 0 || doc.Submeshes < 8 {
				t.Fatalf("unexpected doc for %s: %+v", style, doc)
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-4 {
				t.Fatalf("style %s not grounded on y=0: min=%v", style, doc.BoundsMin)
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

			built, _, err := mskdsBuildScene(mskdsOptions{
				Style:  style,
				Width:  1.80,
				Depth:  3.25,
				Height: 2.10,
				Lift:   0.20,
				Lit:    true,
				Seed:   7,
			})
			if err != nil {
				t.Fatalf("mskdsBuildScene(%s): %v", style, err)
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
							t.Fatalf("style %s part %d non-finite UV %v", style, p.MeshID, uv)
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

func TestMeshSkidSteerLiftAndLitVariations(t *testing.T) {
	dir := t.TempDir()

	for _, style := range []string{"bucket", "tracked", "breaker"} {
		_, repLow, err := mskdsBuildScene(mskdsOptions{
			Style: style, Width: mskdsDefaultWidth, Depth: mskdsDefaultDepth, Height: mskdsDefaultHeight,
			Lift: 0.0, Lit: true, Seed: 3,
		})
		if err != nil {
			t.Fatalf("%s low lift build: %v", style, err)
		}
		_, repHigh, err := mskdsBuildScene(mskdsOptions{
			Style: style, Width: mskdsDefaultWidth, Depth: mskdsDefaultDepth, Height: mskdsDefaultHeight,
			Lift: 1.0, Lit: true, Seed: 3,
		})
		if err != nil {
			t.Fatalf("%s high lift build: %v", style, err)
		}
		if repHigh.BoundsMax[1] <= repLow.BoundsMax[1]+0.3 {
			t.Fatalf("%s: expected high lift maxY (%.3f) > low lift maxY (%.3f) + 0.3",
				style, repHigh.BoundsMax[1], repLow.BoundsMax[1])
		}
		if math.Abs(repLow.BoundsMin[1]) > 1e-4 || math.Abs(repHigh.BoundsMin[1]) > 1e-4 {
			t.Fatalf("%s: expected grounded minY=0, got low=%v high=%v", style, repLow.BoundsMin, repHigh.BoundsMin)
		}
	}

	// Verify -lit=true vs -lit=false changes emissive material output.
	builtLit, _, err := mskdsBuildScene(mskdsOptions{
		Style: "bucket", Width: mskdsDefaultWidth, Depth: mskdsDefaultDepth, Height: mskdsDefaultHeight,
		Lift: 0.0, Lit: true, Seed: 1,
	})
	if err != nil {
		t.Fatalf("lit build: %v", err)
	}
	builtDark, _, err := mskdsBuildScene(mskdsOptions{
		Style: "bucket", Width: mskdsDefaultWidth, Depth: mskdsDefaultDepth, Height: mskdsDefaultHeight,
		Lift: 0.0, Lit: false, Seed: 1,
	})
	if err != nil {
		t.Fatalf("unlit build: %v", err)
	}

	litEmissive := 0
	for _, p := range builtLit.Drawables[0].Parts {
		if p.Material.Emissive.X > 0 || p.Material.Emissive.Y > 0 || p.Material.Emissive.Z > 0 {
			litEmissive++
		}
	}
	darkEmissive := 0
	for _, p := range builtDark.Drawables[0].Parts {
		if p.Material.Emissive.X > 0 || p.Material.Emissive.Y > 0 || p.Material.Emissive.Z > 0 {
			darkEmissive++
		}
	}
	if litEmissive != 2 || darkEmissive != 0 {
		t.Fatalf("expected 2 emissive materials when lit and 0 when unlit, got lit=%d dark=%d", litEmissive, darkEmissive)
	}

	// Verify plain-text stdout output.
	outPath := filepath.Join(dir, "tracked-plain.glb")
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "skidsteer",
		"-style", "tracked",
		"-lift", "0.5",
		"-lit=false",
		"-o", outPath,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("plain run exit %d, stderr=%s", code, stderr.String())
	}
	out := stdout.String()
	if !strings.Contains(out, outPath) || !strings.Contains(out, "style=tracked") ||
		!strings.Contains(out, "lift=0.50") || !strings.Contains(out, "lit=false") {
		t.Fatalf("unexpected plain stdout: %q", out)
	}
}

func TestMeshSkidSteerDeterminism(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")

	for _, out := range []string{outA, outB} {
		var stdout, stderr bytes.Buffer
		if code := Run([]string{
			"gen", "mesh", "skidsteer", "-style", "breaker", "-lift", "0.4", "-seed", "42", "-o", out,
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

func TestMeshSkidSteerUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "skidsteer"},
		{"gen", "mesh", "skidsteer", "extra.glb", "-o", outPath},
		{"gen", "mesh", "skidsteer", "-style", "unknown", "-o", outPath},
		{"gen", "mesh", "skidsteer", "-width", "0", "-o", outPath},
		{"gen", "mesh", "skidsteer", "-depth", "-1", "-o", outPath},
		{"gen", "mesh", "skidsteer", "-height", "0", "-o", outPath},
		{"gen", "mesh", "skidsteer", "-lift", "-0.1", "-o", outPath},
		{"gen", "mesh", "skidsteer", "-lift", "1.1", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
