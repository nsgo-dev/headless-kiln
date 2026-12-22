package meshe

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

func TestMeshEspressoAllPresetsAndValidity(t *testing.T) {
	presets := []string{"commercial", "vintage", "barista", "home", "diner", "scifi"}
	for _, preset := range presets {
		t.Run(preset, func(t *testing.T) {
			built, rep, err := mespBuild(mespOptions{
				Preset: preset,
				Scale:  1.0,
				Groups: 2,
				Cups:   4,
				Seed:   7,
			})
			if err != nil {
				t.Fatalf("mespBuild(%s): %v", preset, err)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 || rep.Submeshes < 4 {
				t.Fatalf("unexpected report for %s: %+v", preset, rep)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-4 {
				t.Fatalf("preset %s not grounded on y=0: boundsMin=%v", preset, rep.BoundsMin)
			}
			if rep.BoundsMax[1] <= 0.25 {
				t.Fatalf("preset %s unexpectedly short: boundsMax=%v", preset, rep.BoundsMax)
			}

			for _, d := range built.Drawables {
				for _, p := range d.Parts {
					nVerts := len(p.Mesh.Positions)
					if nVerts == 0 || len(p.Mesh.Indices) == 0 || len(p.Mesh.Indices)%3 != 0 {
						t.Fatalf("preset %s part %q invalid counts: verts=%d indices=%d", preset, p.Material.Name, nVerts, len(p.Mesh.Indices))
					}
					if len(p.Mesh.Normals) != nVerts || len(p.Mesh.UVs) != nVerts {
						t.Fatalf("preset %s part %q mismatched attribute lengths", preset, p.Material.Name)
					}
					for i, pos := range p.Mesh.Positions {
						if math.IsNaN(float64(pos.X)) || math.IsInf(float64(pos.X), 0) ||
							math.IsNaN(float64(pos.Y)) || math.IsInf(float64(pos.Y), 0) ||
							math.IsNaN(float64(pos.Z)) || math.IsInf(float64(pos.Z), 0) {
							t.Fatalf("preset %s part %q vertex %d non-finite: %+v", preset, p.Material.Name, i, pos)
						}
						n := p.Mesh.Normals[i]
						nLen := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
						if math.IsNaN(nLen) || math.Abs(nLen-1.0) > 1e-2 {
							t.Fatalf("preset %s part %q vertex %d non-unit normal len=%v", preset, p.Material.Name, i, nLen)
						}
					}
					for _, idx := range p.Mesh.Indices {
						if int(idx) >= nVerts {
							t.Fatalf("preset %s part %q index %d out of range [0,%d)", preset, p.Material.Name, idx, nVerts)
						}
					}
				}
			}
		})
	}
}

func TestMeshEspressoFlagsAndDeterminism(t *testing.T) {
	dir := t.TempDir()

	// Determinism: two identical runs produce byte-identical GLB files.
	outA := filepath.Join(dir, "det_a.glb")
	outB := filepath.Join(dir, "det_b.glb")
	opts := mespOptions{
		Preset:    "commercial",
		Scale:     1.25,
		Groups:    3,
		GroupsSet: true,
		Cups:      6,
		Grinder:   true,
		Color:     "teal",
		Seed:      42,
	}
	repA, err := mespWriteGLB(outA, opts)
	if err != nil {
		t.Fatalf("mespWriteGLB A: %v", err)
	}
	repB, err := mespWriteGLB(outB, opts)
	if err != nil {
		t.Fatalf("mespWriteGLB B: %v", err)
	}
	if repA.Vertices != repB.Vertices || repA.Triangles != repB.Triangles || repA.Submeshes != repB.Submeshes {
		t.Fatalf("non-deterministic report: %+v vs %+v", repA, repB)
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
		t.Fatalf("GLB output is not byte-for-byte deterministic")
	}

	// Scale proportionality check.
	_, rep1, err := mespBuild(mespOptions{Preset: "commercial", Scale: 1.0, Groups: 2, GroupsSet: true, Cups: 4, Seed: 1})
	if err != nil {
		t.Fatalf("scale 1.0: %v", err)
	}
	_, rep2, err := mespBuild(mespOptions{Preset: "commercial", Scale: 2.0, Groups: 2, GroupsSet: true, Cups: 4, Seed: 1})
	if err != nil {
		t.Fatalf("scale 2.0: %v", err)
	}
	if math.Abs(rep2.BoundsMax[1]-rep1.BoundsMax[1]*2.0) > 1e-3 {
		t.Fatalf("scale 2.0 height mismatch: %v vs 2*%v", rep2.BoundsMax[1], rep1.BoundsMax[1])
	}

	// Grinder toggle increases vertex count and adds glass_hopper + coffee_beans.
	_, repNoGrinder, err := mespBuild(mespOptions{Preset: "commercial", Scale: 1.0, Groups: 2, GroupsSet: true, Cups: 0, Grinder: false, Seed: 1})
	if err != nil {
		t.Fatalf("no grinder: %v", err)
	}
	_, repWithGrinder, err := mespBuild(mespOptions{Preset: "commercial", Scale: 1.0, Groups: 2, GroupsSet: true, Cups: 0, Grinder: true, Seed: 1})
	if err != nil {
		t.Fatalf("with grinder: %v", err)
	}
	if repWithGrinder.Vertices <= repNoGrinder.Vertices {
		t.Fatalf("expected grinder to add vertices: %d vs %d", repWithGrinder.Vertices, repNoGrinder.Vertices)
	}

	// Cups flag controls porcelain cup geometry.
	_, repCups, err := mespBuild(mespOptions{Preset: "commercial", Scale: 1.0, Groups: 2, GroupsSet: true, Cups: 8, Grinder: false, Seed: 1})
	if err != nil {
		t.Fatalf("with cups: %v", err)
	}
	if repCups.Vertices <= repNoGrinder.Vertices {
		t.Fatalf("expected 8 cups to add vertices: %d vs %d", repCups.Vertices, repNoGrinder.Vertices)
	}

	// All color finishes produce expected chassis material name.
	for _, c := range []string{"chrome", "red", "black", "brass", "teal"} {
		_, repCol, err := mespBuild(mespOptions{Preset: "commercial", Scale: 1.0, Groups: 2, GroupsSet: true, Cups: 2, Color: c, Seed: 1})
		if err != nil {
			t.Fatalf("color %s: %v", c, err)
		}
		if repCol.Color != c || len(repCol.Materials) == 0 || repCol.Materials[0] != "chassis_"+c {
			t.Fatalf("color %s unexpected materials: %+v", c, repCol.Materials)
		}
	}
}

func TestMeshEspressoCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outComm := filepath.Join(dir, "commercial.glb")

	// JSON run with full flags.
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "espresso",
		"-preset", "commercial",
		"-scale", "1.1",
		"-groups", "2",
		"-cups", "5",
		"-grinder",
		"-color", "red",
		"-seed", "9",
		"-json",
		"-out", outComm,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshespresso commercial exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mespResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outComm ||
		doc.Preset != "commercial" || doc.Groups != 2 || doc.Cups != 5 ||
		!doc.Grinder || doc.Color != "red" || doc.Vertices <= 0 || doc.Triangles <= 0 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if math.Abs(doc.BoundsMin[1]) > 1e-4 {
		t.Fatalf("expected grounded boundsMin.Y=0, got %v", doc.BoundsMin)
	}

	data, err := os.ReadFile(outComm)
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

	// Plain text run for barista preset.
	outBarista := filepath.Join(dir, "barista.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "espresso",
		"-preset", "barista",
		"-out", outBarista,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshespresso barista exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outBarista) || !strings.Contains(stdout.String(), "preset=barista") || !strings.Contains(stdout.String(), "grinder=true") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshEspressoCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "espresso"},
		{"gen", "mesh", "espresso", "extra.glb", "-out", outPath},
		{"gen", "mesh", "espresso", "-preset", "unknown", "-out", outPath},
		{"gen", "mesh", "espresso", "-scale", "0", "-out", outPath},
		{"gen", "mesh", "espresso", "-scale", "-1.5", "-out", outPath},
		{"gen", "mesh", "espresso", "-groups", "0", "-out", outPath},
		{"gen", "mesh", "espresso", "-groups", "4", "-out", outPath},
		{"gen", "mesh", "espresso", "-cups", "-1", "-out", outPath},
		{"gen", "mesh", "espresso", "-cups", "9", "-out", outPath},
		{"gen", "mesh", "espresso", "-color", "purple", "-out", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
