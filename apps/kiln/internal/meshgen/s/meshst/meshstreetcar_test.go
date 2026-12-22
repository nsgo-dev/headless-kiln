package meshst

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

func TestMeshStreetcarAllPresets(t *testing.T) {
	dir := t.TempDir()
	presets := []string{"vintage", "euro", "modern", "doubledecker", "cyber", "wrecked"}

	for _, preset := range presets {
		t.Run(preset, func(t *testing.T) {
			outPath := filepath.Join(dir, preset+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "mesh", "streetcar",
				"-preset", preset,
				"-pantograph",
				"-tracks",
				"-lit",
				"-seed", "42",
				"-json",
				"-out", outPath,
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("preset %s: exit %d, stderr=%s stdout=%s", preset, code, stderr.String(), stdout.String())
			}

			var doc mstrcResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("preset %s: unmarshal json: %v\n%s", preset, err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != outPath ||
				doc.Preset != preset || !doc.Pantograph || !doc.Tracks || !doc.Lit ||
				doc.Vertices <= 0 || doc.Triangles <= 0 || doc.Submeshes < 8 || doc.Bytes <= 0 {
				t.Fatalf("preset %s: unexpected doc: %+v", preset, doc)
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-4 {
				t.Fatalf("preset %s: expected grounded mesh at y=0, got boundsMin=%v", preset, doc.BoundsMin)
			}

			data, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("preset %s: read output glb: %v", preset, err)
			}
			g, err := gltf.Load(data, nil)
			if err != nil {
				t.Fatalf("preset %s: gltf.Load failed: %v", preset, err)
			}
			if len(g.Materials) != doc.Submeshes {
				t.Fatalf("preset %s: expected %d materials in GLB, got %d", preset, doc.Submeshes, len(g.Materials))
			}

			// Verify mesh validity: finite positions/normals and in-range indices.
			built, _, err := mstrcBuildBuilt(mstrcOptions{
				Preset:     preset,
				Scale:      1.0,
				Pantograph: true,
				Tracks:     true,
				Lit:        true,
				Seed:       42,
			})
			if err != nil {
				t.Fatalf("preset %s: mstrcBuildBuilt: %v", preset, err)
			}
			for _, d := range built.Drawables {
				for _, part := range d.Parts {
					nVerts := uint32(len(part.Mesh.Positions))
					if nVerts == 0 || len(part.Mesh.Indices) == 0 || len(part.Mesh.Indices)%3 != 0 {
						t.Fatalf("preset %s part %s: invalid counts verts=%d indices=%d", preset, part.Material.Name, nVerts, len(part.Mesh.Indices))
					}
					if len(part.Mesh.Normals) != len(part.Mesh.Positions) || len(part.Mesh.UVs) != len(part.Mesh.Positions) {
						t.Fatalf("preset %s part %s: mismatched attribute lengths", preset, part.Material.Name)
					}
					for i, p := range part.Mesh.Positions {
						if math.IsNaN(float64(p.X)) || math.IsNaN(float64(p.Y)) || math.IsNaN(float64(p.Z)) ||
							math.IsInf(float64(p.X), 0) || math.IsInf(float64(p.Y), 0) || math.IsInf(float64(p.Z), 0) {
							t.Fatalf("preset %s part %s: non-finite vertex %d: %+v", preset, part.Material.Name, i, p)
						}
					}
					for _, idx := range part.Mesh.Indices {
						if idx >= nVerts {
							t.Fatalf("preset %s part %s: index %d out of range [0, %d)", preset, part.Material.Name, idx, nVerts)
						}
					}
				}
			}
		})
	}
}

func TestMeshStreetcarFlagsAndColors(t *testing.T) {
	dir := t.TempDir()

	// Verify pantograph=false and tracks=false omit those material slots.
	outBare := filepath.Join(dir, "bare.glb")
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "streetcar",
		"-preset", "euro",
		"-pantograph=false",
		"-tracks=false",
		"-color", "green",
		"-scale", "1.5",
		"-json",
		"-out", outBare,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("bare euro exit %d, stderr=%s", code, stderr.String())
	}
	var doc mstrcResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if doc.Color != "green" || doc.Scale != 1.5 || doc.Pantograph || doc.Tracks {
		t.Fatalf("unexpected flags in doc: %+v", doc)
	}
	for _, m := range doc.Materials {
		if m == "streetcar_pantograph" || m == "streetcar_tracks" || m == "streetcar_rails" {
			t.Fatalf("unexpected material %q when pantograph=false and tracks=false", m)
		}
	}

	// Verify all valid color names and plain text output.
	for _, c := range []string{"crimson", "yellow", "blue", "green", "cyber"} {
		outColor := filepath.Join(dir, "color_"+c+".glb")
		stdout.Reset()
		stderr.Reset()
		if code := Run([]string{
			"gen", "mesh", "streetcar",
			"-preset", "vintage",
			"-color", c,
			"-out", outColor,
		}, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("color %s exit %d, stderr=%s", c, code, stderr.String())
		}
		if !strings.Contains(stdout.String(), outColor) || !strings.Contains(stdout.String(), "color="+c) {
			t.Fatalf("unexpected plain stdout for color %s: %q", c, stdout.String())
		}
	}

	// Verify -scale scales bounds proportionally.
	_, rep1, err := mstrcBuildBuilt(mstrcOptions{Preset: "doubledecker", Scale: 1.0, Pantograph: true, Seed: 7})
	if err != nil {
		t.Fatalf("scale 1.0: %v", err)
	}
	_, rep2, err := mstrcBuildBuilt(mstrcOptions{Preset: "doubledecker", Scale: 2.0, Pantograph: true, Seed: 7})
	if err != nil {
		t.Fatalf("scale 2.0: %v", err)
	}
	for axis := 0; axis < 3; axis++ {
		if math.Abs(rep2.Size[axis]-rep1.Size[axis]*2.0) > 1e-3 {
			t.Fatalf("axis %d: expected scaled size %.4f, got %.4f", axis, rep1.Size[axis]*2.0, rep2.Size[axis])
		}
	}
}

func TestMeshStreetcarDeterminism(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")

	opts := mstrcOptions{
		Preset:     "wrecked",
		Scale:      1.0,
		Pantograph: true,
		Tracks:     true,
		Lit:        true,
		Color:      "yellow",
		Seed:       12345,
	}
	if _, err := mstrcWriteGLB(outA, opts); err != nil {
		t.Fatalf("write A: %v", err)
	}
	if _, err := mstrcWriteGLB(outB, opts); err != nil {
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
		t.Fatalf("expected deterministic byte-identical GLB output (%d vs %d bytes)", len(bytesA), len(bytesB))
	}
}

func TestMeshStreetcarUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "streetcar"},
		{"gen", "mesh", "streetcar", "extra.glb", "-out", outPath},
		{"gen", "mesh", "streetcar", "-out", filepath.Join(dir, "out.obj")},
		{"gen", "mesh", "streetcar", "-preset", "monorail", "-out", outPath},
		{"gen", "mesh", "streetcar", "-scale", "0", "-out", outPath},
		{"gen", "mesh", "streetcar", "-scale", "-2", "-out", outPath},
		{"gen", "mesh", "streetcar", "-color", "purple", "-out", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
