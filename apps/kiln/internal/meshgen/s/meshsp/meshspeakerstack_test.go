package meshsp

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

func TestMeshSpeakerStackAllPresets(t *testing.T) {
	dir := t.TempDir()
	presets := []string{"guitar", "festival", "reggae", "studio", "wedge", "boombox"}

	for _, preset := range presets {
		t.Run(preset, func(t *testing.T) {
			outPath := filepath.Join(dir, preset+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "mesh", "speakerstack",
				"-preset", preset,
				"-cabs", "2",
				"-grille",
				"-lit",
				"-color", "black",
				"-seed", "7",
				"-json",
				"-out", outPath,
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("preset %s exit %d: stderr=%s stdout=%s", preset, code, stderr.String(), stdout.String())
			}

			var doc mspsResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json for %s: %v\n%s", preset, err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != outPath ||
				doc.Preset != preset || doc.Cabs != 2 || !doc.Grille || !doc.Lit ||
				doc.Color != "black" || doc.Vertices <= 0 || doc.Triangles <= 0 || doc.Submeshes < 5 {
				t.Fatalf("unexpected doc for %s: %+v", preset, doc)
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-4 {
				t.Fatalf("preset %s not grounded on Y=0: boundsMin=%v", preset, doc.BoundsMin)
			}
			for axis := 0; axis < 3; axis++ {
				if doc.BoundsMax[axis] <= doc.BoundsMin[axis] {
					t.Fatalf("preset %s degenerate bounds on axis %d: min=%v max=%v", preset, axis, doc.BoundsMin, doc.BoundsMax)
				}
			}

			data, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read %s: %v", outPath, err)
			}
			g, err := gltf.Load(data, nil)
			if err != nil {
				t.Fatalf("gltf.Load %s failed: %v", preset, err)
			}
			if len(g.Materials) < 5 {
				t.Fatalf("preset %s expected >= 5 materials, got %d", preset, len(g.Materials))
			}
			if len(g.Meshes) == 0 {
				t.Fatalf("preset %s expected non-empty meshes", preset)
			}
		})
	}
}

