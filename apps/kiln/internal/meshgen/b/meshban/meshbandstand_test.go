package meshban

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

func TestMeshBandstandStylesAndMeshValidity(t *testing.T) {
	dir := t.TempDir()
	styles := []struct {
		name         string
		minSubmeshes int
	}{
		{"victorian", 7},
		{"shell", 7},
		{"seaside", 7},
	}

	for _, tc := range styles {
		t.Run(tc.name, func(t *testing.T) {
			outPath := filepath.Join(dir, tc.name+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "mesh", "bandstand",
				"-style", tc.name,
				"-width", "8.5",
				"-depth", "8.0",
				"-height", "6.8",
				"-sides", "8",
				"-steps", "4",
				"-lit=true",
				"-seed", "7",
				"-json",
				"-o", outPath,
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("gen mesh bandstand %s exit %d, stderr=%s stdout=%s", tc.name, code, stderr.String(), stdout.String())
			}

			var doc mbdsResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != outPath {
				t.Fatalf("unexpected result header: %+v", doc)
			}
			if doc.Style != tc.name || !doc.Lit || doc.Sides != 8 || doc.Steps != 4 {
				t.Fatalf("style %s report mismatch: %+v", tc.name, doc.mbdsReport)
			}
			if doc.Vertices <= 0 || doc.Triangles <= 0 || doc.Submeshes < tc.minSubmeshes {
				t.Fatalf("style %s geometry counts too low: %+v", tc.name, doc.mbdsReport)
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-4 {
				t.Fatalf("style %s expected grounded boundsMin.Y=0, got %v", tc.name, doc.BoundsMin)
			}
			if doc.BoundsMax[1] < 5.0 {
				t.Fatalf("style %s unexpected low height: %v", tc.name, doc.BoundsMax)
			}

			data, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read glb: %v", err)
			}
			g, err := gltf.Load(data, nil)
			if err != nil {
				t.Fatalf("gltf.Load(%s): %v", tc.name, err)
			}
			if len(g.Materials) != doc.Submeshes {
				t.Fatalf("style %s materials=%d, want submeshes=%d", tc.name, len(g.Materials), doc.Submeshes)
			}

			built, _, err := mbdsBuild(mbdsOptions{
				Style:  doc.Style,
				Width:  doc.Width,
				Depth:  doc.Depth,
				Height: doc.Height,
				Sides:  doc.Sides,
				Steps:  doc.Steps,
				Lit:    doc.Lit,
				Seed:   doc.Seed,
			})
			if err != nil {
				t.Fatalf("mbdsBuild(%s): %v", tc.name, err)
			}
			for _, p := range built.Drawables[0].Parts {
				if len(p.Mesh.Positions) == 0 || len(p.Mesh.Indices) == 0 || len(p.Mesh.Indices)%3 != 0 {
					t.Fatalf("style %s invalid part %s", tc.name, p.Material.Name)
				}
				if len(p.Mesh.Normals) != len(p.Mesh.Positions) || len(p.Mesh.UVs) != len(p.Mesh.Positions) {
					t.Fatalf("style %s attribute length mismatch in %s", tc.name, p.Material.Name)
				}
				vCount := uint32(len(p.Mesh.Positions))
				for _, idx := range p.Mesh.Indices {
					if idx >= vCount {
						t.Fatalf("style %s index %d out of range %d", tc.name, idx, vCount)
					}
				}
				for i, v := range p.Mesh.Positions {
					if math.IsNaN(float64(v.X)) || math.IsNaN(float64(v.Y)) || math.IsNaN(float64(v.Z)) ||
						math.IsInf(float64(v.X), 0) || math.IsInf(float64(v.Y), 0) || math.IsInf(float64(v.Z), 0) {
						t.Fatalf("style %s non-finite position at %d", tc.name, i)
					}
					n := p.Mesh.Normals[i]
					nLen := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
					if math.IsNaN(nLen) || math.Abs(nLen-1.0) > 1e-2 {
						t.Fatalf("style %s non-unit normal len=%v at %d", tc.name, nLen, i)
					}
					uv := p.Mesh.UVs[i]
					if math.IsNaN(float64(uv.X)) || math.IsNaN(float64(uv.Y)) ||
						math.IsInf(float64(uv.X), 0) || math.IsInf(float64(uv.Y), 0) {
						t.Fatalf("style %s non-finite UV at %d", tc.name, i)
					}
				}
			}
		})
	}
}

