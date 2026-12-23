package meshcam

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestMeshCameraCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outSLR := filepath.Join(dir, "slr.glb")

	// JSON run for classic 35mm SLR camera.
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "camera",
		"-preset", "slr",
		"-scale", "1.2",
		"-lens-length", "1.4",
		"-lens-radius", "1.1",
		"-tilt", "10",
		"-segments", "24",
		"-body-color", "#1d1f23",
		"-leather-color", "#121315",
		"-chrome-color", "#d4d8de",
		"-glass-color", "#10243a",
		"-led-color", "#ee2424",
		"-seed", "7",
		"-json",
		"-o", outSLR,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh camera slr exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mcamResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outSLR ||
		doc.Preset != "slr" || doc.Tripod || doc.Submeshes != 5 ||
		doc.Vertices <= 0 || doc.Triangles <= 0 || !doc.HasEmissive {
		t.Fatalf("unexpected doc: %+v", doc)
	}

	data, err := os.ReadFile(outSLR)
	if err != nil {
		t.Fatalf("read output glb: %v", err)
	}
	g, err := gltf.Load(data, nil)
	if err != nil {
		t.Fatalf("gltf.Load failed: %v", err)
	}
	if len(g.Materials) != 5 {
		t.Fatalf("expected 5 materials in SLR GLB, got %d", len(g.Materials))
	}

	// Plain text run for Victorian bellows camera (defaults tripod=true).
	outBellows := filepath.Join(dir, "bellows.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "camera",
		"-preset", "bellows",
		"-o", outBellows,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh camera bellows exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outBellows) ||
		!strings.Contains(stdout.String(), "preset=bellows") ||
		!strings.Contains(stdout.String(), "tripod=true") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}

	// Explicit -tripod=false on cinema preset.
	outCinema := filepath.Join(dir, "cinema.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "camera",
		"-preset", "cinema",
		"-tripod=false",
		"-o", outCinema,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh camera cinema exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "tripod=false") {
		t.Fatalf("expected tripod=false in stdout: %q", stdout.String())
	}
}

func TestMeshCameraCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "camera"},
		{"gen", "mesh", "camera", "extra.glb", "-o", outPath},
		{"gen", "mesh", "camera", "-preset", "unknown", "-o", outPath},
		{"gen", "mesh", "camera", "-scale", "0", "-o", outPath},
		{"gen", "mesh", "camera", "-scale", "-1", "-o", outPath},
		{"gen", "mesh", "camera", "-lens-length", "0.1", "-o", outPath},
		{"gen", "mesh", "camera", "-lens-length", "4.0", "-o", outPath},
		{"gen", "mesh", "camera", "-lens-radius", "0.2", "-o", outPath},
		{"gen", "mesh", "camera", "-lens-radius", "2.5", "-o", outPath},
		{"gen", "mesh", "camera", "-tilt", "-65", "-o", outPath},
		{"gen", "mesh", "camera", "-tilt", "65", "-o", outPath},
		{"gen", "mesh", "camera", "-segments", "7", "-o", outPath},
		{"gen", "mesh", "camera", "-segments", "65", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}

	// Invalid hex color fails in author layer (ExitFailed).
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"gen", "mesh", "camera", "-body-color", "invalid", "-o", outPath}, nil, &stdout, &stderr); code != ExitFailed {
		t.Fatalf("bad body-color: got exit %d, want ExitFailed (%d); stderr=%s", code, ExitFailed, stderr.String())
	}
}
