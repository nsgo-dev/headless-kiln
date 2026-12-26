package text

import (
	"bytes"
	"encoding/json"
	"fmt"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit/clikittest"
	"image"
	"image/color"
	"path/filepath"
	"strings"
	"testing"
)

func TestTexTransformCLIOperations(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "in.png")

	src := image.NewNRGBA(image.Rect(0, 0, 8, 6))
	for y := range 6 {
		for x := range 8 {
			src.SetNRGBA(x, y, color.NRGBA{
				R: uint8(x * 30),
				G: uint8(y * 40),
				B: uint8((x + y) * 15),
				A: 255,
			})
		}
	}
	clikittest.WriteNRGBA(t, inPath, src)

	// Combined transform with -json.
	outJSON := filepath.Join(dir, "out_json.png")
	var stdout, stderr bytes.Buffer
	args := []string{
		"textransform", inPath,
		"-crop", "1,1,4,2",
		"-offset", "1,-1",
		"-flip-h",
		"-rotate", "90",
		"-tile", "2x3",
		"-pad", "1,2,3,4",
		"-pad-mode", "#112233",
		"-o", outJSON,
		"-json",
	}
	if code := Run(args, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("textransform json exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}
	var doc txfmResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	// crop 4x2 -> rotate 90 -> 2x4 -> tile 2x3 -> 4x12 -> pad (1,2,3,4) -> 8x18
	if !doc.OK || doc.Command != "textransform" ||
		doc.WidthBefore != 8 || doc.HeightBefore != 6 ||
		doc.WidthAfter != 8 || doc.HeightAfter != 18 ||
		doc.RotateDeg != 90 || !doc.FlipH || doc.FlipV ||
		doc.TileX != 2 || doc.TileY != 3 {
		t.Fatalf("unexpected json doc: %+v", doc)
	}
	got := clikittest.ReadNRGBA(t, outJSON)
	if got.Bounds().Dx() != 8 || got.Bounds().Dy() != 18 {
		t.Fatalf("output bounds = %v, want 8x18", got.Bounds())
	}
	if c := got.NRGBAAt(0, 0); c != (color.NRGBA{R: 0x11, G: 0x22, B: 0x33, A: 0xFF}) {
		t.Fatalf("pad corner = %v, want #112233FF", c)
	}

	// Uniform -pad N and text output with -pad-mode clamp.
	outClamp := filepath.Join(dir, "out_clamp.png")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{"textransform", inPath, "-flip-v", "-pad", "2", "-pad-mode", "clamp", "-o", outClamp}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("textransform clamp exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outClamp) || !strings.Contains(stdout.String(), "8x6 -> 12x10") {
		t.Fatalf("unexpected text stdout: %q", stdout.String())
	}
	gotClamp := clikittest.ReadNRGBA(t, outClamp)
	if gotClamp.Bounds().Dx() != 12 || gotClamp.Bounds().Dy() != 10 {
		t.Fatalf("clamp bounds = %v, want 12x10", gotClamp.Bounds())
	}
	// After -flip-v, top-left inner pixel is src(0, 5), so clamped corner (0,0) must equal src(0, 5).
	if c, want := gotClamp.NRGBAAt(0, 0), src.NRGBAAt(0, 5); c != want {
		t.Fatalf("clamp corner = %v, want %v", c, want)
	}
}

func TestTexTransformCLIUsageAndRuntimeErrors(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "in.png")
	outPath := filepath.Join(dir, "out.png")
	clikittest.WriteNRGBA(t, inPath, clikittest.SolidNRGBA(8, 8, color.NRGBA{R: 50, G: 60, B: 70, A: 255}))

	usageCases := [][]string{
		{"textransform"},
		{"textransform", inPath},
		{"textransform", inPath, inPath, "-o", outPath},
		{"textransform", inPath, "-crop", "1,2,3", "-o", outPath},
		{"textransform", inPath, "-crop", "-1,0,4,4", "-o", outPath},
		{"textransform", inPath, "-crop", "0,0,0,4", "-o", outPath},
		{"textransform", inPath, "-offset", "4", "-o", outPath},
		{"textransform", inPath, "-offset", "a,b", "-o", outPath},
		{"textransform", inPath, "-rotate", "45", "-o", outPath},
		{"textransform", inPath, "-tile", "2", "-o", outPath},
		{"textransform", inPath, "-tile", "0x2", "-o", outPath},
		{"textransform", inPath, "-tile", "17x1", "-o", outPath},
		{"textransform", inPath, "-pad", "-1", "-o", outPath},
		{"textransform", inPath, "-pad", "1,2", "-o", outPath},
		{"textransform", inPath, "-pad-mode", "bogus", "-o", outPath},
	}
	for _, args := range usageCases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}

	// Out-of-bounds crop exits ExitFailed.
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"textransform", inPath, "-crop", "4,4,8,8", "-o", outPath}, nil, &stdout, &stderr); code != ExitFailed {
		t.Fatalf("out-of-bounds crop exit %d, want ExitFailed; stderr=%s", code, stderr.String())
	}
}

