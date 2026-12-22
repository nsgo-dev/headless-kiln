package meshfl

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

func TestMeshFlailPresetsAndValidity(t *testing.T) {
	dir := t.TempDir()
	presets := []struct {
		name      string
		wantHeads int
	}{
		{name: "knight", wantHeads: 1},
		{name: "triple", wantHeads: 3},
		{name: "twohand", wantHeads: 1},
		{name: "gothic", wantHeads: 1},
		{name: "meteor", wantHeads: 2},
		{name: "display", wantHeads: 1},
	}

	for _, tc := range presets {
		t.Run(tc.name, func(t *testing.T) {
			outPath := filepath.Join(dir, tc.name+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "mesh", "flail",
				"-preset", tc.name,
				"-json",
				"-out", outPath,
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("meshflail %s exit %d: stderr=%s stdout=%s", tc.name, code, stderr.String(), stdout.String())
			}

			var doc mflxResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != outPath || doc.Preset != tc.name {
				t.Fatalf("unexpected result header: %+v", doc)
			}
			if doc.Heads != tc.wantHeads {
				t.Fatalf("preset %s: got heads=%d, want %d", tc.name, doc.Heads, tc.wantHeads)
			}
			if doc.Submeshes != 5 || len(doc.Materials) != 5 {
				t.Fatalf("preset %s: got submeshes=%d materials=%v, want 5", tc.name, doc.Submeshes, doc.Materials)
			}
			if doc.Vertices <= 0 || doc.Triangles <= 0 {
				t.Fatalf("preset %s: empty geometry verts=%d tris=%d", tc.name, doc.Vertices, doc.Triangles)
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-4 {
				t.Fatalf("preset %s: expected grounded minY=0, got %v", tc.name, doc.BoundsMin[1])
			}
			if doc.BoundsMax[1] <= doc.BoundsMin[1] {
				t.Fatalf("preset %s: invalid Y bounds min=%v max=%v", tc.name, doc.BoundsMin, doc.BoundsMax)
			}

			raw, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read glb: %v", err)
			}
			g, err := gltf.Load(raw, nil)
			if err != nil {
				t.Fatalf("gltf.Load(%s): %v", tc.name, err)
			}
			if len(g.Materials) != 5 {
				t.Fatalf("preset %s: gltf materials=%d, want 5", tc.name, len(g.Materials))
			}

			// Verify mesh validity via builder directly.
			built, _, err := mflxBuild(mflxOptions{
				Preset: tc.name,
				Finish: mflxDefaultFinish,
				Scale:  1.0,
				Heads:  tc.wantHeads,
				Links:  mflxPresetDefaultLinks(tc.name),
				Spikes: mflxPresetDefaultSpikes(tc.name),
				Seed:   1,
			})
			if err != nil {
				t.Fatalf("mflxBuild(%s): %v", tc.name, err)
			}
			for _, d := range built.Drawables {
				for _, part := range d.Parts {
					m := part.Mesh
					if len(m.Positions) == 0 || len(m.Indices) == 0 || len(m.Indices)%3 != 0 {
						t.Fatalf("preset %s part %s: invalid counts pos=%d idx=%d", tc.name, part.Material.Name, len(m.Positions), len(m.Indices))
					}
					if len(m.Normals) != len(m.Positions) || len(m.UVs) != len(m.Positions) {
						t.Fatalf("preset %s part %s: attribute mismatch", tc.name, part.Material.Name)
					}
					for i, p := range m.Positions {
						if math.IsNaN(float64(p.X)) || math.IsNaN(float64(p.Y)) || math.IsNaN(float64(p.Z)) ||
							math.IsInf(float64(p.X), 0) || math.IsInf(float64(p.Y), 0) || math.IsInf(float64(p.Z), 0) {
							t.Fatalf("preset %s part %s: non-finite vertex %d: %+v", tc.name, part.Material.Name, i, p)
						}
					}
					for _, idx := range m.Indices {
						if int(idx) >= len(m.Positions) {
							t.Fatalf("preset %s part %s: index %d out of range %d", tc.name, part.Material.Name, idx, len(m.Positions))
						}
					}
				}
			}
		})
	}
}