func TestMeshSpeakerStackFlagsAndValidity(t *testing.T) {
	// Verify -cabs scales geometry cleanly across 1..4.
	_, rep1, err := mspsBuild(mspsOptions{preset: "guitar", scale: 1, cabs: 1, grille: true, lit: true, color: "black", seed: 1})
	if err != nil {
		t.Fatalf("build cabs=1: %v", err)
	}
	_, rep4, err := mspsBuild(mspsOptions{preset: "guitar", scale: 1, cabs: 4, grille: true, lit: true, color: "black", seed: 1})
	if err != nil {
		t.Fatalf("build cabs=4: %v", err)
	}
	if rep4.BoundsMax[1] <= rep1.BoundsMax[1] || rep4.Triangles <= rep1.Triangles {
		t.Fatalf("expected cabs=4 taller and denser than cabs=1: rep1=%+v rep4=%+v", rep1, rep4)
	}

	// Verify -grille toggles protective grille mesh.
	_, repGrilleOn, err := mspsBuild(mspsOptions{preset: "festival", scale: 1, cabs: 2, grille: true, lit: true, color: "black", seed: 3})
	if err != nil {
		t.Fatalf("build grille=true: %v", err)
	}
	_, repGrilleOff, err := mspsBuild(mspsOptions{preset: "festival", scale: 1, cabs: 2, grille: false, lit: true, color: "black", seed: 3})
	if err != nil {
		t.Fatalf("build grille=false: %v", err)
	}
	if repGrilleOn.Triangles <= repGrilleOff.Triangles {
		t.Fatalf("expected grille=true to add grille triangles: on=%d off=%d", repGrilleOn.Triangles, repGrilleOff.Triangles)
	}

	// Verify -lit toggles emissive power/clip LEDs.
	builtLit, _, err := mspsBuild(mspsOptions{preset: "studio", scale: 1, cabs: 2, grille: false, lit: true, color: "black", seed: 5})
	if err != nil {
		t.Fatalf("build lit=true: %v", err)
	}
	builtUnlit, _, err := mspsBuild(mspsOptions{preset: "studio", scale: 1, cabs: 2, grille: false, lit: false, color: "black", seed: 5})
	if err != nil {
		t.Fatalf("build lit=false: %v", err)
	}
	hasEmissive := func(partsLen int, check func(i int) bool) bool {
		for i := 0; i < partsLen; i++ {
			if check(i) {
				return true
			}
		}
		return false
	}
	litParts := builtLit.Drawables[0].Parts
	unlitParts := builtUnlit.Drawables[0].Parts
	if !hasEmissive(len(litParts), func(i int) bool {
		e := litParts[i].Material.Emissive
		return e.X > 0 || e.Y > 0 || e.Z > 0
	}) {
		t.Fatalf("expected emissive LED material when lit=true")
	}
	if hasEmissive(len(unlitParts), func(i int) bool {
		e := unlitParts[i].Material.Emissive
		return e.X > 0 || e.Y > 0 || e.Z > 0
	}) {
		t.Fatalf("expected zero emissive when lit=false")
	}

	// Verify -scale scales bounds proportionally and stays grounded on Y=0.
	_, repS1, err := mspsBuild(mspsOptions{preset: "reggae", scale: 1.0, cabs: 2, grille: true, lit: true, color: "wood", seed: 2})
	if err != nil {
		t.Fatalf("build scale=1: %v", err)
	}
	_, repS2, err := mspsBuild(mspsOptions{preset: "reggae", scale: 2.0, cabs: 2, grille: true, lit: true, color: "wood", seed: 2})
	if err != nil {
		t.Fatalf("build scale=2: %v", err)
	}
	if math.Abs(repS2.BoundsMax[1]-repS1.BoundsMax[1]*2.0) > 1e-3 {
		t.Fatalf("expected height to double with scale=2: h1=%v h2=%v", repS1.BoundsMax[1], repS2.BoundsMax[1])
	}
	if math.Abs(repS2.BoundsMin[1]) > 1e-4 {
		t.Fatalf("expected scaled mesh grounded on Y=0, got %v", repS2.BoundsMin[1])
	}

	// Verify all colors and check mesh indices/positions validity.
	for _, col := range []string{"black", "tweed", "red", "wood", "chrome"} {
		built, _, err := mspsBuild(mspsOptions{preset: "boombox", scale: 1, cabs: 2, grille: true, lit: true, color: col, seed: 9})
		if err != nil {
			t.Fatalf("build color=%s: %v", col, err)
		}
		for _, p := range built.Drawables[0].Parts {
			nVerts := len(p.Mesh.Positions)
			if nVerts == 0 || len(p.Mesh.Normals) != nVerts || len(p.Mesh.UVs) != nVerts {
				t.Fatalf("color %s part %s attribute length mismatch", col, p.Material.Name)
			}
			if len(p.Mesh.Indices) == 0 || len(p.Mesh.Indices)%3 != 0 {
				t.Fatalf("color %s part %s invalid index count %d", col, p.Material.Name, len(p.Mesh.Indices))
			}
			for _, v := range p.Mesh.Positions {
				if math.IsNaN(float64(v.X)) || math.IsNaN(float64(v.Y)) || math.IsNaN(float64(v.Z)) ||
					math.IsInf(float64(v.X), 0) || math.IsInf(float64(v.Y), 0) || math.IsInf(float64(v.Z), 0) {
					t.Fatalf("color %s part %s non-finite vertex %+v", col, p.Material.Name, v)
				}
			}
			for _, idx := range p.Mesh.Indices {
				if int(idx) >= nVerts {
					t.Fatalf("color %s part %s out-of-range index %d >= %d", col, p.Material.Name, idx, nVerts)
				}
			}
		}
	}
}

func TestMeshSpeakerStackDeterminismAndPlainCLI(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")

	argsA := []string{"gen", "mesh", "speakerstack", "-preset", "wedge", "-cabs", "3", "-color", "tweed", "-seed", "42", "-out", outA}
	argsB := []string{"gen", "mesh", "speakerstack", "-preset", "wedge", "-cabs", "3", "-color", "tweed", "-seed", "42", "-out", outB}

	var stdoutA, stderrA, stdoutB, stderrB bytes.Buffer
	if code := Run(argsA, nil, &stdoutA, &stderrA); code != ExitOK {
		t.Fatalf("run A failed (%d): %s", code, stderrA.String())
	}
	if code := Run(argsB, nil, &stdoutB, &stderrB); code != ExitOK {
		t.Fatalf("run B failed (%d): %s", code, stderrB.String())
	}

	if !strings.Contains(stdoutA.String(), outA) || !strings.Contains(stdoutA.String(), "preset=wedge") || !strings.Contains(stdoutA.String(), "color=tweed") {
		t.Fatalf("unexpected plain output: %q", stdoutA.String())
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
		t.Fatalf("expected deterministic byte-identical GLB output for identical seed/flags")
	}
}

func TestMeshSpeakerStackUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "speakerstack"},
		{"gen", "mesh", "speakerstack", "extra.glb", "-out", outPath},
		{"gen", "mesh", "speakerstack", "-preset", "unknown", "-out", outPath},
		{"gen", "mesh", "speakerstack", "-scale", "0", "-out", outPath},
		{"gen", "mesh", "speakerstack", "-scale", "-1.5", "-out", outPath},
		{"gen", "mesh", "speakerstack", "-cabs", "0", "-out", outPath},
		{"gen", "mesh", "speakerstack", "-cabs", "5", "-out", outPath},
		{"gen", "mesh", "speakerstack", "-color", "neon", "-out", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
