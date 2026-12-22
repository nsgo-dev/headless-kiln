package meshcat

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

func TestMeshCathedralArchStylesAndGeometry(t *testing.T) {
	styles := []struct {
		name         string
		minSubmeshes int
	}{
		{"nave", 6},
		{"rose", 6},
		{"cloister", 6},
	}

	dir := t.TempDir()
	for _, tc := range styles {
		t.Run(tc.name, func(t *testing.T) {
			outPath := filepath.Join(dir, tc.name+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "mesh", "cathedralarch",
				"-style", tc.name,
				"-width", "6.4",
				"-depth", "5.0",
				"-height", "9.2",
				"-seed", "7",
				"-json",
				"-o", outPath,
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("style %s failed with exit %d: stderr=%s stdout=%s", tc.name, code, stderr.String(), stdout.String())
			}

			var doc mctaResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != outPath {
				t.Fatalf("unexpected envelope: %+v", doc)
			}
			if doc.Style != tc.name || doc.Stone != "limestone" || !doc.Lit || doc.Segments != mctaDefaultSegments {
				t.Fatalf("unexpected resolved options: %+v", doc)
			}
			if doc.Vertices <= 0 || doc.Triangles <= 0 || doc.Submeshes < tc.minSubmeshes {
				t.Fatalf("unexpected mesh stats: verts=%d tris=%d submeshes=%d", doc.Vertices, doc.Triangles, doc.Submeshes)
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-4 {
				t.Fatalf("expected mesh grounded on y=0, got boundsMin=%v", doc.BoundsMin)
			}
			if doc.BoundsMax[1] <= doc.BoundsMin[1] {
				t.Fatalf("expected positive height, got min=%v max=%v", doc.BoundsMin, doc.BoundsMax)
			}

			data, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read output glb: %v", err)
			}
			g, err := gltf.Load(data, nil)
			if err != nil {
				t.Fatalf("gltf.Load failed: %v", err)
			}
			if len(g.Materials) != doc.Submeshes {
				t.Fatalf("expected %d materials in GLB, got %d", doc.Submeshes, len(g.Materials))
			}

			built, _, err := mctaBuild(mctaOptions{
				style:    tc.name,
				width:    6.4,
				depth:    5.0,
				height:   9.2,
				stone:    "limestone",
				lit:      true,
				segments: 24,
				seed:     7,
			})
			if err != nil {
				t.Fatalf("mctaBuild failed: %v", err)
			}
			for _, d := range built.Drawables {
				for _, p := range d.Parts {
					nVerts := uint32(len(p.Mesh.Positions))
					if nVerts == 0 || len(p.Mesh.Indices) == 0 || len(p.Mesh.Indices)%3 != 0 {
						t.Fatalf("invalid part %s: verts=%d indices=%d", p.Material.Name, nVerts, len(p.Mesh.Indices))
					}
					if len(p.Mesh.Normals) != int(nVerts) || len(p.Mesh.UVs) != int(nVerts) {
						t.Fatalf("mismatched attribute counts in %s", p.Material.Name)
					}
					for i, v := range p.Mesh.Positions {
						if math.IsNaN(float64(v.X)) || math.IsNaN(float64(v.Y)) || math.IsNaN(float64(v.Z)) ||
							math.IsInf(float64(v.X), 0) || math.IsInf(float64(v.Y), 0) || math.IsInf(float64(v.Z), 0) {
							t.Fatalf("non-finite position at %d in %s: %v", i, p.Material.Name, v)
						}
					}
					for i, uv := range p.Mesh.UVs {
						if math.IsNaN(float64(uv.X)) || math.IsNaN(float64(uv.Y)) ||
							math.IsInf(float64(uv.X), 0) || math.IsInf(float64(uv.Y), 0) {
							t.Fatalf("non-finite uv at %d in %s: %v", i, p.Material.Name, uv)
						}
					}
					for i, n := range p.Mesh.Normals {
						l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
						if math.IsNaN(l) || math.Abs(l-1.0) > 1e-2 {
							t.Fatalf("non-unit normal at %d in %s: len=%v", i, p.Material.Name, l)
						}
					}
					for _, idx := range p.Mesh.Indices {
						if idx >= nVerts {
							t.Fatalf("index %d out of range [0,%d) in %s", idx, nVerts, p.Material.Name)
						}
					}
				}
			}
		})
	}
}

