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

func TestMeshPilloryAllPresetsAndValidity(t *testing.T) {
	presets := []struct {
		name         string
		wantOpen     bool
		wantFinish   string
		minMaterials int
	}{
		{"standing", false, "oak", 3},
		{"stocks", false, "oak", 3},
		{"double", false, "darkwood", 3},
		{"platform", false, "oak", 5},
		{"dungeon", false, "iron", 3},
		{"weathered", true, "weathered", 5},
	}

	dir := t.TempDir()
	for _, tc := range presets {
		t.Run(tc.name, func(t *testing.T) {
			out := filepath.Join(dir, tc.name+".glb")
			var stdout, stderr bytes.Buffer
			if code := Run([]string{
				"gen", "mesh", "pillory",
				"-preset", tc.name,
				"-json",
				"-out", out,
			}, nil, &stdout, &stderr); code != ExitOK {
				t.Fatalf("meshpillory %s exit %d, stderr=%s stdout=%s", tc.name, code, stderr.String(), stdout.String())
			}

			var doc mplrPilloryResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != out ||
				doc.Preset != tc.name || doc.Finish != tc.wantFinish || doc.Open != tc.wantOpen ||
				!doc.Padlock || doc.Vertices <= 0 || doc.Triangles <= 0 || doc.Bytes <= 0 {
				t.Fatalf("unexpected doc for %s: %+v", tc.name, doc)
			}
			if doc.Submeshes < tc.minMaterials {
				t.Fatalf("%s: expected at least %d submeshes, got %d (%v)", tc.name, tc.minMaterials, doc.Submeshes, doc.Materials)
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-4 {
				t.Fatalf("%s: not grounded at Y=0: boundsMin=%v", tc.name, doc.BoundsMin)
			}
			if doc.BoundsMax[1] <= 0.5 {
				t.Fatalf("%s: unexpectedly short boundsMax=%v", tc.name, doc.BoundsMax)
			}

			data, err := os.ReadFile(out)
			if err != nil {
				t.Fatalf("read %s: %v", out, err)
			}
			g, err := gltf.Load(data, nil)
			if err != nil {
				t.Fatalf("gltf.Load(%s) failed: %v", tc.name, err)
			}
			if len(g.Materials) < tc.minMaterials {
				t.Fatalf("%s: expected >= %d GLB materials, got %d", tc.name, tc.minMaterials, len(g.Materials))
			}

			// Verify mesh geometry validity (finite positions, unit normals, valid indices).
			built, _, err := mplrBuild(mplrOptions{Preset: tc.name, Scale: 1.0, Padlock: true, Seed: 1})
			if err != nil {
				t.Fatalf("mplrBuild(%s): %v", tc.name, err)
			}
			for _, dr := range built.Drawables {
				for _, p := range dr.Parts {
					nVerts := uint32(len(p.Mesh.Positions))
					if len(p.Mesh.Normals) != int(nVerts) || len(p.Mesh.UVs) != int(nVerts) {
						t.Fatalf("%s part %s: attribute length mismatch", tc.name, p.Material.Name)
					}
					if len(p.Mesh.Indices) == 0 || len(p.Mesh.Indices)%3 != 0 {
						t.Fatalf("%s part %s: invalid index count %d", tc.name, p.Material.Name, len(p.Mesh.Indices))
					}
					for _, pos := range p.Mesh.Positions {
						if math.IsNaN(float64(pos.X)) || math.IsNaN(float64(pos.Y)) || math.IsNaN(float64(pos.Z)) ||
							math.IsInf(float64(pos.X), 0) || math.IsInf(float64(pos.Y), 0) || math.IsInf(float64(pos.Z), 0) {
							t.Fatalf("%s part %s: non-finite vertex %v", tc.name, p.Material.Name, pos)
						}
					}
					for _, n := range p.Mesh.Normals {
						l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
						if math.Abs(l-1.0) > 1e-3 {
							t.Fatalf("%s part %s: non-unit normal %v (len=%f)", tc.name, p.Material.Name, n, l)
						}
					}
					for _, idx := range p.Mesh.Indices {
						if idx >= nVerts {
							t.Fatalf("%s part %s: out-of-bounds index %d >= %d", tc.name, p.Material.Name, idx, nVerts)
						}
					}
				}
			}
		})
	}
}

func TestMeshPilloryFlagsAndDeterminism(t *testing.T) {
	dir := t.TempDir()

	// Determinism: two runs with identical flags produce identical GLB bytes.
	outA := filepath.Join(dir, "det_a.glb")
	outB := filepath.Join(dir, "det_b.glb")
	for _, out := range []string{outA, outB} {
		var stdout, stderr bytes.Buffer
		if code := Run([]string{
			"gen", "mesh", "pillory",
			"-preset", "standing",
			"-finish", "darkwood",
			"-scale", "1.25",
			"-open=true",
			"-padlock=true",
			"-seed", "42",
			"-out", out,
		}, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("meshpillory deterministic run failed (%d): %s", code, stderr.String())
		}
		if !strings.Contains(stdout.String(), "preset=standing") ||
			!strings.Contains(stdout.String(), "finish=darkwood") ||
			!strings.Contains(stdout.String(), "open=true") ||
			!strings.Contains(stdout.String(), "padlock=true") {
			t.Fatalf("unexpected plain stdout: %q", stdout.String())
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
		t.Fatalf("expected byte-identical deterministic GLB output (%d vs %d bytes)", len(bytesA), len(bytesB))
	}

	// Open vs closed changes upper bounds height on standing pillory.
	_, closedRep, err := mplrBuild(mplrOptions{Preset: "standing", Scale: 1.0, Open: false, OpenExplicit: true, Padlock: true, Seed: 7})
	if err != nil {
		t.Fatalf("build closed: %v", err)
	}
	_, openRep, err := mplrBuild(mplrOptions{Preset: "standing", Scale: 1.0, Open: true, OpenExplicit: true, Padlock: true, Seed: 7})
	if err != nil {
		t.Fatalf("build open: %v", err)
	}
	if openRep.BoundsMax[1] <= closedRep.BoundsMax[1]+0.05 {
		t.Fatalf("expected open yoke to raise boundsMax.Y (closed=%v, open=%v)", closedRep.BoundsMax, openRep.BoundsMax)
	}

	// Padlock=false reduces vertex/triangle count compared to padlock=true.
	_, noLockRep, err := mplrBuild(mplrOptions{Preset: "standing", Scale: 1.0, Open: false, OpenExplicit: true, Padlock: false, Seed: 7})
	if err != nil {
		t.Fatalf("build no padlock: %v", err)
	}
	if noLockRep.Triangles >= closedRep.Triangles {
		t.Fatalf("expected -padlock=false to have fewer triangles (%d vs %d)", noLockRep.Triangles, closedRep.Triangles)
	}

	// Scale doubles height cleanly while staying grounded at Y=0.
	_, scaledRep, err := mplrBuild(mplrOptions{Preset: "stocks", Scale: 2.0, Padlock: true, Seed: 1})
	if err != nil {
		t.Fatalf("build scaled: %v", err)
	}
	_, unitRep, err := mplrBuild(mplrOptions{Preset: "stocks", Scale: 1.0, Padlock: true, Seed: 1})
	if err != nil {
		t.Fatalf("build unit: %v", err)
	}
	if math.Abs(scaledRep.BoundsMin[1]) > 1e-4 {
		t.Fatalf("scaled stocks not grounded: %v", scaledRep.BoundsMin)
	}
	if math.Abs(scaledRep.BoundsMax[1]-unitRep.BoundsMax[1]*2.0) > 1e-3 {
		t.Fatalf("scale=2 did not double height: unit=%.4f scaled=%.4f", unitRep.BoundsMax[1], scaledRep.BoundsMax[1])
	}

	// Explicit -open=false overrides weathered preset default open=true.
	outClosedWeathered := filepath.Join(dir, "weathered_closed.glb")
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "pillory",
		"-preset", "weathered",
		"-open=false",
		"-finish", "iron",
		"-json",
		"-out", outClosedWeathered,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("weathered closed failed (%d): %s", code, stderr.String())
	}
	var doc mplrPilloryResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal weathered closed: %v", err)
	}
	if doc.Open || doc.Finish != "iron" {
		t.Fatalf("expected open=false finish=iron, got %+v", doc)
	}
}

func TestMeshPilloryCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "err.glb")

	cases := []struct {
		name string
		args []string
	}{
		{"missing -out", []string{"gen", "mesh", "pillory"}},
		{"extra positional arg", []string{"gen", "mesh", "pillory", "-out", out, "extra"}},
		{"bad preset", []string{"gen", "mesh", "pillory", "-preset", "guillotine", "-out", out}},
		{"bad finish", []string{"gen", "mesh", "pillory", "-finish", "plastic", "-out", out}},
		{"scale zero", []string{"gen", "mesh", "pillory", "-scale", "0", "-out", out}},
		{"scale negative", []string{"gen", "mesh", "pillory", "-scale", "-1", "-out", out}},
		{"scale too large", []string{"gen", "mesh", "pillory", "-scale", "20", "-out", out}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			if code := Run(tc.args, nil, &stdout, &stderr); code != ExitUsage {
				t.Fatalf("%s: got exit %d, want ExitUsage (%d); stderr=%s", tc.name, code, ExitUsage, stderr.String())
			}
		})
	}
}
