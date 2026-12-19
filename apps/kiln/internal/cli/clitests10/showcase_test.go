package clitests10

import (
	"bytes"
	"encoding/json"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clirestored"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
)

func TestShowcaseRenderAndDeterminism(t *testing.T) {
	scenePath := filepath.Join("..", "..", "examples", "pelican", "pelican.scene.yaml")
	dir := t.TempDir()

	out1 := filepath.Join(dir, "showcase1.png")
	code, stdout1, stderr1 := clitest1.RunCapture(t, "showcase",
		"-device", "cpu",
		"-size", "320x180",
		"-title", "PELICAN HERO",
		"-studio-preset", "3-point",
		"-look", "punchy",
		"-json",
		"-o", out1,
		scenePath,
	)
	if code != clicore.ExitOK {
		t.Fatalf("showcase run 1 failed (%d): %s", code, stderr1)
	}
	var doc1 clirestored.ShowcaseResult
	if err := json.Unmarshal([]byte(stdout1), &doc1); err != nil {
		t.Fatalf("unmarshal showcase json: %v\n%s", err, stdout1)
	}
	if !doc1.OK {
		t.Fatalf("expected ok=true, got %+v", doc1)
	}
	if doc1.Command != "showcase" {
		t.Errorf("command = %q, want showcase", doc1.Command)
	}
	if doc1.Output != out1 {
		t.Errorf("output = %q, want %q", doc1.Output, out1)
	}
	if doc1.Width != 320 || doc1.Height != 180 {
		t.Errorf("dimensions = %dx%d, want 320x180", doc1.Width, doc1.Height)
	}
	if doc1.PixelHash == "" {
		t.Error("expected non-empty pixelHash")
	}
	if doc1.Title != "PELICAN HERO" || doc1.StudioPreset != "3-point" || doc1.Look != "punchy" {
		t.Errorf("unexpected metadata: title=%q preset=%q look=%q", doc1.Title, doc1.StudioPreset, doc1.Look)
	}
	if doc1.Stats.Triangles <= 0 || doc1.Stats.Vertices <= 0 || doc1.Stats.Materials <= 0 || doc1.Stats.DrawCalls <= 0 {
		t.Errorf("expected positive asset stats, got %+v", doc1.Stats)
	}
	if doc1.Stats.ACMR <= 0 {
		t.Errorf("expected positive ACMR, got %v", doc1.Stats.ACMR)
	}
	if doc1.Stats.Bounds == nil || (doc1.Stats.BoundsSize[0] <= 0 && doc1.Stats.BoundsSize[1] <= 0 && doc1.Stats.BoundsSize[2] <= 0) {
		t.Errorf("expected non-empty bounds, got %+v / %v", doc1.Stats.Bounds, doc1.Stats.BoundsSize)
	}
	if doc1.Stats.TexelDensity == nil {
		t.Error("expected texelDensity stats for default texel-density panel")
	}

	// Verify PNG dimensions and non-blank content.
	raw1, err := os.ReadFile(out1)
	if err != nil {
		t.Fatalf("read showcase png: %v", err)
	}
	img1, err := png.Decode(bytes.NewReader(raw1))
	if err != nil {
		t.Fatalf("decode showcase png: %v", err)
	}
	if img1.Bounds().Dx() != 320 || img1.Bounds().Dy() != 180 {
		t.Fatalf("png size = %v, want 320x180", img1.Bounds().Size())
	}

	// Second run must be bit-exact deterministic on -device cpu.
	out2 := filepath.Join(dir, "showcase2.png")
	code, stdout2, stderr2 := clitest1.RunCapture(t, "showcase",
		"-device", "cpu",
		"-size", "320x180",
		"-title", "PELICAN HERO",
		"-studio-preset", "3-point",
		"-look", "punchy",
		"-json",
		"-o", out2,
		scenePath,
	)
	if code != clicore.ExitOK {
		t.Fatalf("showcase run 2 failed (%d): %s", code, stderr2)
	}
	var doc2 clirestored.ShowcaseResult
	if err := json.Unmarshal([]byte(stdout2), &doc2); err != nil {
		t.Fatalf("unmarshal showcase run 2: %v", err)
	}
	if doc1.PixelHash != doc2.PixelHash {
		t.Errorf("non-deterministic pixelHash: %s != %s", doc1.PixelHash, doc2.PixelHash)
	}
	raw2, err := os.ReadFile(out2)
	if err != nil {
		t.Fatalf("read showcase2 png: %v", err)
	}
	if !bytes.Equal(raw1, raw2) {
		t.Error("expected identical PNG bytes across two CPU runs")
	}
}

