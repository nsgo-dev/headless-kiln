package meshbe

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

func TestMeshBeerTapAllPresetsValidAndGrounded(t *testing.T) {
	presets := []string{"tbar", "bridge", "kegerator", "cask", "tavern", "cyber"}
	for _, preset := range presets {
		t.Run(preset, func(t *testing.T) {
			built, rep, err := mbtpBuild(mbtpOptions{
				Preset: preset,
				Scale:  1.0,
				Taps:   4,
				Pints:  2,
				Lit:    true,
				Seed:   42,
			})
			if err != nil {
				t.Fatalf("mbtpBuild(%s): %v", preset, err)
			}
			if rep.Preset != preset || rep.Taps != 4 || rep.Pints != 2 || !rep.Lit {
				t.Fatalf("unexpected report fields: %+v", rep)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 || rep.Submeshes < 5 {
				t.Fatalf("expected rich multi-material mesh for %s, got verts=%d tris=%d submeshes=%d",
					preset, rep.Vertices, rep.Triangles, rep.Submeshes)
			}
			if !rep.HasEmissive {
				t.Fatalf("expected HasEmissive=true for %s with -lit=true", preset)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-5 {
				t.Fatalf("expected grounded BoundsMin.Y=0 for %s, got %v", preset, rep.BoundsMin)
			}
			if rep.BoundsMax[1] <= 0.25 {
				t.Fatalf("expected positive height for %s, got BoundsMax=%v", preset, rep.BoundsMax)
			}

			for _, d := range built.Drawables {
				for _, p := range d.Parts {
					nVerts := len(p.Mesh.Positions)
					if nVerts == 0 || len(p.Mesh.Normals) != nVerts || len(p.Mesh.UVs) != nVerts {
						t.Fatalf("%s part %s: mismatched attribute lengths pos=%d norm=%d uv=%d",
							preset, p.Material.Name, nVerts, len(p.Mesh.Normals), len(p.Mesh.UVs))
					}
					if len(p.Mesh.Indices) == 0 || len(p.Mesh.Indices)%3 != 0 {
						t.Fatalf("%s part %s: invalid index count %d", preset, p.Material.Name, len(p.Mesh.Indices))
					}
					for _, pos := range p.Mesh.Positions {
						if math.IsNaN(float64(pos.X)) || math.IsNaN(float64(pos.Y)) || math.IsNaN(float64(pos.Z)) ||
							math.IsInf(float64(pos.X), 0) || math.IsInf(float64(pos.Y), 0) || math.IsInf(float64(pos.Z), 0) {
							t.Fatalf("%s part %s: non-finite vertex position %v", preset, p.Material.Name, pos)
						}
					}
					for _, norm := range p.Mesh.Normals {
						l := math.Sqrt(float64(norm.X*norm.X + norm.Y*norm.Y + norm.Z*norm.Z))
						if math.IsNaN(l) || math.Abs(l-1.0) > 1e-3 {
							t.Fatalf("%s part %s: non-unit normal %v (len=%v)", preset, p.Material.Name, norm, l)
						}
					}
					for _, idx := range p.Mesh.Indices {
						if int(idx) >= nVerts {
							t.Fatalf("%s part %s: index %d out of range [0,%d)", preset, p.Material.Name, idx, nVerts)
						}
					}
				}
			}
		})
	}
}

func TestMeshBeerTapDeterminismAndFlags(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")
	outSeed := filepath.Join(dir, "seed.glb")

	opts := mbtpOptions{
		Preset: "bridge",
		Scale:  1.25,
		Taps:   6,
		Pints:  4,
		Lit:    true,
		Finish: "copper",
		Seed:   99,
	}
	repA, err := mbtpWriteGLB(outA, opts)
	if err != nil {
		t.Fatalf("write A: %v", err)
	}
	repB, err := mbtpWriteGLB(outB, opts)
	if err != nil {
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
		t.Fatalf("expected byte-for-byte deterministic GLB output for identical options")
	}
	if repA.Vertices != repB.Vertices || repA.Triangles != repB.Triangles {
		t.Fatalf("reports differ: %+v vs %+v", repA, repB)
	}

	// Different seed alters generated geometry.
	optsOther := opts
	optsOther.Seed = 12345
	if _, err := mbtpWriteGLB(outSeed, optsOther); err != nil {
		t.Fatalf("write seed: %v", err)
	}
	bytesSeed, err := os.ReadFile(outSeed)
	if err != nil {
		t.Fatalf("read seed: %v", err)
	}
	if bytes.Equal(bytesA, bytesSeed) {
		t.Fatalf("expected different seed to produce distinct GLB bytes")
	}

	// Lit=false removes emissive glow; Pints=0 reduces vertex count vs Pints=4.
	_, repUnlit, err := mbtpBuild(mbtpOptions{
		Preset: "tbar",
		Scale:  1.0,
		Taps:   2,
		Pints:  0,
		Lit:    false,
		Finish: "chrome",
		Seed:   1,
	})
	if err != nil {
		t.Fatalf("mbtpBuild unlit: %v", err)
	}
	if repUnlit.HasEmissive {
		t.Fatalf("expected HasEmissive=false when -lit=false")
	}
	if repUnlit.Finish != "chrome" {
		t.Fatalf("expected finish=chrome, got %q", repUnlit.Finish)
	}

	_, repMorePints, err := mbtpBuild(mbtpOptions{
		Preset: "tbar",
		Scale:  1.0,
		Taps:   2,
		Pints:  4,
		Lit:    false,
		Finish: "chrome",
		Seed:   1,
	})
	if err != nil {
		t.Fatalf("mbtpBuild more pints: %v", err)
	}
	if repMorePints.Vertices <= repUnlit.Vertices {
		t.Fatalf("expected 4 pints to add vertices: 0 pints=%d, 4 pints=%d", repUnlit.Vertices, repMorePints.Vertices)
	}

	// Scale doubles height proportionally.
	_, repScale1, err := mbtpBuild(mbtpOptions{Preset: "tavern", Scale: 1.0, Taps: 2, Pints: 2, Lit: true, Seed: 7})
	if err != nil {
		t.Fatalf("scale 1: %v", err)
	}
	_, repScale2, err := mbtpBuild(mbtpOptions{Preset: "tavern", Scale: 2.0, Taps: 2, Pints: 2, Lit: true, Seed: 7})
	if err != nil {
		t.Fatalf("scale 2: %v", err)
	}
	if math.Abs(repScale2.BoundsMax[1]-repScale1.BoundsMax[1]*2.0) > 1e-4 {
		t.Fatalf("expected 2x scale height %.4f, got %.4f", repScale1.BoundsMax[1]*2.0, repScale2.BoundsMax[1])
	}
}

func TestMeshBeerTapCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outTBar := filepath.Join(dir, "tbar.glb")

	// JSON run for classic tbar preset.
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "beertap",
		"-preset", "tbar",
		"-scale", "1.1",
		"-taps", "5",
		"-pints", "3",
		"-lit=true",
		"-finish", "brass",
		"-seed", "7",
		"-json",
		"-out", outTBar,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshbeertap tbar exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mbtpResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outTBar ||
		doc.Preset != "tbar" || doc.Finish != "brass" || doc.Taps != 5 || doc.Pints != 3 ||
		!doc.Lit || !doc.HasEmissive || doc.Vertices <= 0 || doc.Triangles <= 0 || doc.Submeshes < 7 {
		t.Fatalf("unexpected json result: %+v", doc)
	}
	if math.Abs(doc.BoundsMin[1]) > 1e-5 {
		t.Fatalf("expected grounded BoundsMin.Y=0, got %v", doc.BoundsMin)
	}

	data, err := os.ReadFile(outTBar)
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

	// Plain text run for cyber preset.
	outCyber := filepath.Join(dir, "cyber.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "beertap",
		"-preset", "cyber",
		"-taps", "4",
		"-pints", "2",
		"-finish", "cyber",
		"-out", outCyber,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshbeertap cyber exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outCyber) ||
		!strings.Contains(stdout.String(), "preset=cyber") ||
		!strings.Contains(stdout.String(), "taps=4") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshBeerTapCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "beertap"},
		{"gen", "mesh", "beertap", "extra.glb", "-out", outPath},
		{"gen", "mesh", "beertap", "-preset", "unknown", "-out", outPath},
		{"gen", "mesh", "beertap", "-scale", "0", "-out", outPath},
		{"gen", "mesh", "beertap", "-scale", "-1.5", "-out", outPath},
		{"gen", "mesh", "beertap", "-taps", "1", "-out", outPath},
		{"gen", "mesh", "beertap", "-taps", "7", "-out", outPath},
		{"gen", "mesh", "beertap", "-pints", "-1", "-out", outPath},
		{"gen", "mesh", "beertap", "-pints", "5", "-out", outPath},
		{"gen", "mesh", "beertap", "-finish", "wood", "-out", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
