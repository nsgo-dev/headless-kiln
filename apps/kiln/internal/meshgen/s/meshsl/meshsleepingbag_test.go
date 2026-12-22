package meshsl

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

func TestMeshSleepingBagPresetsAndValidity(t *testing.T) {
	presets := []struct {
		name         string
		defaultColor string
		minMaterials int
	}{
		{"mummy", "orange", 5},
		{"rectangular", "plaid", 6},
		{"rolled", "olive", 5},
		{"cot", "olive", 6},
		{"frontier", "tan", 6},
		{"shelter", "red", 7},
	}

	dir := t.TempDir()
	for _, tc := range presets {
		t.Run(tc.name, func(t *testing.T) {
			outPath := filepath.Join(dir, tc.name+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "mesh", "sleepingbag",
				"-preset", tc.name,
				"-seed", "42",
				"-json",
				"-out", outPath,
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("preset %s exit %d, stderr=%s stdout=%s", tc.name, code, stderr.String(), stdout.String())
			}

			var doc mslbResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != outPath ||
				doc.Preset != tc.name || doc.Color != tc.defaultColor ||
				doc.Vertices <= 0 || doc.Triangles <= 0 || doc.Submeshes < tc.minMaterials {
				t.Fatalf("unexpected doc for %s: %+v", tc.name, doc)
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-4 {
				t.Fatalf("preset %s not grounded on y=0: boundsMin=%v", tc.name, doc.BoundsMin)
			}
			if doc.BoundsMax[1] <= doc.BoundsMin[1] {
				t.Fatalf("preset %s degenerate height: min=%v max=%v", tc.name, doc.BoundsMin, doc.BoundsMax)
			}

			data, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read glb: %v", err)
			}
			g, err := gltf.Load(data, nil)
			if err != nil {
				t.Fatalf("gltf.Load(%s) failed: %v", tc.name, err)
			}
			if len(g.Materials) != doc.Submeshes {
				t.Fatalf("preset %s: gltf materials=%d, want %d", tc.name, len(g.Materials), doc.Submeshes)
			}

			// Validate built mesh buffers directly.
			built, _, err := mslbBuild(mslbOptions{
				Preset: tc.name,
				Scale:  1.0,
				Pad:    true,
				Pillow: true,
				Open:   true,
				Seed:   42,
			})
			if err != nil {
				t.Fatalf("mslbBuild(%s): %v", tc.name, err)
			}
			for _, d := range built.Drawables {
				for _, p := range d.Parts {
					nVerts := len(p.Mesh.Positions)
					if nVerts == 0 || len(p.Mesh.Normals) != nVerts || len(p.Mesh.UVs) != nVerts {
						t.Fatalf("preset %s part %s: mismatched attribute counts", tc.name, p.Material.Name)
					}
					if len(p.Mesh.Indices) == 0 || len(p.Mesh.Indices)%3 != 0 {
						t.Fatalf("preset %s part %s: invalid index count %d", tc.name, p.Material.Name, len(p.Mesh.Indices))
					}
					for i, pos := range p.Mesh.Positions {
						if math.IsNaN(float64(pos.X)) || math.IsNaN(float64(pos.Y)) || math.IsNaN(float64(pos.Z)) ||
							math.IsInf(float64(pos.X), 0) || math.IsInf(float64(pos.Y), 0) || math.IsInf(float64(pos.Z), 0) {
							t.Fatalf("preset %s part %s vert %d non-finite pos %v", tc.name, p.Material.Name, i, pos)
						}
					}
					for i, nrm := range p.Mesh.Normals {
						l := math.Sqrt(float64(nrm.X*nrm.X + nrm.Y*nrm.Y + nrm.Z*nrm.Z))
						if math.IsNaN(l) || math.Abs(l-1.0) > 1e-3 {
							t.Fatalf("preset %s part %s vert %d non-unit normal %v (len=%v)", tc.name, p.Material.Name, i, nrm, l)
						}
					}
					for i, idx := range p.Mesh.Indices {
						if int(idx) >= nVerts {
							t.Fatalf("preset %s part %s index %d out of range (%d >= %d)", tc.name, p.Material.Name, i, idx, nVerts)
						}
					}
				}
			}
		})
	}
}

func TestMeshSleepingBagFlagsAndColors(t *testing.T) {
	dir := t.TempDir()

	// All color overrides must succeed.
	colors := []string{"orange", "olive", "blue", "red", "tan", "plaid"}
	for _, col := range colors {
		outPath := filepath.Join(dir, "mummy-"+col+".glb")
		var stdout, stderr bytes.Buffer
		if code := Run([]string{
			"gen", "mesh", "sleepingbag",
			"-preset", "mummy",
			"-color", col,
			"-out", outPath,
		}, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("color %s exit %d, stderr=%s", col, code, stderr.String())
		}
		if !strings.Contains(stdout.String(), "color="+col) {
			t.Fatalf("expected color=%s in stdout, got %q", col, stdout.String())
		}
	}

	// Toggle -pad=false, -pillow=false, -open=false and verify submesh count drops and scale applies.
	_, repFull, err := mslbBuild(mslbOptions{
		Preset: "mummy",
		Scale:  1.0,
		Pad:    true,
		Pillow: true,
		Open:   true,
		Seed:   7,
	})
	if err != nil {
		t.Fatalf("mslbBuild full: %v", err)
	}
	_, repMinimal, err := mslbBuild(mslbOptions{
		Preset: "mummy",
		Scale:  2.0,
		Pad:    false,
		Pillow: false,
		Open:   false,
		Seed:   7,
	})
	if err != nil {
		t.Fatalf("mslbBuild minimal: %v", err)
	}
	if repMinimal.Submeshes >= repFull.Submeshes {
		t.Fatalf("expected fewer submeshes with pad/pillow/open disabled: minimal=%d full=%d", repMinimal.Submeshes, repFull.Submeshes)
	}
	fullLen := repFull.BoundsMax[2] - repFull.BoundsMin[2]
	minLen := repMinimal.BoundsMax[2] - repMinimal.BoundsMin[2]
	if math.Abs(minLen-fullLen*2.0) > 0.05 {
		t.Fatalf("expected -scale 2.0 to roughly double length: full=%.3f minimal=%.3f", fullLen, minLen)
	}
	if math.Abs(repMinimal.BoundsMin[1]) > 1e-4 {
		t.Fatalf("scaled minimal bag not grounded: boundsMin=%v", repMinimal.BoundsMin)
	}
}

func TestMeshSleepingBagDeterminism(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")

	opts := mslbOptions{
		Preset: "shelter",
		Scale:  1.15,
		Pad:    true,
		Pillow: true,
		Open:   true,
		Color:  "blue",
		Seed:   1337,
	}
	if _, err := mslbWriteGLB(outA, opts); err != nil {
		t.Fatalf("write A: %v", err)
	}
	if _, err := mslbWriteGLB(outB, opts); err != nil {
		t.Fatalf("write B: %v", err)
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
		t.Fatalf("expected deterministic GLB output, got %d vs %d bytes differing", len(bytesA), len(bytesB))
	}
}

func TestMeshSleepingBagUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "sleepingbag"},
		{"gen", "mesh", "sleepingbag", "extra.glb", "-out", outPath},
		{"gen", "mesh", "sleepingbag", "-preset", "hammock", "-out", outPath},
		{"gen", "mesh", "sleepingbag", "-scale", "0", "-out", outPath},
		{"gen", "mesh", "sleepingbag", "-scale", "-1.5", "-out", outPath},
		{"gen", "mesh", "sleepingbag", "-color", "neon", "-out", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
