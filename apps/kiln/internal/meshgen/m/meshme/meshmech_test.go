package meshme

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

func TestMeshMechCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outAssault := filepath.Join(dir, "assault.glb")

	// JSON run for assault battle-mech with custom pose and colors.
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "mech",
		"-preset", "assault",
		"-height", "5.5",
		"-torso-width", "1.15",
		"-leg-length", "1.1",
		"-arm-length", "1.05",
		"-torso-yaw", "25",
		"-weapon-scale", "1.2",
		"-segments", "20",
		"-armor-color", "#4c5c46",
		"-frame-color", "#2b3035",
		"-visor-color", "#ff9922",
		"-accent-color", "#c03a28",
		"-seed", "7",
		"-json",
		"-o", outAssault,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh mech assault exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mmchResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outAssault ||
		doc.Preset != "assault" || doc.Segments != 20 ||
		doc.Submeshes != 4 || doc.Vertices <= 0 || doc.Triangles <= 0 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if math.Abs(doc.BoundsMin[1]) > 1e-4 {
		t.Fatalf("expected grounded mech at Y=0: boundsMin=%v", doc.BoundsMin)
	}

	data, err := os.ReadFile(outAssault)
	if err != nil {
		t.Fatalf("read output glb: %v", err)
	}
	g, err := gltf.Load(data, nil)
	if err != nil {
		t.Fatalf("gltf.Load failed: %v", err)
	}
	if len(g.Materials) != 4 {
		t.Fatalf("expected 4 materials in GLB, got %d", len(g.Materials))
	}

	// Plain text run for spider walker.
	outSpider := filepath.Join(dir, "spider.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "mech",
		"-preset", "spider",
		"-torso-yaw", "-30",
		"-o", outSpider,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh mech spider exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outSpider) || !strings.Contains(stdout.String(), "preset=spider") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshMechCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "mech"},
		{"gen", "mesh", "mech", "extra.glb", "-o", outPath},
		{"gen", "mesh", "mech", "-preset", "unknown", "-o", outPath},
		{"gen", "mesh", "mech", "-height", "-1", "-o", outPath},
		{"gen", "mesh", "mech", "-torso-width", "0.2", "-o", outPath},
		{"gen", "mesh", "mech", "-leg-length", "3.0", "-o", outPath},
		{"gen", "mesh", "mech", "-arm-length", "0.1", "-o", outPath},
		{"gen", "mesh", "mech", "-weapon-scale", "0.1", "-o", outPath},
		{"gen", "mesh", "mech", "-segments", "7", "-o", outPath},
		{"gen", "mesh", "mech", "-segments", "49", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}

	// Invalid hex color fails in author layer (ExitFailed).
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"gen", "mesh", "mech", "-armor-color", "invalid", "-o", outPath}, nil, &stdout, &stderr); code != ExitFailed {
		t.Fatalf("bad armor-color: got exit %d, want ExitFailed (%d); stderr=%s", code, ExitFailed, stderr.String())
	}
}
