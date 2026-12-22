package texf

import (
	"bytes"
	"encoding/json"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit/clikittest"
	"path/filepath"
	"strings"
	"testing"
)

func TestTexFlipbookCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "portal.png")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "tex", "flipbook",
		"-out", outPath,
		"-effect", "portal",
		"-cols", "4",
		"-rows", "3",
		"-cell-size", "32",
		"-color", "#44CCFF",
		"-seed", "9",
		"-json",
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("texflipbook exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc tfbkResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outPath ||
		doc.Effect != "portal" || doc.Cols != 4 || doc.Rows != 3 ||
		doc.FrameCount != 12 || doc.CellSize != 32 ||
		doc.Width != 128 || doc.Height != 96 || !doc.Looping || doc.Seed != 9 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if doc.NonEmptyFrames <= 0 {
		t.Fatalf("expected NonEmptyFrames > 0, got %+v", doc)
	}

	got := clikittest.ReadNRGBA(t, outPath)
	if got.Bounds().Dx() != 128 || got.Bounds().Dy() != 96 {
		t.Fatalf("unexpected output size: %v", got.Bounds())
	}

	// Plain text mode with default explosion preset.
	expOut := filepath.Join(dir, "explosion.png")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "tex", "flipbook",
		"-out", expOut,
		"-cols", "2",
		"-rows", "2",
		"-cell-size", "32",
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("texflipbook text mode exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), expOut) || !strings.Contains(stdout.String(), "effect=explosion") {
		t.Fatalf("unexpected text stdout: %q", stdout.String())
	}
	gotExp := clikittest.ReadNRGBA(t, expOut)
	if gotExp.Bounds().Dx() != 64 || gotExp.Bounds().Dy() != 64 {
		t.Fatalf("unexpected explosion size: %v", gotExp.Bounds())
	}
}

func TestTexFlipbookCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.png")

	usageCases := [][]string{
		{"gen", "tex", "flipbook"},
		{"gen", "tex", "flipbook", "extra-arg", "-out", outPath},
		{"gen", "tex", "flipbook", "-effect", "unknown", "-out", outPath},
		{"gen", "tex", "flipbook", "-cols", "0", "-out", outPath},
		{"gen", "tex", "flipbook", "-cols", "17", "-out", outPath},
		{"gen", "tex", "flipbook", "-rows", "0", "-out", outPath},
		{"gen", "tex", "flipbook", "-rows", "17", "-out", outPath},
		{"gen", "tex", "flipbook", "-cell-size", "8", "-out", outPath},
		{"gen", "tex", "flipbook", "-cell-size", "1024", "-out", outPath},
	}

	for _, args := range usageCases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}

	// Invalid hex color fails with ExitFailed and valid JSON failure envelope when -json is set.
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"gen", "tex", "flipbook", "-color", "#ZZZZZZ", "-out", outPath, "-json"}, nil, &stdout, &stderr); code != ExitFailed {
		t.Fatalf("invalid color exit %d, want ExitFailed (%d); stderr=%s", code, ExitFailed, stderr.String())
	}
	var failDoc clikit.Result
	if err := json.Unmarshal(stdout.Bytes(), &failDoc); err != nil {
		t.Fatalf("unmarshal failure json: %v\n%s", err, stdout.String())
	}
	if failDoc.OK || failDoc.Command != "gen" || failDoc.Error == "" {
		t.Fatalf("unexpected failure json: %+v", failDoc)
	}
}
