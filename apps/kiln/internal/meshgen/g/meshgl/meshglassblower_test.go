package meshgl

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

func TestMeshGlassblowerAllStylesAndGeometryValidity(t *testing.T) {
	dir := t.TempDir()

	styles := []struct {
		name      string
		minSub    int
		minHeight float64
	}{
		{name: "studio", minSub: 8, minHeight: 2.0},
		{name: "venetian", minSub: 8, minHeight: 2.0},
		{name: "bench", minSub: 7, minHeight: 1.0},
	}

	for _, tc := range styles {
		t.Run(tc.name, func(t *testing.T) {
			outPath := filepath.Join(dir, tc.name+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "mesh", "glassblower",
				"-style", tc.name,
				"-lit=true",
				"-pipes", "3",
				"-seed", "17",
				"-json",
				"-o", outPath,
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("gen mesh glassblower %s exit %d, stderr=%s stdout=%s", tc.name, code, stderr.String(), stdout.String())
			}

			var doc mgblwResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json for %s: %v\n%s", tc.name, err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != outPath ||
				doc.Style != tc.name || !doc.Lit || doc.Pipes != 3 || doc.Seed != 17 {
				t.Fatalf("unexpected json report for %s: %+v", tc.name, doc)
			}
			if doc.Vertices == 0 || doc.Triangles == 0 || doc.Submeshes < tc.minSub || len(doc.Materials) != doc.Submeshes {
				t.Fatalf("unexpected mesh stats for %s: verts=%d tris=%d submeshes=%d mats=%v",
					tc.name, doc.Vertices, doc.Triangles, doc.Submeshes, doc.Materials)
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-5 {
				t.Fatalf("%s not grounded at y=0: boundsMin=%v", tc.name, doc.BoundsMin)
			}
			if doc.BoundsMax[1] < tc.minHeight {
				t.Fatalf("%s height too small: boundsMax=%v (want >= %.2f)", tc.name, doc.BoundsMax, tc.minHeight)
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

			built, _, err := mgblwBuild(mgblwOptions{
				Style: tc.name,
				Lit:   true,
				Pipes: 3,
				Seed:  17,
			})
			if err != nil {
				t.Fatalf("mgblwBuild %s: %v", tc.name, err)
			}
			mgblwAssertValidBuilt(t, tc.name, built)
		})
	}
}

func mgblwAssertValidBuilt(t *testing.T, label string, built *scenemodel.Built) {
	t.Helper()
	if built == nil || len(built.Drawables) == 0 {
		t.Fatalf("%s: built has no drawables", label)
	}
	for _, d := range built.Drawables {
		for _, part := range d.Parts {
			nVerts := uint32(len(part.Mesh.Positions))
			if nVerts == 0 || len(part.Mesh.Indices) == 0 {
				t.Fatalf("%s part %s has empty mesh", label, part.Material.Name)
			}
			if len(part.Mesh.Normals) != int(nVerts) || len(part.Mesh.UVs) != int(nVerts) {
				t.Fatalf("%s part %s attribute count mismatch: pos=%d norm=%d uv=%d",
					label, part.Material.Name, nVerts, len(part.Mesh.Normals), len(part.Mesh.UVs))
			}
			if len(part.Mesh.Indices)%3 != 0 {
				t.Fatalf("%s part %s index count %d not multiple of 3", label, part.Material.Name, len(part.Mesh.Indices))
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
			for _, n := range part.Mesh.Normals {
				nLen := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
				if math.IsNaN(nLen) || math.Abs(nLen-1.0) > 1e-3 {
					t.Fatalf("%s part %s non-unit normal %v (len=%v)", label, part.Material.Name, n, nLen)
				}
			}
			for _, uv := range part.Mesh.UVs {
				if math.IsNaN(float64(uv.X)) || math.IsNaN(float64(uv.Y)) ||
					math.IsInf(float64(uv.X), 0) || math.IsInf(float64(uv.Y), 0) {
					t.Fatalf("%s part %s non-finite UV %v", label, part.Material.Name, uv)
				}
			}
		}
	}
}

func TestMeshGlassblowerGeometryAttributesAndDimensions(t *testing.T) {
	built, rep, err := mgblwBuild(mgblwOptions{
		Style:  "studio",
		Width:  4.2,
		Depth:  2.4,
		Height: 3.1,
		Lit:    true,
		Pipes:  4,
		Seed:   9,
	})
	if err != nil {
		t.Fatalf("mgblwBuild scaled studio: %v", err)
	}
	if math.Abs(rep.Width-4.2) > 1e-3 || math.Abs(rep.Depth-2.4) > 1e-3 || math.Abs(rep.Height-3.1) > 1e-3 {
		t.Fatalf("unexpected scaled dimensions: got (%.4f, %.4f, %.4f) want (4.2, 2.4, 3.1)", rep.Width, rep.Depth, rep.Height)
	}
	if math.Abs(rep.BoundsMin[1]) > 1e-5 {
		t.Fatalf("scaled studio not grounded at y=0: boundsMin=%v", rep.BoundsMin)
	}

	for _, d := range built.Drawables {
		for _, part := range d.Parts {
			nVerts := uint32(len(part.Mesh.Positions))
			if nVerts == 0 || len(part.Mesh.Indices) == 0 {
				t.Fatalf("part %s has empty mesh", part.Material.Name)
			}
			if len(part.Mesh.Normals) != int(nVerts) || len(part.Mesh.UVs) != int(nVerts) {
				t.Fatalf("part %s attribute count mismatch: pos=%d norm=%d uv=%d",
					part.Material.Name, nVerts, len(part.Mesh.Normals), len(part.Mesh.UVs))
			}
			if len(part.Mesh.Indices)%3 != 0 {
				t.Fatalf("part %s index count %d not multiple of 3", part.Material.Name, len(part.Mesh.Indices))
			}
			for _, idx := range part.Mesh.Indices {
				if idx >= nVerts {
					t.Fatalf("part %s index %d out of bounds (%d)", part.Material.Name, idx, nVerts)
				}
			}
			for _, v := range part.Mesh.Positions {
				if math.IsNaN(float64(v.X)) || math.IsNaN(float64(v.Y)) || math.IsNaN(float64(v.Z)) ||
					math.IsInf(float64(v.X), 0) || math.IsInf(float64(v.Y), 0) || math.IsInf(float64(v.Z), 0) {
					t.Fatalf("part %s non-finite vertex %v", part.Material.Name, v)
				}
			}
			for _, n := range part.Mesh.Normals {
				nLen := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
				if math.IsNaN(nLen) || math.Abs(nLen-1.0) > 1e-3 {
					t.Fatalf("part %s non-unit normal %v (len=%v)", part.Material.Name, n, nLen)
				}
			}
			for _, uv := range part.Mesh.UVs {
				if math.IsNaN(float64(uv.X)) || math.IsNaN(float64(uv.Y)) ||
					math.IsInf(float64(uv.X), 0) || math.IsInf(float64(uv.Y), 0) {
					t.Fatalf("part %s non-finite UV %v", part.Material.Name, uv)
				}
			}
		}
	}
}

func TestMeshGlassblowerLitAndPipesVariations(t *testing.T) {
	// Compare -lit=true vs -lit=false emissive intensities on molten_core.
	litBuilt, _, err := mgblwBuild(mgblwOptions{Style: "venetian", Lit: true, Pipes: 3, Seed: 5})
	if err != nil {
		t.Fatalf("lit build: %v", err)
	}
	unlitBuilt, _, err := mgblwBuild(mgblwOptions{Style: "venetian", Lit: false, Pipes: 3, Seed: 5})
	if err != nil {
		t.Fatalf("unlit build: %v", err)
	}

	mgblwFindEmissive := func(partsLen int, getMat func(i int) (string, float32)) float32 {
		for i := 0; i < partsLen; i++ {
			name, emX := getMat(i)
			if name == "molten_core" {
				return emX
			}
		}
		return -1
	}

	litEm := mgblwFindEmissive(len(litBuilt.Drawables[0].Parts), func(i int) (string, float32) {
		m := litBuilt.Drawables[0].Parts[i].Material
		return m.Name, m.Emissive.X
	})
	unlitEm := mgblwFindEmissive(len(unlitBuilt.Drawables[0].Parts), func(i int) (string, float32) {
		m := unlitBuilt.Drawables[0].Parts[i].Material
		return m.Name, m.Emissive.X
	})
	if litEm <= 1.0 {
		t.Fatalf("expected molten_core emissive > 1.0 when lit=true, got %v", litEm)
	}
	if unlitEm != 0 {
		t.Fatalf("expected molten_core emissive == 0 when lit=false, got %v", unlitEm)
	}

	// Verify -pipes increases triangle count monotonically across 0, 2, 6 pipes.
	_, r0, err := mgblwBuild(mgblwOptions{Style: "studio", Lit: true, Pipes: 0, Seed: 1})
	if err != nil {
		t.Fatalf("pipes=0: %v", err)
	}
	_, r2, err := mgblwBuild(mgblwOptions{Style: "studio", Lit: true, Pipes: 2, Seed: 1})
	if err != nil {
		t.Fatalf("pipes=2: %v", err)
	}
	_, r6, err := mgblwBuild(mgblwOptions{Style: "studio", Lit: true, Pipes: 6, Seed: 1})
	if err != nil {
		t.Fatalf("pipes=6: %v", err)
	}
	if !(r0.Triangles < r2.Triangles && r2.Triangles < r6.Triangles) {
		t.Fatalf("expected monotonic triangle growth with -pipes: 0=%d, 2=%d, 6=%d",
			r0.Triangles, r2.Triangles, r6.Triangles)
	}
}

func TestMeshGlassblowerDeterminism(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")

	opts := mgblwOptions{
		Style: "venetian",
		Lit:   true,
		Pipes: 4,
		Seed:  12345,
	}
	if _, err := mgblwWriteGLB(outA, opts); err != nil {
		t.Fatalf("write A: %v", err)
	}
	if _, err := mgblwWriteGLB(outB, opts); err != nil {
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
		t.Fatalf("identical options produced different GLB bytes (%d vs %d)", len(rawA), len(rawB))
	}
}

func TestMeshGlassblowerValidationErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := []struct {
		name string
		args []string
		want string
	}{
		{
			name: "missing output",
			args: []string{"gen", "mesh", "glassblower"},
			want: "-o",
		},
		{
			name: "unexpected positional arg",
			args: []string{"gen", "mesh", "glassblower", "-o", outPath, "extra"},
			want: "positional",
		},
		{
			name: "invalid style",
			args: []string{"gen", "mesh", "glassblower", "-o", outPath, "-style", "neon"},
			want: "-style",
		},
		{
			name: "width too small",
			args: []string{"gen", "mesh", "glassblower", "-o", outPath, "-width", "0.1"},
			want: "-width",
		},
		{
			name: "depth negative",
			args: []string{"gen", "mesh", "glassblower", "-o", outPath, "-depth", "-2"},
			want: "-depth",
		},
		{
			name: "height too large",
			args: []string{"gen", "mesh", "glassblower", "-o", outPath, "-height", "25"},
			want: "-height",
		},
		{
			name: "pipes negative",
			args: []string{"gen", "mesh", "glassblower", "-o", outPath, "-pipes", "-1"},
			want: "-pipes",
		},
		{
			name: "pipes too many",
			args: []string{"gen", "mesh", "glassblower", "-o", outPath, "-pipes", "12"},
			want: "-pipes",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			code := Run(tc.args, nil, &stdout, &stderr)
			if code != ExitUsage {
				t.Fatalf("expected ExitUsage (%d), got %d (stderr=%s)", ExitUsage, code, stderr.String())
			}
			if !strings.Contains(stderr.String(), tc.want) {
				t.Fatalf("stderr %q does not contain %q", stderr.String(), tc.want)
			}
		})
	}
}
