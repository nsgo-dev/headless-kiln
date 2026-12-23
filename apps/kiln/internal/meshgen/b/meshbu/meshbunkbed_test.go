package meshbu

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

func TestMeshBunkBedAllStylesAndMeshValidity(t *testing.T) {
	dir := t.TempDir()

	styles := []struct {
		name         string
		expectedMats []string
	}{
		{
			name: "barracks",
			expectedMats: []string{
				"bunk_olive_steel",
				"bunk_dark_steel",
				"bunk_footlocker_olive",
				"bunk_canvas_mattress",
				"bunk_issue_pillow",
				"bunk_wool_blanket",
				"bunk_brass_hardware",
				"bunk_reading_sconce",
			},
		},
		{
			name: "cabin",
			expectedMats: []string{
				"bunk_pine_log",
				"bunk_dark_timber",
				"bunk_cedar_slats",
				"bunk_quilted_mattress",
				"bunk_linen_pillow",
				"bunk_plaid_quilt",
				"bunk_forged_iron",
				"bunk_cabin_sconce",
			},
		},
		{
			name: "scifi",
			expectedMats: []string{
				"bunk_hull_white",
				"bunk_gunmetal_bulkhead",
				"bunk_carbon_deck",
				"bunk_foam_pad",
				"bunk_headrest_bolster",
				"bunk_thermal_blanket",
				"bunk_amber_trim",
				"bunk_cyan_led",
			},
		},
	}

	for _, tc := range styles {
		t.Run(tc.name, func(t *testing.T) {
			outPath := filepath.Join(dir, tc.name+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "mesh", "bunkbed",
				"-style", tc.name,
				"-seed", "42",
				"-json",
				"-o", outPath,
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("gen mesh bunkbed %s exit %d, stderr=%s stdout=%s", tc.name, code, stderr.String(), stdout.String())
			}

			var doc mbnkbResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json for %s: %v\n%s", tc.name, err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != outPath ||
				doc.Style != tc.name || !doc.Bedding || !doc.Lit || doc.Seed != 42 {
				t.Fatalf("unexpected doc for %s: %+v", tc.name, doc)
			}
			if doc.Vertices == 0 || doc.Triangles == 0 || doc.Submeshes != len(tc.expectedMats) || len(doc.Materials) != doc.Submeshes {
				t.Fatalf("unexpected mesh stats for %s: verts=%d tris=%d submeshes=%d mats=%v",
					tc.name, doc.Vertices, doc.Triangles, doc.Submeshes, doc.Materials)
			}
			for i, wantMat := range tc.expectedMats {
				if doc.Materials[i] != wantMat {
					t.Fatalf("%s material[%d] = %q, want %q", tc.name, i, doc.Materials[i], wantMat)
				}
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-5 {
				t.Fatalf("%s not grounded at y=0: boundsMin=%v", tc.name, doc.BoundsMin)
			}
			if doc.BoundsMax[1] < 1.80 || doc.BoundsMax[1] > 2.05 {
				t.Fatalf("%s unexpected height: boundsMax=%v", tc.name, doc.BoundsMax)
			}

			raw, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read %s glb: %v", tc.name, err)
			}
			g, err := gltf.Load(raw, nil)
			if err != nil {
				t.Fatalf("gltf.Load %s failed: %v", tc.name, err)
			}
			if len(g.Materials) != doc.Submeshes {
				t.Fatalf("%s glTF material count %d != report submeshes %d", tc.name, len(g.Materials), doc.Submeshes)
			}

			// Verify mesh geometry validity directly via builder.
			built, _, err := mbnkbBuild(mbnkbOptions{
				Style:   tc.name,
				Width:   mbnkbDefaultWidth,
				Depth:   mbnkbDefaultDepth,
				Height:  mbnkbDefaultHeight,
				Bedding: true,
				Lit:     true,
				Seed:    42,
			})
			if err != nil {
				t.Fatalf("mbnkbBuild %s: %v", tc.name, err)
			}
			mbnkbAssertMeshValid(t, tc.name, built)
		})
	}
}

