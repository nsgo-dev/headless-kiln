package meshsk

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

func TestMeshSkateparkStylesAndValidity(t *testing.T) {
	styles := []struct {
		name         string
		minSubmeshes int
	}{
		{"quarterpipe", 6},
		{"funbox", 6},
		{"plaza", 6},
	}

	dir := t.TempDir()
	for _, tc := range styles {
		t.Run(tc.name, func(t *testing.T) {
			outPath := filepath.Join(dir, tc.name+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "mesh", "skatepark",
				"-style", tc.name,
				"-width", "4.0",
				"-depth", "3.6",
				"-height", "1.3",
				"-rails=true",
				"-segments", "16",
				"-seed", "42",
				"-json",
				"-o", outPath,
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("style %s exit %d: stderr=%s stdout=%s", tc.name, code, stderr.String(), stdout.String())
			}

			var doc mskpqResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != outPath || doc.Style != tc.name {
				t.Fatalf("unexpected header: %+v", doc)
			}
			if doc.Vertices <= 0 || doc.Triangles <= 0 || doc.Submeshes < tc.minSubmeshes {
				t.Fatalf("unexpected geometry stats: verts=%d tris=%d submeshes=%d", doc.Vertices, doc.Triangles, doc.Submeshes)
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-4 {
				t.Fatalf("expected grounded boundsMin.Y=0, got %v", doc.BoundsMin)
			}
			if doc.BoundsMax[1] < 1.2 {
				t.Fatalf("expected obstacle height >= 1.2m, got %v", doc.BoundsMax)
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
				t.Fatalf("expected %d materials in GLB, got %d", doc.Submeshes, len(g.Materials))
			}

			// Validate built mesh invariants (indices in bounds, finite coords/UVs, unit normals).
			built, _, err := mskpqBuildModel(mskpqOptions{
				Style:    tc.name,
				Width:    4.0,
				Depth:    3.6,
				Height:   1.3,
				Rails:    true,
				Segments: 16,
				Seed:     42,
			})
			if err != nil {
				t.Fatalf("mskpqBuildModel failed: %v", err)
			}
			for _, d := range built.Drawables {
				for _, p := range d.Parts {
					nVerts := len(p.Mesh.Positions)
					if len(p.Mesh.Normals) != nVerts || len(p.Mesh.UVs) != nVerts {
						t.Fatalf("attribute length mismatch: pos=%d norm=%d uv=%d", nVerts, len(p.Mesh.Normals), len(p.Mesh.UVs))
					}
					if len(p.Mesh.Indices)%3 != 0 || len(p.Mesh.Indices) == 0 {
						t.Fatalf("invalid index count %d", len(p.Mesh.Indices))
					}
					for _, idx := range p.Mesh.Indices {
						if int(idx) >= nVerts {
							t.Fatalf("index %d out of range [0, %d)", idx, nVerts)
						}
					}
					for _, v := range p.Mesh.Positions {
						if !mskpqIsFinite(float64(v.X)) || !mskpqIsFinite(float64(v.Y)) || !mskpqIsFinite(float64(v.Z)) {
							t.Fatalf("non-finite position %v", v)
						}
					}
					for _, uv := range p.Mesh.UVs {
						if !mskpqIsFinite(float64(uv.X)) || !mskpqIsFinite(float64(uv.Y)) {
							t.Fatalf("non-finite uv %v", uv)
						}
					}
					for _, n := range p.Mesh.Normals {
						l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
						if math.IsNaN(l) || math.Abs(l-1.0) > 1e-3 {
							t.Fatalf("non-unit normal %v (len=%v)", n, l)
						}
					}
				}
			}
		})
	}
}

func TestMeshSkateparkFlagsAndDeterminism(t *testing.T) {
	dir := t.TempDir()

	// Determinism: identical seed and options must produce byte-identical GLBs.
	outA := filepath.Join(dir, "det_a.glb")
	outB := filepath.Join(dir, "det_b.glb")
	for _, out := range []string{outA, outB} {
		var stdout, stderr bytes.Buffer
		code := Run([]string{
			"gen", "mesh", "skatepark",
			"-style", "quarterpipe",
			"-seed", "77",
			"-o", out,
		}, nil, &stdout, &stderr)
		if code != ExitOK {
			t.Fatalf("determinism run failed: exit=%d stderr=%s", code, stderr.String())
		}
		if !strings.Contains(stdout.String(), out) || !strings.Contains(stdout.String(), "style=quarterpipe") {
			t.Fatalf("unexpected plain stdout: %q", stdout.String())
		}
	}
	bytesA, err := os.ReadFile(outA)
	if err != nil {
		t.Fatalf("read det_a: %v", err)
	}
	bytesB, err := os.ReadFile(outB)
	if err != nil {
		t.Fatalf("read det_b: %v", err)
	}
	if !bytes.Equal(bytesA, bytesB) {
		t.Fatalf("expected byte-identical deterministic GLBs, sizes %d vs %d", len(bytesA), len(bytesB))
	}

	// -rails variation: toggling rails off must reduce triangle count across all styles.
	for _, style := range []string{"quarterpipe", "funbox", "plaza"} {
		_, repWith, err := mskpqBuildModel(mskpqOptions{
			Style: style, Width: 3.6, Depth: 3.2, Height: 1.2, Rails: true, Segments: 12, Seed: 5,
		})
		if err != nil {
			t.Fatalf("%s with rails: %v", style, err)
		}
		_, repNo, err := mskpqBuildModel(mskpqOptions{
			Style: style, Width: 3.6, Depth: 3.2, Height: 1.2, Rails: false, Segments: 12, Seed: 5,
		})
		if err != nil {
			t.Fatalf("%s without rails: %v", style, err)
		}
		if repNo.Triangles >= repWith.Triangles {
			t.Fatalf("%s: expected fewer triangles without rails (%d >= %d)", style, repNo.Triangles, repWith.Triangles)
		}
		if math.Abs(repNo.BoundsMin[1]) > 1e-4 {
			t.Fatalf("%s without rails not grounded: %v", style, repNo.BoundsMin)
		}
	}

	// -segments variation: higher segments must increase geometry detail.
	_, repLow, err := mskpqBuildModel(mskpqOptions{
		Style: "quarterpipe", Width: 3.6, Depth: 3.2, Height: 1.2, Rails: true, Segments: 8, Seed: 1,
	})
	if err != nil {
		t.Fatalf("low segments: %v", err)
	}
	_, repHigh, err := mskpqBuildModel(mskpqOptions{
		Style: "quarterpipe", Width: 3.6, Depth: 3.2, Height: 1.2, Rails: true, Segments: 28, Seed: 1,
	})
	if err != nil {
		t.Fatalf("high segments: %v", err)
	}
	if repHigh.Triangles <= repLow.Triangles {
		t.Fatalf("expected more triangles with higher segments (%d <= %d)", repHigh.Triangles, repLow.Triangles)
	}
}

func TestMeshSkateparkCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "skatepark"},
		{"gen", "mesh", "skatepark", "extra.glb", "-o", outPath},
		{"gen", "mesh", "skatepark", "-style", "halfpipe", "-o", outPath},
		{"gen", "mesh", "skatepark", "-width", "0", "-o", outPath},
		{"gen", "mesh", "skatepark", "-width", "-2", "-o", outPath},
		{"gen", "mesh", "skatepark", "-depth", "0", "-o", outPath},
		{"gen", "mesh", "skatepark", "-height", "-1", "-o", outPath},
		{"gen", "mesh", "skatepark", "-segments", "5", "-o", outPath},
		{"gen", "mesh", "skatepark", "-segments", "49", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
