package meshbo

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

func TestMeshBombAllPresetsAndValidity(t *testing.T) {
	dir := t.TempDir()
	presets := []string{"cartoon", "aerial", "c4", "dynamite", "depthcharge", "scifi"}

	for _, preset := range presets {
		t.Run(preset, func(t *testing.T) {
			outPath := filepath.Join(dir, preset+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "mesh", "bomb",
				"-preset", preset,
				"-spark=true",
				"-stand=true",
				"-seed", "42",
				"-json",
				"-out", outPath,
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("meshbomb %s exit %d: stderr=%s stdout=%s", preset, code, stderr.String(), stdout.String())
			}

			var doc mbmbResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != outPath || doc.Preset != preset {
				t.Fatalf("unexpected doc header: %+v", doc)
			}
			if doc.Vertices <= 0 || doc.Triangles <= 0 || doc.Submeshes < 4 || doc.Materials < 4 {
				t.Fatalf("unexpected mesh stats for %s: verts=%d tris=%d submeshes=%d mats=%d",
					preset, doc.Vertices, doc.Triangles, doc.Submeshes, doc.Materials)
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-4 {
				t.Fatalf("preset %s not grounded on y=0: boundsMin=%v", preset, doc.BoundsMin)
			}
			if doc.BoundsMax[1] <= 0.05 {
				t.Fatalf("preset %s height too small: boundsMax=%v", preset, doc.BoundsMax)
			}

			// Verify mesh geometry and GLB decoding.
			built, _, err := mbmbBuild(mbmbOptions{
				Preset: preset,
				Scale:  1.0,
				Spark:  true,
				Stand:  true,
				Sticks: 7,
				Seed:   42,
			})
			if err != nil {
				t.Fatalf("mbmbBuild %s: %v", preset, err)
			}
			for _, d := range built.Drawables {
				for _, p := range d.Parts {
					nVerts := uint32(len(p.Mesh.Positions))
					if nVerts == 0 || len(p.Mesh.Indices) == 0 || len(p.Mesh.Indices)%3 != 0 {
						t.Fatalf("preset %s part %d invalid counts: verts=%d indices=%d", preset, p.MeshID, nVerts, len(p.Mesh.Indices))
					}
					if len(p.Mesh.Normals) != int(nVerts) || len(p.Mesh.UVs) != int(nVerts) {
						t.Fatalf("preset %s part %d mismatched attribute lengths", preset, p.MeshID)
					}
					for _, pos := range p.Mesh.Positions {
						if math.IsNaN(float64(pos.X)) || math.IsNaN(float64(pos.Y)) || math.IsNaN(float64(pos.Z)) ||
							math.IsInf(float64(pos.X), 0) || math.IsInf(float64(pos.Y), 0) || math.IsInf(float64(pos.Z), 0) {
							t.Fatalf("preset %s has non-finite position: %v", preset, pos)
						}
					}
					for _, idx := range p.Mesh.Indices {
						if idx >= nVerts {
							t.Fatalf("preset %s index %d out of range [0,%d)", preset, idx, nVerts)
						}
					}
				}
			}

			data, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read glb: %v", err)
			}
			g, err := gltf.Load(data, nil)
			if err != nil {
				t.Fatalf("gltf.Load %s: %v", preset, err)
			}
			if len(g.Materials) != doc.Materials {
				t.Fatalf("preset %s: glTF materials %d != report %d", preset, len(g.Materials), doc.Materials)
			}
		})
	}
}

