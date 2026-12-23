package texst

import (
	"bytes"
	"encoding/json"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"image"
	"image/color"
	"path/filepath"
	"strings"
	"testing"
)

func tstsWriteTestPNG(t *testing.T, dir, name string, w, h int, fn func(x, y int) color.NRGBA) string {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			img.SetNRGBA(x, y, fn(x, y))
		}
	}
	p := filepath.Join(dir, name)
	if err := mediaexr.WritePNG(p, img); err != nil {
		t.Fatalf("WritePNG(%s): %v", p, err)
	}
	return p
}

func TestTexStatsCLIPlainAndJSONPass(t *testing.T) {
	dir := t.TempDir()
	inPath := tstsWriteTestPNG(t, dir, "tile.png", 64, 64, func(x, y int) color.NRGBA {
		return color.NRGBA{R: 80, G: 160, B: 200, A: 255}
	})

	var out, errBuf bytes.Buffer
	code := Run([]string{"texstats", "-max-size", "128", "-require-pow2", "-require-square", "-require-mul4", "-require-opaque", "-max-seam-error", "0.01", inPath}, nil, &out, &errBuf)
	if code != ExitOK {
		t.Fatalf("Run plain = %d, want %d; stderr=%s", code, ExitOK, errBuf.String())
	}
	if !strings.Contains(out.String(), "PASS") || !strings.Contains(out.String(), "64x64") {
		t.Errorf("unexpected plain output: %s", out.String())
	}

	out.Reset()
	errBuf.Reset()
	code = Run([]string{"texstats", "-json", "-require-pow2", "-require-mul4", inPath}, nil, &out, &errBuf)
	if code != ExitOK {
		t.Fatalf("Run json = %d, want %d; stderr=%s", code, ExitOK, errBuf.String())
	}
	var doc tstsResult
	if err := json.Unmarshal(out.Bytes(), &doc); err != nil {
		t.Fatalf("json.Unmarshal: %v\nraw: %s", err, out.String())
	}
	if !doc.OK || doc.Command != "texstats" || !doc.Pass {
		t.Errorf("unexpected json doc: ok=%v cmd=%q pass=%v", doc.OK, doc.Command, doc.Pass)
	}
	if doc.Width != 64 || doc.Height != 64 || doc.AlphaKind != "opaque" || doc.VRAM.BC7Bytes <= 0 {
		t.Errorf("unexpected report fields: %+v", doc.TexStatsReport)
	}
}

func TestTexStatsCLIBudgetFail(t *testing.T) {
	dir := t.TempDir()
	inPath := tstsWriteTestPNG(t, dir, "bad.png", 50, 30, func(x, y int) color.NRGBA {
		return color.NRGBA{R: uint8(x * 5), G: uint8(y * 8), B: 100, A: 128}
	})

	// Plain text failure prints report to stdout and exits 1.
	var out, errBuf bytes.Buffer
	code := Run([]string{"texstats", "-max-size", "32", "-require-pow2", "-require-mul4", "-require-opaque", "-max-seam-error", "0.05", inPath}, nil, &out, &errBuf)
	if code != ExitFailed {
		t.Fatalf("Run plain fail = %d, want %d", code, ExitFailed)
	}
	if !strings.Contains(out.String(), "FAIL") || !strings.Contains(out.String(), "violation:") {
		t.Errorf("expected FAIL report on stdout, got: %s", out.String())
	}

	// JSON failure prints full report JSON to stdout with ok=false, pass=false and exits 1.
	out.Reset()
	errBuf.Reset()
	code = Run([]string{"texstats", "-json", "-max-size", "32", "-require-pow2", "-require-square", "-require-mul4", "-require-opaque", "-max-seam-error", "0.05", inPath}, nil, &out, &errBuf)
	if code != ExitFailed {
		t.Fatalf("Run json fail = %d, want %d", code, ExitFailed)
	}
	var doc tstsResult
	if err := json.Unmarshal(out.Bytes(), &doc); err != nil {
		t.Fatalf("json.Unmarshal: %v\nraw: %s", err, out.String())
	}
	if doc.OK || doc.Pass {
		t.Errorf("expected ok=false and pass=false, got ok=%v pass=%v", doc.OK, doc.Pass)
	}
	if len(doc.Violations) != 6 {
		t.Errorf("len(Violations) = %d (%v), want 6", len(doc.Violations), doc.Violations)
	}
	if doc.Error == "" {
		t.Errorf("expected non-empty doc.Error on failure")
	}
}

func TestTexStatsCLIErrors(t *testing.T) {
	cases := []struct {
		name     string
		args     []string
		wantCode int
	}{
		{"no args", []string{"texstats"}, ExitUsage},
		{"too many args", []string{"texstats", "a.png", "b.png"}, ExitUsage},
		{"negative max-size", []string{"texstats", "-max-size", "-1", "a.png"}, ExitUsage},
		{"negative max-seam-error", []string{"texstats", "-max-seam-error", "-0.1", "a.png"}, ExitUsage},
		{"max-seam-error > 1", []string{"texstats", "-max-seam-error", "1.5", "a.png"}, ExitUsage},
		{"missing file", []string{"texstats", filepath.Join(t.TempDir(), "missing.png")}, ExitFailed},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var out, errBuf bytes.Buffer
			code := Run(tc.args, nil, &out, &errBuf)
			if code != tc.wantCode {
				t.Errorf("Run(%v) = %d, want %d; stdout=%s stderr=%s", tc.args, code, tc.wantCode, out.String(), errBuf.String())
			}
		})
	}
}
