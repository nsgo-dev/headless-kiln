package meshcr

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

func TestMeshCraneCLIEndToEnd(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "tower-crane.glb")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "crane",
		"-style", "tower",
		"-height", "15",
		"-reach", "12",
		"-yaw", "45",
		"-hook-drop", "3.5",
		"-frame-color", "#e0a51a",
		"-accent-color", "#8c8b85",
		"-seed", "7",
		"-json",
		"-o", outPath,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh crane exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mcrnResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outPath ||
		doc.Style != "tower" || math.Abs(doc.Height-15) > 1e-6 || math.Abs(doc.Reach-12) > 1e-6 ||
		math.Abs(doc.Yaw-45) > 1e-6 || math.Abs(doc.HookDrop-3.5) > 1e-6 ||
		doc.Seed != 7 || doc.Vertices == 0 || doc.Triangles == 0 || doc.Materials != 3 ||
		math.Abs(doc.BoundsMin[1]) > 1e-5 {
		t.Fatalf("unexpected json doc: %+v", doc)
	}

	data, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatalf("read output glb: %v", err)
	}
	gdoc, err := gltf.Load(data, nil)
	if err != nil {
		t.Fatalf("gltf.Load failed: %v", err)
	}
	if len(gdoc.Materials) != 3 {
		t.Fatalf("expected 3 materials in GLB, got %d", len(gdoc.Materials))
	}

	// Plain text runs across remaining styles with style-default dimensions.
	for _, style := range []string{"harbor", "gantry", "jib", "derrick"} {
		outStyle := filepath.Join(dir, style+".glb")
		stdout.Reset()
		stderr.Reset()
		if code := Run([]string{
			"gen", "mesh", "crane",
			"-style", style,
			"-o", outStyle,
		}, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("gen mesh crane %s exit %d, stderr=%s", style, code, stderr.String())
		}
		if !strings.Contains(stdout.String(), outStyle) || !strings.Contains(stdout.String(), style) {
			t.Fatalf("unexpected plain stdout for %s: %q", style, stdout.String())
		}
	}
}

func TestMeshCraneCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "crane"},
		{"gen", "mesh", "crane", "extra.glb", "-o", outPath},
		{"gen", "mesh", "crane", "-style", "bogus", "-o", outPath},
		{"gen", "mesh", "crane", "-height", "0", "-o", outPath},
		{"gen", "mesh", "crane", "-height", "-5", "-o", outPath},
		{"gen", "mesh", "crane", "-reach", "0", "-o", outPath},
		{"gen", "mesh", "crane", "-reach", "-2", "-o", outPath},
		{"gen", "mesh", "crane", "-hook-drop", "-1", "-o", outPath},
		{"gen", "mesh", "crane", "-frame-color", "bad", "-o", outPath},
		{"gen", "mesh", "crane", "-accent-color", "#12345z", "-o", outPath},
	}
	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want %d (stderr=%s)", args, code, ExitUsage, stderr.String())
		}
	}
}
