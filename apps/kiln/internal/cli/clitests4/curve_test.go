package clitests4

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassetgraph"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clidraw"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scatter/scenescatter"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestCurveCLIInlinePointsAndDeterminism(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "rope_a.glb")
	outB := filepath.Join(dir, "rope_b.glb")

	run := func(outPath string) clidraw.CurveResult {
		var out, errBuf bytes.Buffer
		code := cliassetgraph.Run([]string{
			"curve",
			"-points", "0,2,0;2,2.2,0.5;4,2,0",
			"-spline", "catmull-rom",
			"-profile", "circle",
			"-radius", "0.04",
			"-segments", "12",
			"-profile-segments", "10",
			"-sag", "0.35",
			"-taper", "0.6",
			"-twist", "180",
			"-uv-scale", "2",
			"-vertex-color-t",
			"-color", "#8b5a2b",
			"-o", outPath,
			"-json",
		}, bytes.NewReader(nil), &out, &errBuf)
		if code != clicore.ExitOK {
			t.Fatalf("curve exited %d: stderr=%s stdout=%s", code, errBuf.String(), out.String())
		}
		var doc clidraw.CurveResult
		if err := json.Unmarshal(out.Bytes(), &doc); err != nil {
			t.Fatalf("decode json: %v\n%s", err, out.String())
		}
		return doc
	}

	resA := run(outA)
	resB := run(outB)
	if !resA.OK || resA.Command != "curve" {
		t.Fatalf("unexpected envelope: %+v", resA.JSONResult)
	}
	if resA.Stats != resB.Stats {
		t.Fatalf("non-deterministic stats: %+v vs %+v", resA.Stats, resB.Stats)
	}
	if !resA.Stats.HasTangents || !resA.Stats.HasVertexColors || !resA.Stats.Caps {
		t.Fatalf("expected tangents, vertex colors and caps: %+v", resA.Stats)
	}
	bytesA, err := os.ReadFile(outA)
	if err != nil {
		t.Fatalf("read outA: %v", err)
	}
	bytesB, err := os.ReadFile(outB)
	if err != nil {
		t.Fatalf("read outB: %v", err)
	}
	if !bytes.Equal(bytesA, bytesB) {
		t.Fatalf("GLB outputs are not byte-identical")
	}
}

func TestCurveCLIYAMLSpecAndOverrides(t *testing.T) {
	dir := t.TempDir()
	yamlPath := filepath.Join(dir, "road.curve.yaml")
	outPath := filepath.Join(dir, "out", "road.glb")

	specYAML := `
name: mountain_road
spline: bezier
profile: custom
segments: 10
color: "#555555"
profilePoints:
  - [-1.5, -0.1]
  - [1.5, -0.1]
  - [1.4, 0.1]
  - [-1.4, 0.1]
points:
  - pos: [0, 0, 0]
    handleOut: [2, 0, 0]
  - pos: [5, 0.5, 3]
    tilt: 5
  - pos: [10, 0, 1]
`
	if err := os.WriteFile(yamlPath, []byte(specYAML), 0o644); err != nil {
		t.Fatalf("write yaml: %v", err)
	}

	var out, errBuf bytes.Buffer
	code := cliassetgraph.Run([]string{
		"curve", yamlPath,
		"-caps=false",
		"-uv-scale", "0.5",
		"-o", outPath,
		"-json",
	}, bytes.NewReader(nil), &out, &errBuf)
	if code != clicore.ExitOK {
		t.Fatalf("curve yaml exited %d: stderr=%s stdout=%s", code, errBuf.String(), out.String())
	}
	var doc clidraw.CurveResult
	if err := json.Unmarshal(out.Bytes(), &doc); err != nil {
		t.Fatalf("decode json: %v\n%s", err, out.String())
	}
	if !doc.OK || doc.Stats.Profile != "custom" || doc.Stats.Spline != "bezier" || doc.Stats.Caps {
		t.Fatalf("unexpected yaml curve result: %+v", doc)
	}
	if doc.Bytes == 0 || doc.Meshes != 1 {
		t.Fatalf("expected non-empty single-mesh GLB, got bytes=%d meshes=%d", doc.Bytes, doc.Meshes)
	}
}

