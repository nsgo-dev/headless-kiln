package mesho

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

func TestMeshObeliskRuneAllStylesAndMeshValidity(t *testing.T) {
	dir := t.TempDir()

	styles := []struct {
		name         string
		minSubmeshes int
		expectMat    string
		emissiveMat  string
	}{
		{"torchlit-egyptian", 5, "gilded_gold", "solar_flame"},
		{"arcane", 4, "arcane_brass", "arcane_cyan"},
		{"cursed", 4, "cracked_obsidian", "cursed_rift"},
	}

	for _, tc := range styles {
		t.Run(tc.name, func(t *testing.T) {
			outPath := filepath.Join(dir, tc.name+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "mesh", "obelisk",
				"-style", tc.name,
				"-seed", "42",
				"-json",
				"-o", outPath,
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("gen mesh obelisk %s exit %d, stderr=%s stdout=%s", tc.name, code, stderr.String(), stdout.String())
			}

			var doc mobkrResult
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
			if !mobkrSliceContains(doc.Materials, tc.expectMat) {
				t.Fatalf("%s expected material %q in %v", tc.name, tc.expectMat, doc.Materials)
			}
			if !mobkrSliceContains(doc.Materials, tc.emissiveMat) {
				t.Fatalf("%s expected emissive material %q in %v", tc.name, tc.emissiveMat, doc.Materials)
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-5 {
				t.Fatalf("%s not grounded at y=0: boundsMin=%v", tc.name, doc.BoundsMin)
			}
			if doc.BoundsMax[1] <= 5.0 {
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

			built, _, err := mobkrBuild(mobkrOptions{
				Style: map[string]string{"torchlit-egyptian": "egyptian", "arcane": "arcane", "cursed": "cursed"}[tc.name], // the builder has its own names
				Lit:   true,
				Seed:  42,
			})
			if err != nil {
				t.Fatalf("mobkrBuild %s: %v", tc.name, err)
			}
			mobkrAssertBuiltValid(t, tc.name, built)
		})
	}
}

func TestMeshObeliskRuneLitToggleAndDimensions(t *testing.T) {
	dir := t.TempDir()

	for _, style := range []string{"egyptian", "arcane", "cursed"} {
		_, litRep, err := mobkrBuild(mobkrOptions{Style: style, Lit: true, Seed: 7})
		if err != nil {
			t.Fatalf("%s lit build: %v", style, err)
		}
		_, unlitRep, err := mobkrBuild(mobkrOptions{Style: style, Lit: false, Seed: 7})
		if err != nil {
			t.Fatalf("%s unlit build: %v", style, err)
		}
		if !litRep.HasEmissive {
			t.Fatalf("%s lit build expected HasEmissive=true", style)
		}
		if unlitRep.HasEmissive {
			t.Fatalf("%s unlit build expected HasEmissive=false", style)
		}
		if mobkrSliceContains(unlitRep.Materials, "solar_flame") ||
			mobkrSliceContains(unlitRep.Materials, "arcane_cyan") ||
			mobkrSliceContains(unlitRep.Materials, "cursed_rift") {
			t.Fatalf("%s unlit build should not emit emissive materials: %v", style, unlitRep.Materials)
		}
		if unlitRep.Triangles >= litRep.Triangles {
			t.Fatalf("%s expected unlit tris (%d) < lit tris (%d)", style, unlitRep.Triangles, litRep.Triangles)
		}
	}

	// Custom non-uniform dimensions keep grounding and unit normals.
	built, customRep, err := mobkrBuild(mobkrOptions{
		Style:  "arcane",
		Width:  3.90,
		Depth:  3.90,
		Height: 9.60,
		Lit:    true,
		Seed:   3,
	})
	if err != nil {
		t.Fatalf("custom dims build: %v", err)
	}
	_, baseRep, err := mobkrBuild(mobkrOptions{
		Style: "arcane",
		Lit:   true,
		Seed:  3,
	})
	if err != nil {
		t.Fatalf("base dims build: %v", err)
	}
	mobkrAssertBuiltValid(t, "arcane-scaled", built)
	if math.Abs(customRep.BoundsMin[1]) > 1e-5 {
		t.Fatalf("scaled obelisk not grounded: %v", customRep.BoundsMin)
	}
	if math.Abs(customRep.BoundsMax[1]-baseRep.BoundsMax[1]*1.5) > 1e-3 {
		t.Fatalf("expected scaled height %.4f, got %.4f", baseRep.BoundsMax[1]*1.5, customRep.BoundsMax[1])
	}

	// Plain text CLI output check.
	outPath := filepath.Join(dir, "plain.glb")
	var stdout, stderr bytes.Buffer
	code := Run([]string{
		"gen", "mesh", "obelisk",
		"-style", "cursed",
		"-lit=false",
		"-width", "3.2",
		"-depth", "3.2",
		"-height", "8.4",
		"-o", outPath,
	}, nil, &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("plain run exit %d stderr=%s", code, stderr.String())
	}
	outText := stdout.String()
	if !strings.Contains(outText, outPath) || !strings.Contains(outText, "style=cursed") || !strings.Contains(outText, "lit=false") {
		t.Fatalf("unexpected plain stdout: %q", outText)
	}
}

func TestMeshObeliskRuneDeterminism(t *testing.T) {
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
		if code := Run([]string{
			"gen", "mesh", "obelisk",
			"-style", "cursed",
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

func TestMeshObeliskRuneCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "err.glb")

	cases := [][]string{
		{"gen", "mesh", "obelisk", "-style", "torchlit-egyptian"},
		{"gen", "mesh", "obelisk", "-style", "torchlit-egyptian", "extra.glb", "-o", outPath},
		{"gen", "mesh", "obelisk", "-style", "nordic", "-o", outPath},
		{"gen", "mesh", "obelisk", "-style", "torchlit-egyptian", "-width", "0.2", "-o", outPath},
		{"gen", "mesh", "obelisk", "-style", "torchlit-egyptian", "-width", "25", "-o", outPath},
		{"gen", "mesh", "obelisk", "-style", "torchlit-egyptian", "-depth", "-1", "-o", outPath},
		{"gen", "mesh", "obelisk", "-style", "torchlit-egyptian", "-height", "0.5", "-o", outPath},
		{"gen", "mesh", "obelisk", "-style", "torchlit-egyptian", "-height", "30", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: expected ExitUsage (%d), got %d (stderr=%s)", args, ExitUsage, code, stderr.String())
		}
	}
}

func mobkrAssertBuiltValid(t *testing.T, label string, built *scenemodel.Built) {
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
			for i, p := range part.Mesh.Positions {
				if mobkrIsBadF32(p.X) || mobkrIsBadF32(p.Y) || mobkrIsBadF32(p.Z) {
					t.Fatalf("%s part %s non-finite pos[%d]=%v", label, part.Material.Name, i, p)
				}
			}
			for i, n := range part.Mesh.Normals {
				if mobkrIsBadF32(n.X) || mobkrIsBadF32(n.Y) || mobkrIsBadF32(n.Z) {
					t.Fatalf("%s part %s non-finite normal[%d]=%v", label, part.Material.Name, i, n)
				}
				l := math.Sqrt(float64(n.X)*float64(n.X) + float64(n.Y)*float64(n.Y) + float64(n.Z)*float64(n.Z))
				if math.Abs(l-1.0) > 1e-3 {
					t.Fatalf("%s part %s non-unit normal[%d]=%v len=%v", label, part.Material.Name, i, n, l)
				}
			}
			for i, uv := range part.Mesh.UVs {
				if mobkrIsBadF32(uv.X) || mobkrIsBadF32(uv.Y) {
					t.Fatalf("%s part %s non-finite uv[%d]=%v", label, part.Material.Name, i, uv)
				}
			}
			for i, idx := range part.Mesh.Indices {
				if idx >= nVerts {
					t.Fatalf("%s part %s index[%d]=%d out of range (%d)", label, part.Material.Name, i, idx, nVerts)
				}
			}
		}
	}
}

func mobkrIsBadF32(v float32) bool {
	return math.IsNaN(float64(v)) || math.IsInf(float64(v), 0)
}

func mobkrSliceContains(items []string, target string) bool {
	for _, s := range items {
		if s == target {
			return true
		}
	}
	return false
}
