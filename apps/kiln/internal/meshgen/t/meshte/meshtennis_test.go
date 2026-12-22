package meshte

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

func TestMeshTennisPresetsAndValidity(t *testing.T) {
	presets := []struct {
		name           string
		wantSurface    string
		wantMinSubmesh int
	}{
		{"court", "hard", 5},
		{"umpire", "hard", 4},
		{"ballmachine", "hard", 5},
		{"racketset", "hard", 5},
		{"clay", "clay", 6},
		{"grass", "grass", 6},
	}

	for _, tc := range presets {
		t.Run(tc.name, func(t *testing.T) {
			opts := mtnsOptions{
				Preset:    tc.name,
				Width:     mtnsDefaultWidth,
				NetHeight: mtnsDefaultNetHeight,
				Umpire:    tc.name == "court",
				Benches:   tc.name == "clay" || tc.name == "grass",
				Balls:     10,
				Surface:   "",
				Seed:      42,
			}
			built, rep, err := mtnsBuild(opts)
			if err != nil {
				t.Fatalf("mtnsBuild(%s) failed: %v", tc.name, err)
			}
			if rep.Preset != tc.name {
				t.Fatalf("preset = %q, want %q", rep.Preset, tc.name)
			}
			if rep.Surface != tc.wantSurface {
				t.Fatalf("surface = %q, want %q", rep.Surface, tc.wantSurface)
			}
			if rep.Submeshes < tc.wantMinSubmesh {
				t.Fatalf("submeshes = %d, want >= %d", rep.Submeshes, tc.wantMinSubmesh)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 {
				t.Fatalf("empty geometry: verts=%d tris=%d", rep.Vertices, rep.Triangles)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-4 {
				t.Fatalf("asset not grounded on y=0: BoundsMin=%v", rep.BoundsMin)
			}
			if rep.BoundsMax[1] <= 0.1 {
				t.Fatalf("asset height too small: BoundsMax=%v", rep.BoundsMax)
			}

			// Validate every submesh's vertices, normals, UVs, and triangle indices.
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
					if !mtnsIsFinite(float64(p.X)) || !mtnsIsFinite(float64(p.Y)) || !mtnsIsFinite(float64(p.Z)) {
						t.Fatalf("non-finite position %d in %s: %+v", i, part.Material.Name, p)
					}
				}
				for i, n := range m.Normals {
					l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
					if math.Abs(l-1.0) > 1e-2 {
						t.Fatalf("non-unit normal %d in %s: len=%v", i, part.Material.Name, l)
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

func TestMeshTennisDeterminism(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")

	argsFor := func(out string) []string {
		return []string{
			"gen", "mesh", "tennis",
			"-preset", "court",
			"-surface", "indoor",
			"-width", "11.0",
			"-net-height", "1.07",
			"-umpire",
			"-benches",
			"-balls", "16",
			"-seed", "99",
			"-out", out,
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

func TestMeshTennisCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outCourt := filepath.Join(dir, "court.glb")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "tennis",
		"-preset", "court",
		"-width", "10.97",
		"-net-height", "1.07",
		"-umpire",
		"-benches",
		"-balls", "14",
		"-surface", "hard",
		"-seed", "7",
		"-json",
		"-out", outCourt,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshtennis court exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mtnsResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outCourt ||
		doc.Preset != "court" || doc.Surface != "hard" || !doc.Umpire || !doc.Benches ||
		doc.Balls != 14 || doc.Submeshes != 6 || doc.Vertices <= 0 || doc.Triangles <= 0 {
		t.Fatalf("unexpected json doc: %+v", doc)
	}

	data, err := os.ReadFile(outCourt)
	if err != nil {
		t.Fatalf("read output glb: %v", err)
	}
	g, err := gltf.Load(data, nil)
	if err != nil {
		t.Fatalf("gltf.Load failed: %v", err)
	}
	if len(g.Materials) != 6 {
		t.Fatalf("expected 6 materials in GLB, got %d", len(g.Materials))
	}

	// Plain text run for grass preset (default surface=grass, benches=true).
	outGrass := filepath.Join(dir, "grass.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "tennis",
		"-preset", "grass",
		"-balls", "0",
		"-out", outGrass,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshtennis grass exit %d, stderr=%s", code, stderr.String())
	}
	plain := stdout.String()
	if !strings.Contains(plain, outGrass) || !strings.Contains(plain, "preset=grass") ||
		!strings.Contains(plain, "surface=grass") || !strings.Contains(plain, "benches=true") {
		t.Fatalf("unexpected plain stdout: %q", plain)
	}

	// Explicit -benches=false on clay preset must be honored.
	outClay := filepath.Join(dir, "clay.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "tennis",
		"-preset", "clay",
		"-benches=false",
		"-json",
		"-out", outClay,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshtennis clay exit %d, stderr=%s", code, stderr.String())
	}
	var clayDoc mtnsResult
	if err := json.Unmarshal(stdout.Bytes(), &clayDoc); err != nil {
		t.Fatalf("unmarshal clay json: %v", err)
	}
	if clayDoc.Surface != "clay" || clayDoc.Benches {
		t.Fatalf("expected clay surface with benches=false, got %+v", clayDoc)
	}
}

func TestMeshTennisCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "tennis"},
		{"gen", "mesh", "tennis", "extra.glb", "-out", outPath},
		{"gen", "mesh", "tennis", "-preset", "badpreset", "-out", outPath},
		{"gen", "mesh", "tennis", "-surface", "mud", "-out", outPath},
		{"gen", "mesh", "tennis", "-width", "0", "-out", outPath},
		{"gen", "mesh", "tennis", "-width", "50", "-out", outPath},
		{"gen", "mesh", "tennis", "-net-height", "0.1", "-out", outPath},
		{"gen", "mesh", "tennis", "-net-height", "5.0", "-out", outPath},
		{"gen", "mesh", "tennis", "-balls", "-1", "-out", outPath},
		{"gen", "mesh", "tennis", "-balls", "201", "-out", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
