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
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

func TestMeshChimneyStackAllStyles(t *testing.T) {
	dir := t.TempDir()
	cases := []struct {
		style        string
		wantSubmesh  int
		wantMaterial string
	}{
		{style: "victorian", wantSubmesh: 6, wantMaterial: "chimneystack_terracotta"},
		{style: "factory", wantSubmesh: 6, wantMaterial: "chimneystack_beacon"},
		{style: "stone", wantSubmesh: 7, wantMaterial: "chimneystack_ember"},
	}

	for _, tc := range cases {
		t.Run(tc.style, func(t *testing.T) {
			outPath := filepath.Join(dir, tc.style+".glb")
			var stdout, stderr bytes.Buffer
			if code := Run([]string{
				"gen", "mesh", "chimneystack",
				"-style", tc.style,
				"-pots", "3",
				"-lit=true",
				"-seed", "7",
				"-json",
				"-o", outPath,
			}, nil, &stdout, &stderr); code != ExitOK {
				t.Fatalf("gen mesh chimneystack %s exit %d, stderr=%s stdout=%s", tc.style, code, stderr.String(), stdout.String())
			}

			var doc mchmsResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != outPath ||
				doc.Style != tc.style || doc.Pots != 3 || !doc.Lit ||
				doc.Submeshes != tc.wantSubmesh || doc.Vertices <= 0 || doc.Triangles <= 0 {
				t.Fatalf("unexpected doc for %s: %+v", tc.style, doc)
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-4 {
				t.Fatalf("expected grounded boundsMin.Y=0 for %s, got %v", tc.style, doc.BoundsMin)
			}
			if doc.Width <= 0 || doc.Depth <= 0 || doc.Height <= 0 {
				t.Fatalf("expected positive dimensions for %s, got %.3fx%.3fx%.3f", tc.style, doc.Width, doc.Depth, doc.Height)
			}

			foundMat := false
			for _, m := range doc.Materials {
				if m == tc.wantMaterial {
					foundMat = true
					break
				}
			}
			if !foundMat {
				t.Fatalf("%s: expected material %q in %v", tc.style, tc.wantMaterial, doc.Materials)
			}

			data, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read glb %s: %v", outPath, err)
			}
			g, err := gltf.Load(data, nil)
			if err != nil {
				t.Fatalf("gltf.Load %s failed: %v", tc.style, err)
			}
			if len(g.Materials) != tc.wantSubmesh {
				t.Fatalf("%s: expected %d materials in GLB, got %d", tc.style, tc.wantSubmesh, len(g.Materials))
			}
		})
	}
}

func TestMeshChimneyStackMeshValidity(t *testing.T) {
	cases := []mchmsOptions{
		{style: "victorian", pots: 1, lit: true, seed: 11},
		{style: "victorian", pots: 4, lit: false, seed: 19},
		{style: "factory", pots: 3, lit: true, seed: 22},
		{style: "stone", pots: 3, lit: true, seed: 33},
		{style: "factory", width: 3.0, depth: 3.0, height: 15.0, pots: 2, lit: false, seed: 44},
	}

	for _, opts := range cases {
		built, rep, err := mchmsBuild(opts)
		if err != nil {
			t.Fatalf("mchmsBuild(%+v): %v", opts, err)
		}
		if rep.Vertices == 0 || rep.Triangles == 0 {
			t.Fatalf("mchmsBuild(%+v): empty mesh", opts)
		}
		if math.Abs(rep.BoundsMin[1]) > 1e-4 {
			t.Fatalf("mchmsBuild(%+v): not grounded, minY=%v", opts, rep.BoundsMin[1])
		}
		for _, dr := range built.Drawables {
			for _, part := range dr.Parts {
				m := part.Mesh
				if len(m.Positions) != len(m.Normals) || len(m.Positions) != len(m.UVs) {
					t.Fatalf("%s part %s: mismatched attribute lengths", opts.style, part.Material.Name)
				}
				for i, p := range m.Positions {
					if !mchmsIsFinite(float64(p.X)) || !mchmsIsFinite(float64(p.Y)) || !mchmsIsFinite(float64(p.Z)) {
						t.Fatalf("%s part %s: non-finite position at %d: %v", opts.style, part.Material.Name, i, p)
					}
				}
				for i, n := range m.Normals {
					nx, ny, nz := float64(n.X), float64(n.Y), float64(n.Z)
					if !mchmsIsFinite(nx) || !mchmsIsFinite(ny) || !mchmsIsFinite(nz) {
						t.Fatalf("%s part %s: non-finite normal at %d: %v", opts.style, part.Material.Name, i, n)
					}
					nl := math.Sqrt(nx*nx + ny*ny + nz*nz)
					if math.Abs(nl-1.0) > 1e-3 {
						t.Fatalf("%s part %s: non-unit normal at %d: len=%v", opts.style, part.Material.Name, i, nl)
					}
				}
				for i, uv := range m.UVs {
					if !mchmsIsFinite(float64(uv.X)) || !mchmsIsFinite(float64(uv.Y)) {
						t.Fatalf("%s part %s: non-finite uv at %d: %v", opts.style, part.Material.Name, i, uv)
					}
				}
				if len(m.Indices)%3 != 0 {
					t.Fatalf("%s part %s: index count %d not multiple of 3", opts.style, part.Material.Name, len(m.Indices))
				}
				nVerts := uint32(len(m.Positions))
				for i, idx := range m.Indices {
					if idx >= nVerts {
						t.Fatalf("%s part %s: index[%d]=%d out of range %d", opts.style, part.Material.Name, i, idx, nVerts)
					}
				}
			}
		}
	}
}

