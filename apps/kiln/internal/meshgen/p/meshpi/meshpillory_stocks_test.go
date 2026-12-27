package meshpi

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

func TestMeshStocksAllStylesAndMeshValidity(t *testing.T) {
	dir := t.TempDir()

	styles := []struct {
		name           string
		minSubmeshes   int
		wantMaterials  []string
		minHeightBound float64
	}{
		{
			name:           "foot",
			minSubmeshes:   4,
			wantMaterials:  []string{"rough_oak", "worn_plank", "forged_iron", "cobblestone"},
			minHeightBound: 1.0,
		},
		{
			name:           "double",
			minSubmeshes:   5,
			wantMaterials:  []string{"rough_oak", "worn_plank", "forged_iron", "cobblestone", "aged_parchment"},
			minHeightBound: 1.1,
		},
		{
			name:           "covered",
			minSubmeshes:   6,
			wantMaterials:  []string{"rough_oak", "worn_plank", "forged_iron", "cobblestone", "weathered_shingle", "lantern_glow"},
			minHeightBound: 2.3,
		},
		{
			name:           "pillory",
			minSubmeshes:   5,
			wantMaterials:  []string{"rough_oak", "worn_plank", "forged_iron", "cobblestone", "aged_parchment"},
			minHeightBound: 1.8,
		},
	}

	for _, tc := range styles {
		t.Run(tc.name, func(t *testing.T) {
			outPath := filepath.Join(dir, tc.name+".glb")
			var stdout, stderr bytes.Buffer
			code := clikit.Run([]*clikit.Command{mstkCommand}, []string{
				"gen", "mesh", "pillory",
				"-style", tc.name,
				"-seed", "42",
				"-json",
				"-o", outPath,
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("gen mesh pillory %s exit %d, stderr=%s stdout=%s", tc.name, code, stderr.String(), stdout.String())
			}

			var doc mstkResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json for %s: %v\n%s", tc.name, err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != outPath ||
				doc.Style != tc.name || !doc.Plinth || !doc.Bench || doc.Seed != 42 {
				t.Fatalf("unexpected doc for %s: %+v", tc.name, doc)
			}
			if doc.Vertices == 0 || doc.Triangles == 0 || doc.Submeshes < tc.minSubmeshes || len(doc.Materials) != doc.Submeshes {
				t.Fatalf("unexpected mesh stats for %s: verts=%d tris=%d submeshes=%d mats=%v",
					tc.name, doc.Vertices, doc.Triangles, doc.Submeshes, doc.Materials)
			}
			for _, wantMat := range tc.wantMaterials {
				found := false
				for _, got := range doc.Materials {
					if got == wantMat {
						found = true
						break
					}
				}
				if !found {
					t.Fatalf("%s missing material %q in %v", tc.name, wantMat, doc.Materials)
				}
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-5 {
				t.Fatalf("%s not grounded at y=0: boundsMin=%v", tc.name, doc.BoundsMin)
			}
			if doc.BoundsMax[1] < tc.minHeightBound {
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

		})
	}
}

func TestMeshStocksGeometryIntegrity(t *testing.T) {
	for _, style := range []string{"foot", "double", "covered", "pillory"} {
		for _, openVal := range []float64{0.0, 0.5, 1.0} {
			built, _, err := mstkBuild(mstkOptions{
				Style:  style,
				Open:   openVal,
				Plinth: true,
				Bench:  true,
				Seed:   7,
			})
			if err != nil {
				t.Fatalf("mstkBuild %s open=%.1f: %v", style, openVal, err)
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
						if !mstkIsFinite(float64(v.X)) || !mstkIsFinite(float64(v.Y)) || !mstkIsFinite(float64(v.Z)) {
							t.Fatalf("%s part %s non-finite vertex %v", style, part.Material.Name, v)
						}
					}
					for _, n := range part.Mesh.Normals {
						nLen := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
						if math.Abs(nLen-1.0) > 1e-3 {
							t.Fatalf("%s part %s non-unit normal %v (len=%v)", style, part.Material.Name, n, nLen)
						}
					}
					for _, uv := range part.Mesh.UVs {
						if !mstkIsFinite(float64(uv.X)) || !mstkIsFinite(float64(uv.Y)) {
							t.Fatalf("%s part %s non-finite uv %v", style, part.Material.Name, uv)
						}
					}
				}
			}
		}
	}
}

func TestMeshStocksOpenHingeAndToggles(t *testing.T) {
	// Opening the upper hinged stock board lifts its top edge above the closed state.
	_, closedRep, err := mstkBuild(mstkOptions{
		Style:  "foot",
		Open:   0.0,
		Plinth: true,
		Bench:  true,
		Seed:   1,
	})
	if err != nil {
		t.Fatalf("closed build: %v", err)
	}
	_, openRep, err := mstkBuild(mstkOptions{
		Style:  "foot",
		Open:   1.0,
		Plinth: true,
		Bench:  true,
		Seed:   1,
	})
	if err != nil {
		t.Fatalf("open build: %v", err)
	}
	if openRep.BoundsMax[1] <= closedRep.BoundsMax[1]+0.10 {
		t.Fatalf("expected fully open upper board to raise height: closed=%.4f open=%.4f", closedRep.BoundsMax[1], openRep.BoundsMax[1])
	}
	if openRep.Triangles != closedRep.Triangles {
		t.Fatalf("expected open and closed to have identical topology: closed=%d open=%d", closedRep.Triangles, openRep.Triangles)
	}

	// Disabling plinth and bench reduces triangle count and drops cobblestone material.
	_, bareRep, err := mstkBuild(mstkOptions{
		Style:  "foot",
		Open:   0.0,
		Plinth: false,
		Bench:  false,
		Seed:   1,
	})
	if err != nil {
		t.Fatalf("bare build: %v", err)
	}
	if bareRep.Triangles >= closedRep.Triangles {
		t.Fatalf("expected bare tris (%d) < full tris (%d)", bareRep.Triangles, closedRep.Triangles)
	}
	if math.Abs(bareRep.BoundsMin[1]) > 1e-5 {
		t.Fatalf("bare stocks not grounded at y=0: %v", bareRep.BoundsMin)
	}
	for _, mat := range bareRep.Materials {
		if mat == "cobblestone" {
			t.Fatalf("expected no cobblestone material when plinth=false, got %v", bareRep.Materials)
		}
	}
}

func TestMeshStocksDeterminismAndCustomDims(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")

	for _, out := range []string{outA, outB} {
		var stdout, stderr bytes.Buffer
		code := clikit.Run([]*clikit.Command{mstkCommand}, []string{
			"gen", "mesh", "pillory",
			"-style", "covered",
			"-width", "2.6",
			"-depth", "2.2",
			"-height", "3.0",
			"-open", "0.4",
			"-seed", "99",
			"-o", out,
		}, nil, &stdout, &stderr)
		if code != ExitOK {
			t.Fatalf("gen mesh pillory deterministic run failed: code=%d stderr=%s", code, stderr.String())
		}
		if !strings.Contains(stdout.String(), "style=covered") || !strings.Contains(stdout.String(), "open=0.40") {
			t.Fatalf("unexpected text output: %s", stdout.String())
		}
	}

	rawA, err := os.ReadFile(outA)
	if err != nil {
		t.Fatalf("read a.glb: %v", err)
	}
	rawB, err := os.ReadFile(outB)
	if err != nil {
		t.Fatalf("read b.glb: %v", err)
	}
	if !bytes.Equal(rawA, rawB) {
		t.Fatalf("expected byte-identical deterministic GLB output")
	}
}

func TestMeshStocksUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "err.glb")

	cases := []struct {
		name string
		args []string
	}{
		{"missing_out", []string{"gen", "mesh", "pillory"}},
		{"positional_arg", []string{"gen", "mesh", "pillory", "-o", outPath, "extra"}},
		{"bad_style", []string{"gen", "mesh", "pillory", "-o", outPath, "-style", "ironmaiden"}},
		{"bad_open_neg", []string{"gen", "mesh", "pillory", "-o", outPath, "-open", "-0.1"}},
		{"bad_open_high", []string{"gen", "mesh", "pillory", "-o", outPath, "-open", "1.5"}},
		{"bad_width", []string{"gen", "mesh", "pillory", "-o", outPath, "-width", "0.1"}},
		{"bad_depth", []string{"gen", "mesh", "pillory", "-o", outPath, "-depth", "9.0"}},
		{"bad_height", []string{"gen", "mesh", "pillory", "-o", outPath, "-height", "0.2"}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			if code := clikit.Run([]*clikit.Command{mstkCommand}, tc.args, nil, &stdout, &stderr); code != ExitUsage {
				t.Fatalf("%s: expected ExitUsage (%d), got %d (stderr=%s)", tc.name, ExitUsage, code, stderr.String())
			}
		})
	}
}
