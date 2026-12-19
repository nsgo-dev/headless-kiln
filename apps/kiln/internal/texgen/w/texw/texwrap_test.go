package texw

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

func TestTexWrapCLIOperations(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "gradient.png")
	const w, h = 48, 32
	src := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			src.SetNRGBA(x, y, color.NRGBA{
				R: uint8((x * 255) / (w - 1)),
				G: uint8((y * 255) / (h - 1)),
				B: uint8(((x + y) * 255) / (w + h - 2)),
				A: 255,
			})
		}
	}
	clikittest.WriteNRGBA(t, inPath, src)

	// 1. Default blend mode with JSON output.
	blendOut := filepath.Join(dir, "blend.png")
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"texwrap", inPath,
		"-mode", "blend",
		"-feather", "0.25",
		"-unroll=true",
		"-o", blendOut,
		"-json",
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("texwrap blend exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc twrpResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "texwrap" || doc.Mode != "blend" ||
		doc.Width != w || doc.Height != h || !doc.Unroll || doc.Output != blendOut {
		t.Fatalf("unexpected blend doc: %+v", doc)
	}
	if doc.SeamMAEBefore < 0.45 || doc.SeamMAEAfter > 0.04 {
		t.Fatalf("expected strong seam reduction: before=%.6f after=%.6f", doc.SeamMAEBefore, doc.SeamMAEAfter)
	}

	// 2. Offset mode with explicit pixel offsets.
	offsetOut := filepath.Join(dir, "offset.png")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"texwrap", inPath,
		"-mode", "offset",
		"-px-x", "12",
		"-px-y", "-4",
		"-o", offsetOut,
		"-json",
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("texwrap offset exit %d, stderr=%s", code, stderr.String())
	}
	var offDoc twrpResult
	if err := json.Unmarshal(stdout.Bytes(), &offDoc); err != nil {
		t.Fatalf("unmarshal offset json: %v\n%s", err, stdout.String())
	}
	if offDoc.Mode != "offset" || offDoc.PixelOffsetX != 12 || offDoc.PixelOffsetY != -4 {
		t.Fatalf("unexpected offset doc: %+v", offDoc)
	}
	gotOff := clikittest.ReadNRGBA(t, offsetOut)
	if got, want := gotOff.NRGBAAt(12, h-4), src.NRGBAAt(0, 0); got != want {
		t.Fatalf("offset pixel mismatch: got %+v, want %+v", got, want)
	}

	// 3. Mirror mode with -expand and text output.
	mirrorOut := filepath.Join(dir, "mirror.png")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"texwrap", inPath,
		"-mode", "mirror",
		"-expand",
		"-o", mirrorOut,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("texwrap mirror exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), mirrorOut) ||
		!strings.Contains(stdout.String(), "mode=mirror") ||
		!strings.Contains(stdout.String(), "->0.000000") {
		t.Fatalf("unexpected text output: %q", stdout.String())
	}
	gotMirror := clikittest.ReadNRGBA(t, mirrorOut)
	if gotMirror.Bounds().Dx() != w*2 || gotMirror.Bounds().Dy() != h*2 {
		t.Fatalf("expected expanded mirror size %dx%d, got %dx%d", w*2, h*2, gotMirror.Bounds().Dx(), gotMirror.Bounds().Dy())
	}
}

func TestTexWrapCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "in.png")
	outPath := filepath.Join(dir, "out.png")
	clikittest.WriteNRGBA(t, inPath, clikittest.SolidNRGBA(8, 8, color.NRGBA{R: 128, G: 128, B: 128, A: 255}))

	cases := [][]string{
		{"texwrap"},
		{"texwrap", inPath},
		{"texwrap", inPath, "-mode", "invalid", "-o", outPath},
		{"texwrap", inPath, "-shift-x", "-0.1", "-o", outPath},
		{"texwrap", inPath, "-shift-x", "1.0", "-o", outPath},
		{"texwrap", inPath, "-shift-y", "-0.1", "-o", outPath},
		{"texwrap", inPath, "-shift-y", "1.0", "-o", outPath},
		{"texwrap", inPath, "-feather", "0", "-o", outPath},
		{"texwrap", inPath, "-feather", "0.6", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
