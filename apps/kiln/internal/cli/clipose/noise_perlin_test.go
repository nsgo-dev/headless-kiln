package clipose

import (
	"bytes"
	"encoding/json"
	"io"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit/clikittest"
)

// runPerlin runs the Perlin generator alone, as gen tex noise runs it for its -type values.
func runPerlin(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	return clikit.Run([]*clikit.Command{{Name: "texnoise", Define: tprlDefine}}, args, stdin, stdout, stderr)
}

func TestTexPerlinCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "warped.png")

	var stdout, stderr bytes.Buffer
	if code := runPerlin([]string{
		"gen", "tex", "noise",
		"-o", outPath,
		"-width", "96",
		"-height", "64",
		"-type", "warped",
		"-scale", "6",
		"-octaves", "5",
		"-gain", "0.55",
		"-lacunarity", "2",
		"-warp", "0.6",
		"-normalize=true",
		"-invert=false",
		"-seed", "17",
		"-json",
	}, nil, &stdout, &stderr); code != clikit.ExitOK {
		t.Fatalf("gen tex noise exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc tprlResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Mode != "warped" ||
		doc.Width != 96 || doc.Height != 64 || doc.Scale != 6 || doc.Octaves != 5 || doc.Seed != 17 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if doc.Output != outPath {
		t.Fatalf("unexpected output path: %+v", doc)
	}
	if doc.MaxLuma <= doc.MinLuma || doc.SeamError >= 0.08 {
		t.Fatalf("unexpected metrics: min=%.4f max=%.4f seam=%.4f", doc.MinLuma, doc.MaxLuma, doc.SeamError)
	}

	got := clikittest.ReadNRGBA(t, outPath)
	if got.Bounds().Dx() != 96 || got.Bounds().Dy() != 64 {
		t.Fatalf("unexpected output size: %v", got.Bounds())
	}

	// Plain text mode with rgb channel packing.
	rgbOut := filepath.Join(dir, "rgb.png")
	stdout.Reset()
	stderr.Reset()
	if code := runPerlin([]string{
		"gen", "tex", "noise",
		"-o", rgbOut,
		"-width", "64",
		"-height", "64",
		"-type", "rgb",
		"-seed", "3",
	}, nil, &stdout, &stderr); code != clikit.ExitOK {
		t.Fatalf("gen tex noise plain mode exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), rgbOut) || !strings.Contains(stdout.String(), "mode=rgb") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
	gotRGB := clikittest.ReadNRGBA(t, rgbOut)
	if gotRGB.Bounds().Dx() != 64 || gotRGB.Bounds().Dy() != 64 {
		t.Fatalf("unexpected rgb output size: %v", gotRGB.Bounds())
	}
}

func TestTexPerlinCLIErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "err.png")

	cases := []struct {
		name     string
		args     []string
		wantCode int
	}{
		{
			name:     "missing-out",
			args:     []string{"gen", "tex", "noise", "-type", "perlin-fbm"},
			wantCode: clikit.ExitUsage,
		},
		{
			name:     "extra-positional",
			args:     []string{"gen", "tex", "noise", "-o", outPath, "extra.png"},
			wantCode: clikit.ExitUsage,
		},
		{
			name:     "invalid-mode",
			args:     []string{"gen", "tex", "noise", "-o", outPath, "-type", "simplex", "-json"},
			wantCode: clikit.ExitUsage,
		},
		{
			name:     "invalid-width",
			args:     []string{"gen", "tex", "noise", "-o", outPath, "-width", "8"},
			wantCode: clikit.ExitUsage,
		},
		{
			name:     "invalid-height",
			args:     []string{"gen", "tex", "noise", "-o", outPath, "-height", "8192"},
			wantCode: clikit.ExitUsage,
		},
		{
			name:     "invalid-scale",
			args:     []string{"gen", "tex", "noise", "-o", outPath, "-scale", "0"},
			wantCode: clikit.ExitUsage,
		},
		{
			name:     "invalid-octaves",
			args:     []string{"gen", "tex", "noise", "-o", outPath, "-octaves", "9"},
			wantCode: clikit.ExitUsage,
		},
		{
			name:     "invalid-persistence",
			args:     []string{"gen", "tex", "noise", "-o", outPath, "-gain", "0"},
			wantCode: clikit.ExitUsage,
		},
		{
			name:     "invalid-lacunarity",
			args:     []string{"gen", "tex", "noise", "-o", outPath, "-lacunarity", "5"},
			wantCode: clikit.ExitUsage,
		},
		{
			name:     "invalid-warp",
			args:     []string{"gen", "tex", "noise", "-o", outPath, "-warp", "4.5"},
			wantCode: clikit.ExitUsage,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			code := runPerlin(tc.args, nil, &stdout, &stderr)
			if code != tc.wantCode {
				t.Fatalf("exit %d, want %d (stdout=%q stderr=%q)", code, tc.wantCode, stdout.String(), stderr.String())
			}
		})
	}
}
