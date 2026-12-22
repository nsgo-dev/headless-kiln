package meshsy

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

func TestMeshSynthAllPresets(t *testing.T) {
	presets := []string{"analog", "modular", "stage", "keytar", "groovebox", "cyber"}
	dir := t.TempDir()

	for _, preset := range presets {
		t.Run(preset, func(t *testing.T) {
			outPath := filepath.Join(dir, preset+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "mesh", "synth",
				"-preset", preset,
				"-octaves", "3",
				"-stand=true",
				"-lit=true",
				"-cables=true",
				"-seed", "42",
				"-json",
				"-out", outPath,
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("meshsynth %s exit %d, stderr=%s stdout=%s", preset, code, stderr.String(), stdout.String())
			}

			var doc msynResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != outPath ||
				doc.Preset != preset || doc.Vertices <= 0 || doc.Triangles <= 0 || doc.Submeshes < 5 {
				t.Fatalf("unexpected doc for %s: %+v", preset, doc)
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-4 {
				t.Fatalf("preset %s not grounded at y=0: boundsMin=%v", preset, doc.BoundsMin)
			}
			if doc.BoundsMax[1] <= doc.BoundsMin[1] {
				t.Fatalf("preset %s has degenerate Y bounds: min=%v max=%v", preset, doc.BoundsMin, doc.BoundsMax)
			}

			data, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read glb: %v", err)
			}
			g, err := gltf.Load(data, nil)
			if err != nil {
				t.Fatalf("gltf.Load(%s) failed: %v", preset, err)
			}
			if len(g.Materials) < 5 {
				t.Fatalf("preset %s: expected at least 5 materials, got %d", preset, len(g.Materials))
			}
		})
	}
}

func TestMeshSynthFlagsAndFinishes(t *testing.T) {
	finishes := []string{"walnut", "black", "silver", "retro", "cyber"}
	for _, finish := range finishes {
		built, rep, err := msynBuild(msynOptions{
			Preset:  "analog",
			Finish:  finish,
			Scale:   1.25,
			Octaves: 4,
			Stand:   true,
			Lit:     true,
			Cables:  true,
			Seed:    7,
		})
		if err != nil {
			t.Fatalf("msynBuild finish=%s: %v", finish, err)
		}
		if rep.Vertices <= 0 || rep.Triangles <= 0 || rep.Submeshes < 7 {
			t.Fatalf("finish=%s unexpected report: %+v", finish, rep)
		}
		// Validate every vertex and index across all parts.
		for _, dr := range built.Drawables {
			for _, p := range dr.Parts {
				nVerts := len(p.Mesh.Positions)
				if len(p.Mesh.Normals) != nVerts || len(p.Mesh.UVs) != nVerts {
					t.Fatalf("finish=%s part %s attribute length mismatch", finish, p.Material.Name)
				}
				if len(p.Mesh.Indices) == 0 || len(p.Mesh.Indices)%3 != 0 {
					t.Fatalf("finish=%s part %s invalid index count %d", finish, p.Material.Name, len(p.Mesh.Indices))
				}
				for _, idx := range p.Mesh.Indices {
					if int(idx) >= nVerts {
						t.Fatalf("finish=%s part %s index %d out of range (%d)", finish, p.Material.Name, idx, nVerts)
					}
				}
				for i, v := range p.Mesh.Positions {
					if math.IsNaN(float64(v.X)) || math.IsNaN(float64(v.Y)) || math.IsNaN(float64(v.Z)) ||
						math.IsInf(float64(v.X), 0) || math.IsInf(float64(v.Y), 0) || math.IsInf(float64(v.Z), 0) {
						t.Fatalf("finish=%s part %s non-finite vertex %d: %v", finish, p.Material.Name, i, v)
					}
				}
			}
		}
	}

	// Verify -stand=false, -lit=false, -cables=false reduce geometry cleanly.
	_, repFull, err := msynBuild(msynOptions{
		Preset: "modular", Finish: "walnut", Scale: 1, Octaves: 3, Stand: true, Lit: true, Cables: true, Seed: 3,
	})
	if err != nil {
		t.Fatalf("modular full: %v", err)
	}
	_, repMinimal, err := msynBuild(msynOptions{
		Preset: "modular", Finish: "walnut", Scale: 1, Octaves: 3, Stand: false, Lit: false, Cables: false, Seed: 3,
	})
	if err != nil {
		t.Fatalf("modular minimal: %v", err)
	}
	if repMinimal.Triangles >= repFull.Triangles {
		t.Fatalf("expected minimal modular (%d tris) < full modular (%d tris)", repMinimal.Triangles, repFull.Triangles)
	}

	// Verify -octaves changes width and triangle count.
	_, repOct2, err := msynBuild(msynOptions{
		Preset: "analog", Finish: "walnut", Scale: 1, Octaves: 2, Stand: false, Lit: true, Cables: false, Seed: 1,
	})
	if err != nil {
		t.Fatalf("analog oct=2: %v", err)
	}
	_, repOct5, err := msynBuild(msynOptions{
		Preset: "analog", Finish: "walnut", Scale: 1, Octaves: 5, Stand: false, Lit: true, Cables: false, Seed: 1,
	})
	if err != nil {
		t.Fatalf("analog oct=5: %v", err)
	}
	w2 := repOct2.BoundsMax[0] - repOct2.BoundsMin[0]
	w5 := repOct5.BoundsMax[0] - repOct5.BoundsMin[0]
	if w5 <= w2 || repOct5.Triangles <= repOct2.Triangles {
		t.Fatalf("expected 5 octaves (w=%.3f, tris=%d) > 2 octaves (w=%.3f, tris=%d)", w5, repOct5.Triangles, w2, repOct2.Triangles)
	}
}

