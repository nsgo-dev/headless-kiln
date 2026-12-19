package texbl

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

func TestTexBloomCLIOperations(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "emissive.png")
	const w, h = 41, 41
	src := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			dx := x - 20
			dy := y - 20
			if dx*dx+dy*dy <= 4 {
				src.SetNRGBA(x, y, color.NRGBA{R: 255, G: 255, B: 255, A: 255})
			} else {
				src.SetNRGBA(x, y, color.NRGBA{R: 12, G: 14, B: 18, A: 255})
			}
		}
	}
	clikittest.WriteNRGBA(t, inPath, src)

	// Fog-glow with -json.
	glowOut := filepath.Join(dir, "glow.png")
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"texbloom", inPath,
		"-mode", "fog-glow",
		"-threshold", "0.6",
		"-soft-knee", "0.2",
		"-radius", "8",
		"-intensity", "1.4",
		"-tint", "#80C0FF",
		"-o", glowOut,
		"-json",
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("texbloom fog-glow exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc tblmResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "texbloom" || doc.Mode != "fog-glow" ||
		doc.Width != w || doc.Height != h || doc.Tint != "#80C0FF" || doc.Output != glowOut {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if doc.BrightPixelFraction <= 0 || doc.PeakBloom <= 0 {
		t.Fatalf("expected positive bright fraction and peak bloom, got %+v", doc)
	}
	gotGlow := clikittest.ReadNRGBA(t, glowOut)
	if gotGlow.NRGBAAt(25, 20).B <= 18 {
		t.Fatalf("expected tinted blue bloom halo around bright core, got %+v", gotGlow.NRGBAAt(25, 20))
	}

	// Streaks mode with -bloom-only and text output.
	streakOut := filepath.Join(dir, "streaks.png")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"texbloom", inPath,
		"-mode", "streaks",
		"-angle", "0",
		"-radius", "10",
		"-intensity", "2.0",
		"-bloom-only",
		"-o", streakOut,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("texbloom streaks exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), streakOut) || !strings.Contains(stdout.String(), "mode=streaks") {
		t.Fatalf("unexpected text output: %q", stdout.String())
	}
	gotStreak := clikittest.ReadNRGBA(t, streakOut)
	if gotStreak.NRGBAAt(27, 20).R <= gotStreak.NRGBAAt(20, 27).R {
		t.Fatalf("expected horizontal streak brighter than vertical offset")
	}

	// Star mode with -streaks 6 and -wrap.
	starOut := filepath.Join(dir, "star.png")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"texbloom", inPath,
		"-mode", "star",
		"-streaks", "6",
		"-angle", "15",
		"-radius", "9",
		"-wrap",
		"-o", starOut,
		"-json",
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("texbloom star exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}
	var starDoc tblmResult
	if err := json.Unmarshal(stdout.Bytes(), &starDoc); err != nil {
		t.Fatalf("unmarshal star json: %v\n%s", err, stdout.String())
	}
	if !starDoc.OK || starDoc.Mode != "star" || starDoc.Streaks != 6 || !starDoc.Wrap {
		t.Fatalf("unexpected star doc: %+v", starDoc)
	}
}

func TestTexBloomCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "in.png")
	outPath := filepath.Join(dir, "out.png")
	clikittest.WriteNRGBA(t, inPath, clikittest.SolidNRGBA(8, 8, color.NRGBA{R: 128, G: 128, B: 128, A: 255}))

	cases := [][]string{
		{"texbloom"},
		{"texbloom", inPath},
		{"texbloom", inPath, "-mode", "unknown", "-o", outPath},
		{"texbloom", inPath, "-threshold", "-0.1", "-o", outPath},
		{"texbloom", inPath, "-threshold", "1.5", "-o", outPath},
		{"texbloom", inPath, "-soft-knee", "-0.1", "-o", outPath},
		{"texbloom", inPath, "-soft-knee", "1.2", "-o", outPath},
		{"texbloom", inPath, "-radius", "0.5", "-o", outPath},
		{"texbloom", inPath, "-radius", "200", "-o", outPath},
		{"texbloom", inPath, "-intensity", "-1", "-o", outPath},
		{"texbloom", inPath, "-intensity", "6", "-o", outPath},
		{"texbloom", inPath, "-streaks", "0", "-o", outPath},
		{"texbloom", inPath, "-streaks", "9", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
