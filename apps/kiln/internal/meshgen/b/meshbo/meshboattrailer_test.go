package meshbo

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

func TestMeshBoatTrailerAllStylesAndMeshValidity(t *testing.T) {
	styles := []string{"bunk", "tandem", "jetski"}
	dir := t.TempDir()

	for _, style := range styles {
		t.Run(style, func(t *testing.T) {
			outPath := filepath.Join(dir, style+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "mesh", "boattrailer",
				"-style", style,
				"-seed", "42",
				"-json",
				"-o", outPath,
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("gen mesh boattrailer %s exit %d, stderr=%s stdout=%s", style, code, stderr.String(), stdout.String())
			}

			var doc mbtlResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != outPath || doc.Style != style {
				t.Fatalf("unexpected doc: %+v", doc)
			}
			if doc.Vertices <= 0 || doc.Triangles <= 0 || doc.Submeshes < 6 {
				t.Fatalf("expected rich multi-material mesh, got verts=%d tris=%d submeshes=%d",
					doc.Vertices, doc.Triangles, doc.Submeshes)
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-4 {
				t.Fatalf("expected grounded boundsMin.Y=0, got %v", doc.BoundsMin)
			}
			if doc.BoundsMax[1] <= 0.5 {
				t.Fatalf("expected positive trailer height, got boundsMax=%v", doc.BoundsMax)
			}
			if style == "tandem" && (!doc.Spare || !doc.Guides) {
				t.Fatalf("expected tandem default spare=true guides=true, got spare=%t guides=%t", doc.Spare, doc.Guides)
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

			built, _, err := mbtlBuildBoatTrailer(mbtlOptions{
				Style: style,
				Seed:  42,
			})
			if err != nil {
				t.Fatalf("mbtlBuildBoatTrailer: %v", err)
			}
			for _, d := range built.Drawables {
				for _, p := range d.Parts {
					nVerts := len(p.Mesh.Positions)
					if nVerts == 0 || len(p.Mesh.Normals) != nVerts || len(p.Mesh.UVs) != nVerts {
						t.Fatalf("part %s mismatched attribute lengths", p.Material.Name)
					}
					if len(p.Mesh.Indices) == 0 || len(p.Mesh.Indices)%3 != 0 {
						t.Fatalf("part %s invalid index count %d", p.Material.Name, len(p.Mesh.Indices))
					}
					for _, pos := range p.Mesh.Positions {
						if math.IsNaN(float64(pos.X)) || math.IsNaN(float64(pos.Y)) || math.IsNaN(float64(pos.Z)) ||
							math.IsInf(float64(pos.X), 0) || math.IsInf(float64(pos.Y), 0) || math.IsInf(float64(pos.Z), 0) {
							t.Fatalf("part %s non-finite position %v", p.Material.Name, pos)
						}
					}
					for _, n := range p.Mesh.Normals {
						l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
						if math.Abs(l-1.0) > 1e-3 {
							t.Fatalf("part %s non-unit normal %v (len=%v)", p.Material.Name, n, l)
						}
					}
					for _, uv := range p.Mesh.UVs {
						if math.IsNaN(float64(uv.X)) || math.IsNaN(float64(uv.Y)) ||
							math.IsInf(float64(uv.X), 0) || math.IsInf(float64(uv.Y), 0) {
							t.Fatalf("part %s non-finite UV %v", p.Material.Name, uv)
						}
					}
					for _, idx := range p.Mesh.Indices {
						if int(idx) >= nVerts {
							t.Fatalf("part %s index %d out of range [0,%d)", p.Material.Name, idx, nVerts)
						}
					}
				}
			}
		})
	}
}

func TestMeshBoatTrailerDeterminismAndFlags(t *testing.T) {
	dir := t.TempDir()

	// Determinism: identical flags and seed produce byte-identical GLBs.
	outA := filepath.Join(dir, "det_a.glb")
	outB := filepath.Join(dir, "det_b.glb")
	for _, out := range []string{outA, outB} {
		var stdout, stderr bytes.Buffer
		if code := Run([]string{
			"gen", "mesh", "boattrailer",
			"-style", "bunk",
			"-width", "2.35",
			"-depth", "6.20",
			"-height", "1.45",
			"-spare=true",
			"-guides=true",
			"-seed", "99",
			"-o", out,
		}, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("determinism run failed (%d): stderr=%s", code, stderr.String())
		}
		if !strings.Contains(stdout.String(), "style=bunk") || !strings.Contains(stdout.String(), "spare=true") {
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
		t.Fatalf("expected byte-identical deterministic GLBs, got %d vs %d bytes", len(bytesA), len(bytesB))
	}

	// Toggling spare and guides changes vertex count.
	tr, fa := true, false
	_, repOn, err := mbtlBuildBoatTrailer(mbtlOptions{Style: "bunk", Spare: &tr, Guides: &tr, Seed: 7})
	if err != nil {
		t.Fatalf("build on: %v", err)
	}
	_, repOff, err := mbtlBuildBoatTrailer(mbtlOptions{Style: "bunk", Spare: &fa, Guides: &fa, Seed: 7})
	if err != nil {
		t.Fatalf("build off: %v", err)
	}
	if repOff.Vertices >= repOn.Vertices {
		t.Fatalf("expected fewer vertices with spare=false guides=false, got off=%d on=%d", repOff.Vertices, repOn.Vertices)
	}

	// Tandem trailer has more geometry than compact jetski dolly.
	_, repTandem, err := mbtlBuildBoatTrailer(mbtlOptions{Style: "tandem", Seed: 1})
	if err != nil {
		t.Fatalf("build tandem: %v", err)
	}
	_, repJetski, err := mbtlBuildBoatTrailer(mbtlOptions{Style: "jetski", Seed: 1})
	if err != nil {
		t.Fatalf("build jetski: %v", err)
	}
	if repTandem.Triangles <= repJetski.Triangles {
		t.Fatalf("expected tandem triangles (%d) > jetski triangles (%d)", repTandem.Triangles, repJetski.Triangles)
	}
}

func TestMeshBoatTrailerUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "boattrailer"},
		{"gen", "mesh", "boattrailer", "extra.glb", "-o", outPath},
		{"gen", "mesh", "boattrailer", "-style", "unknown", "-o", outPath},
		{"gen", "mesh", "boattrailer", "-width", "0", "-o", outPath},
		{"gen", "mesh", "boattrailer", "-width", "-2", "-o", outPath},
		{"gen", "mesh", "boattrailer", "-depth", "0", "-o", outPath},
		{"gen", "mesh", "boattrailer", "-depth", "-5", "-o", outPath},
		{"gen", "mesh", "boattrailer", "-height", "0", "-o", outPath},
		{"gen", "mesh", "boattrailer", "-height", "-1", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
