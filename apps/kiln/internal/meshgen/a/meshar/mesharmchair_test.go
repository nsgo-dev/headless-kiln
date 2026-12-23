package meshar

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

func TestMeshArmchairAllStylesAndMeshValidity(t *testing.T) {
	styles := []struct {
		name         string
		minMaterials int
	}{
		{"wingback", 7},
		{"lounge", 7},
		{"castle", 7},
	}

	dir := t.TempDir()
	for _, tc := range styles {
		t.Run(tc.name, func(t *testing.T) {
			outPath := filepath.Join(dir, tc.name+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "mesh", "armchair",
				"-style", tc.name,
				"-ottoman=true",
				"-seed", "7",
				"-json",
				"-o", outPath,
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("gen mesh armchair %s exit %d, stderr=%s stdout=%s", tc.name, code, stderr.String(), stdout.String())
			}

			var doc marmcxResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != outPath ||
				doc.Style != tc.name || !doc.Ottoman ||
				doc.Vertices <= 0 || doc.Triangles <= 0 {
				t.Fatalf("unexpected doc: %+v", doc)
			}
			if doc.Submeshes < tc.minMaterials {
				t.Fatalf("style %s: got %d submeshes, want >= %d (%v)", tc.name, doc.Submeshes, tc.minMaterials, doc.Materials)
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-4 {
				t.Fatalf("style %s: expected grounded boundsMin.Y=0, got %v", tc.name, doc.BoundsMin)
			}
			if math.Abs(doc.BoundsMax[1]-marmcxDefaultHeight) > 0.06 {
				t.Fatalf("style %s: expected maxY near %.2f, got %.4f", tc.name, marmcxDefaultHeight, doc.BoundsMax[1])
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
				t.Fatalf("GLB materials=%d, report submeshes=%d", len(g.Materials), doc.Submeshes)
			}

			// Validate built mesh geometry directly: finite positions/UVs, unit normals, valid indices.
			built, _, err := marmcxBuildScene(marmcxOptions{
				Style:   tc.name,
				Width:   marmcxDefaultWidth,
				Depth:   marmcxDefaultDepth,
				Height:  marmcxDefaultHeight,
				Ottoman: true,
				Seed:    7,
			})
			if err != nil {
				t.Fatalf("marmcxBuildScene: %v", err)
			}
			for _, d := range built.Drawables {
				for _, p := range d.Parts {
					nVerts := uint32(len(p.Mesh.Positions))
					if nVerts == 0 || len(p.Mesh.Normals) != int(nVerts) || len(p.Mesh.UVs) != int(nVerts) {
						t.Fatalf("style %s part %s: mismatched attribute lengths", tc.name, p.Material.Name)
					}
					if len(p.Mesh.Indices) == 0 || len(p.Mesh.Indices)%3 != 0 {
						t.Fatalf("style %s part %s: invalid index count %d", tc.name, p.Material.Name, len(p.Mesh.Indices))
					}
					for _, idx := range p.Mesh.Indices {
						if idx >= nVerts {
							t.Fatalf("style %s part %s: index %d out of range (%d)", tc.name, p.Material.Name, idx, nVerts)
						}
					}
					for i, pos := range p.Mesh.Positions {
						if math.IsNaN(float64(pos.X)) || math.IsNaN(float64(pos.Y)) || math.IsNaN(float64(pos.Z)) ||
							math.IsInf(float64(pos.X), 0) || math.IsInf(float64(pos.Y), 0) || math.IsInf(float64(pos.Z), 0) {
							t.Fatalf("style %s part %s: non-finite position at %d", tc.name, p.Material.Name, i)
						}
					}
					for i, uv := range p.Mesh.UVs {
						if math.IsNaN(float64(uv.X)) || math.IsNaN(float64(uv.Y)) ||
							math.IsInf(float64(uv.X), 0) || math.IsInf(float64(uv.Y), 0) {
							t.Fatalf("style %s part %s: non-finite UV at %d", tc.name, p.Material.Name, i)
						}
					}
					for i, nrm := range p.Mesh.Normals {
						l := math.Sqrt(float64(nrm.X*nrm.X + nrm.Y*nrm.Y + nrm.Z*nrm.Z))
						if math.IsNaN(l) || math.Abs(l-1.0) > 1e-3 {
							t.Fatalf("style %s part %s: non-unit normal at %d (len=%v)", tc.name, p.Material.Name, i, l)
						}
					}
				}
			}
		})
	}
}

func TestMeshArmchairOttomanCustomDimsAndDeterminism(t *testing.T) {
	dir := t.TempDir()

	// Determinism: two runs with identical flags and seed must produce identical GLB bytes.
	outA := filepath.Join(dir, "wingback_a.glb")
	outB := filepath.Join(dir, "wingback_b.glb")
	for _, out := range []string{outA, outB} {
		var stdout, stderr bytes.Buffer
		if code := Run([]string{
			"gen", "mesh", "armchair", "-style", "wingback", "-ottoman=true", "-seed", "42", "-o", out,
		}, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("run failed: code=%d stderr=%s", code, stderr.String())
		}
		if !strings.Contains(stdout.String(), out) || !strings.Contains(stdout.String(), "style=wingback") || !strings.Contains(stdout.String(), "ottoman=true") {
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
		t.Fatalf("expected byte-for-byte deterministic GLB output")
	}

	// Ottoman toggle across all three styles: ottoman=true adds geometry and extends forward +Z.
	for _, style := range []string{"wingback", "lounge", "castle"} {
		noOttOpts := marmcxOptions{
			Style:   style,
			Width:   marmcxDefaultWidth,
			Depth:   marmcxDefaultDepth,
			Height:  marmcxDefaultHeight,
			Ottoman: false,
			Seed:    5,
		}
		withOttOpts := noOttOpts
		withOttOpts.Ottoman = true

		_, repNo, err := marmcxBuildScene(noOttOpts)
		if err != nil {
			t.Fatalf("%s no ottoman: %v", style, err)
		}
		_, repWith, err := marmcxBuildScene(withOttOpts)
		if err != nil {
			t.Fatalf("%s with ottoman: %v", style, err)
		}
		if repWith.Vertices <= repNo.Vertices {
			t.Fatalf("%s: expected ottoman=true vertices (%d) > ottoman=false (%d)", style, repWith.Vertices, repNo.Vertices)
		}
		if repWith.BoundsMax[2] <= repNo.BoundsMax[2]+0.25 {
			t.Fatalf("%s: expected ottoman=true to extend +Z forward: with=%.3f without=%.3f", style, repWith.BoundsMax[2], repNo.BoundsMax[2])
		}
		if math.Abs(repNo.BoundsMin[1]) > 1e-4 || math.Abs(repWith.BoundsMin[1]) > 1e-4 {
			t.Fatalf("%s: expected grounded minY=0 for both ottoman states: no=%v with=%v", style, repNo.BoundsMin, repWith.BoundsMin)
		}
	}

	// Custom dimensions scaling and grounding check.
	customOpts := marmcxOptions{
		Style:   "castle",
		Width:   1.15,
		Depth:   1.05,
		Height:  1.35,
		Ottoman: false,
		Seed:    9,
	}
	_, repCustom, err := marmcxBuildScene(customOpts)
	if err != nil {
		t.Fatalf("custom castle: %v", err)
	}
	if math.Abs(repCustom.BoundsMin[1]) > 1e-4 {
		t.Fatalf("custom castle not grounded: %v", repCustom.BoundsMin)
	}
	if math.Abs(repCustom.BoundsMax[1]-1.35) > 0.06 {
		t.Fatalf("expected custom height ~1.35, got %.4f", repCustom.BoundsMax[1])
	}
	spanX := repCustom.BoundsMax[0] - repCustom.BoundsMin[0]
	if spanX < 1.0 || spanX > 1.35 {
		t.Fatalf("expected custom width near 1.15, got spanX=%.4f", spanX)
	}
}

func TestMeshArmchairCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "armchair"},
		{"gen", "mesh", "armchair", "extra.glb", "-o", outPath},
		{"gen", "mesh", "armchair", "-style", "unknown", "-o", outPath},
		{"gen", "mesh", "armchair", "-width", "0", "-o", outPath},
		{"gen", "mesh", "armchair", "-width", "-1.2", "-o", outPath},
		{"gen", "mesh", "armchair", "-depth", "0", "-o", outPath},
		{"gen", "mesh", "armchair", "-depth", "-0.5", "-o", outPath},
		{"gen", "mesh", "armchair", "-height", "0", "-o", outPath},
		{"gen", "mesh", "armchair", "-height", "-1", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
