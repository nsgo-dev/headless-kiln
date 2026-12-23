package meshda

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

func TestMeshDaisStylesAndMeshValidity(t *testing.T) {
	dir := t.TempDir()
	styles := []struct {
		name         string
		minSubmeshes int
	}{
		{"royal", 7},
		{"arcane", 7},
		{"scifi", 7},
	}

	for _, tc := range styles {
		t.Run(tc.name, func(t *testing.T) {
			outPath := filepath.Join(dir, tc.name+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "mesh", "dais",
				"-style", tc.name,
				"-width", "6.4",
				"-depth", "6.2",
				"-height", "2.0",
				"-steps", "4",
				"-lit=true",
				"-seed", "11",
				"-json",
				"-o", outPath,
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("gen mesh dais %s exit %d, stderr=%s stdout=%s", tc.name, code, stderr.String(), stdout.String())
			}

			var doc mdaisResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != outPath {
				t.Fatalf("unexpected result header: %+v", doc)
			}
			if doc.Style != tc.name || !doc.Lit || doc.Steps != 4 {
				t.Fatalf("style %s report mismatch: %+v", tc.name, doc.mdaisReport)
			}
			if doc.Vertices <= 0 || doc.Triangles <= 0 || doc.Submeshes < tc.minSubmeshes {
				t.Fatalf("style %s geometry counts too low: %+v", tc.name, doc.mdaisReport)
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-4 {
				t.Fatalf("style %s expected grounded boundsMin.Y=0, got %v", tc.name, doc.BoundsMin)
			}
			if doc.BoundsMax[1] < 1.4 {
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

			built, _, err := mdaisBuild(mdaisOptions{
				Style:  doc.Style,
				Width:  doc.Width,
				Depth:  doc.Depth,
				Height: doc.Height,
				Steps:  doc.Steps,
				Lit:    doc.Lit,
				Seed:   doc.Seed,
			})
			if err != nil {
				t.Fatalf("mdaisBuild(%s): %v", tc.name, err)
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

func TestMeshDaisStepsLitAndCustomDimensions(t *testing.T) {
	dir := t.TempDir()
	outPlain := filepath.Join(dir, "plain.glb")
	outDark := filepath.Join(dir, "dark.glb")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "dais",
		"-style", "arcane",
		"-width", "8.0",
		"-depth", "7.5",
		"-height", "2.6",
		"-steps", "5",
		"-lit=true",
		"-o", outPlain,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh dais plain exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outPlain) || !strings.Contains(stdout.String(), "style=arcane") || !strings.Contains(stdout.String(), "steps=5") || !strings.Contains(stdout.String(), "lit=true") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}

	// More step tiers must increase geometry detail.
	_, rep2, err := mdaisBuild(mdaisOptions{Style: "royal", Width: 6, Depth: 6, Height: 1.8, Steps: 2, Lit: true, Seed: 1})
	if err != nil {
		t.Fatalf("mdaisBuild steps=2: %v", err)
	}
	_, rep5, err := mdaisBuild(mdaisOptions{Style: "royal", Width: 6, Depth: 6, Height: 1.8, Steps: 5, Lit: true, Seed: 1})
	if err != nil {
		t.Fatalf("mdaisBuild steps=5: %v", err)
	}
	if rep5.Triangles <= rep2.Triangles {
		t.Fatalf("expected more triangles for steps=5 (%d) than steps=2 (%d)", rep5.Triangles, rep2.Triangles)
	}

	// Custom dimensions must scale bounds proportionally.
	_, repSmall, err := mdaisBuild(mdaisOptions{Style: "scifi", Width: 4.0, Depth: 4.0, Height: 1.2, Steps: 3, Lit: true, Seed: 1})
	if err != nil {
		t.Fatalf("mdaisBuild small: %v", err)
	}
	_, repLarge, err := mdaisBuild(mdaisOptions{Style: "scifi", Width: 9.0, Depth: 9.0, Height: 2.8, Steps: 3, Lit: true, Seed: 1})
	if err != nil {
		t.Fatalf("mdaisBuild large: %v", err)
	}
	if repLarge.BoundsMax[0]-repLarge.BoundsMin[0] <= repSmall.BoundsMax[0]-repSmall.BoundsMin[0] {
		t.Fatalf("expected wider X bounds for larger width: small=%v..%v large=%v..%v", repSmall.BoundsMin, repSmall.BoundsMax, repLarge.BoundsMin, repLarge.BoundsMax)
	}
	if repLarge.BoundsMax[1] <= repSmall.BoundsMax[1] {
		t.Fatalf("expected taller Y bounds for larger height: small=%v large=%v", repSmall.BoundsMax[1], repLarge.BoundsMax[1])
	}

	// Lit toggle must enable/disable emissive materials across all styles.
	for _, st := range []string{"royal", "arcane", "scifi"} {
		builtLit, _, err := mdaisBuild(mdaisOptions{Style: st, Width: 6, Depth: 6, Height: 1.8, Steps: 3, Lit: true, Seed: 1})
		if err != nil {
			t.Fatalf("mdaisBuild %s lit: %v", st, err)
		}
		builtDark, _, err := mdaisBuild(mdaisOptions{Style: st, Width: 6, Depth: 6, Height: 1.8, Steps: 3, Lit: false, Seed: 1})
		if err != nil {
			t.Fatalf("mdaisBuild %s dark: %v", st, err)
		}

		mdaisAssertEmissive := func(lit bool, name string, em [3]float32) {
			if lit && em[0] <= 0 && em[1] <= 0 && em[2] <= 0 {
				t.Fatalf("style %s material %s: expected non-zero emissive when lit=true, got %v", st, name, em)
			}
			if !lit && (em[0] != 0 || em[1] != 0 || em[2] != 0) {
				t.Fatalf("style %s material %s: expected zero emissive when lit=false, got %v", st, name, em)
			}
		}
		for _, p := range builtLit.Drawables[0].Parts {
			if p.Material.Name == "dais_glow" || p.Material.Name == "dais_accent_glow" {
				mdaisAssertEmissive(true, p.Material.Name, [3]float32{p.Material.Emissive.X, p.Material.Emissive.Y, p.Material.Emissive.Z})
			}
		}
		for _, p := range builtDark.Drawables[0].Parts {
			if p.Material.Name == "dais_glow" || p.Material.Name == "dais_accent_glow" {
				mdaisAssertEmissive(false, p.Material.Name, [3]float32{p.Material.Emissive.X, p.Material.Emissive.Y, p.Material.Emissive.Z})
			}
		}
	}

	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "dais",
		"-style", "scifi",
		"-lit=false",
		"-o", outDark,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh dais dark exit %d, stderr=%s", code, stderr.String())
	}
	if _, err := os.Stat(outDark); err != nil {
		t.Fatalf("expected dark glb: %v", err)
	}
}

func TestMeshDaisDeterminism(t *testing.T) {
	dir := t.TempDir()
	for _, st := range []string{"royal", "arcane", "scifi"} {
		outA := filepath.Join(dir, st+"_a.glb")
		outB := filepath.Join(dir, st+"_b.glb")

		opts := mdaisOptions{
			Style:  st,
			Width:  6.5,
			Depth:  6.0,
			Height: 2.1,
			Steps:  4,
			Lit:    true,
			Seed:   42,
		}
		if _, err := mdaisWriteGLB(outA, opts); err != nil {
			t.Fatalf("%s write A: %v", st, err)
		}
		if _, err := mdaisWriteGLB(outB, opts); err != nil {
			t.Fatalf("%s write B: %v", st, err)
		}
		bytesA, err := os.ReadFile(outA)
		if err != nil {
			t.Fatalf("%s read A: %v", st, err)
		}
		bytesB, err := os.ReadFile(outB)
		if err != nil {
			t.Fatalf("%s read B: %v", st, err)
		}
		if !bytes.Equal(bytesA, bytesB) {
			t.Fatalf("style %s: expected byte-identical GLB for identical options and seed", st)
		}
	}
}

func TestMeshDaisCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "dais"},
		{"gen", "mesh", "dais", "extra.glb", "-o", outPath},
		{"gen", "mesh", "dais", "-style", "unknown", "-o", outPath},
		{"gen", "mesh", "dais", "-width", "0", "-o", outPath},
		{"gen", "mesh", "dais", "-depth", "-2", "-o", outPath},
		{"gen", "mesh", "dais", "-height", "0", "-o", outPath},
		{"gen", "mesh", "dais", "-steps", "1", "-o", outPath},
		{"gen", "mesh", "dais", "-steps", "6", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		code := Run(args, nil, &stdout, &stderr)
		if code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want %d (stderr=%s)", args, code, ExitUsage, stderr.String())
		}
	}
}
