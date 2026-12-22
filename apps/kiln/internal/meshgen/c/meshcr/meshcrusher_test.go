package meshcr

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

func TestMeshCrusherAllPresetsJSON(t *testing.T) {
	presets := []string{"jaw", "shredder", "trommel", "stamp", "mobile", "scifi"}
	dir := t.TempDir()

	for _, preset := range presets {
		t.Run(preset, func(t *testing.T) {
			outPath := filepath.Join(dir, preset+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "mesh", "crusher",
				"-out", outPath,
				"-preset", preset,
				"-scale", "1.0",
				"-ore=true",
				"-catwalk=true",
				"-seed", "42",
				"-json",
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("meshcrusher %s exit %d, stderr=%s stdout=%s", preset, code, stderr.String(), stdout.String())
			}

			var doc mcrsCrusherResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\nraw: %s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Preset != preset || doc.Output != outPath {
				t.Fatalf("unexpected header: %+v", doc)
			}
			if doc.Vertices <= 0 || doc.Triangles <= 0 || doc.Materials < 4 {
				t.Fatalf("unexpected counts for %s: verts=%d tris=%d mats=%d", preset, doc.Vertices, doc.Triangles, doc.Materials)
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-4 {
				t.Fatalf("preset %s not grounded on y=0: boundsMin=%v", preset, doc.BoundsMin)
			}
			if doc.BoundsMax[1] <= 1.0 {
				t.Fatalf("preset %s height too small: boundsMax=%v", preset, doc.BoundsMax)
			}

			data, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read glb: %v", err)
			}
			g, err := gltf.Load(data, nil)
			if err != nil {
				t.Fatalf("gltf.Load(%s): %v", preset, err)
			}
			if len(g.Materials) != doc.Materials {
				t.Fatalf("preset %s decoded materials = %d, want %d", preset, len(g.Materials), doc.Materials)
			}
		})
	}
}

