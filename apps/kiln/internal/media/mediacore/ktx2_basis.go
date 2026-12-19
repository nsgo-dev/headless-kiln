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

// EncodeBasisKTX2Levels writes levels, a full mip chain down to 1x1 whose sizes halve as ktx2.MipDimensions gives, as EncodeBasisKTX2 would write levels[0] with mipmaps, but with these levels in place of the ones NSGo Game's encoder generates. ktx2.Encode takes no mip chain of its own (https://github.com/nsgo-dev/nsgo-game/issues/4094), so the container is encoded from levels[0] and every other level's payload is swapped for the UASTC encoding of the given level, which has the same size.
func EncodeBasisKTX2Levels(levels []*image.NRGBA, srgb bool) ([]byte, error) {
	if len(levels) == 0 {
		return nil, fmt.Errorf("media: no mip levels to encode")
	}
	w, h := levels[0].Bounds().Dx(), levels[0].Bounds().Dy()
	if n := ktx2.MipLevelCount(w, h); len(levels) != n {
		return nil, fmt.Errorf("media: a KTX2 mip chain of %dx%d has %d levels, got %d", w, h, n, len(levels))
	}
	data, err := EncodeBasisKTX2(levels[0], srgb, len(levels) > 1)
	if err != nil || len(levels) == 1 {
		return data, err
	}
	_, index, err := ktx2.DecodeHeader(data)
	if err != nil {
		return nil, err
	}
	for i := 1; i < len(levels); i++ {
		lw, lh := ktx2.MipDimensions(w, h, i)
		if b := levels[i].Bounds(); b.Dx() != lw || b.Dy() != lh {
			return nil, fmt.Errorf("media: mip level %d is %dx%d, want %dx%d", i, b.Dx(), b.Dy(), lw, lh)
		}
		one, err := ktx2.Encode(levels[i], ktx2.Options{Format: ktx2.FormatUASTC, SRGB: srgb})
		if err != nil {
			return nil, err
		}
		raw, _, _, err := ktx2.ReadLevel(one, 0)
		if err != nil {
			return nil, err
		}
		if uint64(len(raw)) != index[i].ByteLength {
			return nil, fmt.Errorf("media: mip level %d encodes to %d bytes, the container holds %d", i, len(raw), index[i].ByteLength)
		}
		copy(data[index[i].ByteOffset:], raw)
	}
	return data, nil
}
