package meshbi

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

func TestMeshBioLabAllStylesAndValidity(t *testing.T) {
	styles := []struct {
		name            string
		minSubmeshes    int
		minHeightMeters float64
	}{
		{"bench", 7, 1.7},
		{"chamber", 7, 2.5},
		{"sequencer", 7, 1.6},
	}

	dir := t.TempDir()
	for _, tc := range styles {
		t.Run(tc.name, func(t *testing.T) {
			outPath := filepath.Join(dir, tc.name+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "mesh", "biolab",
				"-style", tc.name,
				"-seed", "42",
				"-json",
				"-o", outPath,
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("style %s failed with exit %d: stderr=%s stdout=%s", tc.name, code, stderr.String(), stdout.String())
			}

			var doc mblbBioResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != outPath {
				t.Fatalf("unexpected header: %+v", doc)
			}
			if doc.Style != tc.name {
				t.Fatalf("style mismatch: got %q, want %q", doc.Style, tc.name)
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

			// Verify GLB loads cleanly and has expected materials.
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

			// Validate underlying mesh buffers directly via mblbBuild.
			built, _, err := mblbBuild(mblbOptions{
				Style:    tc.name,
				Vials:    6,
				Monitors: true,
				Glass:    true,
				Seed:     42,
			})
			if err != nil {
				t.Fatalf("mblbBuild failed: %v", err)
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
							t.Fatalf("non-finite uv at %d in %s", i, p.Material.Name)
						}
					}
				}
			}
		})
	}
}

func TestMeshBioLabFlagsAndDeterminism(t *testing.T) {
	dir := t.TempDir()

	// Determinism check: identical inputs produce byte-identical GLBs.
	outA := filepath.Join(dir, "det_a.glb")
	outB := filepath.Join(dir, "det_b.glb")
	for _, out := range []string{outA, outB} {
		var stdout, stderr bytes.Buffer
		if code := Run([]string{
			"gen", "mesh", "biolab",
			"-style", "sequencer",
			"-width", "1.8",
			"-depth", "1.0",
			"-height", "1.9",
			"-vials", "8",
			"-seed", "77",
			"-o", out,
		}, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("run failed: exit=%d stderr=%s", code, stderr.String())
		}
		if !strings.Contains(stdout.String(), "style=sequencer") || !strings.Contains(stdout.String(), "vials=8") {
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

	// Flag effects: -monitors=false, -glass=false, and -vials=0 reduce triangles.
	_, repFull, err := mblbBuild(mblbOptions{Style: "bench", Vials: 6, Monitors: true, Glass: true, Seed: 1})
	if err != nil {
		t.Fatalf("build full: %v", err)
	}
	_, repNoMonitors, err := mblbBuild(mblbOptions{Style: "bench", Vials: 6, Monitors: false, Glass: true, Seed: 1})
	if err != nil {
		t.Fatalf("build no monitors: %v", err)
	}
	_, repNoGlass, err := mblbBuild(mblbOptions{Style: "bench", Vials: 6, Monitors: true, Glass: false, Seed: 1})
	if err != nil {
		t.Fatalf("build no glass: %v", err)
	}
	_, repNoVials, err := mblbBuild(mblbOptions{Style: "bench", Vials: 0, Monitors: true, Glass: true, Seed: 1})
	if err != nil {
		t.Fatalf("build no vials: %v", err)
	}
	if repNoMonitors.Triangles >= repFull.Triangles {
		t.Fatalf("expected -monitors=false to reduce triangles: full=%d, noMonitors=%d", repFull.Triangles, repNoMonitors.Triangles)
	}
	if repNoGlass.Triangles >= repFull.Triangles || repNoGlass.Submeshes >= repFull.Submeshes {
		t.Fatalf("expected -glass=false to remove glass submesh: full=(%d,%d), noGlass=(%d,%d)", repFull.Triangles, repFull.Submeshes, repNoGlass.Triangles, repNoGlass.Submeshes)
	}
	if repNoVials.Triangles >= repFull.Triangles {
		t.Fatalf("expected -vials=0 to reduce triangles: full=%d, noVials=%d", repFull.Triangles, repNoVials.Triangles)
	}

	// Custom dimensions on chamber reflect in bounds.
	_, repTall, err := mblbBuild(mblbOptions{Style: "chamber", Width: 1.8, Depth: 1.8, Height: 3.4, Vials: 4, Monitors: true, Glass: true, Seed: 5})
	if err != nil {
		t.Fatalf("build tall chamber: %v", err)
	}
	if repTall.BoundsMax[1] < 3.3 || math.Abs(repTall.BoundsMin[1]) > 1e-4 {
		t.Fatalf("unexpected tall chamber bounds: min=%v max=%v", repTall.BoundsMin, repTall.BoundsMax)
	}
}

func TestMeshBioLabCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "biolab"},
		{"gen", "mesh", "biolab", "extra.glb", "-o", outPath},
		{"gen", "mesh", "biolab", "-style", "unknown", "-o", outPath},
		{"gen", "mesh", "biolab", "-width", "-1", "-o", outPath},
		{"gen", "mesh", "biolab", "-depth", "-0.5", "-o", outPath},
		{"gen", "mesh", "biolab", "-height", "-2", "-o", outPath},
		{"gen", "mesh", "biolab", "-vials", "-1", "-o", outPath},
		{"gen", "mesh", "biolab", "-vials", "13", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
