package meshwa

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

func TestMeshWashingMachineAllPresets(t *testing.T) {
	presets := []struct {
		name           string
		wantColor      string
		wantMinSubmesh int
	}{
		{name: "frontload", wantColor: "white", wantMinSubmesh: 6},
		{name: "laundromat", wantColor: "silver", wantMinSubmesh: 6},
		{name: "stacked", wantColor: "white", wantMinSubmesh: 6},
		{name: "topload", wantColor: "white", wantMinSubmesh: 5},
		{name: "vintage", wantColor: "mint", wantMinSubmesh: 5},
		{name: "abandoned", wantColor: "rusted", wantMinSubmesh: 8},
	}

	dir := t.TempDir()
	for _, tc := range presets {
		t.Run(tc.name, func(t *testing.T) {
			outPath := filepath.Join(dir, tc.name+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "mesh", "washingmachine",
				"-preset", tc.name,
				"-json",
				"-out", outPath,
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("preset %s exit %d, stderr=%s stdout=%s", tc.name, code, stderr.String(), stdout.String())
			}

			var doc mwsmResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != outPath {
				t.Fatalf("unexpected header: %+v", doc)
			}
			if doc.Preset != tc.name || doc.Color != tc.wantColor {
				t.Fatalf("got preset=%q color=%q, want preset=%q color=%q", doc.Preset, doc.Color, tc.name, tc.wantColor)
			}
			if doc.Submeshes < tc.wantMinSubmesh || doc.Vertices <= 0 || doc.Triangles <= 0 {
				t.Fatalf("unexpected mesh stats: submeshes=%d verts=%d tris=%d", doc.Submeshes, doc.Vertices, doc.Triangles)
			}
			if !doc.HasEmissive {
				t.Fatalf("expected emissive LED display by default for %s", tc.name)
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-4 {
				t.Fatalf("expected grounded BoundsMin.Y=0, got %v", doc.BoundsMin)
			}
			if doc.BoundsMax[1] <= 0.5 {
				t.Fatalf("expected realistic height > 0.5m, got %v", doc.BoundsMax)
			}

			data, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read glb: %v", err)
			}
			g, err := gltf.Load(data, nil)
			if err != nil {
				t.Fatalf("gltf.Load failed: %v", err)
			}
			if len(g.Materials) != doc.Submeshes {
				t.Fatalf("expected %d glTF materials, got %d", doc.Submeshes, len(g.Materials))
			}

			// Verify mesh validity directly on built scene.
			built, _, err := mwsmBuildScene(mwsmOptions{
				preset: tc.name,
				scale:  1.0,
				lit:    true,
				seed:   1,
			})
			if err != nil {
				t.Fatalf("mwsmBuildScene: %v", err)
			}
			for _, d := range built.Drawables {
				for _, p := range d.Parts {
					nVerts := len(p.Mesh.Positions)
					if len(p.Mesh.Normals) != nVerts || len(p.Mesh.UVs) != nVerts {
						t.Fatalf("part %s attribute count mismatch", p.Material.Name)
					}
					if len(p.Mesh.Indices) == 0 || len(p.Mesh.Indices)%3 != 0 {
						t.Fatalf("part %s invalid index count %d", p.Material.Name, len(p.Mesh.Indices))
					}
					for _, idx := range p.Mesh.Indices {
						if int(idx) >= nVerts {
							t.Fatalf("part %s index %d out of range %d", p.Material.Name, idx, nVerts)
						}
					}
					for i, v := range p.Mesh.Positions {
						if math.IsNaN(float64(v.X)) || math.IsNaN(float64(v.Y)) || math.IsNaN(float64(v.Z)) ||
							math.IsInf(float64(v.X), 0) || math.IsInf(float64(v.Y), 0) || math.IsInf(float64(v.Z), 0) {
							t.Fatalf("part %s non-finite vertex at %d: %v", p.Material.Name, i, v)
						}
					}
				}
			}
		})
	}
}

