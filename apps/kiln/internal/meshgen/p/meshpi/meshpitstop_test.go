package meshpi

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

func TestMeshPitStopAllPresets(t *testing.T) {
	dir := t.TempDir()
	presets := []string{"gantry", "pitwall", "garage", "fuelrig", "startarch", "tires"}

	for _, preset := range presets {
		t.Run(preset, func(t *testing.T) {
			outPath := filepath.Join(dir, preset+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "mesh", "pitstop",
				"-preset", preset,
				"-tires", "4",
				"-scale", "1.0",
				"-team", "red",
				"-lit=true",
				"-seed", "42",
				"-json",
				"-out", outPath,
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("meshpitstop %s failed (exit %d): stdout=%s stderr=%s", preset, code, stdout.String(), stderr.String())
			}

			var doc mpstPitResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != outPath || doc.Preset != preset {
				t.Fatalf("unexpected doc metadata: %+v", doc)
			}
			if doc.Vertices <= 0 || doc.Triangles <= 0 || doc.Submeshes < 5 {
				t.Fatalf("expected rich multi-material mesh for %s, got verts=%d tris=%d submeshes=%d", preset, doc.Vertices, doc.Triangles, doc.Submeshes)
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-4 {
				t.Fatalf("%s expected grounded boundsMin.Y=0, got %v", preset, doc.BoundsMin)
			}
			if doc.BoundsMax[1] <= 0.5 {
				t.Fatalf("%s expected positive height, got boundsMax=%v", preset, doc.BoundsMax)
			}

			raw, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read glb: %v", err)
			}
			g, err := gltf.Load(raw, nil)
			if err != nil {
				t.Fatalf("gltf.Load(%s): %v", preset, err)
			}
			if len(g.Materials) != doc.Submeshes {
				t.Fatalf("%s: gltf materials=%d, want %d", preset, len(g.Materials), doc.Submeshes)
			}
		})
	}
}

func TestMeshPitStopMeshValidity(t *testing.T) {
	presets := []string{"gantry", "pitwall", "garage", "fuelrig", "startarch", "tires"}
	for _, preset := range presets {
		built, rep, err := mpstBuild(mpstOptions{
			Preset: preset,
			Scale:  1.0,
			Tires:  6,
			Lit:    true,
			Team:   "blue",
			Seed:   7,
		})
		if err != nil {
			t.Fatalf("mpstBuild(%s): %v", preset, err)
		}
		if len(built.Drawables) != 1 || len(built.Drawables[0].Parts) != rep.Submeshes {
			t.Fatalf("%s: unexpected drawable/part count", preset)
		}
		for _, part := range built.Drawables[0].Parts {
			mesh := part.Mesh
			if len(mesh.Positions) == 0 || len(mesh.Indices) == 0 || len(mesh.Indices)%3 != 0 {
				t.Fatalf("%s part %s: invalid counts verts=%d indices=%d", preset, part.Material.Name, len(mesh.Positions), len(mesh.Indices))
			}
			if len(mesh.Normals) != len(mesh.Positions) || len(mesh.UVs) != len(mesh.Positions) {
				t.Fatalf("%s part %s: mismatched attribute lengths", preset, part.Material.Name)
			}
			for i, p := range mesh.Positions {
				if !mpstIsFinite(float64(p.X)) || !mpstIsFinite(float64(p.Y)) || !mpstIsFinite(float64(p.Z)) {
					t.Fatalf("%s part %s vert %d non-finite pos: %v", preset, part.Material.Name, i, p)
				}
			}
			for i, n := range mesh.Normals {
				l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
				if math.Abs(l-1.0) > 1e-3 {
					t.Fatalf("%s part %s vert %d non-unit normal len=%f", preset, part.Material.Name, i, l)
				}
			}
			nVerts := uint32(len(mesh.Positions))
			for i, idx := range mesh.Indices {
				if idx >= nVerts {
					t.Fatalf("%s part %s index[%d]=%d out of range [0,%d)", preset, part.Material.Name, i, idx, nVerts)
				}
			}
		}
	}
}

