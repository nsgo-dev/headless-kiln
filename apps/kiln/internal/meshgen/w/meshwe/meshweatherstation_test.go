package meshwe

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

func TestMeshWeatherStationAllStylesJSON(t *testing.T) {
	styles := []struct {
		name    string
		minMats int
	}{
		{"stevenson", 6},
		{"alpine", 6},
		{"planetary", 7},
	}

	dir := t.TempDir()
	for _, tc := range styles {
		t.Run(tc.name, func(t *testing.T) {
			outPath := filepath.Join(dir, tc.name+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "mesh", "weatherstation",
				"-o", outPath,
				"-style", tc.name,
				"-heading", "45",
				"-seed", "7",
				"-json",
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("Run exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
			}

			var doc mwstResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\nraw: %s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != outPath {
				t.Fatalf("unexpected header: %+v", doc)
			}
			if doc.Style != tc.name {
				t.Fatalf("style = %q, want %q", doc.Style, tc.name)
			}
			if doc.Vertices <= 0 || doc.Triangles <= 0 || doc.Submeshes < tc.minMats || len(doc.Materials) != doc.Submeshes {
				t.Fatalf("unexpected mesh stats: %+v", doc)
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-4 {
				t.Fatalf("BoundsMin[1] = %v, want grounded at 0", doc.BoundsMin[1])
			}
			if doc.BoundsMax[1] <= 2.5 {
				t.Fatalf("BoundsMax[1] = %v, want > 2.5", doc.BoundsMax[1])
			}

			glbBytes, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read glb: %v", err)
			}
			parsed, err := gltf.Load(glbBytes, nil)
			if err != nil {
				t.Fatalf("gltf.Load: %v", err)
			}
			if len(parsed.Materials) != doc.Submeshes {
				t.Fatalf("decoded materials = %d, want %d", len(parsed.Materials), doc.Submeshes)
			}
		})
	}
}

func TestMeshWeatherStationGeometryValidity(t *testing.T) {
	styles := []string{"stevenson", "alpine", "planetary"}
	for _, st := range styles {
		t.Run(st, func(t *testing.T) {
			built, rep, err := mwstBuild(mwstOptions{
				Style:   st,
				Heading: 120,
				Beacon:  true,
				Seed:    11,
			})
			if err != nil {
				t.Fatalf("mwstBuild(%s): %v", st, err)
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

func TestMeshWeatherStationDimensionsBeaconAndDeterminism(t *testing.T) {
	dir := t.TempDir()

	// Determinism: identical runs must produce identical GLB bytes.
	outA := filepath.Join(dir, "det_a.glb")
	outB := filepath.Join(dir, "det_b.glb")
	for _, out := range []string{outA, outB} {
		var stdout, stderr bytes.Buffer
		if code := Run([]string{
			"gen", "mesh", "weatherstation", "-o", out, "-style", "planetary",
			"-width", "2.4", "-depth", "2.2", "-height", "4.0",
			"-heading", "75", "-seed", "42",
		}, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("Run failed: code=%d stderr=%s", code, stderr.String())
		}
		if !strings.Contains(stdout.String(), "style=planetary") {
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

	// Custom dimensions produce exact requested extents and preserve unit normals.
	built, rep, err := mwstBuild(mwstOptions{
		Style:   "alpine",
		Width:   2.5,
		Depth:   2.0,
		Height:  4.5,
		Heading: 20,
		Beacon:  true,
		Seed:    5,
	})
	if err != nil {
		t.Fatalf("mwstBuild custom dims: %v", err)
	}
	if math.Abs(rep.Width-2.5) > 1e-3 || math.Abs(rep.Depth-2.0) > 1e-3 || math.Abs(rep.Height-4.5) > 1e-3 {
		t.Fatalf("custom dims mismatch: got w=%v d=%v h=%v", rep.Width, rep.Depth, rep.Height)
	}
	for _, dr := range built.Drawables {
		for _, p := range dr.Parts {
			for i, n := range p.Mesh.Normals {
				l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
				if math.IsNaN(l) || l < 0.9 || l > 1.1 {
					t.Fatalf("scaled normal %d invalid in %s: len=%v", i, p.Material.Name, l)
				}
			}
		}
	}

	// Beacon toggle removes emissive beacon material when disabled.
	_, repWithBeacon, err := mwstBuild(mwstOptions{Style: "planetary", Beacon: true, Seed: 1})
	if err != nil {
		t.Fatalf("build with beacon: %v", err)
	}
	_, repNoBeacon, err := mwstBuild(mwstOptions{Style: "planetary", Beacon: false, Seed: 1})
	if err != nil {
		t.Fatalf("build without beacon: %v", err)
	}
	if repNoBeacon.Submeshes != repWithBeacon.Submeshes-1 {
		t.Fatalf("expected 1 fewer submesh without beacon: without=%d with=%d", repNoBeacon.Submeshes, repWithBeacon.Submeshes)
	}
}

func TestMeshWeatherStationCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "err.glb")

	cases := []struct {
		name string
		args []string
	}{
		{"missing_o", []string{"gen", "mesh", "weatherstation"}},
		{"extra_arg", []string{"gen", "mesh", "weatherstation", "-o", outPath, "extra"}},
		{"bad_style", []string{"gen", "mesh", "weatherstation", "-o", outPath, "-style", "radar"}},
		{"bad_width_neg", []string{"gen", "mesh", "weatherstation", "-o", outPath, "-width", "-1"}},
		{"bad_depth_tiny", []string{"gen", "mesh", "weatherstation", "-o", outPath, "-depth", "0.05"}},
		{"bad_height_huge", []string{"gen", "mesh", "weatherstation", "-o", outPath, "-height", "100"}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			if code := Run(tc.args, nil, &stdout, &stderr); code != ExitUsage {
				t.Fatalf("Run(%v) = %d, want ExitUsage (%d); stderr=%s", tc.args, code, ExitUsage, stderr.String())
			}
		})
	}
}
