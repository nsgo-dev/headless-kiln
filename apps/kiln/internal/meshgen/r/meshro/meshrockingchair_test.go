package meshro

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

func TestMeshRockingChairAllStylesAndMeshValidity(t *testing.T) {
	cases := []struct {
		style         string
		wantSubmeshes int
	}{
		{"porch", 5},
		{"victorian", 7},
		{"wicker", 7},
	}

	for _, tc := range cases {
		t.Run(tc.style, func(t *testing.T) {
			opts := mrckcOptions{
				Style:   tc.style,
				Blanket: true,
				Seed:    42,
			}
			built, rep, err := mrckcBuild(opts)
			if err != nil {
				t.Fatalf("mrckcBuild(%s): %v", tc.style, err)
			}
			if rep.Style != tc.style {
				t.Fatalf("style mismatch: got %q want %q", rep.Style, tc.style)
			}
			if rep.Submeshes != tc.wantSubmeshes {
				t.Fatalf("%s: expected %d submeshes, got %d (%v)", tc.style, tc.wantSubmeshes, rep.Submeshes, rep.Materials)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 {
				t.Fatalf("%s: expected positive geometry, got verts=%d tris=%d", tc.style, rep.Vertices, rep.Triangles)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-5 {
				t.Fatalf("%s: expected grounded minY=0, got %v", tc.style, rep.BoundsMin[1])
			}

			defW, defD, defH := mrckcDefaultDims(tc.style)
			gotW := rep.BoundsMax[0] - rep.BoundsMin[0]
			gotH := rep.BoundsMax[1] - rep.BoundsMin[1]
			gotD := rep.BoundsMax[2] - rep.BoundsMin[2]
			if math.Abs(gotW-defW) > 1e-3 || math.Abs(gotH-defH) > 1e-3 || math.Abs(gotD-defD) > 1e-3 {
				t.Fatalf("%s: bounds dims=(%.4f, %.4f, %.4f) want (%.4f, %.4f, %.4f)",
					tc.style, gotW, gotD, gotH, defW, defD, defH)
			}

			mrckcAssertBuiltMeshValid(t, tc.style, built)
		})
	}
}

func mrckcAssertBuiltMeshValid(t *testing.T, label string, built *scenemodel.Built) {
	t.Helper()
	for _, d := range built.Drawables {
		for _, part := range d.Parts {
			m := part.Mesh
			if len(m.Positions) == 0 || len(m.Indices) == 0 {
				t.Fatalf("%s part %s: empty mesh", label, part.Material.Name)
			}
			if len(m.Normals) != len(m.Positions) || len(m.UVs) != len(m.Positions) {
				t.Fatalf("%s part %s: attribute length mismatch", label, part.Material.Name)
			}
			if len(m.Indices)%3 != 0 {
				t.Fatalf("%s part %s: indices not multiple of 3", label, part.Material.Name)
			}
			for i, p := range m.Positions {
				if math.IsNaN(float64(p.X)) || math.IsNaN(float64(p.Y)) || math.IsNaN(float64(p.Z)) ||
					math.IsInf(float64(p.X), 0) || math.IsInf(float64(p.Y), 0) || math.IsInf(float64(p.Z), 0) {
					t.Fatalf("%s part %s: non-finite position at %d", label, part.Material.Name, i)
				}
			}
			for i, n := range m.Normals {
				l := mrckcLen(n)
				if math.IsNaN(l) || math.Abs(l-1.0) > 1e-3 {
					t.Fatalf("%s part %s: non-unit normal at %d (len=%v)", label, part.Material.Name, i, l)
				}
			}
			for i, uv := range m.UVs {
				if math.IsNaN(float64(uv.X)) || math.IsNaN(float64(uv.Y)) ||
					math.IsInf(float64(uv.X), 0) || math.IsInf(float64(uv.Y), 0) {
					t.Fatalf("%s part %s: non-finite UV at %d", label, part.Material.Name, i)
				}
			}
			nVerts := uint32(len(m.Positions))
			for i, idx := range m.Indices {
				if idx >= nVerts {
					t.Fatalf("%s part %s: out-of-range index %d at %d (verts=%d)", label, part.Material.Name, idx, i, nVerts)
				}
			}
		}
	}
}

func TestMeshRockingChairTiltBlanketAndDimensions(t *testing.T) {
	// Verify blanket=false omits throw blanket submeshes across all styles.
	blanketCases := []struct {
		style         string
		wantSubmeshes int
	}{
		{"porch", 3},
		{"victorian", 5},
		{"wicker", 5},
	}
	for _, tc := range blanketCases {
		_, withRep, err := mrckcBuild(mrckcOptions{Style: tc.style, Blanket: true, Seed: 7})
		if err != nil {
			t.Fatalf("mrckcBuild(%s, blanket=true): %v", tc.style, err)
		}
		_, withoutRep, err := mrckcBuild(mrckcOptions{Style: tc.style, Blanket: false, Seed: 7})
		if err != nil {
			t.Fatalf("mrckcBuild(%s, blanket=false): %v", tc.style, err)
		}
		if withoutRep.Submeshes != tc.wantSubmeshes {
			t.Fatalf("%s without blanket: expected %d submeshes, got %d (%v)", tc.style, tc.wantSubmeshes, withoutRep.Submeshes, withoutRep.Materials)
		}
		if withoutRep.Triangles >= withRep.Triangles {
			t.Fatalf("%s without blanket: expected fewer triangles (%d) than with blanket (%d)", tc.style, withoutRep.Triangles, withRep.Triangles)
		}
		if math.Abs(withoutRep.BoundsMin[1]) > 1e-5 {
			t.Fatalf("%s without blanket: not grounded, minY=%v", tc.style, withoutRep.BoundsMin[1])
		}
	}

	// Verify positive and negative rocking pitch angles stay grounded and preserve unit normals.
	_, neutralRep, err := mrckcBuild(mrckcOptions{Style: "porch", Tilt: 0, Blanket: true, Seed: 5})
	if err != nil {
		t.Fatalf("mrckcBuild neutral: %v", err)
	}
	for _, tilt := range []float64{-12, -6.5, 8.0, 12} {
		built, tiltedRep, err := mrckcBuild(mrckcOptions{Style: "porch", Tilt: tilt, Blanket: true, Seed: 5})
		if err != nil {
			t.Fatalf("mrckcBuild tilt=%v: %v", tilt, err)
		}
		if math.Abs(tiltedRep.BoundsMin[1]) > 1e-5 {
			t.Fatalf("tilt=%v: expected grounded minY=0, got %v", tilt, tiltedRep.BoundsMin[1])
		}
		if math.Abs(tiltedRep.BoundsMax[1]-neutralRep.BoundsMax[1]) < 1e-4 &&
			math.Abs((tiltedRep.BoundsMax[2]-tiltedRep.BoundsMin[2])-(neutralRep.BoundsMax[2]-neutralRep.BoundsMin[2])) < 1e-4 {
			t.Fatalf("tilt=%v: expected pitched bounds to differ from neutral", tilt)
		}
		for _, d := range built.Drawables {
			for _, part := range d.Parts {
				for i, n := range part.Mesh.Normals {
					l := mrckcLen(n)
					if math.IsNaN(l) || math.Abs(l-1.0) > 1e-3 {
						t.Fatalf("tilt=%v part %s: non-unit normal at %d (len=%v)", tilt, part.Material.Name, i, l)
					}
				}
			}
		}
	}

	// Verify non-uniform custom dimensions preserve exact bounds, grounding, and unit normals.
	built, scaledRep, err := mrckcBuild(mrckcOptions{
		Style:   "victorian",
		Width:   0.88,
		Depth:   1.12,
		Height:  1.30,
		Blanket: true,
		Seed:    3,
	})
	if err != nil {
		t.Fatalf("mrckcBuild scaled: %v", err)
	}
	if math.Abs(scaledRep.BoundsMin[1]) > 1e-5 {
		t.Fatalf("scaled chair not grounded: minY=%v", scaledRep.BoundsMin[1])
	}
	gotW := scaledRep.BoundsMax[0] - scaledRep.BoundsMin[0]
	gotH := scaledRep.BoundsMax[1] - scaledRep.BoundsMin[1]
	gotD := scaledRep.BoundsMax[2] - scaledRep.BoundsMin[2]
	if math.Abs(gotW-0.88) > 1e-3 || math.Abs(gotD-1.12) > 1e-3 || math.Abs(gotH-1.30) > 1e-3 {
		t.Fatalf("scaled dims mismatch: got (%.4f, %.4f, %.4f) want (0.88, 1.12, 1.30)", gotW, gotD, gotH)
	}
	for _, d := range built.Drawables {
		for _, part := range d.Parts {
			m := part.Mesh
			if len(m.Positions) == 0 || len(m.Indices) == 0 {
				t.Fatalf("scaled part %s: empty mesh", part.Material.Name)
			}
			if len(m.Normals) != len(m.Positions) || len(m.UVs) != len(m.Positions) {
				t.Fatalf("scaled part %s: attribute length mismatch", part.Material.Name)
			}
			if len(m.Indices)%3 != 0 {
				t.Fatalf("scaled part %s: indices not multiple of 3", part.Material.Name)
			}
			for i, p := range m.Positions {
				if math.IsNaN(float64(p.X)) || math.IsNaN(float64(p.Y)) || math.IsNaN(float64(p.Z)) ||
					math.IsInf(float64(p.X), 0) || math.IsInf(float64(p.Y), 0) || math.IsInf(float64(p.Z), 0) {
					t.Fatalf("scaled part %s: non-finite position at %d", part.Material.Name, i)
				}
			}
			for i, n := range m.Normals {
				l := mrckcLen(n)
				if math.IsNaN(l) || math.Abs(l-1.0) > 1e-3 {
					t.Fatalf("scaled part %s: non-unit normal at %d (len=%v)", part.Material.Name, i, l)
				}
			}
			for i, uv := range m.UVs {
				if math.IsNaN(float64(uv.X)) || math.IsNaN(float64(uv.Y)) ||
					math.IsInf(float64(uv.X), 0) || math.IsInf(float64(uv.Y), 0) {
					t.Fatalf("scaled part %s: non-finite UV at %d", part.Material.Name, i)
				}
			}
			nVerts := uint32(len(m.Positions))
			for i, idx := range m.Indices {
				if idx >= nVerts {
					t.Fatalf("scaled part %s: out-of-range index %d at %d (verts=%d)", part.Material.Name, idx, i, nVerts)
				}
			}
		}
	}
}

func TestMeshRockingChairVertexAttributesAllStyles(t *testing.T) {
	for _, style := range []string{"porch", "victorian", "wicker"} {
		built, _, err := mrckcBuild(mrckcOptions{Style: style, Tilt: 5.0, Blanket: true, Seed: 17})
		if err != nil {
			t.Fatalf("mrckcBuild(%s): %v", style, err)
		}
		for _, d := range built.Drawables {
			for _, part := range d.Parts {
				m := part.Mesh
				if len(m.Positions) == 0 || len(m.Indices) == 0 {
					t.Fatalf("%s part %s: empty mesh", style, part.Material.Name)
				}
				if len(m.Normals) != len(m.Positions) || len(m.UVs) != len(m.Positions) {
					t.Fatalf("%s part %s: attribute length mismatch", style, part.Material.Name)
				}
				if len(m.Indices)%3 != 0 {
					t.Fatalf("%s part %s: indices not multiple of 3", style, part.Material.Name)
				}
				for i, p := range m.Positions {
					if math.IsNaN(float64(p.X)) || math.IsNaN(float64(p.Y)) || math.IsNaN(float64(p.Z)) ||
						math.IsInf(float64(p.X), 0) || math.IsInf(float64(p.Y), 0) || math.IsInf(float64(p.Z), 0) {
						t.Fatalf("%s part %s: non-finite position at %d", style, part.Material.Name, i)
					}
				}
				for i, n := range m.Normals {
					l := mrckcLen(n)
					if math.IsNaN(l) || math.Abs(l-1.0) > 1e-3 {
						t.Fatalf("%s part %s: non-unit normal at %d (len=%v)", style, part.Material.Name, i, l)
					}
				}
				for i, uv := range m.UVs {
					if math.IsNaN(float64(uv.X)) || math.IsNaN(float64(uv.Y)) ||
						math.IsInf(float64(uv.X), 0) || math.IsInf(float64(uv.Y), 0) {
						t.Fatalf("%s part %s: non-finite UV at %d", style, part.Material.Name, i)
					}
				}
				nVerts := uint32(len(m.Positions))
				for i, idx := range m.Indices {
					if idx >= nVerts {
						t.Fatalf("%s part %s: out-of-range index %d at %d (verts=%d)", style, part.Material.Name, idx, i, nVerts)
					}
				}
			}
		}
	}
}

func TestMeshRockingChairDeterminism(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")
	outC := filepath.Join(dir, "c.glb")

	opts1 := mrckcOptions{Style: "porch", Tilt: 4.5, Blanket: true, Seed: 99}
	opts2 := mrckcOptions{Style: "porch", Tilt: 4.5, Blanket: true, Seed: 100}

	if _, err := mrckcWriteGLB(outA, opts1); err != nil {
		t.Fatalf("write a: %v", err)
	}
	if _, err := mrckcWriteGLB(outB, opts1); err != nil {
		t.Fatalf("write b: %v", err)
	}
	if _, err := mrckcWriteGLB(outC, opts2); err != nil {
		t.Fatalf("write c: %v", err)
	}

	bytesA, err := os.ReadFile(outA)
	if err != nil {
		t.Fatalf("read a: %v", err)
	}
	bytesB, err := os.ReadFile(outB)
	if err != nil {
		t.Fatalf("read b: %v", err)
	}
	bytesC, err := os.ReadFile(outC)
	if err != nil {
		t.Fatalf("read c: %v", err)
	}

	if !bytes.Equal(bytesA, bytesB) {
		t.Fatalf("expected deterministic identical GLB bytes for same seed")
	}
	if bytes.Equal(bytesA, bytesC) {
		t.Fatalf("expected distinct GLB bytes for different seeds")
	}
}

func TestMeshRockingChairCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outWicker := filepath.Join(dir, "wicker.glb")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "rockingchair",
		"-style", "wicker",
		"-width", "0.80",
		"-depth", "1.02",
		"-height", "1.14",
		"-tilt", "6.5",
		"-blanket=true",
		"-seed", "11",
		"-json",
		"-o", outWicker,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh rockingchair wicker exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mrckcResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outWicker ||
		doc.Style != "wicker" || !doc.Blanket || math.Abs(doc.Tilt-6.5) > 1e-6 ||
		doc.Submeshes != 7 || doc.Vertices <= 0 || doc.Triangles <= 0 {
		t.Fatalf("unexpected json doc: %+v", doc)
	}

	data, err := os.ReadFile(outWicker)
	if err != nil {
		t.Fatalf("read output glb: %v", err)
	}
	g, err := gltf.Load(data, nil)
	if err != nil {
		t.Fatalf("gltf.Load failed: %v", err)
	}
	if len(g.Materials) != 7 {
		t.Fatalf("expected 7 materials in GLB, got %d", len(g.Materials))
	}

	// Plain text run for porch style without blanket.
	outPorch := filepath.Join(dir, "porch.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "rockingchair",
		"-style", "porch",
		"-tilt", "-5",
		"-blanket=false",
		"-o", outPorch,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh rockingchair porch exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outPorch) ||
		!strings.Contains(stdout.String(), "style=porch") ||
		!strings.Contains(stdout.String(), "blanket=false") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshRockingChairCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "rockingchair"},
		{"gen", "mesh", "rockingchair", "-o", outPath, "extra"},
		{"gen", "mesh", "rockingchair", "-o", outPath, "-style", "recliner"},
		{"gen", "mesh", "rockingchair", "-o", outPath, "-width", "-1"},
		{"gen", "mesh", "rockingchair", "-o", outPath, "-width", "0.05"},
		{"gen", "mesh", "rockingchair", "-o", outPath, "-depth", "10.0"},
		{"gen", "mesh", "rockingchair", "-o", outPath, "-height", "0.10"},
		{"gen", "mesh", "rockingchair", "-o", outPath, "-tilt", "15"},
		{"gen", "mesh", "rockingchair", "-o", outPath, "-tilt", "-13"},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("Run(%v): got exit %d, want %d (stderr=%s)", args, code, ExitUsage, stderr.String())
		}
	}
}
