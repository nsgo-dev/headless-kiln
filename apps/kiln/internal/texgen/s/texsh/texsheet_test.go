package texsh

import (
	"bytes"
	"encoding/json"
	"fmt"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit/clikittest"
	"image/color"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestTexSheetCLIPackAndUnpack(t *testing.T) {
	dir := t.TempDir()
	colors := []color.NRGBA{
		{R: 220, G: 30, B: 30, A: 255},
		{R: 30, G: 200, B: 40, A: 255},
		{R: 40, G: 80, B: 230, A: 255},
		{R: 235, G: 210, B: 20, A: 255},
		{R: 210, G: 40, B: 200, A: 255},
		{R: 30, G: 215, B: 220, A: 255},
	}

	framePaths := make([]string, len(colors))
	for i, c := range colors {
		p := filepath.Join(dir, fmt.Sprintf("f_%02d.png", i))
		clikittest.WriteNRGBA(t, p, clikittest.SolidNRGBA(16, 16, c))
		framePaths[i] = p
	}

	// Pack with -cols 3, -meta, and -json.
	sheetPath := filepath.Join(dir, "sheet.png")
	metaPath := filepath.Join(dir, "flipbook.json")
	packArgs := append([]string{"texsheet", "-cols", "3", "-meta", metaPath, "-o", sheetPath, "-json"}, framePaths...)
	var stdout, stderr bytes.Buffer
	if code := Run(packArgs, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("texsheet pack exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}
	var packDoc tshPackResult
	if err := json.Unmarshal(stdout.Bytes(), &packDoc); err != nil {
		t.Fatalf("unmarshal pack json: %v\n%s", err, stdout.String())
	}
	if !packDoc.OK || packDoc.Command != "texsheet" || packDoc.Mode != "pack" ||
		packDoc.Width != 48 || packDoc.Height != 32 || packDoc.Cols != 3 || packDoc.Rows != 2 ||
		packDoc.FrameCount != 6 || len(packDoc.Frames) != 6 {
		t.Fatalf("unexpected pack doc: %+v", packDoc)
	}
	if _, err := os.Stat(metaPath); err != nil {
		t.Fatalf("meta json missing: %v", err)
	}

	// Pack with -cell-size 8x8 -padding 2 -bg #112233 and text output.
	paddedPath := filepath.Join(dir, "padded.png")
	stdout.Reset()
	stderr.Reset()
	paddedArgs := append([]string{"texsheet", "-mode", "pack", "-cols", "3", "-cell-size", "8x8", "-padding", "2", "-bg", "#112233", "-o", paddedPath}, framePaths...)
	if code := Run(paddedArgs, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("texsheet pack padded exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), paddedPath) || !strings.Contains(stdout.String(), "28x18") {
		t.Fatalf("unexpected pack text stdout: %q", stdout.String())
	}
	paddedImg := clikittest.ReadNRGBA(t, paddedPath)
	if paddedImg.Bounds().Dx() != 28 || paddedImg.Bounds().Dy() != 18 {
		t.Fatalf("padded bounds = %v, want 28x18", paddedImg.Bounds())
	}

	// Unpack 48x32 sheet back into 6 individual 16x16 PNGs with -json.
	unpackDir := filepath.Join(dir, "frames_out")
	stdout.Reset()
	stderr.Reset()
	unpackArgs := []string{"texsheet", "-mode", "unpack", "-cols", "3", "-rows", "2", "-out-dir", unpackDir, "-json", sheetPath}
	if code := Run(unpackArgs, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("texsheet unpack exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}
	var unpackDoc tshUnpackResult
	if err := json.Unmarshal(stdout.Bytes(), &unpackDoc); err != nil {
		t.Fatalf("unmarshal unpack json: %v\n%s", err, stdout.String())
	}
	if !unpackDoc.OK || unpackDoc.Command != "texsheet" || unpackDoc.Mode != "unpack" ||
		unpackDoc.CellWidth != 16 || unpackDoc.CellHeight != 16 || unpackDoc.FrameCount != 6 || len(unpackDoc.Files) != 6 {
		t.Fatalf("unexpected unpack doc: %+v", unpackDoc)
	}
	for i, want := range colors {
		got := clikittest.ReadNRGBA(t, unpackDoc.Files[i])
		if got.NRGBAAt(8, 8) != want {
			t.Fatalf("unpacked frame %d pixel = %v, want %v", i, got.NRGBAAt(8, 8), want)
		}
	}
}

func TestTexSheetCLIUsageAndErrors(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "in.png")
	outPath := filepath.Join(dir, "out.png")
	outDir := filepath.Join(dir, "out")
	clikittest.WriteNRGBA(t, inPath, clikittest.SolidNRGBA(16, 16, color.NRGBA{R: 50, G: 60, B: 70, A: 255}))

	usageCases := [][]string{
		{"texsheet"},
		{"texsheet", inPath},
		{"texsheet", inPath, "-o", filepath.Join(dir, "out.jpg")},
		{"texsheet", inPath, "-o", outPath, "-mode", "bogus"},
		{"texsheet", inPath, "-o", outPath, "-cols", "-1"},
		{"texsheet", inPath, "-o", outPath, "-padding", "-2"},
		{"texsheet", inPath, "-o", outPath, "-cell-size", "bad"},
		{"texsheet", inPath, "-o", outPath, "-cell-size", "0x8"},
		{"texsheet", inPath, "-o", outPath, "-bg", "not-a-color"},
		{"texsheet", "-mode", "unpack"},
		{"texsheet", "-mode", "unpack", inPath, "-cols", "2", "-rows", "2"},
		{"texsheet", "-mode", "unpack", inPath, "-cols", "0", "-rows", "2", "-out-dir", outDir},
		{"texsheet", "-mode", "unpack", inPath, "-cols", "2", "-rows", "0", "-out-dir", outDir},
		{"texsheet", "-mode", "unpack", inPath, inPath, "-cols", "2", "-rows", "2", "-out-dir", outDir},
		{"texsheet", "-mode", "unpack", inPath, "-cols", "2", "-rows", "2", "-max-frames", "-1", "-out-dir", outDir},
	}
	for _, args := range usageCases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}

	// Non-divisible unpack exits ExitFailed.
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"texsheet", "-mode", "unpack", inPath, "-cols", "3", "-rows", "2", "-out-dir", outDir}, nil, &stdout, &stderr); code != ExitFailed {
		t.Fatalf("non-divisible unpack exit %d, want ExitFailed; stderr=%s", code, stderr.String())
	}
}
