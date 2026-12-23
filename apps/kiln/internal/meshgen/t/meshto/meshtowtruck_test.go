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
)

func TestMeshTowTruckStylesAndMeshValidity(t *testing.T) {
	styles := []string{"rollback", "wrecker", "wheellift"}
	for _, style := range styles {
		t.Run(style, func(t *testing.T) {
			built, rep, err := mtwtkBuild(mtwtkOptions{
				Style:  style,
				Deploy: 0.35,
				Lit:    true,
				Seed:   42,
			})
			if err != nil {
				t.Fatalf("mtwtkBuild(%s) failed: %v", style, err)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 {
				t.Fatalf("%s: expected non-empty mesh, got verts=%d tris=%d", style, rep.Vertices, rep.Triangles)
			}
			if rep.Materials < 8 || rep.Submeshes != rep.Materials {
				t.Fatalf("%s: expected >= 8 materials, got mats=%d submeshes=%d", style, rep.Materials, rep.Submeshes)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-4 {
				t.Fatalf("%s: expected grounded on y=0, got boundsMinY=%f", style, rep.BoundsMin[1])
			}
			if rep.Width < 1.5 || rep.Depth < 4.0 || rep.Height < 1.8 {
				t.Fatalf("%s: unexpected tow truck bounds: %.2fx%.2fx%.2f", style, rep.Width, rep.Depth, rep.Height)
			}

			for _, d := range built.Drawables {
				for _, p := range d.Parts {
					nVerts := len(p.Mesh.Positions)
					if nVerts == 0 || len(p.Mesh.Indices) == 0 || len(p.Mesh.Indices)%3 != 0 {
						t.Fatalf("%s/%s: invalid vertex/index counts (%d/%d)", style, p.Material.Name, nVerts, len(p.Mesh.Indices))
					}
					if len(p.Mesh.Normals) != nVerts || len(p.Mesh.UVs) != nVerts {
						t.Fatalf("%s/%s: mismatched attribute lengths", style, p.Material.Name)
					}
					for i, pos := range p.Mesh.Positions {
						if !mtwtkIsFinite(float64(pos.X)) || !mtwtkIsFinite(float64(pos.Y)) || !mtwtkIsFinite(float64(pos.Z)) {
							t.Fatalf("%s/%s: non-finite position at %d", style, p.Material.Name, i)
						}
					}
					for i, uv := range p.Mesh.UVs {
						if !mtwtkIsFinite(float64(uv.X)) || !mtwtkIsFinite(float64(uv.Y)) {
							t.Fatalf("%s/%s: non-finite UV at %d", style, p.Material.Name, i)
						}
					}
					for i, n := range p.Mesh.Normals {
						l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
						if math.Abs(l-1.0) > 1e-3 {
							t.Fatalf("%s/%s: non-unit normal at %d: len=%f", style, p.Material.Name, i, l)
						}
					}
					for _, idx := range p.Mesh.Indices {
						if int(idx) >= nVerts {
							t.Fatalf("%s/%s: out-of-range index %d >= %d", style, p.Material.Name, idx, nVerts)
						}
					}
				}
			}
		})
	}
}

func TestMeshTowTruckDeployLitAndScaling(t *testing.T) {
	// Non-uniform width/depth/height scaling must match requested bounds, stay grounded, and preserve unit normals.
	built, rep, err := mtwtkBuild(mtwtkOptions{
		Style:  "rollback",
		Width:  2.8,
		Depth:  8.4,
		Height: 3.1,
		Deploy: 0.5,
		Lit:    true,
		Seed:   7,
	})
	if err != nil {
		t.Fatalf("scaled build: %v", err)
	}
	if math.Abs(rep.BoundsMin[1]) > 1e-4 {
		t.Fatalf("scaled mesh not grounded: boundsMinY=%f", rep.BoundsMin[1])
	}
	if math.Abs(rep.Width-2.8) > 1e-3 || math.Abs(rep.Depth-8.4) > 1e-3 || math.Abs(rep.Height-3.1) > 1e-3 {
		t.Fatalf("expected 2.8x8.4x3.1, got %.4fx%.4fx%.4f", rep.Width, rep.Depth, rep.Height)
	}
	for _, d := range built.Drawables {
		for _, p := range d.Parts {
			for i, n := range p.Mesh.Normals {
				l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
				if math.Abs(l-1.0) > 1e-3 {
					t.Fatalf("non-unit normal after non-uniform scale in %s[%d]: %f", p.Material.Name, i, l)
				}
			}
		}
	}

	// Deploying changes overall depth or height across all styles while staying grounded at y=0.
	for _, style := range []string{"rollback", "wrecker", "wheellift"} {
		_, stowed, err := mtwtkBuild(mtwtkOptions{Style: style, Deploy: 0.0, Lit: true, Seed: 3})
		if err != nil {
			t.Fatalf("%s deploy=0: %v", style, err)
		}
		_, deployed, err := mtwtkBuild(mtwtkOptions{Style: style, Deploy: 1.0, Lit: true, Seed: 3})
		if err != nil {
			t.Fatalf("%s deploy=1: %v", style, err)
		}
		if math.Abs(stowed.BoundsMin[1]) > 1e-4 || math.Abs(deployed.BoundsMin[1]) > 1e-4 {
			t.Fatalf("%s: expected grounded minY=0 for stowed (%f) and deployed (%f)", style, stowed.BoundsMin[1], deployed.BoundsMin[1])
		}
		if deployed.Depth <= stowed.Depth+0.15 {
			t.Fatalf("%s: expected deployed depth (%.3f) > stowed depth (%.3f)", style, deployed.Depth, stowed.Depth)
		}
	}

	// Lit=true enables emissive values on headlight/taillight/amber; Lit=false clears them.
	litBuilt, _, err := mtwtkBuild(mtwtkOptions{Style: "wheellift", Deploy: 0.2, Lit: true, Seed: 1})
	if err != nil {
		t.Fatalf("lit=true: %v", err)
	}
	unlitBuilt, _, err := mtwtkBuild(mtwtkOptions{Style: "wheellift", Deploy: 0.2, Lit: false, Seed: 1})
	if err != nil {
		t.Fatalf("lit=false: %v", err)
	}
	litEmissive := 0
	for _, p := range litBuilt.Drawables[0].Parts {
		if p.Material.Emissive.X > 0 || p.Material.Emissive.Y > 0 || p.Material.Emissive.Z > 0 {
			litEmissive++
		}
	}
	unlitEmissive := 0
	for _, p := range unlitBuilt.Drawables[0].Parts {
		if p.Material.Emissive.X > 0 || p.Material.Emissive.Y > 0 || p.Material.Emissive.Z > 0 {
			unlitEmissive++
		}
	}
	if litEmissive != 3 {
		t.Fatalf("expected 3 emissive materials when lit=true, got %d", litEmissive)
	}
	if unlitEmissive != 0 {
		t.Fatalf("expected 0 emissive materials when lit=false, got %d", unlitEmissive)
	}
}

func TestMeshTowTruckDeterminism(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")
	opts := mtwtkOptions{
		Style:  "wrecker",
		Width:  2.45,
		Depth:  6.6,
		Height: 2.9,
		Deploy: 0.65,
		Lit:    true,
		Seed:   99,
	}
	if _, err := mtwtkWriteGLB(outA, opts); err != nil {
		t.Fatalf("write A: %v", err)
	}
	if _, err := mtwtkWriteGLB(outB, opts); err != nil {
		t.Fatalf("write B: %v", err)
	}
	a, err := os.ReadFile(outA)
	if err != nil {
		t.Fatalf("read A: %v", err)
	}
	b, err := os.ReadFile(outB)
	if err != nil {
		t.Fatalf("read B: %v", err)
	}
	if !bytes.Equal(a, b) {
		t.Fatalf("expected byte-identical deterministic GLB output (%d vs %d bytes)", len(a), len(b))
	}
}

func TestMeshTowTruckCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outRollback := filepath.Join(dir, "rollback.glb")

	// JSON output run for rollback car-carrier.
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "towtruck",
		"-style", "rollback",
		"-deploy", "0.75",
		"-lit=true",
		"-seed", "12",
		"-json",
		"-o", outRollback,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh towtruck rollback exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mtwtkResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outRollback ||
		doc.Style != "rollback" || math.Abs(doc.Deploy-0.75) > 1e-6 || !doc.Lit ||
		doc.Materials < 8 || doc.Vertices <= 0 || doc.Triangles <= 0 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if math.Abs(doc.BoundsMin[1]) > 1e-4 {
		t.Fatalf("expected grounded boundsMin.Y=0, got %v", doc.BoundsMin)
	}

	data, err := os.ReadFile(outRollback)
	if err != nil {
		t.Fatalf("read output glb: %v", err)
	}
	g, err := gltf.Load(data, nil)
	if err != nil {
		t.Fatalf("gltf.Load failed: %v", err)
	}
	if len(g.Materials) != doc.Materials {
		t.Fatalf("expected %d materials in GLB, got %d", doc.Materials, len(g.Materials))
	}

	// Plain text run for wheellift repo truck.
	outWheelLift := filepath.Join(dir, "wheellift.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "towtruck",
		"-style", "wheellift",
		"-deploy", "1",
		"-lit=false",
		"-o", outWheelLift,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh towtruck wheellift exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outWheelLift) || !strings.Contains(stdout.String(), "style=wheellift") || !strings.Contains(stdout.String(), "lit=false") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshTowTruckCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "towtruck"},
		{"gen", "mesh", "towtruck", "extra.glb", "-o", outPath},
		{"gen", "mesh", "towtruck", "-style", "unknown", "-o", outPath},
		{"gen", "mesh", "towtruck", "-width", "-1", "-o", outPath},
		{"gen", "mesh", "towtruck", "-depth", "-0.5", "-o", outPath},
		{"gen", "mesh", "towtruck", "-height", "-2", "-o", outPath},
		{"gen", "mesh", "towtruck", "-deploy", "-0.1", "-o", outPath},
		{"gen", "mesh", "towtruck", "-deploy", "1.1", "-o", outPath},
		{"gen", "mesh", "towtruck", "-deploy", "NaN", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
