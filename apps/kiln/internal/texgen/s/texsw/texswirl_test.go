package texsw

import (
	"bytes"
	"encoding/json"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit/clikittest"
	"image"
	"image/color"
	"path/filepath"
	"strings"
	"testing"
)

func TestTexSwirlCLIOperations(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "input.png")
	src := image.NewNRGBA(image.Rect(0, 0, 48, 32))
	for y := range 32 {
		for x := range 48 {
			r := uint8((x * 255) / 47)
			g := uint8((y * 255) / 31)
			b := uint8((((x/6 + y/6) % 2) * 200) + 25)
			src.SetNRGBA(x, y, color.NRGBA{R: r, G: g, B: b, A: 255})
		}
	}
	clikittest.WriteNRGBA(t, inPath, src)

	// JSON output in swirl mode.
	swirlOut := filepath.Join(dir, "swirl.png")
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"texswirl", inPath,
		"-mode", "swirl",
		"-angle", "240",
		"-radius", "0.6",
		"-cx", "0.5",
		"-cy", "0.5",
		"-edge", "clamp",
		"-mix", "1.0",
		"-o", swirlOut,
		"-json",
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("texswirl swirl exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc tswrResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "texswirl" || doc.Width != 48 || doc.Height != 32 ||
		doc.Mode != "swirl" || doc.Angle != 240 || doc.Radius != 0.6 ||
		doc.MaxDisplacementPx <= 0 || doc.MeanDelta <= 0 || doc.Output != swirlOut {
		t.Fatalf("unexpected doc: %+v", doc)
	}

	gotSwirl := clikittest.ReadNRGBA(t, swirlOut)
	if bytes.Equal(gotSwirl.Pix, src.Pix) {
		t.Fatal("expected swirl output pixels to differ from input")
	}

	// Text output in barrel mode with transparent edges.
	barrelOut := filepath.Join(dir, "barrel.png")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"texswirl", inPath,
		"-mode", "barrel",
		"-strength", "1.0",
		"-edge", "transparent",
		"-o", barrelOut,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("texswirl barrel exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), barrelOut) ||
		!strings.Contains(stdout.String(), "mode=barrel") {
		t.Fatalf("unexpected text output: %q", stdout.String())
	}
	gotBarrel := clikittest.ReadNRGBA(t, barrelOut)
	if gotBarrel.NRGBAAt(0, 0).A != 0 {
		t.Fatalf("expected transparent barrel corner alpha=0, got %d", gotBarrel.NRGBAAt(0, 0).A)
	}

	// Identity check with -angle 0 in swirl mode.
	idOut := filepath.Join(dir, "identity.png")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"texswirl", inPath,
		"-mode", "swirl",
		"-angle", "0",
		"-o", idOut,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("texswirl identity exit %d, stderr=%s", code, stderr.String())
	}
	gotID := clikittest.ReadNRGBA(t, idOut)
	if !bytes.Equal(gotID.Pix, src.Pix) {
		t.Fatal("expected -angle 0 CLI output to match input pixels")
	}
}

func TestTexSwirlCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "in.png")
	outPath := filepath.Join(dir, "out.png")
	clikittest.WriteNRGBA(t, inPath, clikittest.SolidNRGBA(8, 8, color.NRGBA{R: 128, G: 128, B: 128, A: 255}))

	cases := [][]string{
		{"texswirl"},
		{"texswirl", inPath},
		{"texswirl", inPath, "-mode", "vortex", "-o", outPath},
		{"texswirl", inPath, "-angle", "-1500", "-o", outPath},
		{"texswirl", inPath, "-angle", "1500", "-o", outPath},
		{"texswirl", inPath, "-strength", "-2.5", "-o", outPath},
		{"texswirl", inPath, "-strength", "2.5", "-o", outPath},
		{"texswirl", inPath, "-radius", "0.01", "-o", outPath},
		{"texswirl", inPath, "-radius", "2.5", "-o", outPath},
		{"texswirl", inPath, "-frequency", "0.1", "-o", outPath},
		{"texswirl", inPath, "-frequency", "100", "-o", outPath},
		{"texswirl", inPath, "-edge", "mirror", "-o", outPath},
		{"texswirl", inPath, "-mix", "-0.1", "-o", outPath},
		{"texswirl", inPath, "-mix", "1.5", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}

	// Missing input file returns ExitFailed with JSON envelope when -json is set.
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"texswirl", filepath.Join(dir, "missing.png"),
		"-o", outPath,
		"-json",
	}, nil, &stdout, &stderr); code != ExitFailed {
		t.Fatalf("missing input: got exit %d, want ExitFailed (%d)", code, ExitFailed)
	}
	var failDoc clikit.Result
	if err := json.Unmarshal(stdout.Bytes(), &failDoc); err != nil {
		t.Fatalf("missing input json envelope: %v\n%s", err, stdout.String())
	}
	if failDoc.OK || failDoc.Command != "texswirl" || failDoc.Error == "" {
		t.Fatalf("unexpected failure envelope: %+v", failDoc)
	}
}
