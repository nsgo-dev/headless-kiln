package meshai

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

func TestMeshAirHockeyAllPresets(t *testing.T) {
	dir := t.TempDir()
	presets := []struct {
		name         string
		wantArch     bool
		wantStrikers int
		wantPucks    int
		wantTheme    string
		wantAcrylic  bool
	}{
		{"arcade", true, 2, 1, "classic", false},
		{"neon", true, 2, 1, "neon", true},
		{"home", false, 2, 1, "classic", false},
		{"fourplayer", true, 4, 2, "ice", false},
		{"retro", true, 2, 1, "retro", false},
		{"mini", false, 2, 1, "classic", false},
	}

	for _, tc := range presets {
		t.Run(tc.name, func(t *testing.T) {
			out := filepath.Join(dir, tc.name+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "mesh", "airhockey",
				"-preset", tc.name,
				"-seed", "42",
				"-json",
				"-out", out,
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("preset %s exit %d, stderr=%s stdout=%s", tc.name, code, stderr.String(), stdout.String())
			}

			var doc mahkResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != out {
				t.Fatalf("unexpected envelope: %+v", doc)
			}
			if doc.Preset != tc.name || doc.Arch != tc.wantArch || doc.Strikers != tc.wantStrikers ||
				doc.Pucks != tc.wantPucks || doc.Theme != tc.wantTheme {
				t.Fatalf("preset %s mismatch: got arch=%t strikers=%d pucks=%d theme=%q",
					tc.name, doc.Arch, doc.Strikers, doc.Pucks, doc.Theme)
			}
			if doc.Vertices <= 0 || doc.Triangles <= 0 || doc.Submeshes < 6 {
				t.Fatalf("unexpected mesh stats: verts=%d tris=%d submeshes=%d", doc.Vertices, doc.Triangles, doc.Submeshes)
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-4 {
				t.Fatalf("preset %s not grounded on y=0: minY=%v", tc.name, doc.BoundsMin[1])
			}
			if doc.BoundsMax[1] <= doc.BoundsMin[1] {
				t.Fatalf("preset %s invalid height bounds: min=%v max=%v", tc.name, doc.BoundsMin, doc.BoundsMax)
			}

			data, err := os.ReadFile(out)
			if err != nil {
				t.Fatalf("read output glb: %v", err)
			}
			g, err := gltf.Load(data, nil)
			if err != nil {
				t.Fatalf("gltf.Load failed: %v", err)
			}
			if len(g.Materials) != doc.Submeshes {
				t.Fatalf("expected %d materials in GLB, got %d", doc.Submeshes, len(g.Materials))
			}

			hasAcrylic := false
			for _, mat := range g.Materials {
				if mat.Name == "airhockey_acrylic" {
					hasAcrylic = true
				}
			}
			if hasAcrylic != tc.wantAcrylic {
				t.Fatalf("preset %s acrylic material=%t, want %t", tc.name, hasAcrylic, tc.wantAcrylic)
			}
		})
	}
}

func TestMeshAirHockeyFlagsAndMeshValidity(t *testing.T) {
	dir := t.TempDir()

	// Compare arch=true vs arch=false height and triangle count.
	outWithArch := filepath.Join(dir, "with_arch.glb")
	outNoArch := filepath.Join(dir, "no_arch.glb")

	runJSON := func(args ...string) mahkResult {
		t.Helper()
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("Run(%v) exit %d, stderr=%s stdout=%s", args, code, stderr.String(), stdout.String())
		}
		var doc mahkResult
		if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
			t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
		}
		return doc
	}

	docArch := runJSON("gen", "mesh", "airhockey", "-preset", "arcade", "-arch=true", "-strikers", "4", "-pucks", "3", "-theme", "ice", "-scale", "1.5", "-seed", "7", "-json", "-out", outWithArch)
	docNoArch := runJSON("gen", "mesh", "airhockey", "-preset", "arcade", "-arch=false", "-strikers", "2", "-pucks", "1", "-theme", "classic", "-scale", "1.0", "-seed", "7", "-json", "-out", outNoArch)

	if !docArch.Arch || docArch.Strikers != 4 || docArch.Pucks != 3 || docArch.Theme != "ice" || math.Abs(docArch.Scale-1.5) > 1e-6 {
		t.Fatalf("unexpected docArch: %+v", docArch)
	}
	if docNoArch.Arch {
		t.Fatalf("expected arch=false in docNoArch")
	}
	if docArch.BoundsMax[1] <= docNoArch.BoundsMax[1]*1.8 {
		t.Fatalf("expected scaled arch table to be much taller: archMaxY=%v noArchMaxY=%v", docArch.BoundsMax[1], docNoArch.BoundsMax[1])
	}
	if math.Abs(docArch.BoundsMin[1]) > 1e-4 || math.Abs(docNoArch.BoundsMin[1]) > 1e-4 {
		t.Fatalf("scaled tables must stay grounded at y=0: archMinY=%v noArchMinY=%v", docArch.BoundsMin[1], docNoArch.BoundsMin[1])
	}

	// Verify internal mesh geometry validity (finite positions, unit normals, valid triangle indices).
	built, _, err := mahkBuildModel(mahkOptions{
		Preset:   "neon",
		Scale:    1.0,
		Arch:     true,
		Strikers: 4,
		Pucks:    4,
		Theme:    "neon",
		Seed:     99,
	})
	if err != nil {
		t.Fatalf("mahkBuildModel failed: %v", err)
	}
	if len(built.Drawables) != 1 || len(built.Drawables[0].Parts) < 8 {
		t.Fatalf("unexpected drawables/parts count")
	}
	for _, part := range built.Drawables[0].Parts {
		m := part.Mesh
		if len(m.Positions) == 0 || len(m.Positions) != len(m.Normals) || len(m.Positions) != len(m.UVs) {
			t.Fatalf("part %s attribute length mismatch", part.Material.Name)
		}
		if len(m.Indices) == 0 || len(m.Indices)%3 != 0 {
			t.Fatalf("part %s invalid index count %d", part.Material.Name, len(m.Indices))
		}
		for i, p := range m.Positions {
			if math.IsNaN(float64(p.X)) || math.IsNaN(float64(p.Y)) || math.IsNaN(float64(p.Z)) ||
				math.IsInf(float64(p.X), 0) || math.IsInf(float64(p.Y), 0) || math.IsInf(float64(p.Z), 0) {
				t.Fatalf("part %s vertex %d non-finite position %v", part.Material.Name, i, p)
			}
		}
		for i, n := range m.Normals {
			nLen := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
			if math.IsNaN(nLen) || math.Abs(nLen-1.0) > 1e-3 {
				t.Fatalf("part %s normal %d not unit length: %v (len=%v)", part.Material.Name, i, n, nLen)
			}
		}
		for _, idx := range m.Indices {
			if int(idx) >= len(m.Positions) {
				t.Fatalf("part %s index %d out of range (%d)", part.Material.Name, idx, len(m.Positions))
			}
		}
	}

	// Plain text output smoke test.
	outPlain := filepath.Join(dir, "plain.glb")
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"gen", "mesh", "airhockey", "-preset", "retro", "-out", outPlain}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("plain run exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outPlain) || !strings.Contains(stdout.String(), "preset=retro") || !strings.Contains(stdout.String(), "theme=retro") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshAirHockeyDeterminism(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")

	args := func(out string) []string {
		return []string{
			"gen", "mesh", "airhockey",
			"-preset", "fourplayer",
			"-theme", "neon",
			"-strikers", "4",
			"-pucks", "3",
			"-seed", "12345",
			"-out", out,
		}
	}

	var stdout, stderr bytes.Buffer
	if code := Run(args(outA), nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("run A failed: %d %s", code, stderr.String())
	}
	stdout.Reset()
	stderr.Reset()
	if code := Run(args(outB), nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("run B failed: %d %s", code, stderr.String())
	}

	dataA, err := os.ReadFile(outA)
	if err != nil {
		t.Fatalf("read A: %v", err)
	}
	dataB, err := os.ReadFile(outB)
	if err != nil {
		t.Fatalf("read B: %v", err)
	}
	if !bytes.Equal(dataA, dataB) {
		t.Fatalf("expected deterministic byte-for-byte identical GLBs (lenA=%d lenB=%d)", len(dataA), len(dataB))
	}
}

func TestMeshAirHockeyUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "airhockey"},
		{"gen", "mesh", "airhockey", "extra.glb", "-out", outPath},
		{"gen", "mesh", "airhockey", "-preset", "unknown", "-out", outPath},
		{"gen", "mesh", "airhockey", "-scale", "0", "-out", outPath},
		{"gen", "mesh", "airhockey", "-scale", "-1.5", "-out", outPath},
		{"gen", "mesh", "airhockey", "-strikers", "0", "-out", outPath},
		{"gen", "mesh", "airhockey", "-strikers", "3", "-out", outPath},
		{"gen", "mesh", "airhockey", "-strikers", "6", "-out", outPath},
		{"gen", "mesh", "airhockey", "-pucks", "0", "-out", outPath},
		{"gen", "mesh", "airhockey", "-pucks", "5", "-out", outPath},
		{"gen", "mesh", "airhockey", "-theme", "lava", "-out", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