func TestMeshPitStopFlagsAndDeterminism(t *testing.T) {
	dir := t.TempDir()

	// Determinism check: identical runs produce byte-identical GLBs.
	outA := filepath.Join(dir, "det_a.glb")
	outB := filepath.Join(dir, "det_b.glb")
	for _, out := range []string{outA, outB} {
		var stdout, stderr bytes.Buffer
		if code := Run([]string{
			"gen", "mesh", "pitstop", "-preset", "gantry", "-tires", "6", "-team", "yellow", "-seed", "99", "-out", out,
		}, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("deterministic run failed: exit=%d stderr=%s", code, stderr.String())
		}
		if !strings.Contains(stdout.String(), "preset=gantry") || !strings.Contains(stdout.String(), "team=yellow") {
			t.Fatalf("unexpected plain stdout: %q", stdout.String())
		}
	}
	bytesA, err := os.ReadFile(outA)
	if err != nil {
		t.Fatalf("read det_a: %v", err)
	}
	bytesB, err := os.ReadFile(outB)
	if err != nil {
		t.Fatalf("read det_b: %v", err)
	}
	if !bytes.Equal(bytesA, bytesB) {
		t.Fatalf("expected byte-identical deterministic GLB output")
	}

	// Scale proportionality check.
	_, rep1, err := mpstBuild(mpstOptions{Preset: "startarch", Scale: 1.0, Tires: 4, Lit: true, Team: "silver", Seed: 1})
	if err != nil {
		t.Fatalf("scale 1.0 build: %v", err)
	}
	_, rep2, err := mpstBuild(mpstOptions{Preset: "startarch", Scale: 2.0, Tires: 4, Lit: true, Team: "silver", Seed: 1})
	if err != nil {
		t.Fatalf("scale 2.0 build: %v", err)
	}
	if math.Abs(rep2.BoundsMax[1]-rep1.BoundsMax[1]*2.0) > 1e-3 {
		t.Fatalf("expected scale=2.0 to double height: h1=%v h2=%v", rep1.BoundsMax[1], rep2.BoundsMax[1])
	}

	// Tire count variation check.
	_, repMin, err := mpstBuild(mpstOptions{Preset: "tires", Scale: 1.0, Tires: 2, Lit: true, Team: "green", Seed: 1})
	if err != nil {
		t.Fatalf("tires=2 build: %v", err)
	}
	_, repMax, err := mpstBuild(mpstOptions{Preset: "tires", Scale: 1.0, Tires: 8, Lit: true, Team: "green", Seed: 1})
	if err != nil {
		t.Fatalf("tires=8 build: %v", err)
	}
	if repMax.Triangles <= repMin.Triangles {
		t.Fatalf("expected tires=8 (%d tris) > tires=2 (%d tris)", repMax.Triangles, repMin.Triangles)
	}

	// Lit vs unlit emissive check.
	builtLit, _, err := mpstBuild(mpstOptions{Preset: "pitwall", Scale: 1.0, Tires: 4, Lit: true, Team: "red", Seed: 1})
	if err != nil {
		t.Fatalf("lit build: %v", err)
	}
	builtDark, _, err := mpstBuild(mpstOptions{Preset: "pitwall", Scale: 1.0, Tires: 4, Lit: false, Team: "red", Seed: 1})
	if err != nil {
		t.Fatalf("unlit build: %v", err)
	}
	litSum := float32(0)
	for _, p := range builtLit.Drawables[0].Parts {
		litSum += p.Material.Emissive.X + p.Material.Emissive.Y + p.Material.Emissive.Z
	}
	darkSum := float32(0)
	for _, p := range builtDark.Drawables[0].Parts {
		darkSum += p.Material.Emissive.X + p.Material.Emissive.Y + p.Material.Emissive.Z
	}
	if litSum <= 0 || darkSum != 0 {
		t.Fatalf("expected lit emissive > 0 (%v) and unlit emissive == 0 (%v)", litSum, darkSum)
	}

	// All team colors build cleanly.
	for _, team := range []string{"red", "blue", "silver", "yellow", "green"} {
		if _, _, err := mpstBuild(mpstOptions{Preset: "garage", Scale: 1.0, Tires: 4, Lit: true, Team: team, Seed: 3}); err != nil {
			t.Fatalf("team %s failed: %v", team, err)
		}
	}
}

func TestMeshPitStopCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "pitstop"},
		{"gen", "mesh", "pitstop", "extra.glb", "-out", outPath},
		{"gen", "mesh", "pitstop", "-preset", "unknown", "-out", outPath},
		{"gen", "mesh", "pitstop", "-scale", "0", "-out", outPath},
		{"gen", "mesh", "pitstop", "-scale", "-2", "-out", outPath},
		{"gen", "mesh", "pitstop", "-tires", "1", "-out", outPath},
		{"gen", "mesh", "pitstop", "-tires", "9", "-out", outPath},
		{"gen", "mesh", "pitstop", "-team", "purple", "-out", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
