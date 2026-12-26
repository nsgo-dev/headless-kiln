package mesho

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

func TestMeshClockworkOrreryAllStyles(t *testing.T) {
	dir := t.TempDir()
	styles := []struct {
		name         string
		minMaterials int
	}{
		{"library-grand", 8},
		{"library-armillary", 8},
		{"floating-arcane", 8},
	}

	for _, tc := range styles {
		t.Run(tc.name, func(t *testing.T) {
			outPath := filepath.Join(dir, tc.name+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "mesh", "orrery",
				"-style", tc.name,
				"-width", "1.4",
				"-depth", "1.4",
				"-height", "1.6",
				"-planets", "6",
				"-phase", "45",
				"-seed", "17",
				"-json",
				"-o", outPath,
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("style %s exit %d: stderr=%s stdout=%s", tc.name, code, stderr.String(), stdout.String())
			}

			var doc mcorrResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Style != tc.name || doc.Output != outPath {
				t.Fatalf("unexpected result header: %+v", doc)
			}
			if !doc.Lit || !doc.HasEmissive || doc.Planets != 6 || math.Abs(doc.Phase-45.0) > 1e-3 {
				t.Fatalf("unexpected options in report for %s: %+v", tc.name, doc)
			}
			if doc.Vertices <= 0 || doc.Triangles <= 0 || doc.Submeshes < tc.minMaterials {
				t.Fatalf("unexpected mesh stats for %s: verts=%d tris=%d submeshes=%d", tc.name, doc.Vertices, doc.Triangles, doc.Submeshes)
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-3 {
				t.Fatalf("style %s not grounded on y=0: boundsMin=%v", tc.name, doc.BoundsMin)
			}
			gotW := doc.BoundsMax[0] - doc.BoundsMin[0]
			gotH := doc.BoundsMax[1] - doc.BoundsMin[1]
			gotD := doc.BoundsMax[2] - doc.BoundsMin[2]
			if math.Abs(gotW-1.4) > 1e-2 || math.Abs(gotH-1.6) > 1e-2 || math.Abs(gotD-1.4) > 1e-2 {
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
			if len(g.Materials) < tc.minMaterials {
				t.Fatalf("style %s expected >= %d materials, got %d", tc.name, tc.minMaterials, len(g.Materials))
			}
		})
	}
}

func TestMeshClockworkOrreryMeshValidity(t *testing.T) {
	styles := []string{"grand", "armillary", "arcane"}
	for idx, style := range styles {
		opts := mcorrOptions{
			style:   style,
			width:   1.25,
			depth:   1.15,
			height:  1.55,
			planets: 4 + idx,
			phase:   float64(idx * 60),
			lit:     true,
			seed:    int64(idx + 11),
		}
		built, rep, err := mcorrBuildScene(opts)
		if err != nil {
			t.Fatalf("mcorrBuildScene(%s): %v", style, err)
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
				for _, idx := range m.Indices {
					if idx >= nVerts {
						t.Fatalf("style %s part %d index %d out of range [0,%d)", style, p.MeshID, idx, nVerts)
					}
				}
			}
		}
	}
}

func TestMeshClockworkOrreryVariationsAndDeterminism(t *testing.T) {
	dir := t.TempDir()

	// Determinism: identical inputs produce byte-identical GLBs.
	outA := filepath.Join(dir, "grand_a.glb")
	outB := filepath.Join(dir, "grand_b.glb")
	for _, out := range []string{outA, outB} {
		var stdout, stderr bytes.Buffer
		if code := Run([]string{
			"gen", "mesh", "orrery",
			"-style", "library-grand",
			"-planets", "5",
			"-phase", "30",
			"-seed", "99",
			"-o", out,
		}, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("run failed (%s): %d stderr=%s", out, code, stderr.String())
		}
		if !strings.Contains(stdout.String(), "style=library-grand") || !strings.Contains(stdout.String(), "planets=5") || !strings.Contains(stdout.String(), "lit=true") {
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

	// Phase variation changes orbital geometry.
	outPhase := filepath.Join(dir, "grand_phase.glb")
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "orrery",
		"-style", "library-grand",
		"-planets", "5",
		"-phase", "150",
		"-seed", "99",
		"-o", outPhase,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("phase run failed: %d stderr=%s", code, stderr.String())
	}
	bytesPhase, err := os.ReadFile(outPhase)
	if err != nil {
		t.Fatalf("read %s: %v", outPhase, err)
	}
	if bytes.Equal(bytesA, bytesPhase) {
		t.Fatalf("expected -phase 150 to produce different geometry than -phase 30")
	}

	// Planet count variation changes triangle count.
	_, repMin, err := mcorrBuildScene(mcorrOptions{style: "armillary", width: 1.2, depth: 1.2, height: 1.45, planets: 3, phase: 0, lit: true, seed: 5})
	if err != nil {
		t.Fatalf("planets=3 failed: %v", err)
	}
	_, repMax, err := mcorrBuildScene(mcorrOptions{style: "armillary", width: 1.2, depth: 1.2, height: 1.45, planets: 8, phase: 0, lit: true, seed: 5})
	if err != nil {
		t.Fatalf("planets=8 failed: %v", err)
	}
	if repMax.Triangles <= repMin.Triangles {
		t.Fatalf("expected 8 planets (%d tris) to exceed 3 planets (%d tris)", repMax.Triangles, repMin.Triangles)
	}

	// Unlit mode clears emissive materials.
	_, repUnlit, err := mcorrBuildScene(mcorrOptions{style: "arcane", width: 1.2, depth: 1.2, height: 1.45, planets: 6, phase: 0, lit: false, seed: 3})
	if err != nil {
		t.Fatalf("unlit arcane failed: %v", err)
	}
	if repUnlit.HasEmissive {
		t.Fatalf("expected -lit=false to disable emissive materials")
	}
}

func TestMeshClockworkOrreryCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "orrery", "-style", "library-grand"},
		{"gen", "mesh", "orrery", "-style", "library-grand", "extra.glb", "-o", outPath},
		{"gen", "mesh", "orrery", "-style", "unknown", "-o", outPath},
		{"gen", "mesh", "orrery", "-style", "library-grand", "-width", "0", "-o", outPath},
		{"gen", "mesh", "orrery", "-style", "library-grand", "-depth", "-1", "-o", outPath},
		{"gen", "mesh", "orrery", "-style", "library-grand", "-height", "0", "-o", outPath},
		{"gen", "mesh", "orrery", "-style", "library-grand", "-planets", "2", "-o", outPath},
		{"gen", "mesh", "orrery", "-style", "library-grand", "-planets", "9", "-o", outPath},
		{"gen", "mesh", "orrery", "-style", "library-grand", "-phase", "NaN", "-o", outPath},
		{"gen", "mesh", "orrery", "-style", "library-grand", "-phase", "Inf", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
