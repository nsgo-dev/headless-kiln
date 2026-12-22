package meshcar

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

func TestMeshCargoTruckAllStylesAndValidity(t *testing.T) {
	styles := []struct {
		name         string
		wantWheels   int
		wantMaterial string
		minSubmeshes int
		minHeight    float64
	}{
		{"military", 6, "olive", 9, 3.00},
		{"boxvan", 4, "white", 9, 3.20},
		{"scifi", 6, "titanium", 9, 3.30},
	}

	dir := t.TempDir()
	for _, tc := range styles {
		t.Run(tc.name, func(t *testing.T) {
			outPath := filepath.Join(dir, tc.name+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "mesh", "cargotruck",
				"-style", tc.name,
				"-seed", "42",
				"-json",
				"-out", outPath,
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("style %s failed with exit %d: stderr=%s stdout=%s", tc.name, code, stderr.String(), stdout.String())
			}

			var doc mcrgtResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != outPath {
				t.Fatalf("unexpected header: %+v", doc)
			}
			if doc.Style != tc.name || doc.Material != tc.wantMaterial || doc.Wheels != tc.wantWheels || doc.Open || !doc.Lit || !doc.HasEmissive {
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

			built, _, err := mcrgtBuild(mcrgtOptions{
				Style: tc.name,
				Lit:   true,
				Seed:  42,
			})
			if err != nil {
				t.Fatalf("mcrgtBuild failed: %v", err)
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

func TestMeshCargoTruckFlagsAndDeterminism(t *testing.T) {
	dir := t.TempDir()

	// Determinism: identical inputs produce byte-identical GLBs (also verifies -o alias).
	outA := filepath.Join(dir, "det_a.glb")
	outB := filepath.Join(dir, "det_b.glb")
	flagSets := [][]string{
		{"gen", "mesh", "cargotruck", "-style", "military", "-material", "desert", "-length", "8.0", "-width", "2.6", "-height", "3.3", "-open", "-seed", "99", "-out", outA},
		{"gen", "mesh", "cargotruck", "-style", "military", "-material", "desert", "-length", "8.0", "-width", "2.6", "-height", "3.3", "-open", "-seed", "99", "-o", outB},
	}
	for _, args := range flagSets {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("run failed: exit=%d stderr=%s", code, stderr.String())
		}
		if !strings.Contains(stdout.String(), "style=military") || !strings.Contains(stdout.String(), "material=desert") || !strings.Contains(stdout.String(), "open=true") {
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

	// Flag effects across all styles: -open extends rear Z bounds, -lit=false removes emissives, -axles 2 vs 3 changes wheel/triangle count.
	for _, style := range []string{"military", "boxvan", "scifi"} {
		_, repClosed, err := mcrgtBuild(mcrgtOptions{Style: style, Open: false, Lit: true, Axles: 3, Seed: 7})
		if err != nil {
			t.Fatalf("build %s closed: %v", style, err)
		}
		_, repOpen, err := mcrgtBuild(mcrgtOptions{Style: style, Open: true, Lit: true, Axles: 3, Seed: 7})
		if err != nil {
			t.Fatalf("build %s open: %v", style, err)
		}
		if repOpen.BoundsMin[2] >= repClosed.BoundsMin[2]-0.15 {
			t.Fatalf("style %s: expected -open=true to extend rear Z bounds: closed=%v open=%v", style, repClosed.BoundsMin[2], repOpen.BoundsMin[2])
		}
		if math.Abs(repOpen.BoundsMin[1]) > 1e-4 {
			t.Fatalf("style %s open not grounded on y=0: BoundsMin[1]=%v", style, repOpen.BoundsMin[1])
		}

		_, repUnlit, err := mcrgtBuild(mcrgtOptions{Style: style, Open: false, Lit: false, Axles: 3, Seed: 7})
		if err != nil {
			t.Fatalf("build %s unlit: %v", style, err)
		}
		if !repClosed.HasEmissive {
			t.Fatalf("style %s with -lit=true should have HasEmissive=true", style)
		}
		if repUnlit.HasEmissive {
			t.Fatalf("style %s with -lit=false should have HasEmissive=false", style)
		}

		_, rep4x4, err := mcrgtBuild(mcrgtOptions{Style: style, Open: false, Lit: true, Axles: 2, Seed: 7})
		if err != nil {
			t.Fatalf("build %s 2-axle: %v", style, err)
		}
		if rep4x4.Wheels != 4 || repClosed.Wheels != 6 {
			t.Fatalf("style %s unexpected wheels: 2-axle=%d 3-axle=%d", style, rep4x4.Wheels, repClosed.Wheels)
		}
		if rep4x4.Triangles >= repClosed.Triangles {
			t.Fatalf("style %s: expected 2-axle to have fewer triangles than 3-axle: 2-axle=%d 3-axle=%d", style, rep4x4.Triangles, repClosed.Triangles)
		}
	}
}

func TestMeshCargoTruckUsageErrors(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "err.glb")
	cases := []struct {
		name string
		args []string
	}{
		{"missing_out", []string{"gen", "mesh", "cargotruck"}},
		{"bad_style", []string{"gen", "mesh", "cargotruck", "-out", out, "-style", "tanker"}},
		{"bad_material", []string{"gen", "mesh", "cargotruck", "-out", out, "-material", "chrome"}},
		{"bad_length_zero", []string{"gen", "mesh", "cargotruck", "-out", out, "-length", "0"}},
		{"bad_length_neg", []string{"gen", "mesh", "cargotruck", "-out", out, "-length", "-5"}},
		{"bad_width_zero", []string{"gen", "mesh", "cargotruck", "-out", out, "-width", "0"}},
		{"bad_height_neg", []string{"gen", "mesh", "cargotruck", "-out", out, "-height", "-2"}},
		{"bad_axles", []string{"gen", "mesh", "cargotruck", "-out", out, "-axles", "4"}},
		{"extra_arg", []string{"gen", "mesh", "cargotruck", "-out", out, "extra"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			code := Run(tc.args, nil, &stdout, &stderr)
			if code != ExitUsage {
				t.Fatalf("case %s: got exit %d, want %d (stderr=%s)", tc.name, code, ExitUsage, stderr.String())
			}
		})
	}

	// Verify -json error envelope on usage error.
	var stdout, stderr bytes.Buffer
	code := Run([]string{"gen", "mesh", "cargotruck", "-json", "-style", "unknown", "-out", out}, nil, &stdout, &stderr)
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
