package render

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
