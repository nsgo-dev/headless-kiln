package meshgr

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

func TestMeshGraderAllStyles(t *testing.T) {
	dir := t.TempDir()
	styles := []string{"road", "mining", "snow"}

	for _, style := range styles {
		t.Run(style, func(t *testing.T) {
			outPath := filepath.Join(dir, style+".glb")
			var stdout, stderr bytes.Buffer
			if code := Run([]string{
				"gen", "mesh", "grader",
				"-style", style,
				"-width", "3.8",
				"-depth", "9.6",
				"-height", "3.5",
				"-blade", "25",
				"-seed", "7",
				"-json",
				"-o", outPath,
			}, nil, &stdout, &stderr); code != ExitOK {
				t.Fatalf("gen mesh grader %s exit %d, stderr=%s stdout=%s", style, code, stderr.String(), stdout.String())
			}

			var doc mgrdrResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != outPath ||
				doc.Style != style || !doc.Lit || math.Abs(doc.Blade-25) > 1e-6 ||
				doc.Vertices <= 0 || doc.Triangles <= 0 || doc.Submeshes != 8 {
				t.Fatalf("unexpected doc for %s: %+v", style, doc)
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-4 {
				t.Fatalf("style %s not grounded on y=0: min=%v", style, doc.BoundsMin)
			}
			if math.Abs(doc.BoundsMax[1]-3.5) > 1e-2 {
				t.Fatalf("style %s height mismatch: got %f, want 3.5", style, doc.BoundsMax[1])
			}
			gotW := doc.BoundsMax[0] - doc.BoundsMin[0]
			gotD := doc.BoundsMax[2] - doc.BoundsMin[2]
			if math.Abs(gotW-3.8) > 1e-2 || math.Abs(gotD-9.6) > 1e-2 {
				t.Fatalf("style %s footprint mismatch: got %.3fx%.3f, want 3.8x9.6", style, gotW, gotD)
			}

			data, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read glb: %v", err)
			}
			g, err := gltf.Load(data, nil)
			if err != nil {
				t.Fatalf("gltf.Load failed for %s: %v", style, err)
			}
			if len(g.Materials) != doc.Submeshes {
				t.Fatalf("style %s material count mismatch: glb=%d report=%d", style, len(g.Materials), doc.Submeshes)
			}

			built, _, err := mgrdrBuildScene(mgrdrOptions{
				Style:  style,
				Width:  3.8,
				Depth:  9.6,
				Height: 3.5,
				Blade:  25,
				Lit:    true,
				Seed:   7,
			})
			if err != nil {
				t.Fatalf("mgrdrBuildScene(%s): %v", style, err)
			}
			for _, dr := range built.Drawables {
				for _, p := range dr.Parts {
					nVerts := uint32(len(p.Mesh.Positions))
					if len(p.Mesh.Normals) != len(p.Mesh.Positions) || len(p.Mesh.UVs) != len(p.Mesh.Positions) {
						t.Fatalf("style %s part %d attribute length mismatch", style, p.MeshID)
					}
					if len(p.Mesh.Indices)%3 != 0 {
						t.Fatalf("style %s part %d indices not multiple of 3", style, p.MeshID)
					}
					for _, idx := range p.Mesh.Indices {
						if idx >= nVerts {
							t.Fatalf("style %s part %d index %d out of range %d", style, p.MeshID, idx, nVerts)
						}
					}
					for _, pos := range p.Mesh.Positions {
						if math.IsNaN(float64(pos.X)) || math.IsNaN(float64(pos.Y)) || math.IsNaN(float64(pos.Z)) ||
							math.IsInf(float64(pos.X), 0) || math.IsInf(float64(pos.Y), 0) || math.IsInf(float64(pos.Z), 0) {
							t.Fatalf("style %s part %d non-finite position %v", style, p.MeshID, pos)
						}
					}
					for _, n := range p.Mesh.Normals {
						l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
						if math.IsNaN(l) || math.Abs(l-1.0) > 1e-2 {
							t.Fatalf("style %s part %d non-unit normal %v (len=%f)", style, p.MeshID, n, l)
						}
					}
					for _, uv := range p.Mesh.UVs {
						if math.IsNaN(float64(uv.X)) || math.IsNaN(float64(uv.Y)) ||
							math.IsInf(float64(uv.X), 0) || math.IsInf(float64(uv.Y), 0) {
							t.Fatalf("style %s part %d non-finite UV %v", style, p.MeshID, uv)
						}
					}
				}
			}
		})
	}
}

