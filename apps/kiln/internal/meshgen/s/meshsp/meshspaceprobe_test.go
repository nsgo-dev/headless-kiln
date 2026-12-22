package meshsp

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

func TestMeshSpaceProbeAllStylesAndValidity(t *testing.T) {
	styles := []struct {
		name         string
		minSubmeshes int
		minSpanX     float64
		minSpanY     float64
		minSpanZ     float64
	}{
		{"voyager", 9, 6.0, 2.5, 3.0},
		{"orbiter", 10, 8.0, 2.5, 2.0},
		{"recon", 9, 2.5, 2.0, 1.8},
	}

	dir := t.TempDir()
	for _, tc := range styles {
		t.Run(tc.name, func(t *testing.T) {
			outPath := filepath.Join(dir, tc.name+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "mesh", "spaceprobe",
				"-style", tc.name,
				"-seed", "42",
				"-json",
				"-out", outPath,
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("style %s failed with exit %d: stderr=%s stdout=%s", tc.name, code, stderr.String(), stdout.String())
			}

			var doc mspcbResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != outPath || doc.Style != tc.name {
				t.Fatalf("unexpected header: %+v", doc)
			}
			if doc.Material != mspcbDefaultMaterial {
				t.Fatalf("expected default material %q, got %q", mspcbDefaultMaterial, doc.Material)
			}
			if !doc.Lit || !doc.HasEmissive {
				t.Fatalf("expected lit and emissive true by default: %+v", doc)
			}
			if doc.Vertices <= 0 || doc.Triangles <= 0 || doc.Submeshes < tc.minSubmeshes {
				t.Fatalf("unexpected mesh stats: verts=%d tris=%d submeshes=%d", doc.Vertices, doc.Triangles, doc.Submeshes)
			}
			if len(doc.Materials) != doc.Submeshes {
				t.Fatalf("materials count=%d, want submeshes=%d", len(doc.Materials), doc.Submeshes)
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-4 {
				t.Fatalf("style %s not grounded on y=0: BoundsMin[1]=%v", tc.name, doc.BoundsMin[1])
			}
			spanX := doc.BoundsMax[0] - doc.BoundsMin[0]
			spanY := doc.BoundsMax[1] - doc.BoundsMin[1]
			spanZ := doc.BoundsMax[2] - doc.BoundsMin[2]
			if spanX < tc.minSpanX || spanY < tc.minSpanY || spanZ < tc.minSpanZ {
				t.Fatalf("style %s bounds too small: span=(%.2f, %.2f, %.2f)", tc.name, spanX, spanY, spanZ)
			}

			data, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read glb: %v", err)
			}
			g, err := gltf.Load(data, nil)
			if err != nil {
				t.Fatalf("gltf.Load failed: %v", err)
			}
			if len(g.Materials) != doc.Submeshes {
				t.Fatalf("glb materials=%d, want submeshes=%d", len(g.Materials), doc.Submeshes)
			}

			// Validate raw mesh buffers directly.
			built, _, err := mspcbBuild(mspcbOptions{
				Style:    tc.name,
				Material: mspcbDefaultMaterial,
				Lit:      true,
				Seed:     42,
			})
			if err != nil {
				t.Fatalf("mspcbBuild failed: %v", err)
			}
			for _, d := range built.Drawables {
				for _, p := range d.Parts {
					nVerts := uint32(len(p.Mesh.Positions))
					if len(p.Mesh.Normals) != int(nVerts) || len(p.Mesh.UVs) != int(nVerts) {
						t.Fatalf("attribute length mismatch in %s", p.Material.Name)
					}
					if len(p.Mesh.Indices)%3 != 0 {
						t.Fatalf("index count not multiple of 3 in %s", p.Material.Name)
					}
					for _, idx := range p.Mesh.Indices {
						if idx >= nVerts {
							t.Fatalf("index %d out of range [0,%d) in %s", idx, nVerts, p.Material.Name)
						}
					}
					for i, pos := range p.Mesh.Positions {
						if math.IsNaN(float64(pos.X)) || math.IsNaN(float64(pos.Y)) || math.IsNaN(float64(pos.Z)) ||
							math.IsInf(float64(pos.X), 0) || math.IsInf(float64(pos.Y), 0) || math.IsInf(float64(pos.Z), 0) {
							t.Fatalf("non-finite position at %d in %s", i, p.Material.Name)
						}
						n := p.Mesh.Normals[i]
						nl := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
						if math.Abs(nl-1.0) > 1e-3 {
							t.Fatalf("non-unit normal len=%v at %d in %s", nl, i, p.Material.Name)
						}
						uv := p.Mesh.UVs[i]
						if math.IsNaN(float64(uv.X)) || math.IsNaN(float64(uv.Y)) ||
							math.IsInf(float64(uv.X), 0) || math.IsInf(float64(uv.Y), 0) {
							t.Fatalf("non-finite uv at %d in %s", i, p.Material.Name)
						}
					}
				}
			}
		})
	}
}

