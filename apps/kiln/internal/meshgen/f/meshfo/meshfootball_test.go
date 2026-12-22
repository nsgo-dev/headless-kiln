package meshfo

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

func TestMeshFootballAllPresets(t *testing.T) {
	dir := t.TempDir()
	presets := []struct {
		name         string
		minMaterials int
	}{
		{"goalpost", 4},
		{"college", 5},
		{"downmarker", 4},
		{"sled", 4},
		{"endzone", 7},
		{"rugby", 5},
	}

	for _, tc := range presets {
		t.Run(tc.name, func(t *testing.T) {
			outPath := filepath.Join(dir, tc.name+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "mesh", "football",
				"-preset", tc.name,
				"-seed", "42",
				"-json",
				"-out", outPath,
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("preset %s exit %d: stderr=%s stdout=%s", tc.name, code, stderr.String(), stdout.String())
			}

			var doc mfblResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Preset != tc.name || doc.Output != outPath {
				t.Fatalf("unexpected result header: %+v", doc)
			}
			if doc.Vertices <= 0 || doc.Triangles <= 0 || doc.Submeshes < tc.minMaterials {
				t.Fatalf("unexpected mesh stats for %s: verts=%d tris=%d submeshes=%d", tc.name, doc.Vertices, doc.Triangles, doc.Submeshes)
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-3 {
				t.Fatalf("preset %s not grounded on y=0: boundsMin=%v", tc.name, doc.BoundsMin)
			}
			if doc.BoundsMax[1] <= doc.BoundsMin[1] {
				t.Fatalf("preset %s invalid vertical bounds: min=%v max=%v", tc.name, doc.BoundsMin, doc.BoundsMax)
			}

			data, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read glb: %v", err)
			}
			g, err := gltf.Load(data, nil)
			if err != nil {
				t.Fatalf("gltf.Load(%s): %v", tc.name, err)
			}
			if len(g.Materials) < tc.minMaterials {
				t.Fatalf("preset %s expected >= %d materials, got %d", tc.name, tc.minMaterials, len(g.Materials))
			}
		})
	}
}

func TestMeshFootballMeshValidity(t *testing.T) {
	for _, preset := range []string{"goalpost", "college", "downmarker", "sled", "endzone", "rugby"} {
		opts := mfblResolveOptions(mfblOptions{
			preset: preset,
			pylons: true,
			balls:  2,
			pads:   4,
			seed:   7,
		})
		built, rep, err := mfblBuildScene(opts)
		if err != nil {
			t.Fatalf("mfblBuildScene(%s): %v", preset, err)
		}
		if rep.vertices == 0 || rep.triangles == 0 {
			t.Fatalf("preset %s produced empty geometry", preset)
		}
		if math.Abs(rep.boundsMin[1]) > 1e-4 {
			t.Fatalf("preset %s minY=%.6f, want 0", preset, rep.boundsMin[1])
		}
		for _, d := range built.Drawables {
			for _, p := range d.Parts {
				m := p.Mesh
				if len(m.Positions) != len(m.Normals) || len(m.Positions) != len(m.UVs) {
					t.Fatalf("preset %s part %d mismatched attribute lengths", preset, p.MeshID)
				}
				if len(m.Indices)%3 != 0 {
					t.Fatalf("preset %s part %d indices not multiple of 3: %d", preset, p.MeshID, len(m.Indices))
				}
				for i, v := range m.Positions {
					if math.IsNaN(float64(v.X)) || math.IsNaN(float64(v.Y)) || math.IsNaN(float64(v.Z)) ||
						math.IsInf(float64(v.X), 0) || math.IsInf(float64(v.Y), 0) || math.IsInf(float64(v.Z), 0) {
						t.Fatalf("preset %s part %d non-finite position at %d: %v", preset, p.MeshID, i, v)
					}
				}
				for i, n := range m.Normals {
					l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
					if math.IsNaN(l) || math.Abs(l-1.0) > 1e-3 {
						t.Fatalf("preset %s part %d non-unit normal at %d: %v (len=%v)", preset, p.MeshID, i, n, l)
					}
				}
				nVerts := uint32(len(m.Positions))
				for _, idx := range m.Indices {
					if idx >= nVerts {
						t.Fatalf("preset %s part %d index %d out of range [0,%d)", preset, p.MeshID, idx, nVerts)
					}
				}
			}
		}
	}
}

