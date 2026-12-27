package meshsu

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestMeshDropCrateAllStylesAndValidity(t *testing.T) {
	styles := []struct {
		name         string
		minSubmeshes int
		minHeight    float64
	}{
		{"orbital", 6, 1.15},
		{"airdrop", 6, 1.15},
		{"medical", 6, 1.25},
	}

	dir := t.TempDir()
	for _, tc := range styles {
		t.Run(tc.name, func(t *testing.T) {
			outPath := filepath.Join(dir, tc.name+".glb")
			var stdout, stderr bytes.Buffer
			code := clikit.Run([]*clikit.Command{mdprcCommand}, []string{
				"gen", "mesh", "supplydrop",
				"-style", tc.name,
				"-seed", "42",
				"-json",
				"-o", outPath,
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("style %s failed with exit %d: stderr=%s stdout=%s", tc.name, code, stderr.String(), stdout.String())
			}

			var doc mdprcResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != outPath {
				t.Fatalf("unexpected header: %+v", doc)
			}
			if doc.Style != tc.name || !doc.Beacon || !doc.Harness || !doc.HasEmissive {
				t.Fatalf("unexpected metadata: %+v", doc)
			}
			if doc.Vertices <= 0 || doc.Triangles <= 0 || doc.Submeshes < tc.minSubmeshes {
				t.Fatalf("unexpected mesh stats: verts=%d tris=%d submeshes=%d", doc.Vertices, doc.Triangles, doc.Submeshes)
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-4 {
				t.Fatalf("style %s not grounded on y=0: BoundsMin[1]=%v", tc.name, doc.BoundsMin[1])
			}
			if doc.BoundsMax[1] < tc.minHeight {
				t.Fatalf("style %s too short: BoundsMax[1]=%v, want >= %v", tc.name, doc.BoundsMax[1], tc.minHeight)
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
				t.Fatalf("glb materials=%d, want submeshes=%d", len(g.Materials), doc.Submeshes)
			}

			built, _, err := mdprcBuild(mdprcOptions{
				Style:   tc.name,
				Width:   mdprcDefaultWidth,
				Depth:   mdprcDefaultDepth,
				Height:  mdprcDefaultHeight,
				LidOpen: 0.5,
				Beacon:  true,
				Harness: true,
				Seed:    42,
			})
			if err != nil {
				t.Fatalf("mdprcBuild failed: %v", err)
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
						uv := p.Mesh.UVs[i]
						if math.IsNaN(float64(uv.X)) || math.IsNaN(float64(uv.Y)) ||
							math.IsInf(float64(uv.X), 0) || math.IsInf(float64(uv.Y), 0) {
							t.Fatalf("non-finite uv at %d in %s", i, p.Material.Name)
						}
						n := p.Mesh.Normals[i]
						nl := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
						if math.Abs(nl-1.0) > 1e-3 {
							t.Fatalf("non-unit normal len=%v at %d in %s", nl, i, p.Material.Name)
						}
					}
				}
			}
		})
	}
}

