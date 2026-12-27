package meshto

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

func TestMeshTorchWallAllStylesAndValidity(t *testing.T) {
	for _, style := range mtrcwStyles() {
		t.Run(style, func(t *testing.T) {
			built, rep, err := mtrcwBuild(mtrcwOptions{
				Style: style,
				Lit:   true,
				Seed:  42,
			})
			if err != nil {
				t.Fatalf("mtrcwBuild(%s) failed: %v", style, err)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 || rep.Submeshes < 6 {
				t.Fatalf("unexpected report for %s: %+v", style, rep)
			}
			if !rep.HasEmissive {
				t.Fatalf("expected emissive flame/ember materials for %s with lit=true", style)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-4 {
				t.Fatalf("expected %s grounded at y=0, got minY=%v", style, rep.BoundsMin[1])
			}
			if rep.Width <= 0.08 || rep.Depth <= 0.15 || rep.Height <= 0.40 {
				t.Fatalf("expected realistic wall sconce dimensions for %s, got W=%.3f D=%.3f H=%.3f", style, rep.Width, rep.Depth, rep.Height)
			}

			if len(built.Drawables) != 1 || len(built.Drawables[0].Parts) != rep.Submeshes {
				t.Fatalf("unexpected drawable/parts count for %s", style)
			}
			for _, part := range built.Drawables[0].Parts {
				m := part.Mesh
				if len(m.Positions) == 0 || len(m.Indices) == 0 || len(m.Indices)%3 != 0 {
					t.Fatalf("invalid mesh counts in part %s", part.Material.Name)
				}
				if len(m.Normals) != len(m.Positions) || len(m.UVs) != len(m.Positions) {
					t.Fatalf("attribute length mismatch in part %s", part.Material.Name)
				}
				for i, p := range m.Positions {
					if math.IsNaN(float64(p.X)) || math.IsNaN(float64(p.Y)) || math.IsNaN(float64(p.Z)) ||
						math.IsInf(float64(p.X), 0) || math.IsInf(float64(p.Y), 0) || math.IsInf(float64(p.Z), 0) {
						t.Fatalf("non-finite position %v at %d in part %s", p, i, part.Material.Name)
					}
					n := m.Normals[i]
					nLen := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
					if math.IsNaN(nLen) || math.Abs(nLen-1.0) > 1e-3 {
						t.Fatalf("unnormalized normal %v (len=%v) in part %s", n, nLen, part.Material.Name)
					}
					uv := m.UVs[i]
					if math.IsNaN(float64(uv.X)) || math.IsNaN(float64(uv.Y)) ||
						math.IsInf(float64(uv.X), 0) || math.IsInf(float64(uv.Y), 0) {
						t.Fatalf("non-finite UV %v at %d in part %s", uv, i, part.Material.Name)
					}
				}
				vCount := uint32(len(m.Positions))
				for _, idx := range m.Indices {
					if idx >= vCount {
						t.Fatalf("index %d out of range [0, %d) in part %s", idx, vCount, part.Material.Name)
					}
				}
			}
		})
	}
}

func TestMeshTorchWallLitToggleAndScaling(t *testing.T) {
	// -lit=false removes emissive materials and produces a shorter unlit charred head
	for _, style := range mtrcwStyles() {
		_, litRep, err := mtrcwBuild(mtrcwOptions{Style: style, Lit: true, Seed: 7})
		if err != nil {
			t.Fatalf("lit build(%s): %v", style, err)
		}
		_, unlitRep, err := mtrcwBuild(mtrcwOptions{Style: style, Lit: false, Seed: 7})
		if err != nil {
			t.Fatalf("unlit build(%s): %v", style, err)
		}
		if !litRep.HasEmissive {
			t.Fatalf("expected HasEmissive=true for lit %s", style)
		}
		if unlitRep.HasEmissive {
			t.Fatalf("expected HasEmissive=false for unlit %s", style)
		}
		if litRep.Triangles <= unlitRep.Triangles {
			t.Fatalf("expected lit %s to have more triangles than unlit: lit=%d unlit=%d", style, litRep.Triangles, unlitRep.Triangles)
		}
		if math.Abs(unlitRep.BoundsMin[1]) > 1e-4 {
			t.Fatalf("expected unlit %s grounded at y=0, got minY=%v", style, unlitRep.BoundsMin[1])
		}
	}

	// Custom -width, -depth, -height scales bounding box accurately while preserving unit normals & y=0 grounding
	built, scaled, err := mtrcwBuild(mtrcwOptions{
		Style:  "dwarven",
		Width:  0.45,
		Depth:  0.55,
		Height: 1.10,
		Lit:    true,
		Seed:   11,
	})
	if err != nil {
		t.Fatalf("scaled build: %v", err)
	}
	if math.Abs(scaled.BoundsMin[1]) > 1e-4 {
		t.Fatalf("expected grounded scaled mesh, got minY=%v", scaled.BoundsMin[1])
	}
	if math.Abs(scaled.Width-0.45) > 1e-3 || math.Abs(scaled.Depth-0.55) > 1e-3 || math.Abs(scaled.Height-1.10) > 1e-3 {
		t.Fatalf("expected scaled 0.45x0.55x1.10, got %.4fx%.4fx%.4f", scaled.Width, scaled.Depth, scaled.Height)
	}
	for _, part := range built.Drawables[0].Parts {
		for _, n := range part.Mesh.Normals {
			nLen := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
			if math.Abs(nLen-1.0) > 1e-3 {
				t.Fatalf("non-unit normal after non-uniform scale in %s: len=%v", part.Material.Name, nLen)
			}
		}
	}
}

func TestMeshTorchWallDeterminism(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")

	opts := mtrcwOptions{
		Style: "gothic",
		Lit:   true,
		Seed:  99,
	}
	if _, err := mtrcwWriteGLB(outA, opts); err != nil {
		t.Fatalf("write A: %v", err)
	}
	if _, err := mtrcwWriteGLB(outB, opts); err != nil {
		t.Fatalf("write B: %v", err)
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
		t.Fatalf("expected identical deterministic GLB bytes, got %d vs %d", len(bytesA), len(bytesB))
	}
}

func TestMeshTorchWallCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outGothic := filepath.Join(dir, "gothic.glb")

	var stdout, stderr bytes.Buffer
	if code := clikit.Run([]*clikit.Command{mtrcwCommand}, []string{
		"gen", "mesh", "torch",
		"-style", "gothic",
		"-lit=true",
		"-seed", "5",
		"-json",
		"-o", outGothic,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh torch gothic exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mtrcwResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outGothic ||
		doc.Style != "gothic" || !doc.Lit || !doc.HasEmissive || doc.Vertices <= 0 || doc.Triangles <= 0 || doc.Submeshes < 7 {
		t.Fatalf("unexpected json report: %+v", doc)
	}
	if math.Abs(doc.BoundsMin[1]) > 1e-4 {
		t.Fatalf("expected grounded minY=0, got %v", doc.BoundsMin)
	}

	glbData, err := os.ReadFile(outGothic)
	if err != nil {
		t.Fatalf("read glb: %v", err)
	}
	g, err := gltf.Load(glbData, nil)
	if err != nil {
		t.Fatalf("gltf.Load failed: %v", err)
	}
	if len(g.Materials) != doc.Submeshes {
		t.Fatalf("expected %d materials in GLB, got %d", doc.Submeshes, len(g.Materials))
	}

	// Plain text run for unlit dungeon wall torch
	outDungeon := filepath.Join(dir, "dungeon_unlit.glb")
	stdout.Reset()
	stderr.Reset()
	if code := clikit.Run([]*clikit.Command{mtrcwCommand}, []string{
		"gen", "mesh", "torch",
		"-style", "dungeon",
		"-lit=false",
		"-height", "0.85",
		"-o", outDungeon,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh torch dungeon exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outDungeon) || !strings.Contains(stdout.String(), "style=dungeon") || !strings.Contains(stdout.String(), "lit=false") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshTorchWallCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "torch"},
		{"gen", "mesh", "torch", "extra.glb", "-o", outPath},
		{"gen", "mesh", "torch", "-style", "unknown", "-o", outPath},
		{"gen", "mesh", "torch", "-width", "-0.5", "-o", outPath},
		{"gen", "mesh", "torch", "-depth", "-1", "-o", outPath},
		{"gen", "mesh", "torch", "-height", "-2", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := clikit.Run([]*clikit.Command{mtrcwCommand}, args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
