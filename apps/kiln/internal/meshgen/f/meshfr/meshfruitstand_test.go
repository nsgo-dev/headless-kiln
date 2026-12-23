package meshfr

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

func TestMeshFruitStandAllStylesAndMeshValidity(t *testing.T) {
	dir := t.TempDir()

	styles := []string{"market", "bazaar", "nightmarket"}
	for _, style := range styles {
		t.Run(style, func(t *testing.T) {
			outPath := filepath.Join(dir, style+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "mesh", "fruitstand",
				"-style", style,
				"-seed", "42",
				"-json",
				"-o", outPath,
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("gen mesh fruitstand %s exit %d, stderr=%s stdout=%s", style, code, stderr.String(), stdout.String())
			}

			var doc mfrsResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json for %s: %v\n%s", style, err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != outPath ||
				doc.Style != style || !doc.Canopy || !doc.Produce || !doc.Props || !doc.Lit || doc.Seed != 42 {
				t.Fatalf("unexpected doc for %s: %+v", style, doc)
			}
			if doc.FruitCount < 20 || doc.Vertices == 0 || doc.Triangles == 0 || doc.Submeshes < 10 || len(doc.Materials) != doc.Submeshes {
				t.Fatalf("unexpected mesh stats for %s: fruits=%d verts=%d tris=%d submeshes=%d mats=%v",
					style, doc.FruitCount, doc.Vertices, doc.Triangles, doc.Submeshes, doc.Materials)
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-5 {
				t.Fatalf("%s not grounded at y=0: boundsMin=%v", style, doc.BoundsMin)
			}
			if doc.BoundsMax[1] < 1.8 {
				t.Fatalf("%s height too small: boundsMax=%v", style, doc.BoundsMax)
			}

			raw, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read %s glb: %v", style, err)
			}
			g, err := gltf.Load(raw, nil)
			if err != nil {
				t.Fatalf("gltf.Load %s failed: %v", style, err)
			}
			if len(g.Materials) != doc.Submeshes {
				t.Fatalf("%s glTF material count %d != report submeshes %d", style, len(g.Materials), doc.Submeshes)
			}

			// Verify mesh geometry validity directly via builder.
			built, _, err := mfrsBuild(mfrsOptions{
				Style:   style,
				Canopy:  true,
				Produce: true,
				Props:   true,
				Lit:     true,
				Seed:    42,
			})
			if err != nil {
				t.Fatalf("mfrsBuild %s: %v", style, err)
			}
			for _, d := range built.Drawables {
				for _, part := range d.Parts {
					nVerts := uint32(len(part.Mesh.Positions))
					if len(part.Mesh.Normals) != int(nVerts) || len(part.Mesh.UVs) != int(nVerts) {
						t.Fatalf("%s part %s attribute count mismatch", style, part.Material.Name)
					}
					if len(part.Mesh.Indices)%3 != 0 {
						t.Fatalf("%s part %s indices not multiple of 3", style, part.Material.Name)
					}
					for _, idx := range part.Mesh.Indices {
						if idx >= nVerts {
							t.Fatalf("%s part %s index %d out of bounds (%d)", style, part.Material.Name, idx, nVerts)
						}
					}
					for _, v := range part.Mesh.Positions {
						if math.IsNaN(float64(v.X)) || math.IsNaN(float64(v.Y)) || math.IsNaN(float64(v.Z)) ||
							math.IsInf(float64(v.X), 0) || math.IsInf(float64(v.Y), 0) || math.IsInf(float64(v.Z), 0) {
							t.Fatalf("%s part %s has non-finite vertex %v", style, part.Material.Name, v)
						}
					}
					for _, n := range part.Mesh.Normals {
						nLen := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
						if math.Abs(nLen-1.0) > 1e-3 {
							t.Fatalf("%s part %s non-unit normal %v (len=%v)", style, part.Material.Name, n, nLen)
						}
					}
				}
			}
		})
	}
}

