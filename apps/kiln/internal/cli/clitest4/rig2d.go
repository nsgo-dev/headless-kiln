package clitest4

import (
	"image"
	"image/color"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/aseprite"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
)

// Rig2dSkeleton is a skeleton file for Rig2dFigure: hips up to the chest and an arm out to the right.
const Rig2dSkeleton = `bones:
  - name: root
    head: [40, 82]
    tail: [40, 55]
  - name: chest
    parent: root
    head: [40, 55]
    tail: [40, 32]
  - name: arm
    parent: chest
    head: [48, 35]
    tail: [66, 35]
  - name: forearm
    parent: arm
    head: [66, 35]
    tail: [86, 35]
`

// rig2dFigure draws a 96 x 96 canvas with an upright torso ellipse (body) and an arm reaching right from its shoulder (arm), each part where keep says.
func rig2dFigure(keep func(body bool) bool) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, 96, 96))
	for y := range 96 {
		for x := range 96 {
			px, py := float64(x)+0.5, float64(y)+0.5
			torso := math.Pow((px-40)/14, 2)+math.Pow((py-55)/30, 2) <= 1
			arm := px >= 40 && px <= 88 && py >= 30 && py <= 40
			if (torso && keep(true)) || (arm && !torso && keep(false)) {
				img.SetNRGBA(x, y, color.NRGBA{uint8(150 + x%60), 90, uint8(60 + y%80), 255})
			}
		}
	}
	return img
}

// Rig2dFigure writes the figure as one PNG and its skeleton into dir and returns their paths.
func Rig2dFigure(t *testing.T, dir string) (png, skeleton string) {
	t.Helper()
	png, skeleton = filepath.Join(dir, "figure.png"), filepath.Join(dir, "figure.skeleton.yaml")
	if err := mediaexr.WritePNG(png, rig2dFigure(func(bool) bool { return true })); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(skeleton, []byte(Rig2dSkeleton), 0o644); err != nil {
		t.Fatal(err)
	}
	return png, skeleton
}

// Rig2dLayered writes the figure as an Aseprite file with a body layer, an arm layer above it and a hidden layer, and returns its path.
func Rig2dLayered(t *testing.T, dir string) string {
	t.Helper()
	f := &aseprite.File{Width: 96, Height: 96, Mode: aseprite.ModeRGBA, Flags: aseprite.FlagLayerOpacity, Frames: []aseprite.Frame{{Duration: 100}}}
	for i, l := range []struct {
		name    string
		visible bool
		img     *image.NRGBA
	}{
		{"body", true, rig2dFigure(func(body bool) bool { return body })},
		{"arm", true, rig2dFigure(func(body bool) bool { return !body })},
		{"sketch", false, rig2dFigure(func(bool) bool { return true })},
	} {
		flags := aseprite.LayerEditable
		if l.visible {
			flags |= aseprite.LayerVisible
		}
		f.Layers = append(f.Layers, aseprite.Layer{Name: l.name, Flags: flags, Opacity: 255})
		f.Frames[0].Cels = append(f.Frames[0].Cels, aseprite.Cel{Layer: i, Opacity: 255, Link: -1, W: 96, H: 96, Pix: l.img.Pix})
	}
	data, err := aseprite.Encode(f)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "figure.aseprite")
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

// Rig2dBlobsSkeleton is a skeleton file for Rig2dBlobs: a root bone up the left blob and a child bone across the right one.
const Rig2dBlobsSkeleton = `bones:
  - name: root
    head: [28, 50]
    tail: [28, 12]
  - name: right
    parent: root
    head: [64, 30]
    tail: [84, 30]
`

// Rig2dBlobs writes a 96 x 64 PNG of two separate ellipses with a one-pixel speck below them, and its skeleton, into dir and returns their paths.
func Rig2dBlobs(t *testing.T, dir string) (png, skeleton string) {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, 96, 64))
	for y := range 64 {
		for x := range 96 {
			px, py := float64(x)+0.5, float64(y)+0.5
			if math.Pow((px-28)/18, 2)+math.Pow((py-30)/22, 2) <= 1 || math.Pow((px-74)/12, 2)+math.Pow((py-30)/14, 2) <= 1 {
				img.SetNRGBA(x, y, color.NRGBA{uint8(120 + x), 80, uint8(60 + 2*y), 255})
			}
		}
	}
	img.SetNRGBA(50, 60, color.NRGBA{255, 255, 255, 255})
	png, skeleton = filepath.Join(dir, "blobs.png"), filepath.Join(dir, "blobs.skeleton.yaml")
	if err := mediaexr.WritePNG(png, img); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(skeleton, []byte(Rig2dBlobsSkeleton), 0o644); err != nil {
		t.Fatal(err)
	}
	return png, skeleton
}
