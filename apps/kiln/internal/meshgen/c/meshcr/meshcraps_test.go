package meshcr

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

func TestMeshCrapsStylesAndMeshValidity(t *testing.T) {
	dir := t.TempDir()
	styles := []struct {
		name         string
		minSubmeshes int
	}{
		{"vegas", 9},
		{"speakeasy", 9},
		{"brass", 9},
	}

	for _, tc := range styles {
		t.Run(tc.name, func(t *testing.T) {
			outPath := filepath.Join(dir, tc.name+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "mesh", "craps",
				"-style", tc.name,
				"-width", "3.80",
				"-depth", "1.55",
				"-height", "1.08",
				"-props=true",
				"-seed", "7",
				"-json",
				"-o", outPath,
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("gen mesh craps %s exit %d, stderr=%s stdout=%s", tc.name, code, stderr.String(), stdout.String())
			}

			var doc mcrpsResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != outPath {
				t.Fatalf("unexpected result header: %+v", doc)
			}
			if doc.Style != tc.name || !doc.Props || doc.Seed != 7 {
				t.Fatalf("style %s report mismatch: %+v", tc.name, doc.mcrpsReport)
			}
			if doc.Vertices <= 0 || doc.Triangles <= 0 || doc.Submeshes < tc.minSubmeshes {
				t.Fatalf("style %s geometry counts too low: %+v", tc.name, doc.mcrpsReport)
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-4 {
				t.Fatalf("style %s expected grounded boundsMin.Y=0, got %v", tc.name, doc.BoundsMin)
			}
			if doc.BoundsMax[1] < 1.0 {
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

			built, _, err := mcrpsBuild(mcrpsOptions{
				Style:  doc.Style,
				Width:  doc.Width,
				Depth:  doc.Depth,
				Height: doc.Height,
				Props:  doc.Props,
				Seed:   doc.Seed,
			})
			if err != nil {
				t.Fatalf("mcrpsBuild(%s): %v", tc.name, err)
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

func TestMeshCrapsPropsToggleCustomDimsAndPlainOutput(t *testing.T) {
	dir := t.TempDir()
	outWithProps := filepath.Join(dir, "with_props.glb")
	outNoProps := filepath.Join(dir, "no_props.glb")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "craps",
		"-style", "speakeasy",
		"-width", "2.90",
		"-depth", "1.30",
		"-height", "0.98",
		"-props=true",
		"-o", outWithProps,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh craps with props exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outWithProps) || !strings.Contains(stdout.String(), "style=speakeasy") || !strings.Contains(stdout.String(), "props=true") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}

	_, repWithProps, err := mcrpsBuild(mcrpsOptions{Style: "vegas", Width: 3.6, Depth: 1.5, Height: 1.06, Props: true, Seed: 3})
	if err != nil {
		t.Fatalf("mcrpsBuild with props: %v", err)
	}
	_, repNoProps, err := mcrpsBuild(mcrpsOptions{Style: "vegas", Width: 3.6, Depth: 1.5, Height: 1.06, Props: false, Seed: 3})
	if err != nil {
		t.Fatalf("mcrpsBuild without props: %v", err)
	}
	if repWithProps.Vertices <= repNoProps.Vertices || repWithProps.Triangles <= repNoProps.Triangles {
		t.Fatalf("expected -props=true to add geometry: with=%+v without=%+v", repWithProps, repNoProps)
	}
	if repWithProps.Submeshes <= repNoProps.Submeshes {
		t.Fatalf("expected -props=true to add rattan stickman hook submesh: with=%d without=%d", repWithProps.Submeshes, repNoProps.Submeshes)
	}

	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "craps",
		"-style", "brass",
		"-width", "2.40",
		"-depth", "1.20",
		"-height", "1.00",
		"-props=false",
		"-o", outNoProps,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh craps no props exit %d, stderr=%s", code, stderr.String())
	}
	if _, err := os.Stat(outNoProps); err != nil {
		t.Fatalf("expected no_props glb: %v", err)
	}
}

func TestMeshCrapsDeterminism(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")

	opts := mcrpsOptions{
		Style:  "brass",
		Width:  3.60,
		Depth:  1.50,
		Height: 1.06,
		Props:  true,
		Seed:   42,
	}
	if _, err := mcrpsWriteGLB(outA, opts); err != nil {
		t.Fatalf("write A: %v", err)
	}
	if _, err := mcrpsWriteGLB(outB, opts); err != nil {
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

func TestMeshCrapsCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "craps"},
		{"gen", "mesh", "craps", "extra.glb", "-o", outPath},
		{"gen", "mesh", "craps", "-style", "unknown", "-o", outPath},
		{"gen", "mesh", "craps", "-width", "0", "-o", outPath},
		{"gen", "mesh", "craps", "-depth", "-1.5", "-o", outPath},
		{"gen", "mesh", "craps", "-height", "0", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		code := Run(args, nil, &stdout, &stderr)
		if code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want %d (stderr=%s)", args, code, ExitUsage, stderr.String())
		}
	}
}