func TestMeshSpaceProbeMaterialsFlagsAndDeterminism(t *testing.T) {
	dir := t.TempDir()

	// Determinism: identical inputs produce byte-identical GLBs.
	outA := filepath.Join(dir, "orbiter_a.glb")
	outB := filepath.Join(dir, "orbiter_b.glb")
	for _, out := range []string{outA, outB} {
		var stdout, stderr bytes.Buffer
		if code := Run([]string{
			"gen", "mesh", "spaceprobe",
			"-style", "orbiter",
			"-material", "scientific",
			"-span", "11.2",
			"-diameter", "2.6",
			"-height", "3.4",
			"-seed", "77",
			"-out", out,
		}, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("run failed: exit=%d stderr=%s", code, stderr.String())
		}
		if !strings.Contains(stdout.String(), "style=orbiter") || !strings.Contains(stdout.String(), "material=scientific") || !strings.Contains(stdout.String(), out) {
			t.Fatalf("unexpected plain stdout: %q", stdout.String())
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
		t.Fatalf("expected deterministic byte-identical GLB output")
	}

	// Verify all material presets produce distinct gold-foil base colors.
	seenColors := make(map[string]bool)
	for _, preset := range []string{"nasa", "stealth", "scientific", "weathered"} {
		built, rep, err := mspcbBuild(mspcbOptions{
			Style:    "voyager",
			Material: preset,
			Lit:      true,
			Seed:     11,
		})
		if err != nil {
			t.Fatalf("preset %s build: %v", preset, err)
		}
		if rep.Material != preset {
			t.Fatalf("preset %s mismatch: %+v", preset, rep)
		}
		bc := built.Drawables[0].Parts[0].Material.BaseColor
		key := string([]byte{
			byte(bc.X * 255),
			byte(bc.Y * 255),
			byte(bc.Z * 255),
		})
		if seenColors[key] {
			t.Fatalf("material preset %s duplicated base color %+v", preset, bc)
		}
		seenColors[key] = true
	}

	// Compare -lit=true vs -lit=false across styles.
	for _, style := range []string{"voyager", "orbiter", "recon"} {
		_, repLit, err := mspcbBuild(mspcbOptions{Style: style, Lit: true, Seed: 7})
		if err != nil {
			t.Fatalf("%s lit build: %v", style, err)
		}
		_, repUnlit, err := mspcbBuild(mspcbOptions{Style: style, Lit: false, Seed: 7})
		if err != nil {
			t.Fatalf("%s unlit build: %v", style, err)
		}
		if !repLit.HasEmissive {
			t.Fatalf("%s expected HasEmissive=true when -lit=true", style)
		}
		if repUnlit.HasEmissive || repUnlit.Lit {
			t.Fatalf("%s expected HasEmissive=false and Lit=false when -lit=false: %+v", style, repUnlit)
		}
		if repUnlit.Submeshes >= repLit.Submeshes {
			t.Fatalf("%s expected -lit=false to emit fewer submeshes: unlit=%d lit=%d", style, repUnlit.Submeshes, repLit.Submeshes)
		}
	}
}

func TestMeshSpaceProbeCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "spaceprobe"},
		{"gen", "mesh", "spaceprobe", "extra.glb", "-out", outPath},
		{"gen", "mesh", "spaceprobe", "-style", "unknown", "-out", outPath},
		{"gen", "mesh", "spaceprobe", "-material", "unknown", "-out", outPath},
		{"gen", "mesh", "spaceprobe", "-span", "-1", "-out", outPath},
		{"gen", "mesh", "spaceprobe", "-diameter", "-2", "-out", outPath},
		{"gen", "mesh", "spaceprobe", "-height", "-3", "-out", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
