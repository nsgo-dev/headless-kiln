package meshsh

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

func TestMeshShowerStallAllStylesAndMeshValidity(t *testing.T) {
	styles := []struct {
		name           string
		minMaterials   int
		expectMaterial string
	}{
		{"modern", 9, "tempered_glass"},
		{"locker", 9, "shower_curtain"},
		{"vintage", 9, "shower_curtain"},
	}

	dir := t.TempDir()
	for _, tc := range styles {
		t.Run(tc.name, func(t *testing.T) {
			outPath := filepath.Join(dir, tc.name+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "mesh", "showerstall",
				"-style", tc.name,
				"-seed", "7",
				"-json",
				"-o", outPath,
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("gen mesh showerstall %s exit %d, stderr=%s stdout=%s", tc.name, code, stderr.String(), stdout.String())
			}

			var doc mshwsResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != outPath ||
				doc.Style != tc.name || doc.Vertices <= 0 || doc.Triangles <= 0 {
				t.Fatalf("unexpected doc: %+v", doc)
			}
			if doc.Submeshes < tc.minMaterials {
				t.Fatalf("style %s: got %d submeshes, want >= %d (%v)", tc.name, doc.Submeshes, tc.minMaterials, doc.Materials)
			}
			foundExpected := false
			for _, m := range doc.Materials {
				if m == tc.expectMaterial {
					foundExpected = true
					break
				}
			}
			if !foundExpected {
				t.Fatalf("style %s: expected material %q in %v", tc.name, tc.expectMaterial, doc.Materials)
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-4 {
				t.Fatalf("style %s: expected grounded boundsMin.Y=0, got %v", tc.name, doc.BoundsMin)
			}
			if doc.BoundsMax[1] < doc.Height-0.05 {
				t.Fatalf("style %s: expected maxY near height %.3f, got %.3f", tc.name, doc.Height, doc.BoundsMax[1])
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
			built, _, err := mshwsBuildScene(mshwsOptions{
				style: tc.name,
				open:  0.25,
				seed:  7,
			})
			if err != nil {
				t.Fatalf("mshwsBuildScene: %v", err)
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

func TestMeshShowerStallVariationsAndDeterminism(t *testing.T) {
	dir := t.TempDir()

	// Determinism check: identical options and seed produce identical GLB bytes.
	outA := filepath.Join(dir, "modern_a.glb")
	outB := filepath.Join(dir, "modern_b.glb")
	for _, out := range []string{outA, outB} {
		var stdout, stderr bytes.Buffer
		if code := Run([]string{
			"gen", "mesh", "showerstall", "-style", "modern", "-open", "0.5", "-seed", "42", "-o", out,
		}, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("run failed: code=%d stderr=%s", code, stderr.String())
		}
		if !strings.Contains(stdout.String(), out) || !strings.Contains(stdout.String(), "style=modern") {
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

	// Modern glass door swing: open=1.0 swings door outward, increasing BoundsMax[2].
	_, closedRep, err := mshwsBuildScene(mshwsOptions{style: "modern", open: 0.0, seed: 1})
	if err != nil {
		t.Fatalf("closed modern build: %v", err)
	}
	_, openRep, err := mshwsBuildScene(mshwsOptions{style: "modern", open: 1.0, seed: 1})
	if err != nil {
		t.Fatalf("open modern build: %v", err)
	}
	if openRep.BoundsMax[2] <= closedRep.BoundsMax[2]+0.35 {
		t.Fatalf("expected open=1.0 to swing glass door outward in +Z: closed=%.3f open=%.3f", closedRep.BoundsMax[2], openRep.BoundsMax[2])
	}

	// Locker curtain pull-back: open=0.0 vs open=1.0 produces distinct GLB bytes.
	lockerClosed := filepath.Join(dir, "locker_closed.glb")
	lockerOpen := filepath.Join(dir, "locker_open.glb")
	if _, err := mshwsWriteGLB(lockerClosed, mshwsOptions{style: "locker", open: 0.0, seed: 3}); err != nil {
		t.Fatalf("locker closed: %v", err)
	}
	if _, err := mshwsWriteGLB(lockerOpen, mshwsOptions{style: "locker", open: 1.0, seed: 3}); err != nil {
		t.Fatalf("locker open: %v", err)
	}
	lcBytes, err := os.ReadFile(lockerClosed)
	if err != nil {
		t.Fatalf("read locker closed: %v", err)
	}
	loBytes, err := os.ReadFile(lockerOpen)
	if err != nil {
		t.Fatalf("read locker open: %v", err)
	}
	if bytes.Equal(lcBytes, loBytes) {
		t.Fatalf("expected locker curtain -open 0.0 vs 1.0 to differ")
	}

	// Custom dimensions stay grounded and reflect requested width, depth, and height.
	_, customRep, err := mshwsBuildScene(mshwsOptions{
		style:  "vintage",
		width:  1.45,
		depth:  1.20,
		height: 2.40,
		open:   0.3,
		seed:   9,
	})
	if err != nil {
		t.Fatalf("custom vintage build: %v", err)
	}
	if math.Abs(customRep.BoundsMin[1]) > 1e-4 {
		t.Fatalf("custom vintage not grounded: %v", customRep.BoundsMin)
	}
	spanX := customRep.BoundsMax[0] - customRep.BoundsMin[0]
	if spanX < 1.40 || spanX > 1.65 {
		t.Fatalf("expected custom vintage X span near 1.45, got %.3f", spanX)
	}
	if customRep.BoundsMax[1] < 2.38 || customRep.BoundsMax[1] > 2.55 {
		t.Fatalf("expected custom vintage maxY near 2.44, got %.3f", customRep.BoundsMax[1])
	}
}

func TestMeshShowerStallCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "showerstall"},
		{"gen", "mesh", "showerstall", "extra.glb", "-o", outPath},
		{"gen", "mesh", "showerstall", "-style", "unknown", "-o", outPath},
		{"gen", "mesh", "showerstall", "-width", "-0.5", "-o", outPath},
		{"gen", "mesh", "showerstall", "-depth", "-1", "-o", outPath},
		{"gen", "mesh", "showerstall", "-height", "-0.8", "-o", outPath},
		{"gen", "mesh", "showerstall", "-open", "-0.1", "-o", outPath},
		{"gen", "mesh", "showerstall", "-open", "1.2", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
