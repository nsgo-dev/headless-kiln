package meshwi

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

func TestMeshWinePressAllStylesAndMeshValidity(t *testing.T) {
	styles := []struct {
		name        string
		minSubmesh  int
		wantContain []string
	}{
		{
			name:        "basket",
			minSubmesh:  6,
			wantContain: []string{"winepress_aged_oak", "winepress_forged_iron", "winepress_purple_grapes", "winepress_woven_fiber", "winepress_red_wine"},
		},
		{
			name:        "beam",
			minSubmesh:  7,
			wantContain: []string{"winepress_aged_oak", "winepress_forged_iron", "winepress_carved_limestone", "winepress_purple_grapes", "winepress_red_wine"},
		},
		{
			name:        "olive",
			minSubmesh:  6,
			wantContain: []string{"winepress_carved_limestone", "winepress_aged_oak", "winepress_woven_fiber", "winepress_terracotta", "winepress_olive_oil"},
		},
	}

	dir := t.TempDir()
	for _, tc := range styles {
		t.Run(tc.name, func(t *testing.T) {
			outPath := filepath.Join(dir, tc.name+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "mesh", "winepress",
				"-style", tc.name,
				"-seed", "42",
				"-json",
				"-o", outPath,
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("gen mesh winepress %s exit %d: stderr=%s stdout=%s", tc.name, code, stderr.String(), stdout.String())
			}

			var doc mwnpResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json for %s: %v\n%s", tc.name, err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != outPath ||
				doc.Style != tc.name || !doc.Props || doc.Seed != 42 {
				t.Fatalf("unexpected doc for %s: %+v", tc.name, doc)
			}
			if doc.Vertices == 0 || doc.Triangles == 0 || doc.Submeshes < tc.minSubmesh || len(doc.Materials) != doc.Submeshes {
				t.Fatalf("unexpected mesh stats for %s: verts=%d tris=%d submeshes=%d mats=%v",
					tc.name, doc.Vertices, doc.Triangles, doc.Submeshes, doc.Materials)
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-4 {
				t.Fatalf("%s not grounded at Y=0: boundsMin=%v", tc.name, doc.BoundsMin)
			}
			if doc.BoundsMax[1] <= 1.0 {
				t.Fatalf("%s height too small: boundsMax=%v", tc.name, doc.BoundsMax)
			}

			matSet := make(map[string]bool, len(doc.Materials))
			for _, m := range doc.Materials {
				matSet[m] = true
			}
			for _, want := range tc.wantContain {
				if !matSet[want] {
					t.Fatalf("%s missing expected material %q in %v", tc.name, want, doc.Materials)
				}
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

			built, _, err := mwnpBuild(mwnpOptions{
				Style: tc.name,
				Press: mwnpDefaultPress,
				Props: true,
				Seed:  42,
			})
			if err != nil {
				t.Fatalf("mwnpBuild %s: %v", tc.name, err)
			}
			mwnpVerifyBuilt(t, tc.name, built)
		})
	}
}

func TestMeshWinePressDimensionsPropsAndPressRatio(t *testing.T) {
	// Non-uniform target dimensions should match bounds and preserve unit normals.
	builtScaled, repScaled, err := mwnpBuild(mwnpOptions{
		Style:  "basket",
		Width:  2.0,
		Depth:  1.6,
		Height: 2.2,
		Press:  0.8,
		Props:  true,
		Seed:   7,
	})
	if err != nil {
		t.Fatalf("mwnpBuild scaled: %v", err)
	}
	if math.Abs(repScaled.Width-2.0) > 1e-3 || math.Abs(repScaled.Depth-1.6) > 1e-3 || math.Abs(repScaled.Height-2.2) > 1e-3 {
		t.Fatalf("scaled dimensions mismatch: got %.4fx%.4fx%.4f", repScaled.Width, repScaled.Depth, repScaled.Height)
	}
	mwnpVerifyBuilt(t, "basket-scaled", builtScaled)

	// Disabling props should reduce triangles and submeshes.
	_, repWithProps, err := mwnpBuild(mwnpOptions{
		Style: "olive",
		Press: 0.5,
		Props: true,
		Seed:  3,
	})
	if err != nil {
		t.Fatalf("mwnpBuild olive with props: %v", err)
	}
	_, repNoProps, err := mwnpBuild(mwnpOptions{
		Style: "olive",
		Press: 0.5,
		Props: false,
		Seed:  3,
	})
	if err != nil {
		t.Fatalf("mwnpBuild olive without props: %v", err)
	}
	if repNoProps.Triangles >= repWithProps.Triangles {
		t.Fatalf("expected -props=false tris (%d) < -props=true tris (%d)", repNoProps.Triangles, repWithProps.Triangles)
	}
	if repNoProps.Submeshes >= repWithProps.Submeshes {
		t.Fatalf("expected -props=false submeshes (%d) < -props=true submeshes (%d)", repNoProps.Submeshes, repWithProps.Submeshes)
	}
}

func TestMeshWinePressDeterminism(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")

	opts := mwnpOptions{
		Style: "beam",
		Press: 0.6,
		Props: true,
		Seed:  1234,
	}
	if _, err := mwnpWriteGLB(outA, opts); err != nil {
		t.Fatalf("write A: %v", err)
	}
	if _, err := mwnpWriteGLB(outB, opts); err != nil {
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
		t.Fatalf("expected deterministic byte-identical GLB output for same seed")
	}
}

func TestMeshWinePressUsageErrors(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "err.glb")

	cases := [][]string{
		{"gen", "mesh", "winepress"},
		{"gen", "mesh", "winepress", "-o", out, "extra"},
		{"gen", "mesh", "winepress", "-o", out, "-style", "unknown"},
		{"gen", "mesh", "winepress", "-o", out, "-width", "-1"},
		{"gen", "mesh", "winepress", "-o", out, "-press", "1.5"},
	}
	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: expected ExitUsage (%d), got %d (stderr=%s)", args, ExitUsage, code, stderr.String())
		}
	}
}

