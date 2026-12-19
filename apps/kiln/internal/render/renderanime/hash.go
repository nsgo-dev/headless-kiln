package renderanime

import (
	"crypto/sha256"
	"encoding/hex"
	"image"
)

// PixelHash returns the hex SHA-256 of img's RGBA bytes, row by row with no padding, so equal pixels give equal hashes whatever the stride or the bounds' origin. It hashes pixels, not an encoded file, and does not include the size.
func PixelHash(img *image.RGBA) string {
	b := img.Bounds()
	h := sha256.New()
	for y := b.Min.Y; y < b.Max.Y; y++ {
		h.Write(img.Pix[img.PixOffset(b.Min.X, y):img.PixOffset(b.Max.X, y)])
	}
	return hex.EncodeToString(h.Sum(nil))
}

// PixelHash64 returns the hex SHA-256 of img's big-endian 16-bit RGBA64 sample bytes, row by row with no padding.
func PixelHash64(img *image.RGBA64) string {
	b := img.Bounds()
	h := sha256.New()
	for y := b.Min.Y; y < b.Max.Y; y++ {
		h.Write(img.Pix[img.PixOffset(b.Min.X, y):img.PixOffset(b.Max.X, y)])
	}
	return hex.EncodeToString(h.Sum(nil))
}

// PixelHashImage hashes either an 8-bit *image.RGBA (PixelHash) or a 16-bit *image.RGBA64 (PixelHash64).
func PixelHashImage(img image.Image) string {
	switch v := img.(type) {
	case *image.RGBA:
		return PixelHash(v)
	case *image.RGBA64:
		return PixelHash64(v)
	default:
		return ""
	}
}
