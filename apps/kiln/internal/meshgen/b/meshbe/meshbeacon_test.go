package meshbe

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestMeshBeaconCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outSciFi := filepath.Join(dir, "waypoint.glb")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "beacon",
		"-style", "scifi",
		"-height", "3.5",
		"-radius", "0.8",
		"-active",
		"-beam",
		"-body-color", "#d0d8e0",
		"-trim-color", "#2b323b",
		"-glow-color", "#00e5ff",
		"-seed", "11",
		"-json",
		"-o", outSciFi,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh beacon exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mbcnResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outSciFi ||
		doc.Style != "scifi" || !doc.Active || !doc.Beam || doc.Materials != 4 ||
		doc.Vertices == 0 || doc.Triangles == 0 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if doc.BoundsMax[1] <= 3.5*2.0 {
		t.Fatalf("expected sky-marker beam above 7m, got %g", doc.BoundsMax[1])
	}

	data, err := os.ReadFile(outSciFi)
	if err != nil {
		t.Fatalf("read output glb: %v", err)
	}
	g, err := gltf.Load(data, nil)
	if err != nil {
		t.Fatalf("gltf.Load failed: %v", err)
	}
	if len(g.Materials) != 4 {
		t.Fatalf("expected 4 glTF materials, got %d", len(g.Materials))
	}

	// Plain-text runs for all remaining styles, including -active=false.
	for _, tc := range []struct {
		style  string
		active string
	}{
		{"radio", "true"},
		{"buoy", "true"},
		{"pylon", "false"},
		{"signal", "true"},
	} {
		out := filepath.Join(dir, tc.style+".glb")
		stdout.Reset()
		stderr.Reset()
		if code := Run([]string{
			"gen", "mesh", "beacon",
			"-style", tc.style,
			"-active=" + tc.active,
			"-o", out,
		}, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("gen mesh beacon %s exit %d, stderr=%s", tc.style, code, stderr.String())
		}
		if !strings.Contains(stdout.String(), out) || !strings.Contains(stdout.String(), "style="+tc.style) {
			t.Fatalf("unexpected plain stdout for %s: %q", tc.style, stdout.String())
		}
	}
}

func TestMeshBeaconCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "beacon"},
		{"gen", "mesh", "beacon", "extra.glb", "-o", outPath},
		{"gen", "mesh", "beacon", "-style", "obelisk", "-o", outPath},
		{"gen", "mesh", "beacon", "-height", "0", "-o", outPath},
		{"gen", "mesh", "beacon", "-height", "-2", "-o", outPath},
		{"gen", "mesh", "beacon", "-radius", "0", "-o", outPath},
		{"gen", "mesh", "beacon", "-radius", "-0.5", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}

	// Invalid hex color fails in author layer (ExitFailed).
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"gen", "mesh", "beacon", "-glow-color", "not-a-color", "-o", outPath}, nil, &stdout, &stderr); code != ExitFailed {
		t.Fatalf("bad color: got exit %d, want ExitFailed (%d); stderr=%s", code, ExitFailed, stderr.String())
	}
}
