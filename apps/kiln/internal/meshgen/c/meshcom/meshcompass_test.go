package meshcom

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

func TestMeshCompassAllPresetsAndMeshValidity(t *testing.T) {
	presets := []struct {
		name          string
		minMaterials  int
		defaultFinish string
	}{
		{"pocket", 6, "brass"},
		{"binnacle", 7, "brass"},
		{"lensatic", 6, "olive"},
		{"arcane", 6, "arcane"},
		{"sundial", 6, "brass"},
		{"chart", 8, "brass"},
	}

	for _, tc := range presets {
		t.Run(tc.name, func(t *testing.T) {
			built, rep, err := mcmpBuild(mcmpOptions{
				Preset:  tc.name,
				Scale:   1.0,
				Heading: 45.0,
				Open:    true,
				Seed:    42,
			})
			if err != nil {
				t.Fatalf("mcmpBuild(%s) failed: %v", tc.name, err)
			}
			if rep.Preset != tc.name {
				t.Fatalf("preset = %q, want %q", rep.Preset, tc.name)
			}
			if rep.Finish != tc.defaultFinish {
				t.Fatalf("default finish = %q, want %q", rep.Finish, tc.defaultFinish)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 {
				t.Fatalf("expected non-empty mesh, got verts=%d tris=%d", rep.Vertices, rep.Triangles)
			}
			if rep.Submeshes < tc.minMaterials {
				t.Fatalf("submeshes = %d, want >= %d (materials=%v)", rep.Submeshes, tc.minMaterials, rep.Materials)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-5 {
				t.Fatalf("expected mesh grounded at y=0, got boundsMin.y=%v", rep.BoundsMin[1])
			}
			if rep.BoundsMax[1] <= rep.BoundsMin[1] {
				t.Fatalf("expected positive height, got min=%v max=%v", rep.BoundsMin, rep.BoundsMax)
			}

			// Validate every vertex, normal, UV, and triangle index across all parts.
			for _, dr := range built.Drawables {
				for _, p := range dr.Parts {
					m := p.Mesh
					if len(m.Positions) == 0 || len(m.Indices) == 0 || len(m.Indices)%3 != 0 {
						t.Fatalf("invalid part %s: pos=%d idx=%d", p.Material.Name, len(m.Positions), len(m.Indices))
					}
					if len(m.Normals) != len(m.Positions) || len(m.UVs) != len(m.Positions) {
						t.Fatalf("attribute length mismatch on %s: pos=%d norm=%d uv=%d",
							p.Material.Name, len(m.Positions), len(m.Normals), len(m.UVs))
					}
					for i, v := range m.Positions {
						if math.IsNaN(float64(v.X)) || math.IsInf(float64(v.X), 0) ||
							math.IsNaN(float64(v.Y)) || math.IsInf(float64(v.Y), 0) ||
							math.IsNaN(float64(v.Z)) || math.IsInf(float64(v.Z), 0) {
							t.Fatalf("non-finite position at %s[%d]: %+v", p.Material.Name, i, v)
						}
					}
					for i, n := range m.Normals {
						l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
						if math.IsNaN(l) || math.Abs(l-1.0) > 1e-3 {
							t.Fatalf("non-unit normal at %s[%d]: %+v (len=%v)", p.Material.Name, i, n, l)
						}
					}
					for i, idx := range m.Indices {
						if int(idx) >= len(m.Positions) {
							t.Fatalf("out-of-range index at %s[%d]: %d >= %d", p.Material.Name, i, idx, len(m.Positions))
						}
					}
				}
			}
		})
	}
}

func TestMeshCompassFlagsEffect(t *testing.T) {
	// Open vs closed changes vertical extent on hinged presets.
	for _, preset := range []string{"pocket", "binnacle", "lensatic", "arcane", "sundial", "chart"} {
		_, repOpen, err := mcmpBuild(mcmpOptions{Preset: preset, Scale: 1, Heading: 0, Open: true, Seed: 1})
		if err != nil {
			t.Fatalf("%s open: %v", preset, err)
		}
		_, repClosed, err := mcmpBuild(mcmpOptions{Preset: preset, Scale: 1, Heading: 0, Open: false, Seed: 1})
		if err != nil {
			t.Fatalf("%s closed: %v", preset, err)
		}
		if math.Abs(repOpen.BoundsMax[1]-repClosed.BoundsMax[1]) < 1e-4 {
			t.Fatalf("%s: expected open height (%v) to differ from closed height (%v)",
				preset, repOpen.BoundsMax[1], repClosed.BoundsMax[1])
		}
	}

	// Uniform scale multiplies height cleanly while keeping y=0 grounded.
	_, rep1, err := mcmpBuild(mcmpOptions{Preset: "pocket", Scale: 1.0, Heading: 0, Open: true, Seed: 1})
	if err != nil {
		t.Fatalf("scale 1: %v", err)
	}
	_, rep3, err := mcmpBuild(mcmpOptions{Preset: "pocket", Scale: 3.0, Heading: 0, Open: true, Seed: 1})
	if err != nil {
		t.Fatalf("scale 3: %v", err)
	}
	if math.Abs(rep3.BoundsMin[1]) > 1e-5 {
		t.Fatalf("scaled mesh not grounded: boundsMin.y=%v", rep3.BoundsMin[1])
	}
	if math.Abs(rep3.BoundsMax[1]-rep1.BoundsMax[1]*3.0) > 1e-4 {
		t.Fatalf("expected 3x height: got %v, want %v", rep3.BoundsMax[1], rep1.BoundsMax[1]*3.0)
	}

	// Heading rotates the magnetic needle geometry.
	b0, _, err := mcmpBuild(mcmpOptions{Preset: "pocket", Scale: 1, Heading: 0, Open: true, Seed: 1})
	if err != nil {
		t.Fatalf("heading 0: %v", err)
	}
	b90, _, err := mcmpBuild(mcmpOptions{Preset: "pocket", Scale: 1, Heading: 90, Open: true, Seed: 1})
	if err != nil {
		t.Fatalf("heading 90: %v", err)
	}
	changed := false
	for i := range b0.Drawables[0].Parts {
		if b0.Drawables[0].Parts[i].Material.Name == "compass_needle_north" {
			p0 := b0.Drawables[0].Parts[i].Mesh.Positions
			p90 := b90.Drawables[0].Parts[i].Mesh.Positions
			for j := range p0 {
				if math.Abs(float64(p0[j].X-p90[j].X)) > 1e-3 || math.Abs(float64(p0[j].Z-p90[j].Z)) > 1e-3 {
					changed = true
					break
				}
			}
		}
	}
	if !changed {
		t.Fatalf("expected -heading 90 to rotate magnetic needle vertices")
	}

	// All finishes succeed.
	for _, finish := range []string{"brass", "aged", "olive", "silver", "arcane"} {
		_, rep, err := mcmpBuild(mcmpOptions{Preset: "pocket", Scale: 1, Heading: 15, Open: true, Finish: finish, Seed: 1})
		if err != nil {
			t.Fatalf("finish %s failed: %v", finish, err)
		}
		if rep.Finish != finish {
			t.Fatalf("finish = %q, want %q", rep.Finish, finish)
		}
	}
}

func TestMeshCompassDeterminism(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")
	outC := filepath.Join(dir, "c.glb")

	opts := mcmpOptions{Preset: "chart", Scale: 1.25, Heading: 135, Open: true, Finish: "aged", Seed: 77}
	if _, err := mcmpWriteGLB(outA, opts); err != nil {
		t.Fatalf("write A: %v", err)
	}
	if _, err := mcmpWriteGLB(outB, opts); err != nil {
		t.Fatalf("write B: %v", err)
	}
	optsDiff := opts
	optsDiff.Seed = 78
	if _, err := mcmpWriteGLB(outC, optsDiff); err != nil {
		t.Fatalf("write C: %v", err)
	}

	aBytes, err := os.ReadFile(outA)
	if err != nil {
		t.Fatalf("read A: %v", err)
	}
	bBytes, err := os.ReadFile(outB)
	if err != nil {
		t.Fatalf("read B: %v", err)
	}
	cBytes, err := os.ReadFile(outC)
	if err != nil {
		t.Fatalf("read C: %v", err)
	}

	if !bytes.Equal(aBytes, bBytes) {
		t.Fatalf("expected bit-for-bit deterministic GLB output for identical options")
	}
	if bytes.Equal(aBytes, cBytes) {
		t.Fatalf("expected different seeds to produce distinct GLB output")
	}
}

func TestMeshCompassCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outArcane := filepath.Join(dir, "arcane.glb")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "compass",
		"-preset", "arcane",
		"-scale", "1.5",
		"-heading", "270",
		"-open=true",
		"-finish", "arcane",
		"-seed", "19",
		"-json",
		"-out", outArcane,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshcompass arcane exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mcmpCompassResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outArcane ||
		doc.Preset != "arcane" || doc.Finish != "arcane" || !doc.Open ||
		doc.Heading != 270 || doc.Scale != 1.5 || doc.Seed != 19 ||
		doc.Vertices <= 0 || doc.Triangles <= 0 {
		t.Fatalf("unexpected json doc: %+v", doc)
	}

	data, err := os.ReadFile(outArcane)
	if err != nil {
		t.Fatalf("read output glb: %v", err)
	}
	g, err := gltf.Load(data, nil)
	if err != nil {
		t.Fatalf("gltf.Load failed: %v", err)
	}
	if len(g.Materials) < 6 {
		t.Fatalf("expected multi-material GLB, got %d materials", len(g.Materials))
	}

	// Plain text run for binnacle preset.
	outBinnacle := filepath.Join(dir, "binnacle.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "compass",
		"-preset", "binnacle",
		"-open=false",
		"-finish", "aged",
		"-out", outBinnacle,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshcompass binnacle exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outBinnacle) ||
		!strings.Contains(stdout.String(), "preset=binnacle") ||
		!strings.Contains(stdout.String(), "finish=aged") ||
		!strings.Contains(stdout.String(), "open=false") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshCompassCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "compass"},
		{"gen", "mesh", "compass", "extra.glb", "-out", outPath},
		{"gen", "mesh", "compass", "-preset", "invalid", "-out", outPath},
		{"gen", "mesh", "compass", "-scale", "0", "-out", outPath},
		{"gen", "mesh", "compass", "-scale", "101", "-out", outPath},
		{"gen", "mesh", "compass", "-heading", "-1", "-out", outPath},
		{"gen", "mesh", "compass", "-heading", "361", "-out", outPath},
		{"gen", "mesh", "compass", "-finish", "copper", "-out", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
