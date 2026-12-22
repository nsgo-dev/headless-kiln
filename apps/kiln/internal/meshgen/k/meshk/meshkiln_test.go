package meshk

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestMeshKilnAllPresets(t *testing.T) {
	dir := t.TempDir()
	presets := []string{"beehive", "bottle", "studio", "anagama", "brickoven", "rotary"}

	for _, preset := range presets {
		t.Run(preset, func(t *testing.T) {
			outPath := filepath.Join(dir, preset+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "mesh", "kiln",
				"-preset", preset,
				"-scale", "1.0",
				"-glow=true",
				"-pots", "4",
				"-chimney", "1.0",
				"-finish", "brick",
				"-seed", "7",
				"-json",
				"-out", outPath,
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("meshkiln %s exit %d, stderr=%s stdout=%s", preset, code, stderr.String(), stdout.String())
			}

			var doc mklnResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != outPath || doc.Preset != preset {
				t.Fatalf("unexpected result header: %+v", doc)
			}
			if doc.Vertices <= 0 || doc.Triangles <= 0 || doc.Submeshes < 4 {
				t.Fatalf("expected non-empty multi-material mesh, got verts=%d tris=%d submeshes=%d",
					doc.Vertices, doc.Triangles, doc.Submeshes)
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-4 {
				t.Fatalf("expected mesh grounded on y=0, got boundsMin=%v", doc.BoundsMin)
			}
			if doc.BoundsMax[1] <= 0.5 {
				t.Fatalf("expected positive height, got boundsMax=%v", doc.BoundsMax)
			}
			if !slices.Contains(doc.Materials, "kiln_ember") {
				t.Fatalf("expected kiln_ember material when -glow=true, got %v", doc.Materials)
			}
			if !slices.Contains(doc.Materials, "kiln_terracotta") {
				t.Fatalf("expected kiln_terracotta material when -pots=4, got %v", doc.Materials)
			}

			data, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read glb: %v", err)
			}
			g, err := gltf.Load(data, nil)
			if err != nil {
				t.Fatalf("gltf.Load(%s): %v", preset, err)
			}
			if len(g.Materials) != doc.Submeshes {
				t.Fatalf("expected %d gltf materials, got %d", doc.Submeshes, len(g.Materials))
			}
		})
	}
}

func TestMeshKilnMeshValidity(t *testing.T) {
	presets := []string{"beehive", "bottle", "studio", "anagama", "brickoven", "rotary"}
	for _, preset := range presets {
		built, rep, err := mklnBuild(mklnOptions{
			Preset:  preset,
			Scale:   1.25,
			Glow:    true,
			Pots:    6,
			Chimney: 1.3,
			Finish:  "weathered",
			Seed:    42,
		})
		if err != nil {
			t.Fatalf("mklnBuild(%s): %v", preset, err)
		}
		if rep.Vertices == 0 || rep.Triangles == 0 {
			t.Fatalf("%s produced empty mesh", preset)
		}
		for _, dr := range built.Drawables {
			for _, part := range dr.Parts {
				m := part.Mesh
				if len(m.Positions) == 0 || len(m.Indices) == 0 || len(m.Indices)%3 != 0 {
					t.Fatalf("%s part %s invalid counts: pos=%d idx=%d", preset, part.Material.Name, len(m.Positions), len(m.Indices))
				}
				if len(m.Normals) != len(m.Positions) || len(m.UVs) != len(m.Positions) {
					t.Fatalf("%s part %s attribute mismatch", preset, part.Material.Name)
				}
				nVerts := uint32(len(m.Positions))
				for i, p := range m.Positions {
					if math.IsNaN(float64(p.X)) || math.IsNaN(float64(p.Y)) || math.IsNaN(float64(p.Z)) ||
						math.IsInf(float64(p.X), 0) || math.IsInf(float64(p.Y), 0) || math.IsInf(float64(p.Z), 0) {
						t.Fatalf("%s part %s non-finite position at %d: %v", preset, part.Material.Name, i, p)
					}
					n := m.Normals[i]
					nLen := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
					if math.Abs(nLen-1.0) > 1e-3 {
						t.Fatalf("%s part %s non-unit normal at %d: len=%v", preset, part.Material.Name, i, nLen)
					}
				}
				for _, idx := range m.Indices {
					if idx >= nVerts {
						t.Fatalf("%s part %s index %d out of range [0,%d)", preset, part.Material.Name, idx, nVerts)
					}
				}
			}
		}
	}
}

