package meshla

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestMeshLaunchsiteCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outOrbital := filepath.Join(dir, "orbital.glb")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"meshlaunchsite",
		"-preset", "orbital",
		"-pad-radius", "16",
		"-tower-height", "30",
		"-swing-arms", "4",
		"-masts", "4",
		"-door-open", "0.5",
		"-segments", "16",
		"-seed", "7",
		"-concrete-color", "#8a8d91",
		"-steel-color", "#b83a2b",
		"-tank-color", "#e6e9ec",
		"-warning-color", "#e8a820",
		"-glow-color", "#38d8ff",
		"-json",
		"-o", outOrbital,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshlaunchsite orbital exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mlchResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "meshlaunchsite" || doc.Output != outOrbital ||
		doc.Preset != "orbital" || doc.SwingArms != 4 || doc.Masts != 4 ||
		doc.Submeshes != 5 || doc.Vertices <= 0 || doc.Triangles <= 0 {
		t.Fatalf("unexpected doc: %+v", doc)
	}

	data, err := os.ReadFile(outOrbital)
	if err != nil {
		t.Fatalf("read output glb: %v", err)
	}
	g, err := gltf.Load(data, nil)
	if err != nil {
		t.Fatalf("gltf.Load failed: %v", err)
	}
	if len(g.Materials) != 5 {
		t.Fatalf("expected 5 materials in GLB, got %d", len(g.Materials))
	}

	// Plain text run for silo preset.
	outSilo := filepath.Join(dir, "silo.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"meshlaunchsite",
		"-preset", "silo",
		"-door-open", "0.75",
		"-o", outSilo,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshlaunchsite silo exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outSilo) || !strings.Contains(stdout.String(), "preset=silo") || !strings.Contains(stdout.String(), "doorOpen=0.75") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshLaunchsiteCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"meshlaunchsite"},
		{"meshlaunchsite", "extra.glb", "-o", outPath},
		{"meshlaunchsite", "-preset", "unknown", "-o", outPath},
		{"meshlaunchsite", "-pad-radius", "0", "-o", outPath},
		{"meshlaunchsite", "-tower-height", "-2", "-o", outPath},
		{"meshlaunchsite", "-swing-arms", "13", "-o", outPath},
		{"meshlaunchsite", "-masts", "-1", "-o", outPath},
		{"meshlaunchsite", "-door-open", "1.5", "-o", outPath},
		{"meshlaunchsite", "-segments", "7", "-o", outPath},
		{"meshlaunchsite", "-segments", "65", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}

	var stdout, stderr bytes.Buffer
	if code := Run([]string{"meshlaunchsite", "-glow-color", "cyan", "-o", outPath}, nil, &stdout, &stderr); code != ExitFailed {
		t.Fatalf("bad glow-color: got exit %d, want ExitFailed (%d); stderr=%s", code, ExitFailed, stderr.String())
	}
}
