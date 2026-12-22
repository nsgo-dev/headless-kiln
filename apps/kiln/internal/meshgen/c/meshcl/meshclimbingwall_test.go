package meshcl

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

func TestMeshClimbingWallAllPresets(t *testing.T) {
	presets := []string{"bouldering", "overhang", "tower", "speed", "cave", "playground"}
	dir := t.TempDir()

	for _, preset := range presets {
		t.Run(preset, func(t *testing.T) {
			outPath := filepath.Join(dir, preset+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "mesh", "climbingwall",
				"-preset", preset,
				"-seed", "42",
				"-json",
				"-out", outPath,
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("preset %s exit %d, stderr=%s stdout=%s", preset, code, stderr.String(), stdout.String())
			}

			var doc mclwResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("preset %s unmarshal json: %v\n%s", preset, err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Preset != preset || doc.Output != outPath {
				t.Fatalf("preset %s unexpected doc: %+v", preset, doc)
			}
			if doc.Vertices <= 0 || doc.Triangles <= 0 || doc.Submeshes < 4 {
				t.Fatalf("preset %s insufficient geometry: verts=%d tris=%d submeshes=%d",
					preset, doc.Vertices, doc.Triangles, doc.Submeshes)
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-4 {
				t.Fatalf("preset %s not grounded on y=0: boundsMin=%v", preset, doc.BoundsMin)
			}
			if doc.BoundsMax[1] < doc.WallHeight*0.85 {
				t.Fatalf("preset %s too short: maxY=%.3f wallHeight=%.3f", preset, doc.BoundsMax[1], doc.WallHeight)
			}

			// Verify GLB parses cleanly and has matching materials.
			data, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read glb: %v", err)
			}
			g, err := gltf.Load(data, nil)
			if err != nil {
				t.Fatalf("gltf.Load failed: %v", err)
			}
			if len(g.Materials) != doc.Submeshes {
				t.Fatalf("preset %s material count mismatch: glb=%d report=%d", preset, len(g.Materials), doc.Submeshes)
			}

			// Validate internal built mesh integrity (finite positions, unit normals, valid indices).
			built, _, err := mclwBuildModel(mclwOptions{
				preset:  preset,
				holds:   mclwDefaultHolds,
				volumes: mclwDefaultVolumes,
				pads:    true,
				seed:    42,
			})
			if err != nil {
				t.Fatalf("mclwBuildModel(%s): %v", preset, err)
			}
			for _, d := range built.Drawables {
				for _, p := range d.Parts {
					nVerts := len(p.Mesh.Positions)
					if nVerts == 0 || len(p.Mesh.Normals) != nVerts || len(p.Mesh.UVs) != nVerts {
						t.Fatalf("preset %s part %s malformed attribute lengths", preset, p.Material.Name)
					}
					if len(p.Mesh.Indices) == 0 || len(p.Mesh.Indices)%3 != 0 {
						t.Fatalf("preset %s part %s invalid index count %d", preset, p.Material.Name, len(p.Mesh.Indices))
					}
					for _, pos := range p.Mesh.Positions {
						if !mclwIsFinite(float64(pos.X)) || !mclwIsFinite(float64(pos.Y)) || !mclwIsFinite(float64(pos.Z)) {
							t.Fatalf("preset %s non-finite vertex position %+v", preset, pos)
						}
					}
					for _, n := range p.Mesh.Normals {
						l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
						if math.Abs(l-1.0) > 1e-2 {
							t.Fatalf("preset %s non-unit normal %+v (len=%.4f)", preset, n, l)
						}
					}
					for _, idx := range p.Mesh.Indices {
						if int(idx) >= nVerts {
							t.Fatalf("preset %s out-of-range index %d >= %d", preset, idx, nVerts)
						}
					}
				}
			}
		})
	}
}

func TestMeshClimbingWallFlagsAndToggles(t *testing.T) {
	dir := t.TempDir()

	// Custom dimensions, overhang, holds, volumes, pads=false, rope=true, plain output.
	outCustom := filepath.Join(dir, "custom.glb")
	var stdout, stderr bytes.Buffer
	code := Run([]string{
		"gen", "mesh", "climbingwall",
		"-preset", "bouldering",
		"-width", "8.0",
		"-wall-height", "5.2",
		"-overhang", "30",
		"-holds", "64",
		"-volumes", "8",
		"-pads=false",
		"-rope=true",
		"-seed", "9",
		"-out", outCustom,
	}, nil, &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("custom exit %d, stderr=%s", code, stderr.String())
	}
	plain := stdout.String()
	if !strings.Contains(plain, outCustom) || !strings.Contains(plain, "preset=bouldering") || !strings.Contains(plain, "overhang=30.0deg") {
		t.Fatalf("unexpected plain output: %q", plain)
	}

	// Verify pads=false omits crash pad material while rope=true includes rope & anchor materials.
	data, err := os.ReadFile(outCustom)
	if err != nil {
		t.Fatalf("read custom glb: %v", err)
	}
	g, err := gltf.Load(data, nil)
	if err != nil {
		t.Fatalf("gltf.Load custom: %v", err)
	}
	matNames := map[string]bool{}
	for _, m := range g.Materials {
		matNames[m.Name] = true
	}
	if matNames["climbing_crash_pad"] {
		t.Fatalf("expected climbing_crash_pad to be omitted when -pads=false")
	}
	if !matNames["climbing_rope"] || !matNames["climbing_anchor_steel"] {
		t.Fatalf("expected climbing_rope and climbing_anchor_steel when -rope=true, got %v", matNames)
	}

	// Verify -holds 0 -volumes 0 -pads=false -rope=false produces minimal structural wall only.
	outMinimal := filepath.Join(dir, "minimal.glb")
	stdout.Reset()
	stderr.Reset()
	code = Run([]string{
		"gen", "mesh", "climbingwall",
		"-preset", "overhang",
		"-holds", "0",
		"-volumes", "0",
		"-pads=false",
		"-rope=false",
		"-json",
		"-out", outMinimal,
	}, nil, &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("minimal exit %d, stderr=%s", code, stderr.String())
	}
	var doc mclwResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal minimal: %v", err)
	}
	if doc.Holds != 0 || doc.Volumes != 0 || doc.Pads || doc.Rope || doc.Submeshes != 2 {
		t.Fatalf("unexpected minimal doc: %+v", doc)
	}
}

