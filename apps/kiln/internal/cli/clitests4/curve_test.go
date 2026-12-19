package clitests4

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassetgraph"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clidraw"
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
