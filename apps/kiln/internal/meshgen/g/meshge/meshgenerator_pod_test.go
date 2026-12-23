package meshge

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

func TestMeshGeneratorPodAllStyles(t *testing.T) {
	dir := t.TempDir()
	styles := []struct {
		name            string
		wantDefaultMat  string
		minMaterialSets int
	}{
		{"diesel", "olive", 9},
		{"fusion", "scifi", 9},
		{"portable", "safety", 9},
	}

	for _, tc := range styles {
		t.Run(tc.name, func(t *testing.T) {
			outPath := filepath.Join(dir, tc.name+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "mesh", "generator",
				"-style", mgnpdTestStyles[tc.name],
				"-width", "1.8",
				"-depth", "1.05",
				"-height", "1.35",
				"-seed", "19",
				"-json",
				"-o", outPath,
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("style %s exit %d: stderr=%s stdout=%s", tc.name, code, stderr.String(), stdout.String())
			}

			var doc mgnpdResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Style != tc.name || doc.Output != outPath {
				t.Fatalf("unexpected result header: %+v", doc)
			}
			if doc.Material != tc.wantDefaultMat || !doc.Lit || !doc.HasEmissive {
				t.Fatalf("unexpected options in report for %s: %+v", tc.name, doc)
			}
			if doc.Vertices <= 0 || doc.Triangles <= 0 || doc.Submeshes < tc.minMaterialSets {
				t.Fatalf("unexpected mesh stats for %s: verts=%d tris=%d submeshes=%d", tc.name, doc.Vertices, doc.Triangles, doc.Submeshes)
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-3 {
				t.Fatalf("style %s not grounded on y=0: boundsMin=%v", tc.name, doc.BoundsMin)
			}
			gotW := doc.BoundsMax[0] - doc.BoundsMin[0]
			gotH := doc.BoundsMax[1] - doc.BoundsMin[1]
			gotD := doc.BoundsMax[2] - doc.BoundsMin[2]
			if math.Abs(gotW-1.8) > 1e-2 || math.Abs(gotH-1.35) > 1e-2 || math.Abs(gotD-1.05) > 1e-2 {
				t.Fatalf("style %s bounds mismatch: got W=%.4f H=%.4f D=%.4f", tc.name, gotW, gotH, gotD)
			}

			data, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read glb: %v", err)
			}
			g, err := gltf.Load(data, nil)
			if err != nil {
				t.Fatalf("gltf.Load(%s): %v", tc.name, err)
			}
			if len(g.Materials) < tc.minMaterialSets {
				t.Fatalf("style %s expected >= %d materials, got %d", tc.name, tc.minMaterialSets, len(g.Materials))
			}
		})
	}
}

func TestMeshGeneratorPodMeshValidity(t *testing.T) {
	styles := []string{"diesel", "fusion", "portable"}
	materials := []string{"olive", "desert", "safety", "scifi", "weathered"}

	for idx, style := range styles {
		opts := mgnpdOptions{
			style:    style,
			material: materials[idx%len(materials)],
			width:    1.5,
			depth:    0.9,
			height:   1.2,
			lit:      true,
			seed:     int64(idx + 7),
		}
		built, rep, err := mgnpdBuildScene(opts)
		if err != nil {
			t.Fatalf("mgnpdBuildScene(%s): %v", style, err)
		}
		if rep.Vertices == 0 || rep.Triangles == 0 || !rep.HasEmissive {
			t.Fatalf("style %s invalid report: %+v", style, rep)
		}
		if math.Abs(rep.BoundsMin[1]) > 1e-4 {
			t.Fatalf("style %s minY=%.6f, want 0", style, rep.BoundsMin[1])
		}
		for _, d := range built.Drawables {
			for _, p := range d.Parts {
				m := p.Mesh
				if len(m.Positions) != len(m.Normals) || len(m.Positions) != len(m.UVs) {
					t.Fatalf("style %s part %d mismatched attribute lengths", style, p.MeshID)
				}
				if len(m.Indices)%3 != 0 {
					t.Fatalf("style %s part %d indices not multiple of 3: %d", style, p.MeshID, len(m.Indices))
				}
				for i, v := range m.Positions {
					if math.IsNaN(float64(v.X)) || math.IsNaN(float64(v.Y)) || math.IsNaN(float64(v.Z)) ||
						math.IsInf(float64(v.X), 0) || math.IsInf(float64(v.Y), 0) || math.IsInf(float64(v.Z), 0) {
						t.Fatalf("style %s part %d non-finite position at %d: %v", style, p.MeshID, i, v)
					}
				}
				for i, n := range m.Normals {
					l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
					if math.IsNaN(l) || math.Abs(l-1.0) > 1e-3 {
						t.Fatalf("style %s part %d non-unit normal at %d: %v (len=%v)", style, p.MeshID, i, n, l)
					}
				}
				for i, uv := range m.UVs {
					if math.IsNaN(float64(uv.X)) || math.IsNaN(float64(uv.Y)) ||
						math.IsInf(float64(uv.X), 0) || math.IsInf(float64(uv.Y), 0) {
						t.Fatalf("style %s part %d non-finite uv at %d: %v", style, p.MeshID, i, uv)
					}
				}
				nVerts := uint32(len(m.Positions))
				for _, ix := range m.Indices {
					if ix >= nVerts {
						t.Fatalf("style %s part %d index %d out of range [0,%d)", style, p.MeshID, ix, nVerts)
					}
				}
			}
		}
	}
}

