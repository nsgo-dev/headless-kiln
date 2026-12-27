package meshbe

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

func TestMeshStreetBenchStylesAndValidity(t *testing.T) {
	cases := []struct {
		style        string
		finish       string
		minSubmeshes int
	}{
		{mstrbStylePark, mstrbFinishClassic, 4},
		{mstrbStylePlaza, mstrbFinishModern, 5},
		{mstrbStyleTransit, mstrbFinishMunicipal, 4},
	}

	dir := t.TempDir()
	for _, tc := range cases {
		t.Run(tc.style, func(t *testing.T) {
			out := filepath.Join(dir, tc.style+".glb")
			var stdout, stderr bytes.Buffer
			code := clikit.Run([]*clikit.Command{mstrbCommand}, []string{
				"gen", "mesh", "bench",
				"-style", tc.style,
				"-finish", tc.finish,
				"-slats", "5",
				"-armrests=true",
				"-seed", "7",
				"-json",
				"-o", out,
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("style %s failed: exit=%d stderr=%s stdout=%s", tc.style, code, stderr.String(), stdout.String())
			}

			var doc mstrbResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != out || doc.Style != tc.style || doc.Finish != tc.finish {
				t.Fatalf("unexpected doc header: %+v", doc)
			}
			if !doc.Armrests || doc.Slats != 5 || doc.Seed != 7 {
				t.Fatalf("unexpected options echo: %+v", doc)
			}
			if doc.Vertices <= 0 || doc.Triangles <= 0 || doc.Submeshes < tc.minSubmeshes {
				t.Fatalf("unexpected geometry counts for %s: verts=%d tris=%d submeshes=%d", tc.style, doc.Vertices, doc.Triangles, doc.Submeshes)
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-4 {
				t.Fatalf("style %s not grounded on y=0: boundsMin=%v", tc.style, doc.BoundsMin)
			}
			defL, defD, defH := mstrbStyleDefaults(tc.style)
			gotL := doc.BoundsMax[0] - doc.BoundsMin[0]
			gotH := doc.BoundsMax[1] - doc.BoundsMin[1]
			gotD := doc.BoundsMax[2] - doc.BoundsMin[2]
			if math.Abs(gotL-defL) > 1e-2 || math.Abs(gotD-defD) > 1e-2 || math.Abs(gotH-defH) > 1e-2 {
				t.Fatalf("style %s bounds mismatch: got (%.3f, %.3f, %.3f) want (%.3f, %.3f, %.3f)",
					tc.style, gotL, gotD, gotH, defL, defD, defH)
			}

			data, err := os.ReadFile(out)
			if err != nil {
				t.Fatalf("read glb: %v", err)
			}
			g, err := gltf.Load(data, nil)
			if err != nil {
				t.Fatalf("gltf.Load(%s): %v", tc.style, err)
			}
			if len(g.Materials) != doc.Submeshes {
				t.Fatalf("style %s: GLB materials=%d, want %d", tc.style, len(g.Materials), doc.Submeshes)
			}
			if len(g.Meshes) == 0 {
				t.Fatalf("style %s: expected non-empty meshes", tc.style)
			}

			built, _, err := mstrbBuildScene(mstrbOptions{
				Style:    tc.style,
				Length:   defL,
				Depth:    defD,
				Height:   defH,
				Slats:    5,
				Armrests: true,
				Finish:   tc.finish,
				Seed:     7,
			})
			if err != nil {
				t.Fatalf("mstrbBuildScene(%s): %v", tc.style, err)
			}
			mstrbAssertValidBuilt(t, tc.style, built)
		})
	}
}

func TestMeshStreetBenchArmrestsAndLongSpan(t *testing.T) {
	for _, style := range []string{mstrbStylePark, mstrbStylePlaza, mstrbStyleTransit} {
		t.Run(style, func(t *testing.T) {
			withArms, repWith, err := mstrbBuildScene(mstrbOptions{
				Style:    style,
				Length:   3.00,
				Depth:    0.70,
				Height:   0.88,
				Slats:    6,
				Armrests: true,
				Finish:   mstrbFinishClassic,
				Seed:     3,
			})
			if err != nil {
				t.Fatalf("with armrests: %v", err)
			}
			mstrbAssertValidBuilt(t, style+"_arms", withArms)

			withoutArms, repWithout, err := mstrbBuildScene(mstrbOptions{
				Style:    style,
				Length:   3.00,
				Depth:    0.70,
				Height:   0.88,
				Slats:    6,
				Armrests: false,
				Finish:   mstrbFinishClassic,
				Seed:     3,
			})
			if err != nil {
				t.Fatalf("without armrests: %v", err)
			}
			mstrbAssertValidBuilt(t, style+"_noarms", withoutArms)

			if repWith.Triangles <= repWithout.Triangles {
				t.Fatalf("style %s: expected armrests=true (%d tris) > armrests=false (%d tris)",
					style, repWith.Triangles, repWithout.Triangles)
			}
		})
	}
}

func TestMeshStreetBenchFinishesAndDeterminism(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")

	args := func(out, finish string) []string {
		return []string{
			"gen", "mesh", "bench",
			"-style", mstrbStylePark,
			"-finish", finish,
			"-length", "2.0",
			"-depth", "0.68",
			"-height", "0.86",
			"-seed", "42",
			"-o", out,
		}
	}

	var outBuf, errBuf bytes.Buffer
	if code := clikit.Run([]*clikit.Command{mstrbCommand}, args(outA, mstrbFinishWeathered), nil, &outBuf, &errBuf); code != ExitOK {
		t.Fatalf("run A failed: exit=%d stderr=%s", code, errBuf.String())
	}
	outBuf.Reset()
	errBuf.Reset()
	if code := clikit.Run([]*clikit.Command{mstrbCommand}, args(outB, mstrbFinishWeathered), nil, &outBuf, &errBuf); code != ExitOK {
		t.Fatalf("run B failed: exit=%d stderr=%s", code, errBuf.String())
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
		t.Fatalf("expected deterministic GLB output for identical seed/flags, got %d vs %d bytes", len(bytesA), len(bytesB))
	}

	// Verify distinct finish presets map to distinct material names.
	seen := map[string]bool{}
	for _, fin := range []string{mstrbFinishClassic, mstrbFinishWeathered, mstrbFinishModern, mstrbFinishMunicipal} {
		_, rep, err := mstrbBuildScene(mstrbOptions{
			Style:    mstrbStylePark,
			Length:   1.85,
			Depth:    0.68,
			Height:   0.86,
			Slats:    5,
			Armrests: true,
			Finish:   fin,
			Seed:     1,
		})
		if err != nil {
			t.Fatalf("finish %s: %v", fin, err)
		}
		if len(rep.Materials) == 0 {
			t.Fatalf("finish %s produced no materials", fin)
		}
		if seen[rep.Materials[0]] {
			t.Fatalf("finish %s reused primary material name %q", fin, rep.Materials[0])
		}
		seen[rep.Materials[0]] = true
	}
}

func TestMeshStreetBenchValidationErrors(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "err.glb")

	cases := []struct {
		name string
		args []string
	}{
		{"missing_out", []string{"gen", "mesh", "bench", "-style", "park"}},
		{"bad_style", []string{"gen", "mesh", "bench", "-style", "hammock", "-o", out}},
		{"bad_finish", []string{"gen", "mesh", "bench", "-finish", "gold", "-o", out}},
		{"bad_length", []string{"gen", "mesh", "bench", "-length", "0.2", "-o", out}},
		{"bad_depth", []string{"gen", "mesh", "bench", "-depth", "5.0", "-o", out}},
		{"bad_height", []string{"gen", "mesh", "bench", "-height", "0.1", "-o", out}},
		{"bad_slats", []string{"gen", "mesh", "bench", "-slats", "12", "-o", out}},
		{"extra_pos_arg", []string{"gen", "mesh", "bench", "-o", out, "extra"}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			code := clikit.Run([]*clikit.Command{mstrbCommand}, tc.args, nil, &stdout, &stderr)
			if code == ExitOK {
				t.Fatalf("case %s unexpectedly succeeded", tc.name)
			}
		})
	}
}

