package meshch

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

func TestMeshChaiseLoungeAllStylesAndMeshValidity(t *testing.T) {
	styles := []struct {
		name         string
		minMaterials int
	}{
		{"victorian", 6},
		{"modern", 6},
		{"resort", 7},
	}

	dir := t.TempDir()
	for _, tc := range styles {
		t.Run(tc.name, func(t *testing.T) {
			outPath := filepath.Join(dir, tc.name+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "mesh", "chaiselounge",
				"-style", tc.name,
				"-seed", "11",
				"-json",
				"-o", outPath,
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("gen mesh chaiselounge %s exit %d, stderr=%s stdout=%s", tc.name, code, stderr.String(), stdout.String())
			}

			var doc mchslResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != outPath ||
				doc.Style != tc.name || !doc.Pillow ||
				doc.Vertices <= 0 || doc.Triangles <= 0 {
				t.Fatalf("unexpected doc: %+v", doc)
			}
			if doc.Submeshes < tc.minMaterials {
				t.Fatalf("style %s: got %d submeshes, want >= %d (%v)", tc.name, doc.Submeshes, tc.minMaterials, doc.Materials)
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-4 {
				t.Fatalf("style %s: expected grounded boundsMin.Y=0, got %v", tc.name, doc.BoundsMin)
			}
			if doc.BoundsMax[1] <= 0.4 {
				t.Fatalf("style %s: expected realistic height > 0.4m, got %.3f", tc.name, doc.BoundsMax[1])
			}

			// Verify GLB loads cleanly and has matching material count.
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

			// Verify mesh attribute finiteness, unit normals, UVs, and index bounds.
			built, _, err := mchslBuildScene(mchslOptions{
				style:  tc.name,
				pillow: true,
				seed:   11,
			})
			if err != nil {
				t.Fatalf("mchslBuildScene: %v", err)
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
					for i, nrm := range p.Mesh.Normals {
						l := math.Sqrt(float64(nrm.X*nrm.X + nrm.Y*nrm.Y + nrm.Z*nrm.Z))
						if math.IsNaN(l) || math.Abs(l-1.0) > 1e-3 {
							t.Fatalf("style %s part %s: non-unit normal at %d (len=%v)", tc.name, p.Material.Name, i, l)
						}
					}
					for i, uv := range p.Mesh.UVs {
						if math.IsNaN(float64(uv.X)) || math.IsNaN(float64(uv.Y)) ||
							math.IsInf(float64(uv.X), 0) || math.IsInf(float64(uv.Y), 0) {
							t.Fatalf("style %s part %s: non-finite uv at %d", tc.name, p.Material.Name, i)
						}
					}
				}
			}
		})
	}
}

func TestMeshChaiseLoungeVariationsAndDeterminism(t *testing.T) {
	dir := t.TempDir()

	// Determinism check: identical options and seed produce identical GLB bytes.
	outA := filepath.Join(dir, "victorian_a.glb")
	outB := filepath.Join(dir, "victorian_b.glb")
	for _, out := range []string{outA, outB} {
		var stdout, stderr bytes.Buffer
		if code := Run([]string{
			"gen", "mesh", "chaiselounge", "-style", "victorian", "-pillow=true", "-seed", "42", "-o", out,
		}, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("run failed: code=%d stderr=%s", code, stderr.String())
		}
		if !strings.Contains(stdout.String(), out) || !strings.Contains(stdout.String(), "style=victorian") || !strings.Contains(stdout.String(), "pillow=true") {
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

	// Pillow toggle: -pillow=false reduces geometry and drops pillow material for every style.
	pillowCases := []struct {
		style      string
		pillowName string
	}{
		{"victorian", "bolster_velvet"},
		{"modern", "leather_headrest"},
		{"resort", "bolster_canvas"},
	}
	for _, tc := range pillowCases {
		_, withRep, err := mchslBuildScene(mchslOptions{style: tc.style, pillow: true, seed: 3})
		if err != nil {
			t.Fatalf("%s with pillow: %v", tc.style, err)
		}
		_, withoutRep, err := mchslBuildScene(mchslOptions{style: tc.style, pillow: false, seed: 3})
		if err != nil {
			t.Fatalf("%s without pillow: %v", tc.style, err)
		}
		if withoutRep.Vertices >= withRep.Vertices {
			t.Fatalf("style %s: expected -pillow=false to reduce vertices: with=%d without=%d", tc.style, withRep.Vertices, withoutRep.Vertices)
		}
		for _, m := range withoutRep.Materials {
			if m == tc.pillowName {
				t.Fatalf("style %s: expected %s omitted when -pillow=false, got %v", tc.style, tc.pillowName, withoutRep.Materials)
			}
		}
		if math.Abs(withoutRep.BoundsMin[1]) > 1e-4 {
			t.Fatalf("style %s without pillow not grounded: %v", tc.style, withoutRep.BoundsMin)
		}
	}

	// Custom dimensions stay grounded and reflect requested proportions.
	_, customRep, err := mchslBuildScene(mchslOptions{
		style: "resort", width: 0.92, depth: 2.20, height: 1.02, pillow: true, seed: 5,
	})
	if err != nil {
		t.Fatalf("custom build: %v", err)
	}
	if math.Abs(customRep.BoundsMin[1]) > 1e-4 {
		t.Fatalf("custom resort not grounded: %v", customRep.BoundsMin)
	}
	depthSpan := customRep.BoundsMax[2] - customRep.BoundsMin[2]
	if depthSpan < 2.15 || depthSpan > 2.35 {
		t.Fatalf("expected custom resort depth span near 2.20m, got %.3f", depthSpan)
	}
	if customRep.BoundsMax[1] < 0.85 {
		t.Fatalf("expected custom resort height >= 0.85m, got %.3f", customRep.BoundsMax[1])
	}
}

func TestMeshChaiseLoungeCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "chaiselounge"},
		{"gen", "mesh", "chaiselounge", "extra.glb", "-o", outPath},
		{"gen", "mesh", "chaiselounge", "-style", "unknown", "-o", outPath},
		{"gen", "mesh", "chaiselounge", "-width", "-0.5", "-o", outPath},
		{"gen", "mesh", "chaiselounge", "-depth", "-1", "-o", outPath},
		{"gen", "mesh", "chaiselounge", "-height", "-0.8", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