func TestMeshBunkBedFlagsAndCustomDimensions(t *testing.T) {
	dir := t.TempDir()

	// Compare -bedding=true vs -bedding=false across all styles.
	for _, style := range []string{"barracks", "cabin", "scifi"} {
		_, withBed, err := mbnkbBuild(mbnkbOptions{
			Style:   style,
			Width:   mbnkbDefaultWidth,
			Depth:   mbnkbDefaultDepth,
			Height:  mbnkbDefaultHeight,
			Bedding: true,
			Lit:     true,
			Seed:    7,
		})
		if err != nil {
			t.Fatalf("%s with bedding: %v", style, err)
		}
		_, noBed, err := mbnkbBuild(mbnkbOptions{
			Style:   style,
			Width:   mbnkbDefaultWidth,
			Depth:   mbnkbDefaultDepth,
			Height:  mbnkbDefaultHeight,
			Bedding: false,
			Lit:     true,
			Seed:    7,
		})
		if err != nil {
			t.Fatalf("%s without bedding: %v", style, err)
		}
		if noBed.Triangles >= withBed.Triangles {
			t.Fatalf("%s expected -bedding=false tris (%d) < -bedding=true tris (%d)", style, noBed.Triangles, withBed.Triangles)
		}
		if noBed.Submeshes >= withBed.Submeshes {
			t.Fatalf("%s expected -bedding=false submeshes (%d) < -bedding=true submeshes (%d)", style, noBed.Submeshes, withBed.Submeshes)
		}
		if math.Abs(noBed.BoundsMin[1]) > 1e-5 {
			t.Fatalf("%s without bedding not grounded: %v", style, noBed.BoundsMin)
		}
	}

	// Verify -lit=false zeroes emissive on the light material while -lit=true sets emissive > 0.
	litBuilt, _, err := mbnkbBuild(mbnkbOptions{
		Style:   "scifi",
		Width:   2.2,
		Depth:   1.1,
		Height:  2.1,
		Bedding: true,
		Lit:     true,
		Seed:    1,
	})
	if err != nil {
		t.Fatalf("scifi lit build: %v", err)
	}
	unlitBuilt, _, err := mbnkbBuild(mbnkbOptions{
		Style:   "scifi",
		Width:   2.2,
		Depth:   1.1,
		Height:  2.1,
		Bedding: true,
		Lit:     false,
		Seed:    1,
	})
	if err != nil {
		t.Fatalf("scifi unlit build: %v", err)
	}
	litFound, unlitFound := false, false
	for _, p := range litBuilt.Drawables[0].Parts {
		if p.Material.Name == "bunk_cyan_led" {
			litFound = true
			if p.Material.Emissive.Z <= 0.5 {
				t.Fatalf("expected scifi -lit=true cyan emissive > 0.5, got %+v", p.Material.Emissive)
			}
		}
	}
	for _, p := range unlitBuilt.Drawables[0].Parts {
		if p.Material.Name == "bunk_cyan_led" {
			unlitFound = true
			if p.Material.Emissive.X != 0 || p.Material.Emissive.Y != 0 || p.Material.Emissive.Z != 0 {
				t.Fatalf("expected scifi -lit=false zero emissive, got %+v", p.Material.Emissive)
			}
		}
	}
	if !litFound || !unlitFound {
		t.Fatalf("missing bunk_cyan_led material: litFound=%t unlitFound=%t", litFound, unlitFound)
	}

	// Verify custom -width, -depth, -height via plain CLI output.
	outPath := filepath.Join(dir, "custom_cabin.glb")
	var stdout, stderr bytes.Buffer
	code := Run([]string{
		"gen", "mesh", "bunkbed",
		"-style", "cabin",
		"-width", "2.60",
		"-depth", "1.35",
		"-height", "2.40",
		"-bedding=false",
		"-lit=false",
		"-o", outPath,
	}, nil, &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("custom cabin exit %d, stderr=%s", code, stderr.String())
	}
	outText := stdout.String()
	for _, want := range []string{outPath, "style=cabin", "width=2.60", "depth=1.35", "height=2.40", "bedding=false", "lit=false"} {
		if !strings.Contains(outText, want) {
			t.Fatalf("plain stdout %q missing %q", outText, want)
		}
	}

	builtCustom, repCustom, err := mbnkbBuild(mbnkbOptions{
		Style:   "cabin",
		Width:   2.60,
		Depth:   1.35,
		Height:  2.40,
		Bedding: false,
		Lit:     false,
		Seed:    1,
	})
	if err != nil {
		t.Fatalf("custom build: %v", err)
	}
	mbnkbAssertMeshValid(t, "custom_cabin", builtCustom)
	if math.Abs(repCustom.BoundsMin[1]) > 1e-5 {
		t.Fatalf("custom cabin not grounded: %v", repCustom.BoundsMin)
	}
	if math.Abs(repCustom.BoundsMax[1]-2.40) > 0.05 {
		t.Fatalf("custom cabin height %.4f not near 2.40", repCustom.BoundsMax[1])
	}
	if spanX := repCustom.BoundsMax[0] - repCustom.BoundsMin[0]; spanX < 2.50 || spanX > 2.75 {
		t.Fatalf("custom cabin width span %.4f out of expected range around 2.60", spanX)
	}
}

