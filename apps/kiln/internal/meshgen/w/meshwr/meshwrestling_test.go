package meshwr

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

func TestMeshWrestlingPresetsAndValidity(t *testing.T) {
	presets := []struct {
		name      string
		minMats   int
		wantChair int
	}{
		{name: "pro", minMats: 7, wantChair: 0},
		{name: "cage", minMats: 8, wantChair: 0},
		{name: "hex", minMats: 7, wantChair: 0},
		{name: "indie", minMats: 7, wantChair: 6},
		{name: "ramp", minMats: 9, wantChair: 0},
		{name: "mat", minMats: 6, wantChair: 0},
	}

	dir := t.TempDir()
	for _, tc := range presets {
		t.Run(tc.name, func(t *testing.T) {
			outPath := filepath.Join(dir, tc.name+".glb")
			var stdout, stderr bytes.Buffer
			if code := Run([]string{
				"gen", "mesh", "wrestling",
				"-preset", tc.name,
				"-json",
				"-out", outPath,
			}, nil, &stdout, &stderr); code != ExitOK {
				t.Fatalf("meshwrestling %s exit %d, stderr=%s stdout=%s", tc.name, code, stderr.String(), stdout.String())
			}

			var doc mwrsResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != outPath ||
				doc.Preset != tc.name || doc.Vertices <= 0 || doc.Triangles <= 0 ||
				doc.Submeshes < tc.minMats || doc.Chairs != tc.wantChair {
				t.Fatalf("unexpected doc for %s: %+v", tc.name, doc)
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-4 {
				t.Fatalf("preset %s not grounded on y=0: bounds_min=%v bounds_max=%v", tc.name, doc.BoundsMin, doc.BoundsMax)
			}

			data, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read glb: %v", err)
			}
			g, err := gltf.Load(data, nil)
			if err != nil {
				t.Fatalf("gltf.Load(%s): %v", tc.name, err)
			}
			if len(g.Materials) < tc.minMats {
				t.Fatalf("preset %s: got %d materials, want >= %d", tc.name, len(g.Materials), tc.minMats)
			}

			// Verify mesh geometry integrity directly via mwrsBuildScene.
			built, _, err := mwrsBuildScene(mwrsOptions{
				Preset:     tc.name,
				Size:       mwrsDefaultSize,
				DeckHeight: mwrsDefaultDeckHeight,
				Ropes:      mwrsDefaultRopes,
				Steps:      true,
				Seed:       mwrsDefaultSeed,
			})
			if err != nil {
				t.Fatalf("mwrsBuildScene(%s): %v", tc.name, err)
			}
			for _, d := range built.Drawables {
				for _, p := range d.Parts {
					nVerts := uint32(len(p.Mesh.Positions))
					if nVerts == 0 || len(p.Mesh.Indices) == 0 || len(p.Mesh.Indices)%3 != 0 {
						t.Fatalf("preset %s part %s has invalid counts verts=%d indices=%d", tc.name, p.Material.Name, nVerts, len(p.Mesh.Indices))
					}
					if len(p.Mesh.Normals) != int(nVerts) || len(p.Mesh.UVs) != int(nVerts) {
						t.Fatalf("preset %s part %s attribute length mismatch", tc.name, p.Material.Name)
					}
					for i, v := range p.Mesh.Positions {
						if math.IsNaN(float64(v.X)) || math.IsInf(float64(v.X), 0) ||
							math.IsNaN(float64(v.Y)) || math.IsInf(float64(v.Y), 0) ||
							math.IsNaN(float64(v.Z)) || math.IsInf(float64(v.Z), 0) {
							t.Fatalf("preset %s part %s vertex %d non-finite: %v", tc.name, p.Material.Name, i, v)
						}
					}
					for i, n := range p.Mesh.Normals {
						mag := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
						if math.IsNaN(mag) || math.Abs(mag-1.0) > 1e-2 {
							t.Fatalf("preset %s part %s normal %d not unit-length (mag=%v): %v", tc.name, p.Material.Name, i, mag, n)
						}
					}
					for i, idx := range p.Mesh.Indices {
						if idx >= nVerts {
							t.Fatalf("preset %s part %s index %d out of bounds (%d >= %d)", tc.name, p.Material.Name, i, idx, nVerts)
						}
					}
				}
			}
		})
	}
}

func TestMeshWrestlingFlagsAndDeterminism(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "ring_a.glb")
	outB := filepath.Join(dir, "ring_b.glb")

	argsA := []string{
		"gen", "mesh", "wrestling",
		"-preset", "pro",
		"-size", "7.5",
		"-deck-height", "1.2",
		"-ropes", "4",
		"-steps=true",
		"-table=true",
		"-chairs", "8",
		"-seed", "42",
		"-json",
		"-out", outA,
	}
	argsB := []string{
		"gen", "mesh", "wrestling",
		"-preset", "pro",
		"-size", "7.5",
		"-deck-height", "1.2",
		"-ropes", "4",
		"-steps=true",
		"-table=true",
		"-chairs", "8",
		"-seed", "42",
		"-json",
		"-out", outB,
	}

	var stdoutA, stderrA, stdoutB, stderrB bytes.Buffer
	if code := Run(argsA, nil, &stdoutA, &stderrA); code != ExitOK {
		t.Fatalf("run A exit %d: %s", code, stderrA.String())
	}
	if code := Run(argsB, nil, &stdoutB, &stderrB); code != ExitOK {
		t.Fatalf("run B exit %d: %s", code, stderrB.String())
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
		t.Fatalf("expected deterministic GLB output for identical flags and seed")
	}

	var docA mwrsResult
	if err := json.Unmarshal(stdoutA.Bytes(), &docA); err != nil {
		t.Fatalf("unmarshal A: %v", err)
	}
	if docA.Size != 7.5 || docA.DeckHeight != 1.2 || docA.Ropes != 4 ||
		!docA.Steps || !docA.Table || docA.Chairs != 8 || docA.Seed != 42 {
		t.Fatalf("unexpected docA: %+v", docA)
	}

	// Plain text output and disabling steps / explicit 0 chairs on indie.
	outPlain := filepath.Join(dir, "indie_plain.glb")
	var stdoutP, stderrP bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "wrestling",
		"-preset", "indie",
		"-steps=false",
		"-chairs", "0",
		"-out", outPlain,
	}, nil, &stdoutP, &stderrP); code != ExitOK {
		t.Fatalf("plain run exit %d: %s", code, stderrP.String())
	}
	if !strings.Contains(stdoutP.String(), outPlain) || !strings.Contains(stdoutP.String(), "preset=indie") {
		t.Fatalf("unexpected plain output: %q", stdoutP.String())
	}
}

func TestMeshWrestlingUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "wrestling"},
		{"gen", "mesh", "wrestling", "extra.glb", "-out", outPath},
		{"gen", "mesh", "wrestling", "-preset", "unknown", "-out", outPath},
		{"gen", "mesh", "wrestling", "-size", "1.0", "-out", outPath},
		{"gen", "mesh", "wrestling", "-size", "25.0", "-out", outPath},
		{"gen", "mesh", "wrestling", "-deck-height", "0.1", "-out", outPath},
		{"gen", "mesh", "wrestling", "-deck-height", "5.0", "-out", outPath},
		{"gen", "mesh", "wrestling", "-ropes", "2", "-out", outPath},
		{"gen", "mesh", "wrestling", "-ropes", "5", "-out", outPath},
		{"gen", "mesh", "wrestling", "-chairs", "-1", "-out", outPath},
		{"gen", "mesh", "wrestling", "-chairs", "20", "-out", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