func TestMeshChimneyStackVariationsAndDeterminism(t *testing.T) {
	dir := t.TempDir()

	// Determinism: identical flags and seed produce byte-identical GLBs.
	outA := filepath.Join(dir, "det_a.glb")
	outB := filepath.Join(dir, "det_b.glb")
	argsBase := []string{"gen", "mesh", "chimneystack", "-style", "victorian", "-pots", "4", "-lit=true", "-seed", "99"}
	for _, out := range []string{outA, outB} {
		var stdout, stderr bytes.Buffer
		args := append(append([]string{}, argsBase...), "-o", out)
		if code := Run(args, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("determinism run exit %d: %s", code, stderr.String())
		}
	}
	bytesA, err := os.ReadFile(outA)
	if err != nil {
		t.Fatalf("read %s: %v", outA, err)
	}
	bytesB, err := os.ReadFile(outB)
	if err != nil {
		t.Fatalf("read %s: %v", outB, err)
	}
	if !bytes.Equal(bytesA, bytesB) {
		t.Fatalf("expected byte-identical GLBs for identical seed and flags")
	}

	// Dimension overrides scale bounding box accurately.
	_, repDim, err := mchmsBuild(mchmsOptions{
		style:  "stone",
		width:  2.5,
		depth:  1.6,
		height: 6.4,
		pots:   3,
		lit:    true,
		seed:   5,
	})
	if err != nil {
		t.Fatalf("build dims: %v", err)
	}
	if math.Abs(repDim.Width-2.5) > 1e-3 || math.Abs(repDim.Depth-1.6) > 1e-3 || math.Abs(repDim.Height-6.4) > 1e-3 {
		t.Fatalf("expected 2.5x1.6x6.4, got %.4fx%.4fx%.4f", repDim.Width, repDim.Depth, repDim.Height)
	}

	// Pot count scales geometry and width on victorian style.
	_, repOne, err := mchmsBuild(mchmsOptions{style: "victorian", pots: 1, lit: true, seed: 2})
	if err != nil {
		t.Fatalf("build 1 pot: %v", err)
	}
	_, repTwo, err := mchmsBuild(mchmsOptions{style: "victorian", pots: 2, lit: true, seed: 2})
	if err != nil {
		t.Fatalf("build 2 pots: %v", err)
	}
	_, repFour, err := mchmsBuild(mchmsOptions{style: "victorian", pots: 4, lit: true, seed: 2})
	if err != nil {
		t.Fatalf("build 4 pots: %v", err)
	}
	if !(repOne.Vertices < repTwo.Vertices && repTwo.Vertices < repFour.Vertices) {
		t.Fatalf("expected vertices to grow with pots: 1=%d, 2=%d, 4=%d", repOne.Vertices, repTwo.Vertices, repFour.Vertices)
	}
	if !(repOne.Width < repTwo.Width && repTwo.Width < repFour.Width) {
		t.Fatalf("expected width to grow with pots: 1=%.3f, 2=%.3f, 4=%.3f", repOne.Width, repTwo.Width, repFour.Width)
	}

	// Lit flag toggles red aviation beacons on factory and hearth embers on stone.
	for _, tc := range []struct {
		style string
		mat   string
	}{
		{style: "factory", mat: "chimneystack_beacon"},
		{style: "stone", mat: "chimneystack_ember"},
	} {
		builtLit, _, err := mchmsBuild(mchmsOptions{style: tc.style, pots: 3, lit: true, seed: 4})
		if err != nil {
			t.Fatalf("build %s lit: %v", tc.style, err)
		}
		builtDark, _, err := mchmsBuild(mchmsOptions{style: tc.style, pots: 3, lit: false, seed: 4})
		if err != nil {
			t.Fatalf("build %s dark: %v", tc.style, err)
		}
		litSum := mchmsEmissiveSum(builtLit.Drawables[0].Parts, tc.mat)
		darkSum := mchmsEmissiveSum(builtDark.Drawables[0].Parts, tc.mat)
		if litSum <= 0 || darkSum != 0 {
			t.Fatalf("%s %s: expected lit emissive > 0 (%v) and dark == 0 (%v)", tc.style, tc.mat, litSum, darkSum)
		}
	}

	// Plain-text CLI output.
	outPlain := filepath.Join(dir, "plain.glb")
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "chimneystack",
		"-style", "factory",
		"-lit=false",
		"-o", outPlain,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("plain run exit %d: %s", code, stderr.String())
	}
	outStr := stdout.String()
	if !strings.Contains(outStr, outPlain) || !strings.Contains(outStr, "style=factory") || !strings.Contains(outStr, "lit=false") {
		t.Fatalf("unexpected plain stdout: %q", outStr)
	}
}

func mchmsEmissiveSum(parts []scenemodel.Part, matName string) float32 {
	for _, p := range parts {
		if p.Material.Name == matName {
			return p.Material.Emissive.X + p.Material.Emissive.Y + p.Material.Emissive.Z
		}
	}
	return -1
}

func TestMeshChimneyStackCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "chimneystack"},
		{"gen", "mesh", "chimneystack", "extra.glb", "-o", outPath},
		{"gen", "mesh", "chimneystack", "-style", "gothic", "-o", outPath},
		{"gen", "mesh", "chimneystack", "-width", "-1", "-o", outPath},
		{"gen", "mesh", "chimneystack", "-depth", "-0.5", "-o", outPath},
		{"gen", "mesh", "chimneystack", "-height", "-2", "-o", outPath},
		{"gen", "mesh", "chimneystack", "-pots", "0", "-o", outPath},
		{"gen", "mesh", "chimneystack", "-pots", "5", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
