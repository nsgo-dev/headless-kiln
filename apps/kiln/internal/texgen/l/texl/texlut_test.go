package texl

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

func TestTexLUTCLIOperations(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "frame.png")
	src := image.NewNRGBA(image.Rect(0, 0, 16, 16))
	for y := range 16 {
		for x := range 16 {
			src.SetNRGBA(x, y, color.NRGBA{
				R: uint8(x * 17),
				G: uint8(y * 17),
				B: uint8(((x + y) % 16) * 17),
				A: uint8(100 + x*9),
			})
		}
	}
	clikittest.WriteNRGBA(t, inPath, src)

	// 1. Generate a 16^3 teal-orange strip LUT with -json.
	lutPath := filepath.Join(dir, "teal_orange.png")
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"texlut", "-mode", "gen", "-preset", "teal-orange", "-size", "16", "-json", "-o", lutPath}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("texlut gen exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}
	var genDoc tlutResult
	if err := json.Unmarshal(stdout.Bytes(), &genDoc); err != nil {
		t.Fatalf("unmarshal gen json: %v\n%s", err, stdout.String())
	}
	if !genDoc.OK || genDoc.Command != "texlut" || genDoc.Mode != "gen" || genDoc.Preset != "teal-orange" || genDoc.LUTSize != 16 || genDoc.Width != 256 || genDoc.Height != 16 || genDoc.Output != lutPath {
		t.Fatalf("unexpected gen doc: %+v", genDoc)
	}

	// 2. Apply the generated strip LUT to frame.png with -json.
	appliedPath := filepath.Join(dir, "applied.png")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{"texlut", inPath, "-mode", "apply", "-lut", lutPath, "-mix", "0.75", "-json", "-o", appliedPath}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("texlut apply -lut exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}
	var applyDoc tlutResult
	if err := json.Unmarshal(stdout.Bytes(), &applyDoc); err != nil {
		t.Fatalf("unmarshal apply json: %v\n%s", err, stdout.String())
	}
	if !applyDoc.OK || applyDoc.Mode != "apply" || applyDoc.LUT != lutPath || applyDoc.LUTSize != 16 || applyDoc.Width != 16 || applyDoc.Height != 16 || applyDoc.Strength != 0.75 {
		t.Fatalf("unexpected apply doc: %+v", applyDoc)
	}
	gotApplied := clikittest.ReadNRGBA(t, appliedPath)
	if gotApplied.NRGBAAt(3, 4).A != src.NRGBAAt(3, 4).A {
		t.Fatalf("expected alpha preserved by default")
	}

	// 3. Apply named preset directly (default mode is apply) and verify noir-bw grayscale.
	noirPath := filepath.Join(dir, "noir.png")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{"texlut", inPath, "-preset", "noir-bw", "-o", noirPath}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("texlut apply -preset exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), noirPath) {
		t.Fatalf("expected output path in stdout, got %q", stdout.String())
	}
	gotNoir := clikittest.ReadNRGBA(t, noirPath)
	c := gotNoir.NRGBAAt(12, 5)
	if c.R != c.G || c.G != c.B {
		t.Fatalf("expected grayscale noir-bw pixel, got %+v", c)
	}

	// 4. Apply with -mix 0 is identity.
	idPath := filepath.Join(dir, "id.png")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{"texlut", inPath, "-preset", "cyber-magenta", "-mix", "0", "-o", idPath}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("texlut strength 0 exit %d, stderr=%s", code, stderr.String())
	}
	gotID := clikittest.ReadNRGBA(t, idPath)
	if !bytes.Equal(src.Pix, gotID.Pix) {
		t.Fatalf("expected -mix 0 output to match input")
	}
}

func TestTexLUTCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "in.png")
	outPath := filepath.Join(dir, "out.png")
	clikittest.WriteNRGBA(t, inPath, clikittest.SolidNRGBA(4, 4, color.NRGBA{R: 128, G: 128, B: 128, A: 255}))

	cases := [][]string{
		{"texlut"},
		{"texlut", inPath},
		{"texlut", "-mode", "invalid", "-o", outPath},
		{"texlut", "-mode", "gen", inPath, "-o", outPath},
		{"texlut", "-mode", "gen", "-size", "3", "-o", outPath},
		{"texlut", "-mode", "gen", "-size", "65", "-o", outPath},
		{"texlut", "-mode", "gen", "-layout", "hald", "-size", "15", "-o", outPath},
		{"texlut", "-mode", "gen", "-layout", "cube", "-o", outPath},
		{"texlut", "-mode", "gen", "-preset", "nope", "-o", outPath},
		{"texlut", "-mode", "gen", "-lut", inPath, "-o", outPath},
		{"texlut", "-mode", "apply", "-preset", "noir-bw", "-o", outPath},
		{"texlut", inPath, "-mode", "apply", "-o", outPath},
		{"texlut", inPath, "-mode", "apply", "-lut", inPath, "-preset", "noir-bw", "-o", outPath},
		{"texlut", inPath, "-mode", "apply", "-preset", "noir-bw", "-mix", "1.5", "-o", outPath},
		{"texlut", inPath, "-mode", "apply", "-preset", "noir-bw", "-mix", "-0.1", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
