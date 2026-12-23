package meshcar

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

func TestMeshCarCarrierAllStylesAndValidity(t *testing.T) {
	styles := []struct {
		name    string
		axles   int
		minMats int
	}{
		{name: "doubledeck", axles: 5, minMats: 9},
		{name: "motorsport", axles: 5, minMats: 9},
		{name: "lowboy", axles: 6, minMats: 10},
	}

	dir := t.TempDir()
	for _, tc := range styles {
		t.Run(tc.name, func(t *testing.T) {
			outPath := filepath.Join(dir, tc.name+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "mesh", "carcarrier",
				"-style", tc.name,
				"-seed", "42",
				"-json",
				"-o", outPath,
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("gen mesh carcarrier %s exit %d: stderr=%s stdout=%s", tc.name, code, stderr.String(), stdout.String())
			}

			var doc mccrrResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != outPath {
				t.Fatalf("unexpected header: %+v", doc)
			}
			if doc.Style != tc.name || doc.Axles != tc.axles || doc.Ramp || doc.Lit {
				t.Fatalf("unexpected style metadata for %s: %+v", tc.name, doc)
			}
			if doc.Vertices <= 0 || doc.Triangles <= 0 || doc.Submeshes < tc.minMats {
				t.Fatalf("unexpected geometry counts for %s: verts=%d tris=%d submeshes=%d", tc.name, doc.Vertices, doc.Triangles, doc.Submeshes)
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-4 {
				t.Fatalf("%s not grounded at y=0: boundsMin=%v", tc.name, doc.BoundsMin)
			}
			if doc.BoundsMax[1] < 2.5 {
				t.Fatalf("%s unexpectedly short: boundsMax=%v", tc.name, doc.BoundsMax)
			}

			data, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read output glb: %v", err)
			}
			g, err := gltf.Load(data, nil)
			if err != nil {
				t.Fatalf("gltf.Load failed for %s: %v", tc.name, err)
			}
			if len(g.Materials) != doc.Submeshes {
				t.Fatalf("%s: expected %d materials in GLB, got %d", tc.name, doc.Submeshes, len(g.Materials))
			}

			built, _, err := mccrrBuildModel(mccrrOptions{
				style: tc.name,
				seed:  42,
			})
			if err != nil {
				t.Fatalf("mccrrBuildModel(%s): %v", tc.name, err)
			}
			mccrrAssertValidBuilt(t, tc.name, built)
		})
	}
}

func TestMeshCarCarrierRampAndLitVariations(t *testing.T) {
	styles := []string{"doubledeck", "motorsport", "lowboy"}
	dir := t.TempDir()

	for _, style := range styles {
		t.Run(style, func(t *testing.T) {
			stowedBuilt, stowedRep, err := mccrrBuildModel(mccrrOptions{
				style: style,
				ramp:  false,
				lit:   false,
				seed:  7,
			})
			if err != nil {
				t.Fatalf("stowed build %s: %v", style, err)
			}
			mccrrAssertValidBuilt(t, style+"_stowed", stowedBuilt)

			deployedBuilt, deployedRep, err := mccrrBuildModel(mccrrOptions{
				style: style,
				ramp:  true,
				lit:   true,
				seed:  7,
			})
			if err != nil {
				t.Fatalf("deployed build %s: %v", style, err)
			}
			mccrrAssertValidBuilt(t, style+"_deployed", deployedBuilt)

			if math.Abs(deployedRep.BoundsMin[1]) > 1e-4 {
				t.Fatalf("%s deployed ramp not grounded: boundsMin=%v", style, deployedRep.BoundsMin)
			}
			if deployedRep.Depth <= stowedRep.Depth+0.8 {
				t.Fatalf("%s expected deployed ramp to extend depth: stowed=%.2f deployed=%.2f", style, stowedRep.Depth, deployedRep.Depth)
			}

			// Verify emissive lights are off when -lit=false and glowing when -lit=true.
			emissiveFound := 0
			for _, d := range deployedBuilt.Drawables {
				for _, p := range d.Parts {
					if p.Material.Name == "headlight" || p.Material.Name == "taillight" || p.Material.Name == "amber_marker" {
						e := p.Material.Emissive
						if e.X+e.Y+e.Z <= 0.5 {
							t.Fatalf("%s -lit=true expected emissive on %s, got %+v", style, p.Material.Name, e)
						}
						emissiveFound++
					}
				}
			}
			if emissiveFound != 3 {
				t.Fatalf("%s expected 3 emissive light materials, got %d", style, emissiveFound)
			}
			for _, d := range stowedBuilt.Drawables {
				for _, p := range d.Parts {
					if p.Material.Name == "headlight" || p.Material.Name == "taillight" || p.Material.Name == "amber_marker" {
						e := p.Material.Emissive
						if e.X != 0 || e.Y != 0 || e.Z != 0 {
							t.Fatalf("%s -lit=false expected zero emissive on %s, got %+v", style, p.Material.Name, e)
						}
					}
				}
			}

			// CLI invocation with -ramp and -lit writes a valid GLB.
			outPath := filepath.Join(dir, style+"_ramp_lit.glb")
			var stdout, stderr bytes.Buffer
			if code := Run([]string{
				"gen", "mesh", "carcarrier",
				"-style", style,
				"-ramp",
				"-lit",
				"-o", outPath,
			}, nil, &stdout, &stderr); code != ExitOK {
				t.Fatalf("cli %s -ramp -lit exit %d: stderr=%s", style, code, stderr.String())
			}
			if !strings.Contains(stdout.String(), "ramp=true") || !strings.Contains(stdout.String(), "lit=true") {
				t.Fatalf("unexpected plain output: %q", stdout.String())
			}
		})
	}
}

