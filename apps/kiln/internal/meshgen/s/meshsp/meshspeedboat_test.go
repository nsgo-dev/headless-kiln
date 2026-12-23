package meshsp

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

func TestMeshSpeedboatStylesAndValidity(t *testing.T) {
	cases := []struct {
		style          string
		engines        int
		lit            bool
		wantMinSubmesh int
	}{
		{"runabout", 1, true, 10},
		{"runabout", 2, false, 10},
		{"racer", 2, true, 10},
		{"racer", 3, false, 10},
		{"patrol", 2, true, 10},
		{"patrol", 1, false, 10},
	}

	for _, tc := range cases {
		name := tc.style
		if tc.lit {
			name += "_lit"
		} else {
			name += "_unlit"
		}
		t.Run(name, func(t *testing.T) {
			opts := mspbtOptions{
				Style:   tc.style,
				Engines: tc.engines,
				Lit:     tc.lit,
				Seed:    42,
			}
			built, rep, err := mspbtBuild(opts)
			if err != nil {
				t.Fatalf("mspbtBuild(%s) failed: %v", name, err)
			}
			if rep.Style != tc.style {
				t.Fatalf("style = %q, want %q", rep.Style, tc.style)
			}
			if rep.Engines != tc.engines {
				t.Fatalf("engines = %d, want %d", rep.Engines, tc.engines)
			}
			if rep.Lit != tc.lit {
				t.Fatalf("lit = %t, want %t", rep.Lit, tc.lit)
			}
			if rep.HasEmissive != tc.lit {
				t.Fatalf("HasEmissive = %t, want %t", rep.HasEmissive, tc.lit)
			}
			if rep.Submeshes < tc.wantMinSubmesh {
				t.Fatalf("submeshes = %d, want >= %d", rep.Submeshes, tc.wantMinSubmesh)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 {
				t.Fatalf("empty geometry: verts=%d tris=%d", rep.Vertices, rep.Triangles)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-4 {
				t.Fatalf("speedboat not grounded on y=0: BoundsMin=%v", rep.BoundsMin)
			}
			if rep.BoundsMax[1] <= 0.8 {
				t.Fatalf("speedboat height too small: BoundsMax=%v", rep.BoundsMax)
			}

			if len(built.Drawables) != 1 {
				t.Fatalf("expected 1 drawable, got %d", len(built.Drawables))
			}
			for _, part := range built.Drawables[0].Parts {
				m := part.Mesh
				if len(m.Positions) == 0 || len(m.Indices) == 0 || len(m.Indices)%3 != 0 {
					t.Fatalf("invalid part %s: pos=%d idx=%d", part.Material.Name, len(m.Positions), len(m.Indices))
				}
				if len(m.Normals) != len(m.Positions) || len(m.UVs) != len(m.Positions) {
					t.Fatalf("mismatched attributes on %s: pos=%d norm=%d uv=%d",
						part.Material.Name, len(m.Positions), len(m.Normals), len(m.UVs))
				}
				for i, p := range m.Positions {
					if !mspbtIsFinite(float64(p.X)) || !mspbtIsFinite(float64(p.Y)) || !mspbtIsFinite(float64(p.Z)) {
						t.Fatalf("non-finite position %d in %s: %+v", i, part.Material.Name, p)
					}
				}
				for i, n := range m.Normals {
					if !mspbtIsFinite(float64(n.X)) || !mspbtIsFinite(float64(n.Y)) || !mspbtIsFinite(float64(n.Z)) {
						t.Fatalf("non-finite normal %d in %s: %+v", i, part.Material.Name, n)
					}
					l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
					if math.Abs(l-1.0) > 1e-2 {
						t.Fatalf("non-unit normal %d in %s: len=%v", i, part.Material.Name, l)
					}
				}
				for i, uv := range m.UVs {
					if !mspbtIsFinite(float64(uv.X)) || !mspbtIsFinite(float64(uv.Y)) {
						t.Fatalf("non-finite uv %d in %s: %+v", i, part.Material.Name, uv)
					}
				}
				vCount := uint32(len(m.Positions))
				for i, idx := range m.Indices {
					if idx >= vCount {
						t.Fatalf("index %d out of range (%d >= %d) in %s", i, idx, vCount, part.Material.Name)
					}
				}
			}
		})
	}
}

func TestMeshSpeedboatEngineCountVariation(t *testing.T) {
	_, rep1, err := mspbtBuild(mspbtOptions{Style: "racer", Engines: 1, Lit: true, Seed: 7})
	if err != nil {
		t.Fatalf("engines=1 failed: %v", err)
	}
	_, rep2, err := mspbtBuild(mspbtOptions{Style: "racer", Engines: 2, Lit: true, Seed: 7})
	if err != nil {
		t.Fatalf("engines=2 failed: %v", err)
	}
	_, rep3, err := mspbtBuild(mspbtOptions{Style: "racer", Engines: 3, Lit: true, Seed: 7})
	if err != nil {
		t.Fatalf("engines=3 failed: %v", err)
	}
	if !(rep1.Triangles < rep2.Triangles && rep2.Triangles < rep3.Triangles) {
		t.Fatalf("expected strictly increasing triangles for 1/2/3 engines, got %d / %d / %d",
			rep1.Triangles, rep2.Triangles, rep3.Triangles)
	}
}

func TestMeshSpeedboatDeterminism(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")

	argsFor := func(out string) []string {
		return []string{
			"gen", "mesh", "speedboat",
			"-style", "patrol",
			"-width", "2.9",
			"-depth", "8.6",
			"-height", "2.8",
			"-engines", "2",
			"-lit",
			"-seed", "99",
			"-o", out,
		}
	}

	var stdout, stderr bytes.Buffer
	if code := Run(argsFor(outA), nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("first run failed: exit=%d stderr=%s", code, stderr.String())
	}
	stdout.Reset()
	stderr.Reset()
	if code := Run(argsFor(outB), nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("second run failed: exit=%d stderr=%s", code, stderr.String())
	}

	bytesA, err := os.ReadFile(outA)
	if err != nil {
		t.Fatalf("read a.glb: %v", err)
	}
	bytesB, err := os.ReadFile(outB)
	if err != nil {
		t.Fatalf("read b.glb: %v", err)
	}
	if !bytes.Equal(bytesA, bytesB) {
		t.Fatalf("GLB output is not byte-for-byte deterministic (%d vs %d bytes)", len(bytesA), len(bytesB))
	}
}

func TestMeshSpeedboatCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outRunabout := filepath.Join(dir, "runabout.glb")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "speedboat",
		"-style", "runabout",
		"-width", "2.3",
		"-depth", "7.6",
		"-height", "1.5",
		"-engines", "2",
		"-lit",
		"-seed", "19",
		"-json",
		"-o", outRunabout,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh speedboat runabout exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mspbtResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outRunabout ||
		doc.Style != "runabout" || doc.Engines != 2 || !doc.Lit || !doc.HasEmissive ||
		doc.Submeshes < 10 || doc.Vertices <= 0 || doc.Triangles <= 0 {
		t.Fatalf("unexpected json doc: %+v", doc)
	}

	data, err := os.ReadFile(outRunabout)
	if err != nil {
		t.Fatalf("read output glb: %v", err)
	}
	g, err := gltf.Load(data, nil)
	if err != nil {
		t.Fatalf("gltf.Load failed: %v", err)
	}
	if len(g.Materials) < 10 {
		t.Fatalf("expected >= 10 materials in GLB, got %d", len(g.Materials))
	}

	// Plain text run for patrol speedboat with lights off.
	outPatrol := filepath.Join(dir, "patrol.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "speedboat",
		"-style", "patrol",
		"-engines", "3",
		"-lit=false",
		"-o", outPatrol,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh speedboat patrol exit %d, stderr=%s", code, stderr.String())
	}
	plain := stdout.String()
	if !strings.Contains(plain, outPatrol) || !strings.Contains(plain, "style=patrol") ||
		!strings.Contains(plain, "engines=3") || !strings.Contains(plain, "lit=false") {
		t.Fatalf("unexpected plain stdout: %q", plain)
	}
}

func TestMeshSpeedboatCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "speedboat"},
		{"gen", "mesh", "speedboat", "extra.glb", "-o", outPath},
		{"gen", "mesh", "speedboat", "-style", "unknown", "-o", outPath},
		{"gen", "mesh", "speedboat", "-width", "-1", "-o", outPath},
		{"gen", "mesh", "speedboat", "-width", "0.5", "-o", outPath},
		{"gen", "mesh", "speedboat", "-width", "9.0", "-o", outPath},
		{"gen", "mesh", "speedboat", "-depth", "1.0", "-o", outPath},
		{"gen", "mesh", "speedboat", "-depth", "25.0", "-o", outPath},
		{"gen", "mesh", "speedboat", "-height", "0.2", "-o", outPath},
		{"gen", "mesh", "speedboat", "-height", "8.0", "-o", outPath},
		{"gen", "mesh", "speedboat", "-engines", "-1", "-o", outPath},
		{"gen", "mesh", "speedboat", "-engines", "4", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