func TestMeshWashingMachineFlagsAndDeterminism(t *testing.T) {
	dir := t.TempDir()

	// Determinism check: identical inputs produce byte-identical GLB files.
	outA := filepath.Join(dir, "det_a.glb")
	outB := filepath.Join(dir, "det_b.glb")
	argsBase := []string{"gen", "mesh", "washingmachine", "-preset", "frontload", "-open", "-basket", "-color", "black", "-seed", "42", "-scale", "1.25"}
	for _, out := range []string{outA, outB} {
		var stdout, stderr bytes.Buffer
		args := append(append([]string{}, argsBase...), "-out", out)
		if code := Run(args, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("determinism run failed: exit=%d stderr=%s", code, stderr.String())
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
		t.Fatalf("expected byte-identical deterministic GLB output")
	}

	// Verify -open changes bounds, -basket adds submeshes, -lit=false clears emissive, -scale scales bounds.
	_, repClosed, err := mwsmBuildScene(mwsmOptions{preset: "frontload", scale: 1.0, lit: true, seed: 1})
	if err != nil {
		t.Fatalf("closed build: %v", err)
	}
	_, repOpen, err := mwsmBuildScene(mwsmOptions{preset: "frontload", scale: 1.0, open: true, lit: false, basket: true, color: "silver", seed: 1})
	if err != nil {
		t.Fatalf("open build: %v", err)
	}
	if repOpen.HasEmissive {
		t.Fatalf("expected HasEmissive=false when -lit=false")
	}
	if repOpen.Submeshes <= repClosed.Submeshes {
		t.Fatalf("expected -basket to add submeshes: closed=%d open+basket=%d", repClosed.Submeshes, repOpen.Submeshes)
	}
	if repOpen.BoundsMax[2] <= repClosed.BoundsMax[2]+0.1 {
		t.Fatalf("expected -open door to extend forward +Z bounds: closed=%.3f open=%.3f", repClosed.BoundsMax[2], repOpen.BoundsMax[2])
	}
	if repOpen.Color != "silver" {
		t.Fatalf("expected explicit -color silver, got %q", repOpen.Color)
	}

	_, repScaled, err := mwsmBuildScene(mwsmOptions{preset: "stacked", scale: 2.0, lit: true, seed: 1})
	if err != nil {
		t.Fatalf("scaled build: %v", err)
	}
	_, repUnscaled, err := mwsmBuildScene(mwsmOptions{preset: "stacked", scale: 1.0, lit: true, seed: 1})
	if err != nil {
		t.Fatalf("unscaled build: %v", err)
	}
	if math.Abs(repScaled.BoundsMax[1]-repUnscaled.BoundsMax[1]*2.0) > 1e-3 {
		t.Fatalf("expected 2x scale height: got %.4f vs 2*%.4f", repScaled.BoundsMax[1], repUnscaled.BoundsMax[1])
	}

	// Plain text CLI output check.
	outPlain := filepath.Join(dir, "topload_open.glb")
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "washingmachine",
		"-preset", "topload",
		"-open",
		"-basket",
		"-lit=false",
		"-color", "mint",
		"-out", outPlain,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("plain run exit %d, stderr=%s", code, stderr.String())
	}
	outStr := stdout.String()
	if !strings.Contains(outStr, outPlain) ||
		!strings.Contains(outStr, "preset=topload") ||
		!strings.Contains(outStr, "color=mint") ||
		!strings.Contains(outStr, "open=true") ||
		!strings.Contains(outStr, "basket=true") ||
		!strings.Contains(outStr, "lit=false") {
		t.Fatalf("unexpected plain stdout: %q", outStr)
	}
}

func TestMeshWashingMachineCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "washingmachine"},
		{"gen", "mesh", "washingmachine", "extra.glb", "-out", outPath},
		{"gen", "mesh", "washingmachine", "-preset", "dishwasher", "-out", outPath},
		{"gen", "mesh", "washingmachine", "-scale", "0", "-out", outPath},
		{"gen", "mesh", "washingmachine", "-scale", "-1.5", "-out", outPath},
		{"gen", "mesh", "washingmachine", "-color", "purple", "-out", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
