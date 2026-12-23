package texst

import (
	"bytes"
	"encoding/json"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit/clikittest"
	"image/color"
	"path/filepath"
	"strings"
	"testing"
)

func TestTexStampCLIOperations(t *testing.T) {
	dir := t.TempDir()
	basePath := filepath.Join(dir, "base.png")
	decalPath := filepath.Join(dir, "decal.png")
	clikittest.WriteNRGBA(t, basePath, clikittest.SolidNRGBA(32, 32, color.NRGBA{R: 0, G: 0, B: 255, A: 255}))
	clikittest.WriteNRGBA(t, decalPath, clikittest.SolidNRGBA(8, 8, color.NRGBA{R: 255, G: 0, B: 0, A: 255}))

	// 1. Default centered stamp with -json.
	outCenter := filepath.Join(dir, "center.png")
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"texstamp", basePath, decalPath, "-json", "-o", outCenter}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("texstamp center exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}
	var doc tstpResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "texstamp" || doc.BaseWidth != 32 || doc.BaseHeight != 32 ||
		doc.DecalWidth != 8 || doc.DecalHeight != 8 || doc.CenterX != 16 || doc.CenterY != 16 ||
		doc.Blend != "normal" || doc.PixelsTouched != 64 || doc.Output != outCenter {
		t.Fatalf("unexpected texstamp json doc: %+v", doc)
	}
	gotCenter := clikittest.ReadNRGBA(t, outCenter)
	if got := gotCenter.NRGBAAt(16, 16); got != (color.NRGBA{R: 255, G: 0, B: 0, A: 255}) {
		t.Fatalf("center pixel = %+v, want red", got)
	}

	// 2. Tile-wrapped stamp at u=0.0 with -blend screen -opacity 1.0.
	outTile := filepath.Join(dir, "tile.png")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{"texstamp", basePath, decalPath, "-u", "0", "-v", "0.5", "-blend", "screen", "-wrap", "-o", outTile}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("texstamp tile exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outTile) {
		t.Fatalf("expected output path in stdout, got %q", stdout.String())
	}
	gotTile := clikittest.ReadNRGBA(t, outTile)
	if got := gotTile.NRGBAAt(0, 16); got != (color.NRGBA{R: 255, G: 0, B: 255, A: 255}) {
		t.Fatalf("tile left edge = %+v, want magenta", got)
	}
	if got := gotTile.NRGBAAt(31, 16); got != (color.NRGBA{R: 255, G: 0, B: 255, A: 255}) {
		t.Fatalf("tile right edge = %+v, want magenta", got)
	}

	// 3. Explicit pixel coordinates (-x, -y) with -scale 2 -rotate 45 -opacity 0.5.
	outPx := filepath.Join(dir, "px.png")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{"texstamp", basePath, decalPath, "-x", "10", "-y", "12", "-scale", "2", "-rotate", "45", "-opacity", "0.5", "-json", "-o", outPx}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("texstamp px exit %d, stderr=%s", code, stderr.String())
	}
	var pxDoc tstpResult
	if err := json.Unmarshal(stdout.Bytes(), &pxDoc); err != nil {
		t.Fatalf("unmarshal px json: %v", err)
	}
	if !pxDoc.OK || pxDoc.CenterX != 10 || pxDoc.CenterY != 12 || pxDoc.Scale != 2 || pxDoc.RotateDeg != 45 || pxDoc.Opacity != 0.5 || pxDoc.PixelsTouched == 0 {
		t.Fatalf("unexpected px doc: %+v", pxDoc)
	}
}

func TestTexStampCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	basePath := filepath.Join(dir, "base.png")
	decalPath := filepath.Join(dir, "decal.png")
	outPath := filepath.Join(dir, "out.png")
	clikittest.WriteNRGBA(t, basePath, clikittest.SolidNRGBA(8, 8, color.NRGBA{R: 128, G: 128, B: 128, A: 255}))
	clikittest.WriteNRGBA(t, decalPath, clikittest.SolidNRGBA(4, 4, color.NRGBA{R: 255, G: 0, B: 0, A: 255}))

	cases := [][]string{
		{"texstamp"},
		{"texstamp", basePath, "-o", outPath},
		{"texstamp", basePath, decalPath},
		{"texstamp", basePath, decalPath, "-x", "4", "-u", "0.5", "-o", outPath},
		{"texstamp", basePath, decalPath, "-scale", "0", "-o", outPath},
		{"texstamp", basePath, decalPath, "-scale", "-2", "-o", outPath},
		{"texstamp", basePath, decalPath, "-opacity", "1.5", "-o", outPath},
		{"texstamp", basePath, decalPath, "-opacity", "-0.1", "-o", outPath},
		{"texstamp", basePath, decalPath, "-blend", "invalid", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
