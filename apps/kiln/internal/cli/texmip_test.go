package cli

import (
	"bytes"
	"encoding/json"
	"image"
	"image/color"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/media"
)

func tmipWriteTestPNG(t *testing.T, path string, w, h int) {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			if (x+y)%2 == 0 {
				img.SetNRGBA(x, y, color.NRGBA{R: 255, G: 255, B: 255, A: 255})
			} else {
				img.SetNRGBA(x, y, color.NRGBA{R: 0, G: 0, B: 0, A: 255})
			}
		}
	}
	if err := media.WritePNG(path, img); err != nil {
		t.Fatalf("write test PNG %s: %v", path, err)
	}
}

func TestTexMipEndToEndStripAndJSON(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "checker.png")
	tmipWriteTestPNG(t, inPath, 16, 16)

	outDir := filepath.Join(dir, "mips")
	stripPath := filepath.Join(dir, "strip.png")

	var stdout, stderr bytes.Buffer
	code := Run([]string{
		"texmip",
		"-in", inPath,
		"-out-dir", outDir,
		"-filter", "lanczos",
		"-strip", stripPath,
		"-prefix", "tile_",
		"-json",
	}, strings.NewReader(""), &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("kiln texmip exited %d: stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc tmipResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal stdout JSON: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "texmip" || doc.LevelCount != 5 || doc.Filter != "lanczos" || !doc.SRGB {
		t.Fatalf("unexpected JSON doc: %+v", doc)
	}
	if doc.Strip != stripPath {
		t.Fatalf("got strip=%q, want %q", doc.Strip, stripPath)
	}
	for _, lvl := range doc.Levels {
		p := filepath.Join(outDir, lvl.Filename)
		if _, err := os.Stat(p); err != nil {
			t.Fatalf("missing mip level file %s: %v", p, err)
		}
	}
	if _, err := os.Stat(stripPath); err != nil {
		t.Fatalf("missing strip file %s: %v", stripPath, err)
	}
}

func TestTexMipPlainOutputAndNormalMap(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "normal.png")
	tmipWriteTestPNG(t, inPath, 8, 8)
	outDir := filepath.Join(dir, "out")

	var stdout, stderr bytes.Buffer
	code := Run([]string{
		"texmip",
		"-in", inPath,
		"-out-dir", outDir,
		"-normal-map",
		"-max-levels", "2",
	}, strings.NewReader(""), &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("kiln texmip plain exited %d: stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "generated 2 mip levels") || !strings.Contains(stdout.String(), "normalMap=true") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestTexMipErrors(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "in.png")
	tmipWriteTestPNG(t, inPath, 8, 8)

	// Missing -in -> ExitUsage
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"texmip", "-out-dir", dir}, strings.NewReader(""), &stdout, &stderr); code != ExitUsage {
		t.Fatalf("expected ExitUsage for missing -in, got %d", code)
	}

	// Missing -out-dir -> ExitUsage
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{"texmip", "-in", inPath}, strings.NewReader(""), &stdout, &stderr); code != ExitUsage {
		t.Fatalf("expected ExitUsage for missing -out-dir, got %d", code)
	}

	// Bad -filter -> ExitUsage with JSON failure envelope
	stdout.Reset()
	stderr.Reset()
	code := Run([]string{"texmip", "-in", inPath, "-out-dir", dir, "-filter", "bogus", "-json"}, strings.NewReader(""), &stdout, &stderr)
	if code != ExitUsage {
		t.Fatalf("expected ExitUsage for bogus filter, got %d", code)
	}
	var failDoc result
	if err := json.Unmarshal(stdout.Bytes(), &failDoc); err != nil {
		t.Fatalf("expected valid failure JSON: %v\n%s", err, stdout.String())
	}
	if failDoc.OK || failDoc.Command != "texmip" || failDoc.Error == "" {
		t.Fatalf("unexpected failure envelope: %+v", failDoc)
	}

	// Nonexistent input file -> ExitFailed
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{"texmip", "-in", filepath.Join(dir, "missing.png"), "-out-dir", dir}, strings.NewReader(""), &stdout, &stderr); code != ExitFailed {
		t.Fatalf("expected ExitFailed for missing input file, got %d", code)
	}
}
