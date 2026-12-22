package meshhy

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

func TestMeshHydroponicsAllStylesAndValidity(t *testing.T) {
	styles := []struct {
		name            string
		wantTiers       int
		minSubmeshes    int
		minHeightMeters float64
	}{
		{"rack", 3, 9, 2.2},
		{"tower", 5, 9, 2.3},
		{"pod", 1, 9, 1.4},
	}

	dir := t.TempDir()
	for _, tc := range styles {
		t.Run(tc.name, func(t *testing.T) {
			outPath := filepath.Join(dir, tc.name+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "mesh", "hydroponics",
				"-style", tc.name,
				"-seed", "42",
				"-json",
				"-o", outPath,
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("style %s failed with exit %d: stderr=%s stdout=%s", tc.name, code, stderr.String(), stdout.String())
			}

			var doc mhydpResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != outPath {
				t.Fatalf("unexpected header: %+v", doc)
			}
			if doc.Style != tc.name || doc.Tiers != tc.wantTiers || !doc.Lit || !doc.Glass || !doc.Plants || !doc.HasEmissive {
				t.Fatalf("unexpected config fields: %+v", doc)
			}
			if doc.Vertices <= 0 || doc.Triangles <= 0 || doc.Submeshes < tc.minSubmeshes {
				t.Fatalf("unexpected mesh stats: verts=%d tris=%d submeshes=%d", doc.Vertices, doc.Triangles, doc.Submeshes)
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-4 {
				t.Fatalf("style %s not grounded on y=0: BoundsMin[1]=%v", tc.name, doc.BoundsMin[1])
			}
			if doc.BoundsMax[1] < tc.minHeightMeters {
				t.Fatalf("style %s too short: BoundsMax[1]=%v, want >= %v", tc.name, doc.BoundsMax[1], tc.minHeightMeters)
			}

			// Verify GLB loads cleanly and preserves all submesh materials.
			data, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read glb: %v", err)
			}
			g, err := gltf.Load(data, nil)
			if err != nil {
				t.Fatalf("gltf.Load failed: %v", err)
			}
			if len(g.Materials) != doc.Submeshes {
				t.Fatalf("glb materials=%d, want submeshes=%d", len(g.Materials), doc.Submeshes)
			}

			// Validate mesh attributes, indices, finite coordinates, and unit normals directly.
			built, _, err := mhydpBuild(mhydpOptions{
				Style:  tc.name,
				Lit:    true,
				Glass:  true,
				Plants: true,
				Seed:   42,
			})
			if err != nil {
				t.Fatalf("mhydpBuild failed: %v", err)
			}
			for _, d := range built.Drawables {
				for _, p := range d.Parts {
					nVerts := uint32(len(p.Mesh.Positions))
					if len(p.Mesh.Normals) != int(nVerts) || len(p.Mesh.UVs) != int(nVerts) {
						t.Fatalf("attribute length mismatch in %s", p.Material.Name)
					}
					if len(p.Mesh.Indices)%3 != 0 {
						t.Fatalf("index count not multiple of 3 in %s", p.Material.Name)
					}
					for _, idx := range p.Mesh.Indices {
						if idx >= nVerts {
							t.Fatalf("index %d out of range [0,%d) in %s", idx, nVerts, p.Material.Name)
						}
					}
					for i, pos := range p.Mesh.Positions {
						if math.IsNaN(float64(pos.X)) || math.IsNaN(float64(pos.Y)) || math.IsNaN(float64(pos.Z)) ||
							math.IsInf(float64(pos.X), 0) || math.IsInf(float64(pos.Y), 0) || math.IsInf(float64(pos.Z), 0) {
							t.Fatalf("non-finite position at %d in %s", i, p.Material.Name)
						}
						n := p.Mesh.Normals[i]
						nl := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
						if math.Abs(nl-1.0) > 1e-3 {
							t.Fatalf("non-unit normal len=%v at %d in %s", nl, i, p.Material.Name)
						}
						uv := p.Mesh.UVs[i]
						if math.IsNaN(float64(uv.X)) || math.IsNaN(float64(uv.Y)) ||
							math.IsInf(float64(uv.X), 0) || math.IsInf(float64(uv.Y), 0) {
							t.Fatalf("non-finite UV at %d in %s", i, p.Material.Name)
						}
					}
				}
			}
		})
	}
}

