package clitest1

import (
	"bytes"
	"encoding/json"
	"image"
	"image/draw"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassetgraph"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediacore"
)

// The fixture: a box on a pivot that spins 360 degrees per second about Y, three frames at 12 fps, rendered at 32x18.
const (
	SpinScene = "testdata/spin.scene.yaml"
	SpinAnim  = "testdata/spin.cutscene.yaml"
	BadAnim   = "testdata/bad.cutscene.yaml"
	// spinAnimation is the animation file spinAnim plays, as the manifest names it.
	SpinAnimation = "testdata/spin.animation.yaml"
	TinySize      = "32x18"
)

// runApp runs kiln with args on an app whose lookPath is lookPath.
func RunApp(t *testing.T, lookPath func(string) (string, error), args ...string) (code int, stdout, stderr string) {
	t.Helper()
	var out, errOut bytes.Buffer
	code = cliassetgraph.InternalRun(args, &cliassemble2.App{Stdin: strings.NewReader(""), Stdout: &out, Stderr: &errOut, LookPath: lookPath})
	return code, out.String(), errOut.String()
}

// decodeOne decodes stdout as exactly one JSON document into v.
func DecodeOne(t *testing.T, stdout string, v any) {
	t.Helper()
	dec := json.NewDecoder(strings.NewReader(stdout))
	if err := dec.Decode(v); err != nil {
		t.Fatalf("stdout is not JSON: %v\n%s", err, stdout)
	}
	if dec.More() {
		t.Fatalf("stdout holds more than one JSON value:\n%s", stdout)
	}
}

// readPNG decodes the PNG at path as RGBA.
func ReadPNG(t *testing.T, path string) *image.RGBA {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	img, _, err := image.Decode(f)
	if err != nil {
		t.Fatalf("%s: %v", path, err)
	}
	if rgba, ok := img.(*image.RGBA); ok {
		return rgba
	}
	rgba := image.NewRGBA(img.Bounds())
	draw.Draw(rgba, rgba.Bounds(), img, img.Bounds().Min, draw.Src)
	return rgba
}

// frameFiles returns the frame-*.png names in dir, sorted.
func FrameFiles(t *testing.T, dir string) []string {
	t.Helper()
	names, err := filepath.Glob(filepath.Join(dir, "frame-*.png"))
	if err != nil {
		t.Fatal(err)
	}
	for i, n := range names {
		names[i] = filepath.Base(n)
	}
	slices.Sort(names)
	return names
}

func Exists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

// hashes maps each rendered frame of m to its pixel hash.
func Hashes(m mediacore.Manifest) map[int]string {
	h := map[int]string{}
	for _, f := range m.Rendered {
		h[f.Frame] = f.PixelSHA256
	}
	return h
}