func TestMeshCarCarrierDeterminismAndDimensions(t *testing.T) {
	dir := t.TempDir()

	// Identical flags & seed produce byte-identical GLBs.
	outA := filepath.Join(dir, "det_a.glb")
	outB := filepath.Join(dir, "det_b.glb")
	baseArgs := []string{"gen", "mesh", "carcarrier", "-style", "doubledeck", "-ramp", "-lit", "-seed", "99"}
	for _, out := range []string{outA, outB} {
		var stdout, stderr bytes.Buffer
		args := append(append([]string{}, baseArgs...), "-o", out)
		if code := Run(args, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("determinism run exit %d: stderr=%s", code, stderr.String())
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
		t.Fatalf("gen mesh carcarrier output is not deterministic (%d vs %d bytes)", len(bytesA), len(bytesB))
	}

	// Target width, depth, and height overrides.
	outCustom := filepath.Join(dir, "custom.glb")
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "carcarrier",
		"-style", "motorsport",
		"-width", "3.0",
		"-depth", "18.0",
		"-height", "4.5",
		"-json",
		"-o", outCustom,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("custom dimensions exit %d: stderr=%s", code, stderr.String())
	}
	var doc mccrrResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal custom json: %v", err)
	}
	if math.Abs(doc.Width-3.0) > 1e-3 || math.Abs(doc.Depth-18.0) > 1e-3 || math.Abs(doc.Height-4.5) > 1e-3 {
		t.Fatalf("unexpected custom dimensions: w=%.4f d=%.4f h=%.4f", doc.Width, doc.Depth, doc.Height)
	}
	if math.Abs(doc.BoundsMin[1]) > 1e-4 {
		t.Fatalf("custom dimensions not grounded: boundsMin=%v", doc.BoundsMin)
	}
}

func TestMeshCarCarrierCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "carcarrier"},
		{"gen", "mesh", "carcarrier", "-o", filepath.Join(dir, "out.obj")},
		{"gen", "mesh", "carcarrier", "extra.glb", "-o", outPath},
		{"gen", "mesh", "carcarrier", "-style", "unknown", "-o", outPath},
		{"gen", "mesh", "carcarrier", "-width", "-1", "-o", outPath},
		{"gen", "mesh", "carcarrier", "-depth", "-2", "-o", outPath},
		{"gen", "mesh", "carcarrier", "-height", "-0.5", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}

func mccrrAssertValidBuilt(t *testing.T, label string, built *scenemodel.Built) {
	t.Helper()
	if len(built.Drawables) == 0 {
		t.Fatalf("%s: no drawables", label)
	}
	for _, d := range built.Drawables {
		for _, p := range d.Parts {
			nVerts := len(p.Mesh.Positions)
			if len(p.Mesh.Normals) != nVerts || len(p.Mesh.UVs) != nVerts {
				t.Fatalf("%s part %s attribute length mismatch: pos=%d norm=%d uv=%d",
					label, p.Material.Name, nVerts, len(p.Mesh.Normals), len(p.Mesh.UVs))
			}
			if len(p.Mesh.Indices)%3 != 0 {
				t.Fatalf("%s part %s non-triangle index count %d", label, p.Material.Name, len(p.Mesh.Indices))
			}
			for _, idx := range p.Mesh.Indices {
				if int(idx) >= nVerts {
					t.Fatalf("%s part %s index out of range: %d >= %d", label, p.Material.Name, idx, nVerts)
				}
			}
			for i, pos := range p.Mesh.Positions {
				if math.IsNaN(float64(pos.X)) || math.IsNaN(float64(pos.Y)) || math.IsNaN(float64(pos.Z)) ||
					math.IsInf(float64(pos.X), 0) || math.IsInf(float64(pos.Y), 0) || math.IsInf(float64(pos.Z), 0) {
					t.Fatalf("%s part %s vertex %d non-finite position", label, p.Material.Name, i)
				}
				n := p.Mesh.Normals[i]
				nLen := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
				if math.IsNaN(nLen) || math.Abs(nLen-1.0) > 1e-3 {
					t.Fatalf("%s part %s vertex %d non-unit normal len=%v", label, p.Material.Name, i, nLen)
				}
				uv := p.Mesh.UVs[i]
				if math.IsNaN(float64(uv.X)) || math.IsNaN(float64(uv.Y)) ||
					math.IsInf(float64(uv.X), 0) || math.IsInf(float64(uv.Y), 0) {
					t.Fatalf("%s part %s vertex %d non-finite UV", label, p.Material.Name, i)
				}
			}
		}
	}
}