func TestMeshDropCrateFlagsAndDeterminism(t *testing.T) {
	dir := t.TempDir()

	// Determinism: identical inputs produce byte-identical GLBs.
	outA := filepath.Join(dir, "det_a.glb")
	outB := filepath.Join(dir, "det_b.glb")
	for _, out := range []string{outA, outB} {
		var stdout, stderr bytes.Buffer
		if code := clikit.Run([]*clikit.Command{mdprcCommand}, []string{
			"gen", "mesh", "supplydrop",
			"-style", "orbital",
			"-width", "1.4",
			"-depth", "1.2",
			"-height", "1.3",
			"-open", "0.35",
			"-seed", "99",
			"-o", out,
		}, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("run failed: exit=%d stderr=%s", code, stderr.String())
		}
		if !strings.Contains(stdout.String(), "style=orbital") || !strings.Contains(stdout.String(), "lidOpen=0.35") {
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

	// Flag effects: -beacon=false and -harness=false reduce triangles.
	_, repFull, err := mdprcBuild(mdprcOptions{Style: "airdrop", Width: 1.2, Depth: 1.0, Height: 1.1, Beacon: true, Harness: true, Seed: 7})
	if err != nil {
		t.Fatalf("build full: %v", err)
	}
	_, repNoBeacon, err := mdprcBuild(mdprcOptions{Style: "airdrop", Width: 1.2, Depth: 1.0, Height: 1.1, Beacon: false, Harness: true, Seed: 7})
	if err != nil {
		t.Fatalf("build no beacon: %v", err)
	}
	_, repNoHarness, err := mdprcBuild(mdprcOptions{Style: "airdrop", Width: 1.2, Depth: 1.0, Height: 1.1, Beacon: true, Harness: false, Seed: 7})
	if err != nil {
		t.Fatalf("build no harness: %v", err)
	}
	if repNoBeacon.Triangles >= repFull.Triangles {
		t.Fatalf("expected -beacon=false to reduce triangles: full=%d, noBeacon=%d", repFull.Triangles, repNoBeacon.Triangles)
	}
	if repNoBeacon.HasEmissive {
		t.Fatalf("expected airdrop with -beacon=false to have HasEmissive=false")
	}
	if repNoHarness.Triangles >= repFull.Triangles {
		t.Fatalf("expected -harness=false to reduce triangles: full=%d, noHarness=%d", repFull.Triangles, repNoHarness.Triangles)
	}

	// Flag effect: -open adds interior detail and changes bounds while staying grounded on y=0.
	_, repClosed, err := mdprcBuild(mdprcOptions{Style: "medical", Width: 1.2, Depth: 1.0, Height: 1.1, LidOpen: 0.0, Beacon: true, Harness: true, Seed: 1})
	if err != nil {
		t.Fatalf("build closed: %v", err)
	}
	_, repOpen, err := mdprcBuild(mdprcOptions{Style: "medical", Width: 1.2, Depth: 1.0, Height: 1.1, LidOpen: 0.8, Beacon: true, Harness: true, Seed: 1})
	if err != nil {
		t.Fatalf("build open: %v", err)
	}
	if repOpen.Triangles <= repClosed.Triangles {
		t.Fatalf("expected -open to expose interior trays and increase triangles: closed=%d, open=%d", repClosed.Triangles, repOpen.Triangles)
	}
	if math.Abs(repOpen.BoundsMin[1]) > 1e-4 {
		t.Fatalf("open medical crate not grounded on y=0: BoundsMin[1]=%v", repOpen.BoundsMin[1])
	}
	if repOpen.BoundsMax[1] <= repClosed.BoundsMax[1] {
		t.Fatalf("expected open lid to raise max Y: closed=%v, open=%v", repClosed.BoundsMax[1], repOpen.BoundsMax[1])
	}
}

func TestMeshDropCrateUsageErrors(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "err.glb")
	cases := []struct {
		name string
		args []string
	}{
		{"missing_out", []string{"gen", "mesh", "supplydrop"}},
		{"bad_style", []string{"gen", "mesh", "supplydrop", "-o", out, "-style", "cargo"}},
		{"bad_width", []string{"gen", "mesh", "supplydrop", "-o", out, "-width", "0"}},
		{"bad_depth", []string{"gen", "mesh", "supplydrop", "-o", out, "-depth", "-1"}},
		{"bad_height", []string{"gen", "mesh", "supplydrop", "-o", out, "-height", "0"}},
		{"bad_lid_open", []string{"gen", "mesh", "supplydrop", "-o", out, "-open", "1.5"}},
		{"extra_arg", []string{"gen", "mesh", "supplydrop", "-o", out, "extra"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			code := clikit.Run([]*clikit.Command{mdprcCommand}, tc.args, nil, &stdout, &stderr)
			if code != ExitUsage {
				t.Fatalf("case %s: got exit %d, want %d (stderr=%s)", tc.name, code, ExitUsage, stderr.String())
			}
		})
	}

	// Verify -json error envelope on usage error.
	var stdout, stderr bytes.Buffer
	code := clikit.Run([]*clikit.Command{mdprcCommand}, []string{"gen", "mesh", "supplydrop", "-json", "-style", "unknown", "-o", out}, nil, &stdout, &stderr)
	if code != ExitUsage {
		t.Fatalf("json error exit=%d, want %d", code, ExitUsage)
	}
	var res clikit.Result
	if err := json.Unmarshal(stdout.Bytes(), &res); err != nil {
		t.Fatalf("unmarshal json error: %v\n%s", err, stdout.String())
	}
	if res.OK || res.Error == "" {
		t.Fatalf("expected error envelope, got %+v", res)
	}
}