func TestMeshClimbingWallDeterminism(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")
	outC := filepath.Join(dir, "c.glb")

	run := func(out string, seed string) []byte {
		var stdout, stderr bytes.Buffer
		code := Run([]string{
			"gen", "mesh", "climbingwall",
			"-preset", "bouldering",
			"-seed", seed,
			"-out", out,
		}, nil, &stdout, &stderr)
		if code != ExitOK {
			t.Fatalf("run seed=%s exit %d: %s", seed, code, stderr.String())
		}
		b, err := os.ReadFile(out)
		if err != nil {
			t.Fatalf("read %s: %v", out, err)
		}
		return b
	}

	a := run(outA, "123")
	b := run(outB, "123")
	c := run(outC, "456")

	if !bytes.Equal(a, b) {
		t.Fatalf("same seed produced different GLB bytes (%d vs %d)", len(a), len(b))
	}
	if bytes.Equal(a, c) {
		t.Fatalf("different seeds produced identical GLB bytes")
	}
}

func TestMeshClimbingWallUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "climbingwall"},
		{"gen", "mesh", "climbingwall", "extra.glb", "-out", outPath},
		{"gen", "mesh", "climbingwall", "-preset", "unknown", "-out", outPath},
		{"gen", "mesh", "climbingwall", "-width", "-2", "-out", outPath},
		{"gen", "mesh", "climbingwall", "-wall-height", "-1", "-out", outPath},
		{"gen", "mesh", "climbingwall", "-overhang", "-5", "-out", outPath},
		{"gen", "mesh", "climbingwall", "-overhang", "50", "-out", outPath},
		{"gen", "mesh", "climbingwall", "-holds", "-1", "-out", outPath},
		{"gen", "mesh", "climbingwall", "-holds", "401", "-out", outPath},
		{"gen", "mesh", "climbingwall", "-volumes", "-1", "-out", outPath},
		{"gen", "mesh", "climbingwall", "-volumes", "33", "-out", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
