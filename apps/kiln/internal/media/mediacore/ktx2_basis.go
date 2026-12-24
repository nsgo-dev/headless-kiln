package mediacore

import (
	"fmt"
	"image"

	"github.com/nsgo-dev/nsgo-game/pkg/ktx2"
)

// EncodeBasisKTX2 writes img as an uncompressed UASTC KTX2 container for KHR_texture_basisu, whose loaders accept no supercompression but none, BasisLZ and Zstandard, with NSGo Game's mip chain when mipmaps is set.
func EncodeBasisKTX2(img image.Image, srgb, mipmaps bool) ([]byte, error) {
	return ktx2.Encode(img, ktx2.Options{Format: ktx2.FormatUASTC, Mipmaps: mipmaps, SRGB: srgb})
}

// EncodeBasisKTX2Levels writes levels, a full mip chain down to 1x1 whose sizes halve as ktx2.MipDimensions gives, as EncodeBasisKTX2 would write levels[0] with mipmaps, but with these levels in place of the ones NSGo Game's encoder generates.
func EncodeBasisKTX2Levels(levels []*image.NRGBA, srgb bool) ([]byte, error) {
	if len(levels) == 0 {
		return nil, fmt.Errorf("media: no mip levels to encode")
	}
	w, h := levels[0].Bounds().Dx(), levels[0].Bounds().Dy()
	if n := ktx2.MipLevelCount(w, h); len(levels) != n {
		return nil, fmt.Errorf("media: a KTX2 mip chain of %dx%d has %d levels, got %d", w, h, n, len(levels))
	}
	imgs := make([]image.Image, len(levels))
	for i, l := range levels {
		imgs[i] = l
	}
	return ktx2.EncodeLevels(imgs, ktx2.Options{Format: ktx2.FormatUASTC, SRGB: srgb})
}
