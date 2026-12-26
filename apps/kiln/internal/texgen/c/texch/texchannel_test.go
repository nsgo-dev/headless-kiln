package texch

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

func TestTexChanCLISwizzleAndNormalOps(t *testing.T) {
	dir := t.TempDir()

	srcPath := filepath.Join(dir, "src.png")
	clikittest.WriteNRGBA(t, srcPath, clikittest.SolidNRGBA(8, 8, color.NRGBA{R: 200, G: 100, B: 50, A: 180}))

	maskPath := filepath.Join(dir, "mask.png")
	clikittest.WriteNRGBA(t, maskPath, clikittest.SolidNRGBA(4, 4, color.NRGBA{R: 90, G: 90, B: 90, A: 255}))

	// Swizzle + alpha injection + JSON output.
	outSwizzle := filepath.Join(dir, "swizzled.png")
	var stdout, stderr bytes.Buffer
	code := Run([]string{"texchannel", srcPath, "-swizzle", "bgra", "-alpha", maskPath, "-json", "-o", outSwizzle}, nil, &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("swizzle exit %d: stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}
	var doc tchnResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "texchannel" || doc.Swizzle != "bgra" || !doc.AlphaInjected || doc.Width != 8 || doc.Height != 8 {
		t.Fatalf("unexpected json result: %+v", doc)
	}
	got := clikittest.ReadNRGBA(t, outSwizzle).NRGBAAt(4, 4)
	if got != (color.NRGBA{R: 50, G: 100, B: 200, A: 90}) {
		t.Fatalf("swizzled pixel = %+v, want {50 100 200 90}", got)
	}

	// Normal map flip-normal-y + renormalize + plain text output.
	normalPath := filepath.Join(dir, "normal.png")
	clikittest.WriteNRGBA(t, normalPath, clikittest.SolidNRGBA(4, 4, color.NRGBA{R: 210, G: 180, B: 200, A: 255}))
	outNorm := filepath.Join(dir, "normal_dx.png")
	stdout.Reset()
	stderr.Reset()
	code = Run([]string{"texchannel", normalPath, "-flip-y", "-renormalize", "-o", outNorm}, nil, &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("normal exit %d: stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "flip-normal-y") || !strings.Contains(stdout.String(), "renormalized") {
		t.Fatalf("unexpected plain output: %q", stdout.String())
	}
	np := clikittest.ReadNRGBA(t, outNorm).NRGBAAt(2, 2)
	nx := float64(np.R)/255.0*2.0 - 1.0
	ny := float64(np.G)/255.0*2.0 - 1.0
	nz := float64(np.B)/255.0*2.0 - 1.0
	if l := math.Sqrt(nx*nx + ny*ny + nz*nz); math.Abs(l-1.0) > 0.02 || ny >= 0 {
		t.Fatalf("unexpected renormalized flipped normal %+v (len=%.4f ny=%.4f)", np, l, ny)
	}

	// Premultiply -> Unpremultiply round-trip.
	outPre := filepath.Join(dir, "premul.png")
	outUnpre := filepath.Join(dir, "unpremul.png")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{"texchannel", srcPath, "-premul", "-o", outPre}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("premul exit %d: stderr=%s", code, stderr.String())
	}
	if p := clikittest.ReadNRGBA(t, outPre).NRGBAAt(0, 0); p.R >= 200 {
		t.Fatalf("expected premultiplied R < 200, got %+v", p)
	}
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{"texchannel", outPre, "-unpremul", "-o", outUnpre}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("unpremul exit %d: stderr=%s", code, stderr.String())
	}
	up := clikittest.ReadNRGBA(t, outUnpre).NRGBAAt(0, 0)
	if math.Abs(float64(up.R)-200) > 2 || math.Abs(float64(up.G)-100) > 2 || math.Abs(float64(up.B)-50) > 2 {
		t.Fatalf("unpremul round-trip = %+v, want ~{200 100 50 180}", up)
	}
}

func TestTexChanCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "in.png")
	outPath := filepath.Join(dir, "out.png")
	clikittest.WriteNRGBA(t, inPath, image.NewNRGBA(image.Rect(0, 0, 2, 2)))

	cases := [][]string{
		{"texchannel"},
		{"texchannel", inPath},
		{"texchannel", inPath, "-swizzle", "rgb", "-o", outPath},
		{"texchannel", inPath, "-swizzle", "rgza", "-o", outPath},
		{"texchannel", inPath, "-premul", "-unpremul", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("Run(%v) = %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}

// TestTexChanCLIExpressionsInvertAndLinear covers the channel expressions and inversion that kiln texchannel and kiln texinvert had before they were merged into texchannel.
func TestTexChanCLIExpressionsInvertAndLinear(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "in.png")
	src := image.NewNRGBA(image.Rect(0, 0, 2, 1))
	src.SetNRGBA(0, 0, color.NRGBA{R: 100, G: 200, B: 50, A: 120})
	src.SetNRGBA(1, 0, color.NRGBA{R: 30, G: 90, B: 180, A: 210})
	clikittest.WriteNRGBA(t, inPath, src)

	run := func(args ...string) (int, string, string) {
		t.Helper()
		var stdout, stderr bytes.Buffer
		code := Run(append([]string{"texchannel", inPath}, args...), nil, &stdout, &stderr)
		return code, stdout.String(), stderr.String()
	}

	// Per-channel expressions with a constant and the 1- and ! prefixes.
	exprOut := filepath.Join(dir, "expr.png")
	code, stdout, stderr := run("-r", "1-g", "-g", "luma", "-b", "!0.25", "-a", "1", "-o", exprOut, "-json")
	if code != ExitOK {
		t.Fatalf("expressions exit %d: %s", code, stderr)
	}
	var doc tchnResult
	if err := json.Unmarshal([]byte(stdout), &doc); err != nil {
		t.Fatal(err)
	}
	if want := []string{"1-g", "luma", "0.75", "1"}; strings.Join(doc.Channels, ",") != strings.Join(want, ",") {
		t.Fatalf("channels = %v, want %v", doc.Channels, want)
	}
	luma := uint8(math.Round((0.2126*100 + 0.7152*200 + 0.0722*50)))
	if got := clikittest.ReadNRGBA(t, exprOut).NRGBAAt(0, 0); got != (color.NRGBA{R: 55, G: luma, B: 191, A: 255}) {
		t.Fatalf("expression pixel = %+v, want {55 %d 191 255}", got, luma)
	}

	// avg, min and max of RGB, an expression replacing one -swizzle token, and -invert-channels after both.
	redOut := filepath.Join(dir, "reducers.png")
	if code, _, stderr := run("-swizzle", "bgra", "-r", "avg", "-g", "min", "-invert-channels", "rg", "-o", redOut); code != ExitOK {
		t.Fatalf("reducers exit %d: %s", code, stderr)
	}
	if got := clikittest.ReadNRGBA(t, redOut).NRGBAAt(1, 0); got != (color.NRGBA{R: 155, G: 225, B: 30, A: 210}) {
		t.Fatalf("reducer pixel = %+v, want {155 225 30 210}", got)
	}

	// -linear inverts colour in linear space and alpha as stored; without the new flags the text output stays as it was.
	linOut := filepath.Join(dir, "linear.png")
	code, stdout, stderr = run("-invert-channels", "rgba", "-linear", "-o", linOut)
	if code != ExitOK {
		t.Fatalf("linear exit %d: %s", code, stderr)
	}
	if !strings.Contains(stdout, "channels=1-r,1-g,1-b,1-a, linear)") {
		t.Fatalf("linear text output = %q", stdout)
	}
	lin := clikittest.ReadNRGBA(t, linOut).NRGBAAt(0, 0)
	// sRGB 200 is 0.578 linear, so its linear inverse 0.422 encodes to about 172 rather than 55.
	if lin.G < 168 || lin.G > 176 || lin.A != 135 {
		t.Fatalf("linear pixel = %+v, want G about 172 and A 135", lin)
	}
	plainOut := filepath.Join(dir, "plain.png")
	if code, stdout, _ := run("-flip-y", "-o", plainOut); code != ExitOK || strings.Contains(stdout, "channels=") || strings.Contains(stdout, ", linear") {
		t.Fatalf("plain run: exit %d, stdout %q", code, stdout)
	}

	for _, args := range [][]string{
		{"-r", "foo", "-o", plainOut},
		{"-g", "1.5", "-o", plainOut},
		{"-b", "1-", "-o", plainOut},
		{"-invert-channels", "rx", "-o", plainOut},
	} {
		if code, _, _ := run(args...); code != ExitUsage {
			t.Errorf("texchannel %v: exit %d, want ExitUsage", args, code)
		}
	}
}
