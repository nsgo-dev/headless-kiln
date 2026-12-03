package render

import (
	"crypto/sha256"
	"encoding/hex"
	"image"
)

// Compare counts the pixels of got that differ from want by more than tol in any RGBA channel. ok is true when the images have the same size and at most maxFrac of the pixels differ. Images of different sizes count every pixel of the larger one as bad. This is the tolerant golden policy for pixels across architectures: the software GPU's float results differ between amd64 and arm64 because of fused multiply-add (https://github.com/nsgo-dev/nsgo/issues/3085), and gametest has no tolerant assertion (https://github.com/nsgo-dev/nsgo-game/issues/3097).
func Compare(got, want *image.RGBA, tol uint8, maxFrac float64) (bad int, ok bool) {
	gb, wb := got.Bounds(), want.Bounds()
	if gb.Dx() != wb.Dx() || gb.Dy() != wb.Dy() {
		return max(gb.Dx()*gb.Dy(), wb.Dx()*wb.Dy()), false
	}
	w, h := gb.Dx(), gb.Dy()
	t := int(tol)
	for y := range h {
		g := got.Pix[got.PixOffset(gb.Min.X, gb.Min.Y+y):]
		v := want.Pix[want.PixOffset(wb.Min.X, wb.Min.Y+y):]
		for i := 0; i < w*4; i += 4 {
			for c := range 4 {
				if d := int(g[i+c]) - int(v[i+c]); d > t || d < -t {
					bad++
					break
				}
			}
		}
	}
	return bad, float64(bad) <= maxFrac*float64(w*h)
}

// PixelHash returns the hex SHA-256 of img's RGBA bytes, row by row with no padding, so equal pixels give equal hashes whatever the stride or the bounds' origin. It hashes pixels, not an encoded file, and does not include the size.
func PixelHash(img *image.RGBA) string {
	b := img.Bounds()
	h := sha256.New()
	for y := b.Min.Y; y < b.Max.Y; y++ {
		h.Write(img.Pix[img.PixOffset(b.Min.X, y):img.PixOffset(b.Max.X, y)])
	}
	return hex.EncodeToString(h.Sum(nil))
}