func mwnpVerifyBuilt(t *testing.T, label string, built *scenemodel.Built) {
	t.Helper()
	if len(built.Drawables) == 0 {
		t.Fatalf("%s: expected at least one drawable", label)
	}
	for _, d := range built.Drawables {
		for _, part := range d.Parts {
			nVerts := uint32(len(part.Mesh.Positions))
			if nVerts == 0 {
				t.Fatalf("%s part %s has 0 vertices", label, part.Material.Name)
			}
			if len(part.Mesh.Normals) != int(nVerts) || len(part.Mesh.UVs) != int(nVerts) {
				t.Fatalf("%s part %s attribute count mismatch", label, part.Material.Name)
			}
			if len(part.Mesh.Indices) == 0 || len(part.Mesh.Indices)%3 != 0 {
				t.Fatalf("%s part %s invalid index count %d", label, part.Material.Name, len(part.Mesh.Indices))
			}
			for _, idx := range part.Mesh.Indices {
				if idx >= nVerts {
					t.Fatalf("%s part %s index %d out of bounds (%d)", label, part.Material.Name, idx, nVerts)
				}
			}
			for _, v := range part.Mesh.Positions {
				if math.IsNaN(float64(v.X)) || math.IsNaN(float64(v.Y)) || math.IsNaN(float64(v.Z)) ||
					math.IsInf(float64(v.X), 0) || math.IsInf(float64(v.Y), 0) || math.IsInf(float64(v.Z), 0) {
					t.Fatalf("%s part %s non-finite vertex %v", label, part.Material.Name, v)
				}
			}
			for _, uv := range part.Mesh.UVs {
				if math.IsNaN(float64(uv.X)) || math.IsNaN(float64(uv.Y)) ||
					math.IsInf(float64(uv.X), 0) || math.IsInf(float64(uv.Y), 0) {
					t.Fatalf("%s part %s non-finite UV %v", label, part.Material.Name, uv)
				}
			}
			for _, n := range part.Mesh.Normals {
				nLen := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
				if math.IsNaN(nLen) || math.Abs(nLen-1.0) > 1e-3 {
					t.Fatalf("%s part %s non-unit normal %v (len=%v)", label, part.Material.Name, n, nLen)
				}
			}
		}
	}
}