func TestMeshHydroponicsFlagsAndDeterminism(t *testing.T) {
	dir := t.TempDir()

	// Determinism check: identical inputs produce byte-identical GLBs.
	outA := filepath.Join(dir, "det_a.glb")
	outB := filepath.Join(dir, "det_b.glb")
	for _, out := range []string{outA, outB} {
		var stdout, stderr bytes.Buffer
		if code := Run([]string{
			"gen", "mesh", "hydroponics",
			"-style", "pod",
			"-width", "2.4",
			"-depth", "1.3",
			"-height", "1.7",
			"-seed", "77",
			"-o", out,
		}, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("run failed: exit=%d stderr=%s", code, stderr.String())
		}
		if !strings.Contains(stdout.String(), "style=pod") || !strings.Contains(stdout.String(), "2.40x1.30x1.70m") {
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
		t.Fatalf("expected deterministic byte-identical GLB output")
	}

	// Flag effects: -lit=false disables emissive, -glass=false and -plants=false reduce submeshes & triangles.
	_, repFull, err := mhydpBuild(mhydpOptions{Style: "rack", Tiers: 3, Lit: true, Glass: true, Plants: true, Seed: 1})
	if err != nil {
		t.Fatalf("build full: %v", err)
	}
	_, repUnlit, err := mhydpBuild(mhydpOptions{Style: "rack", Tiers: 3, Lit: false, Glass: true, Plants: true, Seed: 1})
	if err != nil {
		t.Fatalf("build unlit: %v", err)
	}
	if repUnlit.HasEmissive {
		t.Fatalf("expected -lit=false to set HasEmissive=false")
	}

	_, repNoGlass, err := mhydpBuild(mhydpOptions{Style: "pod", Lit: true, Glass: false, Plants: true, Seed: 1})
	if err != nil {
		t.Fatalf("build no glass: %v", err)
	}
	_, repPodFull, err := mhydpBuild(mhydpOptions{Style: "pod", Lit: true, Glass: true, Plants: true, Seed: 1})
	if err != nil {
		t.Fatalf("build pod full: %v", err)
	}
	if repNoGlass.Submeshes >= repPodFull.Submeshes || repNoGlass.Triangles >= repPodFull.Triangles {
		t.Fatalf("expected -glass=false to remove glass submesh: full=(%d,%d) noGlass=(%d,%d)",
			repPodFull.Submeshes, repPodFull.Triangles, repNoGlass.Submeshes, repNoGlass.Triangles)
	}

	_, repNoPlants, err := mhydpBuild(mhydpOptions{Style: "rack", Tiers: 3, Lit: true, Glass: true, Plants: false, Seed: 1})
	if err != nil {
		t.Fatalf("build no plants: %v", err)
	}
	if repNoPlants.Submeshes >= repFull.Submeshes || repNoPlants.Triangles >= repFull.Triangles {
		t.Fatalf("expected -plants=false to reduce submeshes and triangles: full=(%d,%d) noPlants=(%d,%d)",
			repFull.Submeshes, repFull.Triangles, repNoPlants.Submeshes, repNoPlants.Triangles)
	}

	// Tier count increases geometry on tower.
	_, repT2, err := mhydpBuild(mhydpOptions{Style: "tower", Tiers: 2, Lit: true, Glass: true, Plants: true, Seed: 1})
	if err != nil {
		t.Fatalf("build tower 2 tiers: %v", err)
	}
	_, repT6, err := mhydpBuild(mhydpOptions{Style: "tower", Tiers: 6, Lit: true, Glass: true, Plants: true, Seed: 1})
	if err != nil {
		t.Fatalf("build tower 6 tiers: %v", err)
	}
	if repT6.Triangles <= repT2.Triangles {
		t.Fatalf("expected 6 tiers to have more triangles than 2 tiers: t2=%d t6=%d", repT2.Triangles, repT6.Triangles)
	}
}

func TestMeshHydroponicsCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "hydroponics"},
		{"gen", "mesh", "hydroponics", "extra.glb", "-o", outPath},
		{"gen", "mesh", "hydroponics", "-style", "unknown", "-o", outPath},
		{"gen", "mesh", "hydroponics", "-width", "-1", "-o", outPath},
		{"gen", "mesh", "hydroponics", "-depth", "-0.5", "-o", outPath},
		{"gen", "mesh", "hydroponics", "-height", "-2", "-o", outPath},
		{"gen", "mesh", "hydroponics", "-tiers", "-1", "-o", outPath},
		{"gen", "mesh", "hydroponics", "-tiers", "7", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
