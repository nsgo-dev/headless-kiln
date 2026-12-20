package palettecheck

import (
	"cmp"
	"image"
	"image/color"
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/game2d/colora11y"
)

// MaxExtract is the most colours Extract returns.
const MaxExtract = 32

// Extract returns the k most frequent colours of img, most frequent first: pixels at least half opaque are grouped by the top 5 bits of each channel, and each group gives its mean colour, named by its hex. Ties keep the lower group key (red bits, then green, then blue) first, so the result depends on the pixels alone.
func Extract(img image.Image, k int) []colora11y.PaletteEntry {
	type bucket struct {
		key     uint32
		n       int
		r, g, b int
	}
	buckets := map[uint32]*bucket{}
	bnd := img.Bounds()
	for y := bnd.Min.Y; y < bnd.Max.Y; y++ {
		for x := bnd.Min.X; x < bnd.Max.X; x++ {
			c := color.NRGBAModel.Convert(img.At(x, y)).(color.NRGBA)
			if c.A < 128 {
				continue
			}
			key := uint32(c.R>>3)<<10 | uint32(c.G>>3)<<5 | uint32(c.B>>3)
			bk := buckets[key]
			if bk == nil {
				bk = &bucket{key: key}
				buckets[key] = bk
			}
			bk.n++
			bk.r += int(c.R)
			bk.g += int(c.G)
			bk.b += int(c.B)
		}
	}
	list := make([]*bucket, 0, len(buckets))
	for _, bk := range buckets {
		list = append(list, bk)
	}
	slices.SortFunc(list, func(a, b *bucket) int {
		if c := cmp.Compare(b.n, a.n); c != 0 {
			return c
		}
		return cmp.Compare(a.key, b.key)
	})
	var out []colora11y.PaletteEntry
	for _, bk := range list[:min(k, len(list))] {
		mean := func(s int) uint8 { return uint8((s + bk.n/2) / bk.n) }
		rgb := color.NRGBA{R: mean(bk.r), G: mean(bk.g), B: mean(bk.b), A: 255}
		out = append(out, colora11y.PaletteEntry{Name: colora11y.Hex(colora11y.FromNRGBA(rgb)), RGB: rgb})
	}
	return out
}
