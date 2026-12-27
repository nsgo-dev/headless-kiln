package meshfi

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

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

func TestMeshHearthAllStylesAndMeshValidity(t *testing.T) {
	dir := t.TempDir()

	styles := []struct {
		name         string
		minSubmeshes int
		expectMat    string
	}{
		{"tavern", 6, "forged_iron"},
		{"bakery", 6, "red_brick"},
		{"greathall", 7, "carved_limestone"},
	}

	for _, tc := range styles {
		t.Run(tc.name, func(t *testing.T) {
			outPath := filepath.Join(dir, tc.name+".glb")
			var stdout, stderr bytes.Buffer
			code := clikit.Run([]*clikit.Command{mhrtCommand}, []string{
				"gen", "mesh", "fireplace",
				"-style", tc.name,
				"-seed", "42",
				"-json",
				"-o", outPath,
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("gen mesh fireplace %s exit %d, stderr=%s stdout=%s", tc.name, code, stderr.String(), stdout.String())
			}

			var doc mhrtResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json for %s: %v\n%s", tc.name, err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != outPath ||
				doc.Style != tc.name || !doc.Lit || !doc.HasEmissive || doc.Seed != 42 {
				t.Fatalf("unexpected doc for %s: %+v", tc.name, doc)
			}
			if doc.Vertices == 0 || doc.Triangles == 0 || doc.Submeshes < tc.minSubmeshes || len(doc.Materials) != doc.Submeshes {
				t.Fatalf("unexpected mesh stats for %s: verts=%d tris=%d submeshes=%d mats=%v",
					tc.name, doc.Vertices, doc.Triangles, doc.Submeshes, doc.Materials)
			}
			if !mhrtSliceContains(doc.Materials, tc.expectMat) {
				t.Fatalf("%s expected material %q in %v", tc.name, tc.expectMat, doc.Materials)
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-5 {
				t.Fatalf("%s not grounded at y=0: boundsMin=%v", tc.name, doc.BoundsMin)
			}
			if doc.BoundsMax[1] <= 2.0 {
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

			// Verify mesh geometry validity directly via builder.
			built, _, err := mhrtBuild(mhrtOptions{
				Style: tc.name,
				Lit:   true,
				Seed:  42,
			})
			if err != nil {
				t.Fatalf("mhrtBuild %s: %v", tc.name, err)
			}
			mhrtAssertBuiltValid(t, tc.name, built)
		})
	}
}

func TestMeshHearthLitToggleAndDimensions(t *testing.T) {
	dir := t.TempDir()

	for _, style := range []string{"tavern", "bakery", "greathall"} {
		_, litRep, err := mhrtBuild(mhrtOptions{Style: style, Lit: true, Seed: 7})
		if err != nil {
			t.Fatalf("%s lit build: %v", style, err)
		}
		_, unlitRep, err := mhrtBuild(mhrtOptions{Style: style, Lit: false, Seed: 7})
		if err != nil {
			t.Fatalf("%s unlit build: %v", style, err)
		}
		if !litRep.HasEmissive {
			t.Fatalf("%s lit build expected HasEmissive=true", style)
		}
		if unlitRep.HasEmissive {
			t.Fatalf("%s unlit build expected HasEmissive=false", style)
		}
		if mhrtSliceContains(unlitRep.Materials, "glowing_embers") || mhrtSliceContains(unlitRep.Materials, "hearth_flames") {
			t.Fatalf("%s unlit build should not emit ember/flame materials: %v", style, unlitRep.Materials)
		}
		if unlitRep.Triangles >= litRep.Triangles {
			t.Fatalf("%s expected unlit tris (%d) < lit tris (%d)", style, unlitRep.Triangles, litRep.Triangles)
		}
	}

	// Custom non-uniform dimensions keep grounding and unit normals.
	built, customRep, err := mhrtBuild(mhrtOptions{
		Style:  "tavern",
		Width:  3.90,
		Depth:  1.725,
		Height: 4.275,
		Lit:    true,
		Seed:   3,
	})
	if err != nil {
		t.Fatalf("custom dims build: %v", err)
	}
	_, baseRep, err := mhrtBuild(mhrtOptions{
		Style: "tavern",
		Lit:   true,
		Seed:  3,
	})
	if err != nil {
		t.Fatalf("base dims build: %v", err)
	}
	mhrtAssertBuiltValid(t, "tavern-scaled", built)
	if math.Abs(customRep.BoundsMin[1]) > 1e-5 {
		t.Fatalf("scaled hearth not grounded: %v", customRep.BoundsMin)
	}
	if math.Abs(customRep.BoundsMax[1]-baseRep.BoundsMax[1]*1.5) > 1e-3 {
		t.Fatalf("expected scaled height %.4f, got %.4f", baseRep.BoundsMax[1]*1.5, customRep.BoundsMax[1])
	}

	// Plain text CLI output check.
	outPath := filepath.Join(dir, "plain.glb")
	var stdout, stderr bytes.Buffer
	code := clikit.Run([]*clikit.Command{mhrtCommand}, []string{
		"gen", "mesh", "fireplace",
		"-style", "bakery",
		"-lit=false",
		"-width", "2.4",
		"-depth", "1.4",
		"-height", "2.8",
		"-o", outPath,
	}, nil, &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("plain run exit %d stderr=%s", code, stderr.String())
	}
	outText := stdout.String()
	if !strings.Contains(outText, outPath) || !strings.Contains(outText, "style=bakery") || !strings.Contains(outText, "lit=false") {
		t.Fatalf("unexpected plain stdout: %q", outText)
	}
}

func TestMeshHearthDeterminism(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "det_a.glb")
	outB := filepath.Join(dir, "det_b.glb")
	outC := filepath.Join(dir, "det_c.glb")

	for _, tc := range []struct {
		out  string
		seed string
	}{
		{outA, "99"},
		{outB, "99"},
		{outC, "100"},
	} {
		var stdout, stderr bytes.Buffer
		if code := clikit.Run([]*clikit.Command{mhrtCommand}, []string{
			"gen", "mesh", "fireplace",
			"-style", "greathall",
			"-seed", tc.seed,
			"-o", tc.out,
		}, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("determinism run failed: %d stderr=%s", code, stderr.String())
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
	bytesC, err := os.ReadFile(outC)
	if err != nil {
		t.Fatalf("read C: %v", err)
	}
	if !bytes.Equal(bytesA, bytesB) {
		t.Fatalf("expected identical GLB bytes for identical options and seed (%d vs %d bytes)", len(bytesA), len(bytesB))
	}
	if bytes.Equal(bytesA, bytesC) {
		t.Fatalf("expected distinct GLB bytes for different seeds")
	}
}

func TestMeshHearthCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "err.glb")

	cases := [][]string{
		{"gen", "mesh", "fireplace"},
		{"gen", "mesh", "fireplace", "extra.glb", "-o", outPath},
		{"gen", "mesh", "fireplace", "-style", "modern", "-o", outPath},
		{"gen", "mesh", "fireplace", "-width", "0.2", "-o", outPath},
		{"gen", "mesh", "fireplace", "-width", "20", "-o", outPath},
		{"gen", "mesh", "fireplace", "-depth", "-1", "-o", outPath},
		{"gen", "mesh", "fireplace", "-height", "0.5", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := clikit.Run([]*clikit.Command{mhrtCommand}, args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: expected ExitUsage (%d), got %d (stderr=%s)", args, ExitUsage, code, stderr.String())
		}
	}
}

func mhrtAssertBuiltValid(t *testing.T, label string, built *scenemodel.Built) {
	t.Helper()
	if built == nil || len(built.Drawables) == 0 {
		t.Fatalf("%s built has no drawables", label)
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

func mhrtSliceContains(xs []string, target string) bool {
	for _, x := range xs {
		if x == target {
			return true
		}
	}
	return false
}
