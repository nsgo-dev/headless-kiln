package meshsa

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

func TestMeshSarcophagusAllStylesAndValidity(t *testing.T) {
	dir := t.TempDir()

	styles := []struct {
		name     string
		minSubms int
	}{
		{"egyptian", 6},
		{"gothic", 6},
		{"nordic", 6},
	}

	for _, tc := range styles {
		t.Run(tc.name, func(t *testing.T) {
			outPath := filepath.Join(dir, tc.name+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "mesh", "sarcophagus",
				"-style", tc.name,
				"-seed", "42",
				"-json",
				"-o", outPath,
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("gen mesh sarcophagus %s exit %d, stderr=%s stdout=%s", tc.name, code, stderr.String(), stdout.String())
			}

			var doc msrcpResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json for %s: %v\n%s", tc.name, err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != outPath ||
				doc.Style != tc.name || doc.Open != 0 || doc.Seed != 42 {
				t.Fatalf("unexpected doc for %s: %+v", tc.name, doc)
			}
			if doc.Vertices == 0 || doc.Triangles == 0 || doc.Submeshes < tc.minSubms || len(doc.Materials) != doc.Submeshes {
				t.Fatalf("unexpected mesh stats for %s: verts=%d tris=%d submeshes=%d mats=%v",
					tc.name, doc.Vertices, doc.Triangles, doc.Submeshes, doc.Materials)
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-5 {
				t.Fatalf("%s not grounded at y=0: boundsMin=%v", tc.name, doc.BoundsMin)
			}
			defW, defD, defH := msrcpDefaultDims(tc.name)
			if math.Abs(doc.Width-defW) > 1e-3 || math.Abs(doc.Depth-defD) > 1e-3 || math.Abs(doc.Height-defH) > 1e-3 {
				t.Fatalf("%s default dims mismatch: got %.3fx%.3fx%.3f want %.3fx%.3fx%.3f",
					tc.name, doc.Width, doc.Depth, doc.Height, defW, defD, defH)
			}

			raw, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read %s glb: %v", tc.name, err)
			}
			g, err := gltf.Load(raw, nil)
			if err != nil {
				t.Fatalf("gltf.Load %s failed: %v", tc.name, err)
			}
			if len(g.Materials) != doc.Submeshes {
				t.Fatalf("%s glTF material count %d != report submeshes %d", tc.name, len(g.Materials), doc.Submeshes)
			}

			built, _, err := msrcpBuild(msrcpOptions{
				Style: tc.name,
				Open:  0.0,
				Seed:  42,
			})
			if err != nil {
				t.Fatalf("msrcpBuild %s: %v", tc.name, err)
			}
			for _, d := range built.Drawables {
				for _, part := range d.Parts {
					nVerts := uint32(len(part.Mesh.Positions))
					if len(part.Mesh.Normals) != int(nVerts) || len(part.Mesh.UVs) != int(nVerts) {
						t.Fatalf("%s part %s attribute count mismatch", tc.name, part.Material.Name)
					}
					if len(part.Mesh.Indices)%3 != 0 {
						t.Fatalf("%s part %s indices not multiple of 3", tc.name, part.Material.Name)
					}
					for _, idx := range part.Mesh.Indices {
						if idx >= nVerts {
							t.Fatalf("%s part %s index %d out of bounds (%d)", tc.name, part.Material.Name, idx, nVerts)
						}
					}
					for _, v := range part.Mesh.Positions {
						if math.IsNaN(float64(v.X)) || math.IsNaN(float64(v.Y)) || math.IsNaN(float64(v.Z)) ||
							math.IsInf(float64(v.X), 0) || math.IsInf(float64(v.Y), 0) || math.IsInf(float64(v.Z), 0) {
							t.Fatalf("%s part %s has non-finite vertex %v", tc.name, part.Material.Name, v)
						}
					}
					for _, uv := range part.Mesh.UVs {
						if math.IsNaN(float64(uv.X)) || math.IsNaN(float64(uv.Y)) ||
							math.IsInf(float64(uv.X), 0) || math.IsInf(float64(uv.Y), 0) {
							t.Fatalf("%s part %s has non-finite UV %v", tc.name, part.Material.Name, uv)
						}
					}
					for _, n := range part.Mesh.Normals {
						nLen := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
						if math.Abs(nLen-1.0) > 1e-3 {
							t.Fatalf("%s part %s non-unit normal %v (len=%v)", tc.name, part.Material.Name, n, nLen)
						}
					}
				}
			}
		})
	}
}

