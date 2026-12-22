package meshlo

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

func TestMeshLoomAllPresetsAndValidity(t *testing.T) {
	presets := []string{"floor", "tapestry", "viking", "industrial", "tabletop", "workshop"}
	for _, preset := range presets {
		t.Run(preset, func(t *testing.T) {
			built, rep, err := mlomBuild(mlomOptions{
				Preset:     preset,
				Scale:      1.0,
				Bench:      true,
				ClothColor: "crimson",
				Finish:     "oak",
				Seed:       7,
			})
			if err != nil {
				t.Fatalf("mlomBuild(%s) failed: %v", preset, err)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 {
				t.Fatalf("preset %s produced empty geometry: verts=%d tris=%d", preset, rep.Vertices, rep.Triangles)
			}
			if rep.Submeshes < 5 {
				t.Fatalf("preset %s expected at least 5 material submeshes, got %d", preset, rep.Submeshes)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-4 {
				t.Fatalf("preset %s not grounded on y=0: boundsMin=%v boundsMax=%v", preset, rep.BoundsMin, rep.BoundsMax)
			}
			if rep.BoundsMax[1] <= 0.1 {
				t.Fatalf("preset %s height too small: boundsMax=%v", preset, rep.BoundsMax)
			}

			for _, d := range built.Drawables {
				for _, part := range d.Parts {
					nPos := len(part.Mesh.Positions)
					if nPos == 0 || len(part.Mesh.Indices) == 0 || len(part.Mesh.Indices)%3 != 0 {
						t.Fatalf("preset %s invalid part counts: pos=%d idx=%d", preset, nPos, len(part.Mesh.Indices))
					}
					if len(part.Mesh.Normals) != nPos || len(part.Mesh.UVs) != nPos {
						t.Fatalf("preset %s attribute mismatch: pos=%d norm=%d uv=%d", preset, nPos, len(part.Mesh.Normals), len(part.Mesh.UVs))
					}
					for _, v := range part.Mesh.Positions {
						if math.IsNaN(float64(v.X)) || math.IsNaN(float64(v.Y)) || math.IsNaN(float64(v.Z)) ||
							math.IsInf(float64(v.X), 0) || math.IsInf(float64(v.Y), 0) || math.IsInf(float64(v.Z), 0) {
							t.Fatalf("preset %s non-finite vertex position: %v", preset, v)
						}
					}
					for _, n := range part.Mesh.Normals {
						l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
						if math.IsNaN(l) || math.Abs(l-1.0) > 1e-2 {
							t.Fatalf("preset %s non-unit normal: %v (len=%v)", preset, n, l)
						}
					}
					for _, idx := range part.Mesh.Indices {
						if int(idx) >= nPos {
							t.Fatalf("preset %s out-of-range index %d >= %d", preset, idx, nPos)
						}
					}
				}
			}
		})
	}
}

func TestMeshLoomFlagsAndDeterminism(t *testing.T) {
	dir := t.TempDir()

	// Determinism: two identical writes produce identical GLB bytes.
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")
	opts := mlomOptions{
		Preset:     "workshop",
		Scale:      1.0,
		Bench:      true,
		ClothColor: "indigo",
		Finish:     "walnut",
		Seed:       42,
	}
	if _, err := mlomWriteGLB(outA, opts); err != nil {
		t.Fatalf("write a: %v", err)
	}
	if _, err := mlomWriteGLB(outB, opts); err != nil {
		t.Fatalf("write b: %v", err)
	}
	bytesA, err := os.ReadFile(outA)
	if err != nil {
		t.Fatalf("read a: %v", err)
	}
	bytesB, err := os.ReadFile(outB)
	if err != nil {
		t.Fatalf("read b: %v", err)
	}
	if !bytes.Equal(bytesA, bytesB) {
		t.Fatalf("expected byte-identical deterministic GLBs")
	}

	// Bench toggle changes geometry count.
	_, repWithBench, err := mlomBuild(mlomOptions{
		Preset:     "floor",
		Scale:      1.0,
		Bench:      true,
		ClothColor: "crimson",
		Finish:     "oak",
		Seed:       1,
	})
	if err != nil {
		t.Fatalf("floor with bench: %v", err)
	}
	_, repNoBench, err := mlomBuild(mlomOptions{
		Preset:     "floor",
		Scale:      1.0,
		Bench:      false,
		ClothColor: "crimson",
		Finish:     "oak",
		Seed:       1,
	})
	if err != nil {
		t.Fatalf("floor without bench: %v", err)
	}
	if repWithBench.Triangles <= repNoBench.Triangles {
		t.Fatalf("expected bench=true (%d tris) > bench=false (%d tris)", repWithBench.Triangles, repNoBench.Triangles)
	}

	// Scale doubles bounding box while keeping minY == 0.
	_, repScaled, err := mlomBuild(mlomOptions{
		Preset:     "floor",
		Scale:      2.0,
		Bench:      false,
		ClothColor: "crimson",
		Finish:     "oak",
		Seed:       1,
	})
	if err != nil {
		t.Fatalf("floor scaled: %v", err)
	}
	if math.Abs(repScaled.BoundsMin[1]) > 1e-4 {
		t.Fatalf("scaled loom not grounded: minY=%v", repScaled.BoundsMin[1])
	}
	if math.Abs(repScaled.BoundsMax[1]-repNoBench.BoundsMax[1]*2.0) > 1e-3 {
		t.Fatalf("expected 2x height: got %v, want %v", repScaled.BoundsMax[1], repNoBench.BoundsMax[1]*2.0)
	}

	// Verify all cloth colors and finishes succeed cleanly.
	for _, cc := range []string{"crimson", "indigo", "emerald", "ochre", "linen"} {
		for _, fin := range []string{"oak", "walnut", "weathered", "iron"} {
			if _, _, err := mlomBuild(mlomOptions{
				Preset:     "tabletop",
				Scale:      1.0,
				Bench:      false,
				ClothColor: cc,
				Finish:     fin,
				Seed:       3,
			}); err != nil {
				t.Fatalf("tabletop cloth=%s finish=%s failed: %v", cc, fin, err)
			}
		}
	}
}

func TestMeshLoomCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outFloor := filepath.Join(dir, "floor.glb")

	// JSON run for floor loom.
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "loom",
		"-preset", "floor",
		"-scale", "1.25",
		"-bench=true",
		"-cloth-color", "emerald",
		"-finish", "walnut",
		"-seed", "9",
		"-json",
		"-out", outFloor,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshloom floor exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mlomResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outFloor ||
		doc.Preset != "floor" || !doc.Bench || doc.ClothColor != "emerald" ||
		doc.Finish != "walnut" || doc.Seed != 9 || doc.Submeshes != 6 ||
		doc.Vertices <= 0 || doc.Triangles <= 0 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if math.Abs(doc.BoundsMin[1]) > 1e-4 {
		t.Fatalf("expected grounded bounds, got min=%v max=%v", doc.BoundsMin, doc.BoundsMax)
	}

	data, err := os.ReadFile(outFloor)
	if err != nil {
		t.Fatalf("read output glb: %v", err)
	}
	g, err := gltf.Load(data, nil)
	if err != nil {
		t.Fatalf("gltf.Load failed: %v", err)
	}
	if len(g.Materials) != 6 {
		t.Fatalf("expected 6 materials in GLB, got %d", len(g.Materials))
	}

	// Plain text run for industrial power loom with cast-iron finish.
	outInd := filepath.Join(dir, "industrial.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "loom",
		"-preset", "industrial",
		"-bench=false",
		"-cloth-color", "ochre",
		"-finish", "iron",
		"-out", outInd,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshloom industrial exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outInd) ||
		!strings.Contains(stdout.String(), "preset=industrial") ||
		!strings.Contains(stdout.String(), "finish=iron") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshLoomCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "loom"},
		{"gen", "mesh", "loom", "extra.glb", "-out", outPath},
		{"gen", "mesh", "loom", "-preset", "unknown", "-out", outPath},
		{"gen", "mesh", "loom", "-scale", "0", "-out", outPath},
		{"gen", "mesh", "loom", "-scale", "-1.5", "-out", outPath},
		{"gen", "mesh", "loom", "-cloth-color", "purple", "-out", outPath},
		{"gen", "mesh", "loom", "-finish", "plastic", "-out", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