func TestMeshGraderBladeAndLitVariations(t *testing.T) {
	dir := t.TempDir()

	// Verify -blade changes output geometry cleanly across extreme yaw angles.
	outNeg := filepath.Join(dir, "blade-neg.glb")
	outPos := filepath.Join(dir, "blade-pos.glb")
	for _, tc := range []struct {
		out   string
		blade string
	}{
		{outNeg, "-35"},
		{outPos, "35"},
	} {
		var stdout, stderr bytes.Buffer
		if code := Run([]string{
			"gen", "mesh", "grader", "-style", "road", "-blade", tc.blade, "-seed", "5", "-o", tc.out,
		}, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("blade %s exit %d: %s", tc.blade, code, stderr.String())
		}
	}
	bNeg, err := os.ReadFile(outNeg)
	if err != nil {
		t.Fatalf("read neg: %v", err)
	}
	bPos, err := os.ReadFile(outPos)
	if err != nil {
		t.Fatalf("read pos: %v", err)
	}
	if bytes.Equal(bNeg, bPos) {
		t.Fatalf("expected different GLB output for -blade -35 vs 35")
	}

	// Verify -lit toggles emissive values on light and beacon materials.
	builtLit, _, err := mgrdrBuildScene(mgrdrOptions{
		Style: "snow", Width: 3.6, Depth: 9.2, Height: 3.4, Blade: 15, Lit: true, Seed: 2,
	})
	if err != nil {
		t.Fatalf("lit build: %v", err)
	}
	builtDark, _, err := mgrdrBuildScene(mgrdrOptions{
		Style: "snow", Width: 3.6, Depth: 9.2, Height: 3.4, Blade: 15, Lit: false, Seed: 2,
	})
	if err != nil {
		t.Fatalf("dark build: %v", err)
	}
	litHasEmissive := false
	for _, p := range builtLit.Drawables[0].Parts {
		if p.Material.Emissive.X > 0.1 || p.Material.Emissive.Y > 0.1 || p.Material.Emissive.Z > 0.1 {
			litHasEmissive = true
		}
	}
	if !litHasEmissive {
		t.Fatalf("expected emissive light/beacon material when -lit=true")
	}
	for _, p := range builtDark.Drawables[0].Parts {
		if p.Material.Emissive.X != 0 || p.Material.Emissive.Y != 0 || p.Material.Emissive.Z != 0 {
			t.Fatalf("expected zero emissive when -lit=false, got %v on %s", p.Material.Emissive, p.Material.Name)
		}
	}

	// Plain stdout format check.
	outPlain := filepath.Join(dir, "plain.glb")
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "grader", "-style", "mining", "-lit=false", "-blade", "0", "-o", outPlain,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("plain run exit %d, stderr=%s", code, stderr.String())
	}
	out := stdout.String()
	if !strings.Contains(out, outPlain) || !strings.Contains(out, "style=mining") || !strings.Contains(out, "lit=false") {
		t.Fatalf("unexpected plain stdout: %q", out)
	}
}

func TestMeshGraderDeterminism(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")

	for _, out := range []string{outA, outB} {
		var stdout, stderr bytes.Buffer
		if code := Run([]string{
			"gen", "mesh", "grader", "-style", "snow", "-blade", "18", "-seed", "42", "-o", out,
		}, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("run %s failed: %s", out, stderr.String())
		}
	}

	bytesA, err := os.ReadFile(outA)
	if err != nil {
		t.Fatalf("read a: %v", err)
	}
	bytesB, err := os.ReadFile(outB)
	if err != nil {
		t.Fatalf("read b: %v", err)
	}
	if !bytes.Equal(bytesA, bytesB) {
		t.Fatalf("non-deterministic GLB output for identical flags and seed")
	}
}

func TestMeshGraderUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "grader"},
		{"gen", "mesh", "grader", "extra.glb", "-o", outPath},
		{"gen", "mesh", "grader", "-style", "unknown", "-o", outPath},
		{"gen", "mesh", "grader", "-width", "0", "-o", outPath},
		{"gen", "mesh", "grader", "-depth", "-1", "-o", outPath},
		{"gen", "mesh", "grader", "-height", "0", "-o", outPath},
		{"gen", "mesh", "grader", "-blade", "-46", "-o", outPath},
		{"gen", "mesh", "grader", "-blade", "46", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
