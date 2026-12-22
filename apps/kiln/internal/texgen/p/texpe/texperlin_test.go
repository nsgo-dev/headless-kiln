package texpe

import (
	"bytes"
	"encoding/json"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit/clikittest"
	"path/filepath"
	"strings"
	"testing"
)

func TestTexPerlinCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "warped.png")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "tex", "perlin",
		"-out", outPath,
		"-width", "96",
		"-height", "64",
		"-mode", "warped",
		"-scale", "6",
		"-octaves", "5",
		"-persistence", "0.55",
		"-lacunarity", "2",
		"-warp", "0.6",
		"-normalize=true",
		"-invert=false",
		"-seed", "17",
		"-json",
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("texperlin exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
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
	if code := Run([]string{
		"gen", "tex", "perlin",
		"-out", rgbOut,
		"-width", "64",
		"-height", "64",
		"-mode", "rgb",
		"-seed", "3",
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("texperlin plain mode exit %d, stderr=%s", code, stderr.String())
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
			args:     []string{"gen", "tex", "perlin", "-mode", "fbm"},
			wantCode: ExitUsage,
		},
		{
			name:     "extra-positional",
			args:     []string{"gen", "tex", "perlin", "-out", outPath, "extra.png"},
			wantCode: ExitUsage,
		},
		{
			name:     "invalid-mode",
			args:     []string{"gen", "tex", "perlin", "-out", outPath, "-mode", "simplex", "-json"},
			wantCode: ExitUsage,
		},
		{
			name:     "invalid-width",
			args:     []string{"gen", "tex", "perlin", "-out", outPath, "-width", "8"},
			wantCode: ExitUsage,
		},
		{
			name:     "invalid-height",
			args:     []string{"gen", "tex", "perlin", "-out", outPath, "-height", "8192"},
			wantCode: ExitUsage,
		},
		{
			name:     "invalid-scale",
			args:     []string{"gen", "tex", "perlin", "-out", outPath, "-scale", "0"},
			wantCode: ExitUsage,
		},
		{
			name:     "invalid-octaves",
			args:     []string{"gen", "tex", "perlin", "-out", outPath, "-octaves", "9"},
			wantCode: ExitUsage,
		},
		{
			name:     "invalid-persistence",
			args:     []string{"gen", "tex", "perlin", "-out", outPath, "-persistence", "0"},
			wantCode: ExitUsage,
		},
		{
			name:     "invalid-lacunarity",
			args:     []string{"gen", "tex", "perlin", "-out", outPath, "-lacunarity", "5"},
			wantCode: ExitUsage,
		},
		{
			name:     "invalid-warp",
			args:     []string{"gen", "tex", "perlin", "-out", outPath, "-warp", "4.5"},
			wantCode: ExitUsage,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			code := Run(tc.args, nil, &stdout, &stderr)
			if code != tc.wantCode {
				t.Fatalf("exit %d, want %d (stdout=%q stderr=%q)", code, tc.wantCode, stdout.String(), stderr.String())
			}
		})
	}
}