func TestMeshFootballFlagsAndDeterminism(t *testing.T) {
	dir := t.TempDir()

	// Determinism check: identical inputs produce byte-identical GLBs.
	outA := filepath.Join(dir, "endzone_a.glb")
	outB := filepath.Join(dir, "endzone_b.glb")
	for _, out := range []string{outA, outB} {
		var stdout, stderr bytes.Buffer
		if code := Run([]string{
			"gen", "mesh", "football",
			"-preset", "endzone",
			"-width", "6.2",
			"-crossbar", "3.2",
			"-upright", "8.0",
			"-balls", "4",
			"-seed", "99",
			"-out", out,
		}, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("run failed (%s): %d stderr=%s", out, code, stderr.String())
		}
		if !strings.Contains(stdout.String(), "preset=endzone") || !strings.Contains(stdout.String(), "balls=4") {
			t.Fatalf("unexpected plain output: %q", stdout.String())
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
		t.Fatalf("deterministic output mismatch: lenA=%d lenB=%d", len(bytesA), len(bytesB))
	}

	// Verify -pads scales sled vertex count.
	outSled2 := filepath.Join(dir, "sled2.glb")
	outSled6 := filepath.Join(dir, "sled6.glb")
	var out2, out6, errBuf bytes.Buffer
	if code := Run([]string{"gen", "mesh", "football", "-preset", "sled", "-pads", "2", "-json", "-out", outSled2}, nil, &out2, &errBuf); code != ExitOK {
		t.Fatalf("sled2 exit %d: %s", code, errBuf.String())
	}
	if code := Run([]string{"gen", "mesh", "football", "-preset", "sled", "-pads", "6", "-json", "-out", outSled6}, nil, &out6, &errBuf); code != ExitOK {
		t.Fatalf("sled6 exit %d: %s", code, errBuf.String())
	}
	var doc2, doc6 mfblResult
	if err := json.Unmarshal(out2.Bytes(), &doc2); err != nil {
		t.Fatalf("unmarshal sled2: %v", err)
	}
	if err := json.Unmarshal(out6.Bytes(), &doc6); err != nil {
		t.Fatalf("unmarshal sled6: %v", err)
	}
	if doc6.Vertices <= doc2.Vertices || doc6.Width <= doc2.Width {
		t.Fatalf("expected 6-pad sled larger than 2-pad sled: 2-pad=%+v 6-pad=%+v", doc2, doc6)
	}

	// Verify -pylons and -balls overrides on endzone.
	outNoExtras := filepath.Join(dir, "endzone_bare.glb")
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "football",
		"-preset", "endzone",
		"-pylons=false",
		"-balls", "0",
		"-json",
		"-out", outNoExtras,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("endzone bare exit %d: %s", code, stderr.String())
	}
	var bare mfblResult
	if err := json.Unmarshal(stdout.Bytes(), &bare); err != nil {
		t.Fatalf("unmarshal bare: %v", err)
	}
	if bare.Pylons || bare.Balls != 0 {
		t.Fatalf("expected pylons=false and balls=0 override, got %+v", bare)
	}
}

func TestMeshFootballCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "football"},
		{"gen", "mesh", "football", "extra.glb", "-out", outPath},
		{"gen", "mesh", "football", "-preset", "invalid", "-out", outPath},
		{"gen", "mesh", "football", "-width", "-1", "-out", outPath},
		{"gen", "mesh", "football", "-crossbar", "-0.5", "-out", outPath},
		{"gen", "mesh", "football", "-upright", "-2", "-out", outPath},
		{"gen", "mesh", "football", "-balls", "-1", "-out", outPath},
		{"gen", "mesh", "football", "-balls", "25", "-out", outPath},
		{"gen", "mesh", "football", "-pads", "0", "-out", outPath},
		{"gen", "mesh", "football", "-pads", "9", "-out", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
