package meshbac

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

func TestMeshBackpackAllPresets(t *testing.T) {
	dir := t.TempDir()
	presets := []struct {
		name           string
		defaultColor   string
		defaultBedroll bool
		minMaterials   int
	}{
		{"tactical", "olive", false, 4},
		{"adventurer", "leather", true, 6},
		{"hiking", "red", true, 6},
		{"school", "navy", false, 4},
		{"scifi", "scifi", false, 5},
		{"courier", "tan", false, 4},
	}

	for _, tc := range presets {
		t.Run(tc.name, func(t *testing.T) {
			outPath := filepath.Join(dir, tc.name+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "mesh", "backpack",
				"-preset", tc.name,
				"-json",
				"-out", outPath,
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("meshbackpack %s exit %d: stderr=%s stdout=%s", tc.name, code, stderr.String(), stdout.String())
			}

			var doc mbkpResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != outPath {
				t.Fatalf("unexpected result envelope: %+v", doc)
			}
			if doc.Preset != tc.name || doc.Color != tc.defaultColor || doc.Bedroll != tc.defaultBedroll {
				t.Fatalf("preset=%s color=%s bedroll=%v, want %s/%s/%v",
					doc.Preset, doc.Color, doc.Bedroll, tc.name, tc.defaultColor, tc.defaultBedroll)
			}
			if doc.Vertices <= 0 || doc.Triangles <= 0 || doc.Submeshes < tc.minMaterials {
				t.Fatalf("unexpected mesh stats: verts=%d tris=%d submeshes=%d (min=%d)",
					doc.Vertices, doc.Triangles, doc.Submeshes, tc.minMaterials)
			}
			// Grounded cleanly on y=0.
			if math.Abs(doc.BoundsMin[1]) > 1e-5 {
				t.Fatalf("expected grounded minY=0, got %v", doc.BoundsMin[1])
			}
			if doc.BoundsMax[1] <= 0.3 {
				t.Fatalf("expected positive backpack height > 0.3m, got %v", doc.BoundsMax[1])
			}

			raw, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read glb: %v", err)
			}
			g, err := gltf.Load(raw, nil)
			if err != nil {
				t.Fatalf("gltf.Load failed: %v", err)
			}
			if len(g.Materials) != doc.Submeshes {
				t.Fatalf("glb material count=%d, report submeshes=%d", len(g.Materials), doc.Submeshes)
			}
		})
	}
}

func TestMeshBackpackMeshValidity(t *testing.T) {
	bedrollOn := true
	for _, preset := range []string{"tactical", "adventurer", "hiking", "school", "scifi", "courier"} {
		built, rep, err := mbkpBuildScene(mbkpOptions{
			Preset:  preset,
			Scale:   1.0,
			Bedroll: &bedrollOn,
			Pouches: 4,
			Seed:    42,
		})
		if err != nil {
			t.Fatalf("mbkpBuildScene(%s): %v", preset, err)
		}
		if len(built.Drawables) != 1 || len(built.Drawables[0].Parts) == 0 {
			t.Fatalf("%s: expected 1 drawable with parts", preset)
		}
		for _, p := range built.Drawables[0].Parts {
			nVerts := len(p.Mesh.Positions)
			if nVerts == 0 || len(p.Mesh.Normals) != nVerts || len(p.Mesh.UVs) != nVerts {
				t.Fatalf("%s/%s: mismatched attribute lengths", preset, p.Material.Name)
			}
			if len(p.Mesh.Indices) == 0 || len(p.Mesh.Indices)%3 != 0 {
				t.Fatalf("%s/%s: invalid index count %d", preset, p.Material.Name, len(p.Mesh.Indices))
			}
			for i, v := range p.Mesh.Positions {
				if math.IsNaN(float64(v.X)) || math.IsInf(float64(v.X), 0) ||
					math.IsNaN(float64(v.Y)) || math.IsInf(float64(v.Y), 0) ||
					math.IsNaN(float64(v.Z)) || math.IsInf(float64(v.Z), 0) {
					t.Fatalf("%s/%s: non-finite position at %d: %+v", preset, p.Material.Name, i, v)
				}
			}
			for i, n := range p.Mesh.Normals {
				l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
				if math.IsNaN(l) || math.Abs(l-1.0) > 1e-3 {
					t.Fatalf("%s/%s: non-unit normal at %d: len=%v", preset, p.Material.Name, i, l)
				}
			}
			for i, idx := range p.Mesh.Indices {
				if int(idx) >= nVerts {
					t.Fatalf("%s/%s: index %d out of range at %d (verts=%d)", preset, p.Material.Name, idx, i, nVerts)
				}
			}
		}
		if math.Abs(rep.BoundsMin[1]) > 1e-5 {
			t.Fatalf("%s: not grounded on y=0, minY=%v", preset, rep.BoundsMin[1])
		}
	}
}

