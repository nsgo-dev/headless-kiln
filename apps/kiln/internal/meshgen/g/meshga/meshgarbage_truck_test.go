package meshga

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

func TestMeshGarbageTruckStylesAndMeshValidity(t *testing.T) {
	styles := []struct {
		name    string
		wantW   float64
		wantD   float64
		wantH   float64
		minMats int
		minTris int
	}{
		{"rearloader", 2.55, 9.20, 3.35, 10, 2500},
		{"frontloader", 2.60, 9.80, 3.65, 10, 2500},
		{"sideloader", 2.50, 8.60, 3.25, 10, 2000},
	}

	for _, tc := range styles {
		t.Run(tc.name, func(t *testing.T) {
			built, rep, err := mgrbtBuild(mgrbtOptions{
				Style: tc.name,
				Lit:   true,
				Seed:  1,
			})
			if err != nil {
				t.Fatalf("mgrbtBuild(%s) error: %v", tc.name, err)
			}
			if rep.Style != tc.name || rep.Width != tc.wantW || rep.Depth != tc.wantD || rep.Height != tc.wantH {
				t.Fatalf("defaults mismatch for %s: got (%.2f, %.2f, %.2f), want (%.2f, %.2f, %.2f)",
					tc.name, rep.Width, rep.Depth, rep.Height, tc.wantW, tc.wantD, tc.wantH)
			}
			if rep.Vertices <= 0 || rep.Triangles < tc.minTris {
				t.Fatalf("expected rich mesh for %s, got verts=%d tris=%d (minTris=%d)", tc.name, rep.Vertices, rep.Triangles, tc.minTris)
			}
			if rep.Submeshes < tc.minMats {
				t.Fatalf("expected >= %d material submeshes for %s, got %d (%v)", tc.minMats, tc.name, rep.Submeshes, rep.Materials)
			}
			if !rep.HasEmissive {
				t.Fatalf("expected HasEmissive=true for lit %s", tc.name)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-5 {
				t.Fatalf("expected %s grounded at y=0, got minY=%v", tc.name, rep.BoundsMin[1])
			}
			if rep.BoundsMax[1] <= 2.5 {
				t.Fatalf("expected realistic truck height for %s, got maxY=%v", tc.name, rep.BoundsMax[1])
			}

			emissiveCount := 0
			for _, d := range built.Drawables {
				for _, p := range d.Parts {
					if p.Material.Emissive.X > 0 || p.Material.Emissive.Y > 0 || p.Material.Emissive.Z > 0 {
						emissiveCount++
					}
					nVerts := len(p.Mesh.Positions)
					if len(p.Mesh.Normals) != nVerts || len(p.Mesh.UVs) != nVerts {
						t.Fatalf("%s part %s attribute length mismatch", tc.name, p.Material.Name)
					}
					if len(p.Mesh.Indices)%3 != 0 || len(p.Mesh.Indices) == 0 {
						t.Fatalf("%s part %s invalid index count %d", tc.name, p.Material.Name, len(p.Mesh.Indices))
					}
					for i, v := range p.Mesh.Positions {
						if math.IsNaN(float64(v.X)) || math.IsNaN(float64(v.Y)) || math.IsNaN(float64(v.Z)) ||
							math.IsInf(float64(v.X), 0) || math.IsInf(float64(v.Y), 0) || math.IsInf(float64(v.Z), 0) {
							t.Fatalf("%s part %s non-finite position at %d: %+v", tc.name, p.Material.Name, i, v)
						}
					}
					for i, uv := range p.Mesh.UVs {
						if math.IsNaN(float64(uv.X)) || math.IsNaN(float64(uv.Y)) ||
							math.IsInf(float64(uv.X), 0) || math.IsInf(float64(uv.Y), 0) {
							t.Fatalf("%s part %s non-finite UV at %d: %+v", tc.name, p.Material.Name, i, uv)
						}
					}
					for i, n := range p.Mesh.Normals {
						l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
						if math.IsNaN(l) || math.Abs(l-1.0) > 1e-2 {
							t.Fatalf("%s part %s non-unit normal at %d: len=%v", tc.name, p.Material.Name, i, l)
						}
					}
					for i := 0; i < len(p.Mesh.Indices); i += 3 {
						a, b, c := p.Mesh.Indices[i], p.Mesh.Indices[i+1], p.Mesh.Indices[i+2]
						if int(a) >= nVerts || int(b) >= nVerts || int(c) >= nVerts {
							t.Fatalf("%s part %s out-of-range index (%d,%d,%d) >= %d", tc.name, p.Material.Name, a, b, c, nVerts)
						}
						if a == b || b == c || a == c {
							t.Fatalf("%s part %s degenerate triangle (%d,%d,%d)", tc.name, p.Material.Name, a, b, c)
						}
					}
				}
			}
			if emissiveCount != 3 {
				t.Fatalf("expected 3 emissive light materials for lit %s, got %d", tc.name, emissiveCount)
			}
		})
	}
}

func TestMeshGarbageTruckActiveAndLitVariations(t *testing.T) {
	dir := t.TempDir()

	for _, style := range []string{"rearloader", "frontloader", "sideloader"} {
		t.Run(style, func(t *testing.T) {
			outStowed := filepath.Join(dir, style+"_stowed.glb")
			outActive := filepath.Join(dir, style+"_active.glb")

			repStowed, err := mgrbtWriteGLB(outStowed, mgrbtOptions{Style: style, Active: false, Lit: true, Seed: 3})
			if err != nil {
				t.Fatalf("stowed %s: %v", style, err)
			}
			repActive, err := mgrbtWriteGLB(outActive, mgrbtOptions{Style: style, Active: true, Lit: false, Seed: 3})
			if err != nil {
				t.Fatalf("active %s: %v", style, err)
			}

			bStowed, err := os.ReadFile(outStowed)
			if err != nil {
				t.Fatalf("read stowed %s: %v", style, err)
			}
			bActive, err := os.ReadFile(outActive)
			if err != nil {
				t.Fatalf("read active %s: %v", style, err)
			}
			if bytes.Equal(bStowed, bActive) {
				t.Fatalf("expected active/lit variation for %s to produce distinct GLB bytes", style)
			}
			if !repStowed.HasEmissive || repActive.HasEmissive {
				t.Fatalf("%s emissive mismatch: stowed=%t active(unlit)=%t", style, repStowed.HasEmissive, repActive.HasEmissive)
			}
			if math.Abs(repActive.BoundsMin[1]) > 1e-5 {
				t.Fatalf("expected active %s grounded at y=0, got minY=%v", style, repActive.BoundsMin[1])
			}
			if style == "frontloader" && repActive.BoundsMax[1] <= repStowed.BoundsMax[1]+0.3 {
				t.Fatalf("expected active frontloader raised forks to increase maxY: stowed=%.2f active=%.2f",
					repStowed.BoundsMax[1], repActive.BoundsMax[1])
			}
			if style == "sideloader" && repActive.BoundsMax[0] <= repStowed.BoundsMax[0]+0.5 {
				t.Fatalf("expected active sideloader extended grabber arm to increase maxX: stowed=%.2f active=%.2f",
					repStowed.BoundsMax[0], repActive.BoundsMax[0])
			}
		})
	}
}

func TestMeshGarbageTruckDeterminismAndCustomDims(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")

	opts := mgrbtOptions{
		Style:  "frontloader",
		Width:  2.75,
		Depth:  10.4,
		Height: 3.85,
		Active: true,
		Lit:    true,
		Seed:   42,
	}

	if _, err := mgrbtWriteGLB(outA, opts); err != nil {
		t.Fatalf("write A: %v", err)
	}
	if _, err := mgrbtWriteGLB(outB, opts); err != nil {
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
		t.Fatalf("expected deterministic identical GLB bytes for identical options")
	}

	// Verify different seeds produce valid distinct outputs.
	outC := filepath.Join(dir, "c.glb")
	optsC := opts
	optsC.Seed = 99
	if _, err := mgrbtWriteGLB(outC, optsC); err != nil {
		t.Fatalf("write C: %v", err)
	}
	bytesC, err := os.ReadFile(outC)
	if err != nil {
		t.Fatalf("read C: %v", err)
	}
	if bytes.Equal(bytesA, bytesC) {
		t.Fatalf("expected different seeds to produce distinct GLB geometry")
	}
}

func TestMeshGarbageTruckCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outSide := filepath.Join(dir, "sideloader.glb")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "garbage", "-preset", "sideloader",
		"-width", "2.55",
		"-length", "8.90",
		"-height", "3.30",
		"-active",
		"-lit=true",
		"-seed", "7",
		"-json",
		"-o", outSide,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh garbage sideloader exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mgrbtResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outSide ||
		doc.Style != "sideloader" || doc.Width != 2.55 || doc.Depth != 8.90 || doc.Height != 3.30 ||
		!doc.Active || !doc.Lit || !doc.HasEmissive || doc.Seed != 7 || doc.Vertices <= 0 || doc.Triangles <= 0 {
		t.Fatalf("unexpected doc: %+v", doc)
	}

	data, err := os.ReadFile(outSide)
	if err != nil {
		t.Fatalf("read output glb: %v", err)
	}
	g, err := gltf.Load(data, nil)
	if err != nil {
		t.Fatalf("gltf.Load failed: %v", err)
	}
	if len(g.Materials) < 10 {
		t.Fatalf("expected 10 materials in sideloader GLB, got %d", len(g.Materials))
	}

	// Plain text run for default rearloader style.
	outRear := filepath.Join(dir, "rearloader.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "garbage", "-preset", "rear-compactor",
		"-o", outRear,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh garbage rearloader exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outRear) || !strings.Contains(stdout.String(), "preset=rear-compactor") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshGarbageTruckCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "garbage", "-preset", "rear-compactor"},
		{"gen", "mesh", "garbage", "-preset", "rear-compactor", "extra.glb", "-o", outPath},
		{"gen", "mesh", "garbage", "-preset", "compactor", "-o", outPath},
		{"gen", "mesh", "garbage", "-preset", "rear-compactor", "-width", "-1", "-o", outPath},
		{"gen", "mesh", "garbage", "-preset", "rear-compactor", "-length", "-0.5", "-o", outPath},
		{"gen", "mesh", "garbage", "-preset", "rear-compactor", "-height", "-2", "-o", outPath},
		{"gen", "mesh", "garbage", "-preset", "sideloader", "-arm-angle", "30", "-o", outPath},
		{"gen", "mesh", "garbage", "-preset", "rearloader", "-active", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
