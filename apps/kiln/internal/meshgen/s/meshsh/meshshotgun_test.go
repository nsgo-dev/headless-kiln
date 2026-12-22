package meshsh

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

func TestMeshShotgunAllPresetsAndGeometry(t *testing.T) {
	presets := []string{"pump", "double", "sawedoff", "tactical", "drum", "scifi"}
	dir := t.TempDir()

	for _, preset := range presets {
		t.Run(preset, func(t *testing.T) {
			opts := mshgOptions{
				preset:     preset,
				scale:      1.0,
				shells:     4,
				saddle:     preset == "tactical",
				heatshield: preset == "tactical",
				finish:     mshgDefaultFinishForPreset(preset),
				seed:       42,
			}
			built, rep, err := mshgBuild(opts)
			if err != nil {
				t.Fatalf("mshgBuild(%s): %v", preset, err)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 || rep.Submeshes < 4 {
				t.Fatalf("unexpected mesh stats for %s: %+v", preset, rep)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-4 {
				t.Fatalf("%s not grounded at Y=0: boundsMin=%v", preset, rep.BoundsMin)
			}
			if rep.BoundsMax[0] <= rep.BoundsMin[0] || rep.BoundsMax[1] <= rep.BoundsMin[1] || rep.BoundsMax[2] <= rep.BoundsMin[2] {
				t.Fatalf("%s degenerate bounds: min=%v max=%v", preset, rep.BoundsMin, rep.BoundsMax)
			}

			// Validate all vertex attributes and indices.
			for _, d := range built.Drawables {
				for _, p := range d.Parts {
					m := p.Mesh
					if len(m.Positions) == 0 || len(m.Positions) != len(m.Normals) || len(m.Positions) != len(m.UVs) {
						t.Fatalf("%s mismatched attribute lengths in %s", preset, p.Material.Name)
					}
					if len(m.Indices) == 0 || len(m.Indices)%3 != 0 {
						t.Fatalf("%s invalid index count %d in %s", preset, len(m.Indices), p.Material.Name)
					}
					for i, pos := range m.Positions {
						if math.IsNaN(float64(pos.X)) || math.IsInf(float64(pos.X), 0) ||
							math.IsNaN(float64(pos.Y)) || math.IsInf(float64(pos.Y), 0) ||
							math.IsNaN(float64(pos.Z)) || math.IsInf(float64(pos.Z), 0) {
							t.Fatalf("%s non-finite position at %d: %v", preset, i, pos)
						}
						if pos.Y < -1e-4 {
							t.Fatalf("%s vertex below Y=0 at %d: %v", preset, i, pos)
						}
					}
					for i, n := range m.Normals {
						nl := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
						if math.IsNaN(nl) || math.Abs(nl-1.0) > 1e-2 {
							t.Fatalf("%s non-unit normal at %d: %v (len=%v)", preset, i, n, nl)
						}
					}
					nVerts := uint32(len(m.Positions))
					for _, idx := range m.Indices {
						if idx >= nVerts {
							t.Fatalf("%s index %d out of range %d", preset, idx, nVerts)
						}
					}
				}
			}

			// Verify CLI execution and GLB loadability.
			outPath := filepath.Join(dir, preset+".glb")
			var stdout, stderr bytes.Buffer
			if code := Run([]string{"gen", "mesh", "shotgun", "-preset", preset, "-out", outPath, "-json"}, nil, &stdout, &stderr); code != ExitOK {
				t.Fatalf("CLI preset %s failed (exit %d): stderr=%s stdout=%s", preset, code, stderr.String(), stdout.String())
			}
			var doc mshgResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json for %s: %v\n%s", preset, err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Preset != preset || doc.Output != outPath {
				t.Fatalf("unexpected JSON result for %s: %+v", preset, doc)
			}

			data, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read %s: %v", outPath, err)
			}
			g, err := gltf.Load(data, nil)
			if err != nil {
				t.Fatalf("gltf.Load(%s): %v", preset, err)
			}
			if len(g.Materials) != doc.Submeshes {
				t.Fatalf("%s GLB material count %d != submeshes %d", preset, len(g.Materials), doc.Submeshes)
			}
		})
	}
}

