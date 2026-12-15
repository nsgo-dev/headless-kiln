package cli

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/game/pkg/gltf"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene"
)

func TestMeshCopierPresetsAndValidity(t *testing.T) {
	presets := []string{"office", "retro", "plotter", "desktop", "shredder", "jammed"}
	for _, preset := range presets {
		t.Run(preset, func(t *testing.T) {
			built, rep, err := mcopBuild(mcopOptions{
				Preset: preset,
				Scale:  1.0,
				Open:   false,
				Lit:    true,
				Paper:  true,
				Seed:   42,
			})
			if err != nil {
				t.Fatalf("mcopBuild(%s): %v", preset, err)
			}
			if rep.Preset != preset || rep.Vertices <= 0 || rep.Triangles <= 0 || rep.Submeshes < 4 {
				t.Fatalf("unexpected report for %s: %+v", preset, rep)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-4 {
				t.Fatalf("%s not grounded on y=0: boundsMin=%v", preset, rep.BoundsMin)
			}
			if rep.BoundsMax[1] <= 0.5 {
				t.Fatalf("%s unexpectedly short: boundsMax=%v", preset, rep.BoundsMax)
			}

			// Validate every part's mesh data.
			for _, d := range built.Drawables {
				for _, p := range d.Parts {
					m := p.Mesh
					if len(m.Positions) == 0 || len(m.Indices) == 0 || len(m.Indices)%3 != 0 {
						t.Fatalf("%s part %d has invalid counts: pos=%d idx=%d", preset, p.MeshID, len(m.Positions), len(m.Indices))
					}
					if len(m.Normals) != len(m.Positions) || len(m.UVs) != len(m.Positions) {
						t.Fatalf("%s part %d mismatched attributes: pos=%d norm=%d uv=%d", preset, p.MeshID, len(m.Positions), len(m.Normals), len(m.UVs))
					}
					for i, v := range m.Positions {
						if math.IsNaN(float64(v.X)) || math.IsInf(float64(v.X), 0) ||
							math.IsNaN(float64(v.Y)) || math.IsInf(float64(v.Y), 0) ||
							math.IsNaN(float64(v.Z)) || math.IsInf(float64(v.Z), 0) {
							t.Fatalf("%s part %d vertex %d non-finite: %v", preset, p.MeshID, i, v)
						}
					}
					for i, n := range m.Normals {
						l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
						if math.IsNaN(l) || math.Abs(l-1.0) > 1e-2 {
							t.Fatalf("%s part %d normal %d not unit length: len=%v n=%v", preset, p.MeshID, i, l, n)
						}
					}
					for _, idx := range m.Indices {
						if int(idx) >= len(m.Positions) {
							t.Fatalf("%s part %d index out of range: %d >= %d", preset, p.MeshID, idx, len(m.Positions))
						}
					}
				}
			}

			// Round-trip through GLB export and gltf.Load.
			glb, _, err := scene.ExportGLB(built, nil)
			if err != nil {
				t.Fatalf("ExportGLB(%s): %v", preset, err)
			}
			g, err := gltf.Load(glb, nil)
			if err != nil {
				t.Fatalf("gltf.Load(%s): %v", preset, err)
			}
			if len(g.Materials) != rep.Submeshes {
				t.Fatalf("%s expected %d materials, got %d", preset, rep.Submeshes, len(g.Materials))
			}
		})
	}
}

func TestMeshCopierFlagsAndDeterminism(t *testing.T) {
	// Determinism: identical GLB bytes for identical options.
	b1, _, err := mcopBuild(mcopOptions{Preset: "jammed", Scale: 1.0, Open: true, Lit: true, Paper: true, Color: "white", Seed: 99})
	if err != nil {
		t.Fatalf("build 1: %v", err)
	}
	b2, _, err := mcopBuild(mcopOptions{Preset: "jammed", Scale: 1.0, Open: true, Lit: true, Paper: true, Color: "white", Seed: 99})
	if err != nil {
		t.Fatalf("build 2: %v", err)
	}
	g1, _, err := scene.ExportGLB(b1, nil)
	if err != nil {
		t.Fatalf("export 1: %v", err)
	}
	g2, _, err := scene.ExportGLB(b2, nil)
	if err != nil {
		t.Fatalf("export 2: %v", err)
	}
	if !bytes.Equal(g1, g2) {
		t.Fatalf("expected deterministic identical GLB bytes for same seed")
	}

	// Open lid raises height on office preset.
	_, closedRep, err := mcopBuild(mcopOptions{Preset: "office", Scale: 1.0, Open: false, Lit: true, Paper: true, Seed: 1})
	if err != nil {
		t.Fatalf("closed office: %v", err)
	}
	_, openRep, err := mcopBuild(mcopOptions{Preset: "office", Scale: 1.0, Open: true, Lit: true, Paper: true, Seed: 1})
	if err != nil {
		t.Fatalf("open office: %v", err)
	}
	if openRep.BoundsMax[1] <= closedRep.BoundsMax[1]+0.1 {
		t.Fatalf("expected -open to raise lid height: closed=%.3f open=%.3f", closedRep.BoundsMax[1], openRep.BoundsMax[1])
	}

	// -paper=false reduces geometry compared to -paper=true.
	_, noPaperRep, err := mcopBuild(mcopOptions{Preset: "office", Scale: 1.0, Open: false, Lit: true, Paper: false, Seed: 1})
	if err != nil {
		t.Fatalf("no-paper office: %v", err)
	}
	if noPaperRep.Triangles >= closedRep.Triangles {
		t.Fatalf("expected -paper=false to reduce triangles: with=%d without=%d", closedRep.Triangles, noPaperRep.Triangles)
	}

	// -lit=false zeroes emissive channels.
	unlitBuilt, _, err := mcopBuild(mcopOptions{Preset: "office", Scale: 1.0, Open: false, Lit: false, Paper: true, Seed: 1})
	if err != nil {
		t.Fatalf("unlit office: %v", err)
	}
	for _, d := range unlitBuilt.Drawables {
		for _, p := range d.Parts {
			e := p.Material.Emissive
			if e.X != 0 || e.Y != 0 || e.Z != 0 {
				t.Fatalf("expected zero emissive when -lit=false, got %v on %s", e, p.Material.Name)
			}
		}
	}

	// -scale multiplies height proportionally and keeps grounded at y=0.
	_, scaledRep, err := mcopBuild(mcopOptions{Preset: "office", Scale: 2.0, Open: false, Lit: true, Paper: true, Seed: 1})
	if err != nil {
		t.Fatalf("scaled office: %v", err)
	}
	if math.Abs(scaledRep.BoundsMin[1]) > 1e-4 {
		t.Fatalf("scaled copier not grounded: %v", scaledRep.BoundsMin)
	}
	if math.Abs(scaledRep.BoundsMax[1]-closedRep.BoundsMax[1]*2.0) > 1e-3 {
		t.Fatalf("expected 2x height: got %.4f want %.4f", scaledRep.BoundsMax[1], closedRep.BoundsMax[1]*2.0)
	}

	// All color options accepted.
	for _, col := range []string{"white", "beige", "gray", "black"} {
		_, cRep, err := mcopBuild(mcopOptions{Preset: "office", Scale: 1.0, Color: col, Lit: true, Paper: true, Seed: 1})
		if err != nil {
			t.Fatalf("color %s: %v", col, err)
		}
		if cRep.Color != col {
			t.Fatalf("expected color %q, got %q", col, cRep.Color)
		}
	}
}

func TestMeshCopierCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outOffice := filepath.Join(dir, "office.glb")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"meshcopier",
		"-preset", "office",
		"-scale", "1.25",
		"-open=true",
		"-lit=true",
		"-paper=true",
		"-color", "white",
		"-seed", "7",
		"-json",
		"-out", outOffice,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshcopier office exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mcopResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "meshcopier" || doc.Output != outOffice ||
		doc.Preset != "office" || doc.Color != "white" || !doc.Open || !doc.Lit || !doc.Paper ||
		doc.Vertices <= 0 || doc.Triangles <= 0 || doc.Submeshes < 5 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if math.Abs(doc.BoundsMin[1]) > 1e-4 {
		t.Fatalf("expected grounded boundsMin.Y=0, got %v", doc.BoundsMin)
	}

	data, err := os.ReadFile(outOffice)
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

	// Plain text run for plotter preset.
	outPlotter := filepath.Join(dir, "plotter.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"meshcopier",
		"-preset", "plotter",
		"-color", "gray",
		"-out", outPlotter,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshcopier plotter exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outPlotter) || !strings.Contains(stdout.String(), "preset=plotter") || !strings.Contains(stdout.String(), "color=gray") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshCopierCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"meshcopier"},
		{"meshcopier", "extra.glb", "-out", outPath},
		{"meshcopier", "-preset", "unknown", "-out", outPath},
		{"meshcopier", "-scale", "0", "-out", outPath},
		{"meshcopier", "-scale", "-1.5", "-out", outPath},
		{"meshcopier", "-color", "neonpink", "-out", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
