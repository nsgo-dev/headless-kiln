package meshgu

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

func TestMeshGunpowderAllPresetsAndMeshValidity(t *testing.T) {
	presets := []string{"keg", "stack", "open", "horn", "magazine", "blasting"}
	dir := t.TempDir()

	for _, preset := range presets {
		t.Run(preset, func(t *testing.T) {
			opts := mgpwOptions{
				Preset: preset,
				Scale:  1.0,
				Lit:    true,
				Hoops:  4,
				Color:  "red",
				Seed:   42,
			}
			built, rep, err := mgpwBuild(opts)
			if err != nil {
				t.Fatalf("mgpwBuild(%s): %v", preset, err)
			}
			if rep.Vertices == 0 || rep.Triangles == 0 || rep.Submeshes < 4 {
				t.Fatalf("preset %s: unexpected report counts: %+v", preset, rep)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-4 {
				t.Fatalf("preset %s: expected grounded y=0, got boundsMin=%v", preset, rep.BoundsMin)
			}
			if rep.BoundsMax[1] <= 0.1 {
				t.Fatalf("preset %s: expected positive height, got boundsMax=%v", preset, rep.BoundsMax)
			}
			if !slices.Contains(rep.Materials, "gunpowder_spark") {
				t.Fatalf("preset %s with lit=true: expected gunpowder_spark material, got %v", preset, rep.Materials)
			}

			// Validate every vertex, normal, UV, and triangle index.
			for _, d := range built.Drawables {
				for _, part := range d.Parts {
					nVerts := uint32(len(part.Mesh.Positions))
					if len(part.Mesh.Normals) != int(nVerts) || len(part.Mesh.UVs) != int(nVerts) {
						t.Fatalf("preset %s part %s: attribute count mismatch", preset, part.Material.Name)
					}
					if len(part.Mesh.Indices) == 0 || len(part.Mesh.Indices)%3 != 0 {
						t.Fatalf("preset %s part %s: invalid index count %d", preset, part.Material.Name, len(part.Mesh.Indices))
					}
					for i, p := range part.Mesh.Positions {
						if mgpwIsBadFloat32(p.X) || mgpwIsBadFloat32(p.Y) || mgpwIsBadFloat32(p.Z) {
							t.Fatalf("preset %s part %s vert %d: non-finite position %v", preset, part.Material.Name, i, p)
						}
						n := part.Mesh.Normals[i]
						if mgpwIsBadFloat32(n.X) || mgpwIsBadFloat32(n.Y) || mgpwIsBadFloat32(n.Z) {
							t.Fatalf("preset %s part %s vert %d: non-finite normal %v", preset, part.Material.Name, i, n)
						}
						nLen := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
						if math.Abs(nLen-1.0) > 1e-2 {
							t.Fatalf("preset %s part %s vert %d: non-unit normal len=%.4f", preset, part.Material.Name, i, nLen)
						}
						uv := part.Mesh.UVs[i]
						if mgpwIsBadFloat32(uv.X) || mgpwIsBadFloat32(uv.Y) {
							t.Fatalf("preset %s part %s vert %d: non-finite uv %v", preset, part.Material.Name, i, uv)
						}
					}
					for _, idx := range part.Mesh.Indices {
						if idx >= nVerts {
							t.Fatalf("preset %s part %s: index %d out of range [0,%d)", preset, part.Material.Name, idx, nVerts)
						}
					}
				}
			}

			// Verify GLB export and round-trip load.
			outPath := filepath.Join(dir, preset+".glb")
			if _, err := mgpwWriteGLB(outPath, opts); err != nil {
				t.Fatalf("mgpwWriteGLB(%s): %v", preset, err)
			}
			data, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read glb: %v", err)
			}
			g, err := gltf.Load(data, nil)
			if err != nil {
				t.Fatalf("gltf.Load(%s): %v", preset, err)
			}
			if len(g.Materials) != rep.Submeshes {
				t.Fatalf("preset %s: GLB materials=%d, want %d", preset, len(g.Materials), rep.Submeshes)
			}
		})
	}
}

func mgpwIsBadFloat32(v float32) bool {
	f := float64(v)
	return math.IsNaN(f) || math.IsInf(f, 0)
}

