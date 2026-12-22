package meshdi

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

func TestMeshDistilleryAllPresetsAndMeshValidity(t *testing.T) {
	presets := []struct {
		name          string
		defaultFinish string
	}{
		{"copper", "copper"},
		{"moonshine", "aged"},
		{"brewery", "steel"},
		{"alchemist", "alchemy"},
		{"column", "copper"},
		{"cellar", "copper"},
	}

	dir := t.TempDir()
	for _, tc := range presets {
		t.Run(tc.name, func(t *testing.T) {
			outPath := filepath.Join(dir, tc.name+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "mesh", "distillery",
				"-out", outPath,
				"-preset", tc.name,
				"-barrels", "2",
				"-glow=true",
				"-seed", "42",
				"-json",
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("Run exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
			}

			var doc mdstResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\nraw: %s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != outPath {
				t.Fatalf("unexpected header: %+v", doc)
			}
			if doc.Preset != tc.name || doc.Finish != tc.defaultFinish {
				t.Fatalf("preset=%q finish=%q, want %q / %q", doc.Preset, doc.Finish, tc.name, tc.defaultFinish)
			}
			if doc.Barrels != 2 || !doc.Glow || doc.Seed != 42 {
				t.Fatalf("unexpected option echo: %+v", doc)
			}
			if doc.Materials < 4 || doc.Vertices <= 0 || doc.Triangles <= 0 {
				t.Fatalf("unexpected mesh counts: %+v", doc)
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-4 {
				t.Fatalf("BoundsMin.Y = %v, want grounded at 0", doc.BoundsMin[1])
			}
			if doc.BoundsMax[1] <= 0.8 {
				t.Fatalf("BoundsMax.Y = %v, want > 0.8", doc.BoundsMax[1])
			}

			// Verify exported GLB parses cleanly and all geometry is valid.
			glbBytes, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read glb: %v", err)
			}
			parsed, err := gltf.Load(glbBytes, nil)
			if err != nil {
				t.Fatalf("gltf.Load: %v", err)
			}
			if len(parsed.Materials) != doc.Materials {
				t.Fatalf("parsed materials = %d, want %d", len(parsed.Materials), doc.Materials)
			}

			// Verify unit normals, finite vertices, and valid indices in built model.
			built, _, err := mdstBuild(mdstOptions{
				Preset:  tc.name,
				Scale:   1.0,
				Barrels: 2,
				Glow:    true,
				Seed:    42,
			})
			if err != nil {
				t.Fatalf("mdstBuild: %v", err)
			}
			for _, d := range built.Drawables {
				for _, p := range d.Parts {
					nVerts := len(p.Mesh.Positions)
					if len(p.Mesh.Normals) != nVerts || len(p.Mesh.UVs) != nVerts {
						t.Fatalf("mismatched attribute lengths: pos=%d norm=%d uv=%d", nVerts, len(p.Mesh.Normals), len(p.Mesh.UVs))
					}
					if len(p.Mesh.Indices)%3 != 0 {
						t.Fatalf("indices not multiple of 3: %d", len(p.Mesh.Indices))
					}
					for _, idx := range p.Mesh.Indices {
						if int(idx) >= nVerts {
							t.Fatalf("index %d out of bounds (%d)", idx, nVerts)
						}
					}
					for i, v := range p.Mesh.Positions {
						if math.IsNaN(float64(v.X)) || math.IsNaN(float64(v.Y)) || math.IsNaN(float64(v.Z)) ||
							math.IsInf(float64(v.X), 0) || math.IsInf(float64(v.Y), 0) || math.IsInf(float64(v.Z), 0) {
							t.Fatalf("non-finite position at %d: %+v", i, v)
						}
						n := p.Mesh.Normals[i]
						nLen := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
						if math.Abs(nLen-1.0) > 1e-3 {
							t.Fatalf("non-unit normal at %d: len=%v", i, nLen)
						}
					}
				}
			}
		})
	}
}

func TestMeshDistilleryFlagsDeterminismAndScale(t *testing.T) {
	dir := t.TempDir()

	// Determinism: identical flags produce byte-identical GLBs.
	out1 := filepath.Join(dir, "det1.glb")
	out2 := filepath.Join(dir, "det2.glb")
	for _, out := range []string{out1, out2} {
		var stdout, stderr bytes.Buffer
		if code := Run([]string{
			"gen", "mesh", "distillery",
			"-out", out,
			"-preset", "alchemist",
			"-finish", "brass",
			"-scale", "1.25",
			"-barrels", "3",
			"-glow=true",
			"-seed", "99",
		}, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("Run exit %d, stderr=%s", code, stderr.String())
		}
		if !strings.Contains(stdout.String(), "preset=alchemist") || !strings.Contains(stdout.String(), "finish=brass") {
			t.Fatalf("unexpected plain output: %q", stdout.String())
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
		t.Fatalf("deterministic GLB bytes differ (%d vs %d)", len(b1), len(b2))
	}

	// Barrels and glow toggles visibly affect geometry and material counts.
	_, repNoGlow, err := mdstBuild(mdstOptions{
		Preset:  "copper",
		Scale:   1.0,
		Barrels: 0,
		Glow:    false,
		Finish:  "aged",
		Seed:    7,
	})
	if err != nil {
		t.Fatalf("mdstBuild no-glow: %v", err)
	}
	_, repFull, err := mdstBuild(mdstOptions{
		Preset:  "copper",
		Scale:   2.0,
		Barrels: 4,
		Glow:    true,
		Finish:  "copper",
		Seed:    7,
	})
	if err != nil {
		t.Fatalf("mdstBuild full: %v", err)
	}
	if repFull.Vertices <= repNoGlow.Vertices {
		t.Fatalf("expected 4 barrels + glow to have more vertices than 0 barrels no glow (%d <= %d)", repFull.Vertices, repNoGlow.Vertices)
	}
	if repFull.Materials <= repNoGlow.Materials {
		t.Fatalf("expected glow + barrels to add material slots (%d <= %d)", repFull.Materials, repNoGlow.Materials)
	}
	if math.Abs(repFull.BoundsMax[1]-repNoGlow.BoundsMax[1]*2.0) > 0.05 {
		t.Fatalf("scale=2.0 height mismatch: %v vs 2*%v", repFull.BoundsMax[1], repNoGlow.BoundsMax[1])
	}
}

func TestMeshDistilleryCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "err.glb")

	cases := []struct {
		name string
		args []string
	}{
		{"missing_out", []string{"gen", "mesh", "distillery"}},
		{"extra_arg", []string{"gen", "mesh", "distillery", "-out", outPath, "extra"}},
		{"bad_preset", []string{"gen", "mesh", "distillery", "-out", outPath, "-preset", "unknown"}},
		{"bad_scale_zero", []string{"gen", "mesh", "distillery", "-out", outPath, "-scale", "0"}},
		{"bad_scale_neg", []string{"gen", "mesh", "distillery", "-out", outPath, "-scale", "-1.5"}},
		{"bad_barrels_low", []string{"gen", "mesh", "distillery", "-out", outPath, "-barrels", "-1"}},
		{"bad_barrels_high", []string{"gen", "mesh", "distillery", "-out", outPath, "-barrels", "5"}},
		{"bad_finish", []string{"gen", "mesh", "distillery", "-out", outPath, "-finish", "plastic"}},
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