func TestMeshFruitStandFlagsAndDimensions(t *testing.T) {
	dir := t.TempDir()

	// Compare full market stall vs bare stall (-canopy=false -produce=false -props=false).
	_, fullRep, err := mfrsBuild(mfrsOptions{
		Style:   "market",
		Canopy:  true,
		Produce: true,
		Props:   true,
		Lit:     true,
		Seed:    7,
	})
	if err != nil {
		t.Fatalf("full build: %v", err)
	}
	_, bareRep, err := mfrsBuild(mfrsOptions{
		Style:   "market",
		Canopy:  false,
		Produce: false,
		Props:   false,
		Lit:     false,
		Seed:    7,
	})
	if err != nil {
		t.Fatalf("bare build: %v", err)
	}
	if bareRep.FruitCount != 0 {
		t.Fatalf("expected 0 fruits when -produce=false, got %d", bareRep.FruitCount)
	}
	if bareRep.Triangles >= fullRep.Triangles {
		t.Fatalf("expected bare tris (%d) < full tris (%d)", bareRep.Triangles, fullRep.Triangles)
	}

	// Verify -lit=false removes emissive from bulb material while keeping bulb mesh.
	builtLit, _, err := mfrsBuild(mfrsOptions{Style: "nightmarket", Canopy: true, Produce: true, Props: true, Lit: true, Seed: 3})
	if err != nil {
		t.Fatalf("lit build: %v", err)
	}
	builtUnlit, _, err := mfrsBuild(mfrsOptions{Style: "nightmarket", Canopy: true, Produce: true, Props: true, Lit: false, Seed: 3})
	if err != nil {
		t.Fatalf("unlit build: %v", err)
	}
	var litEmissive, unlitEmissive float32
	for _, part := range builtLit.Drawables[0].Parts {
		if part.Material.Name == "fruitstand_bulb" {
			litEmissive = part.Material.Emissive.X + part.Material.Emissive.Y + part.Material.Emissive.Z
		}
	}
	for _, part := range builtUnlit.Drawables[0].Parts {
		if part.Material.Name == "fruitstand_bulb" {
			unlitEmissive = part.Material.Emissive.X + part.Material.Emissive.Y + part.Material.Emissive.Z
		}
	}
	if litEmissive <= 0 || unlitEmissive != 0 {
		t.Fatalf("expected lit bulb emissive > 0 and unlit == 0, got lit=%v unlit=%v", litEmissive, unlitEmissive)
	}

	// Verify custom dimensions and human-readable CLI output.
	outPath := filepath.Join(dir, "custom.glb")
	var stdout, stderr bytes.Buffer
	code := Run([]string{
		"gen", "mesh", "fruitstand",
		"-style", "bazaar",
		"-width", "3.4",
		"-depth", "1.6",
		"-height", "2.9",
		"-o", outPath,
	}, nil, &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("custom dims exit %d, stderr=%s", code, stderr.String())
	}
	outText := stdout.String()
	if !strings.Contains(outText, outPath) || !strings.Contains(outText, "style=bazaar") || !strings.Contains(outText, "3.40x1.60x2.90m") {
		t.Fatalf("unexpected stdout: %q", outText)
	}
}

func TestMeshFruitStandDeterminism(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")
	outC := filepath.Join(dir, "c.glb")

	opts1 := mfrsOptions{Style: "market", Canopy: true, Produce: true, Props: true, Lit: true, Seed: 101}
	opts2 := mfrsOptions{Style: "market", Canopy: true, Produce: true, Props: true, Lit: true, Seed: 202}

	if _, err := mfrsWriteGLB(outA, opts1); err != nil {
		t.Fatalf("write a: %v", err)
	}
	if _, err := mfrsWriteGLB(outB, opts1); err != nil {
		t.Fatalf("write b: %v", err)
	}
	if _, err := mfrsWriteGLB(outC, opts2); err != nil {
		t.Fatalf("write c: %v", err)
	}

	rawA, err := os.ReadFile(outA)
	if err != nil {
		t.Fatalf("read a: %v", err)
	}
	rawB, err := os.ReadFile(outB)
	if err != nil {
		t.Fatalf("read b: %v", err)
	}
	rawC, err := os.ReadFile(outC)
	if err != nil {
		t.Fatalf("read c: %v", err)
	}

	if !bytes.Equal(rawA, rawB) {
		t.Fatalf("expected deterministic identical GLBs for same seed")
	}
	if bytes.Equal(rawA, rawC) {
		t.Fatalf("expected distinct GLBs for different seeds")
	}
}

func TestMeshFruitStandUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "err.glb")

	cases := []struct {
		name string
		args []string
	}{
		{"missing_out", []string{"gen", "mesh", "fruitstand"}},
		{"bad_style", []string{"gen", "mesh", "fruitstand", "-style", "unknown", "-o", outPath}},
		{"bad_width", []string{"gen", "mesh", "fruitstand", "-width", "-1", "-o", outPath}},
		{"bad_depth", []string{"gen", "mesh", "fruitstand", "-depth", "99", "-o", outPath}},
		{"bad_height", []string{"gen", "mesh", "fruitstand", "-height", "0.2", "-o", outPath}},
		{"extra_positional", []string{"gen", "mesh", "fruitstand", "-o", outPath, "extra"}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			code := Run(tc.args, nil, &stdout, &stderr)
			if code != ExitUsage {
				t.Fatalf("%s: expected ExitUsage (%d), got %d (stderr=%s)", tc.name, ExitUsage, code, stderr.String())
			}
		})
	}
}
