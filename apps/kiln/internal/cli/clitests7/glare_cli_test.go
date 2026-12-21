package clitests7

import (
	"encoding/json"
	"fmt"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
)

// glareScene is a box lit by a directional light of intensity, with no tone mapping, so its face is brighter than 1.0 in linear light once intensity is high.
func glareScene(t *testing.T, dir string, intensity float64) string {
	t.Helper()
	return clitest1.WriteTestFile(t, filepath.Join(dir, fmt.Sprintf("glare%g.scene.yaml", intensity)), fmt.Sprintf(`version: 4
name: Glare
environment:
  ambientIntensity: 0
  tonemapping: none
layers:
  - name: main
    objects:
      - {id: cam, posZ: 6, camera: {fov: 40, current: true}}
      - {id: sun, posZ: 4, light: {kind: directional, color: '#ffffff', intensity: %g}}
      - {id: box, mesh: box, scaleX: 0.6, scaleY: 0.6, scaleZ: 0.6}
`, intensity))
}

func renderGlare(t *testing.T, scene, out string, args ...string) (*image.RGBA, string) {
	t.Helper()
	full := append([]string{"render", "-device", "cpu", "-size", "64x36", "-json", "-o", out}, args...)
	code, stdout, stderr := clitest1.RunCapture(t, append(full, scene)...)
	if code != clicore.ExitOK {
		t.Fatalf("render %v: exit %d: %s", args, code, stderr)
	}
	var doc climesh.RenderResult
	if err := json.Unmarshal([]byte(stdout), &doc); err != nil {
		t.Fatalf("render %v: %v", args, err)
	}
	if strings.HasSuffix(out, ".png") {
		return clitest1.ReadPNG(t, out), doc.PixelSHA256
	}
	return nil, doc.PixelSHA256
}

func TestRenderGlareHDR(t *testing.T) {
	dir := t.TempDir()
	bright := glareScene(t, dir, 12)
	// A threshold no pixel reaches renders the same float path with no glare: the reference.
	base, baseHash := renderGlare(t, bright, filepath.Join(dir, "base.png"), "-glare", "fog", "-glare-threshold", "1000")
	fog, fogHash := renderGlare(t, bright, filepath.Join(dir, "fog.png"), "-glare", "fog", "-glare-size", "6")
	if fogHash == baseHash {
		t.Fatal("-glare fog on a face brighter than 1.0 changed nothing")
	}
	lum := func(img *image.RGBA, x, y int) int {
		o := img.PixOffset(x, y)
		return int(img.Pix[o]) + int(img.Pix[o+1]) + int(img.Pix[o+2])
	}
	// The box covers the centre of the frame; the background just beside it brightens, the far corner stays as it was.
	edge := -1
	for x := 32; x < 64; x++ {
		if lum(base, x, 18) < 3*128 {
			edge = x
			break
		}
	}
	if edge < 0 || edge > 60 {
		t.Fatalf("could not find the box's right edge on row 18 of the reference")
	}
	if lum(fog, edge+1, 18) <= lum(base, edge+1, 18) {
		t.Errorf("the background beside the box (%d, 18) did not brighten: %d, reference %d", edge+1, lum(fog, edge+1, 18), lum(base, edge+1, 18))
	}
	if lum(fog, 0, 0) != lum(base, 0, 0) || lum(fog, 63, 35) != lum(base, 63, 35) {
		t.Errorf("fog glare of size 6 reached the frame's corners")
	}

	// Every kind glares, and differs from every other.
	hashes := map[string]string{"fog": fogHash}
	for _, kind := range []string{"streaks", "starburst", "ghosts"} {
		_, h := renderGlare(t, bright, filepath.Join(dir, kind+".png"), "-glare", kind, "-glare-size", "6")
		for other, oh := range hashes {
			if h == oh {
				t.Errorf("-glare %s renders the same as %s", kind, other)
			}
		}
		if h == baseHash {
			t.Errorf("-glare %s changed nothing", kind)
		}
		hashes[kind] = h
	}

	// Glare only above the threshold: in a dim scene no pixel exceeds it, so -glare changes nothing at all.
	dim := glareScene(t, dir, 0.4)
	_, dimRef := renderGlare(t, dim, filepath.Join(dir, "dimref.png"), "-glare", "fog", "-glare-threshold", "1000")
	_, dimFog := renderGlare(t, dim, filepath.Join(dir, "dimfog.png"), "-glare", "fog", "-glare-intensity", "4")
	if dimFog != dimRef {
		t.Error("-glare fog changed a scene with no pixel above its threshold")
	}

	// Linear output carries the glare too.
	_, exrRef := renderGlare(t, bright, filepath.Join(dir, "base.exr"), "-format", "exr", "-glare", "fog", "-glare-threshold", "1000")
	_, exrFog := renderGlare(t, bright, filepath.Join(dir, "fog.exr"), "-format", "exr", "-glare", "fog")
	if exrRef == exrFog {
		t.Error("-format exr -glare fog wrote the same linear pixels as no glare")
	}

	// The same run twice is bit-identical.
	if _, again := renderGlare(t, bright, filepath.Join(dir, "fog2.png"), "-glare", "fog", "-glare-size", "6"); again != fogHash {
		t.Error("-glare fog is not deterministic")
	}
}

func TestRenderGlareUsage(t *testing.T) {
	dir := t.TempDir()
	scene := glareScene(t, dir, 12)
	bgImage := filepath.Join(dir, "bg.png")
	bf, err := os.Create(bgImage)
	if err != nil {
		t.Fatal(err)
	}
	if err := png.Encode(bf, image.NewRGBA(image.Rect(0, 0, 4, 4))); err != nil {
		t.Fatal(err)
	}
	if err := bf.Close(); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{"-glare-size", "8"}, "-glare-size needs -glare"},
		{[]string{"-glare", "bloom"}, "must be fog, streaks, starburst or ghosts"},
		{[]string{"-glare", "fog", "-glare-size", "0"}, "glare size"},
		{[]string{"-glare", "fog", "-glare-intensity", "1e300"}, "glare intensity"},
		{[]string{"-glare", "streaks", "-glare-streaks", "17"}, "glare streaks"},
		{[]string{"-glare", "fog", "-fast"}, "-glare needs the raster renderer"},
		{[]string{"-glare", "fog", "-renderer", "pathtrace"}, "-glare needs the raster renderer"},
		{[]string{"-glare", "fog", "-shading", "normal"}, "-glare needs -shading lit, clay or unlit"},
		{[]string{"-glare", "fog", "-bg-color", "#000000"}, "-glare cannot be used with -bg-color"},
		{[]string{"-glare", "fog", "-bg-image", bgImage}, "-glare cannot be used with -bg-image"},
	} {
		code, _, stderr := clitest1.RunCapture(t, append(append([]string{"render", "-device", "cpu", "-size", "32x18", "-o", filepath.Join(dir, "x.png")}, tc.args...), scene)...)
		if code != clicore.ExitUsage || !strings.Contains(stderr, tc.want) {
			t.Errorf("%v: exit %d, stderr %q; want usage error containing %q", tc.args, code, stderr, tc.want)
		}
	}
}
