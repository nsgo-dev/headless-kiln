package meshcl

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

func TestMeshClimbingFrameAllStyles(t *testing.T) {
	styles := []string{"dome", "monkeybars", "tower"}
	for _, style := range styles {
		t.Run(style, func(t *testing.T) {
			built, rep, err := mclmfBuild(mclmfOptions{
				Style:  style,
				Width:  3.4,
				Depth:  3.2,
				Height: 2.3,
				Rungs:  8,
				Seed:   42,
			})
			if err != nil {
				t.Fatalf("mclmfBuild(%s): %v", style, err)
			}
			if rep.Style != style {
				t.Fatalf("style=%q, want %q", rep.Style, style)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 || rep.Submeshes < 5 {
				t.Fatalf("unexpected counts for %s: verts=%d tris=%d submeshes=%d", style, rep.Vertices, rep.Triangles, rep.Submeshes)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-4 {
				t.Fatalf("%s not grounded on y=0: boundsMin=%v", style, rep.BoundsMin)
			}
			if rep.BoundsMax[1] <= 1.0 {
				t.Fatalf("%s unexpectedly flat: boundsMax=%v", style, rep.BoundsMax)
			}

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
						if math.Abs(l-1.0) > 1e-3 {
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

			// Verify GLB round-trip for every style.
			outPath := filepath.Join(t.TempDir(), style+".glb")
			if _, err := mclmfWriteGLB(outPath, mclmfOptions{
				Style:  style,
				Width:  3.4,
				Depth:  3.2,
				Height: 2.3,
				Rungs:  8,
				Seed:   42,
			}); err != nil {
				t.Fatalf("mclmfWriteGLB(%s): %v", style, err)
			}
			data, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read %s glb: %v", style, err)
			}
			g, err := gltf.Load(data, nil)
			if err != nil {
				t.Fatalf("gltf.Load(%s): %v", style, err)
			}
			if len(g.Materials) != rep.Submeshes {
				t.Fatalf("%s glb materials=%d, want %d", style, len(g.Materials), rep.Submeshes)
			}
		})
	}
}

func TestMeshClimbingFrameRungsVariation(t *testing.T) {
	for _, style := range []string{"dome", "monkeybars", "tower"} {
		_, lowRep, err := mclmfBuild(mclmfOptions{
			Style:  style,
			Width:  3.2,
			Depth:  3.2,
			Height: 2.2,
			Rungs:  4,
			Seed:   7,
		})
		if err != nil {
			t.Fatalf("%s low rungs: %v", style, err)
		}
		_, highRep, err := mclmfBuild(mclmfOptions{
			Style:  style,
			Width:  3.2,
			Depth:  3.2,
			Height: 2.2,
			Rungs:  14,
			Seed:   7,
		})
		if err != nil {
			t.Fatalf("%s high rungs: %v", style, err)
		}
		if highRep.Triangles <= lowRep.Triangles {
			t.Fatalf("%s expected more triangles for rungs=14 (%d) than rungs=4 (%d)", style, highRep.Triangles, lowRep.Triangles)
		}
	}
}

func TestMeshClimbingFrameDeterminism(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")

	opts := mclmfOptions{
		Style:  "tower",
		Width:  3.8,
		Depth:  3.0,
		Height: 2.6,
		Rungs:  10,
		Seed:   123,
	}
	if _, err := mclmfWriteGLB(outA, opts); err != nil {
		t.Fatalf("write A: %v", err)
	}
	if _, err := mclmfWriteGLB(outB, opts); err != nil {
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

func TestMeshClimbingFrameCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outDome := filepath.Join(dir, "dome.glb")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "climbingframe",
		"-style", "dome",
		"-width", "3.6",
		"-depth", "3.6",
		"-height", "2.1",
		"-rungs", "8",
		"-seed", "19",
		"-json",
		"-o", outDome,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh climbingframe dome exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mclmfResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outDome ||
		doc.Style != "dome" || doc.Rungs != 8 || doc.Vertices <= 0 || doc.Triangles <= 0 || doc.Submeshes < 5 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if math.Abs(doc.BoundsMin[1]) > 1e-4 {
		t.Fatalf("expected grounded boundsMin.Y=0, got %v", doc.BoundsMin)
	}

	// Plain text run for monkeybars.
	outBars := filepath.Join(dir, "monkeybars.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "climbingframe",
		"-style", "monkeybars",
		"-rungs", "9",
		"-o", outBars,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh climbingframe monkeybars exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outBars) || !strings.Contains(stdout.String(), "style=monkeybars") || !strings.Contains(stdout.String(), "rungs=9") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshClimbingFrameCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "climbingframe"},
		{"gen", "mesh", "climbingframe", "extra.glb", "-o", outPath},
		{"gen", "mesh", "climbingframe", "-style", "unknown", "-o", outPath},
		{"gen", "mesh", "climbingframe", "-width", "0", "-o", outPath},
		{"gen", "mesh", "climbingframe", "-depth", "-1", "-o", outPath},
		{"gen", "mesh", "climbingframe", "-height", "0", "-o", outPath},
		{"gen", "mesh", "climbingframe", "-rungs", "2", "-o", outPath},
		{"gen", "mesh", "climbingframe", "-rungs", "25", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
