package meshgr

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

func TestMeshGrillAllPresets(t *testing.T) {
	presets := []string{
		mgrlPresetKettle,
		mgrlPresetGas,
		mgrlPresetSmoker,
		mgrlPresetPark,
		mgrlPresetHibachi,
		mgrlPresetBrick,
	}

	dir := t.TempDir()
	for _, preset := range presets {
		t.Run(preset, func(t *testing.T) {
			outPath := filepath.Join(dir, preset+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "mesh", "grill",
				"-preset", preset,
				"-open", "1",
				"-lit",
				"-tools",
				"-seed", "42",
				"-json",
				"-o", outPath,
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("gen mesh grill %s exit %d: stderr=%s stdout=%s", preset, code, stderr.String(), stdout.String())
			}

			var doc mgrlResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != outPath || doc.Preset != preset {
				t.Fatalf("unexpected doc: %+v", doc)
			}
			if doc.Vertices <= 0 || doc.Triangles <= 0 || doc.Submeshes < 4 {
				t.Fatalf("expected populated multi-material mesh, got verts=%d tris=%d submeshes=%d", doc.Vertices, doc.Triangles, doc.Submeshes)
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-4 {
				t.Fatalf("expected grounded bounds_min.Y=0, got %v", doc.BoundsMin)
			}
			if doc.BoundsMax[1] <= 0.15 {
				t.Fatalf("expected positive height, got bounds_max=%v", doc.BoundsMax)
			}

			data, err := os.ReadFile(outPath)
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
		})
	}
}

func TestMeshGrillFlagsAndMeshValidity(t *testing.T) {
	// Verify closed vs open, lit vs unlit, tools vs no-tools, scale, and colors.
	baseOpts := mgrlDefaultOptions()
	baseBuilt, baseRep, err := mgrlBuild(baseOpts)
	if err != nil {
		t.Fatalf("mgrlBuild base: %v", err)
	}

	// Validate all vertex positions, normals, and index bounds.
	for _, d := range baseBuilt.Drawables {
		for _, p := range d.Parts {
			nVerts := uint32(len(p.Mesh.Positions))
			if nVerts == 0 || len(p.Mesh.Indices) == 0 || len(p.Mesh.Indices)%3 != 0 {
				t.Fatalf("invalid part mesh: verts=%d indices=%d", nVerts, len(p.Mesh.Indices))
			}
			if len(p.Mesh.Normals) != len(p.Mesh.Positions) || len(p.Mesh.UVs) != len(p.Mesh.Positions) {
				t.Fatalf("mismatched attribute counts: pos=%d nrm=%d uv=%d", len(p.Mesh.Positions), len(p.Mesh.Normals), len(p.Mesh.UVs))
			}
			for _, v := range p.Mesh.Positions {
				if math.IsNaN(float64(v.X)) || math.IsNaN(float64(v.Y)) || math.IsNaN(float64(v.Z)) ||
					math.IsInf(float64(v.X), 0) || math.IsInf(float64(v.Y), 0) || math.IsInf(float64(v.Z), 0) {
					t.Fatalf("non-finite vertex position: %v", v)
				}
			}
			for _, n := range p.Mesh.Normals {
				l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
				if math.Abs(l-1.0) > 1e-3 {
					t.Fatalf("non-unit normal %v (len=%v)", n, l)
				}
			}
			for _, idx := range p.Mesh.Indices {
				if idx >= nVerts {
					t.Fatalf("index %d out of range [0, %d)", idx, nVerts)
				}
			}
		}
	}

	// -open should change the kettle's vertical extent (lid tilts back and higher).
	openOpts := baseOpts
	openOpts.Open = true
	_, openRep, err := mgrlBuild(openOpts)
	if err != nil {
		t.Fatalf("mgrlBuild open: %v", err)
	}
	if math.Abs(openRep.BoundsMax[1]-baseRep.BoundsMax[1]) < 0.02 {
		t.Fatalf("expected -open to change lid bounds_max.Y: closed=%.4f open=%.4f", baseRep.BoundsMax[1], openRep.BoundsMax[1])
	}

	// -lit=false removes emissive ember submesh.
	unlitOpts := baseOpts
	unlitOpts.Lit = false
	_, unlitRep, err := mgrlBuild(unlitOpts)
	if err != nil {
		t.Fatalf("mgrlBuild unlit: %v", err)
	}
	if unlitRep.Submeshes != baseRep.Submeshes-1 {
		t.Fatalf("expected -lit=false to drop 1 ember submesh: lit=%d unlit=%d", baseRep.Submeshes, unlitRep.Submeshes)
	}

	// -tools=false removes spatula/tongs geometry.
	noToolsOpts := baseOpts
	noToolsOpts.Tools = false
	_, noToolsRep, err := mgrlBuild(noToolsOpts)
	if err != nil {
		t.Fatalf("mgrlBuild no tools: %v", err)
	}
	if noToolsRep.Vertices >= baseRep.Vertices {
		t.Fatalf("expected -tools=false to reduce vertices: with=%d without=%d", baseRep.Vertices, noToolsRep.Vertices)
	}

	// -scale scales bounds proportionally.
	scaledOpts := baseOpts
	scaledOpts.Scale = 2.0
	_, scaledRep, err := mgrlBuild(scaledOpts)
	if err != nil {
		t.Fatalf("mgrlBuild scaled: %v", err)
	}
	if math.Abs(scaledRep.BoundsMax[1]-baseRep.BoundsMax[1]*2.0) > 1e-3 {
		t.Fatalf("expected 2x scale height %.4f, got %.4f", baseRep.BoundsMax[1]*2.0, scaledRep.BoundsMax[1])
	}

	// All color finishes build cleanly.
	for _, c := range []string{"black", "red", "steel", "green", "rusted"} {
		cOpts := baseOpts
		cOpts.Color = c
		_, cRep, err := mgrlBuild(cOpts)
		if err != nil {
			t.Fatalf("mgrlBuild color %s: %v", c, err)
		}
		if cRep.Color != c {
			t.Fatalf("expected color %q, got %q", c, cRep.Color)
		}
	}
}

func TestMeshGrillDeterminismAndPlainOutput(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")

	var stdoutA, stderrA bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "grill",
		"-preset", "gas",
		"-color", "red",
		"-scale", "1.1",
		"-open", "1",
		"-seed", "99",
		"-o", outA,
	}, nil, &stdoutA, &stderrA); code != ExitOK {
		t.Fatalf("run A failed (%d): %s", code, stderrA.String())
	}
	if !strings.Contains(stdoutA.String(), outA) || !strings.Contains(stdoutA.String(), "preset=gas") || !strings.Contains(stdoutA.String(), "color=red") {
		t.Fatalf("unexpected plain stdout: %q", stdoutA.String())
	}

	var stdoutB, stderrB bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "grill",
		"-preset", "gas",
		"-color", "red",
		"-scale", "1.1",
		"-open", "1",
		"-seed", "99",
		"-o", outB,
	}, nil, &stdoutB, &stderrB); code != ExitOK {
		t.Fatalf("run B failed (%d): %s", code, stderrB.String())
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
		t.Fatalf("expected deterministic identical GLB output (%d vs %d bytes)", len(bytesA), len(bytesB))
	}
}

func TestMeshGrillCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "grill"},
		{"gen", "mesh", "grill", "extra.glb", "-o", outPath},
		{"gen", "mesh", "grill", "-preset", "unknown", "-o", outPath},
		{"gen", "mesh", "grill", "-scale", "0", "-o", outPath},
		{"gen", "mesh", "grill", "-scale", "-1", "-o", outPath},
		{"gen", "mesh", "grill", "-color", "purple", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