// TestTextransformTurnsAsTexflip holds textransform to the images the merged texflip wrote for every transpose, rotation and flip, as color and as OpenGL and DirectX normal maps. texflip flipped after the rotation and textransform flips before it, so a quarter turn swaps the flips.
func TestTextransformTurnsAsTexflip(t *testing.T) {
	dir := t.TempDir()
	in, out := filepath.Join(dir, "in.png"), filepath.Join(dir, "out.png")
	clikittest.WriteNRGBA(t, in, clikittest.Sprite(37, 29, true))
	for _, c := range []struct{ args, want string }{
		{"", "2f0b69d65edc5ef5"},
		{"-normal-map", "4922e15630a0d215"},
		{"-normal-map -directx", "52f245fd20fa13b5"},
		{"-flip-y", "73eb85ddfb9c1885"},
	} {
		var imgs []*image.NRGBA
		for i := range 32 {
			quarters, h, v := i%4, i&4 != 0, i&8 != 0
			if quarters%2 == 1 {
				h, v = v, h
			}
			args := append([]string{"textransform", in, "-o", out, fmt.Sprintf("-rotate=%d", quarters*90-360), fmt.Sprintf("-flip-h=%t", h), fmt.Sprintf("-flip-v=%t", v), fmt.Sprintf("-transpose=%t", i&16 != 0)}, strings.Fields(c.args)...)
			var stdout, stderr bytes.Buffer
			if code := Run(args, nil, &stdout, &stderr); code != ExitOK {
				t.Fatalf("%v: exit %d, %s", args, code, stderr.String())
			}
			imgs = append(imgs, clikittest.ReadNRGBA(t, out))
		}
		if got := clikittest.Hash(imgs...); got != c.want {
			t.Errorf("textransform %s: hash %s, want %s", c.args, got, c.want)
		}
	}
}

// TestTextransformNormalMap turns two normals clockwise: the one leaning right leans down, whose green is low in OpenGL and high in DirectX.
func TestTextransformNormalMap(t *testing.T) {
	dir := t.TempDir()
	in, out := filepath.Join(dir, "in.png"), filepath.Join(dir, "out.png")
	src := image.NewNRGBA(image.Rect(0, 0, 2, 1))
	src.SetNRGBA(0, 0, color.NRGBA{R: 200, G: 128, B: 200, A: 255})
	src.SetNRGBA(1, 0, color.NRGBA{R: 128, G: 200, B: 200, A: 255})
	clikittest.WriteNRGBA(t, in, src)
	for _, c := range []struct {
		args  []string
		first color.NRGBA
		next  color.NRGBA
	}{
		{nil, color.NRGBA{R: 128, G: 55, B: 200, A: 255}, color.NRGBA{R: 200, G: 127, B: 200, A: 255}},
		{[]string{"-directx"}, color.NRGBA{R: 127, G: 200, B: 200, A: 255}, color.NRGBA{R: 55, G: 128, B: 200, A: 255}},
	} {
		var stdout, stderr bytes.Buffer
		if code := Run(append([]string{"textransform", in, "-o", out, "-rotate", "90", "-normal-map"}, c.args...), nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("%v: exit %d, %s", c.args, code, stderr.String())
		}
		got := clikittest.ReadNRGBA(t, out)
		if got.NRGBAAt(0, 0) != c.first || got.NRGBAAt(0, 1) != c.next {
			t.Errorf("%v: %v and %v, want %v and %v", c.args, got.NRGBAAt(0, 0), got.NRGBAAt(0, 1), c.first, c.next)
		}
	}
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"textransform", in, "-o", out, "-directx"}, nil, &stdout, &stderr); code != ExitUsage {
		t.Errorf("-directx without -normal-map: exit %d, want %d", code, ExitUsage)
	}
}
