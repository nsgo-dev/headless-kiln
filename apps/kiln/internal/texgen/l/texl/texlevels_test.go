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

func TestTexLevelsCLIOperations(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "in.png")
	src := image.NewNRGBA(image.Rect(0, 0, 32, 4))
	for y := range 4 {
		for x := range 32 {
			v := uint8(77 + (x*76)/31) // ~[0.3..0.6]
			src.SetNRGBA(x, y, color.NRGBA{R: v, G: 128, B: 200, A: 220})
		}
	}
	clikittest.WriteNRGBA(t, inPath, src)

	// Auto-levels + -json on RGB.
	autoOut := filepath.Join(dir, "auto.png")
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"texlevels", inPath, "-auto", "-auto-clip", "0.0", "-json", "-o", autoOut}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("texlevels auto exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}
	var doc tlvlResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "texlevels" || doc.Width != 32 || doc.Height != 4 || doc.Channel != "rgb" || doc.Output != autoOut {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if doc.MinAfter != 0 || doc.MaxAfter != 1 {
		t.Fatalf("expected stretched [0,1], got [%f,%f]", doc.MinAfter, doc.MaxAfter)
	}
	gotAuto := clikittest.ReadNRGBA(t, autoOut)
	if gotAuto.NRGBAAt(0, 0).A != 220 {
		t.Fatalf("expected alpha preserved at 220, got %d", gotAuto.NRGBAAt(0, 0).A)
	}

	// Single-channel roughness remap (-channel g) + text output.
	chOut := filepath.Join(dir, "ch_g.png")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{"texlevels", inPath, "-channel", "g", "-gamma", "2.0", "-out-black", "0.2", "-out-white", "0.8", "-o", chOut}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("texlevels channel g exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), chOut) {
		t.Fatalf("expected output path in stdout, got %q", stdout.String())
	}
	gotCh := clikittest.ReadNRGBA(t, chOut)
	p := gotCh.NRGBAAt(0, 0)
	if p.R != 77 || p.B != 200 || p.A != 220 {
		t.Fatalf("expected R=77 B=200 A=220 untouched, got %+v", p)
	}
	if p.G == 128 {
		t.Fatalf("expected G channel remapped, still 128")
	}
}

func TestTexLevelsCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "in.png")
	outPath := filepath.Join(dir, "out.png")
	clikittest.WriteNRGBA(t, inPath, clikittest.SolidNRGBA(4, 4, color.NRGBA{R: 128, G: 128, B: 128, A: 255}))

	cases := [][]string{
		{"texlevels"},
		{"texlevels", inPath},
		{"texlevels", inPath, "-in-black", "0.8", "-in-white", "0.2", "-o", outPath},
		{"texlevels", inPath, "-in-black", "0.5", "-in-white", "0.5", "-o", outPath},
		{"texlevels", inPath, "-in-black", "-0.1", "-o", outPath},
		{"texlevels", inPath, "-in-white", "1.5", "-o", outPath},
		{"texlevels", inPath, "-gamma", "0.01", "-o", outPath},
		{"texlevels", inPath, "-gamma", "15", "-o", outPath},
		{"texlevels", inPath, "-out-black", "-0.1", "-o", outPath},
		{"texlevels", inPath, "-out-white", "1.2", "-o", outPath},
		{"texlevels", inPath, "-auto", "-auto-clip", "0.5", "-o", outPath},
		{"texlevels", inPath, "-channel", "invalid", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
