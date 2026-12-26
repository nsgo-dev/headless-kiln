package texl

import (
	"bytes"
	"encoding/json"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit/clikittest"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatrimsheet"
	"image"
	"image/color"
	"os"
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
		{"texlut", "-mode", "gen", "-size", "1", "-o", outPath},
		{"texlut", "-mode", "gen", "-size", "66", "-o", outPath},
		{"texlut", "-mode", "gen", "-format", "hald", "-size", "15", "-o", outPath},
		{"texlut", "-mode", "gen", "-format", "cube", "-o", outPath},
		{"texlut", "-mode", "gen", "-o", filepath.Join(dir, "out.cube")},
		{"texlut", "-mode", "gen", "-format", "all", "-o", outPath},
		{"texlut", "-mode", "gen", "-preset", "nope", "-o", outPath},
		{"texlut", "-mode", "gen", "-lut", inPath, "-o", outPath},
		{"texlut", "-mode", "apply", "-preset", "noir-bw", "-o", outPath},
		{"texlut", inPath, "-mode", "apply", "-o", outPath},
		{"texlut", inPath, "-mode", "apply", "-lut", inPath, "-preset", "noir-bw", "-o", outPath},
		{"texlut", inPath, "-mode", "apply", "-preset", "noir-bw", "-mix", "1.5", "-o", outPath},
		{"texlut", inPath, "-mode", "apply", "-preset", "noir-bw", "-mix", "-0.1", "-o", outPath},
	}
	for _, args := range [][]string{
		{"-title", "Night"}, {"-lift", "1,2"}, {"-gamma", "0,1,1"}, {"-gain", "-1,1,1"}, {"-exposure", "11"}, {"-temperature", "2"}, {"-contrast", "-1"},
	} {
		cases = append(cases, append([]string{"texlut", "-mode", "gen", "-o", outPath}, args...))
	}
	for _, args := range [][]string{
		{"-preset", "noir", "-format", "strip"}, {"-preset", "noir", "-title", "Night"}, {"-preset", "noir", "-size", "66"},
		{"-lut", inPath, "-contrast", "1.2"}, {"-lut", inPath, "-size", "16"}, {"-lut", filepath.Join(dir, "look.cube")},
	} {
		cases = append(cases, append([]string{"texlut", inPath, "-o", outPath}, args...))
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}

func TestTexLUTCLIList(t *testing.T) {
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"texlut", "-list", "-json"}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("texlut -list -json exit %d, stderr=%s", code, stderr.String())
	}
	var doc tlutListResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal list json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "texlut" || len(doc.Presets) != len(mediatrimsheet.ColorLUTPresets()) {
		t.Fatalf("unexpected list doc: %+v", doc)
	}
	stdout.Reset()
	if code := Run([]string{"texlut", "-list"}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("texlut -list exit %d, stderr=%s", code, stderr.String())
	}
	for _, name := range mediatrimsheet.ColorLUTPresetNames() {
		if !strings.Contains(stdout.String(), name) {
			t.Errorf("texlut -list does not name %q", name)
		}
	}
}

// TestTexLUTCLICube checks the text of a .cube file against the one kiln lens wrote for the same look before it was merged into texlut.
func TestTexLUTCLICube(t *testing.T) {
	out := filepath.Join(t.TempDir(), "night.cube")
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"texlut", "-mode", "gen", "-format", "cube", "-preset", "filmic", "-size", "2", "-title", "Night City", "-json", "-o", out}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("texlut -format cube exit %d, stderr=%s", code, stderr.String())
	}
	var doc tlutResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal cube json: %v\n%s", err, stdout.String())
	}
	if doc.Format != mediatrimsheet.LUTFormatCube || doc.LUTSize != 2 || doc.Output != out {
		t.Fatalf("unexpected cube doc: %+v", doc)
	}
	got, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	want := `TITLE "Night City"
DOMAIN_MIN 0.000000 0.000000 0.000000
DOMAIN_MAX 1.000000 1.000000 1.000000
LUT_3D_SIZE 2
0.000000 0.015061 0.046861
1.000000 0.000000 0.014357
0.000000 1.000000 0.000000
1.000000 1.000000 0.000000
0.000000 0.008907 1.000000
1.000000 0.000000 1.000000
0.000000 1.000000 0.985035
1.000000 1.000000 0.952495`
	if strings.TrimSpace(string(got)) != want {
		t.Fatalf("cube file:\n%s\nwant:\n%s", got, want)
	}
}
