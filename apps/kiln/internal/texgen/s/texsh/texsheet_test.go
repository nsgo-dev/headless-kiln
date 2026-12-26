package texsh

import (
	"bytes"
	"encoding/json"
	"fmt"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit/clikittest"
	"image/color"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestTexSheetCLI(t *testing.T) {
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
	var packDoc tshResult
	if err := json.Unmarshal(stdout.Bytes(), &packDoc); err != nil {
		t.Fatalf("unmarshal pack json: %v\n%s", err, stdout.String())
	}
	if !packDoc.OK || packDoc.Command != "texsheet" ||
		packDoc.Width != 48 || packDoc.Height != 32 || packDoc.Cols != 3 || packDoc.Rows != 2 ||
		packDoc.FrameCount != 6 || len(packDoc.Frames) != 6 {
		t.Fatalf("unexpected pack doc: %+v", packDoc)
	}
	if _, err := os.Stat(metaPath); err != nil {
		t.Fatalf("meta json missing: %v", err)
	}

	// Pack with -cell-size 8x8 -padding 2 -bg-color #112233 and text output.
	paddedPath := filepath.Join(dir, "padded.png")
	stdout.Reset()
	stderr.Reset()
	paddedArgs := append([]string{"texsheet", "-cols", "3", "-cell-size", "8x8", "-padding", "2", "-bg-color", "#112233", "-o", paddedPath}, framePaths...)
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
}

// TestTexSheetPacksAsTexcontactsheet holds texsheet to the sheets the merged texcontactsheet and texsheet itself drew before the merge.
func TestTexSheetPacksAsTexcontactsheet(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "out.png")
	frames := filepath.Join(dir, "frames")
	if err := os.Mkdir(frames, 0o755); err != nil {
		t.Fatal(err)
	}
	var sized, same []string
	for i := range 5 {
		p := filepath.Join(frames, fmt.Sprintf("f%d.png", i))
		clikittest.WriteNRGBA(t, p, clikittest.Sprite(17+3*i, 26-2*i, true))
		sized = append(sized, p)
		p = filepath.Join(dir, fmt.Sprintf("same%d.png", i))
		s := clikittest.Sprite(18, 16, true)
		s.SetNRGBA(9, 8, color.NRGBA{R: uint8(50 * i), A: 255})
		clikittest.WriteNRGBA(t, p, s)
		same = append(same, p)
	}
	scaled := "d04c55b233d78139"
	if runtime.GOARCH == "amd64" {
		scaled = "96ece8434596cd3f" // scaling rounds differently there, in both commands
	}
	for _, c := range []struct {
		old, args string
		frames    []string
		want      string
	}{
		{"texcontactsheet -bg-color #203040", "-cols 3 -padding 2 -margin 4 -bg-color #203040 -align bottom-center -pow2", sized, "7eb9182c75173381"},
		{"texcontactsheet -cell-width 20 -cell-height 24", "-in-dir " + frames + " -cell-size 20x24 -bg-color #20304080", nil, "27097b8628f64095"},
		{"texcontactsheet -cell-width 16", "-cell-size 16x0 -align top-left", sized, scaled},
		{"texcontactsheet", "", same, "2d23854a485ca190"},
		{"texsheet", "-cols 4 -padding 1", same, "b96d7041eb20a638"},
		{"texsheet -bg-color", "-bg-color #102030", same, "90be890ce84824e8"},
	} {
		var stdout, stderr bytes.Buffer
		args := append(append([]string{"texsheet", "-o", out}, strings.Fields(c.args)...), c.frames...)
		if code := Run(args, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("%v: exit %d, %s", args, code, stderr.String())
		}
		if got := clikittest.Hash(clikittest.ReadNRGBA(t, out)); got != c.want {
			t.Errorf("texsheet %s: hash %s, want %s of %s", c.args, got, c.want, c.old)
		}
	}
}

func TestTexSheetCLIUsageAndErrors(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "in.png")
	outPath := filepath.Join(dir, "out.png")
	clikittest.WriteNRGBA(t, inPath, clikittest.SolidNRGBA(16, 16, color.NRGBA{R: 50, G: 60, B: 70, A: 255}))

	usageCases := [][]string{
		{"texsheet"},
		{"texsheet", inPath},
		{"texsheet", inPath, "-o", filepath.Join(dir, "out.jpg")},
		{"texsheet", inPath, "-o", outPath, "-fit", "crop"},
		{"texsheet", inPath, "-o", outPath, "-align", "right"},
		{"texsheet", inPath, "-o", outPath, "-margin", "-1"},
		{"texsheet", inPath, "-o", outPath, "-cols", "-1"},
		{"texsheet", inPath, "-o", outPath, "-padding", "-2"},
		{"texsheet", inPath, "-o", outPath, "-cell-size", "bad"},
		{"texsheet", inPath, "-o", outPath, "-cell-size", "-1x8"},
		{"texsheet", inPath, "-o", outPath, "-bg-color", "not-a-color"},
	}
	for _, args := range usageCases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}

	// The flags of the unpack mode name the command that slices.
	for _, args := range [][]string{
		{"texsheet", inPath, "-mode", "unpack", "-cols", "2", "-rows", "2", "-out-dir", "out"},
		{"texsheet", inPath, "-out-dir", "out"},
		{"texsheet", inPath, "-rows", "2"},
		{"texsheet", inPath, "-max-frames", "2"},
	} {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage || !strings.Contains(stderr.String(), "kiln texslice") {
			t.Errorf("%v: exit %d, stderr %q does not name kiln texslice", args, code, stderr.String())
		}
	}

	// An empty -in-dir is an error, not a usage mistake.
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"texsheet", "-in-dir", t.TempDir(), "-o", outPath}, nil, &stdout, &stderr); code != ExitFailed {
		t.Fatalf("empty -in-dir: exit %d, stderr=%s", code, stderr.String())
	}
}