func TestMeshBunkBedDeterminism(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "det_a.glb")
	outB := filepath.Join(dir, "det_b.glb")

	for _, out := range []string{outA, outB} {
		var stdout, stderr bytes.Buffer
		if code := Run([]string{
			"gen", "mesh", "bunkbed",
			"-style", "barracks",
			"-width", "2.15",
			"-depth", "1.10",
			"-height", "2.00",
			"-seed", "12345",
			"-o", out,
		}, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("determinism run failed: %d stderr=%s", code, stderr.String())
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
		t.Fatalf("expected identical GLB bytes for identical options and seed (%d vs %d bytes)", len(bytesA), len(bytesB))
	}
}

func TestMeshBunkBedCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "err.glb")

	cases := [][]string{
		{"gen", "mesh", "bunkbed"},
		{"gen", "mesh", "bunkbed", "extra.glb", "-o", outPath},
		{"gen", "mesh", "bunkbed", "-style", "hammock", "-o", outPath},
		{"gen", "mesh", "bunkbed", "-width", "0.5", "-o", outPath},
		{"gen", "mesh", "bunkbed", "-width", "9.0", "-o", outPath},
		{"gen", "mesh", "bunkbed", "-depth", "0.2", "-o", outPath},
		{"gen", "mesh", "bunkbed", "-depth", "5.0", "-o", outPath},
		{"gen", "mesh", "bunkbed", "-height", "0.8", "-o", outPath},
		{"gen", "mesh", "bunkbed", "-height", "6.0", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}

func mbnkbAssertMeshValid(t *testing.T, label string, built *scenemodel.Built) {
	t.Helper()
	for _, d := range built.Drawables {
		for _, part := range d.Parts {
			nVerts := uint32(len(part.Mesh.Positions))
			if len(part.Mesh.Normals) != int(nVerts) || len(part.Mesh.UVs) != int(nVerts) {
				t.Fatalf("%s part %s attribute count mismatch", label, part.Material.Name)
			}
			if len(part.Mesh.Indices)%3 != 0 {
				t.Fatalf("%s part %s indices not multiple of 3", label, part.Material.Name)
			}
			for _, idx := range part.Mesh.Indices {
				if idx >= nVerts {
					t.Fatalf("%s part %s index %d out of bounds (%d)", label, part.Material.Name, idx, nVerts)
				}
			}
			for _, v := range part.Mesh.Positions {
				if math.IsNaN(float64(v.X)) || math.IsNaN(float64(v.Y)) || math.IsNaN(float64(v.Z)) ||
					math.IsInf(float64(v.X), 0) || math.IsInf(float64(v.Y), 0) || math.IsInf(float64(v.Z), 0) {
					t.Fatalf("%s part %s has non-finite vertex %v", label, part.Material.Name, v)
				}
			}
			for _, uv := range part.Mesh.UVs {
				if math.IsNaN(float64(uv.X)) || math.IsNaN(float64(uv.Y)) ||
					math.IsInf(float64(uv.X), 0) || math.IsInf(float64(uv.Y), 0) {
					t.Fatalf("%s part %s has non-finite UV %v", label, part.Material.Name, uv)
				}
			}
			for _, n := range part.Mesh.Normals {
				nLen := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
				if math.IsNaN(nLen) || math.Abs(nLen-1.0) > 1e-3 {
					t.Fatalf("%s part %s non-unit normal %v (len=%v)", label, part.Material.Name, n, nLen)
				}
			}
		}
	}
}