func TestShowcaseUVPanelAndMatcapOptions(t *testing.T) {
	scenePath := filepath.Join("..", "..", "examples", "pelican", "pelican.scene.yaml")
	dir := t.TempDir()

	outA := filepath.Join(dir, "default.png")
	code, stdoutA, stderrA := clitest1.RunCapture(t, "showcase",
		"-device", "cpu",
		"-size", "320x180",
		"-json",
		"-o", outA,
		scenePath,
	)
	if code != clicore.ExitOK {
		t.Fatalf("default showcase failed (%d): %s", code, stderrA)
	}
	var docA clirestored.ShowcaseResult
	if err := json.Unmarshal([]byte(stdoutA), &docA); err != nil {
		t.Fatalf("unmarshal default showcase: %v", err)
	}

	outB := filepath.Join(dir, "uv-clay.png")
	code, stdoutB, stderrB := clitest1.RunCapture(t, "showcase",
		"-device", "cpu",
		"-size", "320x180",
		"-studio-preset", "rembrandt",
		"-matcap", "clay",
		"-uv-panel", "uv",
		"-json",
		"-o", outB,
		scenePath,
	)
	if code != clicore.ExitOK {
		t.Fatalf("uv-clay showcase failed (%d): %s", code, stderrB)
	}
	var docB clirestored.ShowcaseResult
	if err := json.Unmarshal([]byte(stdoutB), &docB); err != nil {
		t.Fatalf("unmarshal uv-clay showcase: %v", err)
	}
	if docB.StudioPreset != "rembrandt" || docB.Matcap != "clay" || docB.UVPanel != "uv" {
		t.Errorf("unexpected options: preset=%q matcap=%q uvPanel=%q", docB.StudioPreset, docB.Matcap, docB.UVPanel)
	}
	if docB.Stats.TexelDensity != nil {
		t.Error("expected nil texelDensity when -uv-panel uv is selected")
	}
	if docA.PixelHash == docB.PixelHash {
		t.Error("expected different pixelHash for rembrandt+clay+uv vs default showcase")
	}
}

func TestShowcaseValidation(t *testing.T) {
	scenePath := filepath.Join("..", "..", "examples", "pelican", "pelican.scene.yaml")
	cases := []struct {
		name string
		args []string
	}{
		{"missing arg", []string{"showcase"}},
		{"too small size", []string{"showcase", "-size", "100x60", scenePath}},
		{"invalid studio preset", []string{"showcase", "-studio-preset", "neon", scenePath}},
		{"invalid look", []string{"showcase", "-look", "vivid", scenePath}},
		{"invalid uv-panel", []string{"showcase", "-uv-panel", "checker", scenePath}},
		{"invalid shadow opacity", []string{"showcase", "-shadow-catcher-opacity", "0", scenePath}},
		{"invalid target td", []string{"showcase", "-target-texel-density", "-10", scenePath}},
		{"invalid bg-color", []string{"showcase", "-bg-color", "slate", scenePath}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			code, _, _ := clitest1.RunCapture(t, tc.args...)
			if code != clicore.ExitUsage {
				t.Errorf("%s: exit code = %d, want %d", tc.name, code, clicore.ExitUsage)
			}
		})
	}
}