func TestMeshCrusherMeshValidity(t *testing.T) {
	presets := []string{"jaw", "shredder", "trommel", "stamp", "mobile", "scifi"}
	for _, preset := range presets {
		t.Run(preset, func(t *testing.T) {
			built, rep, err := mcrsBuild(mcrsOptions{
				Preset:  preset,
				Scale:   1.0,
				Ore:     true,
				Catwalk: true,
				Seed:    7,
			})
			if err != nil {
				t.Fatalf("mcrsBuild(%s): %v", preset, err)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 || len(built.Drawables) != 1 {
				t.Fatalf("unexpected build result: rep=%+v drawables=%d", rep, len(built.Drawables))
			}
			for pi, part := range built.Drawables[0].Parts {
				m := part.Mesh
				if len(m.Positions) == 0 || len(m.Indices) == 0 || len(m.Indices)%3 != 0 {
					t.Fatalf("preset %s part %d invalid counts: verts=%d indices=%d", preset, pi, len(m.Positions), len(m.Indices))
				}
				if len(m.Normals) != len(m.Positions) || len(m.UVs) != len(m.Positions) {
					t.Fatalf("preset %s part %d mismatched attribute lengths", preset, pi)
				}
				for vi, p := range m.Positions {
					if math.IsNaN(float64(p.X)) || math.IsNaN(float64(p.Y)) || math.IsNaN(float64(p.Z)) ||
						math.IsInf(float64(p.X), 0) || math.IsInf(float64(p.Y), 0) || math.IsInf(float64(p.Z), 0) {
						t.Fatalf("preset %s part %d vertex %d non-finite: %v", preset, pi, vi, p)
					}
					n := m.Normals[vi]
					nl := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
					if math.IsNaN(nl) || math.Abs(nl-1.0) > 1e-3 {
						t.Fatalf("preset %s part %d normal %d not unit length: len=%v n=%v", preset, pi, vi, nl, n)
					}
				}
				vCount := uint32(len(m.Positions))
				for ii, idx := range m.Indices {
					if idx >= vCount {
						t.Fatalf("preset %s part %d index[%d]=%d out of bounds (%d)", preset, pi, ii, idx, vCount)
					}
				}
			}
		})
	}
}

func TestMeshCrusherFlagsAndColors(t *testing.T) {
	colors := []string{"yellow", "blue", "rusted", "industrial", "scifi"}
	dir := t.TempDir()

	for _, c := range colors {
		outPath := filepath.Join(dir, "jaw_"+c+".glb")
		var stdout, stderr bytes.Buffer
		if code := Run([]string{
			"gen", "mesh", "crusher",
			"-out", outPath,
			"-preset", "jaw",
			"-color", c,
		}, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("color %s failed: exit=%d stderr=%s", c, code, stderr.String())
		}
		if !strings.Contains(stdout.String(), "color="+c) || !strings.Contains(stdout.String(), outPath) {
			t.Fatalf("unexpected text output for color %s: %q", c, stdout.String())
		}
	}

	// Verify -ore and -catwalk toggles change geometry counts.
	_, fullRep, err := mcrsBuild(mcrsOptions{Preset: "jaw", Scale: 1.0, Ore: true, Catwalk: true, Seed: 1})
	if err != nil {
		t.Fatalf("full build: %v", err)
	}
	_, noOreRep, err := mcrsBuild(mcrsOptions{Preset: "jaw", Scale: 1.0, Ore: false, Catwalk: true, Seed: 1})
	if err != nil {
		t.Fatalf("no-ore build: %v", err)
	}
	_, noCatwalkRep, err := mcrsBuild(mcrsOptions{Preset: "jaw", Scale: 1.0, Ore: true, Catwalk: false, Seed: 1})
	if err != nil {
		t.Fatalf("no-catwalk build: %v", err)
	}
	if noOreRep.Triangles >= fullRep.Triangles {
		t.Fatalf("expected -ore=false (%d tris) < full (%d tris)", noOreRep.Triangles, fullRep.Triangles)
	}
	if noCatwalkRep.Triangles >= fullRep.Triangles {
		t.Fatalf("expected -catwalk=false (%d tris) < full (%d tris)", noCatwalkRep.Triangles, fullRep.Triangles)
	}

	// Verify -scale scales bounds proportionally while staying grounded at y=0.
	_, scaledRep, err := mcrsBuild(mcrsOptions{Preset: "mobile", Scale: 2.5, Ore: true, Catwalk: true, Seed: 3})
	if err != nil {
		t.Fatalf("scaled build: %v", err)
	}
	_, unitRep, err := mcrsBuild(mcrsOptions{Preset: "mobile", Scale: 1.0, Ore: true, Catwalk: true, Seed: 3})
	if err != nil {
		t.Fatalf("unit build: %v", err)
	}
	if math.Abs(scaledRep.BoundsMin[1]) > 1e-4 {
		t.Fatalf("scaled model not grounded: minY=%v", scaledRep.BoundsMin[1])
	}
	if math.Abs(scaledRep.BoundsMax[1]-unitRep.BoundsMax[1]*2.5) > 1e-3 {
		t.Fatalf("scaled maxY=%v, want %v", scaledRep.BoundsMax[1], unitRep.BoundsMax[1]*2.5)
	}
}

func TestMeshCrusherDeterminism(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")
	outC := filepath.Join(dir, "c.glb")

	run := func(out string, seed string) []byte {
		var stdout, stderr bytes.Buffer
		code := Run([]string{
			"gen", "mesh", "crusher",
			"-out", out,
			"-preset", "shredder",
			"-color", "industrial",
			"-seed", seed,
		}, nil, &stdout, &stderr)
		if code != ExitOK {
			t.Fatalf("run %s exit=%d stderr=%s", out, code, stderr.String())
		}
		b, err := os.ReadFile(out)
		if err != nil {
			t.Fatalf("read %s: %v", out, err)
		}
		return b
	}

	a := run(outA, "123")
	b := run(outB, "123")
	c := run(outC, "456")

	if !bytes.Equal(a, b) {
		t.Fatalf("identical seed produced different GLB bytes (%d vs %d)", len(a), len(b))
	}
	if bytes.Equal(a, c) {
		t.Fatalf("different seeds produced identical GLB bytes")
	}
}

func TestMeshCrusherCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "err.glb")

	cases := [][]string{
		{"gen", "mesh", "crusher"},
		{"gen", "mesh", "crusher", "-out", outPath, "extra"},
		{"gen", "mesh", "crusher", "-out", outPath, "-preset", "unknown"},
		{"gen", "mesh", "crusher", "-out", outPath, "-scale", "0"},
		{"gen", "mesh", "crusher", "-out", outPath, "-scale", "-1.5"},
		{"gen", "mesh", "crusher", "-out", outPath, "-color", "magenta"},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