func TestMeshKilnFlagsAndFinishes(t *testing.T) {
	dir := t.TempDir()

	// Verify all finishes succeed and plain-text output works.
	for _, finish := range []string{"brick", "clay", "stone", "steel", "weathered"} {
		outPath := filepath.Join(dir, "finish-"+finish+".glb")
		var stdout, stderr bytes.Buffer
		if code := Run([]string{
			"gen", "mesh", "kiln",
			"-preset", "beehive",
			"-finish", finish,
			"-out", outPath,
		}, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("finish %s exit %d, stderr=%s", finish, code, stderr.String())
		}
		if !strings.Contains(stdout.String(), "finish="+finish) {
			t.Fatalf("plain output missing finish=%s: %q", finish, stdout.String())
		}
	}

	// Verify -glow=false removes kiln_ember and -pots=0 removes kiln_terracotta.
	_, repOff, err := mklnBuild(mklnOptions{
		Preset:  "beehive",
		Scale:   1.0,
		Glow:    false,
		Pots:    0,
		Chimney: 1.0,
		Finish:  "clay",
		Seed:    3,
	})
	if err != nil {
		t.Fatalf("mklnBuild off: %v", err)
	}
	if slices.Contains(repOff.Materials, "kiln_ember") {
		t.Fatalf("did not expect kiln_ember when glow=false: %v", repOff.Materials)
	}
	if slices.Contains(repOff.Materials, "kiln_terracotta") {
		t.Fatalf("did not expect kiln_terracotta when pots=0: %v", repOff.Materials)
	}

	// Verify -pots=8 adds more triangles than -pots=2.
	_, repPots2, err := mklnBuild(mklnOptions{Preset: "brickoven", Scale: 1, Glow: true, Pots: 2, Chimney: 1, Finish: "stone", Seed: 5})
	if err != nil {
		t.Fatalf("mklnBuild pots=2: %v", err)
	}
	_, repPots8, err := mklnBuild(mklnOptions{Preset: "brickoven", Scale: 1, Glow: true, Pots: 8, Chimney: 1, Finish: "stone", Seed: 5})
	if err != nil {
		t.Fatalf("mklnBuild pots=8: %v", err)
	}
	if repPots8.Triangles <= repPots2.Triangles {
		t.Fatalf("expected pots=8 tris (%d) > pots=2 tris (%d)", repPots8.Triangles, repPots2.Triangles)
	}

	// Verify -chimney multiplier changes total height.
	_, repShort, err := mklnBuild(mklnOptions{Preset: "bottle", Scale: 1, Glow: true, Pots: 2, Chimney: 0.5, Finish: "brick", Seed: 1})
	if err != nil {
		t.Fatalf("mklnBuild chimney=0.5: %v", err)
	}
	_, repTall, err := mklnBuild(mklnOptions{Preset: "bottle", Scale: 1, Glow: true, Pots: 2, Chimney: 2.0, Finish: "brick", Seed: 1})
	if err != nil {
		t.Fatalf("mklnBuild chimney=2.0: %v", err)
	}
	if repTall.BoundsMax[1] <= repShort.BoundsMax[1]+2.0 {
		t.Fatalf("expected chimney=2.0 height (%.2f) significantly taller than 0.5 (%.2f)", repTall.BoundsMax[1], repShort.BoundsMax[1])
	}

	// Verify -scale doubles height while staying grounded on y=0.
	_, repS1, err := mklnBuild(mklnOptions{Preset: "rotary", Scale: 1.0, Glow: true, Pots: 2, Chimney: 1.0, Finish: "steel", Seed: 9})
	if err != nil {
		t.Fatalf("mklnBuild scale=1: %v", err)
	}
	_, repS2, err := mklnBuild(mklnOptions{Preset: "rotary", Scale: 2.0, Glow: true, Pots: 2, Chimney: 1.0, Finish: "steel", Seed: 9})
	if err != nil {
		t.Fatalf("mklnBuild scale=2: %v", err)
	}
	if math.Abs(repS2.BoundsMin[1]) > 1e-4 {
		t.Fatalf("scaled mesh not grounded: minY=%v", repS2.BoundsMin[1])
	}
	if math.Abs(repS2.BoundsMax[1]-repS1.BoundsMax[1]*2.0) > 1e-3 {
		t.Fatalf("expected 2x height: s1=%.4f s2=%.4f", repS1.BoundsMax[1], repS2.BoundsMax[1])
	}
}

func TestMeshKilnDeterminism(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")

	opts := mklnOptions{
		Preset:  "anagama",
		Scale:   1.1,
		Glow:    true,
		Pots:    5,
		Chimney: 1.4,
		Finish:  "clay",
		Seed:    1337,
	}
	if _, err := mklnWriteGLB(outA, opts); err != nil {
		t.Fatalf("write A: %v", err)
	}
	if _, err := mklnWriteGLB(outB, opts); err != nil {
		t.Fatalf("write B: %v", err)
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
		t.Fatalf("expected deterministic byte-identical GLB output")
	}
}

func TestMeshKilnCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "kiln"},
		{"gen", "mesh", "kiln", "extra.glb", "-out", outPath},
		{"gen", "mesh", "kiln", "-preset", "unknown", "-out", outPath},
		{"gen", "mesh", "kiln", "-finish", "plastic", "-out", outPath},
		{"gen", "mesh", "kiln", "-scale", "0", "-out", outPath},
		{"gen", "mesh", "kiln", "-scale", "-1.5", "-out", outPath},
		{"gen", "mesh", "kiln", "-pots", "-1", "-out", outPath},
		{"gen", "mesh", "kiln", "-pots", "9", "-out", outPath},
		{"gen", "mesh", "kiln", "-chimney", "0.4", "-out", outPath},
		{"gen", "mesh", "kiln", "-chimney", "2.1", "-out", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
