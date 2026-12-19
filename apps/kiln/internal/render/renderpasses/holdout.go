package renderpasses

import (
	"image"

	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// HoldoutCoverage returns, for each pixel of region (row-major, region.Dx() wide), the anti-aliased fraction in [0, 1] covered by a visible drawable under one of roots (the node itself or a descendant) that is frontmost there, like a Cycles holdout. It shares the Cryptomatte pass's 4x4 subsample depth test, so holdout edges line up with the cryptomatte and id mattes.
func HoldoutCoverage(b *scenemodel.Built, cam *scene3d.Camera, fullW, fullH int, region image.Rectangle, roots []*scene3d.Node) []float32 {
	if region.Empty() {
		region = image.Rect(0, 0, fullW, fullH)
	}
	w, h := region.Dx(), region.Dy()
	cov := make([]float32, max(0, w*h))
	if b == nil || cam == nil || w <= 0 || h <= 0 || len(roots) == 0 {
		return cov
	}
	held := make([]bool, len(b.Drawables)+1)
	anyHeld := false
	for di, d := range b.Drawables {
		if d == nil || d.Node == nil {
			continue
		}
		for _, r := range roots {
			if nodeUnder(d.Node, r) {
				held[di+1] = true
				anyHeld = true
				break
			}
		}
	}
	if !anyHeld {
		return cov
	}
	subObj, subW := rasterizeObjectSubsamples(b, cam, fullW, fullH, region)
	const inv = float32(1.0 / (cryptomatteSubSamples * cryptomatteSubSamples))
	for y := range h {
		for x := range w {
			n := 0
			for sy := range cryptomatteSubSamples {
				row := (y*cryptomatteSubSamples + sy) * subW
				for sx := range cryptomatteSubSamples {
					if held[subObj[row+x*cryptomatteSubSamples+sx]] {
						n++
					}
				}
			}
			cov[y*w+x] = float32(n) * inv
		}
	}
	return cov
}

// ApplyHoldout scales every premultiplied channel of dst (*image.RGBA, *image.RGBA64 or *LinearImage of the region's size) by 1 - coverage, cutting the holdout matte out of the image and its alpha.
func ApplyHoldout(dst any, cov []float32) {
	keep := func(i int) (float32, bool) {
		if i >= len(cov) || cov[i] <= 0 {
			return 1, false
		}
		return 1 - cov[i], true
	}
	switch im := dst.(type) {
	case *image.RGBA:
		for i := range len(im.Pix) / 4 {
			if k, ok := keep(i); ok {
				for c := range 4 {
					im.Pix[i*4+c] = uint8(float32(im.Pix[i*4+c])*k + 0.5)
				}
			}
		}
	case *image.RGBA64:
		for i := range len(im.Pix) / 8 {
			if k, ok := keep(i); ok {
				for c := range 4 {
					o := i*8 + c*2
					v := uint16(float32(uint16(im.Pix[o])<<8|uint16(im.Pix[o+1]))*k + 0.5)
					im.Pix[o], im.Pix[o+1] = uint8(v>>8), uint8(v)
				}
			}
		}
	case *LinearImage:
		for i := range len(im.Pix) / 4 {
			if k, ok := keep(i); ok {
				for c := range 4 {
					im.Pix[i*4+c] *= k
				}
			}
		}
	}
}

func nodeUnder(n, root *scene3d.Node) bool {
	for cur := n; cur != nil; cur = cur.Parent() {
		if cur == root {
			return true
		}
	}
	return false
}
