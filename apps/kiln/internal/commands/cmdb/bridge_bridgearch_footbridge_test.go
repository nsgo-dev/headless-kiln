package cmdb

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

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

func TestMeshArchBridgeAllStylesJSON(t *testing.T) {
	cases := []struct {
		value        string
		style        string
		wantMaterial string
	}{
		{"medieval", "medieval", "ashlar_granite"},
		{"taiko-footbridge", "japanese", "vermilion_lacquer"},
		{"venetian", "venetian", "carrara_marble"},
	}

	dir := t.TempDir()
	for _, tc := range cases {
		t.Run(tc.style, func(t *testing.T) {
			outPath := filepath.Join(dir, tc.style+".glb")
			var stdout, stderr bytes.Buffer
			code := clikit.Run([]*clikit.Command{mbrgaCommand}, []string{
				"gen", "mesh", "bridge",
				"-o", outPath,
				"-style", tc.value,
				"-length", "12",
				"-width", "3.6",
				"-height", "3.4",
				"-seed", "7",
				"-json",
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("Run exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
			}

			var doc mabgResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\nraw: %s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != outPath {
				t.Fatalf("unexpected header: %+v", doc)
			}
			if doc.Style != tc.value || !doc.Lamps || !doc.HasEmissive {
				t.Fatalf("unexpected style/lamp flags: %+v", doc)
			}
			if doc.Vertices <= 0 || doc.Triangles <= 0 || len(doc.Materials) < 4 || doc.Submeshes != len(doc.Materials) {
				t.Fatalf("unexpected mesh stats: %+v", doc)
			}
			if !slices.Contains(doc.Materials, tc.wantMaterial) {
				t.Fatalf("materials %v missing expected %q", doc.Materials, tc.wantMaterial)
			}
			if !slices.Contains(doc.Materials, "lantern_glow") {
				t.Fatalf("materials %v missing lantern_glow when lamps=true", doc.Materials)
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-4 {
				t.Fatalf("BoundsMin[1] = %v, want grounded at 0", doc.BoundsMin[1])
			}
			if doc.BoundsMax[1] <= 3.4 {
				t.Fatalf("BoundsMax[1] = %v, want > crown height 3.4", doc.BoundsMax[1])
			}
			spanX := doc.BoundsMax[0] - doc.BoundsMin[0]
			if spanX < 11.5 {
				t.Fatalf("X span = %v, want >= 11.5 for width=12", spanX)
			}

			glbBytes, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read glb: %v", err)
			}
			parsed, err := gltf.Load(glbBytes, nil)
			if err != nil {
				t.Fatalf("gltf.Load: %v", err)
			}
			if len(parsed.Materials) != len(doc.Materials) {
				t.Fatalf("decoded materials = %d, want %d", len(parsed.Materials), len(doc.Materials))
			}
		})
	}
}

func TestMeshArchBridgeMeshValidity(t *testing.T) {
	styles := []string{"medieval", "japanese", "venetian"}
	for _, st := range styles {
		for _, lamps := range []bool{true, false} {
			name := st
			if !lamps {
				name += "_nolamps"
			}
			t.Run(name, func(t *testing.T) {
				built, rep, err := mabgBuild(mabgOptions{
					Style:  st,
					Width:  10.0,
					Depth:  3.2,
					Height: 3.2,
					Lamps:  lamps,
					Seed:   3,
				})
				if err != nil {
					t.Fatalf("mabgBuild(%s): %v", name, err)
				}
				if rep.HasEmissive != lamps {
					t.Fatalf("HasEmissive = %v, want %v", rep.HasEmissive, lamps)
				}
				if math.Abs(rep.BoundsMin[1]) > 1e-5 {
					t.Fatalf("not grounded: minY=%v", rep.BoundsMin[1])
				}
				for _, dr := range built.Drawables {
					for _, p := range dr.Parts {
						m := p.Mesh
						if len(m.Positions) == 0 || len(m.Indices) == 0 || len(m.Indices)%3 != 0 {
							t.Fatalf("invalid mesh counts in part %s: pos=%d idx=%d", p.Material.Name, len(m.Positions), len(m.Indices))
						}
						if len(m.Normals) != len(m.Positions) || len(m.UVs) != len(m.Positions) {
							t.Fatalf("attribute length mismatch in part %s", p.Material.Name)
						}
						for i, v := range m.Positions {
							if math.IsNaN(float64(v.X)) || math.IsNaN(float64(v.Y)) || math.IsNaN(float64(v.Z)) ||
								math.IsInf(float64(v.X), 0) || math.IsInf(float64(v.Y), 0) || math.IsInf(float64(v.Z), 0) {
								t.Fatalf("non-finite vertex %d in part %s: %+v", i, p.Material.Name, v)
							}
						}
						for i, n := range m.Normals {
							l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
							if math.IsNaN(l) || l < 0.9 || l > 1.1 {
								t.Fatalf("invalid normal %d in part %s: %+v (len=%v)", i, p.Material.Name, n, l)
							}
						}
						for i, uv := range m.UVs {
							if math.IsNaN(float64(uv.X)) || math.IsNaN(float64(uv.Y)) ||
								math.IsInf(float64(uv.X), 0) || math.IsInf(float64(uv.Y), 0) {
								t.Fatalf("non-finite UV %d in part %s: %+v", i, p.Material.Name, uv)
							}
						}
						for _, idx := range m.Indices {
							if int(idx) >= len(m.Positions) {
								t.Fatalf("index %d out of range [0,%d) in part %s", idx, len(m.Positions), p.Material.Name)
							}
						}
					}
				}
			})
		}
	}
}

func TestMeshArchBridgeDeterminismAndFlags(t *testing.T) {
	dir := t.TempDir()

	// Determinism: identical invocations must produce byte-identical GLB files.
	outA := filepath.Join(dir, "det_a.glb")
	outB := filepath.Join(dir, "det_b.glb")
	for _, out := range []string{outA, outB} {
		var stdout, stderr bytes.Buffer
		if code := clikit.Run([]*clikit.Command{mbrgaCommand}, []string{
			"gen", "mesh", "bridge", "-o", out, "-style", "venetian",
			"-length", "11", "-width", "3.4", "-height", "3.1", "-seed", "42",
		}, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("Run failed: code=%d stderr=%s", code, stderr.String())
		}
		if !strings.Contains(stdout.String(), "style=venetian") {
			t.Fatalf("unexpected plain output: %q", stdout.String())
		}
	}
	bytesA, err := os.ReadFile(outA)
	if err != nil {
		t.Fatalf("read outA: %v", err)
	}
	bytesB, err := os.ReadFile(outB)
	if err != nil {
		t.Fatalf("read outB: %v", err)
	}
	if !bytes.Equal(bytesA, bytesB) {
		t.Fatalf("non-deterministic GLB output: lenA=%d lenB=%d", len(bytesA), len(bytesB))
	}

	// Disabling lamps removes emissive geometry and lowers triangle count.
	_, repWith, err := mabgBuild(mabgOptions{Style: "medieval", Width: 10, Depth: 3.2, Height: 3.2, Lamps: true, Seed: 1})
	if err != nil {
		t.Fatalf("build with lamps: %v", err)
	}
	_, repWithout, err := mabgBuild(mabgOptions{Style: "medieval", Width: 10, Depth: 3.2, Height: 3.2, Lamps: false, Seed: 1})
	if err != nil {
		t.Fatalf("build without lamps: %v", err)
	}
	if repWithout.Triangles >= repWith.Triangles {
		t.Fatalf("expected fewer triangles without lamps: without=%d with=%d", repWithout.Triangles, repWith.Triangles)
	}
	if repWithout.HasEmissive {
		t.Fatalf("expected HasEmissive=false when lamps=false")
	}

	// Dimension flags resize the bounding box.
	_, repSmall, err := mabgBuild(mabgOptions{Style: "japanese", Width: 6.0, Depth: 2.0, Height: 2.2, Lamps: false, Seed: 1})
	if err != nil {
		t.Fatalf("build small: %v", err)
	}
	_, repLarge, err := mabgBuild(mabgOptions{Style: "japanese", Width: 16.0, Depth: 5.0, Height: 5.0, Lamps: false, Seed: 1})
	if err != nil {
		t.Fatalf("build large: %v", err)
	}
	if (repLarge.BoundsMax[0] - repLarge.BoundsMin[0]) <= (repSmall.BoundsMax[0] - repSmall.BoundsMin[0]) {
		t.Fatalf("width flag did not expand X bounds: small=%v large=%v", repSmall.BoundsMax[0]-repSmall.BoundsMin[0], repLarge.BoundsMax[0]-repLarge.BoundsMin[0])
	}
	if (repLarge.BoundsMax[2] - repLarge.BoundsMin[2]) <= (repSmall.BoundsMax[2] - repSmall.BoundsMin[2]) {
		t.Fatalf("depth flag did not expand Z bounds: small=%v large=%v", repSmall.BoundsMax[2]-repSmall.BoundsMin[2], repLarge.BoundsMax[2]-repLarge.BoundsMin[2])
	}
	if repLarge.BoundsMax[1] <= repSmall.BoundsMax[1] {
		t.Fatalf("height flag did not expand Y bounds: small=%v large=%v", repSmall.BoundsMax[1], repLarge.BoundsMax[1])
	}
}

func TestMeshArchBridgeCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "err.glb")

	cases := []struct {
		name string
		args []string
	}{
		{"missing_out", []string{"gen", "mesh", "bridge", "-style", "medieval"}},
		{"extra_arg", []string{"gen", "mesh", "bridge", "-style", "medieval", "-o", outPath, "extra"}},
		{"bad_style", []string{"gen", "mesh", "bridge", "-o", outPath, "-style", "suspension"}},
		{"bad_length_low", []string{"gen", "mesh", "bridge", "-style", "medieval", "-o", outPath, "-length", "1.0"}},
		{"bad_length_high", []string{"gen", "mesh", "bridge", "-style", "medieval", "-o", outPath, "-length", "50.0"}},
		{"bad_width_low", []string{"gen", "mesh", "bridge", "-style", "medieval", "-o", outPath, "-width", "0.2"}},
		{"bad_width_high", []string{"gen", "mesh", "bridge", "-style", "medieval", "-o", outPath, "-width", "20.0"}},
		{"bad_height_low", []string{"gen", "mesh", "bridge", "-style", "medieval", "-o", outPath, "-height", "0.5"}},
		{"arches_on_venetian", []string{"gen", "mesh", "bridge", "-style", "venetian", "-o", outPath, "-arches", "2"}},
		{"bad_height_high", []string{"gen", "mesh", "bridge", "-style", "medieval", "-o", outPath, "-height", "25.0"}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			if code := clikit.Run([]*clikit.Command{mbrgaCommand}, tc.args, nil, &stdout, &stderr); code != ExitUsage {
				t.Fatalf("Run(%v) = %d, want ExitUsage (%d); stderr=%s", tc.args, code, ExitUsage, stderr.String())
			}
		})
	}
}