func TestCurveCLIUsageErrors(t *testing.T) {
	cases := [][]string{
		{"curve", "-points", "0,0,0;1,0,0"},                  // missing -o
		{"curve", "-points", "0,0,0;1,0,0", "-o", "bad.obj"}, // non-.glb
		{"curve", "-o", "out.glb"},                           // missing points and yaml
		{"curve", "-points", "0,0,0", "-o", "out.glb"},       // < 2 points
		{"curve", "a.yaml", "b.yaml", "-o", "out.glb"},       // too many args
	}
	for _, args := range cases {
		var out, errBuf bytes.Buffer
		code := cliassetgraph.Run(args, bytes.NewReader(nil), &out, &errBuf)
		if code != clicore.ExitUsage {
			t.Errorf("args %v: expected ExitUsage (%d), got %d (stderr=%s)", args, clicore.ExitUsage, code, errBuf.String())
		}
	}
}

// TestCurveCLIPresetsAndMaterial sweeps every built-in pipe path and names the material, as kiln meshpipe did before it merged into kiln curve.
func TestCurveCLIPresetsAndMaterial(t *testing.T) {
	dir := t.TempDir()
	run := func(args ...string) clidraw.CurveResult {
		t.Helper()
		var out, errBuf bytes.Buffer
		if code := cliassetgraph.Run(append([]string{"curve"}, append(args, "-json")...), bytes.NewReader(nil), &out, &errBuf); code != clicore.ExitOK {
			t.Fatalf("curve %v exited %d: stderr=%s stdout=%s", args, code, errBuf.String(), out.String())
		}
		var doc clidraw.CurveResult
		if err := json.Unmarshal(out.Bytes(), &doc); err != nil {
			t.Fatalf("decode json: %v\n%s", err, out.String())
		}
		return doc
	}

	wantPoints := map[string]int{"l-bend": 3, "u-bend": 4, "s-curve": 4, "arch": 5, "coil": 17}
	for _, name := range scenescatter.CurvePresets {
		doc := run("-preset", name, "-radius", "0.1", "-segments", "8", "-o", filepath.Join(dir, name+".glb"))
		if doc.Stats.ControlPoints != wantPoints[name] || !(doc.Stats.ArcLength > 0) || !doc.Stats.Caps || doc.Stats.Triangles == 0 {
			t.Errorf("-preset %s: unexpected stats %+v", name, doc.Stats)
		}
	}
	// The L bend runs 1 m up and 1 m across, so its polyline is 2 m long.
	if doc := run("-preset", "l-bend", "-spline", "polyline", "-o", filepath.Join(dir, "l.glb")); math.Abs(doc.Stats.ArcLength-2) > 1e-6 {
		t.Errorf("polyline l-bend arc length = %v, want 2", doc.Stats.ArcLength)
	}

	outPath := filepath.Join(dir, "brass.glb")
	run("-preset", "coil", "-taper", "0.5", "-material", "brass_pipe", "-color", "#d97706", "-metallic", "0.35", "-roughness", "0.45", "-o", outPath)
	raw, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatal(err)
	}
	doc, err := gltf.Load(raw, nil)
	if err != nil {
		t.Fatalf("gltf.Load: %v", err)
	}
	if len(doc.Materials) != 1 {
		t.Fatalf("want one material, got %d", len(doc.Materials))
	}
	if m := doc.Materials[0]; m.Name != "brass_pipe" || math.Abs(float64(m.MetallicFactor)-0.35) > 1e-6 || math.Abs(float64(m.RoughnessFactor)-0.45) > 1e-6 {
		t.Errorf("material = %q metallic %v roughness %v, want brass_pipe 0.35 0.45", m.Name, m.MetallicFactor, m.RoughnessFactor)
	}

	for _, args := range [][]string{
		{"curve", "-preset", "spiral", "-o", filepath.Join(dir, "x.glb")},
		{"curve", "-preset", "l-bend", "-points", "0,0,0;1,0,0", "-o", filepath.Join(dir, "x.glb")},
		{"curve", "-preset", "l-bend", "-from-mesh", "m.glb", "-o", filepath.Join(dir, "x.glb")},
		{"curve", "-preset", "l-bend", "-metallic", "2", "-o", filepath.Join(dir, "x.glb")},
		{"curve", "-preset", "l-bend", "-deform", "m.glb", "-material", "m", "-o", filepath.Join(dir, "x.glb")},
	} {
		var out, errBuf bytes.Buffer
		if code := cliassetgraph.Run(args, bytes.NewReader(nil), &out, &errBuf); code == clicore.ExitOK {
			t.Errorf("args %v: expected failure, got exit 0", args)
		}
	}
}
