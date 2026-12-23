package meshk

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

func TestMeshKayakRackAllStyles(t *testing.T) {
	styles := []string{"lakeside", "marina", "canoe"}
	for _, style := range styles {
		t.Run(style, func(t *testing.T) {
			built, rep, err := mkyrkBuild(mkyrkOptions{
				Style:   style,
				Width:   2.4,
				Depth:   1.1,
				Height:  2.1,
				Tiers:   3,
				Paddles: true,
				Seed:    42,
			})
			if err != nil {
				t.Fatalf("mkyrkBuild(%s): %v", style, err)
			}
			if rep.Style != style {
				t.Fatalf("style=%q, want %q", rep.Style, style)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 || rep.Submeshes < 6 {
				t.Fatalf("unexpected counts for %s: verts=%d tris=%d submeshes=%d", style, rep.Vertices, rep.Triangles, rep.Submeshes)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-4 {
				t.Fatalf("%s not grounded on y=0: boundsMin=%v", style, rep.BoundsMin)
			}
			if rep.BoundsMax[1] <= 1.5 {
				t.Fatalf("%s unexpectedly flat: boundsMax=%v", style, rep.BoundsMax)
			}

			// Validate every part's mesh geometry (finite positions, unit normals, finite UVs, valid indices).
			for _, d := range built.Drawables {
				for _, p := range d.Parts {
					nVerts := len(p.Mesh.Positions)
					if nVerts == 0 {
						t.Fatalf("%s part %q has 0 vertices", style, p.Material.Name)
					}
					if len(p.Mesh.Normals) != nVerts || len(p.Mesh.UVs) != nVerts {
						t.Fatalf("%s part %q attribute length mismatch: pos=%d norm=%d uv=%d",
							style, p.Material.Name, nVerts, len(p.Mesh.Normals), len(p.Mesh.UVs))
					}
					if len(p.Mesh.Indices) == 0 || len(p.Mesh.Indices)%3 != 0 {
						t.Fatalf("%s part %q invalid index count %d", style, p.Material.Name, len(p.Mesh.Indices))
					}
					for i, v := range p.Mesh.Positions {
						if math.IsNaN(float64(v.X)) || math.IsInf(float64(v.X), 0) ||
							math.IsNaN(float64(v.Y)) || math.IsInf(float64(v.Y), 0) ||
							math.IsNaN(float64(v.Z)) || math.IsInf(float64(v.Z), 0) {
							t.Fatalf("%s part %q non-finite pos[%d]=%v", style, p.Material.Name, i, v)
						}
					}
					for i, n := range p.Mesh.Normals {
						l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
						if math.IsNaN(l) || math.Abs(l-1.0) > 1e-3 {
							t.Fatalf("%s part %q non-unit normal[%d] len=%v", style, p.Material.Name, i, l)
						}
					}
					for i, uv := range p.Mesh.UVs {
						if math.IsNaN(float64(uv.X)) || math.IsInf(float64(uv.X), 0) ||
							math.IsNaN(float64(uv.Y)) || math.IsInf(float64(uv.Y), 0) {
							t.Fatalf("%s part %q non-finite uv[%d]=%v", style, p.Material.Name, i, uv)
						}
					}
					for i, idx := range p.Mesh.Indices {
						if int(idx) >= nVerts {
							t.Fatalf("%s part %q index[%d]=%d out of range [0,%d)", style, p.Material.Name, i, idx, nVerts)
						}
					}
				}
			}
		})
	}
}

func TestMeshKayakRackTiersAndPaddlesVariations(t *testing.T) {
	_, rep1, err := mkyrkBuild(mkyrkOptions{
		Style:   "lakeside",
		Width:   2.4,
		Depth:   1.1,
		Height:  2.1,
		Tiers:   1,
		Paddles: false,
		Seed:    7,
	})
	if err != nil {
		t.Fatalf("tiers=1 paddles=false build: %v", err)
	}

	_, rep4, err := mkyrkBuild(mkyrkOptions{
		Style:   "lakeside",
		Width:   2.4,
		Depth:   1.1,
		Height:  2.4,
		Tiers:   4,
		Paddles: false,
		Seed:    7,
	})
	if err != nil {
		t.Fatalf("tiers=4 paddles=false build: %v", err)
	}
	if rep4.Triangles <= rep1.Triangles {
		t.Fatalf("expected more triangles for 4 tiers than 1 tier: t4=%d t1=%d", rep4.Triangles, rep1.Triangles)
	}

	_, rep4Paddles, err := mkyrkBuild(mkyrkOptions{
		Style:   "lakeside",
		Width:   2.4,
		Depth:   1.1,
		Height:  2.4,
		Tiers:   4,
		Paddles: true,
		Seed:    7,
	})
	if err != nil {
		t.Fatalf("tiers=4 paddles=true build: %v", err)
	}
	if rep4Paddles.Triangles <= rep4.Triangles {
		t.Fatalf("expected more triangles with paddles enabled: with=%d without=%d", rep4Paddles.Triangles, rep4.Triangles)
	}
}

func TestMeshKayakRackDeterminism(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")

	opts := mkyrkOptions{
		Style:   "canoe",
		Width:   2.6,
		Depth:   1.2,
		Height:  2.3,
		Tiers:   3,
		Paddles: true,
		Seed:    99,
	}
	if _, err := mkyrkWriteGLB(outA, opts); err != nil {
		t.Fatalf("write A: %v", err)
	}
	if _, err := mkyrkWriteGLB(outB, opts); err != nil {
		t.Fatalf("write B: %v", err)
	}
	dataA, err := os.ReadFile(outA)
	if err != nil {
		t.Fatalf("read A: %v", err)
	}
	dataB, err := os.ReadFile(outB)
	if err != nil {
		t.Fatalf("read B: %v", err)
	}
	if !bytes.Equal(dataA, dataB) {
		t.Fatalf("expected deterministic byte-identical GLB output (%d vs %d bytes)", len(dataA), len(dataB))
	}
}

func TestMeshKayakRackCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outLakeside := filepath.Join(dir, "lakeside.glb")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "kayakrack",
		"-style", "lakeside",
		"-width", "2.5",
		"-depth", "1.15",
		"-height", "2.2",
		"-tiers", "3",
		"-paddles=true",
		"-seed", "12",
		"-json",
		"-o", outLakeside,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh kayakrack lakeside exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mkyrkResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outLakeside ||
		doc.Style != "lakeside" || doc.Tiers != 3 || !doc.Paddles ||
		doc.Submeshes < 6 || doc.Vertices <= 0 || doc.Triangles <= 0 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if math.Abs(doc.BoundsMin[1]) > 1e-4 {
		t.Fatalf("expected grounded boundsMin.Y=0, got %v", doc.BoundsMin)
	}

	data, err := os.ReadFile(outLakeside)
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

	// Plain text run for marina style.
	outMarina := filepath.Join(dir, "marina.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "kayakrack",
		"-style", "marina",
		"-tiers", "2",
		"-paddles=false",
		"-o", outMarina,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh kayakrack marina exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outMarina) || !strings.Contains(stdout.String(), "style=marina") || !strings.Contains(stdout.String(), "tiers=2") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshKayakRackCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "kayakrack"},
		{"gen", "mesh", "kayakrack", "extra.glb", "-o", outPath},
		{"gen", "mesh", "kayakrack", "-style", "unknown", "-o", outPath},
		{"gen", "mesh", "kayakrack", "-width", "0", "-o", outPath},
		{"gen", "mesh", "kayakrack", "-width", "-2", "-o", outPath},
		{"gen", "mesh", "kayakrack", "-depth", "0", "-o", outPath},
		{"gen", "mesh", "kayakrack", "-height", "-1", "-o", outPath},
		{"gen", "mesh", "kayakrack", "-tiers", "0", "-o", outPath},
		{"gen", "mesh", "kayakrack", "-tiers", "5", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