func TestMeshSarcophagusOpenVariationAndCustomDims(t *testing.T) {
	closedBuilt, closedRep, err := msrcpBuild(msrcpOptions{Style: "gothic", Open: 0.0, Seed: 7})
	if err != nil {
		t.Fatalf("closed build: %v", err)
	}
	ajarBuilt, ajarRep, err := msrcpBuild(msrcpOptions{Style: "gothic", Open: 0.75, Seed: 7})
	if err != nil {
		t.Fatalf("ajar build: %v", err)
	}
	if math.Abs(ajarRep.BoundsMin[1]) > 1e-5 {
		t.Fatalf("ajar gothic not grounded at y=0: %v", ajarRep.BoundsMin)
	}
	if closedRep.Vertices != ajarRep.Vertices || closedRep.Triangles != ajarRep.Triangles {
		t.Fatalf("expected same topology for closed/ajar: closed=%d/%d ajar=%d/%d",
			closedRep.Vertices, closedRep.Triangles, ajarRep.Vertices, ajarRep.Triangles)
	}

	maxDelta := 0.0
	for pi := range closedBuilt.Drawables[0].Parts {
		pClosed := closedBuilt.Drawables[0].Parts[pi].Mesh.Positions
		pAjar := ajarBuilt.Drawables[0].Parts[pi].Mesh.Positions
		for vi := range pClosed {
			dx := float64(pAjar[vi].X - pClosed[vi].X)
			dy := float64(pAjar[vi].Y - pClosed[vi].Y)
			dz := float64(pAjar[vi].Z - pClosed[vi].Z)
			d := math.Sqrt(dx*dx + dy*dy + dz*dz)
			if d > maxDelta {
				maxDelta = d
			}
		}
	}
	if maxDelta < 0.15 {
		t.Fatalf("expected -open 0.75 to shift lid significantly, max vertex delta=%.4f", maxDelta)
	}

	built, customRep, err := msrcpBuild(msrcpOptions{
		Style:  "nordic",
		Width:  2.1,
		Depth:  3.2,
		Height: 1.75,
		Open:   0.5,
		Seed:   3,
	})
	if err != nil {
		t.Fatalf("custom dim build: %v", err)
	}
	if math.Abs(customRep.BoundsMin[1]) > 1e-5 {
		t.Fatalf("custom nordic not grounded: %v", customRep.BoundsMin)
	}
	if math.Abs(customRep.Width-2.1) > 1e-3 || math.Abs(customRep.Depth-3.2) > 1e-3 || math.Abs(customRep.Height-1.75) > 1e-3 {
		t.Fatalf("custom dims mismatch: got %.3fx%.3fx%.3f", customRep.Width, customRep.Depth, customRep.Height)
	}
	for _, d := range built.Drawables {
		for _, part := range d.Parts {
			for _, n := range part.Mesh.Normals {
				nLen := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
				if math.Abs(nLen-1.0) > 1e-3 {
					t.Fatalf("non-uniform scale produced non-unit normal %v (len=%v)", n, nLen)
				}
			}
		}
	}
}

func TestMeshSarcophagusDeterminismAndCLI(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")

	opts := msrcpOptions{Style: "egyptian", Open: 0.4, Seed: 99}
	if _, err := msrcpWriteGLB(outA, opts); err != nil {
		t.Fatalf("write A: %v", err)
	}
	if _, err := msrcpWriteGLB(outB, opts); err != nil {
		t.Fatalf("write B: %v", err)
	}
	rawA, err := os.ReadFile(outA)
	if err != nil {
		t.Fatalf("read A: %v", err)
	}
	rawB, err := os.ReadFile(outB)
	if err != nil {
		t.Fatalf("read B: %v", err)
	}
	if !bytes.Equal(rawA, rawB) {
		t.Fatalf("non-deterministic GLB output for identical seed")
	}

	// Plain-text stdout mode.
	plainOut := filepath.Join(dir, "plain.glb")
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"gen", "mesh", "sarcophagus", "-style", "nordic", "-open", "0.35", "-o", plainOut}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("plain mode exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), plainOut) || !strings.Contains(stdout.String(), "style=nordic") || !strings.Contains(stdout.String(), "open=0.35") {
		t.Fatalf("unexpected plain stdout: %s", stdout.String())
	}

	// Usage validation errors.
	badCases := [][]string{
		{"gen", "mesh", "sarcophagus"},
		{"gen", "mesh", "sarcophagus", "-o", filepath.Join(dir, "bad.glb"), "extra"},
		{"gen", "mesh", "sarcophagus", "-o", filepath.Join(dir, "bad.glb"), "-style", "mayan"},
		{"gen", "mesh", "sarcophagus", "-o", filepath.Join(dir, "bad.glb"), "-width", "0.1"},
		{"gen", "mesh", "sarcophagus", "-o", filepath.Join(dir, "bad.glb"), "-depth", "9.0"},
		{"gen", "mesh", "sarcophagus", "-o", filepath.Join(dir, "bad.glb"), "-height", "-1"},
		{"gen", "mesh", "sarcophagus", "-o", filepath.Join(dir, "bad.glb"), "-open", "-0.1"},
		{"gen", "mesh", "sarcophagus", "-o", filepath.Join(dir, "bad.glb"), "-open", "1.5"},
	}
	for _, args := range badCases {
		var out, errBuf bytes.Buffer
		if code := Run(args, nil, &out, &errBuf); code == ExitOK {
			t.Fatalf("expected non-zero exit for %v, got OK (stdout=%s)", args, out.String())
		}
	}
}
