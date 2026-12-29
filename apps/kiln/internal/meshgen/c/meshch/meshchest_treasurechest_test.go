package meshch

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenetopology"
)

func TestMeshTreasureChestAllStylesAndValidity(t *testing.T) {
	dir := t.TempDir()

	styles := []struct {
		name        string
		minSubms    int
		requiredMat string
	}{
		{"pirate", 9, "weathered_dark_oak"},
		{"royal", 9, "crimson_velvet_lining"},
		{"boss", 10, "arcane_mana_crystal"},
	}

	for _, tc := range styles {
		t.Run(tc.name, func(t *testing.T) {
			outPath := filepath.Join(dir, tc.name+".glb")
			var stdout, stderr bytes.Buffer
			code := clikit.Run([]*clikit.Command{mtrchCommand}, []string{
				"gen", "mesh", "chest",
				"-style", tc.name,
				"-open", "0.7",
				"-lit",
				"-seed", "42",
				"-json",
				"-o", outPath,
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("gen mesh chest %s exit %d, stderr=%s stdout=%s", tc.name, code, stderr.String(), stdout.String())
			}

			var doc mtrchResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json for %s: %v\n%s", tc.name, err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != outPath ||
				doc.Style != tc.name || !doc.Lit || doc.Seed != 42 || math.Abs(doc.Open-0.7) > 1e-6 {
				t.Fatalf("unexpected doc for %s: %+v", tc.name, doc)
			}
			if doc.Vertices == 0 || doc.Triangles == 0 || doc.Submeshes < tc.minSubms || len(doc.Materials) != doc.Submeshes {
				t.Fatalf("unexpected mesh stats for %s: verts=%d tris=%d submeshes=%d mats=%v",
					tc.name, doc.Vertices, doc.Triangles, doc.Submeshes, doc.Materials)
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-5 {
				t.Fatalf("%s not grounded at y=0: boundsMin=%v", tc.name, doc.BoundsMin)
			}
			defW, defD, defH := mtrchDefaultDims(tc.name)
			if math.Abs(doc.Width-defW) > 1e-3 || math.Abs(doc.Depth-defD) > 1e-3 || math.Abs(doc.Height-defH) > 1e-3 {
				t.Fatalf("%s default dims mismatch: got %.3fx%.3fx%.3f want %.3fx%.3fx%.3f",
					tc.name, doc.Width, doc.Depth, doc.Height, defW, defD, defH)
			}

			foundReq := false
			for _, m := range doc.Materials {
				if m == tc.requiredMat {
					foundReq = true
					break
				}
			}
			if !foundReq {
				t.Fatalf("%s missing expected material %q in %v", tc.name, tc.requiredMat, doc.Materials)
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

			built, _, err := mtrchBuild(mtrchOptions{
				Style: tc.name,
				Open:  0.7,
				Lit:   true,
				Seed:  42,
			})
			if err != nil {
				t.Fatalf("mtrchBuild %s: %v", tc.name, err)
			}
			mtrchAssertValidBuilt(t, tc.name, built)
		})
	}
}

func TestMeshTreasureChestOpenLitAndCustomDims(t *testing.T) {
	// Closed vs open lid: open adds treasure hoard and raises BoundsMax[1].
	_, closedRep, err := mtrchBuild(mtrchOptions{Style: "pirate", Open: 0.0, Lit: true, Seed: 7})
	if err != nil {
		t.Fatalf("closed build: %v", err)
	}
	_, openRep, err := mtrchBuild(mtrchOptions{Style: "pirate", Open: 1.0, Lit: true, Seed: 7})
	if err != nil {
		t.Fatalf("open build: %v", err)
	}
	if closedRep.Triangles >= openRep.Triangles {
		t.Fatalf("expected closed tris (%d) < open tris (%d)", closedRep.Triangles, openRep.Triangles)
	}
	if openRep.BoundsMax[1] <= closedRep.BoundsMax[1] {
		t.Fatalf("expected open lid BoundsMax[1] (%.3f) > closed (%.3f)", openRep.BoundsMax[1], closedRep.BoundsMax[1])
	}
	if math.Abs(closedRep.BoundsMin[1]) > 1e-5 || math.Abs(openRep.BoundsMin[1]) > 1e-5 {
		t.Fatalf("expected both closed and open grounded at y=0: closed=%v open=%v", closedRep.BoundsMin, openRep.BoundsMin)
	}

	// Lit vs unlit emissive check on boss chest.
	litBuilt, _, err := mtrchBuild(mtrchOptions{Style: "boss", Open: 0.8, Lit: true, Seed: 5})
	if err != nil {
		t.Fatalf("lit boss build: %v", err)
	}
	unlitBuilt, _, err := mtrchBuild(mtrchOptions{Style: "boss", Open: 0.8, Lit: false, Seed: 5})
	if err != nil {
		t.Fatalf("unlit boss build: %v", err)
	}
	litHasEmissive := false
	for _, p := range litBuilt.Drawables[0].Parts {
		if p.Material.Emissive.X > 0 || p.Material.Emissive.Y > 0 || p.Material.Emissive.Z > 0 {
			litHasEmissive = true
			break
		}
	}
	if !litHasEmissive {
		t.Fatalf("expected lit boss chest to have non-zero emissive material")
	}
	for _, p := range unlitBuilt.Drawables[0].Parts {
		if p.Material.Emissive.X != 0 || p.Material.Emissive.Y != 0 || p.Material.Emissive.Z != 0 {
			t.Fatalf("expected unlit boss chest material %q to have zero emissive, got %v", p.Material.Name, p.Material.Emissive)
		}
	}

	// Custom dimensions.
	customBuilt, customRep, err := mtrchBuild(mtrchOptions{
		Style:  "royal",
		Width:  1.8,
		Depth:  1.1,
		Height: 1.25,
		Open:   0.65,
		Lit:    true,
		Seed:   11,
	})
	if err != nil {
		t.Fatalf("custom dim build: %v", err)
	}
	if math.Abs(customRep.Width-1.8) > 1e-6 || math.Abs(customRep.Depth-1.1) > 1e-6 || math.Abs(customRep.Height-1.25) > 1e-6 {
		t.Fatalf("custom dims mismatch: %+v", customRep)
	}
	if math.Abs(customRep.BoundsMin[1]) > 1e-5 {
		t.Fatalf("custom royal chest not grounded: %v", customRep.BoundsMin)
	}
	mtrchAssertValidBuilt(t, "royal-custom", customBuilt)
}

func TestMeshTreasureChestDeterminismAndCLI(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")

	opts := mtrchOptions{Style: "boss", Open: 0.75, Lit: true, Seed: 123}
	if _, err := mtrchWriteGLB(outA, opts); err != nil {
		t.Fatalf("write A: %v", err)
	}
	if _, err := mtrchWriteGLB(outB, opts); err != nil {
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
	if code := clikit.Run([]*clikit.Command{mtrchCommand}, []string{"gen", "mesh", "chest", "-style", "royal", "-o", plainOut}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("plain mode exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), plainOut) || !strings.Contains(stdout.String(), "style=royal") {
		t.Fatalf("unexpected plain stdout: %s", stdout.String())
	}

	// Usage validation errors.
	badOut := filepath.Join(dir, "bad.glb")
	badCases := [][]string{
		{"gen", "mesh", "chest"},
		{"gen", "mesh", "chest", "-o", badOut, "extra"},
		{"gen", "mesh", "chest", "-style", "unknown", "-o", badOut},
		{"gen", "mesh", "chest", "-width", "-1", "-o", badOut},
		{"gen", "mesh", "chest", "-width", "0.1", "-o", badOut},
		{"gen", "mesh", "chest", "-width", "25", "-o", badOut},
		{"gen", "mesh", "chest", "-depth", "0.1", "-o", badOut},
		{"gen", "mesh", "chest", "-height", "12", "-o", badOut},
		{"gen", "mesh", "chest", "-open", "-0.1", "-o", badOut},
		{"gen", "mesh", "chest", "-open", "1.2", "-o", badOut},
	}
	for _, args := range badCases {
		stdout.Reset()
		stderr.Reset()
		if code := clikit.Run([]*clikit.Command{mtrchCommand}, args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}

func mtrchAssertValidBuilt(t *testing.T, label string, built *scenemodel.Built) {
	t.Helper()
	for _, d := range built.Drawables {
		for _, part := range d.Parts {
			nVerts := uint32(len(part.Mesh.Positions))
			if len(part.Mesh.Normals) != int(nVerts) || len(part.Mesh.UVs) != int(nVerts) {
				t.Fatalf("%s part %s attribute count mismatch", label, part.Material.Name)
			}
			if len(part.Mesh.Indices)%3 != 0 {
				t.Fatalf("%s part %s indices not multiple of 3", label, part.Material.Name)
			}
			for _, idx := range part.Mesh.Indices {
				if idx >= nVerts {
					t.Fatalf("%s part %s index %d out of bounds (%d)", label, part.Material.Name, idx, nVerts)
				}
			}
			for _, v := range part.Mesh.Positions {
				if math.IsNaN(float64(v.X)) || math.IsNaN(float64(v.Y)) || math.IsNaN(float64(v.Z)) ||
					math.IsInf(float64(v.X), 0) || math.IsInf(float64(v.Y), 0) || math.IsInf(float64(v.Z), 0) {
					t.Fatalf("%s part %s has non-finite vertex %v", label, part.Material.Name, v)
				}
			}
			for _, uv := range part.Mesh.UVs {
				if math.IsNaN(float64(uv.X)) || math.IsNaN(float64(uv.Y)) ||
					math.IsInf(float64(uv.X), 0) || math.IsInf(float64(uv.Y), 0) {
					t.Fatalf("%s part %s has non-finite UV %v", label, part.Material.Name, uv)
				}
			}
			for _, n := range part.Mesh.Normals {
				nLen := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
				if math.Abs(nLen-1.0) > 1e-3 {
					t.Fatalf("%s part %s non-unit normal %v (len=%v)", label, part.Material.Name, n, nLen)
				}
			}
		}
	}
}

// TestMeshTreasureChestWholeWatertight checks what kiln check -require-whole-watertight does: with every mesh of a chest and its hoard welded together, each edge has two triangles that run along it in opposite directions.
func TestMeshTreasureChestWholeWatertight(t *testing.T) {
	for _, style := range []string{"pirate", "royal", "boss"} {
		for _, open := range []float64{0, 0.7} {
			t.Run(fmt.Sprintf("%s open=%g", style, open), func(t *testing.T) {
				built, _, err := mtrchBuild(mtrchOptions{Style: style, Open: open, Lit: true, Seed: 1})
				if err != nil {
					t.Fatal(err)
				}
				top := scenetopology.AnalyzeModel(built)
				if !top.Watertight || !top.Manifold || top.DegenerateTriangles > 0 {
					t.Errorf("boundary=%d non-manifold=%d inconsistent=%d degenerate=%d of %d triangles", top.BoundaryEdges, top.NonManifoldEdges, top.InconsistentEdges, top.DegenerateTriangles, top.Triangles)
				}
			})
		}
	}
}