func mstrbAssertValidBuilt(t *testing.T, label string, built *scenemodel.Built) {
	t.Helper()
	if len(built.Drawables) == 0 {
		t.Fatalf("%s: expected non-empty drawables", label)
	}
	for _, d := range built.Drawables {
		for _, p := range d.Parts {
			nVerts := len(p.Mesh.Positions)
			if nVerts == 0 || len(p.Mesh.Normals) != nVerts || len(p.Mesh.UVs) != nVerts {
				t.Fatalf("%s part %s: mismatched attribute lengths", label, p.Material.Name)
			}
			if len(p.Mesh.Indices) == 0 || len(p.Mesh.Indices)%3 != 0 {
				t.Fatalf("%s part %s: invalid index count %d", label, p.Material.Name, len(p.Mesh.Indices))
			}
			for _, idx := range p.Mesh.Indices {
				if int(idx) >= nVerts {
					t.Fatalf("%s part %s: index %d out of range (%d)", label, p.Material.Name, idx, nVerts)
				}
			}
			for _, v := range p.Mesh.Positions {
				if !mstrbIsFinite(float64(v.X)) || !mstrbIsFinite(float64(v.Y)) || !mstrbIsFinite(float64(v.Z)) {
					t.Fatalf("%s part %s: non-finite vertex %v", label, p.Material.Name, v)
				}
			}
			for _, n := range p.Mesh.Normals {
				l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
				if math.IsNaN(l) || l < 0.9 || l > 1.1 {
					t.Fatalf("%s part %s: non-unit normal %v (len=%f)", label, p.Material.Name, n, l)
				}
			}
			for _, uv := range p.Mesh.UVs {
				if !mstrbIsFinite(float64(uv.X)) || !mstrbIsFinite(float64(uv.Y)) {
					t.Fatalf("%s part %s: non-finite UV %v", label, p.Material.Name, uv)
				}
			}
		}
	}
}