func TestMeshBombFlagsAndDeterminism(t *testing.T) {
	dir := t.TempDir()

	// Determinism check: identical flags and seed produce byte-identical GLB.
	outA := filepath.Join(dir, "det_a.glb")
	outB := filepath.Join(dir, "det_b.glb")
	for _, p := range []string{outA, outB} {
		var stdout, stderr bytes.Buffer
		if code := Run([]string{
			"gen", "mesh", "bomb", "-preset", "cartoon", "-seed", "99", "-scale", "1.25", "-finish", "olive", "-out", p,
		}, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("meshbomb determinism run exit %d: %s", code, stderr.String())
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
		t.Fatalf("expected byte-identical deterministic GLB outputs")
	}

	// Scale check: -scale 2.0 doubles height compared to -scale 1.0.
	_, rep1, err := mbmbBuild(mbmbOptions{Preset: "aerial", Scale: 1.0, Spark: true, Stand: true, Sticks: 7, Seed: 1})
	if err != nil {
		t.Fatalf("build scale 1: %v", err)
	}
	_, rep2, err := mbmbBuild(mbmbOptions{Preset: "aerial", Scale: 2.0, Spark: true, Stand: true, Sticks: 7, Seed: 1})
	if err != nil {
		t.Fatalf("build scale 2: %v", err)
	}
	if math.Abs(rep2.BoundsMax[1]-rep1.BoundsMax[1]*2.0) > 1e-3 {
		t.Fatalf("expected scaled height %.4f, got %.4f", rep1.BoundsMax[1]*2.0, rep2.BoundsMax[1])
	}

	// Spark and stand toggles reduce submesh/material count cleanly.
	_, repOn, err := mbmbBuild(mbmbOptions{Preset: "cartoon", Scale: 1.0, Spark: true, Stand: true, Sticks: 7, Seed: 1})
	if err != nil {
		t.Fatalf("build on: %v", err)
	}
	_, repOff, err := mbmbBuild(mbmbOptions{Preset: "cartoon", Scale: 1.0, Spark: false, Stand: false, Sticks: 7, Seed: 1})
	if err != nil {
		t.Fatalf("build off: %v", err)
	}
	if repOff.Materials >= repOn.Materials {
		t.Fatalf("expected fewer materials with -spark=false -stand=false: off=%d on=%d", repOff.Materials, repOn.Materials)
	}
	if math.Abs(repOff.BoundsMin[1]) > 1e-4 {
		t.Fatalf("expected grounded y=0 with -stand=false: boundsMin=%v", repOff.BoundsMin)
	}

	// Dynamite -sticks 3..9 increases vertex count monotonically for 3 vs 7 vs 9.
	_, rep3, err := mbmbBuild(mbmbOptions{Preset: "dynamite", Scale: 1.0, Spark: true, Stand: false, Sticks: 3, Seed: 1})
	if err != nil {
		t.Fatalf("build sticks 3: %v", err)
	}
	_, rep7, err := mbmbBuild(mbmbOptions{Preset: "dynamite", Scale: 1.0, Spark: true, Stand: false, Sticks: 7, Seed: 1})
	if err != nil {
		t.Fatalf("build sticks 7: %v", err)
	}
	_, rep9, err := mbmbBuild(mbmbOptions{Preset: "dynamite", Scale: 1.0, Spark: true, Stand: false, Sticks: 9, Seed: 1})
	if err != nil {
		t.Fatalf("build sticks 9: %v", err)
	}
	if !(rep3.Vertices < rep7.Vertices && rep7.Vertices < rep9.Vertices) {
		t.Fatalf("expected increasing vertices for sticks 3/7/9, got %d/%d/%d", rep3.Vertices, rep7.Vertices, rep9.Vertices)
	}

	// Finish override check across all valid finishes + plain text stdout check.
	for _, fin := range []string{"iron", "olive", "tactical", "red", "scifi"} {
		outF := filepath.Join(dir, "fin_"+fin+".glb")
		var stdout, stderr bytes.Buffer
		if code := Run([]string{
			"gen", "mesh", "bomb", "-preset", "c4", "-finish", fin, "-spark=false", "-stand=false", "-out", outF,
		}, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("meshbomb finish %s exit %d: %s", fin, code, stderr.String())
		}
		if !strings.Contains(stdout.String(), "finish="+fin) || !strings.Contains(stdout.String(), "preset=c4") {
			t.Fatalf("unexpected plain stdout for finish %s: %q", fin, stdout.String())
		}
	}
}

func TestMeshBombCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "bomb"},
		{"gen", "mesh", "bomb", "extra.glb", "-out", outPath},
		{"gen", "mesh", "bomb", "-preset", "unknown", "-out", outPath},
		{"gen", "mesh", "bomb", "-scale", "0", "-out", outPath},
		{"gen", "mesh", "bomb", "-scale", "-1.5", "-out", outPath},
		{"gen", "mesh", "bomb", "-sticks", "2", "-out", outPath},
		{"gen", "mesh", "bomb", "-sticks", "10", "-out", outPath},
		{"gen", "mesh", "bomb", "-finish", "gold", "-out", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
