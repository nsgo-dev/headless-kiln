package meshdo

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestMeshDoorCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outPanel := filepath.Join(dir, "panel_ajar.glb")

	// JSON run with -open-angle and custom colors.
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "door",
		"-style", "panel",
		"-width", "1.2",
		"-height", "2.2",
		"-depth", "0.2",
		"-open-angle", "45",
		"-leaf-color", "#8a5a3a",
		"-frame-color", "#3d2b1f",
		"-hardware-color", "#d4b460",
		"-json",
		"-o", outPanel,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh door exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mdorResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outPanel ||
		doc.Style != "panel" || doc.OpenAngle != 45 || !doc.IncludeFrame ||
		doc.Submeshes != 3 || doc.Triangles <= 0 {
		t.Fatalf("unexpected doc: %+v", doc)
	}

	data, err := os.ReadFile(outPanel)
	if err != nil {
		t.Fatalf("read output glb: %v", err)
	}
	g, err := gltf.Load(data, nil)
	if err != nil {
		t.Fatalf("gltf.Load output failed: %v", err)
	}
	if len(g.Materials) != 3 {
		t.Fatalf("expected 3 materials (frame, door, hardware), got %d", len(g.Materials))
	}

	// Plain text run for sci-fi sliding blast door without frame.
	outSciFi := filepath.Join(dir, "scifi_leaf.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "door",
		"-style", "scifi",
		"-open-angle", "60",
		"-frame=false",
		"-hardware-color", "#00e5ff",
		"-o", outSciFi,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh door scifi exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outSciFi) ||
		!strings.Contains(stdout.String(), "style=scifi") ||
		!strings.Contains(stdout.String(), "frame=false") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshDoorCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "door"},
		{"gen", "mesh", "door", "extra.glb", "-o", outPath},
		{"gen", "mesh", "door", "-style", "revolving", "-o", outPath},
		{"gen", "mesh", "door", "-width", "0", "-o", outPath},
		{"gen", "mesh", "door", "-height", "-1", "-o", outPath},
		{"gen", "mesh", "door", "-depth", "0", "-o", outPath},
		{"gen", "mesh", "door", "-open-angle", "135", "-o", outPath},
		{"gen", "mesh", "door", "-open-angle", "-135", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}

	// Invalid hex color fails in author layer (ExitFailed).
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"gen", "mesh", "door", "-leaf-color", "not-a-color", "-o", outPath}, nil, &stdout, &stderr); code != ExitFailed {
		t.Fatalf("bad color: got exit %d, want ExitFailed (%d); stderr=%s", code, ExitFailed, stderr.String())
	}
}
