package texu

import (
	"bytes"
	"encoding/json"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit/clikittest"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediacore"
	"image/color"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

func TestTexUVGridCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "uvgrid_color.png")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "tex", "uvgrid",
		"-o", outPath,
		"-size", "256",
		"-tiles", "8",
		"-subdiv", "2",
		"-style", "color",
		"-labels=true",
		"-circles=true",
		"-arrows=true",
		"-json",
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen tex uvgrid exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc tuvgResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outPath {
		t.Fatalf("unexpected doc envelope: %+v", doc)
	}
	if doc.Size != 256 || doc.Tiles != 8 || doc.SubDiv != 2 || doc.Style != "color" || doc.TilePixels != 32.0 {
		t.Fatalf("unexpected report fields: %+v", doc)
	}
	if !doc.Labels || !doc.Circles || !doc.Arrows || doc.UniqueColors < 40 {
		t.Fatalf("unexpected feature/color fields: %+v", doc)
	}

	got := clikittest.ReadNRGBA(t, outPath)
	if got.Bounds().Dx() != 256 || got.Bounds().Dy() != 256 {
		t.Fatalf("unexpected image size: %v", got.Bounds())
	}

	// Plain text mode with texel style and toggled flags.
	texelOut := filepath.Join(dir, "uvgrid_texel.png")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "tex", "uvgrid",
		"-o", texelOut,
		"-size", "128",
		"-tiles", "4",
		"-subdiv", "4",
		"-style", "texel",
		"-labels=false",
		"-circles=false",
		"-arrows=false",
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen tex uvgrid text mode exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), texelOut) || !strings.Contains(stdout.String(), "style=texel") {
		t.Fatalf("unexpected text stdout: %q", stdout.String())
	}
}

func TestTexUVGridCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.png")

	cases := [][]string{
		{"gen", "tex", "uvgrid"},
		{"gen", "tex", "uvgrid", "extra-arg", "-o", outPath},
		{"gen", "tex", "uvgrid", "-o", outPath, "-size", "32"},
		{"gen", "tex", "uvgrid", "-o", outPath, "-size", "8192"},
		{"gen", "tex", "uvgrid", "-o", outPath, "-tiles", "1"},
		{"gen", "tex", "uvgrid", "-o", outPath, "-tiles", "27"},
		{"gen", "tex", "uvgrid", "-o", outPath, "-subdiv", "0"},
		{"gen", "tex", "uvgrid", "-o", outPath, "-subdiv", "9"},
		{"gen", "tex", "uvgrid", "-o", outPath, "-style", "unknown"},
		{"gen", "tex", "uvgrid", "-o", outPath, "-style", "uv-grid", "-tiles", "33"},
		{"gen", "tex", "uvgrid", "-o", outPath, "-style", "radial", "-circles"},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}

	// JSON failure envelope on usage error.
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"gen", "tex", "uvgrid", "-o", outPath, "-style", "bogus", "-json"}, nil, &stdout, &stderr); code != ExitUsage {
		t.Fatalf("expected ExitUsage for -json error, got %d", code)
	}
	var errDoc clikit.Result
	if err := json.Unmarshal(stdout.Bytes(), &errDoc); err != nil {
		t.Fatalf("unmarshal error json: %v\n%s", err, stdout.String())
	}
	if errDoc.OK || errDoc.Command != "gen" || errDoc.Error == "" {
		t.Fatalf("unexpected error doc: %+v", errDoc)
	}
}

// TestTexUVGridCheckerStyles checks the styles taken over from kiln uvchecker, run as its merge note says, draw what it drew: mediacore's checker.
func TestTexUVGridCheckerStyles(t *testing.T) {
	dir := t.TempDir()
	for _, style := range mediacore.UVCheckerTypes() {
		for _, labels := range []bool{true, false} {
			want, err := mediacore.GenerateUVChecker(mediacore.UVCheckerOptions{Type: mediacore.UVCheckerType(style), Size: 256, Tiles: 32, Subtiles: 4, Labels: labels})
			if err != nil {
				t.Fatal(err)
			}
			out := filepath.Join(dir, style+".png")
			var stdout, stderr bytes.Buffer
			if code := Run([]string{"gen", "tex", "uvgrid", "-style", style, "-size", "256", "-tiles", "32", "-subdiv", "4", "-labels=" + strconv.FormatBool(labels), "-o", out, "-json"}, nil, &stdout, &stderr); code != ExitOK {
				t.Fatalf("-style %s: exit %d: %s%s", style, code, stderr.String(), stdout.String())
			}
			var doc tuvgResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatal(err)
			}
			if doc.Style != style || doc.Tiles != 32 || doc.SubDiv != 4 || doc.Circles || doc.Arrows || doc.Labels != (labels && strings.HasSuffix(style, "-grid")) {
				t.Errorf("-style %s reports %+v", style, doc)
			}
			got := clikittest.ReadNRGBA(t, out)
			if got.Bounds() != want.Image.Bounds() {
				t.Fatalf("-style %s is %v, want %v", style, got.Bounds(), want.Image.Bounds())
			}
			for y := range 256 {
				for x := range 256 {
					if g, w := got.NRGBAAt(x, y), want.Image.RGBAAt(x, y); g != (color.NRGBA{R: w.R, G: w.G, B: w.B, A: 255}) {
						t.Fatalf("-style %s -labels=%v at %d,%d is %v, want %v", style, labels, x, y, g, w)
					}
				}
			}
		}
	}
}