func TestMeshFlailFlagsFinishesAndDeterminism(t *testing.T) {
	dir := t.TempDir()

	// Determinism: two runs with identical flags produce identical bytes.
	outA := filepath.Join(dir, "detA.glb")
	outB := filepath.Join(dir, "detB.glb")
	for _, out := range []string{outA, outB} {
		var stdout, stderr bytes.Buffer
		if code := Run([]string{
			"gen", "mesh", "flail",
			"-preset", "gothic",
			"-finish", "gilded",
			"-heads", "2",
			"-links", "10",
			"-spikes", "18",
			"-scale", "1.25",
			"-seed", "42",
			"-out", out,
		}, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("meshflail deterministic run exit %d: stderr=%s", code, stderr.String())
		}
		if !strings.Contains(stdout.String(), out) || !strings.Contains(stdout.String(), "preset=gothic") || !strings.Contains(stdout.String(), "finish=gilded") {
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
		t.Fatalf("expected deterministic GLB output, got %d vs %d bytes with differences", len(bytesA), len(bytesB))
	}

	// Scale check: -scale 2.0 doubles height relative to -scale 1.0.
	_, rep1, err := mflxBuild(mflxOptions{Preset: "knight", Finish: "iron", Scale: 1.0, Heads: 1, Links: 8, Spikes: 14, Seed: 1})
	if err != nil {
		t.Fatalf("build scale 1: %v", err)
	}
	_, rep2, err := mflxBuild(mflxOptions{Preset: "knight", Finish: "iron", Scale: 2.0, Heads: 1, Links: 8, Spikes: 14, Seed: 1})
	if err != nil {
		t.Fatalf("build scale 2: %v", err)
	}
	h1 := rep1.BoundsMax[1] - rep1.BoundsMin[1]
	h2 := rep2.BoundsMax[1] - rep2.BoundsMin[1]
	if math.Abs(h2-2.0*h1) > 1e-3 {
		t.Fatalf("expected 2x scaled height, got h1=%.4f h2=%.4f", h1, h2)
	}

	// Parameter scaling: more heads, links, and spikes produce more triangles.
	_, repHeavy, err := mflxBuild(mflxOptions{Preset: "knight", Finish: "steel", Scale: 1.0, Heads: 3, Links: 14, Spikes: 24, Seed: 1})
	if err != nil {
		t.Fatalf("build heavy: %v", err)
	}
	if repHeavy.Triangles <= rep1.Triangles {
		t.Fatalf("expected more triangles with more heads/links/spikes: heavy=%d base=%d", repHeavy.Triangles, rep1.Triangles)
	}

	// All four finishes produce valid GLBs with distinct head roughness/color.
	finishes := []string{"iron", "steel", "gilded", "weathered"}
	seenHeadColors := make(map[[3]float32]bool)
	for _, fin := range finishes {
		mats := mflxMaterials(fin)
		hm := mats["flail_head"]
		key := [3]float32{hm.BaseColor.X, hm.BaseColor.Y, hm.BaseColor.Z}
		if seenHeadColors[key] {
			t.Fatalf("finish %s shares duplicate head color %v", fin, key)
		}
		seenHeadColors[key] = true

		outFin := filepath.Join(dir, "fin_"+fin+".glb")
		var stdout, stderr bytes.Buffer
		if code := Run([]string{"gen", "mesh", "flail", "-finish", fin, "-out", outFin}, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("finish %s exit %d: stderr=%s", fin, code, stderr.String())
		}
	}
}

func TestMeshFlailCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "err.glb")

	cases := [][]string{
		{"gen", "mesh", "flail"},
		{"gen", "mesh", "flail", "extra.glb", "-out", outPath},
		{"gen", "mesh", "flail", "-preset", "unknown", "-out", outPath},
		{"gen", "mesh", "flail", "-finish", "plastic", "-out", outPath},
		{"gen", "mesh", "flail", "-scale", "0", "-out", outPath},
		{"gen", "mesh", "flail", "-scale", "-1.5", "-out", outPath},
		{"gen", "mesh", "flail", "-heads", "0", "-out", outPath},
		{"gen", "mesh", "flail", "-heads", "4", "-out", outPath},
		{"gen", "mesh", "flail", "-links", "3", "-out", outPath},
		{"gen", "mesh", "flail", "-links", "15", "-out", outPath},
		{"gen", "mesh", "flail", "-spikes", "5", "-out", outPath},
		{"gen", "mesh", "flail", "-spikes", "25", "-out", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
