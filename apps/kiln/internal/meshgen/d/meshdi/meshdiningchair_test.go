package meshdi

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

func TestMeshDiningChairAllStylesAndMeshValidity(t *testing.T) {
	styles := []struct {
		name         string
		minMaterials int
	}{
		{"medieval", 6},
		{"bistro", 7},
		{"modern", 7},
	}

	dir := t.TempDir()
	for _, tc := range styles {
		t.Run(tc.name, func(t *testing.T) {
			outPath := filepath.Join(dir, tc.name+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "mesh", "diningchair",
				"-style", tc.name,
				"-seed", "7",
				"-json",
				"-o", outPath,
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("gen mesh diningchair %s exit %d, stderr=%s stdout=%s", tc.name, code, stderr.String(), stdout.String())
			}

			var doc mdnchResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != outPath ||
				doc.Style != tc.name || !doc.Cushion ||
				doc.Vertices <= 0 || doc.Triangles <= 0 {
				t.Fatalf("unexpected doc: %+v", doc)
			}
			if doc.Submeshes < tc.minMaterials {
				t.Fatalf("style %s: got %d submeshes, want >= %d (%v)", tc.name, doc.Submeshes, tc.minMaterials, doc.Materials)
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-4 {
				t.Fatalf("style %s: expected grounded boundsMin.Y=0, got %v", tc.name, doc.BoundsMin)
			}
			if doc.BoundsMax[1] < 0.85 || doc.BoundsMax[1] > 1.10 {
				t.Fatalf("style %s: unexpected chair height maxY=%.3f", tc.name, doc.BoundsMax[1])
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

			// Verify finite vertices, valid UVs, unit normals, and in-range triangle indices.
			built, _, err := mdnchBuildScene(mdnchOptions{
				style:   tc.name,
				width:   mdnchDefaultWidth,
				depth:   mdnchDefaultDepth,
				height:  mdnchDefaultHeight,
				cushion: true,
				seed:    7,
			})
			if err != nil {
				t.Fatalf("mdnchBuildScene: %v", err)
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
							t.Fatalf("style %s part %s: non-finite UV at %d", tc.name, p.Material.Name, i)
						}
					}
				}
			}
		})
	}
}

func TestMeshDiningChairFlagsAndDeterminism(t *testing.T) {
	dir := t.TempDir()

	// Determinism: identical flags and seed must yield identical GLB bytes.
	outA := filepath.Join(dir, "bistro_a.glb")
	outB := filepath.Join(dir, "bistro_b.glb")
	for _, out := range []string{outA, outB} {
		var stdout, stderr bytes.Buffer
		if code := Run([]string{
			"gen", "mesh", "diningchair", "-style", "bistro", "-seed", "42", "-o", out,
		}, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("run failed: code=%d stderr=%s", code, stderr.String())
		}
		if !strings.Contains(stdout.String(), out) || !strings.Contains(stdout.String(), "style=bistro") {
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

	// Verify -cushion=false omits cushion submeshes and reduces vertex count across all styles.
	for _, st := range []string{"medieval", "bistro", "modern"} {
		_, withCush, err := mdnchBuildScene(mdnchOptions{
			style: st, width: mdnchDefaultWidth, depth: mdnchDefaultDepth, height: mdnchDefaultHeight, cushion: true, seed: 3,
		})
		if err != nil {
			t.Fatalf("%s with cushion: %v", st, err)
		}
		_, noCush, err := mdnchBuildScene(mdnchOptions{
			style: st, width: mdnchDefaultWidth, depth: mdnchDefaultDepth, height: mdnchDefaultHeight, cushion: false, seed: 3,
		})
		if err != nil {
			t.Fatalf("%s without cushion: %v", st, err)
		}
		if noCush.Submeshes >= withCush.Submeshes || noCush.Vertices >= withCush.Vertices {
			t.Fatalf("%s: expected -cushion=false to omit cushion submeshes: with=(%d verts, %d subs) without=(%d verts, %d subs)",
				st, withCush.Vertices, withCush.Submeshes, noCush.Vertices, noCush.Submeshes)
		}
		if math.Abs(noCush.BoundsMin[1]) > 1e-4 {
			t.Fatalf("%s without cushion not grounded: %v", st, noCush.BoundsMin)
		}
	}

	// Verify custom -width, -depth, -height stay grounded and scale dimensions.
	_, defaultRep, err := mdnchBuildScene(mdnchOptions{
		style: "modern", width: 0.50, depth: 0.52, height: 0.94, cushion: true, seed: 5,
	})
	if err != nil {
		t.Fatalf("default modern: %v", err)
	}
	_, tallWideRep, err := mdnchBuildScene(mdnchOptions{
		style: "modern", width: 0.66, depth: 0.62, height: 1.18, cushion: true, seed: 5,
	})
	if err != nil {
		t.Fatalf("tall modern: %v", err)
	}
	if math.Abs(tallWideRep.BoundsMin[1]) > 1e-4 {
		t.Fatalf("tall modern not grounded: %v", tallWideRep.BoundsMin)
	}
	if tallWideRep.BoundsMax[1] <= defaultRep.BoundsMax[1]+0.15 {
		t.Fatalf("expected taller chair: tall=%.3f default=%.3f", tallWideRep.BoundsMax[1], defaultRep.BoundsMax[1])
	}
	defW := defaultRep.BoundsMax[0] - defaultRep.BoundsMin[0]
	tallW := tallWideRep.BoundsMax[0] - tallWideRep.BoundsMin[0]
	if tallW <= defW+0.10 {
		t.Fatalf("expected wider chair: tallW=%.3f defW=%.3f", tallW, defW)
	}
}

func TestMeshDiningChairCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "diningchair"},
		{"gen", "mesh", "diningchair", "extra.glb", "-o", outPath},
		{"gen", "mesh", "diningchair", "-style", "unknown", "-o", outPath},
		{"gen", "mesh", "diningchair", "-width", "0", "-o", outPath},
		{"gen", "mesh", "diningchair", "-width", "-0.5", "-o", outPath},
		{"gen", "mesh", "diningchair", "-depth", "0", "-o", outPath},
		{"gen", "mesh", "diningchair", "-height", "0", "-o", outPath},
		{"gen", "mesh", "diningchair", "-height", "-1.2", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
