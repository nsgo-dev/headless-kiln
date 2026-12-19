package texbl

import (
	"bytes"
	"encoding/json"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit/clikittest"
	"image"
	"image/color"
	"path/filepath"
	"strings"
	"testing"
)

func TestTexBleedCLIOperations(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "sprite.png")
	src := image.NewNRGBA(image.Rect(0, 0, 12, 12))
	for y := range 12 {
		for x := range 12 {
			if x >= 4 && x < 8 && y >= 4 && y < 8 {
				src.SetNRGBA(x, y, color.NRGBA{R: 255, G: 0, B: 0, A: 255})
			} else {
				src.SetNRGBA(x, y, color.NRGBA{R: 0, G: 0, B: 0, A: 0})
			}
		}
	}
	clikittest.WriteNRGBA(t, inPath, src)

	// Full flood-fill with -json.
	fullOut := filepath.Join(dir, "full.png")
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"texbleed", inPath, "-json", "-o", fullOut}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("texbleed full exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}
	var doc tbldResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "texbleed" || doc.Width != 12 || doc.Height != 12 || doc.Output != fullOut {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if doc.OpaquePixels != 16 || doc.TransparentPixels != 128 || doc.PixelsFilled != 128 {
		t.Fatalf("unexpected pixel counts: %+v", doc)
	}
	gotFull := clikittest.ReadNRGBA(t, fullOut)
	if got := gotFull.NRGBAAt(0, 0); got != (color.NRGBA{R: 255, G: 0, B: 0, A: 0}) {
		t.Fatalf("expected bled corner (255,0,0,0), got %+v", got)
	}

	// Radius 2 + -preserve-alpha=false + -tile.
	dbgOut := filepath.Join(dir, "debug.png")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{"texbleed", inPath, "-radius", "2", "-preserve-alpha=false", "-tile", "-o", dbgOut}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("texbleed debug exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), dbgOut) {
		t.Fatalf("expected output path in stdout, got %q", stdout.String())
	}
	gotDbg := clikittest.ReadNRGBA(t, dbgOut)
	if got := gotDbg.NRGBAAt(2, 2); got != (color.NRGBA{R: 255, G: 0, B: 0, A: 255}) {
		t.Fatalf("expected opaque debug pixel at (2,2), got %+v", got)
	}
	if got := gotDbg.NRGBAAt(0, 0); got.A != 0 {
		t.Fatalf("expected unfilled corner (0,0) to stay A=0, got %+v", got)
	}
}

func TestTexBleedCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "in.png")
	outPath := filepath.Join(dir, "out.png")
	clikittest.WriteNRGBA(t, inPath, clikittest.SolidNRGBA(4, 4, color.NRGBA{R: 128, G: 128, B: 128, A: 255}))

	cases := [][]string{
		{"texbleed"},
		{"texbleed", inPath},
		{"texbleed", inPath, "-alpha-cutoff", "-1", "-o", outPath},
		{"texbleed", inPath, "-alpha-cutoff", "255", "-o", outPath},
		{"texbleed", inPath, "-radius", "-1", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
