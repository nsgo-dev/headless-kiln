package texsp

import (
	"bytes"
	"encoding/json"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit/clikittest"
	"image"
	"image/color"
	"math"
	"path/filepath"
	"strings"
	"testing"
)

func tsplTestHeightmap(w, h int) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		v := uint8(math.Round(255.0 * float64(y) / float64(max(1, h-1))))
		for x := range w {
			val := v
			if x == w/2 {
				val = 255
			}
			img.SetNRGBA(x, y, color.NRGBA{R: val, G: val, B: val, A: 255})
		}
	}
	return img
}

func TestTexSplatCLIOperations(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "height.png")
	clikittest.WriteNRGBA(t, inPath, tsplTestHeightmap(24, 24))

	// Default alpine preset with JSON output.
	outAlpine := filepath.Join(dir, "splat_alpine.png")
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"texsplat", inPath,
		"-o", outAlpine,
		"-json",
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("texsplat alpine exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc tsplResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "texsplat" || doc.Width != 24 || doc.Height != 24 ||
		doc.Preset != "alpine" || doc.Output != outAlpine || doc.MeanSlope <= 0 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	covSum := doc.RockCoverage + doc.GrassCoverage + doc.SandCoverage + doc.SnowCoverage
	if math.Abs(covSum-1.0) > 1e-4 {
		t.Fatalf("coverage sum = %f, want ~1.0 (doc=%+v)", covSum, doc)
	}

	gotAlpine := clikittest.ReadNRGBA(t, outAlpine)
	for y := range 24 {
		for x := range 24 {
			c := gotAlpine.NRGBAAt(x, y)
			if sum := int(c.R) + int(c.G) + int(c.B) + int(c.A); sum != 255 {
				t.Fatalf("pixel (%d,%d) RGBA=%v sums to %d, want 255", x, y, c, sum)
			}
		}
	}

	// Desert preset with explicit -rock-slope override and text output.
	outDesert := filepath.Join(dir, "splat_desert.png")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"texsplat", inPath,
		"-preset", "desert",
		"-rock-slope", "0.45",
		"-wrap",
		"-seed", "7",
		"-o", outDesert,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("texsplat desert exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outDesert) ||
		!strings.Contains(stdout.String(), "preset=desert") ||
		!strings.Contains(stdout.String(), "meanSlope=") {
		t.Fatalf("unexpected text output: %q", stdout.String())
	}

	// Verify desert preset defaults are applied unless overridden.
	outDesertJSON := filepath.Join(dir, "splat_desert_json.png")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"texsplat", inPath,
		"-preset", "desert",
		"-rock-slope", "0.45",
		"-o", outDesertJSON,
		"-json",
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("texsplat desert json exit %d, stderr=%s", code, stderr.String())
	}
	var desertDoc tsplResult
	if err := json.Unmarshal(stdout.Bytes(), &desertDoc); err != nil {
		t.Fatalf("unmarshal desert json: %v", err)
	}
	if desertDoc.Preset != "desert" || desertDoc.SandHeight != 0.68 || desertDoc.RockSlope != 0.45 {
		t.Fatalf("unexpected desert doc: %+v", desertDoc)
	}
}

func TestTexSplatCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "in.png")
	outPath := filepath.Join(dir, "out.png")
	clikittest.WriteNRGBA(t, inPath, tsplTestHeightmap(8, 8))

	cases := [][]string{
		{"texsplat"},
		{"texsplat", inPath},
		{"texsplat", inPath, "-preset", "mars", "-o", outPath},
		{"texsplat", inPath, "-sand-height", "-0.1", "-o", outPath},
		{"texsplat", inPath, "-sand-height", "1.5", "-o", outPath},
		{"texsplat", inPath, "-snow-height", "-0.1", "-o", outPath},
		{"texsplat", inPath, "-snow-height", "1.2", "-o", outPath},
		{"texsplat", inPath, "-sand-height", "0.8", "-snow-height", "0.3", "-o", outPath},
		{"texsplat", inPath, "-rock-slope", "-0.1", "-o", outPath},
		{"texsplat", inPath, "-rock-slope", "1.5", "-o", outPath},
		{"texsplat", inPath, "-blend", "0.001", "-o", outPath},
		{"texsplat", inPath, "-blend", "0.9", "-o", outPath},
		{"texsplat", inPath, "-strength", "0.05", "-o", outPath},
		{"texsplat", inPath, "-strength", "25", "-o", outPath},
		{"texsplat", inPath, "-noise", "-0.1", "-o", outPath},
		{"texsplat", inPath, "-noise", "0.8", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
