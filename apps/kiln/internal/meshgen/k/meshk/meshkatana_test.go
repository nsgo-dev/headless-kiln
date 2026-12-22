package meshk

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

func TestMeshKatanaPresetsAndValidity(t *testing.T) {
	dir := t.TempDir()
	presets := []string{"katana", "daisho", "nodachi", "tanto", "cyber", "naginata"}
	spansX := make(map[string]float64, len(presets))

	for _, preset := range presets {
		outPath := filepath.Join(dir, preset+".glb")
		var stdout, stderr bytes.Buffer
		code := Run([]string{
			"gen", "mesh", "katana",
			"-preset", preset,
			"-seed", "42",
			"-json",
			"-out", outPath,
		}, nil, &stdout, &stderr)
		if code != ExitOK {
			t.Fatalf("preset %s: exit %d, stderr=%s stdout=%s", preset, code, stderr.String(), stdout.String())
		}

		var doc mktnKatanaResult
		if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
			t.Fatalf("preset %s: unmarshal json: %v\n%s", preset, err, stdout.String())
		}
		if !doc.OK || doc.Command != "gen" || doc.Output != outPath || doc.Preset != preset {
			t.Fatalf("preset %s: unexpected header doc=%+v", preset, doc)
		}
		if doc.Vertices <= 0 || doc.Triangles <= 0 || doc.Submeshes < 4 || doc.Bytes <= 0 {
			t.Fatalf("preset %s: invalid mesh stats verts=%d tris=%d submeshes=%d bytes=%d",
				preset, doc.Vertices, doc.Triangles, doc.Submeshes, doc.Bytes)
		}
		if math.Abs(doc.BoundsMin[1]) > 1e-4 {
			t.Fatalf("preset %s: expected grounded on y=0, got boundsMin[1]=%v", preset, doc.BoundsMin[1])
		}
		if doc.BoundsMax[0] <= doc.BoundsMin[0] || doc.BoundsMax[1] <= doc.BoundsMin[1] || doc.BoundsMax[2] <= doc.BoundsMin[2] {
			t.Fatalf("preset %s: degenerate bounds min=%v max=%v", preset, doc.BoundsMin, doc.BoundsMax)
		}
		spansX[preset] = doc.BoundsMax[0] - doc.BoundsMin[0]

		if preset == "daisho" && !doc.Stand {
			t.Fatalf("daisho preset should default to stand=true")
		}
		if preset == "cyber" && (doc.Tsuba != "tactical" || doc.Wrap != "cyber") {
			t.Fatalf("cyber preset should default to tsuba=tactical and wrap=cyber, got tsuba=%q wrap=%q", doc.Tsuba, doc.Wrap)
		}

		data, err := os.ReadFile(outPath)
		if err != nil {
			t.Fatalf("preset %s: read glb: %v", preset, err)
		}
		g, err := gltf.Load(data, nil)
		if err != nil {
			t.Fatalf("preset %s: gltf.Load failed: %v", preset, err)
		}
		if len(g.Materials) != doc.Submeshes {
			t.Fatalf("preset %s: glTF materials=%d, want %d", preset, len(g.Materials), doc.Submeshes)
		}

		// Verify mesh buffers directly via mktnBuildScene.
		built, _, err := mktnBuildScene(mktnOptions{
			Preset: doc.Preset,
			Scale:  doc.Scale,
			Curve:  doc.Curve,
			Saya:   doc.Saya,
			Stand:  doc.Stand,
			Tsuba:  doc.Tsuba,
			Wrap:   doc.Wrap,
			Seed:   doc.Seed,
		})
		if err != nil {
			t.Fatalf("preset %s: mktnBuildScene: %v", preset, err)
		}
		for _, part := range built.Drawables[0].Parts {
			m := part.Mesh
			if len(m.Positions) == 0 || len(m.Positions) != len(m.Normals) || len(m.Positions) != len(m.UVs) {
				t.Fatalf("preset %s part %s: mismatched attribute lengths pos=%d norm=%d uv=%d",
					preset, part.Material.Name, len(m.Positions), len(m.Normals), len(m.UVs))
			}
			if len(m.Indices) == 0 || len(m.Indices)%3 != 0 {
				t.Fatalf("preset %s part %s: invalid index count %d", preset, part.Material.Name, len(m.Indices))
			}
			for _, idx := range m.Indices {
				if int(idx) >= len(m.Positions) {
					t.Fatalf("preset %s part %s: index %d out of range %d", preset, part.Material.Name, idx, len(m.Positions))
				}
			}
			for _, p := range m.Positions {
				if !mktnIsFinite(float64(p.X)) || !mktnIsFinite(float64(p.Y)) || !mktnIsFinite(float64(p.Z)) {
					t.Fatalf("preset %s part %s: non-finite position %v", preset, part.Material.Name, p)
				}
			}
			for _, n := range m.Normals {
				nl := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
				if !mktnIsFinite(nl) || math.Abs(nl-1.0) > 1e-3 {
					t.Fatalf("preset %s part %s: non-unit normal %v (len=%v)", preset, part.Material.Name, n, nl)
				}
			}
		}
	}

	if spansX["nodachi"] <= spansX["katana"] {
		t.Fatalf("expected nodachi span (%v) > katana span (%v)", spansX["nodachi"], spansX["katana"])
	}
	if spansX["tanto"] >= spansX["katana"] {
		t.Fatalf("expected tanto span (%v) < katana span (%v)", spansX["tanto"], spansX["katana"])
	}
	if spansX["naginata"] <= spansX["katana"] {
		t.Fatalf("expected naginata span (%v) > katana span (%v)", spansX["naginata"], spansX["katana"])
	}
}

