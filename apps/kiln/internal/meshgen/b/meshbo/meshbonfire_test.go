package meshbo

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

func TestMeshBonfireAllStylesAndValidity(t *testing.T) {
	dir := t.TempDir()

	styles := []struct {
		name         string
		minSubmeshes int
	}{
		{"souls", 8},
		{"beacon", 7},
		{"camp", 7},
	}

	for _, tc := range styles {
		t.Run(tc.name, func(t *testing.T) {
			outPath := filepath.Join(dir, tc.name+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "mesh", "bonfire",
				"-style", tc.name,
				"-seed", "42",
				"-json",
				"-o", outPath,
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("gen mesh bonfire %s exit %d, stderr=%s stdout=%s", tc.name, code, stderr.String(), stdout.String())
			}

			var doc mbnfResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json for %s: %v\n%s", tc.name, err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != outPath ||
				doc.Style != tc.name || !doc.Lit || doc.Seed != 42 {
				t.Fatalf("unexpected doc for %s: %+v", tc.name, doc)
			}
			if doc.Vertices == 0 || doc.Triangles == 0 || doc.Submeshes < tc.minSubmeshes || len(doc.Materials) != doc.Submeshes {
				t.Fatalf("unexpected mesh stats for %s: verts=%d tris=%d submeshes=%d mats=%v",
					tc.name, doc.Vertices, doc.Triangles, doc.Submeshes, doc.Materials)
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-5 {
				t.Fatalf("%s not grounded at y=0: boundsMin=%v", tc.name, doc.BoundsMin)
			}
			if doc.BoundsMax[1] <= 1.0 {
				t.Fatalf("%s height too small: boundsMax=%v", tc.name, doc.BoundsMax)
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

			built, _, err := mbnfBuild(mbnfOptions{
				Style:  tc.name,
				Width:  mbnfDefaultWidth,
				Depth:  mbnfDefaultDepth,
				Height: mbnfDefaultHeight,
				Lit:    true,
				Seed:   42,
			})
			if err != nil {
				t.Fatalf("mbnfBuild %s: %v", tc.name, err)
			}
			mbnfAssertValidMesh(t, tc.name, built)
		})
	}
}

func TestMeshBonfireLitToggleAndScaling(t *testing.T) {
	for _, style := range []string{"souls", "beacon", "camp"} {
		litBuilt, litRep, err := mbnfBuild(mbnfOptions{
			Style:  style,
			Width:  mbnfDefaultWidth,
			Depth:  mbnfDefaultDepth,
			Height: mbnfDefaultHeight,
			Lit:    true,
			Seed:   7,
		})
		if err != nil {
			t.Fatalf("lit build %s: %v", style, err)
		}
		coldBuilt, coldRep, err := mbnfBuild(mbnfOptions{
			Style:  style,
			Width:  mbnfDefaultWidth,
			Depth:  mbnfDefaultDepth,
			Height: mbnfDefaultHeight,
			Lit:    false,
			Seed:   7,
		})
		if err != nil {
			t.Fatalf("cold build %s: %v", style, err)
		}
		if coldRep.Triangles >= litRep.Triangles {
			t.Fatalf("%s expected cold tris (%d) < lit tris (%d)", style, coldRep.Triangles, litRep.Triangles)
		}
		if coldRep.Submeshes >= litRep.Submeshes {
			t.Fatalf("%s expected cold submeshes (%d) < lit submeshes (%d)", style, coldRep.Submeshes, litRep.Submeshes)
		}
		for _, mat := range coldRep.Materials {
			if strings.HasPrefix(mat, "flame_") {
				t.Fatalf("%s cold bonfire should not include flame material %q", style, mat)
			}
		}
		mbnfAssertValidMesh(t, style+"-lit", litBuilt)
		mbnfAssertValidMesh(t, style+"-cold", coldBuilt)

		// Verify ember_bed emissive is zero when unlit and positive when lit.
		for _, part := range coldBuilt.Drawables[0].Parts {
			if part.Material.Name == "ember_bed" && part.Material.Emissive.X != 0 {
				t.Fatalf("%s cold ember_bed should have zero emissive, got %v", style, part.Material.Emissive)
			}
		}
		for _, part := range litBuilt.Drawables[0].Parts {
			if part.Material.Name == "ember_bed" && part.Material.Emissive.X <= 0 {
				t.Fatalf("%s lit ember_bed should have positive emissive, got %v", style, part.Material.Emissive)
			}
		}
	}

	// Non-uniform scaling should keep grounding at y=0 and valid unit normals.
	scaledBuilt, scaledRep, err := mbnfBuild(mbnfOptions{
		Style:  "souls",
		Width:  3.2,
		Depth:  2.4,
		Height: 3.6,
		Lit:    true,
		Seed:   3,
	})
	if err != nil {
		t.Fatalf("scaled build: %v", err)
	}
	if math.Abs(scaledRep.BoundsMin[1]) > 1e-5 {
		t.Fatalf("scaled bonfire not grounded: %v", scaledRep.BoundsMin)
	}
	if scaledRep.BoundsMax[1] < 2.8 {
		t.Fatalf("scaled bonfire height unexpectedly small: %v", scaledRep.BoundsMax)
	}
	mbnfAssertValidMesh(t, "scaled", scaledBuilt)
}

func TestMeshBonfireDeterminismAndSeeds(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")
	outC := filepath.Join(dir, "c.glb")

	for _, tc := range []struct {
		out  string
		seed string
	}{
		{outA, "101"},
		{outB, "101"},
		{outC, "202"},
	} {
		var stdout, stderr bytes.Buffer
		code := Run([]string{"gen", "mesh", "bonfire", "-style", "souls", "-seed", tc.seed, "-o", tc.out}, nil, &stdout, &stderr)
		if code != ExitOK {
			t.Fatalf("run seed %s failed (%d): %s", tc.seed, code, stderr.String())
		}
		if !strings.Contains(stdout.String(), "style=souls") {
			t.Fatalf("expected human summary in stdout, got %q", stdout.String())
		}
	}

	rawA, err := os.ReadFile(outA)
	if err != nil {
		t.Fatal(err)
	}
	rawB, err := os.ReadFile(outB)
	if err != nil {
		t.Fatal(err)
	}
	rawC, err := os.ReadFile(outC)
	if err != nil {
		t.Fatal(err)
	}

	if !bytes.Equal(rawA, rawB) {
		t.Fatalf("same seed produced non-identical GLBs (%d vs %d bytes)", len(rawA), len(rawB))
	}
	if bytes.Equal(rawA, rawC) {
		t.Fatalf("different seeds produced identical GLBs")
	}
}

func TestMeshBonfireUsageErrors(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "err.glb")

	cases := []struct {
		name string
		args []string
	}{
		{"missing_out", []string{"gen", "mesh", "bonfire"}},
		{"bad_style", []string{"gen", "mesh", "bonfire", "-o", out, "-style", "volcano"}},
		{"bad_width", []string{"gen", "mesh", "bonfire", "-o", out, "-width", "0.1"}},
		{"bad_depth", []string{"gen", "mesh", "bonfire", "-o", out, "-depth", "99"}},
		{"bad_height", []string{"gen", "mesh", "bonfire", "-o", out, "-height", "-1"}},
		{"extra_arg", []string{"gen", "mesh", "bonfire", "-o", out, "extra"}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			code := Run(tc.args, nil, &stdout, &stderr)
			if code != ExitUsage {
				t.Fatalf("%s expected ExitUsage (%d), got %d (stderr=%s)", tc.name, ExitUsage, code, stderr.String())
			}
		})
	}
}

func mbnfAssertValidMesh(t *testing.T, label string, built *scenemodel.Built) {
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
				if math.IsNaN(nLen) || math.Abs(nLen-1.0) > 1e-3 {
					t.Fatalf("%s part %s non-unit normal %v (len=%v)", label, part.Material.Name, n, nLen)
				}
			}
		}
	}
}
