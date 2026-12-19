package texcu

import (
	"bytes"
	"encoding/json"
	"image"
	"image/color"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit/clikittest"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
)

func TestTexCubemapCLIOperations(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "sky_eq.png")

	// Create a simple 64x32 equirectangular sky PNG.
	eq := image.NewNRGBA(image.Rect(0, 0, 64, 32))
	for y := range 32 {
		c := color.NRGBA{R: 40, G: 120, B: 220, A: 255}
		if y >= 16 {
			c = color.NRGBA{R: 120, G: 90, B: 60, A: 255}
		}
		for x := range 64 {
			eq.SetNRGBA(x, y, c)
		}
	}
	if err := mediaexr.WritePNG(inPath, eq); err != nil {
		t.Fatalf("write input: %v", err)
	}

	// 1. hcross with -json
	hcrossOut := filepath.Join(dir, "sky_hcross.png")
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"texcubemap",
		"-in", inPath,
		"-out", hcrossOut,
		"-layout", "hcross",
		"-face-size", "16",
		"-filter", "bilinear",
		"-yaw", "45",
		"-json",
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("texcubemap hcross exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc tcbmResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "texcubemap" || doc.Layout != "hcross" ||
		doc.FaceSize != 16 || doc.OutWidth != 64 || doc.OutHeight != 48 ||
		doc.Filter != "bilinear" || doc.Yaw != 45 || doc.Output != hcrossOut {
		t.Fatalf("unexpected hcross doc: %+v", doc)
	}
	gotCross := clikittest.ReadNRGBA(t, hcrossOut)
	if gotCross.Bounds().Dx() != 64 || gotCross.Bounds().Dy() != 48 {
		t.Fatalf("unexpected hcross bounds: %v", gotCross.Bounds())
	}

	// 2. faces layout into -out-dir with -json
	facesDir := filepath.Join(dir, "faces_out")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"texcubemap",
		"-in", inPath,
		"-out-dir", facesDir,
		"-layout", "faces",
		"-face-size", "16",
		"-prefix", "dusk",
		"-json",
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("texcubemap faces exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}
	var fdoc tcbmResult
	if err := json.Unmarshal(stdout.Bytes(), &fdoc); err != nil {
		t.Fatalf("unmarshal faces json: %v\n%s", err, stdout.String())
	}
	if !fdoc.OK || fdoc.Layout != "faces" || fdoc.OutDir != facesDir || len(fdoc.Faces) != 6 {
		t.Fatalf("unexpected faces doc: %+v", fdoc)
	}
	for _, name := range fdoc.Faces {
		if _, err := os.Stat(filepath.Join(facesDir, name)); err != nil {
			t.Fatalf("missing face PNG %s: %v", name, err)
		}
	}

	// 3. Reverse equirect conversion in plain-text mode
	eqOut := filepath.Join(dir, "sky_back.png")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"texcubemap",
		"-in", hcrossOut,
		"-out", eqOut,
		"-layout", "equirect",
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("texcubemap equirect exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), eqOut) || !strings.Contains(stdout.String(), "layout=equirect") {
		t.Fatalf("unexpected text stdout: %q", stdout.String())
	}
	gotEq := clikittest.ReadNRGBA(t, eqOut)
	if gotEq.Bounds().Dx() != 32 || gotEq.Bounds().Dy() != 16 {
		t.Fatalf("unexpected equirect bounds: %v", gotEq.Bounds())
	}
}

func TestTexCubemapCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "in.png")
	outPath := filepath.Join(dir, "out.png")

	cases := [][]string{
		{"texcubemap"},
		{"texcubemap", "extra-arg", "-in", inPath, "-out", outPath},
		{"texcubemap", "-out", outPath},
		{"texcubemap", "-in", inPath},
		{"texcubemap", "-in", inPath, "-layout", "faces"},
		{"texcubemap", "-in", inPath, "-out", outPath, "-layout", "unknown"},
		{"texcubemap", "-in", inPath, "-out", outPath, "-filter", "lanczos"},
		{"texcubemap", "-in", inPath, "-out", outPath, "-face-size", "8"},
		{"texcubemap", "-in", inPath, "-out", outPath, "-face-size", "4096"},
		{"texcubemap", "-in", inPath, "-out-dir", dir, "-layout", "faces", "-prefix", "bad/prefix"},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