func TestMeshShotgunFlagsAndAttachments(t *testing.T) {
	dir := t.TempDir()

	// Base pump with no loose shells, no saddle, no heatshield.
	baseOut := filepath.Join(dir, "base.glb")
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "shotgun",
		"-preset", "pump",
		"-shells", "0",
		"-saddle=false",
		"-heatshield=false",
		"-finish", "chrome",
		"-out", baseOut,
		"-json",
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("base pump failed: exit=%d stderr=%s", code, stderr.String())
	}
	var baseDoc mshgResult
	if err := json.Unmarshal(stdout.Bytes(), &baseDoc); err != nil {
		t.Fatalf("unmarshal base: %v", err)
	}
	if baseDoc.Finish != "chrome" || baseDoc.Shells != 0 || baseDoc.Saddle || baseDoc.Heatshield {
		t.Fatalf("unexpected base doc: %+v", baseDoc)
	}

	// Pump with saddle, heatshield, and 8 loose shells.
	fullOut := filepath.Join(dir, "full.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "shotgun",
		"-preset", "pump",
		"-shells", "8",
		"-saddle",
		"-heatshield",
		"-finish", "weathered",
		"-scale", "2.0",
		"-out", fullOut,
		"-json",
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("full pump failed: exit=%d stderr=%s", code, stderr.String())
	}
	var fullDoc mshgResult
	if err := json.Unmarshal(stdout.Bytes(), &fullDoc); err != nil {
		t.Fatalf("unmarshal full: %v", err)
	}
	if fullDoc.Finish != "weathered" || fullDoc.Shells != 8 || !fullDoc.Saddle || !fullDoc.Heatshield || fullDoc.Scale != 2.0 {
		t.Fatalf("unexpected full doc: %+v", fullDoc)
	}
	if fullDoc.Triangles <= baseDoc.Triangles {
		t.Fatalf("expected saddle+heatshield+shells to increase triangles: full=%d base=%d", fullDoc.Triangles, baseDoc.Triangles)
	}
	if math.Abs(fullDoc.BoundsMin[1]) > 1e-4 {
		t.Fatalf("scaled shotgun not grounded at Y=0: %v", fullDoc.BoundsMin)
	}

	// Verify scale doubles dimensions cleanly.
	scale1Out := filepath.Join(dir, "scale1.glb")
	scale2Out := filepath.Join(dir, "scale2.glb")
	var s1, s2 mshgResult
	for _, tc := range []struct {
		scale string
		out   string
		dst   *mshgResult
	}{
		{"1.0", scale1Out, &s1},
		{"2.0", scale2Out, &s2},
	} {
		stdout.Reset()
		stderr.Reset()
		if code := Run([]string{"gen", "mesh", "shotgun", "-preset", "sawedoff", "-shells", "0", "-scale", tc.scale, "-out", tc.out, "-json"}, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("scale %s failed: %s", tc.scale, stderr.String())
		}
		if err := json.Unmarshal(stdout.Bytes(), tc.dst); err != nil {
			t.Fatalf("unmarshal scale %s: %v", tc.scale, err)
		}
	}
	w1 := s1.BoundsMax[0] - s1.BoundsMin[0]
	w2 := s2.BoundsMax[0] - s2.BoundsMin[0]
	if math.Abs(w2-2.0*w1) > 1e-3 {
		t.Fatalf("expected 2x scale width: w1=%f w2=%f", w1, w2)
	}

	// Tactical auto-enables saddle and heatshield unless explicitly overridden.
	tacOut := filepath.Join(dir, "tac.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{"gen", "mesh", "shotgun", "-preset", "tactical", "-out", tacOut}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("tactical plain run failed: %s", stderr.String())
	}
	if !strings.Contains(stdout.String(), "preset=tactical") ||
		!strings.Contains(stdout.String(), "saddle=true") ||
		!strings.Contains(stdout.String(), "heatshield=true") {
		t.Fatalf("unexpected tactical plain output: %q", stdout.String())
	}

	// Explicit -saddle=false -heatshield=false overrides tactical defaults.
	tacBareOut := filepath.Join(dir, "tac_bare.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{"gen", "mesh", "shotgun", "-preset", "tactical", "-saddle=false", "-heatshield=false", "-out", tacBareOut, "-json"}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("tactical bare run failed: %s", stderr.String())
	}
	var tacBare mshgResult
	if err := json.Unmarshal(stdout.Bytes(), &tacBare); err != nil {
		t.Fatalf("unmarshal tacBare: %v", err)
	}
	if tacBare.Saddle || tacBare.Heatshield {
		t.Fatalf("expected explicit false to override tactical defaults: %+v", tacBare)
	}
}

func TestMeshShotgunFinishesAndDeterminism(t *testing.T) {
	dir := t.TempDir()
	finishes := []string{"wood", "tactical", "weathered", "chrome", "scifi"}
	for _, fin := range finishes {
		outPath := filepath.Join(dir, "fin_"+fin+".glb")
		var stdout, stderr bytes.Buffer
		if code := Run([]string{"gen", "mesh", "shotgun", "-preset", "double", "-finish", fin, "-out", outPath}, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("finish %s failed: %s", fin, stderr.String())
		}
	}

	// Determinism: identical flags produce byte-identical GLBs.
	outA := filepath.Join(dir, "det_a.glb")
	outB := filepath.Join(dir, "det_b.glb")
	outC := filepath.Join(dir, "det_c.glb")
	for _, pair := range []struct {
		out  string
		seed string
	}{
		{outA, "99"},
		{outB, "99"},
		{outC, "100"},
	} {
		var stdout, stderr bytes.Buffer
		if code := Run([]string{"gen", "mesh", "shotgun", "-preset", "drum", "-shells", "6", "-seed", pair.seed, "-out", pair.out}, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("determinism run failed: %s", stderr.String())
		}
	}
	bytesA, err := os.ReadFile(outA)
	if err != nil {
		t.Fatal(err)
	}
	bytesB, err := os.ReadFile(outB)
	if err != nil {
		t.Fatal(err)
	}
	bytesC, err := os.ReadFile(outC)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(bytesA, bytesB) {
		t.Fatalf("identical seeds produced different GLB bytes")
	}
	if bytes.Equal(bytesA, bytesC) {
		t.Fatalf("different seeds produced identical GLB bytes despite loose shells")
	}
}

func TestMeshShotgunCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "shotgun"},
		{"gen", "mesh", "shotgun", "extra.glb", "-out", outPath},
		{"gen", "mesh", "shotgun", "-preset", "unknown", "-out", outPath},
		{"gen", "mesh", "shotgun", "-finish", "gold", "-out", outPath},
		{"gen", "mesh", "shotgun", "-scale", "0", "-out", outPath},
		{"gen", "mesh", "shotgun", "-scale", "-1.5", "-out", outPath},
		{"gen", "mesh", "shotgun", "-shells", "-1", "-out", outPath},
		{"gen", "mesh", "shotgun", "-shells", "13", "-out", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
