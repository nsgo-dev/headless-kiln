package texbr

import (
	"bytes"
	"encoding/json"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit/clikittest"
	"path/filepath"
	"strings"
	"testing"
)

func TestTexBrickwallNodeCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "brick_color.png")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "tex", "brickwall", "-bond", "node",
		"-mode", "color",
		"-width", "96",
		"-height", "64",
		"-cols", "4",
		"-rows", "8",
		"-offset", "0.5",
		"-offset-freq", "2",
		"-squash", "1.5",
		"-squash-freq", "2",
		"-mortar", "0.06",
		"-mortar-smooth", "0.25",
		"-bias", "0.1",
		"-color1", "#a64b32",
		"-color2", "#6e2c1b",
		"-mortar-color", "#b8b2a6",
		"-wear", "0.2",
		"-seed", "13",
		"-o", outPath,
		"-json",
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen tex brickwall -bond node exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc tbkwNodeResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Mode != "color" ||
		doc.Width != 96 || doc.Height != 64 || doc.Cols != 4 || doc.Rows != 8 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if doc.Output != outPath {
		t.Fatalf("unexpected output path: %+v", doc)
	}
	if doc.MortarFraction <= 0 {
		t.Fatalf("expected positive mortarFraction, got %+v", doc)
	}

	got := clikittest.ReadNRGBA(t, outPath)
	if got.Bounds().Dx() != 96 || got.Bounds().Dy() != 64 {
		t.Fatalf("unexpected output size: %v", got.Bounds())
	}

	// Text mode and height mode.
	heightOut := filepath.Join(dir, "brick_height.png")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{"gen", "tex", "brickwall", "-bond", "node", "-mode", "height", "-width", "64", "-height", "64", "-o", heightOut}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen tex brickwall -bond node text mode exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), heightOut) || !strings.Contains(stdout.String(), "mode=height") {
		t.Fatalf("unexpected text stdout: %q", stdout.String())
	}
	gotHeight := clikittest.ReadNRGBA(t, heightOut)
	if gotHeight.Bounds().Dx() != 64 || gotHeight.Bounds().Dy() != 64 {
		t.Fatalf("unexpected height size: %v", gotHeight.Bounds())
	}
}

func TestTexBrickwallNodeCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.png")

	cases := [][]string{
		{"gen", "tex", "brickwall", "-bond", "node"},
		{"gen", "tex", "brickwall", "-bond", "node", "extra-arg", "-o", outPath},
		{"gen", "tex", "brickwall", "-bond", "node", "-mode", "unknown", "-o", outPath},
		{"gen", "tex", "brickwall", "-bond", "node", "-width", "8", "-o", outPath},
		{"gen", "tex", "brickwall", "-bond", "node", "-width", "0", "-o", outPath},
		{"gen", "tex", "brickwall", "-bond", "node", "-height", "4096", "-o", outPath},
		{"gen", "tex", "brickwall", "-bond", "node", "-cols", "0", "-o", outPath},
		{"gen", "tex", "brickwall", "-bond", "node", "-rows", "0", "-o", outPath},
		{"gen", "tex", "brickwall", "-bond", "node", "-offset", "-0.1", "-o", outPath},
		{"gen", "tex", "brickwall", "-bond", "node", "-offset", "1.5", "-o", outPath},
		{"gen", "tex", "brickwall", "-bond", "node", "-offset-freq", "0", "-o", outPath},
		{"gen", "tex", "brickwall", "-bond", "node", "-squash", "0", "-o", outPath},
		{"gen", "tex", "brickwall", "-bond", "node", "-squash-freq", "0", "-o", outPath},
		{"gen", "tex", "brickwall", "-bond", "node", "-mortar", "-0.1", "-o", outPath},
		{"gen", "tex", "brickwall", "-bond", "node", "-mortar", "0.5", "-o", outPath},
		{"gen", "tex", "brickwall", "-bond", "node", "-mortar-smooth", "1.5", "-o", outPath},
		{"gen", "tex", "brickwall", "-bond", "node", "-bias", "-1.5", "-o", outPath},
		{"gen", "tex", "brickwall", "-bond", "node", "-bias", "1.5", "-o", outPath},
		{"gen", "tex", "brickwall", "-bond", "node", "-wear", "-0.1", "-o", outPath},
		{"gen", "tex", "brickwall", "-bond", "node", "-wear", "1.5", "-o", outPath},
		{"gen", "tex", "brickwall", "-bond", "node", "-bevel", "0.05", "-o", outPath},
		{"gen", "tex", "brickwall", "-bond", "node", "-out-mask", filepath.Join(dir, "mask.png"), "-o", outPath},
		{"gen", "tex", "brickwall", "-squash", "1.5", "-o", outPath},
		{"gen", "tex", "brickwall", "-bias", "0.2", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
