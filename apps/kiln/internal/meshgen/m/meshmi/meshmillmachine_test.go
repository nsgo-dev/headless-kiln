package meshmi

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

func TestMeshMillMachineAllStylesAndValidity(t *testing.T) {
	dir := t.TempDir()

	styles := []struct {
		name       string
		minSubmesh int
		expectMat  string
		expectBody string
	}{
		{"knee", 10, "enamel", "mill_cast_enamel_grey"},
		{"cnc", 10, "industrial", "mill_cnc_offwhite"},
		{"boring", 10, "machinist", "mill_heritage_green"},
	}

	for _, tc := range styles {
		t.Run(tc.name, func(t *testing.T) {
			outPath := filepath.Join(dir, tc.name+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "mesh", "millmachine",
				"-style", tc.name,
				"-open", "0.45",
				"-seed", "42",
				"-json",
				"-out", outPath,
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("meshmillmachine %s exit %d, stderr=%s stdout=%s", tc.name, code, stderr.String(), stdout.String())
			}

			var doc mmllmResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json for %s: %v\n%s", tc.name, err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != outPath ||
				doc.Style != tc.name || doc.Material != tc.expectMat || !doc.Lit || !doc.HasEmissive || doc.Seed != 42 {
				t.Fatalf("unexpected doc for %s: %+v", tc.name, doc)
			}
			if doc.Vertices == 0 || doc.Triangles == 0 || doc.Submeshes < tc.minSubmesh || len(doc.Materials) != doc.Submeshes {
				t.Fatalf("unexpected mesh stats for %s: verts=%d tris=%d submeshes=%d mats=%v",
					tc.name, doc.Vertices, doc.Triangles, doc.Submeshes, doc.Materials)
			}
			foundMat := false
			for _, m := range doc.Materials {
				if m == tc.expectBody {
					foundMat = true
					break
				}
			}
			if !foundMat {
				t.Fatalf("%s missing expected material %q in %v", tc.name, tc.expectBody, doc.Materials)
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-5 {
				t.Fatalf("%s not grounded at y=0: boundsMin=%v", tc.name, doc.BoundsMin)
			}
			if doc.BoundsMax[1] <= 1.8 {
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

			built, _, err := mmllmBuild(mmllmOptions{
				Style:    tc.name,
				Material: tc.expectMat,
				Width:    mmllmDefaultWidth,
				Depth:    mmllmDefaultDepth,
				Height:   mmllmDefaultHeight,
				Open:     0.45,
				Lit:      true,
				Seed:     42,
			})
			if err != nil {
				t.Fatalf("mmllmBuild %s: %v", tc.name, err)
			}
			for _, d := range built.Drawables {
				for _, part := range d.Parts {
					nVerts := uint32(len(part.Mesh.Positions))
					if len(part.Mesh.Normals) != int(nVerts) || len(part.Mesh.UVs) != int(nVerts) {
						t.Fatalf("%s part %s attribute count mismatch", tc.name, part.Material.Name)
					}
					if len(part.Mesh.Indices)%3 != 0 {
						t.Fatalf("%s part %s indices not multiple of 3", tc.name, part.Material.Name)
					}
					for _, idx := range part.Mesh.Indices {
						if idx >= nVerts {
							t.Fatalf("%s part %s index %d out of bounds (%d)", tc.name, part.Material.Name, idx, nVerts)
						}
					}
					for _, v := range part.Mesh.Positions {
						if math.IsNaN(float64(v.X)) || math.IsNaN(float64(v.Y)) || math.IsNaN(float64(v.Z)) ||
							math.IsInf(float64(v.X), 0) || math.IsInf(float64(v.Y), 0) || math.IsInf(float64(v.Z), 0) {
							t.Fatalf("%s part %s has non-finite vertex %v", tc.name, part.Material.Name, v)
						}
					}
					for _, uv := range part.Mesh.UVs {
						if math.IsNaN(float64(uv.X)) || math.IsNaN(float64(uv.Y)) ||
							math.IsInf(float64(uv.X), 0) || math.IsInf(float64(uv.Y), 0) {
							t.Fatalf("%s part %s has non-finite UV %v", tc.name, part.Material.Name, uv)
						}
					}
					for _, n := range part.Mesh.Normals {
						nLen := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
						if math.Abs(nLen-1.0) > 1e-3 {
							t.Fatalf("%s part %s non-unit normal %v (len=%v)", tc.name, part.Material.Name, n, nLen)
						}
					}
				}
			}
		})
	}
}

func TestMeshMillMachineVariationsAndDeterminism(t *testing.T) {
	dir := t.TempDir()

	// Determinism: identical inputs produce byte-identical GLBs.
	p1 := filepath.Join(dir, "det1.glb")
	p2 := filepath.Join(dir, "det2.glb")
	var out1, err1, out2, err2 bytes.Buffer
	if code := Run([]string{"gen", "mesh", "millmachine", "-style", "cnc", "-seed", "99", "-out", p1}, nil, &out1, &err1); code != ExitOK {
		t.Fatalf("det1 exit %d: %s", code, err1.String())
	}
	if code := Run([]string{"gen", "mesh", "millmachine", "-style", "cnc", "-seed", "99", "-out", p2}, nil, &out2, &err2); code != ExitOK {
		t.Fatalf("det2 exit %d: %s", code, err2.String())
	}
	b1, err := os.ReadFile(p1)
	if err != nil {
		t.Fatalf("read det1: %v", err)
	}
	b2, err := os.ReadFile(p2)
	if err != nil {
		t.Fatalf("read det2: %v", err)
	}
	if !bytes.Equal(b1, b2) {
		t.Fatalf("expected deterministic GLB output for identical seed")
	}
	if !strings.Contains(out1.String(), "style=cnc") || !strings.Contains(out1.String(), "material=industrial") {
		t.Fatalf("unexpected plain stdout: %q", out1.String())
	}

	// Material presets select distinct body paint materials.
	presets := map[string]string{
		"enamel":     "mill_cast_enamel_grey",
		"industrial": "mill_cnc_offwhite",
		"machinist":  "mill_heritage_green",
		"weathered":  "mill_weathered_slate",
		"cleanroom":  "mill_cleanroom_white",
	}
	for preset, wantMat := range presets {
		_, rep, err := mmllmBuild(mmllmOptions{
			Style:    "knee",
			Material: preset,
			Width:    mmllmDefaultWidth,
			Depth:    mmllmDefaultDepth,
			Height:   mmllmDefaultHeight,
			Open:     0.2,
			Lit:      true,
			Seed:     7,
		})
		if err != nil {
			t.Fatalf("preset %s build: %v", preset, err)
		}
		if len(rep.Materials) == 0 || rep.Materials[0] != wantMat {
			t.Fatalf("preset %s: got first material %v, want %q", preset, rep.Materials, wantMat)
		}
	}

	// -open=1.0 expands X bounds on cnc sliding doors compared to -open=0.0.
	_, cncClosed, err := mmllmBuild(mmllmOptions{
		Style:  "cnc",
		Width:  mmllmDefaultWidth,
		Depth:  mmllmDefaultDepth,
		Height: mmllmDefaultHeight,
		Open:   0.0,
		Lit:    true,
		Seed:   5,
	})
	if err != nil {
		t.Fatalf("cnc closed build: %v", err)
	}
	_, cncOpen, err := mmllmBuild(mmllmOptions{
		Style:  "cnc",
		Width:  mmllmDefaultWidth,
		Depth:  mmllmDefaultDepth,
		Height: mmllmDefaultHeight,
		Open:   1.0,
		Lit:    true,
		Seed:   5,
	})
	if err != nil {
		t.Fatalf("cnc open build: %v", err)
	}
	if cncOpen.BoundsMin[0] >= cncClosed.BoundsMin[0]-0.1 {
		t.Fatalf("expected cnc open minX (%.3f) < closed minX (%.3f) - 0.1", cncOpen.BoundsMin[0], cncClosed.BoundsMin[0])
	}

	// -lit=false disables emissive values on DRO screen, worklamp, and beacon.
	builtUnlit, repUnlit, err := mmllmBuild(mmllmOptions{
		Style:  "boring",
		Width:  mmllmDefaultWidth,
		Depth:  mmllmDefaultDepth,
		Height: mmllmDefaultHeight,
		Open:   0.3,
		Lit:    false,
		Seed:   3,
	})
	if err != nil {
		t.Fatalf("unlit build: %v", err)
	}
	if repUnlit.HasEmissive {
		t.Fatalf("expected HasEmissive=false when -lit=false")
	}
	for _, part := range builtUnlit.Drawables[0].Parts {
		if part.Material.Emissive.X != 0 || part.Material.Emissive.Y != 0 || part.Material.Emissive.Z != 0 {
			t.Fatalf("expected zero emissive when -lit=false, got %v on %s", part.Material.Emissive, part.Material.Name)
		}
	}
}

func TestMeshMillMachineCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "millmachine"},
		{"gen", "mesh", "millmachine", "extra.glb", "-out", outPath},
		{"gen", "mesh", "millmachine", "-style", "unknown", "-out", outPath},
		{"gen", "mesh", "millmachine", "-material", "unknown", "-out", outPath},
		{"gen", "mesh", "millmachine", "-width", "0.2", "-out", outPath},
		{"gen", "mesh", "millmachine", "-width", "9.0", "-out", outPath},
		{"gen", "mesh", "millmachine", "-depth", "0.5", "-out", outPath},
		{"gen", "mesh", "millmachine", "-height", "0.5", "-out", outPath},
		{"gen", "mesh", "millmachine", "-open", "-0.1", "-out", outPath},
		{"gen", "mesh", "millmachine", "-open", "1.2", "-out", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
