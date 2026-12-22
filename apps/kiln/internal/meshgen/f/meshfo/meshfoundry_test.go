package meshfo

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

func TestMeshFoundryPresetsAndGeometryValidity(t *testing.T) {
	presets := []string{"ladle", "smelter", "ingot", "arc", "dwarven", "crucible"}
	for _, preset := range presets {
		t.Run(preset, func(t *testing.T) {
			opts := mfndOptions{
				Preset: preset,
				Scale:  1.0,
				Molten: true,
				Ingots: 4,
				Finish: "iron",
				Seed:   42,
			}
			built, rep, err := mfndBuild(opts)
			if err != nil {
				t.Fatalf("mfndBuild(%s): %v", preset, err)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 || rep.Submeshes < 4 {
				t.Fatalf("preset %s produced insufficient geometry: %+v", preset, rep)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-4 {
				t.Fatalf("preset %s not grounded at y=0: minY=%v", preset, rep.BoundsMin[1])
			}
			if rep.BoundsMax[1] <= 0.5 {
				t.Fatalf("preset %s height too small: maxY=%v", preset, rep.BoundsMax[1])
			}

			for _, d := range built.Drawables {
				for pi, p := range d.Parts {
					nVerts := len(p.Mesh.Positions)
					if nVerts == 0 || len(p.Mesh.Indices) == 0 || len(p.Mesh.Indices)%3 != 0 {
						t.Fatalf("preset %s part %d invalid vertex/index counts: verts=%d indices=%d", preset, pi, nVerts, len(p.Mesh.Indices))
					}
					if len(p.Mesh.Normals) != nVerts || len(p.Mesh.UVs) != nVerts {
						t.Fatalf("preset %s part %d mismatched attribute counts", preset, pi)
					}
					for vi, pos := range p.Mesh.Positions {
						if math.IsNaN(float64(pos.X)) || math.IsNaN(float64(pos.Y)) || math.IsNaN(float64(pos.Z)) ||
							math.IsInf(float64(pos.X), 0) || math.IsInf(float64(pos.Y), 0) || math.IsInf(float64(pos.Z), 0) {
							t.Fatalf("preset %s part %d vert %d non-finite position: %+v", preset, pi, vi, pos)
						}
						n := p.Mesh.Normals[vi]
						nl := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
						if math.IsNaN(nl) || math.Abs(nl-1.0) > 1e-3 {
							t.Fatalf("preset %s part %d vert %d non-unit normal: %+v (len=%v)", preset, pi, vi, n, nl)
						}
					}
					for ii, idx := range p.Mesh.Indices {
						if int(idx) >= nVerts {
							t.Fatalf("preset %s part %d index[%d]=%d out of range [0,%d)", preset, pi, ii, idx, nVerts)
						}
					}
				}
			}
		})
	}
}

func TestMeshFoundryFlagsAndDeterminism(t *testing.T) {
	dir := t.TempDir()

	// Determinism check: identical runs produce byte-identical GLBs.
	outA := filepath.Join(dir, "det_a.glb")
	outB := filepath.Join(dir, "det_b.glb")
	opts := mfndOptions{
		Preset: "dwarven",
		Scale:  1.25,
		Molten: true,
		Ingots: 6,
		Finish: "dwarven",
		Seed:   99,
	}
	if _, err := mfndWriteGLB(outA, opts); err != nil {
		t.Fatalf("write A: %v", err)
	}
	if _, err := mfndWriteGLB(outB, opts); err != nil {
		t.Fatalf("write B: %v", err)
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
		t.Fatalf("non-deterministic GLB output: len(A)=%d len(B)=%d", len(bytesA), len(bytesB))
	}

	// -molten=false omits foundry_molten, -ingots=0 omits foundry_ingot.
	_, repNoMolten, err := mfndBuild(mfndOptions{
		Preset: "ladle",
		Scale:  1.0,
		Molten: false,
		Ingots: 0,
		Finish: "rusted",
		Seed:   7,
	})
	if err != nil {
		t.Fatalf("build no molten/ingots: %v", err)
	}
	for _, m := range repNoMolten.Materials {
		if m == "foundry_molten" || m == "foundry_ingot" {
			t.Fatalf("expected molten and ingot materials omitted, got %v", repNoMolten.Materials)
		}
	}

	// -ingots=12 adds geometry compared to -ingots=0.
	_, repMaxIngots, err := mfndBuild(mfndOptions{
		Preset: "ladle",
		Scale:  1.0,
		Molten: false,
		Ingots: 12,
		Finish: "industrial",
		Seed:   7,
	})
	if err != nil {
		t.Fatalf("build max ingots: %v", err)
	}
	if repMaxIngots.Triangles <= repNoMolten.Triangles {
		t.Fatalf("expected more triangles with 12 ingots (%d) than 0 (%d)", repMaxIngots.Triangles, repNoMolten.Triangles)
	}

	// -scale scales bounding height proportionally and keeps y=0 grounding.
	_, rep1x, err := mfndBuild(mfndOptions{Preset: "arc", Scale: 1.0, Molten: true, Ingots: 3, Finish: "iron", Seed: 1})
	if err != nil {
		t.Fatalf("build 1x: %v", err)
	}
	_, rep2x, err := mfndBuild(mfndOptions{Preset: "arc", Scale: 2.5, Molten: true, Ingots: 3, Finish: "brick", Seed: 1})
	if err != nil {
		t.Fatalf("build 2.5x: %v", err)
	}
	if math.Abs(rep2x.BoundsMin[1]) > 1e-4 {
		t.Fatalf("scaled mesh not grounded: minY=%v", rep2x.BoundsMin[1])
	}
	wantH := rep1x.BoundsMax[1] * 2.5
	if math.Abs(rep2x.BoundsMax[1]-wantH) > 1e-3 {
		t.Fatalf("scaled height=%v, want %v", rep2x.BoundsMax[1], wantH)
	}
}

func TestMeshFoundryCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outLadle := filepath.Join(dir, "ladle.glb")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "foundry",
		"-preset", "ladle",
		"-scale", "1.5",
		"-molten=true",
		"-ingots", "6",
		"-finish", "industrial",
		"-seed", "11",
		"-json",
		"-out", outLadle,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshfoundry ladle exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mfndResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outLadle ||
		doc.Preset != "ladle" || doc.Finish != "industrial" || !doc.Molten ||
		doc.Ingots != 6 || doc.Vertices <= 0 || doc.Triangles <= 0 || doc.Submeshes < 5 {
		t.Fatalf("unexpected doc: %+v", doc)
	}

	data, err := os.ReadFile(outLadle)
	if err != nil {
		t.Fatalf("read glb: %v", err)
	}
	g, err := gltf.Load(data, nil)
	if err != nil {
		t.Fatalf("gltf.Load failed: %v", err)
	}
	if len(g.Materials) != doc.Submeshes {
		t.Fatalf("expected %d materials in GLB, got %d", doc.Submeshes, len(g.Materials))
	}

	// Plain text run for crucible preset.
	outCrucible := filepath.Join(dir, "crucible.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "foundry",
		"-preset", "crucible",
		"-finish", "brick",
		"-ingots", "3",
		"-out", outCrucible,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshfoundry crucible exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outCrucible) || !strings.Contains(stdout.String(), "preset=crucible") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshFoundryCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "foundry"},
		{"gen", "mesh", "foundry", "extra.glb", "-out", outPath},
		{"gen", "mesh", "foundry", "-preset", "unknown", "-out", outPath},
		{"gen", "mesh", "foundry", "-scale", "0", "-out", outPath},
		{"gen", "mesh", "foundry", "-scale", "-1.5", "-out", outPath},
		{"gen", "mesh", "foundry", "-scale", "101", "-out", outPath},
		{"gen", "mesh", "foundry", "-ingots", "-1", "-out", outPath},
		{"gen", "mesh", "foundry", "-ingots", "13", "-out", outPath},
		{"gen", "mesh", "foundry", "-finish", "plastic", "-out", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
