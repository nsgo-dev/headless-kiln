package clitests11

import (
	"bytes"
	"encoding/json"
	"image/color"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassetgraph"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitintmask"
)

func TestTexAtlasDirectoryAndFormats(t *testing.T) {
	inDir := t.TempDir()
	clitest3.WriteTestSpritePNG(t, filepath.Join(inDir, "sword.png"), 64, 64, 10, 8, 24, 40, color.NRGBA{R: 200, G: 210, B: 230, A: 255})
	clitest3.WriteTestSpritePNG(t, filepath.Join(inDir, "shield.png"), 64, 64, 8, 8, 36, 36, color.NRGBA{R: 160, G: 120, B: 60, A: 255})
	clitest3.WriteTestSpritePNG(t, filepath.Join(inDir, "potion.png"), 48, 48, 6, 4, 20, 32, color.NRGBA{R: 220, G: 30, B: 60, A: 255})

	for _, tc := range []struct {
		format  string
		wantExt string
	}{
		{"json", ".json"},
		{"phaser", ".json"},
		{"godot", ".tres"},
		{"unity", ".json"},
	} {
		t.Run(tc.format, func(t *testing.T) {
			outDir := t.TempDir()
			var stdout, stderr bytes.Buffer
			code := cliassetgraph.Run([]string{
				"texatlas",
				"-out-dir", outDir,
				"-name", "hud",
				"-format", tc.format,
				"-json",
				inDir,
			}, strings.NewReader(""), &stdout, &stderr)
			if code != clicore.ExitOK {
				t.Fatalf("kiln texatlas -format %s exited %d: stderr=%s stdout=%s", tc.format, code, stderr.String(), stdout.String())
			}

			var doc clitintmask.TexatlasResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal stdout JSON: %v\n%s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "texatlas" || doc.Count != 3 || doc.Format != tc.format {
				t.Fatalf("unexpected JSON result: %+v", doc)
			}
			wantImg := filepath.Join(outDir, "hud.png")
			wantMeta := filepath.Join(outDir, "hud"+tc.wantExt)
			if doc.Image != wantImg || doc.MetaFile != wantMeta {
				t.Fatalf("got image=%q meta=%q, want %q and %q", doc.Image, doc.MetaFile, wantImg, wantMeta)
			}
			if _, err := os.Stat(wantImg); err != nil {
				t.Fatalf("missing output PNG %s: %v", wantImg, err)
			}
			if _, err := os.Stat(wantMeta); err != nil {
				t.Fatalf("missing output metadata %s: %v", wantMeta, err)
			}
		})
	}
}

func TestTexAtlasMultiplePositionalPNGsAndTightMode(t *testing.T) {
	inDir := t.TempDir()
	p1 := filepath.Join(inDir, "spark_01.png")
	p2 := filepath.Join(inDir, "spark_02.png")
	clitest3.WriteTestSpritePNG(t, p1, 30, 30, 0, 0, 30, 30, color.NRGBA{R: 255, G: 200, B: 40, A: 255})
	clitest3.WriteTestSpritePNG(t, p2, 30, 30, 0, 0, 30, 30, color.NRGBA{R: 255, G: 120, B: 20, A: 255})

	outDir := t.TempDir()
	var stdout, stderr bytes.Buffer
	code := cliassetgraph.Run([]string{
		"texatlas",
		"-out-dir", outDir,
		"-pow2=false",
		"-trim=false",
		"-pad", "2",
		"-extrude", "1",
		p1, p2,
	}, strings.NewReader(""), &stdout, &stderr)
	if code != clicore.ExitOK {
		t.Fatalf("kiln texatlas exited %d: stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "packed 2 sprites into") {
		t.Fatalf("unexpected stdout: %q", stdout.String())
	}
	if _, err := os.Stat(filepath.Join(outDir, "atlas.png")); err != nil {
		t.Fatalf("missing atlas.png: %v", err)
	}
	if _, err := os.Stat(filepath.Join(outDir, "atlas.json")); err != nil {
		t.Fatalf("missing atlas.json: %v", err)
	}
}

func TestTexAtlasErrorsAndJSONFailureEnvelope(t *testing.T) {
	inDir := t.TempDir()
	clitest3.WriteTestSpritePNG(t, filepath.Join(inDir, "big1.png"), 48, 48, 0, 0, 48, 48, color.NRGBA{R: 255, A: 255})
	clitest3.WriteTestSpritePNG(t, filepath.Join(inDir, "big2.png"), 48, 48, 0, 0, 48, 48, color.NRGBA{G: 255, A: 255})

	// Overflow with -json must emit a single valid JSON document with ok=false.
	var stdout, stderr bytes.Buffer
	code := cliassetgraph.Run([]string{
		"texatlas",
		"-out-dir", t.TempDir(),
		"-max-size", "64",
		"-json",
		inDir,
	}, strings.NewReader(""), &stdout, &stderr)
	if code != clicore.ExitFailed {
		t.Fatalf("expected ExitFailed on overflow, got %d", code)
	}
	var failDoc clicore.JSONResult
	if err := json.Unmarshal(stdout.Bytes(), &failDoc); err != nil {
		t.Fatalf("expected valid failure JSON on stdout, got %v\n%s", err, stdout.String())
	}
	if failDoc.OK || failDoc.Command != "texatlas" || failDoc.Error == "" {
		t.Fatalf("unexpected failure envelope: %+v", failDoc)
	}

	// Missing -out-dir -> ExitUsage
	stdout.Reset()
	stderr.Reset()
	if code := cliassetgraph.Run([]string{"texatlas", inDir}, strings.NewReader(""), &stdout, &stderr); code != clicore.ExitUsage {
		t.Fatalf("expected ExitUsage when -out-dir is missing, got %d", code)
	}

	// Invalid -format -> ExitUsage
	stdout.Reset()
	stderr.Reset()
	if code := cliassetgraph.Run([]string{"texatlas", "-out-dir", t.TempDir(), "-format", "bogus", inDir}, strings.NewReader(""), &stdout, &stderr); code != clicore.ExitUsage {
		t.Fatalf("expected ExitUsage for invalid -format, got %d", code)
	}
}
