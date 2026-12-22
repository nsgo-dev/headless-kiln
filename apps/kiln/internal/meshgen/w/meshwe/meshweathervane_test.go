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

func TestMeshWeathervaneAllPresetsJSON(t *testing.T) {
	presets := []struct {
		name          string
		defaultFinish string
	}{
		{"rooster", "copper"},
		{"dragon", "iron"},
		{"ship", "verdigris"},
		{"anemometer", "steel"},
		{"cupola", "copper"},
		{"witch", "iron"},
	}

	dir := t.TempDir()
	for _, tc := range presets {
		t.Run(tc.name, func(t *testing.T) {
			outPath := filepath.Join(dir, tc.name+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "mesh", "weathervane",
				"-out", outPath,
				"-preset", tc.name,
				"-heading", "45",
				"-seed", "7",
				"-json",
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("Run exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
			}

			var doc mwvnResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\nraw: %s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != outPath {
				t.Fatalf("unexpected header: %+v", doc)
			}
			if doc.Preset != tc.name || doc.Finish != tc.defaultFinish {
				t.Fatalf("preset=%q finish=%q, want %q / %q", doc.Preset, doc.Finish, tc.name, tc.defaultFinish)
			}
			if doc.Vertices <= 0 || doc.Triangles <= 0 || doc.Materials < 3 || doc.Submeshes != doc.Materials {
				t.Fatalf("unexpected mesh stats: %+v", doc)
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-4 {
				t.Fatalf("BoundsMin[1] = %v, want grounded at 0", doc.BoundsMin[1])
			}
			if doc.BoundsMax[1] <= 1.0 {
				t.Fatalf("BoundsMax[1] = %v, want > 1.0", doc.BoundsMax[1])
			}

			glbBytes, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read glb: %v", err)
			}
			parsed, err := gltf.Load(glbBytes, nil)
			if err != nil {
				t.Fatalf("gltf.Load: %v", err)
			}
			if len(parsed.Materials) != doc.Materials {
				t.Fatalf("decoded materials = %d, want %d", len(parsed.Materials), doc.Materials)
			}
		})
	}
}

func TestMeshWeathervaneFinishesAndMeshValidity(t *testing.T) {
	finishes := []string{"copper", "verdigris", "iron", "brass", "steel"}
	for _, fin := range finishes {
		t.Run(fin, func(t *testing.T) {
			built, rep, err := mwvnBuild(mwvnOptions{
				Preset:    "rooster",
				Scale:     1.0,
				Heading:   135,
				Cardinals: true,
				Finish:    fin,
				Seed:      3,
			})
			if err != nil {
				t.Fatalf("mwvnBuild(%s): %v", fin, err)
			}
			if rep.Finish != fin {
				t.Fatalf("rep.Finish = %q, want %q", rep.Finish, fin)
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
						if math.IsNaN(l) || l < 0.5 || l > 1.5 {
							t.Fatalf("invalid normal %d in part %s: %+v (len=%v)", i, p.Material.Name, n, l)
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

func TestMeshWeathervaneFlagsAndDeterminism(t *testing.T) {
	dir := t.TempDir()

	// Determinism: two identical runs must produce identical GLB bytes.
	outA := filepath.Join(dir, "det_a.glb")
	outB := filepath.Join(dir, "det_b.glb")
	for _, out := range []string{outA, outB} {
		var stdout, stderr bytes.Buffer
		if code := Run([]string{
			"gen", "mesh", "weathervane", "-out", out, "-preset", "cupola",
			"-finish", "verdigris", "-heading", "210", "-seed", "42",
		}, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("Run failed: code=%d stderr=%s", code, stderr.String())
		}
		if !strings.Contains(stdout.String(), "preset=cupola") || !strings.Contains(stdout.String(), "finish=verdigris") {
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

	// Cardinals flag reduces geometry when disabled.
	_, repWith, err := mwvnBuild(mwvnOptions{Preset: "dragon", Scale: 1, Heading: 0, Cardinals: true, Seed: 1})
	if err != nil {
		t.Fatalf("build with cardinals: %v", err)
	}
	_, repWithout, err := mwvnBuild(mwvnOptions{Preset: "dragon", Scale: 1, Heading: 0, Cardinals: false, Seed: 1})
	if err != nil {
		t.Fatalf("build without cardinals: %v", err)
	}
	if repWithout.Triangles >= repWith.Triangles {
		t.Fatalf("expected fewer triangles without cardinals: without=%d with=%d", repWithout.Triangles, repWith.Triangles)
	}

	// Scale flag scales bounding height proportionally.
	_, rep1x, err := mwvnBuild(mwvnOptions{Preset: "anemometer", Scale: 1.0, Heading: 0, Cardinals: true, Seed: 1})
	if err != nil {
		t.Fatalf("build 1x: %v", err)
	}
	_, rep2x, err := mwvnBuild(mwvnOptions{Preset: "anemometer", Scale: 2.0, Heading: 0, Cardinals: true, Seed: 1})
	if err != nil {
		t.Fatalf("build 2x: %v", err)
	}
	if math.Abs(rep2x.BoundsMax[1]-2.0*rep1x.BoundsMax[1]) > 1e-3 {
		t.Fatalf("2x height=%v, want ~%v", rep2x.BoundsMax[1], 2.0*rep1x.BoundsMax[1])
	}

	// Heading flag rotates vane geometry.
	_, repH0, err := mwvnBuild(mwvnOptions{Preset: "witch", Scale: 1.0, Heading: 0, Cardinals: false, Seed: 1})
	if err != nil {
		t.Fatalf("build heading 0: %v", err)
	}
	_, repH90, err := mwvnBuild(mwvnOptions{Preset: "witch", Scale: 1.0, Heading: 90, Cardinals: false, Seed: 1})
	if err != nil {
		t.Fatalf("build heading 90: %v", err)
	}
	if repH0.Triangles != repH90.Triangles {
		t.Fatalf("heading changed triangle count: %d vs %d", repH0.Triangles, repH90.Triangles)
	}
	// At heading=0 the vane extends primarily along X; at heading=90 it extends primarily along Z.
	if math.Abs(repH0.BoundsMax[0]-repH90.BoundsMax[0]) < 0.1 {
		t.Fatalf("heading=90 did not rotate bounds: h0=%v h90=%v", repH0.BoundsMax, repH90.BoundsMax)
	}
}

func TestMeshWeathervaneCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "err.glb")

	cases := []struct {
		name string
		args []string
	}{
		{"missing_out", []string{"gen", "mesh", "weathervane"}},
		{"extra_arg", []string{"gen", "mesh", "weathervane", "-out", outPath, "extra"}},
		{"bad_preset", []string{"gen", "mesh", "weathervane", "-out", outPath, "-preset", "gargoyle"}},
		{"bad_finish", []string{"gen", "mesh", "weathervane", "-out", outPath, "-finish", "plastic"}},
		{"bad_scale_zero", []string{"gen", "mesh", "weathervane", "-out", outPath, "-scale", "0"}},
		{"bad_scale_huge", []string{"gen", "mesh", "weathervane", "-out", outPath, "-scale", "100"}},
		{"bad_heading_neg", []string{"gen", "mesh", "weathervane", "-out", outPath, "-heading", "-5"}},
		{"bad_heading_over", []string{"gen", "mesh", "weathervane", "-out", outPath, "-heading", "400"}},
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