func TestMeshBackpackFlagsAndDeterminism(t *testing.T) {
	dir := t.TempDir()

	// Determinism: identical flags and seed produce byte-for-byte identical GLB.
	outA := filepath.Join(dir, "det_a.glb")
	outB := filepath.Join(dir, "det_b.glb")
	for _, out := range []string{outA, outB} {
		var stdout, stderr bytes.Buffer
		if code := Run([]string{
			"gen", "mesh", "backpack",
			"-preset", "tactical",
			"-color", "tan",
			"-bedroll=true",
			"-pouches", "3",
			"-scale", "1.25",
			"-seed", "99",
			"-out", out,
		}, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("run failed: exit=%d stderr=%s", code, stderr.String())
		}
		if !strings.Contains(stdout.String(), "preset=tactical") ||
			!strings.Contains(stdout.String(), "color=tan") ||
			!strings.Contains(stdout.String(), "bedroll=true") ||
			!strings.Contains(stdout.String(), "pouches=3") {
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
		t.Fatalf("expected byte-for-byte identical GLB for same seed")
	}

	// Different seed alters geometry.
	outC := filepath.Join(dir, "det_c.glb")
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "backpack",
		"-preset", "tactical",
		"-color", "tan",
		"-bedroll=true",
		"-pouches", "3",
		"-scale", "1.25",
		"-seed", "100",
		"-out", outC,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("seed 100 failed: %d stderr=%s", code, stderr.String())
	}
	bytesC, err := os.ReadFile(outC)
	if err != nil {
		t.Fatalf("read C: %v", err)
	}
	if bytes.Equal(bytesA, bytesC) {
		t.Fatalf("expected different GLB bytes for different seed")
	}

	// Pouches 1 vs 4 increases triangle count; bedroll=false disables default bedroll on adventurer.
	bedrollFalse := false
	_, rep1, err := mbkpBuildScene(mbkpOptions{Preset: "adventurer", Pouches: 1, Bedroll: &bedrollFalse, Scale: 1.0, Seed: 1})
	if err != nil {
		t.Fatalf("build rep1: %v", err)
	}
	if rep1.Bedroll {
		t.Fatalf("expected bedroll=false when explicitly disabled")
	}
	_, rep4, err := mbkpBuildScene(mbkpOptions{Preset: "adventurer", Pouches: 4, Bedroll: &bedrollFalse, Scale: 1.0, Seed: 1})
	if err != nil {
		t.Fatalf("build rep4: %v", err)
	}
	if rep4.Triangles <= rep1.Triangles {
		t.Fatalf("expected 4 pouches (%d tris) > 1 pouch (%d tris)", rep4.Triangles, rep1.Triangles)
	}

	// Scale proportionality: scale=2.0 doubles height vs scale=1.0.
	_, repS1, err := mbkpBuildScene(mbkpOptions{Preset: "scifi", Scale: 1.0, Pouches: 2, Seed: 7})
	if err != nil {
		t.Fatalf("build scale 1: %v", err)
	}
	_, repS2, err := mbkpBuildScene(mbkpOptions{Preset: "scifi", Scale: 2.0, Pouches: 2, Seed: 7})
	if err != nil {
		t.Fatalf("build scale 2: %v", err)
	}
	if math.Abs(repS2.BoundsMax[1]-repS1.BoundsMax[1]*2.0) > 1e-4 {
		t.Fatalf("expected scale 2.0 height (%v) == 2x scale 1.0 height (%v)", repS2.BoundsMax[1], repS1.BoundsMax[1])
	}

	// All color palettes accepted.
	for _, col := range []string{"olive", "tan", "leather", "navy", "red", "scifi"} {
		_, rep, err := mbkpBuildScene(mbkpOptions{Preset: "courier", Color: col, Pouches: 2, Scale: 1.0, Seed: 1})
		if err != nil {
			t.Fatalf("color %s failed: %v", col, err)
		}
		if rep.Color != col {
			t.Fatalf("got color %q, want %q", rep.Color, col)
		}
	}
}

func TestMeshBackpackCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "err.glb")

	cases := []struct {
		name string
		args []string
	}{
		{"missing -out", []string{"gen", "mesh", "backpack"}},
		{"extra positional arg", []string{"gen", "mesh", "backpack", "-out", out, "extra"}},
		{"bad preset", []string{"gen", "mesh", "backpack", "-preset", "medieval", "-out", out}},
		{"bad color", []string{"gen", "mesh", "backpack", "-color", "neonpink", "-out", out}},
		{"scale zero", []string{"gen", "mesh", "backpack", "-scale", "0", "-out", out}},
		{"scale negative", []string{"gen", "mesh", "backpack", "-scale", "-1", "-out", out}},
		{"scale too large", []string{"gen", "mesh", "backpack", "-scale", "25", "-out", out}},
		{"pouches too low", []string{"gen", "mesh", "backpack", "-pouches", "0", "-out", out}},
		{"pouches too high", []string{"gen", "mesh", "backpack", "-pouches", "5", "-out", out}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			if code := Run(tc.args, nil, &stdout, &stderr); code != ExitUsage {
				t.Fatalf("%s: got exit %d, want ExitUsage (%d); stderr=%s", tc.name, code, ExitUsage, stderr.String())
			}
		})
	}
}
