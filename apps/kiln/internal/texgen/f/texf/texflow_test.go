package texf

import (
	"bytes"
	"encoding/json"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit/clikittest"
	"path/filepath"
	"strings"
	"testing"
)

func TestTexFlowCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "curl.png")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "tex", "flow",
		"-mode", "curl",
		"-size", "96x64",
		"-scale", "4",
		"-octaves", "3",
		"-strength", "0.9",
		"-seed", "7",
		"-o", outPath,
		"-json",
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen tex flow exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc tflwResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Mode != "curl" || doc.Width != 96 || doc.Height != 64 || doc.Scale != 4 || doc.Octaves != 3 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if doc.Output != outPath {
		t.Fatalf("unexpected output path: %+v", doc)
	}
	if doc.SeamMAE > 0.1 || doc.MeanDivergence > 0.5 {
		t.Fatalf("unexpectedly high curl seam/divergence: seam=%.4f div=%.4f", doc.SeamMAE, doc.MeanDivergence)
	}

	got := clikittest.ReadNRGBA(t, outPath)
	if got.Bounds().Dx() != 96 || got.Bounds().Dy() != 64 {
		t.Fatalf("unexpected image size: %v", got.Bounds())
	}

	// Text mode with vortex, flip-y, blue-speed=false, and square -size.
	vortexOut := filepath.Join(dir, "vortex.png")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "tex", "flow",
		"-mode", "vortex",
		"-size", "64",
		"-spiral", "0.3",
		"-center-x", "0.4",
		"-center-y", "0.6",
		"-directx",
		"-blue-speed=false",
		"-o", vortexOut,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen tex flow text mode exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), vortexOut) || !strings.Contains(stdout.String(), "vortex 64x64") {
		t.Fatalf("unexpected text stdout: %q", stdout.String())
	}

	vortexImg := clikittest.ReadNRGBA(t, vortexOut)
	if vortexImg.Pix[2] != 128 {
		t.Fatalf("expected blue channel 128 with -blue-speed=false, got %d", vortexImg.Pix[2])
	}
}

func TestTexFlowCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.png")

	cases := [][]string{
		{"gen", "tex", "flow"},
		{"gen", "tex", "flow", "extra-arg", "-o", outPath},
		{"gen", "tex", "flow", "-mode", "unknown", "-o", outPath},
		{"gen", "tex", "flow", "-width", "8", "-o", outPath},
		{"gen", "tex", "flow", "-height", "4097", "-o", outPath},
		{"gen", "tex", "flow", "-size", "not-a-size", "-o", outPath},
		{"gen", "tex", "flow", "-size", "8x8", "-o", outPath},
		{"gen", "tex", "flow", "-scale", "0", "-o", outPath},
		{"gen", "tex", "flow", "-scale", "100", "-o", outPath},
		{"gen", "tex", "flow", "-octaves", "0", "-o", outPath},
		{"gen", "tex", "flow", "-octaves", "9", "-o", outPath},
		{"gen", "tex", "flow", "-strength", "0", "-o", outPath},
		{"gen", "tex", "flow", "-strength", "-17", "-o", outPath},
		{"gen", "tex", "flow", "-turbulence", "-0.1", "-o", outPath},
		{"gen", "tex", "flow", "-spiral", "-1.5", "-o", outPath},
		{"gen", "tex", "flow", "-spiral", "1.5", "-o", outPath},
		{"gen", "tex", "flow", "-center-x", "-0.1", "-o", outPath},
		{"gen", "tex", "flow", "-center-y", "1.5", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}

// TestTexFlowWavesAndReversedFlow covers what kiln texflowmap had before it was merged into texflow: the waves mode, a negative -strength that reverses the flow, eight octaves and the speed-free blue channel.
func TestTexFlowWavesAndReversedFlow(t *testing.T) {
	dir := t.TempDir()
	run := func(name string, args ...string) (tflwResult, string) {
		t.Helper()
		out := filepath.Join(dir, name)
		var stdout, stderr bytes.Buffer
		if code := Run(append([]string{"gen", "tex", "flow", "-size", "32", "-o", out, "-json"}, args...), nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("gen tex flow %v: exit %d, stderr=%s", args, code, stderr.String())
		}
		var doc tflwResult
		if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
			t.Fatal(err)
		}
		return doc, out
	}

	waves, wavesPath := run("waves.png", "-mode", "waves", "-blue-speed=false")
	if waves.Mode != "waves" || waves.MeanSpeed <= 0.05 || waves.SeamMAE > 0.08 {
		t.Fatalf("waves report = %+v", waves.TexFlowReport)
	}
	img := clikittest.ReadNRGBA(t, wavesPath)
	for i := 2; i < len(img.Pix); i += 4 {
		if img.Pix[i] != 128 {
			t.Fatalf("-blue-speed=false wrote blue %d, want 128", img.Pix[i])
		}
	}

	// River at angle 0 flows +X; a negative strength flows -X.
	_, fwd := run("fwd.png", "-mode", "river", "-turbulence", "0")
	_, back := run("back.png", "-mode", "river", "-turbulence", "0", "-strength", "-1")
	if f, b := clikittest.ReadNRGBA(t, fwd).NRGBAAt(3, 3), clikittest.ReadNRGBA(t, back).NRGBAAt(3, 3); f.R != 255 || b.R != 0 || f.G != 128 || b.G != 128 {
		t.Fatalf("river forward %+v, reversed %+v; want R 255 and 0 with G 128", f, b)
	}

	if doc, _ := run("oct8.png", "-octaves", "8"); doc.Octaves != 8 {
		t.Fatalf("-octaves 8 report = %+v", doc.TexFlowReport)
	}
}