func TestMeshGunpowderFlagsAndDeterminism(t *testing.T) {
	dir := t.TempDir()

	// Lit vs unlit toggles emissive spark material.
	_, repLit, err := mgpwBuild(mgpwOptions{Preset: "keg", Scale: 1, Lit: true, Hoops: 4, Color: "red", Seed: 5})
	if err != nil {
		t.Fatalf("lit build: %v", err)
	}
	_, repUnlit, err := mgpwBuild(mgpwOptions{Preset: "keg", Scale: 1, Lit: false, Hoops: 4, Color: "red", Seed: 5})
	if err != nil {
		t.Fatalf("unlit build: %v", err)
	}
	if !slices.Contains(repLit.Materials, "gunpowder_spark") {
		t.Fatalf("expected gunpowder_spark when lit=true")
	}
	if slices.Contains(repUnlit.Materials, "gunpowder_spark") {
		t.Fatalf("did not expect gunpowder_spark when lit=false")
	}
	if repLit.Triangles <= repUnlit.Triangles {
		t.Fatalf("expected lit keg to have more triangles than unlit (%d <= %d)", repLit.Triangles, repUnlit.Triangles)
	}

	// Hoops 6 produces more geometry than hoops 4.
	_, rep4, err := mgpwBuild(mgpwOptions{Preset: "keg", Scale: 1, Lit: false, Hoops: 4, Color: "oak", Seed: 3})
	if err != nil {
		t.Fatalf("hoops=4 build: %v", err)
	}
	_, rep6, err := mgpwBuild(mgpwOptions{Preset: "keg", Scale: 1, Lit: false, Hoops: 6, Color: "oak", Seed: 3})
	if err != nil {
		t.Fatalf("hoops=6 build: %v", err)
	}
	if rep6.Triangles <= rep4.Triangles {
		t.Fatalf("expected 6 hoops to have more triangles than 4 (%d <= %d)", rep6.Triangles, rep4.Triangles)
	}

	// Scale doubles height while keeping grounded y=0.
	_, rep2x, err := mgpwBuild(mgpwOptions{Preset: "keg", Scale: 2.0, Lit: false, Hoops: 4, Color: "oak", Seed: 3})
	if err != nil {
		t.Fatalf("scale=2 build: %v", err)
	}
	if math.Abs(rep2x.BoundsMin[1]) > 1e-4 {
		t.Fatalf("scaled keg not grounded: boundsMin=%v", rep2x.BoundsMin)
	}
	ratio := rep2x.BoundsMax[1] / rep4.BoundsMax[1]
	if math.Abs(ratio-2.0) > 1e-3 {
		t.Fatalf("expected height scale ratio 2.0, got %.4f", ratio)
	}

	// All color finishes succeed.
	for _, color := range []string{"red", "oak", "charred", "yellow", "naval"} {
		if _, _, err := mgpwBuild(mgpwOptions{Preset: "magazine", Scale: 1, Lit: true, Hoops: 6, Color: color, Seed: 1}); err != nil {
			t.Fatalf("color %s failed: %v", color, err)
		}
	}

	// Determinism: identical inputs produce byte-identical GLB files.
	outA := filepath.Join(dir, "detA.glb")
	outB := filepath.Join(dir, "detB.glb")
	outDiff := filepath.Join(dir, "detDiff.glb")
	opts := mgpwOptions{Preset: "stack", Scale: 1.0, Lit: true, Hoops: 4, Color: "red", Seed: 77}
	if _, err := mgpwWriteGLB(outA, opts); err != nil {
		t.Fatalf("write A: %v", err)
	}
	if _, err := mgpwWriteGLB(outB, opts); err != nil {
		t.Fatalf("write B: %v", err)
	}
	optsDiff := opts
	optsDiff.Seed = 99
	if _, err := mgpwWriteGLB(outDiff, optsDiff); err != nil {
		t.Fatalf("write Diff: %v", err)
	}
	bytesA, _ := os.ReadFile(outA)
	bytesB, _ := os.ReadFile(outB)
	bytesDiff, _ := os.ReadFile(outDiff)
	if !bytes.Equal(bytesA, bytesB) {
		t.Fatalf("expected byte-identical GLB for identical seed")
	}
	if bytes.Equal(bytesA, bytesDiff) {
		t.Fatalf("expected different GLB bytes for different seed")
	}
}

func TestMeshGunpowderCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outJSON := filepath.Join(dir, "blasting.glb")

	// JSON output run.
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "gunpowder",
		"-preset", "blasting",
		"-scale", "1.25",
		"-lit=true",
		"-hoops", "6",
		"-color", "yellow",
		"-seed", "11",
		"-json",
		"-out", outJSON,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshgunpowder json exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mgpwResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outJSON ||
		doc.Preset != "blasting" || doc.Hoops != 6 || doc.Color != "yellow" || !doc.Lit ||
		doc.Vertices <= 0 || doc.Triangles <= 0 || doc.Submeshes < 5 {
		t.Fatalf("unexpected json doc: %+v", doc)
	}
	if math.Abs(doc.BoundsMin[1]) > 1e-4 {
		t.Fatalf("expected grounded boundsMin[1]=0, got %v", doc.BoundsMin)
	}

	// Plain text run.
	outPlain := filepath.Join(dir, "horn.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "gunpowder",
		"-preset", "horn",
		"-color", "naval",
		"-lit=false",
		"-out", outPlain,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshgunpowder plain exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outPlain) ||
		!strings.Contains(stdout.String(), "preset=horn") ||
		!strings.Contains(stdout.String(), "lit=false") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshGunpowderCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "gunpowder"},
		{"gen", "mesh", "gunpowder", "extra.glb", "-out", outPath},
		{"gen", "mesh", "gunpowder", "-preset", "unknown", "-out", outPath},
		{"gen", "mesh", "gunpowder", "-scale", "0", "-out", outPath},
		{"gen", "mesh", "gunpowder", "-scale", "-1.5", "-out", outPath},
		{"gen", "mesh", "gunpowder", "-hoops", "3", "-out", outPath},
		{"gen", "mesh", "gunpowder", "-hoops", "5", "-out", outPath},
		{"gen", "mesh", "gunpowder", "-color", "purple", "-out", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
