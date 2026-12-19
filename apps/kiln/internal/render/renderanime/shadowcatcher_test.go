package renderanime

import (
	"image"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/rendercore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/renderlookdev"
)

func TestShadowCatcher_DeterministicAndAlphaOnly(t *testing.T) {
	b := loadBasic(t)
	// Hide the scene's opaque ground mesh so the subject sits on a transparent background.
	if g := b.Objects["ground"]; g != nil {
		g.SetVisible(false)
	}
	cam, ok := b.ActiveCamera(64.0 / 48.0)
	if !ok {
		t.Fatal("basic scene has no active camera")
	}

	// Render a transparent foreground with FastPreview.
	base, _, err := FastPreview(b, cam, renderlookdev.FastPreviewOptions{
		W:           64,
		H:           48,
		Shading:     rendercore.ShadingLit,
		Transparent: true,
	})
	if err != nil {
		t.Fatalf("FastPreview transparent: %v", err)
	}

	img1 := image.NewRGBA(base.Bounds())
	copy(img1.Pix, base.Pix)
	img2 := image.NewRGBA(base.Bounds())
	copy(img2.Pix, base.Pix)

	renderlookdev.ApplyShadowCatcher(img1, b, cam, renderlookdev.ShadowCatcherOptions{Opacity: 0.7, FullW: 64, FullH: 48})
	renderlookdev.ApplyShadowCatcher(img2, b, cam, renderlookdev.ShadowCatcherOptions{Opacity: 0.7, FullW: 64, FullH: 48})

	if PixelHashImage(img1) != PixelHashImage(img2) {
		t.Fatal("ApplyShadowCatcher is not deterministic")
	}

	var shadowPixels, litTransparentPixels, opaquePreserved, opaqueMutated int
	for i := 0; i < len(base.Pix); i += 4 {
		ba := base.Pix[i+3]
		sa := img1.Pix[i+3]
		if ba == 255 {
			if img1.Pix[i] == base.Pix[i] && img1.Pix[i+1] == base.Pix[i+1] && img1.Pix[i+2] == base.Pix[i+2] && sa == 255 {
				opaquePreserved++
			} else {
				opaqueMutated++
			}
			continue
		}
		if ba == 0 {
			if sa == 0 {
				litTransparentPixels++
			} else {
				if img1.Pix[i] != 0 || img1.Pix[i+1] != 0 || img1.Pix[i+2] != 0 {
					t.Fatalf("shadow pixel RGB must be pure black (0,0,0), got (%d,%d,%d,%d)", img1.Pix[i], img1.Pix[i+1], img1.Pix[i+2], sa)
				}
				if sa > 180 { // 0.7 * 255 = 178.5
					t.Fatalf("shadow alpha %d exceeds opacity 0.7 cap", sa)
				}
				shadowPixels++
			}
		}
	}
	if opaqueMutated != 0 {
		t.Errorf("ApplyShadowCatcher mutated %d opaque foreground pixels", opaqueMutated)
	}
	if opaquePreserved == 0 {
		t.Error("expected opaque foreground pixels")
	}
	if shadowPixels == 0 {
		t.Error("expected non-zero shadow catcher pixels on the ground plane")
	}
	if litTransparentPixels == 0 {
		t.Error("expected lit background/ground pixels to remain alpha=0")
	}
}

func TestShadowCatcher_OpacityScalesShadow(t *testing.T) {
	b := loadBasic(t)
	cam, ok := b.ActiveCamera(64.0 / 48.0)
	if !ok {
		t.Fatal("basic scene has no active camera")
	}

	low := image.NewRGBA(image.Rect(0, 0, 64, 48))
	high := image.NewRGBA(image.Rect(0, 0, 64, 48))
	renderlookdev.ApplyShadowCatcher(low, b, cam, renderlookdev.ShadowCatcherOptions{Opacity: 0.25, FullW: 64, FullH: 48})
	renderlookdev.ApplyShadowCatcher(high, b, cam, renderlookdev.ShadowCatcherOptions{Opacity: 0.90, FullW: 64, FullH: 48})

	var sumLow, sumHigh int
	for i := 3; i < len(low.Pix); i += 4 {
		sumLow += int(low.Pix[i])
		sumHigh += int(high.Pix[i])
	}
	if sumLow == 0 || sumHigh <= sumLow {
		t.Fatalf("expected higher opacity to produce stronger shadow: low=%d high=%d", sumLow, sumHigh)
	}
}