func TestMeshBandstandLitToggleAndPlainOutput(t *testing.T) {
	dir := t.TempDir()
	outLit := filepath.Join(dir, "lit.glb")
	outDark := filepath.Join(dir, "dark.glb")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "bandstand",
		"-style", "seaside",
		"-sides", "10",
		"-steps", "5",
		"-lit=true",
		"-o", outLit,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh bandstand lit exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outLit) || !strings.Contains(stdout.String(), "style=seaside") || !strings.Contains(stdout.String(), "lit=true") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}

	builtLit, _, err := mbdsBuild(mbdsOptions{Style: "victorian", Width: 8, Depth: 8, Height: 6.5, Sides: 8, Steps: 4, Lit: true, Seed: 1})
	if err != nil {
		t.Fatalf("mbdsBuild lit: %v", err)
	}
	builtDark, _, err := mbdsBuild(mbdsOptions{Style: "victorian", Width: 8, Depth: 8, Height: 6.5, Sides: 8, Steps: 4, Lit: false, Seed: 1})
	if err != nil {
		t.Fatalf("mbdsBuild dark: %v", err)
	}

	mbdsAssertEmissive := func(partsLen int, lit bool, em [3]float32) {
		if lit && em[0] <= 0 && em[1] <= 0 && em[2] <= 0 {
			t.Fatalf("expected non-zero emissive when lit=true, got %v", em)
		}
		if !lit && (em[0] != 0 || em[1] != 0 || em[2] != 0) {
			t.Fatalf("expected zero emissive when lit=false, got %v", em)
		}
	}
	for _, p := range builtLit.Drawables[0].Parts {
		if p.Material.Name == "bandstand_light" {
			mbdsAssertEmissive(len(builtLit.Drawables[0].Parts), true, [3]float32{p.Material.Emissive.X, p.Material.Emissive.Y, p.Material.Emissive.Z})
		}
	}
	for _, p := range builtDark.Drawables[0].Parts {
		if p.Material.Name == "bandstand_light" {
			mbdsAssertEmissive(len(builtDark.Drawables[0].Parts), false, [3]float32{p.Material.Emissive.X, p.Material.Emissive.Y, p.Material.Emissive.Z})
		}
	}

	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "bandstand",
		"-style", "shell",
		"-lit=false",
		"-o", outDark,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh bandstand dark exit %d, stderr=%s", code, stderr.String())
	}
	if _, err := os.Stat(outDark); err != nil {
		t.Fatalf("expected dark glb: %v", err)
	}
}

func TestMeshBandstandDeterminism(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")

	opts := mbdsOptions{
		Style:  "victorian",
		Width:  9.0,
		Depth:  9.0,
		Height: 7.2,
		Sides:  8,
		Steps:  4,
		Lit:    true,
		Seed:   42,
	}
	if _, err := mbdsWriteGLB(outA, opts); err != nil {
		t.Fatalf("write A: %v", err)
	}
	if _, err := mbdsWriteGLB(outB, opts); err != nil {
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
		t.Fatalf("expected byte-identical GLB for identical options and seed")
	}
}

func TestMeshBandstandCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "bandstand"},
		{"gen", "mesh", "bandstand", "extra.glb", "-o", outPath},
		{"gen", "mesh", "bandstand", "-style", "unknown", "-o", outPath},
		{"gen", "mesh", "bandstand", "-width", "0", "-o", outPath},
		{"gen", "mesh", "bandstand", "-depth", "-2", "-o", outPath},
		{"gen", "mesh", "bandstand", "-height", "0", "-o", outPath},
		{"gen", "mesh", "bandstand", "-sides", "5", "-o", outPath},
		{"gen", "mesh", "bandstand", "-sides", "13", "-o", outPath},
		{"gen", "mesh", "bandstand", "-steps", "1", "-o", outPath},
		{"gen", "mesh", "bandstand", "-steps", "9", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		code := Run(args, nil, &stdout, &stderr)
		if code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want %d (stderr=%s)", args, code, ExitUsage, stderr.String())
		}
	}
}
