package meshsc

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

func TestMeshScytheAllPresetsAndValidity(t *testing.T) {
	presets := []struct {
		name         string
		minSubmeshes int
		minHeight    float64
	}{
		{name: "reaper", minSubmeshes: 5, minHeight: 1.8},
		{name: "farm", minSubmeshes: 5, minHeight: 1.5},
		{name: "warscythe", minSubmeshes: 5, minHeight: 2.0},
		{name: "bone", minSubmeshes: 6, minHeight: 1.9},
		{name: "kama", minSubmeshes: 5, minHeight: 0.35},
		{name: "display", minSubmeshes: 6, minHeight: 2.0},
	}

	dir := t.TempDir()
	for _, tc := range presets {
		t.Run(tc.name, func(t *testing.T) {
			outPath := filepath.Join(dir, tc.name+".glb")
			var stdout, stderr bytes.Buffer
			if code := Run([]string{
				"gen", "mesh", "scythe",
				"-preset", tc.name,
				"-seed", "42",
				"-json",
				"-out", outPath,
			}, nil, &stdout, &stderr); code != ExitOK {
				t.Fatalf("preset %s failed with exit %d: stderr=%s stdout=%s", tc.name, code, stderr.String(), stdout.String())
			}

			var doc mscyResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Preset != tc.name || doc.Output != outPath {
				t.Fatalf("unexpected doc header: %+v", doc)
			}
			if doc.Vertices <= 0 || doc.Triangles <= 0 || doc.Submeshes < tc.minSubmeshes {
				t.Fatalf("unexpected geometry counts: verts=%d tris=%d submeshes=%d (min %d)",
					doc.Vertices, doc.Triangles, doc.Submeshes, tc.minSubmeshes)
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-4 {
				t.Fatalf("preset %s not grounded on y=0: BoundsMin=%v", tc.name, doc.BoundsMin)
			}
			if doc.BoundsMax[1] < tc.minHeight {
				t.Fatalf("preset %s height %.3f < expected %.3f", tc.name, doc.BoundsMax[1], tc.minHeight)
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
				t.Fatalf("preset %s: glb materials=%d, report submeshes=%d", tc.name, len(g.Materials), doc.Submeshes)
			}

			// Validate built mesh buffers directly.
			built, _, err := mscyBuild(mscyOptions{
				Preset: tc.name,
				Scale:  1.0,
				Wraps:  true,
				Seed:   42,
			})
			if err != nil {
				t.Fatalf("mscyBuild(%s): %v", tc.name, err)
			}
			for _, d := range built.Drawables {
				for _, part := range d.Parts {
					m := part.Mesh
					if len(m.Positions) != len(m.Normals) || len(m.Positions) != len(m.UVs) {
						t.Fatalf("preset %s part %s: attribute length mismatch", tc.name, part.Material.Name)
					}
					if len(m.Indices)%3 != 0 {
						t.Fatalf("preset %s part %s: index count %d not multiple of 3", tc.name, part.Material.Name, len(m.Indices))
					}
					for i, pos := range m.Positions {
						if !mscyIsFinite(float64(pos.X)) || !mscyIsFinite(float64(pos.Y)) || !mscyIsFinite(float64(pos.Z)) {
							t.Fatalf("preset %s part %s vert %d non-finite position %v", tc.name, part.Material.Name, i, pos)
						}
						n := m.Normals[i]
						nLen := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
						if math.Abs(nLen-1.0) > 1e-2 {
							t.Fatalf("preset %s part %s vert %d non-unit normal len=%.4f", tc.name, part.Material.Name, i, nLen)
						}
					}
					for _, idx := range m.Indices {
						if int(idx) >= len(m.Positions) {
							t.Fatalf("preset %s part %s out-of-range index %d >= %d", tc.name, part.Material.Name, idx, len(m.Positions))
						}
					}
				}
			}
		})
	}
}

func TestMeshScytheFlagsAndFinishes(t *testing.T) {
	dir := t.TempDir()

	// Test every finish value.
	for _, finish := range []string{"steel", "rusted", "obsidian", "bone", "arcane"} {
		outPath := filepath.Join(dir, "finish_"+finish+".glb")
		var stdout, stderr bytes.Buffer
		if code := Run([]string{
			"gen", "mesh", "scythe",
			"-preset", "reaper",
			"-finish", finish,
			"-json",
			"-out", outPath,
		}, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("finish %s failed: exit=%d stderr=%s", finish, code, stderr.String())
		}
		var doc mscyResult
		if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
			t.Fatalf("unmarshal finish %s: %v", finish, err)
		}
		if doc.Finish != finish {
			t.Fatalf("got finish %q, want %q", doc.Finish, finish)
		}
		if finish == "arcane" && !doc.Glow {
			t.Fatalf("expected arcane finish to enable glow by default")
		}
	}

	// Test wraps=false, glow=true, scale=2.0, blade-len=1.25.
	outCustom := filepath.Join(dir, "custom.glb")
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "scythe",
		"-preset", "reaper",
		"-scale", "2.0",
		"-blade-len", "1.25",
		"-wraps=false",
		"-glow=true",
		"-finish", "obsidian",
		"-seed", "9",
		"-json",
		"-out", outCustom,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("custom flags failed: exit=%d stderr=%s", code, stderr.String())
	}
	var doc mscyResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal custom: %v", err)
	}
	if doc.Wraps || !doc.Glow || doc.Scale != 2.0 || doc.BladeLen != 1.25 || doc.Finish != "obsidian" {
		t.Fatalf("unexpected custom doc: %+v", doc)
	}
	// Without wraps, reaper has blade, collar, snath, cap, glow = 5 submeshes.
	if doc.Submeshes != 5 {
		t.Fatalf("expected 5 submeshes with wraps=false glow=true, got %d", doc.Submeshes)
	}
	if doc.BoundsMax[1] < 3.8 {
		t.Fatalf("expected scaled height >= 3.8, got %.3f", doc.BoundsMax[1])
	}

	// Plain text output check + explicit glow=false on bone preset.
	outPlain := filepath.Join(dir, "bone_noglow.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "scythe",
		"-preset", "bone",
		"-glow=false",
		"-out", outPlain,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("bone noglow failed: exit=%d stderr=%s", code, stderr.String())
	}
	text := stdout.String()
	if !strings.Contains(text, outPlain) || !strings.Contains(text, "preset=bone") || !strings.Contains(text, "glow=false") {
		t.Fatalf("unexpected plain stdout: %q", text)
	}
}

func TestMeshScytheDeterminism(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")
	outC := filepath.Join(dir, "c.glb")

	run := func(out string, seed string) []byte {
		var stdout, stderr bytes.Buffer
		if code := Run([]string{
			"gen", "mesh", "scythe",
			"-preset", "bone",
			"-seed", seed,
			"-out", out,
		}, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("seed %s failed: exit=%d stderr=%s", seed, code, stderr.String())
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
		t.Fatalf("same seed produced different GLB bytes (%d vs %d)", len(a), len(b))
	}
	if bytes.Equal(a, c) {
		t.Fatalf("different seeds produced identical GLB bytes")
	}
}

func TestMeshScytheCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "err.glb")

	cases := [][]string{
		{"gen", "mesh", "scythe"},
		{"gen", "mesh", "scythe", "extra.glb", "-out", outPath},
		{"gen", "mesh", "scythe", "-preset", "unknown", "-out", outPath},
		{"gen", "mesh", "scythe", "-scale", "0", "-out", outPath},
		{"gen", "mesh", "scythe", "-scale", "-1", "-out", outPath},
		{"gen", "mesh", "scythe", "-blade-len", "-0.5", "-out", outPath},
		{"gen", "mesh", "scythe", "-finish", "plastic", "-out", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
