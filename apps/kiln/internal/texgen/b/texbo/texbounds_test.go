package texbo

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

func TestTexBoundsCLIOperations(t *testing.T) {
	dir := t.TempDir()
	spritePath := filepath.Join(dir, "sprite.png")
	opaquePath := filepath.Join(dir, "opaque.png")

	sprite := image.NewNRGBA(image.Rect(0, 0, 32, 32))
	for y := 12; y < 22; y++ {
		for x := 10; x < 18; x++ {
			sprite.SetNRGBA(x, y, color.NRGBA{R: 200, G: 100, B: 50, A: 255})
		}
	}
	clikittest.WriteNRGBA(t, spritePath, sprite)
	clikittest.WriteNRGBA(t, opaquePath, clikittest.SolidNRGBA(16, 16, color.NRGBA{R: 128, G: 128, B: 128, A: 255}))

	// JSON audit without writing output.
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"texbounds", spritePath, "-json"}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("texbounds json exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}
	var doc tbndResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "texbounds" || !doc.HasContent ||
		doc.BBox.X != 10 || doc.BBox.Y != 12 || doc.BBox.W != 8 || doc.BBox.H != 10 ||
		doc.RecommendedAlphaMode != "MASK" || doc.TrimmedWidth != 8 || doc.TrimmedHeight != 10 {
		t.Fatalf("unexpected sprite doc: %+v", doc)
	}

	// Trimmed output with -margin 2 -pow2 -> 16x16.
	trimmedPath := filepath.Join(dir, "trimmed.png")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{"texbounds", spritePath, "-margin", "2", "-pow2", "-o", trimmedPath}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("texbounds trim exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "16x16") || !strings.Contains(stdout.String(), trimmedPath) {
		t.Fatalf("unexpected text stdout: %q", stdout.String())
	}
	gotTrimmed := clikittest.ReadNRGBA(t, trimmedPath)
	if gotTrimmed.Bounds().Dx() != 16 || gotTrimmed.Bounds().Dy() != 16 {
		t.Fatalf("trimmed bounds = %v, want 16x16", gotTrimmed.Bounds())
	}

	// Opaque texture reports OPAQUE.
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{"texbounds", opaquePath, "-json"}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("texbounds opaque exit %d, stderr=%s", code, stderr.String())
	}
	doc = tbndResult{}
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal opaque json: %v", err)
	}
	if !doc.OK || doc.RecommendedAlphaMode != "OPAQUE" || doc.WastedAreaPct != 0 {
		t.Fatalf("unexpected opaque doc: %+v", doc)
	}
}

func TestTexBoundsCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	imgPath := filepath.Join(dir, "a.png")
	clikittest.WriteNRGBA(t, imgPath, clikittest.SolidNRGBA(8, 8, color.NRGBA{R: 128, G: 128, B: 128, A: 255}))

	usageCases := [][]string{
		{"texbounds"},
		{"texbounds", imgPath, imgPath},
		{"texbounds", imgPath, "-alpha-threshold", "-1"},
		{"texbounds", imgPath, "-alpha-threshold", "255"},
		{"texbounds", imgPath, "-margin", "-1"},
		{"texbounds", imgPath, "-margin", "257"},
	}
	for _, args := range usageCases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