func TestMeshSynthDeterminism(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")

	opts := msynOptions{
		Preset:  "modular",
		Finish:  "retro",
		Scale:   1.0,
		Octaves: 3,
		Stand:   true,
		Lit:     true,
		Cables:  true,
		Seed:    99,
	}
	if _, err := msynWriteGLB(outA, opts); err != nil {
		t.Fatalf("write a: %v", err)
	}
	if _, err := msynWriteGLB(outB, opts); err != nil {
		t.Fatalf("write b: %v", err)
	}

	aBytes, err := os.ReadFile(outA)
	if err != nil {
		t.Fatalf("read a: %v", err)
	}
	bBytes, err := os.ReadFile(outB)
	if err != nil {
		t.Fatalf("read b: %v", err)
	}
	if !bytes.Equal(aBytes, bBytes) {
		t.Fatalf("meshsynth output is non-deterministic: %d vs %d bytes", len(aBytes), len(bBytes))
	}
}

func TestMeshSynthCLIPlainAndUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "cyber.glb")

	// Plain text run.
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "synth",
		"-preset", "cyber",
		"-finish", "cyber",
		"-octaves", "4",
		"-stand=false",
		"-out", outPath,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("plain run exit %d, stderr=%s", code, stderr.String())
	}
	outStr := stdout.String()
	if !strings.Contains(outStr, outPath) || !strings.Contains(outStr, "preset=cyber") || !strings.Contains(outStr, "finish=cyber") {
		t.Fatalf("unexpected plain stdout: %q", outStr)
	}

	// Usage errors.
	cases := [][]string{
		{"gen", "mesh", "synth"},
		{"gen", "mesh", "synth", "extra.glb", "-out", outPath},
		{"gen", "mesh", "synth", "-preset", "unknown", "-out", outPath},
		{"gen", "mesh", "synth", "-finish", "marble", "-out", outPath},
		{"gen", "mesh", "synth", "-scale", "0", "-out", outPath},
		{"gen", "mesh", "synth", "-scale", "-1", "-out", outPath},
		{"gen", "mesh", "synth", "-octaves", "1", "-out", outPath},
		{"gen", "mesh", "synth", "-octaves", "6", "-out", outPath},
	}
	for _, args := range cases {
		stdout.Reset()
		stderr.Reset()
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
