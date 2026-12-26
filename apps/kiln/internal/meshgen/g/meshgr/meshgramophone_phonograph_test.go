package meshgr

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

func TestMeshPhonographAllStyles(t *testing.T) {
	styles := []struct {
		name        string
		minSubmesh  int
		wantContain []string
	}{
		{
			name:        "morning-glory",
			minSubmesh:  7,
			wantContain: []string{"phonograph_wood_cabinet", "phonograph_brass", "phonograph_shellac", "phonograph_label_crimson", "phonograph_felt_green"},
		},
		{
			name:        "edison-cylinder",
			minSubmesh:  6,
			wantContain: []string{"phonograph_wood_cabinet", "phonograph_brass", "phonograph_dark_iron", "phonograph_shellac", "phonograph_label_crimson"},
		},
		{
			name:        "record-cabinet",
			minSubmesh:  8,
			wantContain: []string{"phonograph_wood_cabinet", "phonograph_brass", "phonograph_shellac", "phonograph_felt_green", "phonograph_paper_cream"},
		},
	}

	dir := t.TempDir()
	for _, tc := range styles {
		t.Run(tc.name, func(t *testing.T) {
			outPath := filepath.Join(dir, tc.name+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "mesh", "gramophone",
				"-style", tc.name,
				"-seed", "42",
				"-json",
				"-o", outPath,
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("style %s exit %d: stderr=%s stdout=%s", tc.name, code, stderr.String(), stdout.String())
			}

			var doc mphgResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != outPath ||
				doc.Style != tc.name || doc.Vertices <= 0 || doc.Triangles <= 0 || doc.Submeshes < tc.minSubmesh {
				t.Fatalf("unexpected doc for %s: %+v", tc.name, doc)
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-4 {
				t.Fatalf("style %s not grounded at Y=0: min=%v max=%v", tc.name, doc.BoundsMin, doc.BoundsMax)
			}
			if doc.BoundsMax[1] <= 0.3 {
				t.Fatalf("style %s height too small: max=%v", tc.name, doc.BoundsMax)
			}

			matSet := make(map[string]bool, len(doc.Materials))
			for _, m := range doc.Materials {
				matSet[m] = true
			}
			for _, want := range tc.wantContain {
				if !matSet[want] {
					t.Fatalf("style %s missing material %q in %v", tc.name, want, doc.Materials)
				}
			}

			data, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read output glb: %v", err)
			}
			g, err := gltf.Load(data, nil)
			if err != nil {
				t.Fatalf("gltf.Load failed for %s: %v", tc.name, err)
			}
			if len(g.Materials) != doc.Submeshes {
				t.Fatalf("style %s: expected %d materials in GLB, got %d", tc.name, doc.Submeshes, len(g.Materials))
			}
		})
	}
}