func TestMeshCathedralArchFlagsAndDeterminism(t *testing.T) {
	dir := t.TempDir()

	// Verify all stone finishes and plain-text output.
	stones := []string{"limestone", "sandstone", "slate", "marble"}
	for _, st := range stones {
		out := filepath.Join(dir, "arch_"+st+".glb")
		var stdout, stderr bytes.Buffer
		code := Run([]string{
			"gen", "mesh", "cathedralarch",
			"-style", "cloister",
			"-stone", st,
			"-segments", "16",
			"-seed", "19",
			"-o", out,
		}, nil, &stdout, &stderr)
		if code != ExitOK {
			t.Fatalf("stone=%s failed (%d): %s", st, code, stderr.String())
		}
		if !strings.Contains(stdout.String(), "style=cloister") || !strings.Contains(stdout.String(), "stone="+st) {
			t.Fatalf("unexpected plain output: %q", stdout.String())
		}
	}

	// Verify -lit=false omits emissive candle_flame submesh in cloister and nave.
	for _, st := range []string{"nave", "cloister"} {
		_, repOn, err := mctaBuild(mctaOptions{style: st, width: 6, depth: 4.8, height: 9, stone: "limestone", lit: true, segments: 20, seed: 3})
		if err != nil {
			t.Fatalf("%s lit=true: %v", st, err)
		}
		_, repOff, err := mctaBuild(mctaOptions{style: st, width: 6, depth: 4.8, height: 9, stone: "limestone", lit: false, segments: 20, seed: 3})
		if err != nil {
			t.Fatalf("%s lit=false: %v", st, err)
		}
		if repOff.Submeshes >= repOn.Submeshes || repOff.Triangles >= repOn.Triangles {
			t.Fatalf("expected lit=false to omit flame submesh for %s: on=%+v off=%+v", st, repOn, repOff)
		}
	}

	// Verify custom dimensions grow bounds proportionally while keeping grounded y=0.
	_, repSmall, err := mctaBuild(mctaOptions{style: "rose", width: 5, depth: 4, height: 8, stone: "sandstone", lit: true, segments: 18, seed: 5})
	if err != nil {
		t.Fatalf("small rose: %v", err)
	}
	_, repLarge, err := mctaBuild(mctaOptions{style: "rose", width: 9, depth: 6, height: 14, stone: "sandstone", lit: true, segments: 18, seed: 5})
	if err != nil {
		t.Fatalf("large rose: %v", err)
	}
	if math.Abs(repLarge.BoundsMin[1]) > 1e-4 {
		t.Fatalf("large rose not grounded: %v", repLarge.BoundsMin)
	}
	if repLarge.BoundsMax[1] <= repSmall.BoundsMax[1] || (repLarge.BoundsMax[0]-repLarge.BoundsMin[0]) <= (repSmall.BoundsMax[0]-repSmall.BoundsMin[0]) {
		t.Fatalf("expected larger dimensions to increase bounds: small=%v..%v large=%v..%v",
			repSmall.BoundsMin, repSmall.BoundsMax, repLarge.BoundsMin, repLarge.BoundsMax)
	}

	// Verify byte-for-byte determinism across identical runs.
	detA := filepath.Join(dir, "det_a.glb")
	detB := filepath.Join(dir, "det_b.glb")
	for _, out := range []string{detA, detB} {
		var stdout, stderr bytes.Buffer
		if code := Run([]string{
			"gen", "mesh", "cathedralarch",
			"-style", "rose",
			"-width", "7.0",
			"-depth", "4.5",
			"-height", "10.5",
			"-stone", "marble",
			"-segments", "24",
			"-seed", "42",
			"-o", out,
		}, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("determinism run failed (%d): %s", code, stderr.String())
		}
	}
	bytesA, err := os.ReadFile(detA)
	if err != nil {
		t.Fatalf("read detA: %v", err)
	}
	bytesB, err := os.ReadFile(detB)
	if err != nil {
		t.Fatalf("read detB: %v", err)
	}
	if !bytes.Equal(bytesA, bytesB) {
		t.Fatalf("expected identical GLB bytes for same seed/options (lenA=%d lenB=%d)", len(bytesA), len(bytesB))
	}
}

func TestMeshCathedralArchUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "cathedralarch"},
		{"gen", "mesh", "cathedralarch", "extra.glb", "-o", outPath},
		{"gen", "mesh", "cathedralarch", "-style", "unknown", "-o", outPath},
		{"gen", "mesh", "cathedralarch", "-width", "0", "-o", outPath},
		{"gen", "mesh", "cathedralarch", "-depth", "-2", "-o", outPath},
		{"gen", "mesh", "cathedralarch", "-height", "0", "-o", outPath},
		{"gen", "mesh", "cathedralarch", "-stone", "brick", "-o", outPath},
		{"gen", "mesh", "cathedralarch", "-segments", "7", "-o", outPath},
		{"gen", "mesh", "cathedralarch", "-segments", "65", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
