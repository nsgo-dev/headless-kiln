package clitests4

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
)

func TestRenderStudioPresetHDRIAndCompositor(t *testing.T) {
	scenePath := filepath.Join("..", "..", "examples", "pelican", "pelican.scene.yaml")
	dir := t.TempDir()

	// Baseline render without new flags.
	baseOut := filepath.Join(dir, "base.png")
	code, stdout, stderr := clitest1.RunCapture(t, "render", "-device", "cpu", "-size", "32x24", "-json", "-o", baseOut, scenePath)
	if code != 0 {
		t.Fatalf("baseline render failed (%d): %s", code, stderr)
	}
	var baseDoc climesh.RenderResult
	if err := json.Unmarshal([]byte(stdout), &baseDoc); err != nil {
		t.Fatalf("unmarshal baseline: %v", err)
	}

	// Render with -studio-preset rembrandt -studio-rotate 45 -look punchy and compositor flags.
	cubePath := filepath.Join(dir, "warm.cube")
	const warmCube = `TITLE "Warm"
LUT_3D_SIZE 2
0.0 0.0 0.0
1.0 0.0 0.0
0.0 0.95 0.0
1.0 0.95 0.0
0.0 0.0 0.85
1.0 0.0 0.85
0.0 0.95 0.85
1.0 0.95 0.85
`
	if err := os.WriteFile(cubePath, []byte(warmCube), 0o600); err != nil {
		t.Fatalf("write cube: %v", err)
	}

	compOut := filepath.Join(dir, "comp.png")
	code, stdout, stderr = clitest1.RunCapture(t, "render",
		"-device", "cpu",
		"-size", "32x24",
		"-studio-preset", "rembrandt",
		"-studio-rotate", "45",
		"-look", "punchy",
		"-bloom", "0.4",
		"-bloom-threshold", "0.7",
		"-bloom-radius", "4",
		"-vignette", "0.35",
		"-lift", "1.05,1.0,0.95",
		"-gain", "1.05,1.0,0.95",
		"-saturation", "1.15",
		"-sharpen", "0.3",
		"-chromatic-aberration", "1.0",
		"-lut", cubePath,
		"-json",
		"-o", compOut,
		scenePath,
	)
	if code != 0 {
		t.Fatalf("compositor render failed (%d): %s", code, stderr)
	}
	var compDoc climesh.RenderResult
	if err := json.Unmarshal([]byte(stdout), &compDoc); err != nil {
		t.Fatalf("unmarshal compositor: %v", err)
	}
	if compDoc.Look != "punchy" {
		t.Fatalf("compDoc.Look = %q, want punchy", compDoc.Look)
	}
	if compDoc.PixelSHA256 == "" || compDoc.PixelSHA256 == baseDoc.PixelSHA256 {
		t.Fatalf("expected compositor+studio render hash to differ from baseline: both %q", compDoc.PixelSHA256)
	}

	// Render with -hdri, -hdri-rotate, -hdri-strength.
	hdr, err := render3d.NewHDRImage(32, 16)
	if err != nil {
		t.Fatalf("NewHDRImage: %v", err)
	}
	for i := range hdr.RGB {
		hdr.RGB[i] = [3]float32{1.2, 1.0, 0.8}
	}
	var hdrBuf bytes.Buffer
	if err := render3d.EncodeHDR(&hdrBuf, hdr); err != nil {
		t.Fatalf("EncodeHDR: %v", err)
	}
	hdrPath := filepath.Join(dir, "env.hdr")
	if err := os.WriteFile(hdrPath, hdrBuf.Bytes(), 0o600); err != nil {
		t.Fatalf("write hdr: %v", err)
	}
	hdriOut := filepath.Join(dir, "hdri.png")
	code, _, stderr = clitest1.RunCapture(t, "render",
		"-device", "cpu",
		"-size", "32x24",
		"-hdri", hdrPath,
		"-hdri-rotate", "90",
		"-hdri-strength", "1.4",
		"-o", hdriOut,
		scenePath,
	)
	if code != 0 {
		t.Fatalf("hdri render failed (%d): %s", code, stderr)
	}
}

func TestRenderCompositorFlagValidation(t *testing.T) {
	scenePath := filepath.Join("..", "..", "examples", "pelican", "pelican.scene.yaml")
	cases := []struct {
		name string
		args []string
	}{
		{"studio-rotate without studio", []string{"render", "-studio-rotate", "45", scenePath}},
		{"invalid studio-preset", []string{"render", "-studio-preset", "neon", scenePath}},
		{"hdri-rotate without hdri", []string{"render", "-hdri-rotate", "90", scenePath}},
		{"hdri-strength without hdri", []string{"render", "-hdri-strength", "1.5", scenePath}},
		{"bloom-threshold without bloom", []string{"render", "-bloom-threshold", "0.5", scenePath}},
		{"bloom-radius without bloom", []string{"render", "-bloom-radius", "8", scenePath}},
		{"invalid look", []string{"render", "-look", "vivid", scenePath}},
		{"vignette out of range", []string{"render", "-vignette", "1.5", scenePath}},
		{"sharpen out of range", []string{"render", "-sharpen", "-0.1", scenePath}},
		{"bad lift", []string{"render", "-lift", "1,2", scenePath}},
		{"compositor with hdr format", []string{"render", "-format", "hdr", "-look", "punchy", scenePath}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			code, _, _ := clitest1.RunCapture(t, tc.args...)
			if code == 0 {
				t.Fatalf("expected non-zero exit code for %s", tc.name)
			}
		})
	}
}