func TestMeshGeneratorPodVariationsAndDeterminism(t *testing.T) {
	dir := t.TempDir()

	// Determinism: identical inputs produce byte-identical GLBs.
	outA := filepath.Join(dir, "diesel_a.glb")
	outB := filepath.Join(dir, "diesel_b.glb")
	for _, out := range []string{outA, outB} {
		var stdout, stderr bytes.Buffer
		if code := Run([]string{
			"gen", "mesh", "generator",
			"-style", "skid-diesel",
			"-material", "desert",
			"-seed", "42",
			"-o", out,
		}, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("run failed (%s): %d stderr=%s", out, code, stderr.String())
		}
		if !strings.Contains(stdout.String(), "style=diesel") ||
			!strings.Contains(stdout.String(), "material=desert") ||
			!strings.Contains(stdout.String(), "lit=true") {
			t.Fatalf("unexpected plain stdout: %q", stdout.String())
		}
	}
	bytesA, err := os.ReadFile(outA)
	if err != nil {
		t.Fatalf("read %s: %v", outA, err)
	}
	bytesB, err := os.ReadFile(outB)
	if err != nil {
		t.Fatalf("read %s: %v", outB, err)
	}
	if !bytes.Equal(bytesA, bytesB) {
		t.Fatalf("identical seed and flags produced non-deterministic GLB output")
	}

	// Different seed alters geometry (gauge needles, breaker switch tilt, rain-cap angle).
	outSeed := filepath.Join(dir, "diesel_seed.glb")
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "generator",
		"-style", "skid-diesel",
		"-material", "desert",
		"-seed", "105",
		"-o", outSeed,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("seed run failed: %d stderr=%s", code, stderr.String())
	}
	bytesSeed, err := os.ReadFile(outSeed)
	if err != nil {
		t.Fatalf("read %s: %v", outSeed, err)
	}
	if bytes.Equal(bytesA, bytesSeed) {
		t.Fatalf("expected different -seed to produce different geometry")
	}

	// Material preset variation works for all presets.
	for _, mat := range []string{"olive", "desert", "safety", "scifi", "weathered"} {
		_, rep, err := mgnpdBuildScene(mgnpdOptions{
			style:    "portable",
			material: mat,
			width:    1.2,
			depth:    0.85,
			height:   1.0,
			lit:      true,
			seed:     3,
		})
		if err != nil {
			t.Fatalf("material %s failed: %v", mat, err)
		}
		if rep.Material != mat {
			t.Fatalf("got material %q, want %q", rep.Material, mat)
		}
	}

	// Unlit mode clears emissive materials.
	_, repUnlit, err := mgnpdBuildScene(mgnpdOptions{
		style:    "fusion",
		material: "scifi",
		width:    1.4,
		depth:    1.4,
		height:   1.5,
		lit:      false,
		seed:     5,
	})
	if err != nil {
		t.Fatalf("unlit fusion failed: %v", err)
	}
	if repUnlit.HasEmissive {
		t.Fatalf("expected -lit=false to disable emissive materials")
	}
}

func TestMeshGeneratorPodCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "generator"},
		{"gen", "mesh", "generator", "extra.glb", "-o", outPath},
		{"gen", "mesh", "generator", "-style", "skid-diesel", "-material", "unknown", "-o", outPath},
		{"gen", "mesh", "generator", "-style", "skid-diesel", "-width", "0", "-o", outPath},
		{"gen", "mesh", "generator", "-style", "skid-diesel", "-depth", "-1", "-o", outPath},
		{"gen", "mesh", "generator", "-style", "skid-diesel", "-height", "0", "-o", outPath},
		{"gen", "mesh", "generator", "-style", "skid-diesel", "-width", "NaN", "-o", outPath},
		{"gen", "mesh", "generator", "-style", "skid-diesel", "-height", "Inf", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}

// mgnpdTestStyles are the generator styles that build each generator pod style.
var mgnpdTestStyles = map[string]string{"diesel": "skid-diesel", "fusion": "outrigger-fusion", "portable": "roll-cage"}

func TestMeshGeneratorPodFlagsRejectedElsewhere(t *testing.T) {
	outPath := filepath.Join(t.TempDir(), "x.glb")
	for _, args := range [][]string{
		{"gen", "mesh", "generator", "-style", "diesel", "-width", "1.2", "-o", outPath},
		{"gen", "mesh", "generator", "-seed", "3", "-o", outPath},
		{"gen", "mesh", "generator", "-style", "roll-cage", "-scale", "1.5", "-o", outPath},
		{"gen", "mesh", "generator", "-style", "skid-diesel", "-body-color", "#112233", "-o", outPath},
	} {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("%v: exit %d, want usage error; stderr=%s", args, code, stderr.String())
		}
	}
}