func TestMeshPhonographGeometryAndFlags(t *testing.T) {
	// Verify geometry integrity (unit normals, valid UVs, in-range indices, finite vertices) across all styles.
	for _, style := range []string{"gramophone", "cylinder", "victrola"} {
		built, rep, err := mphgBuild(mphgOptions{
			Style:     style,
			HornAngle: 25,
			LidAngle:  70,
			Segments:  20,
			Seed:      7,
		})
		if err != nil {
			t.Fatalf("mphgBuild %s: %v", style, err)
		}
		if rep.Vertices <= 0 || rep.Triangles <= 0 {
			t.Fatalf("style %s empty mesh: %+v", style, rep)
		}
		for _, dr := range built.Drawables {
			for _, p := range dr.Parts {
				nPos := len(p.Mesh.Positions)
				if nPos == 0 || len(p.Mesh.Normals) != nPos || len(p.Mesh.UVs) != nPos {
					t.Fatalf("style %s part %s attribute mismatch: pos=%d norm=%d uv=%d",
						style, p.Material.Name, nPos, len(p.Mesh.Normals), len(p.Mesh.UVs))
				}
				if len(p.Mesh.Indices) == 0 || len(p.Mesh.Indices)%3 != 0 {
					t.Fatalf("style %s part %s invalid index count: %d", style, p.Material.Name, len(p.Mesh.Indices))
				}
				for _, idx := range p.Mesh.Indices {
					if int(idx) >= nPos {
						t.Fatalf("style %s part %s out-of-range index %d >= %d", style, p.Material.Name, idx, nPos)
					}
				}
				for i, v := range p.Mesh.Positions {
					if math.IsNaN(float64(v.X)) || math.IsNaN(float64(v.Y)) || math.IsNaN(float64(v.Z)) ||
						math.IsInf(float64(v.X), 0) || math.IsInf(float64(v.Y), 0) || math.IsInf(float64(v.Z), 0) {
						t.Fatalf("style %s part %s non-finite vertex %d: %+v", style, p.Material.Name, i, v)
					}
				}
				for i, n := range p.Mesh.Normals {
					nLen := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
					if math.IsNaN(nLen) || math.Abs(nLen-1.0) > 1e-2 {
						t.Fatalf("style %s part %s non-unit normal %d: %+v (len=%v)", style, p.Material.Name, i, n, nLen)
					}
				}
				for i, uv := range p.Mesh.UVs {
					if math.IsNaN(float64(uv.X)) || math.IsNaN(float64(uv.Y)) ||
						math.IsInf(float64(uv.X), 0) || math.IsInf(float64(uv.Y), 0) {
						t.Fatalf("style %s part %s non-finite uv %d: %+v", style, p.Material.Name, i, uv)
					}
				}
			}
		}
	}

	// Explicit -width, -depth, -height overrides produce matching bounds.
	dir := t.TempDir()
	outCustom := filepath.Join(dir, "custom.glb")
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "gramophone",
		"-style", "record-cabinet",
		"-width", "0.60",
		"-depth", "0.55",
		"-height", "1.25",
		"-lid-angle", "80",
		"-segments", "16",
		"-o", outCustom,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("custom victrola exit %d: stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "style=record-cabinet") || !strings.Contains(stdout.String(), outCustom) {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}

	_, repCustom, err := mphgBuild(mphgOptions{
		Style:    "victrola",
		Width:    0.60,
		Depth:    0.55,
		Height:   1.25,
		LidAngle: 80,
		Segments: 16,
		Seed:     1,
	})
	if err != nil {
		t.Fatalf("mphgBuild custom: %v", err)
	}
	if math.Abs(repCustom.Width-0.60) > 1e-3 || math.Abs(repCustom.Depth-0.55) > 1e-3 || math.Abs(repCustom.Height-1.25) > 1e-3 {
		t.Fatalf("custom dimensions mismatch: got (%.4f, %.4f, %.4f), want (0.60, 0.55, 1.25)",
			repCustom.Width, repCustom.Depth, repCustom.Height)
	}
}

func TestMeshPhonographDeterminism(t *testing.T) {
	dir := t.TempDir()
	out1 := filepath.Join(dir, "det1.glb")
	out2 := filepath.Join(dir, "det2.glb")

	for _, out := range []string{out1, out2} {
		var stdout, stderr bytes.Buffer
		if code := Run([]string{
			"gen", "mesh", "gramophone",
			"-style", "morning-glory",
			"-horn-angle", "-20",
			"-segments", "24",
			"-seed", "99",
			"-o", out,
		}, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("run %s failed: %d %s", out, code, stderr.String())
		}
	}

	b1, err := os.ReadFile(out1)
	if err != nil {
		t.Fatalf("read det1: %v", err)
	}
	b2, err := os.ReadFile(out2)
	if err != nil {
		t.Fatalf("read det2: %v", err)
	}
	if !bytes.Equal(b1, b2) {
		t.Fatalf("non-deterministic GLB output: len1=%d len2=%d", len(b1), len(b2))
	}
}

func TestMeshPhonographCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "gramophone", "-style", "morning-glory"},
		{"gen", "mesh", "gramophone", "-style", "morning-glory", "extra.glb", "-o", outPath},
		{"gen", "mesh", "gramophone", "-style", "unknown", "-o", outPath},
		{"gen", "mesh", "gramophone", "-style", "morning-glory", "-width", "-1", "-o", outPath},
		{"gen", "mesh", "gramophone", "-style", "morning-glory", "-depth", "-0.5", "-o", outPath},
		{"gen", "mesh", "gramophone", "-style", "morning-glory", "-height", "-2", "-o", outPath},
		{"gen", "mesh", "gramophone", "-style", "morning-glory", "-lid-angle", "-5", "-o", outPath},
		{"gen", "mesh", "gramophone", "-style", "morning-glory", "-lid-angle", "120", "-o", outPath},
		{"gen", "mesh", "gramophone", "-style", "morning-glory", "-segments", "7", "-o", outPath},
		{"gen", "mesh", "gramophone", "-style", "morning-glory", "-segments", "49", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
