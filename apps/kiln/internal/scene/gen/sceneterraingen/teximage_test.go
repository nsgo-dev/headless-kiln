package sceneterraingen

import (
	"bytes"
	"context"
	"image"
	"image/color"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneproctex"
)

// lopsidedImage is a w x h image of a lit gradient over periodic-free hash noise, whose opposite edges do not meet.
func lopsidedImage(w, h int) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			n := sceneproctex.Hash2D(x/3, y/3, 7)
			v := 40 + 150*float64(x)/float64(w) + 60*n
			img.SetNRGBA(x, y, color.NRGBA{uint8(v), uint8(v * 0.9), uint8(v * 0.8), 255})
		}
	}
	return img
}

func TestImageToPBRTiles(t *testing.T) {
	src := lopsidedImage(300, 180)
	opts := DefaultImagePBROptions()
	opts.Width, opts.Height = 128, 64
	res, err := ImageToPBR(context.Background(), src, opts)
	if err != nil {
		t.Fatal(err)
	}
	if res.Width != 128 || res.Height != 64 || res.BaseColor.Bounds().Dx() != 128 || res.ORM.Bounds().Dy() != 64 {
		t.Fatalf("got %dx%d maps", res.Width, res.Height)
	}
	if res.SeamBefore < 3 || res.SeamAfter > 1.5 {
		t.Errorf("seam score %.3f before and %.3f after, want a visible seam made invisible", res.SeamBefore, res.SeamAfter)
	}
	again, err := ImageToPBR(context.Background(), src, opts)
	if err != nil {
		t.Fatal(err)
	}
	for _, pair := range [][2][]byte{{res.BaseColor.Pix, again.BaseColor.Pix}, {res.Normal.Pix, again.Normal.Pix}, {res.ORM.Pix, again.ORM.Pix}} {
		if !bytes.Equal(pair[0], pair[1]) {
			t.Fatal("the same image gave different maps")
		}
	}
	// The derived roughness spans the requested range: rough in hollows, smoother on ridges.
	var lo, hi uint8 = 255, 0
	for i := 1; i < len(res.ORM.Pix); i += 4 {
		lo, hi = min(lo, res.ORM.Pix[i]), max(hi, res.ORM.Pix[i])
	}
	if lo > 145 || hi < 225 {
		t.Errorf("roughness spans %d..%d, want about 140..230", lo, hi)
	}

	opts.Blend = 0
	raw, err := ImageToPBR(context.Background(), src, opts)
	if err != nil {
		t.Fatal(err)
	}
	if raw.SeamAfter != raw.SeamBefore {
		t.Errorf("blend 0 changed the seam from %.3f to %.3f", raw.SeamBefore, raw.SeamAfter)
	}
	if _, err := ImageToPBR(context.Background(), src, ImagePBROptions{Width: 100, Height: 64}); err == nil {
		t.Error("a size that is no power of two was accepted")
	}
	if got := floorPow2Texture(300); got != 256 {
		t.Errorf("floorPow2Texture(300) = %d", got)
	}
}