func TestMeshKatanaFlagsAndDeterminism(t *testing.T) {
	dir := t.TempDir()

	// Determinism check: identical inputs produce byte-identical GLBs.
	outA := filepath.Join(dir, "det_a.glb")
	outB := filepath.Join(dir, "det_b.glb")
	for _, out := range []string{outA, outB} {
		var stdout, stderr bytes.Buffer
		if code := Run([]string{
			"gen", "mesh", "katana", "-preset", "katana", "-tsuba", "floral", "-wrap", "crimson",
			"-curve", "1.4", "-scale", "1.2", "-stand", "-seed", "99", "-out", out,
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
	if !bytes.Equal(bytesA, bytesB) {
		t.Fatalf("expected byte-identical deterministic GLBs, got len %d vs %d", len(bytesA), len(bytesB))
	}

	// Scale check.
	_, rep1, err := mktnBuildScene(mktnOptions{Preset: "katana", Scale: 1.0, Curve: 1.0, Saya: false, Stand: false, Tsuba: "round", Wrap: "black", Seed: 1})
	if err != nil {
		t.Fatalf("scale 1: %v", err)
	}
	_, rep2, err := mktnBuildScene(mktnOptions{Preset: "katana", Scale: 2.0, Curve: 1.0, Saya: false, Stand: false, Tsuba: "round", Wrap: "black", Seed: 1})
	if err != nil {
		t.Fatalf("scale 2: %v", err)
	}
	span1 := rep1.BoundsMax[0] - rep1.BoundsMin[0]
	span2 := rep2.BoundsMax[0] - rep2.BoundsMin[0]
	if math.Abs(span2-span1*2.0) > 1e-4 {
		t.Fatalf("expected 2x scale span=%v, got %v", span1*2.0, span2)
	}

	// Saya toggle check.
	_, repWithSaya, err := mktnBuildScene(mktnOptions{Preset: "katana", Scale: 1.0, Curve: 1.0, Saya: true, Stand: false, Tsuba: "round", Wrap: "black", Seed: 1})
	if err != nil {
		t.Fatalf("with saya: %v", err)
	}
	if repWithSaya.Triangles <= rep1.Triangles {
		t.Fatalf("expected -saya=true tris (%d) > -saya=false tris (%d)", repWithSaya.Triangles, rep1.Triangles)
	}

	// Stand toggle check.
	_, repWithStand, err := mktnBuildScene(mktnOptions{Preset: "katana", Scale: 1.0, Curve: 1.0, Saya: true, Stand: true, Tsuba: "round", Wrap: "black", Seed: 1})
	if err != nil {
		t.Fatalf("with stand: %v", err)
	}
	if repWithStand.Triangles <= repWithSaya.Triangles {
		t.Fatalf("expected -stand=true tris (%d) > -stand=false tris (%d)", repWithStand.Triangles, repWithSaya.Triangles)
	}

	// Curve factor check: higher curve increases Y extent on drawn katana.
	_, repFlat, err := mktnBuildScene(mktnOptions{Preset: "katana", Scale: 1.0, Curve: 0.0, Saya: false, Stand: false, Tsuba: "round", Wrap: "black", Seed: 1})
	if err != nil {
		t.Fatalf("curve 0: %v", err)
	}
	_, repCurved, err := mktnBuildScene(mktnOptions{Preset: "katana", Scale: 1.0, Curve: 2.0, Saya: false, Stand: false, Tsuba: "round", Wrap: "black", Seed: 1})
	if err != nil {
		t.Fatalf("curve 2: %v", err)
	}
	if repCurved.BoundsMax[1] <= repFlat.BoundsMax[1] {
		t.Fatalf("expected curved Y max (%v) > flat Y max (%v)", repCurved.BoundsMax[1], repFlat.BoundsMax[1])
	}

	// All tsuba and wrap options succeed.
	for _, tsuba := range []string{"round", "square", "floral", "tactical"} {
		for _, wrap := range []string{"black", "crimson", "indigo", "white", "cyber"} {
			_, rep, err := mktnBuildScene(mktnOptions{
				Preset: "katana", Scale: 1.0, Curve: 1.0, Saya: true, Stand: false, Tsuba: tsuba, Wrap: wrap, Seed: 3,
			})
			if err != nil || rep.Triangles == 0 {
				t.Fatalf("tsuba=%s wrap=%s failed: err=%v tris=%d", tsuba, wrap, err, rep.Triangles)
			}
		}
	}

	// Plain text CLI output check.
	plainOut := filepath.Join(dir, "plain.glb")
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"gen", "mesh", "katana", "-preset", "tanto", "-saya=true", "-out", plainOut}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("plain run exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), plainOut) || !strings.Contains(stdout.String(), "preset=tanto") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshKatanaCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "katana"},
		{"gen", "mesh", "katana", "extra.glb", "-out", outPath},
		{"gen", "mesh", "katana", "-preset", "lightsaber", "-out", outPath},
		{"gen", "mesh", "katana", "-scale", "0", "-out", outPath},
		{"gen", "mesh", "katana", "-scale", "-1.5", "-out", outPath},
		{"gen", "mesh", "katana", "-curve", "-0.1", "-out", outPath},
		{"gen", "mesh", "katana", "-curve", "2.5", "-out", outPath},
		{"gen", "mesh", "katana", "-tsuba", "spiked", "-out", outPath},
		{"gen", "mesh", "katana", "-wrap", "neonpink", "-out", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
