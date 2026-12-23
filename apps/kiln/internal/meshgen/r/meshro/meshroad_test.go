package meshro

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestMeshRoadCLIOperations(t *testing.T) {
	dir := t.TempDir()

	// 1. JSON run with bridge preset, camber, custom colors, and curbs enabled.
	outBridge := filepath.Join(dir, "bridge.glb")
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "road",
		"-preset", "bridge",
		"-width", "7.5",
		"-thickness", "0.4",
		"-camber", "0.1",
		"-steps", "10",
		"-uv-tile-v", "0.2",
		"-surface-color", "#2d3035",
		"-curb-color", "#b0aca4",
		"-json",
		"-o", outBridge,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh road bridge exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mrodResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outBridge ||
		doc.Preset != "bridge" || doc.Width != 7.5 || doc.Submeshes != 2 ||
		!doc.Curbs || doc.Closed || doc.ArcLength <= 0 || doc.Triangles == 0 {
		t.Fatalf("unexpected bridge doc: %+v", doc)
	}

	data, err := os.ReadFile(outBridge)
	if err != nil {
		t.Fatalf("read bridge glb: %v", err)
	}
	g, err := gltf.Load(data, nil)
	if err != nil {
		t.Fatalf("gltf.Load bridge failed: %v", err)
	}
	if len(g.Materials) != 2 || g.Materials[0].Name != "road" || g.Materials[1].Name != "curb" {
		t.Fatalf("unexpected glTF materials: %+v", g.Materials)
	}

	// 2. Custom -points with -closed and -curbs=false in plain text mode.
	outCustom := filepath.Join(dir, "track.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "road",
		"-points", "0,0,0; 15,0,0; 15,0,15; 0,0,15",
		"-closed",
		"-curbs=false",
		"-steps", "6",
		"-o", outCustom,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh road custom exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outCustom) ||
		!strings.Contains(stdout.String(), "preset=custom") ||
		!strings.Contains(stdout.String(), "submeshes=1") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}

	data2, err := os.ReadFile(outCustom)
	if err != nil {
		t.Fatalf("read custom glb: %v", err)
	}
	g2, err := gltf.Load(data2, nil)
	if err != nil {
		t.Fatalf("gltf.Load custom failed: %v", err)
	}
	if len(g2.Materials) != 1 || g2.Materials[0].Name != "road" {
		t.Fatalf("expected 1 road material without curbs, got %+v", g2.Materials)
	}
}

func TestMeshRoadCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "road"},
		{"gen", "mesh", "road", "extra.glb", "-o", outPath},
		{"gen", "mesh", "road", "-preset", "highway", "-o", outPath},
		{"gen", "mesh", "road", "-width", "0", "-o", outPath},
		{"gen", "mesh", "road", "-thickness", "-0.1", "-o", outPath},
		{"gen", "mesh", "road", "-camber", "0.8", "-o", outPath},
		{"gen", "mesh", "road", "-steps", "0", "-o", outPath},
		{"gen", "mesh", "road", "-steps", "65", "-o", outPath},
		{"gen", "mesh", "road", "-uv-tile-v", "0", "-o", outPath},
		{"gen", "mesh", "road", "-points", "0,0,0", "-o", outPath},
		{"gen", "mesh", "road", "-points", "0,0,0;10,0,0", "-closed", "-o", outPath},
		{"gen", "mesh", "road", "-points", "0,0;10,0,0", "-o", outPath},
		{"gen", "mesh", "road", "-points", "0,0,abc;10,0,0", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}

	// Invalid hex color fails in author layer (ExitFailed).
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"gen", "mesh", "road", "-surface-color", "not-a-color", "-o", outPath}, nil, &stdout, &stderr); code != ExitFailed {
		t.Fatalf("bad color: got exit %d, want ExitFailed (%d); stderr=%s", code, ExitFailed, stderr.String())
	}
}
