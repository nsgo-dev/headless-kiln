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

func TestMeshBoxingRingAllStyles(t *testing.T) {
	styles := []string{"championship", "gym", "vintage"}

	for _, style := range styles {
		t.Run(style, func(t *testing.T) {
			opts := mbxrgOptions{
				Style:  style,
				Ropes:  4,
				Steps:  true,
				Stools: true,
				Seed:   1,
			}
			built, rep, err := mbxrgBuildScene(opts)
			if err != nil {
				t.Fatalf("mbxrgBuildScene(%s) failed: %v", style, err)
			}
			if rep.Style != style || rep.Vertices <= 0 || rep.Triangles <= 0 || rep.Submeshes < 6 {
				t.Fatalf("unexpected report for %s: %+v", style, rep)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-4 {
				t.Fatalf("style %s not grounded on y=0: boundsMin=%v", style, rep.BoundsMin)
			}
			if rep.BoundsMax[1] <= 1.5 {
				t.Fatalf("style %s unexpectedly short: boundsMax=%v", style, rep.BoundsMax)
			}

			for _, d := range built.Drawables {
				for _, p := range d.Parts {
					nVerts := len(p.Mesh.Positions)
					if nVerts == 0 || len(p.Mesh.Indices) == 0 || len(p.Mesh.Indices)%3 != 0 {
						t.Fatalf("style %s part %q invalid mesh counts: verts=%d indices=%d", style, p.Material.Name, nVerts, len(p.Mesh.Indices))
					}
					if len(p.Mesh.Normals) != nVerts || len(p.Mesh.UVs) != nVerts {
						t.Fatalf("style %s part %q attribute length mismatch", style, p.Material.Name)
					}
					for i, v := range p.Mesh.Positions {
						if math.IsNaN(float64(v.X)) || math.IsInf(float64(v.X), 0) ||
							math.IsNaN(float64(v.Y)) || math.IsInf(float64(v.Y), 0) ||
							math.IsNaN(float64(v.Z)) || math.IsInf(float64(v.Z), 0) {
							t.Fatalf("style %s part %q non-finite position at %d: %v", style, p.Material.Name, i, v)
						}
					}
					for i, n := range p.Mesh.Normals {
						nx, ny, nz := float64(n.X), float64(n.Y), float64(n.Z)
						if math.IsNaN(nx) || math.IsInf(nx, 0) ||
							math.IsNaN(ny) || math.IsInf(ny, 0) ||
							math.IsNaN(nz) || math.IsInf(nz, 0) {
							t.Fatalf("style %s part %q non-finite normal at %d: %v", style, p.Material.Name, i, n)
						}
						nLen := math.Sqrt(nx*nx + ny*ny + nz*nz)
						if math.Abs(nLen-1.0) > 1e-3 {
							t.Fatalf("style %s part %q non-unit normal at %d: len=%v (%v)", style, p.Material.Name, i, nLen, n)
						}
					}
					for i, uv := range p.Mesh.UVs {
						if math.IsNaN(float64(uv.X)) || math.IsInf(float64(uv.X), 0) ||
							math.IsNaN(float64(uv.Y)) || math.IsInf(float64(uv.Y), 0) {
							t.Fatalf("style %s part %q non-finite UV at %d: %v", style, p.Material.Name, i, uv)
						}
					}
					for _, idx := range p.Mesh.Indices {
						if int(idx) >= nVerts {
							t.Fatalf("style %s part %q index %d out of range [0,%d)", style, p.Material.Name, idx, nVerts)
						}
					}
				}
			}
		})
	}
}

func TestMeshBoxingRingVariationsAndDeterminism(t *testing.T) {
	dir := t.TempDir()

	// Identical options and seed produce byte-identical GLB output.
	outA := filepath.Join(dir, "ring_a.glb")
	outB := filepath.Join(dir, "ring_b.glb")
	detOpts := mbxrgOptions{Style: "championship", Ropes: 4, Steps: true, Stools: true, Seed: 77}
	if _, err := mbxrgWriteGLB(outA, detOpts); err != nil {
		t.Fatalf("mbxrgWriteGLB A: %v", err)
	}
	if _, err := mbxrgWriteGLB(outB, detOpts); err != nil {
		t.Fatalf("mbxrgWriteGLB B: %v", err)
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
		t.Fatalf("expected byte-identical deterministic GLB output")
	}

	// Rope strand count increases vertex/triangle count monotonically from 2 to 5.
	prevVerts := 0
	for ropes := mbxrgMinRopes; ropes <= mbxrgMaxRopes; ropes++ {
		_, rep, err := mbxrgBuildScene(mbxrgOptions{
			Style: "championship", Ropes: ropes, Steps: false, Stools: false, Seed: 1,
		})
		if err != nil {
			t.Fatalf("ropes=%d: %v", ropes, err)
		}
		if rep.Vertices <= prevVerts {
			t.Fatalf("expected ropes=%d vertices (%d) > previous (%d)", ropes, rep.Vertices, prevVerts)
		}
		prevVerts = rep.Vertices
	}

	// -steps and -stools flags toggle stairs and corner props.
	_, repBare, err := mbxrgBuildScene(mbxrgOptions{Style: "gym", Ropes: 3, Steps: false, Stools: false, Seed: 2})
	if err != nil {
		t.Fatalf("bare gym: %v", err)
	}
	_, repSteps, err := mbxrgBuildScene(mbxrgOptions{Style: "gym", Ropes: 3, Steps: true, Stools: false, Seed: 2})
	if err != nil {
		t.Fatalf("gym with steps: %v", err)
	}
	_, repStools, err := mbxrgBuildScene(mbxrgOptions{Style: "gym", Ropes: 3, Steps: false, Stools: true, Seed: 2})
	if err != nil {
		t.Fatalf("gym with stools: %v", err)
	}
	if repSteps.Vertices <= repBare.Vertices {
		t.Fatalf("expected -steps=true to add vertices (%d <= %d)", repSteps.Vertices, repBare.Vertices)
	}
	if repStools.Vertices <= repBare.Vertices {
		t.Fatalf("expected -stools=true to add vertices (%d <= %d)", repStools.Vertices, repBare.Vertices)
	}

	// Vintage style includes overhead spotlight truss, making it taller than championship.
	_, repChamp, err := mbxrgBuildScene(mbxrgOptions{Style: "championship", Ropes: 4, Steps: true, Stools: true, Seed: 1})
	if err != nil {
		t.Fatalf("championship: %v", err)
	}
	_, repVintage, err := mbxrgBuildScene(mbxrgOptions{Style: "vintage", Ropes: 4, Steps: true, Stools: true, Seed: 1})
	if err != nil {
		t.Fatalf("vintage: %v", err)
	}
	if repVintage.BoundsMax[1] <= repChamp.BoundsMax[1]+1.0 {
		t.Fatalf("expected vintage overhead truss height (%.2f) > championship (%.2f) + 1.0",
			repVintage.BoundsMax[1], repChamp.BoundsMax[1])
	}
}

func TestMeshBoxingRingCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "championship.glb")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "boxing",
		"-style", "championship",
		"-width", "7.2",
		"-depth", "7.2",
		"-height", "1.1",
		"-ropes", "4",
		"-steps=true",
		"-stools=true",
		"-seed", "9",
		"-json",
		"-o", outPath,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh boxing championship exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mbxrgResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outPath ||
		doc.Style != "championship" || doc.Ropes != 4 || !doc.Steps || !doc.Stools ||
		doc.Submeshes < 7 || doc.Vertices <= 0 || doc.Triangles <= 0 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if math.Abs(doc.BoundsMin[1]) > 1e-4 {
		t.Fatalf("expected grounded boundsMin.Y=0, got %v", doc.BoundsMin)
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

	// Plain-text run for vintage style.
	outVintage := filepath.Join(dir, "vintage.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "boxing",
		"-style", "wooden-vintage",
		"-ropes", "3",
		"-steps=false",
		"-o", outVintage,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh boxing vintage exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outVintage) ||
		!strings.Contains(stdout.String(), "style=wooden-vintage") ||
		!strings.Contains(stdout.String(), "ropes=3") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshBoxingRingCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "err.glb")

	cases := []struct {
		name string
		args []string
	}{
		{"missing_output", []string{"gen", "mesh", "boxing", "-style", "championship"}},
		{"positional_arg", []string{"gen", "mesh", "boxing", "-style", "championship", "-o", outPath, "extra"}},
		{"bad_style", []string{"gen", "mesh", "boxing", "-o", outPath, "-style", "unknown"}},
		{"bad_width_low", []string{"gen", "mesh", "boxing", "-style", "championship", "-o", outPath, "-width", "1.5"}},
		{"bad_depth_high", []string{"gen", "mesh", "boxing", "-style", "championship", "-o", outPath, "-depth", "20.0"}},
		{"bad_height_neg", []string{"gen", "mesh", "boxing", "-style", "championship", "-o", outPath, "-height", "-0.5"}},
		{"bad_ropes_low", []string{"gen", "mesh", "boxing", "-style", "championship", "-o", outPath, "-ropes", "1"}},
		{"bad_ropes_high", []string{"gen", "mesh", "boxing", "-style", "championship", "-o", outPath, "-ropes", "6"}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			if code := Run(tc.args, nil, &stdout, &stderr); code != ExitUsage {
				t.Fatalf("%s: expected ExitUsage (%d), got %d (stdout=%q stderr=%q)",
					tc.name, ExitUsage, code, stdout.String(), stderr.String())
			}
		})
	}
}
