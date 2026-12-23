package meshra

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
)

func TestMeshRaisedBedAllStylesAndMeshValidity(t *testing.T) {
	styles := []struct {
		name         string
		wantMaterial string
	}{
		{"cedar", "raisedbed_wood"},
		{"corrugated", "raisedbed_steel"},
		{"coldframe", "raisedbed_glass"},
	}
	dir := t.TempDir()

	for _, tc := range styles {
		t.Run(tc.name, func(t *testing.T) {
			outPath := filepath.Join(dir, tc.name+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "mesh", "raisedbed",
				"-style", tc.name,
				"-seed", "42",
				"-json",
				"-o", outPath,
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("gen mesh raisedbed %s exit %d, stderr=%s stdout=%s", tc.name, code, stderr.String(), stdout.String())
			}

			var doc mrsbResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json for %s: %v\n%s", tc.name, err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != outPath ||
				doc.Style != tc.name || !doc.Plants || doc.Seed != 42 {
				t.Fatalf("unexpected doc header for %s: %+v", tc.name, doc)
			}
			if doc.Vertices <= 0 || doc.Triangles <= 0 || doc.Submeshes < 4 || doc.Bytes <= 0 || len(doc.Materials) != doc.Submeshes {
				t.Fatalf("unexpected mesh stats for %s: %+v", tc.name, doc)
			}
			if !slices.Contains(doc.Materials, tc.wantMaterial) {
				t.Fatalf("%s missing expected material %q in %v", tc.name, tc.wantMaterial, doc.Materials)
			}
			if !slices.Contains(doc.Materials, "raisedbed_soil") {
				t.Fatalf("%s missing raisedbed_soil in %v", tc.name, doc.Materials)
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-4 {
				t.Fatalf("%s not grounded at y=0: boundsMin=%v", tc.name, doc.BoundsMin)
			}
			if doc.BoundsMax[1] <= 0.4 {
				t.Fatalf("%s height too small: boundsMax=%v", tc.name, doc.BoundsMax)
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

			built, _, err := mrsbBuild(mrsbOptions{
				Style:  tc.name,
				Width:  mrsbDefaultWidth,
				Depth:  mrsbDefaultDepth,
				Height: mrsbDefaultHeight,
				Plants: true,
				Seed:   42,
			})
			if err != nil {
				t.Fatalf("mrsbBuild %s: %v", tc.name, err)
			}
			for _, d := range built.Drawables {
				for _, part := range d.Parts {
					nVerts := uint32(len(part.Mesh.Positions))
					if nVerts == 0 || len(part.Mesh.Normals) != int(nVerts) || len(part.Mesh.UVs) != int(nVerts) {
						t.Fatalf("%s part %s attribute count mismatch", tc.name, part.Material.Name)
					}
					if len(part.Mesh.Indices) == 0 || len(part.Mesh.Indices)%3 != 0 {
						t.Fatalf("%s part %s invalid index count %d", tc.name, part.Material.Name, len(part.Mesh.Indices))
					}
					for _, idx := range part.Mesh.Indices {
						if idx >= nVerts {
							t.Fatalf("%s part %s index %d out of bounds (%d)", tc.name, part.Material.Name, idx, nVerts)
						}
					}
					for _, v := range part.Mesh.Positions {
						if math.IsNaN(float64(v.X)) || math.IsNaN(float64(v.Y)) || math.IsNaN(float64(v.Z)) ||
							math.IsInf(float64(v.X), 0) || math.IsInf(float64(v.Y), 0) || math.IsInf(float64(v.Z), 0) {
							t.Fatalf("%s part %s non-finite vertex %+v", tc.name, part.Material.Name, v)
						}
					}
					for _, n := range part.Mesh.Normals {
						nLen := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
						if math.Abs(nLen-1.0) > 1e-2 {
							t.Fatalf("%s part %s non-unit normal %+v (len=%v)", tc.name, part.Material.Name, n, nLen)
						}
					}
					if part.Material.Name == "raisedbed_glass" {
						if part.Material.AlphaMode != render3d.AlphaBlend || !part.Material.DoubleSided {
							t.Fatalf("%s glass material must be AlphaBlend + DoubleSided, got %+v", tc.name, part.Material)
						}
					}
				}
			}
		})
	}
}

func TestMeshRaisedBedPlantsToggleAndDimensions(t *testing.T) {
	dir := t.TempDir()

	for _, style := range []string{"cedar", "corrugated", "coldframe"} {
		_, withPlants, err := mrsbBuild(mrsbOptions{
			Style:  style,
			Width:  2.0,
			Depth:  1.1,
			Height: 0.55,
			Plants: true,
			Seed:   7,
		})
		if err != nil {
			t.Fatalf("%s with plants: %v", style, err)
		}
		_, emptyBed, err := mrsbBuild(mrsbOptions{
			Style:  style,
			Width:  2.0,
			Depth:  1.1,
			Height: 0.55,
			Plants: false,
			Seed:   7,
		})
		if err != nil {
			t.Fatalf("%s empty bed: %v", style, err)
		}
		if emptyBed.Triangles >= withPlants.Triangles {
			t.Fatalf("%s expected empty bed tris (%d) < planted bed tris (%d)", style, emptyBed.Triangles, withPlants.Triangles)
		}
		if slices.Contains(emptyBed.Materials, "raisedbed_foliage") || slices.Contains(emptyBed.Materials, "raisedbed_foliage_light") {
			t.Fatalf("%s empty bed should not emit foliage materials: %v", style, emptyBed.Materials)
		}
		if !slices.Contains(emptyBed.Materials, "raisedbed_soil") {
			t.Fatalf("%s empty bed should still include raisedbed_soil: %v", style, emptyBed.Materials)
		}
	}

	// Verify custom dimensions scale bounds and plain-text output works.
	outPath := filepath.Join(dir, "wide-cedar.glb")
	var stdout, stderr bytes.Buffer
	code := Run([]string{
		"gen", "mesh", "raisedbed",
		"-style", "cedar",
		"-width", "3.6",
		"-depth", "1.6",
		"-height", "0.85",
		"-plants=false",
		"-o", outPath,
	}, nil, &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("custom dimensions exit %d, stderr=%s", code, stderr.String())
	}
	outText := stdout.String()
	if !strings.Contains(outText, outPath) || !strings.Contains(outText, "style=cedar") || !strings.Contains(outText, "plants=false") {
		t.Fatalf("unexpected plain stdout: %q", outText)
	}

	_, wideRep, err := mrsbBuild(mrsbOptions{
		Style:  "cedar",
		Width:  3.6,
		Depth:  1.6,
		Height: 0.85,
		Plants: false,
		Seed:   1,
	})
	if err != nil {
		t.Fatalf("wide build: %v", err)
	}
	spanX := wideRep.BoundsMax[0] - wideRep.BoundsMin[0]
	spanZ := wideRep.BoundsMax[2] - wideRep.BoundsMin[2]
	if math.Abs(spanX-3.6) > 0.15 || math.Abs(spanZ-1.6) > 0.15 {
		t.Fatalf("expected ~3.6x1.6 footprint, got %.3fx%.3f", spanX, spanZ)
	}
	if math.Abs(wideRep.BoundsMin[1]) > 1e-4 || wideRep.BoundsMax[1] < 0.85 {
		t.Fatalf("unexpected vertical bounds for height 0.85: min=%v max=%v", wideRep.BoundsMin, wideRep.BoundsMax)
	}
}

func TestMeshRaisedBedDeterminism(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "det_a.glb")
	outB := filepath.Join(dir, "det_b.glb")
	outC := filepath.Join(dir, "det_c.glb")

	for _, run := range []struct {
		out  string
		seed string
	}{
		{outA, "123"},
		{outB, "123"},
		{outC, "456"},
	} {
		var stdout, stderr bytes.Buffer
		if code := Run([]string{
			"gen", "mesh", "raisedbed",
			"-style", "corrugated",
			"-width", "2.4",
			"-depth", "1.2",
			"-height", "0.6",
			"-seed", run.seed,
			"-o", run.out,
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
	bytesC, err := os.ReadFile(outC)
	if err != nil {
		t.Fatalf("read C: %v", err)
	}
	if !bytes.Equal(bytesA, bytesB) {
		t.Fatalf("expected identical GLB bytes for same seed (%d vs %d)", len(bytesA), len(bytesB))
	}
	if bytes.Equal(bytesA, bytesC) {
		t.Fatalf("expected different GLB bytes for different seeds")
	}
}

func TestMeshRaisedBedCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "err.glb")

	cases := [][]string{
		{"gen", "mesh", "raisedbed"},
		{"gen", "mesh", "raisedbed", "extra.glb", "-o", outPath},
		{"gen", "mesh", "raisedbed", "-style", "brick", "-o", outPath},
		{"gen", "mesh", "raisedbed", "-width", "0.2", "-o", outPath},
		{"gen", "mesh", "raisedbed", "-width", "12", "-o", outPath},
		{"gen", "mesh", "raisedbed", "-depth", "0.1", "-o", outPath},
		{"gen", "mesh", "raisedbed", "-depth", "9", "-o", outPath},
		{"gen", "mesh", "raisedbed", "-height", "0.05", "-o", outPath},
		{"gen", "mesh", "raisedbed", "-height", "3.0", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
